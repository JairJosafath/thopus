/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// LabelBenchmark names the Benchmark a Task is a run of.
const LabelBenchmark = "factory.thopus.io/benchmark"

// BenchmarkReconciler runs a Benchmark (docs/plans/done/measure-and-improve.md,
// step 6): it reads its goals once, makes its Tasks in turn, up to parallel
// and within its budget, closes each finished Task's pull request and deletes
// its branch once its Scorers judged it, and compares the variants. The Task
// reconciler runs each Task, which never merges.
type BenchmarkReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// APIReader reads the Git provider's Secret live.
	APIReader client.Reader
	// Git reaches the Git host: the issues a goal names, the pull requests
	// and branches to clean up.
	Git GitClient
	// PollInterval is how often a running Benchmark looks again; 0 means a
	// minute.
	PollInterval time.Duration
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=benchmarks,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=benchmarks/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=tasks,verbs=get;list;watch;create
// +kubebuilder:rbac:groups=factory.thopus.io,resources=scorers,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=gitproviders,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get

// Reconcile takes the Benchmark's next steps and writes how it goes.
func (r *BenchmarkReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var bench factoryv1beta1.Benchmark
	if err := r.Get(ctx, req.NamespacedName, &bench); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !bench.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}
	status := bench.Status.DeepCopy()
	poll := ctrl.Result{RequeueAfter: r.pollInterval()}
	done := func(reason, message string) (ctrl.Result, error) {
		state := metav1.ConditionFalse
		if reason == model.BenchmarkFinished {
			state = metav1.ConditionTrue
		}
		setCondition(&status.Conditions, bench.Generation, factoryv1beta1.ConditionBenchmarkDone, state, reason, message)
		if reflect.DeepEqual(status, &bench.Status) {
			if state == metav1.ConditionTrue {
				return ctrl.Result{}, nil
			}
			return poll, nil
		}
		bench.Status = *status
		if err := r.Status().Update(ctx, &bench); err != nil {
			return ctrl.Result{}, err
		}
		if state == metav1.ConditionTrue {
			return ctrl.Result{}, nil
		}
		return poll, nil
	}

	var unit factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: bench.Namespace, Name: bench.Spec.UnitRef.Name}, &unit)
	if apierrors.IsNotFound(err) {
		return done(model.BenchmarkUnitNotFound, "Unit "+bench.Spec.UnitRef.Name+" not found")
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if awaitsFile(&unit) {
		return done(model.BenchmarkUnitNotReady, "Waiting for Unit "+unit.Name+" to adopt its repository")
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, bench.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return ctrl.Result{}, err
	}

	// #270: the Unit's repository, which it may share with other Units.
	repo, err := unitRepository(git.provider, &unit)
	if err != nil {
		return ctrl.Result{}, err
	}
	if problem := readGoals(ctx, &bench, status, git, repo); problem != "" {
		return done(model.BenchmarkIssueUnreadable, problem)
	}

	var list factoryv1beta1.TaskList
	if err := r.List(ctx, &list, client.InNamespace(bench.Namespace),
		client.MatchingLabels{LabelBenchmark: bench.Name}); err != nil {
		return ctrl.Result{}, err
	}
	tasks := map[string]*factoryv1beta1.Task{}
	status.CostMilliUSD = 0
	active := 0
	for i := range list.Items {
		t := &list.Items[i]
		tasks[t.Name] = t
		status.CostMilliUSD += t.Status.CostMilliUSD
		if !isFinal(t.Status.Phase) {
			active++
		}
	}
	scores, err := r.scoresOf(ctx, &bench)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Close each finished Task's pull request and delete its branch, once
	// every Scorer the Benchmark names judged it.
	if err := r.cleanUp(ctx, status, git, repo, list.Items, scores); err != nil {
		return ctrl.Result{}, err
	}

	variants := make([]string, 0, len(bench.Spec.Variants))
	for _, v := range bench.Spec.Variants {
		variants = append(variants, v.Name)
	}
	runs := model.BenchmarkRuns(len(status.Goals), variants, int(bench.Spec.Repetitions))
	overBudget := status.CostMilliUSD >= int64(bench.Spec.BudgetUSD)*1000
	active, err = r.startRuns(ctx, &bench, status, runs, tasks, active, overBudget)
	if err != nil {
		return ctrl.Result{}, err
	}
	r.compare(&bench, status, list.Items, scores)
	return done(benchmarkState(&bench, status, runs, tasks, active, overBudget, len(list.Items)))
}

