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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// roundApply is one reconcile's work on applying a round.
type roundApply struct {
	problem, orig *factoryv1beta1.Problem
	round         string
	// made are the objects this reconcile created, which the cache may not
	// show yet.
	made []factoryv1beta1.ProblemObject
	// released are the Units the round releases.
	released map[string]bool
	// took and skipped count the reviewers' suggestions the round answered.
	took, skipped int
	// unanswered say what the operator found of the suggestions the plan
	// answered missing.
	unanswered []string
	// retried and closed count the failed issues the round answered.
	retried, closed int
	// refused are the closes of failed issues the Git host refused, as
	// "unit#3 (waits on #4)".
	refused []string
	// uses holds what the round's uses: issues wait for, filled once a
	// reconcile (problem_uses.go).
	uses *usesLookup
	// usesWaits say which filed issues wait for a used app's module.
	usesWaits []string
	// problemChecked says the run's Problem was checked against the API server's,
	// as it is once before an issue is filed (checkProblemCurrent).
	problemChecked bool
	// catalog and bundles are the namespace's installed catalog and Bundles,
	// for the round's summary.
	catalog []model.CatalogEntry
	bundles []model.Bundle
	// answers are the plan's answers to the round's requests, and requests
	// the requests the round took, so each issue filed for one links it
	// back (#161).
	answers  []model.RequestAnswer
	requests []model.Request
	// context is main's, with the round's changes in it, which the issues are
	// cut from (#813).
	context model.ContextReading
}

// roundTook are the requests the running round took.
func roundTook(status *factoryv1beta1.ProblemStatus) []model.Request {
	var out []model.Request
	for _, req := range modelRequests(status.Requests) {
		if req.Round == int(status.Round) {
			out = append(out, req)
		}
	}
	return out
}

// issueRequests are the requests the round took that issue n of its plan was
// filed for.
func (run *roundApply) issueRequests(n int) []model.Request {
	return model.IssueRequests(run.answers, run.requests, n)
}

// applyRound applies the plan the Problem accepted (B8), in order and each step
// idempotent, so a restart applies the rest: the story objects, then for each
// Unit the round waits for, once it is Ready, a new one's Crew and the
// round's issues for it, and last the plan merged into the problem repository's main.
func (r *ProblemReconciler) applyRound(ctx context.Context, problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	ctrl.Result, error) {
	if tending(&problem.Status) && !plannedOutside(task) {
		return r.applyTend(ctx, problem, orig, task)
	}
	accepted, err := r.acceptedPlan(ctx, problem, task) // before anything is written
	if err != nil || accepted == nil {
		return ctrl.Result{}, err
	}
	commit, tree, plan := accepted.commit, accepted.tree, accepted.plan
	if err := r.recordParts(ctx, problem, plan); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.asksWhole(ctx, problem, &plan); err != nil {
		return ctrl.Result{}, err
	}
	if plan.NeedsInput != "" {
		return ctrl.Result{}, r.stopOrDraft(ctx, problem, orig, task, plan)
	}
	if err := r.needAgents(ctx, problem, "implementer", "reviewer"); err != nil {
		return ctrl.Result{}, err
	}
	current, err := r.currentModel(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	var merged bool
	if current.Context, merged, err = r.mainContext(ctx, problem, tree); err != nil {
		return ctrl.Result{}, err
	}
	if roundPasses(&problem.Status) != nil {
		// The passes let through what says checked (confirmedFacts).
		current.Confirmed, current.InPasses = plan.Context, true
	}
	if merged {
		// An earlier reconcile of this round made them.
		plan.ContextChanges = nil
	}
	if missing := model.MissingCatalog(plan, current); len(missing) > 0 {
		return ctrl.Result{}, errNeedsInput{fmt.Sprintf("The plan of round %d needs %s, missing in namespace %s: "+
			"install it, so the Problem can apply the round", problem.Status.Round, strings.Join(missing, ", "), problem.Namespace)}
	}
	// The namespace may have changed since the plan was checked: someone made
	// an object of the same name, or one the plan doesn't keep. What this
	// round applied already is in the plan as it is, so a restart passes.
	// A spec.parallel set since the plan was checked wins over its
	// parallel.yaml anyway, so it doesn't fail the round.
	current.SpecParallel = 0
	if refusals := accepted.check(plan, current); len(refusals) > 0 {
		r.endRoundFailed(ctx, problem, task,
			"the plan no longer fits the namespace: "+model.RefusalText(refusals))
		return ctrl.Result{}, nil
	}

	// The layout gives the new Units the plan leaves without a place theirs.
	plan = model.LayOut(plan, current)
	if err := r.applyParallel(ctx, problem, plan); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "setting the Crews' parallel", err)
	}
	run := &roundApply{problem: problem, orig: orig, round: strconv.Itoa(int(problem.Status.Round)),
		catalog: current.Catalog, bundles: current.Bundles, answers: plan.Requests,
		requests: roundTook(&problem.Status)}

	if len(plan.Domains) > 0 && len(current.Domains) == 0 {
		// The Units scaffold with their Problem's Domains (#1760): the
		// status records them before the round makes any Unit.
		problem.Status.Domains = slices.Clone(plan.Domains)
		if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
			return ctrl.Result{}, err
		}
		*orig = *problem.DeepCopy()
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	created, err := r.applyUnits(ctx, run, plan, current)
	if err != nil {
		return ctrl.Result{}, err
	}
	released, err := r.releasedUnits(ctx, problem, plan)
	if err != nil {
		return ctrl.Result{}, err
	}
	run.released = released
	// The plan, the context and each Unit's slice go to main, and each Unit
	// names its slice in its status, before a Crew is made or an issue
	// filed: a Unit's first Task reads its status.context once, when it
	// makes its sandbox (#502, the flaky #501 spec). Merging again on a
	// later reconcile changes nothing.
	if run.context, err = r.mergePlan(ctx, problem, tree, commit, model.PlanContextUnits(plan, current)); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "merging the plan", err)
	}
	waiting, err := r.finishUnits(ctx, run, model.RoundUnits(created, plan.Issues), created, plan.Issues)
	if err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "making the Crews and filing the issues", err)
	}
	if len(waiting) > 0 || len(run.usesWaits) > 0 {
		setCondition(&problem.Status.Conditions, problem.Generation, factoryv1beta1.ConditionPlanned, metav1.ConditionFalse,
			"Applying", roundWaitMessage(int(problem.Status.Round), waiting, run.usesWaits))
		return ctrl.Result{RequeueAfter: r.needsInputRecheck()}, nil
	}
	// A Unit the plan releases that the round neither made nor files
	// issues for still gets releases on its Crew.
	for _, name := range plan.Releases {
		if err := r.releaseCrew(ctx, problem, name); err != nil {
			return ctrl.Result{}, r.applyFailed(ctx, problem, "turning on the releases of Crew "+name, err)
		}
	}
	if run.took, run.skipped, err = r.answerSuggestions(ctx, run, plan.Answers); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "answering the reviewers' suggestions", err)
	}
	if err := r.adoptStrayWork(ctx, run); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "putting the released apps' work in their first release", err)
	}
	if err := r.answerFailedAndRequests(ctx, run, plan); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, r.roundApplied(ctx, run, task, plan)
}

