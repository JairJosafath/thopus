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
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The approval rules of a Unit's Crew, or of its app (docs/design.md, "Approval rules";
// #62), say which changes wait for a person and which merge on CI alone. The Task
// asks them once its round's checks passed, of the pull request's files, its
// size and its issue's labels, those that go on asking included
// (task_label_hold.go), and keeps the answer in status.approval. A
// change that needs None merges then, with no reviewer run; one that needs
// Person waits, after its agents approved, in phase AwaitingApproval, as a
// spec does at its review point.

// approvalApplies reports whether approval rules are for the Task:
// an Implement Task that is no Standard change, whose gated merge needs a
// review run that still lasts, and no Benchmark's, which never merges.
func approvalApplies(task *factoryv1beta1.Task) bool {
	kind := task.Spec.Kind
	return (kind == "" || kind == factoryv1beta1.TaskImplement) && len(task.Spec.AllowedProtectedPaths) == 0 &&
		task.Spec.Benchmark == nil
}

// approvalRules are a Crew's approval rules as the model reads them.
func approvalRules(crew *factoryv1beta1.Crew) []model.ApprovalRule {
	return modelApprovalRules(crew.Spec.Approval)
}

// modelApprovalRules are the approval rules of a Crew, or of a Problem for the
// Crews it makes, as the model reads them.
func modelApprovalRules(in []factoryv1beta1.ApprovalRule) []model.ApprovalRule {
	rules := make([]model.ApprovalRule, 0, len(in))
	for _, r := range in {
		rules = append(rules, model.ApprovalRule{Paths: r.Paths, Labels: r.Labels,
			ChangedLinesOver: int(r.ChangedLinesOver), Require: string(r.Require)})
	}
	return rules
}

// unitCrews are the Crews of a Unit as the model reads their rules, by name.
func unitCrews(items []factoryv1beta1.Crew) []model.UnitCrew {
	crews := make([]model.UnitCrew, 0, len(items))
	for i := range items {
		c := &items[i]
		crew := model.UnitCrew{Name: c.Name, Rules: approvalRules(c), Reviewer: c.Spec.Reviewer.Name,
			Verifier: refName(c.Spec.Verifier), FollowsApp: followsApp(c)}
		for _, in := range c.Spec.InheritedApproval {
			crew.Inherited = append(crew.Inherited, model.InheritedRules{Crew: in.Crew, Rules: modelApprovalRules(in.Approval)})
		}
		crews = append(crews, crew)
	}
	slices.SortFunc(crews, func(a, b model.UnitCrew) int { return strings.Compare(a.Name, b.Name) })
	return crews
}

// followsApp reports whether the Crew's rules are those its Problem wrote.
func followsApp(crew *factoryv1beta1.Crew) bool {
	last := model.ParseCrewDefaultsRecord(crew.Annotations[factoryv1beta1.AnnotationProblemCrewDefaults])
	return last.Approval != "" && last.Approval == model.ApprovalRulesKey(approvalRules(crew))
}

// inheritedApproval is what crew inherits once its Unit gets the code of the Unit whose
// Crews are from (model.InheritInto), in the app that problem describes.
func inheritedApproval(crew *factoryv1beta1.Crew, from []factoryv1beta1.Crew, problem *factoryv1beta1.Problem) (
	[]factoryv1beta1.InheritedApproval, error) {
	inherited, err := model.InheritInto(unitCrews([]factoryv1beta1.Crew{*crew})[0], unitCrews(from),
		modelApprovalRules(problem.Spec.CrewDefaults.Approval))
	if err != nil {
		return nil, fmt.Errorf("the approval rules of Crew %s: %w", crew.Name, err)
	}
	out := make([]factoryv1beta1.InheritedApproval, 0, len(inherited))
	for _, in := range inherited {
		rules := make([]factoryv1beta1.ApprovalRule, 0, len(in.Rules))
		for _, r := range in.Rules {
			rules = append(rules, factoryv1beta1.ApprovalRule{Paths: r.Paths, Labels: r.Labels,
				ChangedLinesOver: int32(r.ChangedLinesOver), Require: factoryv1beta1.ApprovalRequirement(r.Require)})
		}
		out = append(out, factoryv1beta1.InheritedApproval{Crew: in.Crew, Approval: rules})
	}
	return out, nil
}

// changeRules are what holds for the Task's change (model.RulesFor), by the Crews of
// its Unit and the rules of its app as they are now.
func (r *TaskReconciler) changeRules(ctx context.Context, task *factoryv1beta1.Task, unit *factoryv1beta1.Unit) (
	model.ChangeRules, error) {
	var list factoryv1beta1.CrewList
	if err := r.List(ctx, &list, client.InNamespace(unit.Namespace),
		client.MatchingFields{indexUnit: unit.Name}); err != nil {
		return model.ChangeRules{}, err
	}
	crews := unitCrews(list.Items)
	app, err := r.appRules(ctx, unit)
	if err != nil {
		return model.ChangeRules{}, err
	}
	return model.RulesFor(task.Labels[LabelCrew], crews, app,
		model.Judges{Reviewer: cmp.Or(refName(task.Spec.ReviewerRef), task.Spec.AgentRef.Name),
			Verifier: refName(task.Spec.VerifierRef)}), nil
}

