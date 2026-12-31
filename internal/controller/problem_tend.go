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
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// A Problem tends its own handed-back work (docs/plans/done/problem-autopilot.md): while
// its autopilot is Ask or On, each reconcile classifies what it made as
// healing or needing the person, and a failed issue that is due starts a
// tending round, a round with no new prompt that decides it.

// The Problem's tending Events.
const (
	// eventTended says what a tending round did, or why it failed.
	eventTended = "Tended"
	// eventNeedsYou says an item first needs the person.
	eventNeedsYou = "NeedsYou"
	// reasonNeedsYouWaiting is NeedsYou's reason while an item waits.
	reasonNeedsYouWaiting = "Waiting"
	// maxAttention is how many healing items the status lists.
	maxAttention = 100
)

// tending reports whether the Problem's round is a tending round.
func tending(status *factoryv1beta1.ProblemStatus) bool {
	return status.Round > 0 && status.TendRound == status.Round
}

// attentionFacts gathers what the Problem watches: its failed issues and what
// rounds answered them, the Tasks of the Units it made that are not
// final, its Crews that are not Ready and its Units, and when a Task of
// its Units last merged or one of its apps last released.
func (r *ProblemReconciler) attentionFacts(ctx context.Context, problem *factoryv1beta1.Problem) (model.AttentionFacts, error) {
	status := &problem.Status
	facts := model.AttentionFacts{Tended: modelTended(status.Tended)}
	for _, f := range status.Failed {
		facts.Failed = append(facts.Failed, model.FailedIssue{Unit: f.Unit, Number: int(f.Number),
			Title: f.Title, URL: f.URL, Kind: f.Kind, Reason: f.Reason, Tries: int(f.Tries)})
	}
	mine := client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace), mine); err != nil {
		return facts, err
	}
	made := map[string]bool{}
	for _, c := range units.Items {
		made[c.Name] = true
		watched := model.WatchedUnit{Name: c.Name, Phase: string(c.Status.Phase), Since: c.CreationTimestamp.Time}
		if cond := meta.FindStatusCondition(c.Status.Conditions, factoryv1beta1.ConditionTestEnvironments); cond != nil &&
			cond.Status == metav1.ConditionFalse {
			watched.Environments, watched.EnvironmentsSince = cond.Message, cond.LastTransitionTime.Time
		}
		if cond := meta.FindStatusCondition(c.Status.Conditions, factoryv1beta1.ConditionImageRunner); cond != nil &&
			cond.Status == metav1.ConditionFalse {
			watched.ImageRunner, watched.ImageRunnerSince = cond.Message, cond.LastTransitionTime.Time
		}
		for _, cond := range c.Status.Conditions {
			if cond.Status == metav1.ConditionFalse {
				watched.Message, watched.Since = cond.Message, cond.LastTransitionTime.Time
				break
			}
		}
		facts.Units = append(facts.Units, watched)
	}
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace), mine); err != nil {
		return facts, err
	}
	for _, crew := range crews.Items {
		cond := meta.FindStatusCondition(crew.Status.Conditions, ConditionReady)
		if cond != nil && cond.Status == metav1.ConditionFalse {
			facts.Crews = append(facts.Crews, model.WatchedCrew{Name: crew.Name, Reason: cond.Reason,
				Message: cond.Message, Since: cond.LastTransitionTime.Time})
		}
	}
	var tasks factoryv1beta1.TaskList
	if err := r.List(ctx, &tasks, client.InNamespace(problem.Namespace)); err != nil {
		return facts, err
	}
	for _, t := range tasks.Items {
		if !made[t.Spec.UnitRef.Name] {
			continue
		}
		switch t.Status.Phase {
		case factoryv1beta1.TaskMerged:
			if at := t.Status.PhaseChangedAt; at != nil && at.After(facts.Changed) {
				facts.Changed = at.Time
			}
		case factoryv1beta1.TaskFailed:
		default:
			facts.Tasks = append(facts.Tasks, watchedTask(&t))
		}
	}
	for _, app := range status.Apps {
		if app.LastRelease != nil && app.LastRelease.Time != nil && app.LastRelease.Time.After(facts.Changed) {
			facts.Changed = app.LastRelease.Time.Time
		}
	}
	return facts, nil
}

