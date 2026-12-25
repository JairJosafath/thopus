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
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The passes over a round's typed files (#809; docs/design.md, "At most three
// passes"): between a plan's acceptance and its application the Problem has it
// made better, one Plan Task a step. internal/model decides the steps; what was
// decided is in status.passes, so a restart, or a new day with a new budget,
// changes none of it.

// roundPasses are the passes of the running or last round, nil when it has none.
func roundPasses(status *factoryv1beta1.ProblemStatus) *factoryv1beta1.ProblemPasses {
	if status.Passes == nil || status.Passes.Round != status.Round {
		return nil
	}
	return status.Passes
}

// passTaskName names the Plan Task of a step, after the round's own.
func passTaskName(roundTask, step string) string { return roundTask + "-" + step }

// planTaskBranch is the branch a Plan Task of a Problem's round pushes to.
func planTaskBranch(task *factoryv1beta1.Task, round int) string {
	return model.PassBranch(round, model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep]))
}

// roundPlan is where the plan is that the round applies: what its passes left,
// or else what its Plan Task pushed.
func roundPlan(status *factoryv1beta1.ProblemStatus, task *factoryv1beta1.Task) (branch, commit string) {
	if passes := roundPasses(status); passes != nil {
		return passes.Branch, passes.Commit
	}
	return model.PlanBranch(int(status.Round)), task.Status.Commit
}

// passRound takes the next step of the round's passes, once its plan is accepted.
// going is true while the round waits for them. task is the round's own, or
// the running step's.
func (r *ProblemReconciler) passRound(ctx context.Context, problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	going bool, err error) {
	status := &problem.Status
	passes := roundPasses(status)
	running := passes != nil && passes.Running != ""
	// A step that would wait for the next day's budget is over: the plan is
	// good enough without it.
	noMoney := running && waitsForDay(task)
	switch {
	case tending(status), passes != nil && passes.Over != "":
		return false, nil
	case running && !isFinal(task.Status.Phase) && !noMoney:
		return true, nil
	case passes == nil && task.Status.Phase != factoryv1beta1.TaskMerged:
		return false, nil
	case passes == nil:
		passes = &factoryv1beta1.ProblemPasses{Round: status.Round, Branch: model.PlanBranch(int(status.Round)),
			Commit: task.Status.Commit}
	}
	passes = passes.DeepCopy()
	if running {
		step, err := r.passStepOver(ctx, problem, passes, task)
		if err != nil {
			return false, err
		}
		if !step.Failed {
			passes.Branch, passes.Commit = planTaskBranch(task, int(status.Round)), task.Status.Commit
		}
		passes.Steps, passes.Running = append(passes.Steps, step), ""
	}
	now, err := r.passTree(ctx, problem, passes.Branch, passes.Commit)
	if err != nil {
		return false, err
	}
	state, err := now.state()
	if roundPasses(status) == nil {
		if err != nil {
			// What main had wrong already refuses no plan, and is nothing to build a pass on.
			logf.FromContext(ctx).Info("Skipped the passes of Problem round", "round", status.Round, "reason", err.Error())
			return false, nil
		}
		if now.merged || len(state.Changed()) == 0 {
			// A release without passes began to apply this round, or there is
			// nothing in it for a pass.
			return false, nil
		}
	}
	if err != nil {
		return false, err
	}
	facts, reading, err := r.passFacts(ctx, problem, passes, state, now)
	if err != nil {
		return false, err
	}
	next, over := model.NextPassStep(facts)
	if noMoney {
		next, over = "", "the day's budget is spent"
	}
	if next != "" && problem.Spec.Paused {
		// A paused Problem starts no planner; the pass waits for the resume.
		return true, nil
	}
	passes.Running, passes.Over = string(next), over
	if next == "" {
		if err := r.leaveQuestions(ctx, problem, passes, state, reading, now); err != nil {
			return false, err
		}
	}
	return next != "", r.recordPass(ctx, problem, orig, passes, task, noMoney)
}

