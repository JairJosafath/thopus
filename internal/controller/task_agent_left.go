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
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A Task whose outside Agent its Crew stopped naming (#985; model.NextAgentLeft).

// ConditionAgentNamed says whether a Crew names a Task's outside Agent in its
// spot: True since one was seen to, False since none does, whose transition
// starts the Agent's grace. A Task that never had it True is not a Crew's
// work dropped, but one made by hand that no Crew's access covers.
const ConditionAgentNamed = "AgentNamed"

// agentNamed notes that a Crew names the Task's outside Agent.
func (r *TaskReconciler) agentNamed(task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	spot model.NamedSpot) {
	setCondition(&status.Conditions, task.Generation, ConditionAgentNamed, metav1.ConditionTrue, "Named",
		fmt.Sprintf("A Crew of Unit %s names Agent %s as its %s", task.Spec.UnitRef.Name, spot.Agent, spot.Spot))
}

// crewsWork reports whether the Task is work a Crew gave its outside Agent:
// one a Crew started, or one a Crew was seen to name the Agent of.
func crewsWork(task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus) bool {
	return task.Labels[LabelCrew] != "" || apimeta.FindStatusCondition(status.Conditions, ConditionAgentNamed) != nil
}

// agentMissing is the reconcile of a Task whose Agent is missing, as status
// says already: the Task waits for it, unless it was an outside Agent that no
// Crew names any more, whose work ends.
func (r *TaskReconciler) agentMissing(ctx context.Context, task *factoryv1beta1.Task,
	status *factoryv1beta1.TaskStatus, unit *factoryv1beta1.Unit) (ctrl.Result, error) {
	left, err := r.refusedLeft(ctx, task, status, unit)
	if err != nil {
		return ctrl.Result{}, err
	}
	if left == nil {
		left = &ctrl.Result{}
	}
	return *left, r.writeStatus(ctx, task, status)
}

// refusedLeft is agentLeft for a Task that can't go on whatever it handed in:
// its outside Agent was deleted, or no longer lists the spot. Nil, with
// nothing said, while a Crew names the Agent, or none ever did.
func (r *TaskReconciler) refusedLeft(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit) (*ctrl.Result, error) {
	if unit == nil || apimeta.FindStatusCondition(status.Conditions, ConditionAgentNamed) == nil {
		return nil, nil
	}
	spot := taskSpot(task)
	named, err := crewNames(ctx, r.Client, task.Namespace, unit.Name, spot)
	if named || err != nil {
		return nil, err
	}
	agent := &factoryv1beta1.Agent{}
	err = r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: spot.Agent}, agent)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	if err != nil || agent.Spec.External == nil {
		agent = nil
	}
	_, result, err := r.agentLeft(ctx, task, status, unit, spot, agent, true)
	return &result, err
}

// taskSpot is the spot the Task's agentRef stands in.
func taskSpot(task *factoryv1beta1.Task) model.NamedSpot {
	return model.TaskSpots(model.TaskWork{Kind: string(task.Spec.Kind), Benchmark: task.Spec.Benchmark != nil,
		Agent: task.Spec.AgentRef.Name})[0]
}

// agentLeft does what a Task does once no Crew names its outside Agent in
// spot (model.NextAgentLeft): agent is nil once it was deleted too, and stuck
// means that nothing of the Task can go on. It reports
// whether the Task goes on, and otherwise says in status why it waits or that
// it ended, with when to look again.
func (r *TaskReconciler) agentLeft(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, spot model.NamedSpot, agent *factoryv1beta1.Agent, stuck bool) (bool, ctrl.Result, error) {
	facts := model.AgentLeftFacts{Phase: string(status.Phase), Stuck: stuck, Since: r.now(),
		Grace: model.ClaimGrace, Now: r.now()}
	seen := false
	if c := apimeta.FindStatusCondition(status.Conditions, ConditionAgentNamed); c != nil &&
		c.Status == metav1.ConditionFalse {
		facts.Since, seen = c.LastTransitionTime.Time, true
	}
	var outside *outsideWorkers
	if agent != nil {
		turn := r.newTaskTurn(task, status, unit, taskAgents{implementer: agent, reviewer: agent})
		turn.goOutside(agent)
		outside = turn.outside
		facts.Grace = outside.grace()
		if status.Phase == factoryv1beta1.TaskImplementing {
			run, err := outside.Run(ctx, task.Name, int(status.Round), outsideRunRole(task))
			if err != nil {
				return false, ctrl.Result{}, err
			}
			// An answer read as the drop is first seen counts, whatever the
			// host's clock says; one given later only while the Agent is named.
			facts.Answered = run.Done && !run.Interrupted && run.Markers != nil &&
				(!seen || !run.Markers.AnsweredAt.After(facts.Since))
		}
	}
	step := model.NextAgentLeft(facts)
	if step == model.AgentLeftEnd {
		// The cache may not have a Crew that names the Agent again yet.
		named, err := crewNames(ctx, r.APIReader, task.Namespace, unit.Name, spot)
		if err != nil {
			return false, ctrl.Result{}, err
		}
		if named {
			return false, ctrl.Result{RequeueAfter: time.Second}, nil
		}
		return false, ctrl.Result{}, r.endAgentLeft(ctx, task, status, unit, spot, outside)
	}
	until := facts.Since.Add(facts.Grace)
	message := model.AgentLeftWaits(unit.Name, spot, until)
	if step == model.AgentLeftGoOn {
		message = model.AgentLeftGoesOn(unit.Name, spot)
	}
	apimeta.SetStatusCondition(&status.Conditions, metav1.Condition{Type: ConditionAgentNamed,
		Status: metav1.ConditionFalse, Reason: model.ReasonAgentLeftCrew, Message: message,
		ObservedGeneration: task.Generation, LastTransitionTime: metav1.NewTime(facts.Since)})
	if step == model.AgentLeftGoOn {
		return true, ctrl.Result{}, nil
	}
	apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionNeedsYou)
	r.progress(task, status, metav1.ConditionFalse, model.ReasonAgentLeftCrew, message)
	return false, ctrl.Result{RequeueAfter: max(time.Second, min(until.Sub(facts.Now), r.externalRecheck()))}, nil
}