// readGoals reads the Benchmark's goals once, an issue as it reads when the
// Benchmark starts; it says why it couldn't, or "".
func readGoals(ctx context.Context, bench *factoryv1beta1.Benchmark, status *factoryv1beta1.BenchmarkStatus,
	git gitAccess, repo ports.Repository) string {
	if len(status.Goals) > 0 {
		return ""
	}
	gitCtx, cancel := context.WithTimeout(ctx, defaultGitTimeout)
	defer cancel()
	for _, g := range bench.Spec.Goals {
		if g.Issue == 0 {
			status.Goals = append(status.Goals, g.Goal)
			continue
		}
		issue, err := git.provider.GetIssue(gitCtx, repo, int(g.Issue))
		if err != nil {
			status.Goals = nil
			return fmt.Sprintf("Could not read issue #%d: %v", g.Issue, err)
		}
		status.Goals = append(status.Goals, model.IssueGoal(issue.Number, issue.Title, issue.Body))
	}
	return ""
}

// startRuns makes the next runs' Tasks, in order, while fewer than parallel
// run and the budget lasts; it returns how many run.
func (r *BenchmarkReconciler) startRuns(ctx context.Context, bench *factoryv1beta1.Benchmark,
	status *factoryv1beta1.BenchmarkStatus, runs []model.BenchmarkRun, tasks map[string]*factoryv1beta1.Task, active int,
	overBudget bool) (int, error) {
	for _, run := range runs {
		if active >= int(bench.Spec.Parallel) || overBudget {
			break
		}
		name := model.BenchmarkTaskName(bench.Name, run)
		if _, made := tasks[name]; made {
			continue
		}
		if err := r.makeTask(ctx, bench, status, run, name); err != nil {
			return active, err
		}
		tasks[name] = &factoryv1beta1.Task{}
		active++
	}
	return active, nil
}

// benchmarkState is the Done condition's reason and message.
func benchmarkState(bench *factoryv1beta1.Benchmark, status *factoryv1beta1.BenchmarkStatus, runs []model.BenchmarkRun,
	tasks map[string]*factoryv1beta1.Task, active int, overBudget bool, listed int) (string, string) {
	made := 0
	for _, run := range runs {
		if _, ok := tasks[model.BenchmarkTaskName(bench.Name, run)]; ok {
			made++
		}
	}
	switch {
	case active > 0:
		return model.BenchmarkRunning, fmt.Sprintf("%d of %d runs made, %d running", made, len(runs), active)
	case overBudget && made < len(runs):
		return model.BenchmarkOverBudget, benchmarkOverBudgetMessage(status.CostMilliUSD, int(bench.Spec.BudgetUSD), made, len(runs))
	case made < len(runs) || len(status.Cleaned) < listed:
		return model.BenchmarkRunning, fmt.Sprintf("%d of %d runs made; cleaning up", made, len(runs))
	}
	return model.BenchmarkFinished, status.Comparison
}

// benchmarkOverBudgetMessage writes the budget as it writes the cost, in dollars
// and cents (#180).
func benchmarkOverBudgetMessage(costMilliUSD int64, budgetUSD, made, runs int) string {
	return fmt.Sprintf("Its runs cost $%.2f, its budgetUSD of $%.2f: %d of %d runs made",
		float64(costMilliUSD)/1000, float64(budgetUSD), made, runs)
}