// appRules are the approval rules of the Unit's app; a Problem that is gone has none.
func (r *TaskReconciler) appRules(ctx context.Context, unit *factoryv1beta1.Unit) ([]model.ApprovalRule, error) {
	var problem factoryv1beta1.Problem
	err := r.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: unit.Spec.ProblemRef.Name}, &problem)
	return modelApprovalRules(problem.Spec.CrewDefaults.Approval), client.IgnoreNotFound(err)
}

// ruleFacts adds what the approval rules of its Unit ask of the Task's change,
// and, while the change waits for a person, its pull request and what people
// said of it. The rules are asked once the round's checks passed and while
// the change is judged or waits, when status.approval is of another head or
// of other rules; a branch that only took main in keeps its answer. Where
// nothing holds (changeRules), nothing is asked: status.approval goes, and a Task
// that waited for a person merges on its agents' approval. The labels that
// ask for a person are read on every pass, and the rules asked again when
// they changed, up to the merge.
func (r *TaskReconciler) ruleFacts(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, facts *model.TaskFacts) error {
	if !approvalApplies(task) {
		return nil
	}
	rules, err := r.changeRules(ctx, task, unit)
	if err != nil {
		return err
	}
	held, err := r.heldLabels(ctx, task, status, unit, rules.All(), facts)
	if err != nil || status.PullRequest == 0 {
		return err
	}
	waiting := status.Phase == factoryv1beta1.TaskAwaitingApproval
	if rules.None() {
		status.Approval = nil
	} else {
		passed := status.Phase == factoryv1beta1.TaskChecking && facts.Checks == ports.CheckSuccess &&
			!status.MergeWhenChecksPass
		judged := status.Phase == factoryv1beta1.TaskReviewing || status.Phase == factoryv1beta1.TaskVerifying
		key := rules.Key() + model.HeldLabelsKey(held)
		asked := status.Approval != nil && status.Approval.Commit == status.Commit && status.Approval.Rules == key
		if (passed || judged || waiting) && !asked || labelledSince(status, facts, held) {
			if err := r.askRules(ctx, task, status, unit, rules, held, key); err != nil {
				return err
			}
		}
	}
	raiseForReviewer(ctx, status, facts.Run)
	if a := status.Approval; a != nil {
		facts.Approval = approvalNeed(a)
	}
	if !waiting {
		return nil
	}
	if err := r.waitingPull(ctx, task, status, unit, facts); err != nil {
		return err
	}
	if a := status.Approval; a != nil && a.Require == factoryv1beta1.ApprovalPerson {
		a.ApprovedBy, a.ApprovedInChat = facts.WaitingPull.People.ApprovedBy, facts.WaitingPull.People.ApprovedInChat
	}
	return nil
}

// approvalNeed is a Task's recorded answer as the model reads it.
func approvalNeed(a *factoryv1beta1.TaskApproval) model.ApprovalNeed {
	return model.ApprovalNeed{Require: string(a.Require), Rule: int(a.Rule), Why: a.Reason, Raised: a.RaisedByReviewer,
		Approved: a.ApprovedBy != ""}
}

// raiseForReviewer records that the reviewer that approved the round called
// its change high-risk (#92): a change the Crew's rules left to the reviewer
// then needs a person, for the reviewer's reason. It is recorded when the
// review ends, so it holds through a verification, and it is the answer for
// this head only: the next round's reviewer says it again, or doesn't.
func raiseForReviewer(ctx context.Context, status *factoryv1beta1.TaskStatus, run model.RunState) {
	a := status.Approval
	if a == nil || a.Commit != status.Commit || status.Phase != factoryv1beta1.TaskReviewing || !run.Done ||
		run.Result == nil || run.Result.Verdict != model.VerdictApprove {
		return
	}
	need, raised := model.RaisedByReviewer(approvalNeed(a), run.Result.Risk)
	if !raised {
		return
	}
	a.Require, a.Rule, a.Reason, a.RaisedByReviewer = factoryv1beta1.ApprovalPerson, 0, model.Clip(need.Why, 1024), true
	logf.FromContext(ctx).Info("The reviewer raised the change to a person's approval", "why", need.Why,
		"commit", status.Commit)
}