// watchedTask is a Task that is not final as model.ProblemAttention sees it:
// its stage and since when, as the Factory view shows them.
func watchedTask(t *factoryv1beta1.Task) model.WatchedTask {
	w := model.WatchedTask{Name: t.Name, Unit: t.Spec.UnitRef.Name, Spec: isSpec(t)}
	if cond := meta.FindStatusCondition(t.Status.Conditions, "Progressing"); cond != nil {
		w.Reason, w.Message = cond.Reason, cond.Message
	}
	switch {
	case t.Status.SlotWaitSince != nil || w.Reason == "WaitingForSlot":
		w.Stage = model.StageSlot
	case t.Status.Phase == factoryv1beta1.TaskImplementing:
		w.Stage = model.StageImplement
	case t.Status.Phase == factoryv1beta1.TaskChecking:
		w.Stage = model.StageChecks
	case t.Status.Phase == factoryv1beta1.TaskReviewing:
		w.Stage = model.StageReview
	case t.Status.Phase == factoryv1beta1.TaskVerifying:
		w.Stage = model.StageVerify
	case t.Status.Phase == factoryv1beta1.TaskBlocked:
		w.Stage = model.StageBlocked
	case t.Status.Phase == factoryv1beta1.TaskAwaitingApproval:
		w.Stage = model.StageApproval
	default:
		w.Stage = model.StageQueued
	}
	switch {
	case t.Status.SlotWaitSince != nil:
		w.Since = t.Status.SlotWaitSince.Time
	case len(t.Status.History) > 0:
		w.Since = t.Status.History[len(t.Status.History)-1].At.Time
	case t.Status.PhaseChangedAt != nil:
		w.Since = t.Status.PhaseChangedAt.Time
	default:
		w.Since = t.CreationTimestamp.Time
	}
	if t.Status.AgentBackAt != nil {
		w.AgentBackAt = t.Status.AgentBackAt.Time
	}
	// The Standard change's own Task is in the Standard's repository, which
	// the Problem doesn't read: the change counts as in review until the
	// blocked window ends.
	if t.Status.StandardChange != nil {
		w.StandardChange = int(t.Status.StandardChange.Issue)
	}
	return w
}

// standardBehind are the status.needsYou items of the Units the Problem
// made whose Standard files an update left out, waiting on the person.
func (r *ProblemReconciler) standardBehind(ctx context.Context, problem *factoryv1beta1.Problem) ([]model.NeedsYou, error) {
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return nil, err
	}
	var out []model.NeedsYou
	for _, c := range units.Items {
		cond := filesBehind(&c)
		if cond == nil {
			continue
		}
		s := c.Status.Standard
		b := model.StandardBehind{Unit: c.Name, Standard: s.Name, Ref: s.Ref,
			Take: factoryv1beta1.AnnotationStandardTake + "=" + s.Ref, Since: cond.LastTransitionTime.Time}
		for _, f := range behindFiles(s) {
			b.Files = append(b.Files, model.BehindFile{Path: f.Path, Ref: f.Ref})
		}
		out = append(out, model.StandardBehindNeedsYou(b))
	}
	return out, nil
}

// heldTargets are the status.needsYou items of the Crews the Problem made whose
// release target was changed under it (problemTarget): only a person knows
// which repository is right.
func (r *ProblemReconciler) heldTargets(ctx context.Context, problem *factoryv1beta1.Problem) ([]model.NeedsYou, error) {
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return nil, err
	}
	var out []model.NeedsYou
	for _, crew := range crews.Items {
		d := targetDiffers(&crew)
		if d == nil {
			continue
		}
		n := model.ReleaseTargetNeedsYou(*d)
		if cond := meta.FindStatusCondition(crew.Status.Conditions, factoryv1beta1.ConditionReleaseTarget); cond != nil &&
			cond.Status == metav1.ConditionFalse {
			n.Since = cond.LastTransitionTime.Time
		}
		out = append(out, n)
	}
	return out, nil
}

// filesBehind is the Unit's StandardUpdated condition while its Standard
// files wait on a person (FilesBehind), nil otherwise.
func filesBehind(c *factoryv1beta1.Unit) *metav1.Condition {
	cond := meta.FindStatusCondition(c.Status.Conditions, factoryv1beta1.ConditionStandardUpdated)
	if c.Status.Standard == nil || cond == nil || cond.Status != metav1.ConditionFalse ||
		cond.Reason != factoryv1beta1.ReasonFilesBehind {
		return nil
	}
	return cond
}