// outsideRunRole is the role the Task's outside turns are.
func outsideRunRole(task *factoryv1beta1.Task) string {
	if isTriage(task) {
		return model.RoleTriager
	}
	return model.RoleImplementer
}

// endAgentLeft ends a Task whose outside Agent left its Crew for good: its
// run, its proposal, and its issue, which the Crew starts again with the Agent
// it names now, or a person when it names none for the job. outside is nil
// once the Agent was deleted. What fails on the Git host fails the
// reconcile, so the issue never stays with a Task that ended.
func (r *TaskReconciler) endAgentLeft(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, spot model.NamedSpot, outside *outsideWorkers) error {
	if outside != nil && status.Phase == factoryv1beta1.TaskImplementing {
		if err := outside.End(ctx, task.Name, int(status.Round), outsideRunRole(task), model.EndLeft); err != nil {
			return err
		}
	}
	if status.Sandbox != "" {
		if err := r.endRun(ctx, task, status); err != nil {
			return err
		}
	}
	again, err := r.crewTakesAgain(ctx, task)
	if err != nil {
		return err
	}
	message := model.AgentLeftEnds(unit.Name, spot, status.PullRequestURL, status.Branch, again)
	if !isTriage(task) {
		// A triage's issue stays proposed: the triager named now, or a
		// person, decides it.
		if err := r.returnIssue(ctx, task, unit, message, again); err != nil {
			return err
		}
	}
	r.comment(ctx, task, status, unit, message)
	r.dropProposal(ctx, task, status, unit)
	apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionNeedsYou)
	setCondition(&status.Conditions, task.Generation, ConditionAgentNamed, metav1.ConditionFalse,
		model.ReasonAgentLeftCrew, message)
	r.finish(task, status, factoryv1beta1.TaskFailed, metav1.ConditionFalse, model.ReasonAgentLeftCrew, message)
	logf.FromContext(ctx).Info("Ended Task whose outside Agent left its Crew", "agent", spot.Agent, "again", again)
	return nil
}

// crewTakesAgain reports whether a Crew of the Task's Unit names an Agent for
// the Task's job now, and so starts it again by itself.
func (r *TaskReconciler) crewTakesAgain(ctx context.Context, task *factoryv1beta1.Task) (bool, error) {
	var crews factoryv1beta1.CrewList
	if err := r.APIReader.List(ctx, &crews, client.InNamespace(task.Namespace)); err != nil {
		return false, err
	}
	return slices.ContainsFunc(crews.Items, func(crew factoryv1beta1.Crew) bool {
		switch {
		case crew.Spec.UnitRef.Name != task.Spec.UnitRef.Name || !crew.DeletionTimestamp.IsZero():
			return false
		case isTriage(task):
			return crew.Spec.Triager != nil
		case isSpec(task):
			return crew.Spec.SpecWriter != nil
		}
		return true
	}), nil
}