// recordPass writes what was decided, and only then makes the next step's Task,
// or takes away that of a step the budget ended, which would run tomorrow for a
// plan that is applied by then.
func (r *ProblemReconciler) recordPass(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	passes *factoryv1beta1.ProblemPasses, task *factoryv1beta1.Task, noMoney bool) error {
	problem.Status.Passes = passes
	if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
		return err
	}
	*orig = *problem.DeepCopy()
	log := logf.FromContext(ctx)
	if passes.Running != "" {
		log.Info("Started a pass of Problem round", "round", passes.Round, "pass", model.PassOf(model.PassStep(passes.Running)),
			"step", passes.Running)
		return r.ensureRoundTask(ctx, problem)
	}
	log.Info("Ended the passes of Problem round", "round", passes.Round, "steps", len(passes.Steps), "reason", passes.Over)
	if noMoney {
		return client.IgnoreNotFound(r.Delete(ctx, task))
	}
	return nil
}

// passTree is a plan on its branch, with main's context.
type passTree struct {
	plan scaffold.Tree
	// main is main's plan/ and context/, and head the commit they were read at.
	main scaffold.Tree
	head string
	// merged says main holds the plan already.
	merged bool
}

func (r *ProblemReconciler) passTree(ctx context.Context, problem *factoryv1beta1.Problem, branch, commit string) (*passTree, error) {
	plan, ok, err := r.readPlan(ctx, problem, branch, commit)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("branch %s is not at the accepted plan %s", branch, commit)
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return nil, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	main, head, err := provider.ReadFiles(gitCtx, provider.Repository(model.ProblemRepository(problem.Name)),
		ports.DefaultBranch, []string{model.ContextDir + "/", model.PlanDir + "/"})
	if err != nil {
		return nil, err
	}
	return &passTree{plan: plan, main: main, head: head, merged: planMerged(plan, main)}, nil
}

// files are the plan's files and main's context, by path, as the runner reads them.
func (t *passTree) files() map[string]string {
	files := planFiles(t.plan)
	for p, f := range t.main {
		if strings.HasPrefix(p, model.ContextDir+"/") {
			files[p] = string(f.Data)
		}
	}
	return files
}

func (t *passTree) state() (model.PassState, error) { return model.ReadPassState(t.files()) }

// passStepOver is a step that is over, as the operator sees it: what an agent
// says of its own work counts for nothing.
func (r *ProblemReconciler) passStepOver(ctx context.Context, problem *factoryv1beta1.Problem, passes *factoryv1beta1.ProblemPasses,
	task *factoryv1beta1.Task) (factoryv1beta1.ProblemPassStep, error) {
	step := model.PassStep(passes.Running)
	out := factoryv1beta1.ProblemPassStep{Step: string(step), Pass: int32(model.PassOf(step)),
		CostMilliUSD: task.Status.CostMilliUSD, RunsWithoutCost: task.Status.RunsWithoutCost,
		Tokens: task.Status.Tokens.DeepCopy()}
	if task.Status.Phase != factoryv1beta1.TaskMerged {
		out.Failed = true
		return out, nil
	}
	before, err := r.passTree(ctx, problem, passes.Branch, passes.Commit)
	if err != nil {
		return out, err
	}
	was, err := before.state()
	if err != nil {
		return out, err
	}
	after, err := r.passTree(ctx, problem, planTaskBranch(task, int(passes.Round)), task.Status.Commit)
	if err != nil {
		return out, err
	}
	is, err := after.state()
	if err != nil {
		return out, err
	}
	gaps := is.Gaps()
	for _, g := range was.Gaps() {
		if !slices.Contains(gaps, g) {
			out.Closed++
		}
	}
	out.Changed = len(model.ChangedTyped(was.After, is.After)) > 0
	if step.ReadsFresh() {
		items, _, err := is.Items(after.files())
		if err != nil {
			return out, err
		}
		out.Found = int32(len(items))
	}
	return out, nil
}