// tend classifies what the Problem watches and records it: status.attention,
// status.needsYou, the NeedsYou condition and an Event per new entry. With
// autopilot Off it lists only the requests waiting in Ask and the Units
// whose Standard files wait on the person. It returns the classification and when the
// Problem acts next on its own, zero when it waits for a change.
func (r *ProblemReconciler) tend(ctx context.Context, problem *factoryv1beta1.Problem, now time.Time) (
	model.Attention, time.Time, error) {
	status := &problem.Status
	var att model.Attention
	mode, err := r.tendMode(ctx, problem)
	if err != nil {
		return att, time.Time{}, err
	}
	if mode != model.AutopilotOff {
		facts, err := r.attentionFacts(ctx, problem)
		if err != nil {
			return att, time.Time{}, err
		}
		att = model.ProblemAttention(facts, now)
	}
	// A request waiting in Ask is a door, whatever the autopilot says, and so
	// are Standard files waiting on the person: no mode takes them.
	att = model.WithNeedsYou(att, waitingRequests(problem))
	// A reshape waiting for the person's yes too (docs/plans/done/reshape.md).
	att = model.WithNeedsYou(att, model.ReshapesNeedYou(modelReshapes(status)))
	behind, err := r.standardBehind(ctx, problem)
	if err != nil {
		return att, time.Time{}, err
	}
	att = model.WithNeedsYou(att, behind)
	// A learned preference waits for the person's yes whatever the mode.
	att = model.WithNeedsYou(att, waitingPreferences(problem))
	// A question a plan went ahead on an answer to waits too, and stops nothing.
	att = model.WithNeedsYou(att, openQuestions(problem))
	// So does main that fails what was seen working before (#819).
	lost, err := r.seenFailing(ctx, problem)
	if err != nil {
		return att, time.Time{}, err
	}
	att = model.WithNeedsYou(att, lost)
	// A drafted template waits whatever the mode: its guides are read by agents.
	att = model.WithNeedsYou(att, waitingTemplate(problem))
	held, err := r.heldTargets(ctx, problem)
	if err != nil {
		return att, time.Time{}, err
	}
	att = model.InsteadOf(att, held)
	// A spent daily budget is the app's one item, whatever the mode (#755).
	att = model.WithNeedsYou(att, dailyBudgetNeedsYou(problem))
	var next time.Time
	attention := make([]factoryv1beta1.ProblemHealing, 0, len(att.Healing))
	for _, h := range att.Healing[:min(len(att.Healing), maxAttention)] {
		entry := factoryv1beta1.ProblemHealing{Kind: h.Kind, Name: model.Clip(h.Name, 320), Reason: model.Clip(h.Reason, 1000)}
		if !h.ActsAt.IsZero() {
			entry.ActsAt = &metav1.Time{Time: h.ActsAt}
			if next.IsZero() || h.ActsAt.Before(next) {
				next = h.ActsAt
			}
		}
		attention = append(attention, entry)
	}
	status.Attention = nil
	if len(attention) > 0 {
		status.Attention = attention
	}
	r.listNeedsYou(ctx, problem, att)
	if len(att.Due) > 0 && status.LastTendTime != nil {
		if at := status.LastTendTime.Add(model.TendInterval); at.After(now) && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	return att, next, nil
}

// listNeedsYou records att's Needs you items in status.needsYou and the
// NeedsYou condition, with an Event per new one.
func (r *ProblemReconciler) listNeedsYou(ctx context.Context, problem *factoryv1beta1.Problem, att model.Attention) {
	status := &problem.Status
	needsYou := make([]factoryv1beta1.ProblemNeedsYou, 0, len(att.NeedsYou))
	for _, n := range att.NeedsYou {
		entry := factoryv1beta1.ProblemNeedsYou{Kind: n.Kind, Name: model.Clip(n.Name, 320),
			Question: model.Clip(n.Question, 1000), Recommend: model.Clip(n.Recommend, 1000), Why: model.Clip(n.Why, 1000)}
		if !n.Since.IsZero() {
			entry.Since = &metav1.Time{Time: n.Since}
		}
		if !slices.ContainsFunc(status.NeedsYou, func(s factoryv1beta1.ProblemNeedsYou) bool {
			return s.Kind == n.Kind && s.Name == n.Name
		}) {
			logf.FromContext(ctx).Info("Something needs the person", "kind", n.Kind, "name", n.Name)
			r.eventAfterStatusWrite(ctx, problem, corev1.EventTypeNormal, eventNeedsYou, "Tend",
				n.Question+" "+n.Recommend)
		}
		needsYou = append(needsYou, entry)
	}
	status.NeedsYou = nil
	if len(needsYou) > 0 {
		status.NeedsYou = needsYou
	}
	setNeedsYouWaiting(problem, att.NeedsYou, att.Waiting)
}

// setNeedsYouWaiting records how many items wait for the person and the
// NeedsYou condition that says so: True while any waits, with the first
// listed item's question, False once none does.
func setNeedsYouWaiting(problem *factoryv1beta1.Problem, listed []model.NeedsYou, waiting int) {
	status := &problem.Status
	status.NeedsYouWaiting = int32(waiting)
	switch {
	case waiting > 0:
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsYou, metav1.ConditionTrue,
			reasonNeedsYouWaiting, model.Clip(model.NeedsYouMessage(listed, waiting), 32768))
	case meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionNeedsYou) != nil:
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsYou, metav1.ConditionFalse,
			factoryv1beta1.ReasonResolved, model.NeedsYouMessage(nil, 0))
	}
}