// makeTask makes the Task of run, owned by the Benchmark.
func (r *BenchmarkReconciler) makeTask(ctx context.Context, bench *factoryv1beta1.Benchmark,
	status *factoryv1beta1.BenchmarkStatus, run model.BenchmarkRun, name string) error {
	var variant factoryv1beta1.BenchmarkVariant
	for _, v := range bench.Spec.Variants {
		if v.Name == run.Variant {
			variant = v
		}
	}
	labels := projectLabels(bench.Namespace)
	labels[LabelBenchmark] = bench.Name
	labels[factoryv1beta1.LabelUnit] = bench.Spec.UnitRef.Name
	task := &factoryv1beta1.Task{
		ObjectMeta: metav1.ObjectMeta{Namespace: bench.Namespace, Name: name, Labels: labels},
		Spec: factoryv1beta1.TaskSpec{
			Kind:        factoryv1beta1.TaskImplement,
			UnitRef:     bench.Spec.UnitRef,
			AgentRef:    variant.ImplementerRef,
			ReviewerRef: variant.ReviewerRef,
			VerifierRef: variant.VerifierRef,
			Goal:        status.Goals[run.Goal],
			Benchmark: &factoryv1beta1.TaskBenchmarkSpec{BenchmarkRef: factoryv1beta1.LocalRef{Name: bench.Name},
				Variant: run.Variant, Goal: int32(run.Goal), Repetition: int32(run.Repetition),
				Base: bench.Spec.Base},
		},
	}
	if err := controllerutil.SetControllerReference(bench, task, r.Scheme); err != nil {
		return err
	}
	if err := r.Create(ctx, task); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	logf.FromContext(ctx).Info("Created Benchmark Task", "task", name, "variant", run.Variant,
		"goal", run.Goal+1, "repetition", run.Repetition)
	return nil
}

// benchScores are the Score Tasks of the Scorers a Benchmark names, by the
// Task they judge, and the Scorers that exist.
type benchScores struct {
	byTask  map[string][]*factoryv1beta1.Task
	scorers map[string]bool
}

// scoresOf reads the Score Tasks of the Scorers the Benchmark names.
func (r *BenchmarkReconciler) scoresOf(ctx context.Context, bench *factoryv1beta1.Benchmark) (benchScores, error) {
	out := benchScores{byTask: map[string][]*factoryv1beta1.Task{}, scorers: map[string]bool{}}
	for _, ref := range bench.Spec.ScorerRefs {
		var s factoryv1beta1.Scorer
		err := r.Get(ctx, client.ObjectKey{Namespace: bench.Namespace, Name: ref.Name}, &s)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		out.scorers[ref.Name] = true
		var list factoryv1beta1.TaskList
		if err := r.List(ctx, &list, client.InNamespace(bench.Namespace),
			client.MatchingLabels{LabelScorer: ref.Name}); err != nil {
			return out, err
		}
		for i := range list.Items {
			t := &list.Items[i]
			if t.Spec.Score != nil {
				out.byTask[t.Spec.Score.TaskRef.Name] = append(out.byTask[t.Spec.Score.TaskRef.Name], t)
			}
		}
	}
	return out, nil
}

// judged reports whether every Scorer the Benchmark names that exists has
// finished judging task.
func (s benchScores) judged(task string) bool {
	finished := map[string]bool{}
	for _, t := range s.byTask[task] {
		if isFinal(t.Status.Phase) {
			finished[t.Spec.Score.ScorerRef.Name] = true
		}
	}
	for scorer := range s.scorers {
		if !finished[scorer] {
			return false
		}
	}
	return true
}

// cleanUp closes the pull request of each finished Task the Scorers judged and
// deletes its branch, once, and records it in status.cleaned.
func (r *BenchmarkReconciler) cleanUp(ctx context.Context,
	status *factoryv1beta1.BenchmarkStatus, git gitAccess, repo ports.Repository, tasks []factoryv1beta1.Task,
	scores benchScores) error {
	for i := range tasks {
		t := &tasks[i]
		if !isFinal(t.Status.Phase) || slices.Contains(status.Cleaned, t.Name) || !scores.judged(t.Name) {
			continue
		}
		gitCtx, cancel := context.WithTimeout(ctx, defaultGitTimeout)
		if t.Status.PullRequest > 0 {
			if err := git.provider.ClosePullRequest(gitCtx, repo, int(t.Status.PullRequest)); err != nil {
				logf.FromContext(ctx).Info("Could not close a Benchmark Task's pull request", "task", t.Name,
					"error", err.Error())
			}
		}
		branch := t.Status.Branch
		if branch == "" {
			branch = model.TaskBranch(t.Name)
		}
		if has, err := git.provider.HasBranch(gitCtx, repo, branch); err == nil && has {
			if err := git.provider.DeleteBranch(gitCtx, repo, branch); err != nil {
				cancel()
				return err
			}
		}
		cancel()
		status.Cleaned = append(status.Cleaned, t.Name)
	}
	return nil
}