// applyUnits makes and changes the plan's Units, with its reshapes recorded
// first, so a restart carries on what it started, and applied after
// (docs/plans/done/reshape.md). It returns the Units the round made.
func (r *ProblemReconciler) applyUnits(ctx context.Context, run *roundApply, plan model.Plan,
	current model.CurrentModel) ([]string, error) {
	// A stale Problem's round may be over, and a Unit's checks set by hand
	// since: applying it again would write over them (#813).
	if err := r.checkProblemCurrent(ctx, run); err != nil {
		return nil, err
	}
	if err := r.recordReshapes(ctx, run, plan, current); err != nil {
		return nil, err
	}
	var created []string
	for _, o := range model.ApplyOrder(plan.Objects) {
		isNew, err := r.applyObject(ctx, run, o)
		if err != nil {
			return nil, r.applyFailed(ctx, run.problem, "at "+o.Ref().String(), err)
		}
		if o.Kind == model.KindUnit && (isNew || r.madeByRound(ctx, run, o.Name)) {
			created = append(created, o.Name)
		}
	}
	if err := r.applyReshapes(ctx, run, model.GoingReshapes(plan, current), current.Objects); err != nil {
		return nil, r.applyFailed(ctx, run.problem, "reshaping the Units", err)
	}
	return created, nil
}

// answerFailedAndRequests answers the failed issues the plan answers and
// records its answers to the round's requests, saying where it stopped.
func (r *ProblemReconciler) answerFailedAndRequests(ctx context.Context, run *roundApply, plan model.Plan) error {
	var err error
	if run.retried, run.closed, run.refused, err = r.answerFailedRemembering(ctx, run.problem, run.orig,
		plan.FailedAnswers); err != nil {
		return r.applyFailed(ctx, run.problem, "answering the failed issues", err)
	}
	if err := r.answerRequests(ctx, run, plan); err != nil {
		return r.applyFailed(ctx, run.problem, "recording the requests' answers", err)
	}
	return nil
}