// tendFacts is what a tending round's start depends on. A Problem whose last
// round didn't apply waits for a prompt first: its planner asked a question,
// or its round failed, and a tending round would hide that.
func tendFacts(problem *factoryv1beta1.Problem, mode string, due int) model.TendFacts {
	status := &problem.Status
	facts := model.TendFacts{Mode: mode, Round: int(status.Round), RoundOver: roundOver(status),
		PromptWaiting: len(problemPrompts(problem)) > int(status.RoundPrompts) ||
			model.NewRequests(modelRequests(status.Requests), heldRequests(status)) > 0,
		Due: due, Paused: problem.Spec.Paused,
		OperatorNeedsInput: operatorWaits(status) ||
			!meta.IsStatusConditionTrue(status.Conditions, factoryv1beta1.ConditionPlanned)}
	if status.LastTendTime != nil {
		facts.LastTend = status.LastTendTime.Time
	}
	return facts
}

// tendRound classifies what the Problem watches and starts a tending round when
// a failed issue is due. It returns when to look again.
func (r *ProblemReconciler) tendRound(ctx context.Context, problem, orig *factoryv1beta1.Problem) (ctrl.Result, error) {
	now := r.now()
	att, next, err := r.tend(ctx, problem, now)
	if err != nil {
		return ctrl.Result{}, err
	}
	mode, err := r.tendMode(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	if model.StartsTend(tendFacts(problem, mode, len(att.Due)), now) {
		logf.FromContext(ctx).Info("Failed issues are due", "count", len(att.Due))
		return ctrl.Result{}, r.startRound(ctx, problem, orig, true)
	}
	if next.IsZero() {
		return ctrl.Result{}, nil
	}
	return ctrl.Result{RequeueAfter: max(next.Sub(now), time.Second)}, nil
}

// tendContext is main's context when a tending round's plan has an issue cut
// from it, and nothing otherwise: such a round changes none of it.
func (r *ProblemReconciler) tendContext(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan,
	tree scaffold.Tree) ([]model.ContextFile, error) {
	if !slices.ContainsFunc(plan.Issues, func(i model.PlanIssue) bool { return len(i.About) > 0 }) {
		return nil, nil
	}
	files, _, err := r.mainContext(ctx, problem, tree)
	return files, err
}

// applyTend applies a tending round's plan, each step idempotent like a
// round's: the new issues it files, then its answers to the failed issues,
// by the Problem's mode, and last the plan merged into main.
func (r *ProblemReconciler) applyTend(ctx context.Context, problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	ctrl.Result, error) {
	tree, ok, err := r.readPlan(ctx, problem, model.PlanBranch(int(problem.Status.Round)), task.Status.Commit)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ok {
		return ctrl.Result{}, fmt.Errorf("branch %s moved past the accepted plan %s",
			model.PlanBranch(int(problem.Status.Round)), task.Status.Commit)
	}
	plan, err := model.ParseTendPlan(planFiles(tree))
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reading the accepted plan: %w", err)
	}
	current, err := r.currentModel(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	units, err := r.contextUnits(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	if current.Context, err = r.tendContext(ctx, problem, plan, tree); err != nil {
		return ctrl.Result{}, err
	}
	if refusals := model.CheckTendPlan(plan, current); len(refusals) > 0 {
		r.endRoundFailed(ctx, problem, task, "the plan no longer fits the namespace: "+model.RefusalText(refusals))
		return ctrl.Result{}, nil
	}
	released, err := r.releasedUnits(ctx, problem, plan)
	if err != nil {
		return ctrl.Result{}, err
	}
	run := &roundApply{problem: problem, orig: orig, round: fmt.Sprint(problem.Status.Round), released: released,
		context: model.ReadContext(current.Context, units)}
	waiting, err := r.finishUnits(ctx, run, model.RoundUnits(nil, plan.Issues), nil, plan.Issues)
	if err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "filing the issues", err)
	}
	if len(waiting) > 0 {
		return ctrl.Result{RequeueAfter: r.needsInputRecheck()}, nil
	}
	facts, err := r.attentionFacts(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	answers := model.TendAnswers(problem.Spec.Autopilot, plan.FailedAnswers,
		model.ProblemAttention(facts, r.now()).Due, true)
	if run.retried, run.closed, run.refused, err = r.answerFailedRemembering(ctx, problem, orig, answers); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "answering the failed issues", err)
	}
	if _, err := r.mergePlan(ctx, problem, tree, task.Status.Commit, units); err != nil {
		return ctrl.Result{}, r.applyFailed(ctx, problem, "merging the plan", err)
	}
	r.tendApplied(ctx, problem, task, plan, answers, run.refused)
	return ctrl.Result{}, nil
}