// askRules reads the Task's pull request, its changed files and its issue's
// labels, and records in status.approval what rules ask of them and of held,
// the labels that go on asking for a person. One that asks for less counts by
// who put it on (labelsNoPersonPut). What the head's reviewer raised
// (raiseForReviewer) stays while the rules leave the change to the reviewer.
func (r *TaskReconciler) askRules(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, rules model.ChangeRules, held []string, key string) error {
	provider, repo, err := r.gitRepo(ctx, unit)
	if err != nil {
		return err
	}
	change := model.ApprovalChange{Held: held}
	err = r.gitCall(ctx, func(ctx context.Context) (err error) {
		change.Files, err = provider.PullRequestFiles(ctx, repo, int(status.PullRequest))
		return err
	})
	if errors.Is(err, ports.ErrTooManyFiles) {
		change.TooManyFiles, err = true, nil
	}
	if err != nil {
		return err
	}
	if err := r.gitCall(ctx, func(ctx context.Context) error {
		pr, err := provider.GetPullRequest(ctx, repo, int(status.PullRequest))
		change.Lines = pr.Additions + pr.Deletions
		return err
	}); err != nil {
		return err
	}
	if task.Spec.Issue > 0 {
		err := r.gitCall(ctx, func(ctx context.Context) error {
			issue, err := provider.GetIssue(ctx, repo, int(task.Spec.Issue))
			change.Labels = issue.Labels
			return err
		})
		if err != nil && !errors.Is(err, ports.ErrIssueNotFound) {
			return err
		}
		if change.NoPersonPut, err = r.labelsNoPersonPut(ctx, task, unit, rules.All(), change.Labels); err != nil {
			return err
		}
	}
	need := rules.Need(change)
	before := status.Approval
	status.Approval = &factoryv1beta1.TaskApproval{Require: factoryv1beta1.ApprovalRequirement(need.Require),
		Rule: int32(need.Rule), Reason: model.Clip(need.Why, 1024), Commit: status.Commit, Rules: key}
	if before != nil && before.RaisedByReviewer && before.Commit == status.Commit &&
		need.Require == model.ApprovalReviewer {
		// Other rules that still leave this head to the reviewer keep what
		// its reviewer said of it.
		a := status.Approval
		a.Require, a.Rule, a.Reason, a.RaisedByReviewer = before.Require, 0, before.Reason, true
	}
	if before == nil || before.Require != status.Approval.Require || before.Rule != status.Approval.Rule {
		logf.FromContext(ctx).Info("Asked the approval rules", "require", need.Require, "rule", need.Rule,
			"why", need.Why, "files", len(change.Files), "lines", change.Lines, "commit", status.Commit)
	}
	return nil
}

// approveForPerson posts the agents' approval of a pull request that waits
// for a person, before the approving run ends: a spec's reviewer's approval
// (its review point), or, for a change its Crew's approval rules hold, the
// reviewer's, or after it the verifier's (the reviewer's went on the pull
// request as the verification began). What the review left for the merge
// stays in status.review.
func (r *TaskReconciler) approveForPerson(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, agents taskAgents) {
	switch {
	case isSpec(task):
		status.Review = r.reviewFrom(ctx, task, status)
		r.approve(ctx, task, status, unit, agents.reviewer)
	case status.Phase == factoryv1beta1.TaskVerifying:
		r.postVerification(ctx, task, status, unit, agents.verifier, ports.ReviewApprove)
	default:
		status.Review = r.reviewFindings(ctx, task, status)
		r.approve(ctx, task, status, unit, agents.reviewer)
	}
}

// awaitingPerson says in the status that the Task's pull request waits for a
// person, its approving run ended: a person's approval of an earlier head no
// longer counts, and the Task looks again, as the Git host does not call back.
func (r *TaskReconciler) awaitingPerson(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	step model.TaskStep) ctrl.Result {
	log := logf.FromContext(ctx)
	if isSpec(task) {
		if status.Spec != nil {
			status.Spec.ApprovedBy, status.Spec.ApprovedInChat = "", false
		}
		r.progress(task, status, metav1.ConditionTrue, model.ReasonAwaitingApproval,
			model.SpecWaitMessage(int(task.Spec.Issue), status.PullRequestURL))
		log.Info("Put the spec up for a person's approval", "url", status.PullRequestURL,
			"round", status.Round, "message", step.Message)
	} else {
		if status.Approval != nil {
			status.Approval.ApprovedBy, status.Approval.ApprovedInChat = "", false
		}
		r.progress(task, status, metav1.ConditionTrue, model.ReasonAwaitingApproval, changeWaitMessage(task, status))
		log.Info("Put the change up for a person's approval", "url", status.PullRequestURL,
			"round", status.Round, "message", step.Message)
	}
	return ctrl.Result{RequeueAfter: hostRecheck(ctx, r.checksRecheck())}
}

// changeWaitMessage is the status of a change waiting for a person.
func changeWaitMessage(task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus) string {
	why := ""
	if status.Approval != nil {
		why = status.Approval.Reason
	}
	return model.ChangeWaitMessage(int(task.Spec.Issue), status.PullRequestURL, why)
}