// compare writes each variant's results and the comparison
// (docs/plans/done/harness-choice.md, decisions 8 and 9).
func (r *BenchmarkReconciler) compare(bench *factoryv1beta1.Benchmark, status *factoryv1beta1.BenchmarkStatus,
	tasks []factoryv1beta1.Task, scores benchScores) {
	status.Variants = nil
	results := make([]model.VariantResult, 0, len(bench.Spec.Variants))
	for _, v := range bench.Spec.Variants {
		vs, result := compareVariant(v.Name, tasks, scores)
		status.Variants = append(status.Variants, vs)
		results = append(results, result)
	}
	status.Comparison = model.CompareBenchmark(results)
}

// compareVariant is what the finished Tasks of variant came to: its status,
// and the same numbers as the comparison reads them.
func compareVariant(variant string, tasks []factoryv1beta1.Task,
	scores benchScores) (factoryv1beta1.BenchmarkVariantStatus, model.VariantResult) {
	vs := factoryv1beta1.BenchmarkVariantStatus{Name: variant}
	approved, rounds := 0, 0
	var minutes, costs, tokens []float64
	var runs []model.BenchmarkRoleRun
	criteria := map[[2]string]*model.ScoreCount{}
	var order [][2]string
	for i := range tasks {
		t := &tasks[i]
		if t.Spec.Benchmark == nil || t.Spec.Benchmark.Variant != variant {
			continue
		}
		vs.Tasks++
		if !isFinal(t.Status.Phase) {
			continue
		}
		vs.Finished++
		if t.Status.Phase == factoryv1beta1.TaskApproved {
			approved++
		}
		rounds += int(max(t.Status.Round, 1))
		if t.Status.CompletedAt != nil {
			minutes = append(minutes, t.Status.CompletedAt.Sub(t.CreationTimestamp.Time).Minutes())
		}
		if t.Status.CostMilliUSD > 0 {
			costs = append(costs, float64(t.Status.CostMilliUSD))
		}
		if tk := t.Status.Tokens; tk != nil && tk.RunsWithout == 0 {
			if total := tokenUsage(tk).Total(); total > 0 {
				tokens = append(tokens, float64(total))
			}
		}
		for _, run := range t.Status.Runs {
			runs = append(runs, benchmarkRoleRun(run))
		}
		for _, s := range scores.byTask[t.Name] {
			for _, c := range s.Status.Score.Criteria {
				k := [2]string{s.Spec.Score.ScorerRef.Name, c.Criterion}
				if criteria[k] == nil {
					criteria[k] = &model.ScoreCount{Criterion: c.Criterion}
					order = append(order, k)
				}
				switch c.Verdict {
				case factoryv1beta1.ScorePass:
					criteria[k].Pass++
				case factoryv1beta1.ScoreFail:
					criteria[k].Fail++
				default:
					criteria[k].Unclear++
				}
			}
		}
	}
	result := model.VariantResult{Name: variant, Approval: model.NewRate(approved, int(vs.Finished)),
		Minutes: model.MedianInterval(minutes), CostMilliUSD: model.MedianInterval(costs),
		Tokens: model.MedianInterval(tokens)}
	vs.Approval = benchRate(result.Approval)
	if vs.Finished > 0 {
		vs.MeanRounds = strconv.FormatFloat(float64(rounds)/float64(vs.Finished), 'f', 1, 64)
	}
	vs.Minutes = benchMedian(result.Minutes)
	vs.CostMilliUSD = benchMedian(result.CostMilliUSD)
	vs.Tokens = benchMedian(result.Tokens)
	// Kept from before the intervals, set from the same numbers.
	vs.MedianMinutes = int32(result.Minutes.Median)
	vs.MedianCostMilliUSD = int64(result.CostMilliUSD.Median)
	for _, k := range order {
		c := criteria[k]
		rate := model.NewRate(c.Pass, c.Pass+c.Fail)
		vs.Criteria = append(vs.Criteria, factoryv1beta1.BenchmarkCriterionRate{Scorer: k[0], Criterion: k[1],
			Rate: benchRate(rate), Unclear: int32(c.Unclear)})
		result.Criteria = append(result.Criteria, model.NamedRate{Name: fmt.Sprintf("%s %q", k[0], k[1]), Rate: rate})
	}
	for _, role := range model.BenchmarkRoles(runs) {
		if len(vs.Roles) == maxBenchmarkRoles {
			break
		}
		vs.Roles = append(vs.Roles, factoryv1beta1.BenchmarkRoleStatus{Role: role.Role, Agent: role.Agent,
			Harness: role.Harness, Approach: role.Approach, Model: role.Model, Runs: int32(role.Runs),
			FirstTurnTokens: benchMedian(role.FirstTurn), OverheadTokens: int64(math.Round(role.Overhead)),
			Tokens: benchMedian(role.Tokens)})
		result.FirstTurns = append(result.FirstTurns, model.RoleMedian{Role: role.Role, FirstTurn: role.FirstTurn})
	}
	return vs, result
}