// applyFailed says why applying the round stopped, so the Problem never looks
// busy without a reason (#371): its Planned condition, reason ApplyFailed,
// names where and the error, and an ApplyFailed Event says it once per
// message, once the status that records it is written (#532). It returns err, wrapped, for the reconcile to try again; the
// Problem stays Applying until a try gets past it. The operator's own
// NeedsInput and a stale Problem are left to finishReconcile. A tending
// round says it in the Event alone and leaves Planned as it is.
func (r *ProblemReconciler) applyFailed(ctx context.Context, problem *factoryv1beta1.Problem, where string, err error) error {
	_, needsInput := needsInputSentence(err)
	if _, waits := errors.AsType[errWaitsForRemoval](err); waits || needsInput || errors.Is(err, errStaleProblem) {
		return err
	}
	message := model.Clip(fmt.Sprintf("Round %d could not be applied %s: %v. The operator tries again.",
		problem.Status.Round, where, err), 1000)
	if tending(&problem.Status) {
		// A tending round leaves the Planned condition the last prompt
		// round's; its Event says why it stopped.
		logf.FromContext(ctx).Info("Could not apply the tending round", "round", problem.Status.Round, "where", where,
			"error", err.Error())
		r.event(problem, corev1.EventTypeWarning, eventApplyFailed, "Apply", message)
		return fmt.Errorf("applying tending round %d %s: %w", problem.Status.Round, where, err)
	}
	cond := meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionPlanned)
	if cond == nil || cond.Reason != model.ReasonApplyFailed || cond.Message != message {
		logf.FromContext(ctx).Info("Could not apply the round", "round", problem.Status.Round, "where", where,
			"error", err.Error())
		// The condition is decided from a read that may be stale: the Event
		// waits for the status write that records it, which the optimistic
		// lock refuses to a stale read, so it goes once per message (#532).
		r.eventAfterStatusWrite(ctx, problem, corev1.EventTypeWarning, eventApplyFailed, "Apply", message)
	}
	setCondition(&problem.Status.Conditions, problem.Generation, factoryv1beta1.ConditionPlanned, metav1.ConditionFalse,
		model.ReasonApplyFailed, message)
	return fmt.Errorf("applying round %d %s: %w", problem.Status.Round, where, err)
}

// madeByRound reports whether the Unit carries this round's label: a
// restart finds the Units an earlier reconcile created.
func (r *ProblemReconciler) madeByRound(ctx context.Context, run *roundApply, name string) bool {
	var c factoryv1beta1.Unit
	if err := r.Get(ctx, client.ObjectKey{Namespace: run.problem.Namespace, Name: name}, &c); err != nil {
		return false
	}
	return c.Labels[factoryv1beta1.LabelProblem] == run.problem.Name && c.Labels[factoryv1beta1.LabelProblemRound] == run.round
}

// finishUnits gives each of names that is Ready its Crew, when the round
// created it, then files the round's issues of the Ready ones. It returns the
// ones that aren't Ready yet.
func (r *ProblemReconciler) finishUnits(ctx context.Context, run *roundApply, names, created []string,
	issues []model.PlanIssue) ([]string, error) {
	var waiting []string
	ready := map[string]*factoryv1beta1.Unit{}
	for _, name := range names {
		var c factoryv1beta1.Unit
		err := r.Get(ctx, client.ObjectKey{Namespace: run.problem.Namespace, Name: name}, &c)
		if apierrors.IsNotFound(err) {
			waiting = append(waiting, "Unit "+name)
			continue
		}
		if err != nil {
			return nil, err
		}
		if c.Status.Phase != factoryv1beta1.UnitReady {
			waiting = append(waiting, fmt.Sprintf("Unit %s (%s%s)", name, c.Status.Phase, failedWhy(&c)))
			continue
		}
		if !madeWhereNamed(&c) {
			// A move's new place is scaffolded before its issues are filed there.
			waiting = append(waiting, fmt.Sprintf("Unit %s (moving to %s)", name, c.PlaceString()))
			continue
		}
		if slices.Contains(created, name) {
			if err := r.ensureCrew(ctx, run, &c); err != nil {
				return nil, fmt.Errorf("making the Crew of %s: %w", name, err)
			}
		}
		if run.released[name] {
			if err := r.releaseCrew(ctx, run.problem, name); err != nil {
				return nil, fmt.Errorf("turning on the releases of Crew %s: %w", name, err)
			}
		}
		ready[name] = &c
	}
	return waiting, r.fileIssues(ctx, run, ready, issues)
}

// failedWhy says why a Failed Unit stopped, from its failing condition,
// so the Problem's wait message names it and the reader needn't open the
// Unit (#1941): ": UnpinnedRef, Framework x: ..." after the phase. The
// round keeps waiting: a fix to the Unit lets it go on. Any other phase
// gets "".
func failedWhy(c *factoryv1beta1.Unit) string {
	if c.Status.Phase != factoryv1beta1.UnitFailed {
		return ""
	}
	for _, cond := range c.Status.Conditions {
		if cond.Status != metav1.ConditionFalse {
			continue
		}
		if cond.Message == "" {
			return ": " + cond.Reason
		}
		return ": " + cond.Reason + ", " + model.Clip(cond.Message, 300)
	}
	return ""
}