// answerFailedRemembering remembers every answer in status.tended, so an
// answered issue is raised again only when it changed, and then answers the
// failed issues as answerFailed does. The status is written first: when a
// later write of the round is refused, the try after it knows which answers
// were given, and an issue whose next Task failed meanwhile isn't tried once
// more. A Problem found stale answers nothing.
func (r *ProblemReconciler) answerFailedRemembering(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	answers []model.FailedAnswer) (retried, closed int, refused []string, err error) {
	if len(answers) == 0 {
		return 0, 0, nil, nil
	}
	status := &problem.Status
	failed := make([]model.FailedIssue, 0, len(status.Failed))
	for _, f := range status.Failed {
		failed = append(failed, model.FailedIssue{Unit: f.Unit, Number: int(f.Number), Tries: int(f.Tries)})
	}
	round, tended := int(status.Round), modelTended(status.Tended)
	answers = model.AnswersLeft(answers, tended, failed, round)
	if len(answers) == 0 {
		return 0, 0, nil, nil
	}
	status.Tended = apiTended(model.Tended(tended, answers, failed, round, r.now()))
	if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
		return 0, 0, nil, err
	}
	*orig = *problem.DeepCopy()
	r.emitHeldEvents(ctx, problem) // what this write records
	return r.answerFailed(ctx, problem, answers)
}

// tendApplied records a tending round that applied: a Tended history entry
// and Event. The story's state, the Planned condition and the prompts
// planned, is the last prompt round's and stays.
func (r *ProblemReconciler) tendApplied(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	plan model.Plan, answers []model.FailedAnswer, refused []string) {
	status := &problem.Status
	summary := model.TendSummary(problem.Spec.Autopilot, plan.Summary, answers)
	recordRound(status, task, factoryv1beta1.ProblemRound{Outcome: model.ReasonTended, Summary: summary})
	retried, closed, waited, asked := model.TendCounts(answers)
	r.eventAfterStatusWrite(ctx, problem, corev1.EventTypeNormal, eventTended, "Tend",
		fmt.Sprintf("Tending round %d retried %d, closed %d, waits on %d and asks you about %d failed issues, "+
			"and filed %d issues%s. %s", status.Round, retried, closed-len(refused), waited, asked, len(plan.Issues),
			model.CloseRefused(refused), summary))
	logf.FromContext(ctx).Info("Applied tending round", "round", status.Round, "retried", retried,
		"closed", closed-len(refused), "refused", len(refused), "waited", waited, "asked", asked, "issues", len(plan.Issues))
}

// modelTended is status.tended as the model sees it.
func modelTended(tended []factoryv1beta1.ProblemTendedIssue) []model.TendedIssue {
	out := make([]model.TendedIssue, 0, len(tended))
	for _, t := range tended {
		m := model.TendedIssue{Unit: t.Unit, Issue: int(t.Number), Answer: t.Answer, Why: t.Why,
			Tries: int(t.Tries), At: t.At.Time, Round: int(t.Round)}
		if rec := t.Recommend; rec != nil {
			m.Recommend = &model.Recommendation{Answer: rec.Answer, Why: rec.Why, Clarify: rec.Clarify}
		}
		out = append(out, m)
	}
	return out
}

// apiTended is the model's answered issues as status.tended holds them.
func apiTended(tended []model.TendedIssue) []factoryv1beta1.ProblemTendedIssue {
	if len(tended) == 0 {
		return nil
	}
	out := make([]factoryv1beta1.ProblemTendedIssue, 0, len(tended))
	for _, t := range tended {
		a := factoryv1beta1.ProblemTendedIssue{Unit: t.Unit, Number: int32(t.Issue), Answer: t.Answer,
			Why: model.Clip(t.Why, 1000), Tries: int32(t.Tries), At: metav1.Time{Time: t.At}, Round: int32(t.Round)}
		if rec := t.Recommend; rec != nil {
			a.Recommend = &factoryv1beta1.ProblemRecommendation{Answer: rec.Answer, Why: model.Clip(rec.Why, 1000),
				Clarify: model.Clip(rec.Clarify, model.MaxClarify)}
		}
		out = append(out, a)
	}
	return out
}