// passFacts is what the next step depends on, and the last reading while no
// pass has worked it in.
func (r *ProblemReconciler) passFacts(ctx context.Context, problem *factoryv1beta1.Problem, passes *factoryv1beta1.ProblemPasses,
	state model.PassState, now *passTree) (facts model.PassFacts, reading model.Reading, err error) {
	facts = model.PassFacts{Typed: true, Gaps: len(state.Gaps()), Lookups: len(state.Lookups())}
	unread := false
	for _, s := range passes.Steps {
		step := model.PassStep(s.Step)
		facts.Done = append(facts.Done, model.PassStepDone{Step: step, Failed: s.Failed, Closed: int(s.Closed), Changed: s.Changed})
		if !s.Failed {
			unread = step.ReadsFresh()
		}
	}
	if unread {
		var items []model.PassItem
		if items, reading, err = state.Items(now.files()); err != nil {
			return facts, reading, err
		}
		facts.Items = len(items)
	}
	tasks, err := appTasks(ctx, r.Client, problem)
	if err != nil {
		return facts, reading, err
	}
	budget, _ := dailyBudget(problem, tasks, r.now())
	facts.NoMoney = budget.Spent()
	return facts, reading, nil
}

// leaveQuestions puts what the last reading found, and no pass worked in, in the
// plan as questions with an assumption, on a branch of their own.
func (r *ProblemReconciler) leaveQuestions(ctx context.Context, problem *factoryv1beta1.Problem, passes *factoryv1beta1.ProblemPasses,
	state model.PassState, reading model.Reading, now *passTree) error {
	left := model.LeftoverQuestions(state.After, state.Units, reading.Findings, int(problem.Status.Round))
	if len(left) == 0 {
		return nil
	}
	tree := maps.Clone(now.plan)
	for _, f := range left {
		tree[path.Join(model.PlanContextDir, f.Name+".md")] = scaffold.File{Data: []byte(f.Text)}
	}
	refusals, err := r.refusePlan(ctx, problem, tree, contextOf(now.plan))
	if err != nil {
		return err
	}
	if refusals != "" {
		logf.FromContext(ctx).Info("Left out the questions of the last reading", "round", problem.Status.Round, "reason", firstLine(refusals))
		return nil
	}
	var removes []string
	for p := range now.main {
		if _, ok := tree[p]; !ok && strings.HasPrefix(p, model.PlanDir+"/") {
			removes = append(removes, p)
		}
	}
	slices.Sort(removes)
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	branch := model.PassBranch(int(problem.Status.Round), "assumed")
	commit, err := provider.PushBranch(gitCtx, provider.Repository(model.ProblemRepository(problem.Name)), now.head, branch, tree,
		removes, fmt.Sprintf("Go on with an assumption for what the last reading of round %d found\n", problem.Status.Round), problemAuthor())
	if err != nil {
		return err
	}
	passes.Branch, passes.Commit = branch, commit
	return nil
}

// refusePass says why a step's plan can't stand, though it is right as a plan.
func (r *ProblemReconciler) refusePass(ctx context.Context, problem *factoryv1beta1.Problem, step model.PassStep, tree scaffold.Tree) (
	string, error) {
	passes := roundPasses(&problem.Status)
	if passes == nil {
		return "", fmt.Errorf("round %d has no passes, and a Task for one", problem.Status.Round)
	}
	before, err := r.passTree(ctx, problem, passes.Branch, passes.Commit)
	if err != nil {
		return "", err
	}
	after := &passTree{plan: tree, main: before.main}
	if _, asks := tree[model.PlanNeedsInputFile]; asks {
		return model.PlanNeedsInputFile + ": a pass doesn't stop for the person; write a question file with an assume:", nil
	}
	state, err := after.state()
	if err != nil {
		return err.Error(), nil
	}
	was, err := before.state()
	if err != nil {
		return "", err
	}
	if step.ReadsFresh() {
		if _, _, err := state.Items(after.files()); err != nil {
			return err.Error(), nil
		}
		rest := maps.Clone(tree)
		delete(rest, model.PlanFindingsFile)
		old := maps.Clone(before.plan)
		delete(old, model.PlanFindingsFile)
		if !maps.Equal(planFiles(rest), planFiles(old)) {
			return "a reader changes no file of the plan", nil
		}
		return "", nil
	}
	if step == model.StepLookUp {
		return refuseLookUp(before.plan, tree), nil
	}
	if step != model.StepAsk {
		return "", nil
	}
	items, _, err := was.Items(before.files())
	if err != nil {
		return "", err
	}
	answers, err := model.ParsePassAnswers(string(tree[model.PlanAnswersFile].Data))
	if err != nil {
		return err.Error(), nil
	}
	return model.RefusalText(model.CheckPassAnswers(items, answers, model.PassPlans{Before: planFiles(before.plan),
		After: planFiles(tree), Context: state.After, Units: state.Units, Brought: state.Changed()})), nil
}