// applyObject creates a plan's Unit the namespace doesn't have, labelled
// with the Problem and the round (B8): its controller makes the Problem its
// owner. Or it brings an existing one's text, checks, connectorRefs and uses
// up to date. It reports whether it
// is new: created now, or so recently the cache doesn't show it.
func (r *ProblemReconciler) applyObject(ctx context.Context, run *roundApply, o model.PlanObject) (bool, error) {
	desired, err := modelfacts.StoryObject(run.problem.Namespace, run.problem.Name, o)
	if err != nil {
		return false, err
	}
	existing, ok := desired.DeepCopyObject().(client.Object)
	if !ok {
		return false, fmt.Errorf("copying %s", o.Ref())
	}
	err = r.Get(ctx, client.ObjectKeyFromObject(desired), existing)
	if apierrors.IsNotFound(err) {
		desired.SetLabels(map[string]string{
			factoryv1beta1.LabelProblem: run.problem.Name, factoryv1beta1.LabelProblemRound: run.round,
		})
		err := r.Create(ctx, desired)
		if err != nil && !apierrors.IsAlreadyExists(err) {
			return false, err
		}
		// Made now, or by an earlier reconcile of this round the cache doesn't
		// show yet: either way the round made it, and Status.Created names it
		// through run.made (#1870).
		run.made = append(run.made, factoryv1beta1.ProblemObject{Kind: o.Kind, Name: o.Name})
		if err == nil {
			logf.FromContext(ctx).Info("Created story object", "kind", o.Kind, "name", o.Name, "round", run.round)
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	orig, _ := existing.DeepCopyObject().(client.Object)
	modelfacts.CopyStoryText(existing, desired)
	if equality.Semantic.DeepEqual(existing, orig) {
		return false, nil
	}
	if err := r.Patch(ctx, existing, client.MergeFrom(orig)); err != nil {
		return false, err
	}
	before, _ := orig.(*factoryv1beta1.Unit)
	if c, ok := existing.(*factoryv1beta1.Unit); ok && before != nil && c.Spec.Checks != before.Spec.Checks {
		logf.FromContext(ctx).Info("Set the Unit's checks from the plan", "unit", o.Name,
			"from", before.Spec.Checks, "checks", c.Spec.Checks, "round", run.round)
	}
	logf.FromContext(ctx).Info("Updated story text", "kind", o.Kind, "name", o.Name, "round", run.round)
	return false, nil
}

// ensureCrew makes the Crew of a Unit the round created (B9): named
// after it, with the Problem's implementer and reviewer, as many Tasks at a time
// as the Problem says (problemParallel), its approval rules and task budget
// (setCrewDefaults, #736), the rules a split's part inherits (splitRules), and
// releases on only when the round releases the Unit (R4, R5). An existing Crew
// of that name is left alone here; syncParallel keeps the parallel and the defaults of one the
// Problem made, and syncPaused its pause.
func (r *ProblemReconciler) ensureCrew(ctx context.Context, run *roundApply, c *factoryv1beta1.Unit) error {
	problem := run.problem
	crew := &factoryv1beta1.Crew{
		ObjectMeta: metav1.ObjectMeta{Namespace: c.Namespace, Name: c.Name, Labels: map[string]string{
			factoryv1beta1.LabelProblem: problem.Name, factoryv1beta1.LabelProblemRound: run.round,
		}},
		Spec: factoryv1beta1.CrewSpec{
			UnitRef:     factoryv1beta1.LocalRef{Name: c.Name},
			Implementer: problem.Spec.Agents.Implementer,
			Reviewer:    problem.Spec.Agents.Reviewer,
			Parallel:    problemParallel(problem),
			// Written every reconcile too (syncParallel), as parallel is.
			ReleaseCadence: problemCadence(problem),
		},
	}
	setCrewDefaults(crew, problem)
	if run.released[c.Name] {
		releaseSpec(&crew.Spec)
		problemTarget(crew, problemRelease(problem, c.Name))
	}
	if problem.Spec.Paused {
		// A round that was running when the Problem paused makes its Crews
		// paused, so none starts a Task before syncPaused reaches it.
		markPaused(crew, problem.Spec.PauseRuns)
	}
	err := r.Get(ctx, client.ObjectKeyFromObject(crew), &factoryv1beta1.Crew{})
	if err == nil {
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	if crew.Spec.InheritedApproval, err = r.splitRules(ctx, problem, crew); err != nil {
		return err
	}
	if err := r.Create(ctx, crew); err != nil {
		return client.IgnoreAlreadyExists(err)
	}
	run.made = append(run.made, factoryv1beta1.ProblemObject{Kind: kindCrew, Name: crew.Name})
	logf.FromContext(ctx).Info("Created Crew", "crew", crew.Name, "round", run.round)
	return nil
}

// issueRepo is a Unit's repository as this reconcile files issues in it:
// its labels made and its open issues listed once.
type issueRepo struct {
	provider ports.Issues
	repo     ports.Repository
	open     []ports.Issue
	// minor and patch are the IDs of the milestones the round's other work and
	// its fixes go into, once an issue needs each.
	minor, patch int64
	// later is the Later milestone's ID, once a by-hand issue needs it.
	later int64
}

// fileIssues files the round's issues of the Ready Units in their
// repositories (B11), blockers first: status/ready, each body ending with its
// marker, when the round releases the Unit, a fix in the patch release
// right after the release in progress and any other work in the round's
// release milestone (R6, plans/done/fixes-patch-next.md F6), and else in none. A
// by-hand issue, a person's work, is labelled status/needs-human instead, in
// the Later milestone, and never ready. An issue with after: is filed only
// once each issue it names is filed and recorded; until then it waits with the
// Unit that isn't Ready. It is filed without status/ready, made to
// depend in the Git host on each of them, across repositories, and only then
// labelled ready, so no Crew picks it up before its order is there. An issue
// with uses: is filed the same way, and readied, with a line pinning each used
// module, only once each app it uses has published one; until then it is
// filed but not recorded, and run.usesWaits says what it waits for. An issue
// already filed is found by its marker among the open issues, so a restart
// files no duplicate and finishes what it left. Each is recorded in the
// Problem's status once done, and the round stops (errStaleProblem, requeue) when
// the API server's Problem is newer than the one the run read, so an issue is
// never filed from a copy that lacks a record, a closed one included.
func (r *ProblemReconciler) fileIssues(ctx context.Context, run *roundApply, ready map[string]*factoryv1beta1.Unit,
	issues []model.PlanIssue) error {
	repos := map[string]*issueRepo{}
	for _, issue := range model.FilingOrder(issues) {
		c := ready[issue.Unit]
		if c == nil || run.filed(issue.N) != nil {
			continue // its Unit isn't Ready, or it is filed and recorded, maybe closed since
		}
		blockers := model.IssueBlockers(issues, issue.N)
		var buildsOn []model.BuildsOn
		for _, m := range blockers {
			if b := run.filed(m); b != nil {
				buildsOn = append(buildsOn, model.BuildsOn{Repository: b.Repository, Number: int(b.Number),
					Title: b.Title})
			}
		}
		if len(buildsOn) < len(blockers) {
			continue // a blocker isn't filed: it waits with its Unit
		}
		uses, err := r.usedPackages(ctx, run, issues, issue)
		if err != nil {
			return fmt.Errorf("reading the modules issue %d of %s uses: %w", issue.N, c.Name, err)
		}
		if err := r.fileIssue(ctx, run, repos, c, issues, issue, buildsOn, uses); err != nil {
			return fmt.Errorf("filing issue %d of %s: %w", issue.N, c.Name, err)
		}
	}
	return nil
}

// filed returns the Problem's record of the round's issue n, or nil when it
// isn't recorded.
func (run *roundApply) filed(n int) *factoryv1beta1.ProblemIssue {
	status := &run.problem.Status
	i := slices.IndexFunc(status.Issues, func(i factoryv1beta1.ProblemIssue) bool {
		return i.Round == status.Round && int(i.N) == n
	})
	if i < 0 {
		return nil
	}
	return &status.Issues[i]
}

// fileIssue files one of the round's issues, or finds it by its marker, then
// makes it depend on what it builds on and labels it ready, and records it.
func (r *ProblemReconciler) fileIssue(ctx context.Context, run *roundApply, repos map[string]*issueRepo,
	c *factoryv1beta1.Unit, issues []model.PlanIssue, issue model.PlanIssue, buildsOn []model.BuildsOn,
	uses usedPackages) error {
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	ir := repos[c.Name]
	if ir == nil {
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
		if err != nil {
			return err
		}
		provider = forUnit(provider, c)
		repo, err := unitRepository(provider, c)
		if err != nil {
			return err
		}
		labels := problemIssueLabels(model.IssuesFor(issues, c.Name))
		if run.released[c.Name] && problemModelCadence(run.problem).Cuts() {
			labels = append(labels, cadenceIssueLabels()...)
		}
		if err := provider.EnsureLabels(gitCtx, repo, labels); err != nil {
			return err
		}
		open, err := provider.ListIssues(gitCtx, repo, "")
		if err != nil {
			return err
		}
		ir = &issueRepo{provider: provider, repo: repo, open: open}
		repos[c.Name] = ir
	}
	problem, round := run.problem, int(run.problem.Status.Round)
	provider, repo := ir.provider, ir.repo
	issue, err := run.context.CutIssue(issue, problemRepository(problem), problem.Status.ContextCommit)
	if err != nil {
		return err
	}
	byHand := model.IsByHand(issue.Labels)
	// Filed, but not recorded before a restart: found by its marker.
	i := slices.IndexFunc(ir.open, func(o ports.Issue) bool {
		return model.HasIssueMarker(o.Body, problem.Name, round, issue.N)
	})
	var filed ports.Issue
	if i >= 0 {
		filed = ir.open[i]
	} else {
		// The cached Problem can lag the status an earlier reconcile wrote, and
		// a closed issue isn't among the open ones (#501); a newer status may
		// have ended the round (#199): nothing is filed from a stale copy.
		if !run.problemChecked {
			if err := r.checkProblemCurrent(ctx, run); err != nil {
				return err
			}
			run.problemChecked = true
		}
		milestone, err := issueMilestone(gitCtx, run, ir, c.Name, issue)
		if err != nil {
			return err
		}
		labels := model.ProblemIssueLabels(issue.Labels)
		if run.released[c.Name] {
			labels = append(labels, cadenceLabels(problemModelCadence(problem), tending(&problem.Status), issue.ReleaseNow,
				false, labels)...)
		}
		if len(buildsOn) > 0 || len(issue.Uses) > 0 {
			labels = slices.DeleteFunc(labels, func(l string) bool { return l == model.LabelReady })
		}
		body := model.ProblemIssueBodyFor(issue, problem.Name, round, buildsOn, uses.packages, run.issueRequests(issue.N))
		filed, err = provider.CreateIssue(gitCtx, repo, issue.Title, body, labels, milestone)
		if err != nil {
			return err
		}
		logf.FromContext(ctx).Info("Filed Problem issue", "unit", c.Name, "number", filed.Number, "round", round)
	}
	if len(buildsOn) > 0 || len(issue.Uses) > 0 {
		for _, b := range buildsOn {
			owner, name, _ := strings.Cut(b.Repository, "/")
			if err := provider.AddIssueDependency(gitCtx, repo, filed.Number,
				ports.Repository{Owner: owner, Name: name}, b.Number); err != nil {
				return fmt.Errorf("making it depend on %s#%d: %w", b.Repository, b.Number, err)
			}
		}
		if len(uses.waits) > 0 {
			run.usesWaits = append(run.usesWaits, fmt.Sprintf("issue %s/%s#%d waits for %s",
				repo.Owner, repo.Name, filed.Number, strings.Join(uses.waits, " and ")))
			return nil // readied once the releases have published, so not recorded yet
		}
		if filed.Body, err = r.pinUses(gitCtx, provider, repo, filed, model.ProblemIssueBodyFor(issue, problem.Name, round,
			buildsOn, uses.packages, run.issueRequests(issue.N)), uses.packages); err != nil {
			return err
		}
		if !byHand && !slices.Contains(filed.Labels, model.LabelReady) {
			if err := provider.AddIssueLabel(gitCtx, repo, filed.Number, model.LabelReady); err != nil {
				return err
			}
			logf.FromContext(ctx).Info("Ordered Problem issue", "unit", c.Name, "number", filed.Number,
				"round", round, "blockers", len(buildsOn), "uses", len(uses.packages))
		}
	}
	return r.recordIssue(ctx, run, repo.Owner+"/"+repo.Name, issue, filed)
}

// issueMilestone is the ID of the milestone the round files issue of
// Unit container in, 0 for none, made only once an issue is to be
// filed: a release with no work is never released (R7). A person's work
// waits in Later, so no release waits on it; a released Unit's goes
// into the round's minor release or, a fix with every: Release, its patch
// release (releaseMilestone).
func issueMilestone(ctx context.Context, run *roundApply, ir *issueRepo, unit string,
	issue model.PlanIssue) (int64, error) {
	var err error
	problem, round := run.problem, int(run.problem.Status.Round)
	fix := model.IsFix(issue.Labels)
	cadence := problemModelCadence(problem)
	milestone := &ir.minor
	if fix && !cadence.Cuts() {
		milestone = &ir.patch
	}
	switch {
	case model.IsByHand(issue.Labels):
		if ir.later == 0 {
			ir.later, err = ir.provider.EnsureMilestone(ctx, ir.repo, model.FollowUpMilestone,
				model.FollowUpMilestoneDescription)
		}
		return ir.later, err
	case run.released[unit] && *milestone == 0:
		*milestone, err = releaseMilestone(ctx, ir.provider, ir.repo, problem.Name, round, fix, cadence)
	}
	return *milestone, err
}

// problemIssueLabels are the labels the issues need: the factory's, and any
// other the planner asked for.
func problemIssueLabels(issues []model.PlanIssue) []ports.Label {
	return modelfacts.PlanIssueLabels(issues)
}

// checkProblemCurrent returns errStaleProblem when the API server's Problem is
// newer than the run's, before the round changes a Unit or files anything from
// it: an issue filed from a stale copy could not be recorded, and if the newer status
// ended or cancelled the round, it would stay open and ready, unrecorded
// (#199). Every write this reconcile made to the Problem (holdForBot,
// startRound, recordIssue) moved the run's version with it, so only another
// writer, or a cache that lags, makes them differ; finishReconcile reads the
// Problem again a second later. With the versions equal the cached status is
// the API server's, so it holds every recorded issue, closed ones too (#501).
// A window is left: a write landing between this check and recordIssue still
// lets the issue be filed and its record be refused; it spans one issue's Git
// calls, and a later round that files it finds it again by its marker.
func (r *ProblemReconciler) checkProblemCurrent(ctx context.Context, run *roundApply) error {
	var current factoryv1beta1.Problem
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(run.problem), &current); err != nil {
		return err
	}
	if current.ResourceVersion != run.problem.ResourceVersion {
		return fmt.Errorf("%w: version %s, read %s", errStaleProblem, current.ResourceVersion,
			run.problem.ResourceVersion)
	}
	return nil
}

// recordIssue adds a filed issue to the Problem's status, once, with its round
// and number in the plan, and writes the status at once, so a later reconcile
// never files it again, even once it is closed.
func (r *ProblemReconciler) recordIssue(ctx context.Context, run *roundApply, repository string,
	planned model.PlanIssue, issue ports.Issue) error {
	status := &run.problem.Status
	if slices.ContainsFunc(status.Issues, func(i factoryv1beta1.ProblemIssue) bool {
		return i.Repository == repository && int(i.Number) == issue.Number
	}) {
		return nil
	}
	var cut *factoryv1beta1.ProblemIssueCut
	if len(planned.About) > 0 {
		// An issue an earlier reconcile filed names the commit main was at then,
		// and its builder may have begun: main has moved since when that
		// reconcile's record was refused (#956). markIssues compares from there.
		from := cmp.Or(model.CutCommit(issue.Body), status.ContextCommit)
		cut = &factoryv1beta1.ProblemIssueCut{Unit: planned.Unit, About: planned.About, Context: from, Compared: from}
	}
	status.Issues = model.KeepNewest(append(status.Issues, factoryv1beta1.ProblemIssue{
		Repository: repository, Number: int32(issue.Number), URL: issue.URL, Title: model.Clip(issue.Title, 255),
		Round: status.Round, N: int32(planned.N), Cut: cut,
	}), 500)
	// Locked, as every status write: a stale copy's patch would carry the rest
	// of what this reconcile computed over a newer status, and hand on a
	// version that holds changes it never saw (#199). A refused record files
	// nothing twice: the retry finds the issue by its marker.
	if err := r.patchStatusLocked(ctx, run.problem, run.orig); err != nil {
		return err
	}
	*run.orig = *run.problem.DeepCopy()
	return nil
}

// planToApply is a round's accepted plan: its plan/ at commit, and the check it
// has to pass once more.
type planToApply struct {
	commit string
	tree   scaffold.Tree
	plan   model.Plan
	check  func(model.Plan, model.CurrentModel) []model.Refusal
}

// acceptedPlan reads the round's plan to apply, or nil when the round of an
// outside agent's ended instead (approvedPlan): nothing of that one is made without
// a person's recorded approval of exactly its commit (#962).
func (r *ProblemReconciler) acceptedPlan(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	*planToApply, error) {
	branch, commit := roundPlan(&problem.Status, task)
	out := &planToApply{commit: commit, check: model.CheckPlan}
	if plannedOutside(task) {
		out.check = model.CheckOutsidePlan
		tree, err := r.approvedPlan(ctx, problem, task, branch, commit)
		if err != nil || tree == nil {
			return nil, err
		}
		out.tree = tree
	} else {
		tree, ok, err := r.readPlan(ctx, problem, branch, commit)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("branch %s moved past the accepted plan %s", branch, commit)
		}
		out.tree = tree
	}
	var err error
	if out.plan, err = model.ParsePlan(planFiles(out.tree)); err != nil {
		return nil, fmt.Errorf("reading the accepted plan: %w", err)
	}
	return out, nil
}

// mergePlan puts the round's plan on the problem repository's main, in place of
// the earlier round's, with the open context the round writes and every
// Unit's slice of it: one commit by the operator, pushed without force. A
// plan main already holds is merged. Then each of the Problem's Units names
// its slice in its status, and the Problem's status holds the context's
// form for the UI. The units are those the context may name. It returns the
// context as main has it then. plan is the accepted one's plan/, as read at
// commit.
func (r *ProblemReconciler) mergePlan(ctx context.Context, problem *factoryv1beta1.Problem, plan scaffold.Tree, commit string,
	units []ontology.Unit) (model.ContextReading, error) {
	var none model.ContextReading
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return none, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(problemRepository(problem))
	onMain, head, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch,
		[]string{model.PlanDir + "/", model.ContextDir + "/", model.SlicesDir + "/", model.SeenDir + "/", model.ContextGapsFile})
	if err != nil {
		return none, err
	}
	writes, removes, unitSlices, merged, whys, err := contextChanges(problem.Name, plan, onMain)
	if err != nil {
		return none, err
	}
	round, changes, err := roundContext(plan, onMain)
	if err != nil {
		return none, err
	}
	// The round's status write records it with the rest of the round.
	reading := model.ReadContext(merged, units)
	reading, seen, unseen, err := carrySeen(ctx, reading, onMain, units, round, changes)
	if err != nil {
		return none, err
	}
	maps.Copy(writes, seen)
	removes = append(removes, unseen...)
	recordContextGraph(ctx, &problem.Status, reading)
	recordQuestions(&problem.Status, reading, r.now())
	gaps, gone := gapsChange(problem.Name, reading, onMain)
	maps.Copy(writes, gaps)
	removes = append(removes, gone...)
	maps.Copy(writes, plan)
	for p := range onMain {
		if _, ok := plan[p]; !ok && strings.HasPrefix(p, model.PlanDir+"/") {
			removes = append(removes, p)
		}
	}
	slices.Sort(removes)
	message := fmt.Sprintf("Plan round %d of Problem %s\n", problem.Status.Round, problem.Name)
	if whys != "" {
		message += "\nChanged in the context:\n" + whys
	}
	pushed, err := provider.PushDefaultBranch(gitCtx, repo, head, writes, removes, message, problemAuthor())
	switch {
	case errors.Is(err, ports.ErrEmptyChange):
		problem.Status.ContextCommit = head
	case err != nil:
		return none, err
	default:
		problem.Status.ContextCommit = pushed
		logf.FromContext(ctx).Info("Merged Problem plan", "round", problem.Status.Round, "commit", commit,
			"slices", len(unitSlices))
	}
	if p := problem.Status.Proposal; p != nil && p.Commit == commit {
		p.MergedAs = problem.Status.ContextCommit
	}
	return reading, r.recordContexts(ctx, problem, unitSlices)
}