// returnIssue gives the Task's issue back, saying why: to the Crew (again),
// labelled as it was before the Task took it, or to a person. An issue that is
// closed, gone, or that a person labelled otherwise since is left as it is.
func (r *TaskReconciler) returnIssue(ctx context.Context, task *factoryv1beta1.Task, unit *factoryv1beta1.Unit,
	why string, again bool) error {
	provider, repo, err := r.gitRepo(ctx, unit)
	if err != nil {
		return err
	}
	n := int(task.Spec.Issue)
	var issue ports.Issue
	err = r.gitCall(ctx, func(ctx context.Context) (err error) {
		issue, err = provider.GetIssue(ctx, repo, n)
		return err
	})
	if errors.Is(err, ports.ErrIssueNotFound) || err == nil && issue.State == stateClosed {
		return nil
	}
	if err != nil {
		return err
	}
	if !again {
		r.handBack(ctx, task, unit, why)
		return nil
	}
	label := model.LabelReady
	if isSpec(task) {
		label = model.LabelNeedsSpec
	}
	if slices.Contains(issue.Labels, model.LabelInProgress) || slices.Contains(issue.Labels, model.LabelSpecReview) {
		calls := []func(context.Context) error{
			func(ctx context.Context) error { return provider.EnsureLabels(ctx, repo, issueLabels()) },
			func(ctx context.Context) error { return provider.AddIssueLabel(ctx, repo, n, label) },
			// The exclusive scope drops them too, but not where the labels
			// came over non-exclusive from a migration (#2039).
			func(ctx context.Context) error { return provider.RemoveIssueLabel(ctx, repo, n, model.LabelInProgress) },
			func(ctx context.Context) error { return provider.RemoveIssueLabel(ctx, repo, n, model.LabelSpecReview) },
		}
		for _, call := range calls {
			if err := r.gitCall(ctx, call); err != nil {
				return err
			}
		}
	}
	logNotes(ctx, task, []error{r.gitCall(ctx, func(ctx context.Context) error {
		return provider.CommentIssue(ctx, repo, n, fmt.Sprintf("Task `%s` ended: %s", task.Name, why))
	})})
	return nil
}

// continueTry has an issue's first run go on from an earlier try: its open
// pull request (continueEarlierTry), else the branch an outside Agent that
// left its Crew worked on, whose commits nobody has reviewed.
func (r *TaskReconciler) continueTry(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus) (string, error) {
	commit, err := r.continueEarlierTry(ctx, provider, repo, task, status)
	if err != nil || commit != "" || status.Continues != "" {
		return commit, err
	}
	var list factoryv1beta1.TaskList
	if err := r.List(ctx, &list, client.InNamespace(task.Namespace),
		client.MatchingFields{indexTaskUnit: task.Spec.UnitRef.Name}); err != nil {
		return "", err
	}
	var tries []model.LeftTry
	agents := map[string]string{}
	for i := range list.Items {
		t := &list.Items[i]
		if t.Spec.Issue != task.Spec.Issue || !sameKind(t, task) || isTriage(t) {
			continue
		}
		agents[t.Name] = t.Spec.AgentRef.Name
		tries = append(tries, model.LeftTry{Name: t.Name, Created: t.CreationTimestamp.Unix(),
			Left: failedAgentLeft(&t.Status), Branch: t.Status.Branch})
	}
	left, ok := model.LeftBranch(task.Name, task.CreationTimestamp.Unix(), tries)
	if !ok {
		return "", nil
	}
	head, err := provider.BranchCommit(ctx, repo, left.Branch)
	if err != nil {
		return "", err
	}
	base, err := provider.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		return "", err
	}
	if head == "" || head == base {
		return "", nil // nothing was pushed: the Task works on its own branch
	}
	status.Branch = left.Branch
	status.Feedback = cmp.Or(status.Feedback, model.LeftBranchFeedback(agents[left.Name]))
	logf.FromContext(ctx).Info("Continuing the branch of an outside Agent that left the Crew", "branch", left.Branch,
		"earlierTask", left.Name)
	return "", nil
}

// workedOutside are the accounts, lower case, that the namespace's external
// Agents work as, and those the operator offered the Task's issue to, whose
// Agent may be gone.
func (r *TaskReconciler) workedOutside(ctx context.Context, task *factoryv1beta1.Task, git gitAccess,
	repo ports.Repository) ([]string, error) {
	var agents factoryv1beta1.AgentList
	if err := r.List(ctx, &agents, client.InNamespace(task.Namespace)); err != nil {
		return nil, err
	}
	var out []string
	for _, a := range agents.Items {
		if a.Spec.External != nil {
			out = append(out, strings.ToLower(a.Spec.External.Account))
		}
	}
	host, ok := git.provider.(ports.IssueComments)
	if !ok || task.Spec.Issue == 0 {
		return out, nil // no offer was ever posted there
	}
	var comments []model.HostComment
	err := r.gitCall(ctx, func(ctx context.Context) error {
		found, err := host.ListIssueComments(ctx, repo, int(task.Spec.Issue))
		for _, c := range found {
			comments = append(comments, model.HostComment{ID: c.ID, Author: c.Author, Created: c.Created, Body: c.Body})
		}
		return err
	})
	return append(out, model.OfferedAccounts(comments, git.creds.Username, git.gitProvider.Status.OperatorLogin)...), err
}

// failedAgentLeft reports whether a Task ended because no Crew names its
// outside Agent any more.
func failedAgentLeft(status *factoryv1beta1.TaskStatus) bool {
	if status.Phase != factoryv1beta1.TaskFailed {
		return false
	}
	cond := apimeta.FindStatusCondition(status.Conditions, ConditionSucceeded)
	return cond != nil && cond.Reason == model.ReasonAgentLeftCrew
}