// refuseLookUp says why a look-up's plan can't stand: it changes only what is known.
func refuseLookUp(before, after scaffold.Tree) string {
	rest := func(tree scaffold.Tree) map[string]string {
		files := planFiles(tree)
		maps.DeleteFunc(files, func(p, _ string) bool {
			return strings.HasPrefix(p, model.PlanContextDir+"/") || p == model.PlanChangesFile || p == model.PlanLookupsFile
		})
		return files
	}
	if !maps.Equal(rest(before), rest(after)) {
		return "looking something up changes only the context"
	}
	return ""
}

// contextOf are the context files of a plan; none when they can't be read, which
// its check says.
func contextOf(tree scaffold.Tree) []model.ContextFile {
	files, _ := model.ParseContextDir(planFiles(tree), model.PlanContextDir)
	return files
}

// confirmedFacts are the files of a step's plan that may say checked: what the
// plan before it held was accepted already, and thopus-agent itself wrote what a
// look-up brings, once a second session had confirmed it (#810). No other
// step's agent can say it.
func (r *ProblemReconciler) confirmedFacts(ctx context.Context, problem *factoryv1beta1.Problem, step model.PassStep,
	tree scaffold.Tree) ([]model.ContextFile, error) {
	passes := roundPasses(&problem.Status)
	switch {
	case step == "" || passes == nil:
		return nil, nil
	case step == model.StepLookUp:
		return contextOf(tree), nil
	}
	before, err := r.passTree(ctx, problem, passes.Branch, passes.Commit)
	if err != nil {
		return nil, err
	}
	return contextOf(before.plan), nil
}

// addPasses adds what a round's passes cost and used to its entry in the history.
func addPasses(entry *factoryv1beta1.ProblemRound, passes *factoryv1beta1.ProblemPasses) {
	for _, s := range passes.Steps {
		entry.Passes = max(entry.Passes, s.Pass)
		entry.CostMilliUSD += s.CostMilliUSD
		entry.RunsWithoutCost += s.RunsWithoutCost
		if s.Tokens != nil {
			entry.Tokens = addTokens(entry.Tokens, model.TokenUsage(*s.Tokens))
		}
	}
}

// recordQuestions keeps the open questions of main's context for the person,
// each since a round first left it open.
func recordQuestions(status *factoryv1beta1.ProblemStatus, merged []model.ContextFile, now time.Time) {
	files := ontology.Files{}
	for _, f := range merged {
		files[model.ContextFilePath(f.Name)] = f.Text
	}
	asked, _ := model.QuestionsForPerson(merged, ontology.UnitsNamedIn(files))
	before := status.Questions
	status.Questions = nil
	for _, q := range asked {
		since := metav1.NewTime(now)
		if i := slices.IndexFunc(before, func(b factoryv1beta1.ProblemNeedsYou) bool { return b.Name == q.Name }); i >= 0 && before[i].Since != nil {
			since = *before[i].Since
		}
		status.Questions = append(status.Questions, factoryv1beta1.ProblemNeedsYou{Kind: q.Kind, Name: q.Name,
			Question: model.Clip(q.Question, 1000), Recommend: model.Clip(q.Recommend, 1000), Why: q.Why, Since: &since})
	}
}

// openQuestions are the status.needsYou items of the open questions.
func openQuestions(problem *factoryv1beta1.Problem) []model.NeedsYou {
	out := make([]model.NeedsYou, 0, len(problem.Status.Questions))
	for _, q := range problem.Status.Questions {
		n := model.NeedsYou{Kind: q.Kind, Name: q.Name, Question: q.Question, Recommend: q.Recommend, Why: q.Why}
		if q.Since != nil {
			n.Since = q.Since.Time
		}
		out = append(out, n)
	}
	return out
}