// roundApplied records an applied round: its history entry, the choices, the
// prompts it took and everything the Problem made.
func (r *ProblemReconciler) roundApplied(ctx context.Context, run *roundApply, task *factoryv1beta1.Task,
	plan model.Plan) error {
	problem := run.problem
	status := &problem.Status
	created, err := r.createdObjects(ctx, run)
	if err != nil {
		return err
	}
	summary := model.AppliedRoundSummary(plan, run.catalog, run.bundles)
	recordRound(status, task, factoryv1beta1.ProblemRound{Outcome: model.ReasonApplied, Summary: summary, Choices: plan.Choices,
		Unanswered: run.unanswered})
	status.Choices = model.ClipList(plan.Choices, 50, 500)
	status.PromptsPlanned = status.RoundPrompts
	status.Created = created
	recordPreferences(ctx, problem, plan, r.now())
	message := fmt.Sprintf("Applied round %d", status.Round)
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionPlanned, metav1.ConditionTrue,
		model.ReasonApplied, model.Clip(message+model.CloseRefused(run.refused), 1000))
	answered := ""
	if run.took+run.skipped > 0 {
		answered = fmt.Sprintf(", took %d and skipped %d reviewers' suggestions", run.took, run.skipped)
	}
	if run.retried+run.closed > 0 {
		answered += fmt.Sprintf(", retried %d and closed %d failed issues", run.retried, run.closed)
	}
	answered += model.CloseRefused(run.refused)
	r.event(problem, corev1.EventTypeNormal, eventPlanned, "Apply",
		fmt.Sprintf("%s: %d objects, %d issues%s. %s", message, len(plan.Objects), len(plan.Issues), answered,
			summary))
	logf.FromContext(ctx).Info("Applied Problem round", "round", status.Round, "issues", len(plan.Issues),
		"suggestionsTaken", run.took, "suggestionsSkipped", run.skipped, "failedRetried", run.retried,
		"failedClosed", run.closed)
	return nil
}

// createdObjects lists every Unit and Crew labelled with the Problem's round,
// with what this reconcile made and the cache may not show yet; at most the
// 500 the status holds.
func (r *ProblemReconciler) createdObjects(ctx context.Context, run *roundApply) ([]factoryv1beta1.ProblemObject, error) {
	opts := []client.ListOption{client.InNamespace(run.problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: run.problem.Name}}
	lists := []struct {
		kind string
		list client.ObjectList
	}{
		{model.KindUnit, &factoryv1beta1.UnitList{}}, {kindCrew, &factoryv1beta1.CrewList{}},
	}
	out := slices.Clone(run.problem.Status.Created)
	add := func(o factoryv1beta1.ProblemObject) {
		if !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	for _, l := range lists {
		if err := r.List(ctx, l.list, opts...); err != nil {
			return nil, err
		}
		items, err := metaItems(l.list)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			add(factoryv1beta1.ProblemObject{Kind: l.kind, Name: item.GetName()})
		}
	}
	for _, o := range run.made {
		add(o)
	}
	if len(out) > 500 {
		out = out[:500]
	}
	return out, nil
}