// maxBenchmarkRoles is the most roles a variant's status holds.
const maxBenchmarkRoles = 8

// benchmarkRoleRun is a Task's run as BenchmarkRoles reads it.
func benchmarkRoleRun(run factoryv1beta1.TaskAgentRun) model.BenchmarkRoleRun {
	r := model.BenchmarkRoleRun{Role: run.Role, Agent: run.Agent, Harness: run.Harness, Approach: run.Approach,
		Model: run.Model}
	if c := run.Context; c != nil {
		r.Context = &model.RunContext{FirstTurnTokens: c.FirstTurnTokens, PromptBytes: c.PromptBytes}
	}
	if run.Tokens != nil {
		tk := tokenUsage(run.Tokens)
		r.Tokens = &tk
	}
	return r
}

// tokenUsage is t as the model counts it.
func tokenUsage(t *factoryv1beta1.TokenUsage) model.TokenUsage {
	return model.TokenUsage{Input: t.Input, Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite,
		LargestSession: t.LargestSession, RunsWithout: t.RunsWithout, SessionHandoffs: t.SessionHandoffs}
}

func benchRate(r model.Rate) factoryv1beta1.BenchmarkRate {
	return factoryv1beta1.BenchmarkRate{Of: int32(r.N), Percent: int32(r.Percent), Low: int32(r.Low), High: int32(r.High)}
}

// benchMedian is m in whole units.
func benchMedian(m model.MedianEstimate) factoryv1beta1.BenchmarkMedian {
	return factoryv1beta1.BenchmarkMedian{Of: int32(m.N), Median: int64(math.Round(m.Median)),
		Low: int64(math.Round(m.Low)), High: int64(math.Round(m.High))}
}

func (r *BenchmarkReconciler) pollInterval() time.Duration {
	if r.PollInterval > 0 {
		return r.PollInterval
	}
	return time.Minute
}

// SetupWithManager runs the Benchmark on its own changes, its Tasks', and its
// Scorers' Score Tasks'.
func (r *BenchmarkReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toBenchmarks := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		if name := obj.GetLabels()[LabelBenchmark]; name != "" {
			return []reconcile.Request{requestFor(obj.GetNamespace(), name)}
		}
		if obj.GetLabels()[LabelScorer] == "" {
			return nil
		}
		var benchmarks factoryv1beta1.BenchmarkList
		if err := mgr.GetClient().List(ctx, &benchmarks, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(benchmarks.Items))
		for _, b := range benchmarks.Items {
			reqs = append(reqs, requestFor(b.Namespace, b.Name))
		}
		return reqs
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Benchmark{}).
		Watches(&factoryv1beta1.Task{}, toBenchmarks).
		Named("benchmark").
		Complete(r)
}
