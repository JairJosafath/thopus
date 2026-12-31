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

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Problem's half of a round planned outside the cluster (#962;
// docs/plans/done/plan-with-your-own-ai.md, step 6): the round's issue, the account's
// write access to the planning repository, and starting the round again with
// another planner. The Task's half is task_plan_outside.go.
//
// The access lasts as long as the round's Plan Task is the account's to do, and
// no longer: a round that ended, another planner, a stopped or deleted Agent and
// a deleted Problem each take it away. As with a Unit's (unit_outside.go), an
// account is listed in the status before its access is given and dropped once it
// is taken away, and the Problem holds outsideAccessFinalizer while one or an
// issue is listed, so an operator that stopped halfway finds what it left.

// outsidePlannerAgent is the Agent the Problem names as its planner, nil when it
// is missing.
func (r *ProblemReconciler) outsidePlannerAgent(ctx context.Context, problem *factoryv1beta1.Problem) (*factoryv1beta1.Agent, error) {
	agent := &factoryv1beta1.Agent{}
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: problem.Spec.Agents.Planner.Name}, agent)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	return agent, err
}

// isExternal reports whether agent, which may be missing, runs outside.
func isExternal(agent *factoryv1beta1.Agent) bool { return agent != nil && agent.Spec.External != nil }

// plannerRefused says why an external Agent can't plan, "" when it can and for
// one inside the cluster.
func plannerRefused(agent *factoryv1beta1.Agent) string {
	outside, refused := model.ExternalRun(model.SpotPlanner, externalAgent(agent), true)
	if refused == "" && outside {
		refused = notConnectable(agent)
	}
	return refused
}

// tendMode is the autopilot the Problem's failed issues are tended by: Off while
// its planner is outside, so they wait for the person (model.TendMode).
func (r *ProblemReconciler) tendMode(ctx context.Context, problem *factoryv1beta1.Problem) (string, error) {
	agent, err := r.outsidePlannerAgent(ctx, problem)
	return model.TendMode(problem.Spec.Autopilot, isExternal(agent)), err
}

// offeredRound reports whether the Problem's round is one whose plan may be offered
// outside: a prompt's own, not a tending round, a pass or a draft.
func offeredRound(status *factoryv1beta1.ProblemStatus) bool {
	return status.Round > 0 && !roundOver(status) &&
		model.PlanNotOffered(tending(status), model.PassStep(roundStep(status))) == ""
}

// wantedPlanner is the account that should have write access to the planning
// repository now, nil for none, and every external Agent's account in the
// namespace, which no two may share.
func (r *ProblemReconciler) wantedPlanner(ctx context.Context, problem *factoryv1beta1.Problem) (
	want *model.OutsideAccount, all []model.OutsideAccount, err error) {
	if problem.Status.RepositoryURL == "" || !offeredRound(&problem.Status) {
		return nil, nil, nil
	}
	agent, err := r.outsidePlannerAgent(ctx, problem)
	if err != nil || !isExternal(agent) || !agent.DeletionTimestamp.IsZero() || plannerRefused(agent) != "" {
		return nil, nil, err
	}
	var task factoryv1beta1.Task
	err = r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: planTaskName(problem.Name, problem.Status.Round)}, &task)
	if err != nil {
		return nil, nil, client.IgnoreNotFound(err)
	}
	if !metav1.IsControlledBy(&task, problem) || !task.DeletionTimestamp.IsZero() || isFinal(task.Status.Phase) ||
		task.Spec.Issue == 0 || task.Spec.AgentRef.Name != agent.Name {
		return nil, nil, nil
	}
	var agents factoryv1beta1.AgentList
	if err := r.List(ctx, &agents, client.InNamespace(problem.Namespace)); err != nil {
		return nil, nil, err
	}
	for _, a := range agents.Items {
		if a.Spec.External != nil && a.DeletionTimestamp.IsZero() {
			all = append(all, model.OutsideAccount{Agent: a.Name, Account: a.Spec.External.Account})
		}
	}
	return &model.OutsideAccount{Agent: agent.Name, Account: agent.Spec.External.Account}, all, nil
}

// planningHost is the Git host as the operator, with the issues and comments a
// round outside needs, the Problem's repository, and the operator's login.
func (r *ProblemReconciler) planningHost(ctx context.Context, problem *factoryv1beta1.Problem) (
	host outsideHost, repo ports.Repository, operator string, err error) {
	name := problem.Spec.GitProviderRef.Name
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, problem.Namespace, name)
	if err != nil {
		return nil, repo, "", err
	}
	host, ok := git.provider.(outsideHost)
	if !ok {
		return nil, repo, "", fmt.Errorf("the Git host of GitProvider %s reads no issue comments, which a round outside "+
			"the cluster needs", name)
	}
	return host, host.Repository(problemRepository(problem)),
		cmp.Or(git.gitProvider.Status.OperatorLogin, git.creds.Username), nil
}

// saveStatus writes the status at once, on the version the Problem was read at.
func (r *ProblemReconciler) saveStatus(ctx context.Context, problem, orig *factoryv1beta1.Problem) error {
	if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
		return err
	}
	*orig = *problem.DeepCopy()
	return nil
}

// outsidePlanner brings the access to the planning repository up to what the
// round needs, and closes the round's issue once the round is over. A host that
// fails is asked again at the NeedsInput recheck.
func (r *ProblemReconciler) outsidePlanner(ctx context.Context, problem, orig *factoryv1beta1.Problem) (ctrl.Result, error) {
	status := &problem.Status
	want, all, err := r.wantedPlanner(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	if want == nil && len(status.OutsideAccounts) == 0 && status.PlanIssue == nil {
		return ctrl.Result{}, r.setFinalizer(ctx, problem, outsideAccessFinalizer, false)
	}
	log, later := logf.FromContext(ctx), ctrl.Result{RequeueAfter: r.needsInputRecheck()}
	host, repo, operator, err := r.planningHost(ctx, problem)
	if err != nil {
		log.Info("Could not reach the Git host for the outside planner's access; trying again", "error", err.Error())
		return later, nil
	}
	if repo.WebURL != status.RepositoryURL {
		return later, nil // the Problem is moving: leaveOutside ends what it had
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	again := false
	for _, a := range slices.Clone(status.OutsideAccounts) {
		if want != nil && a.Agent == want.Agent && a.Account == want.Account {
			continue
		}
		if err := r.takeAccess(gitCtx, host, repo, problem, a); err != nil {
			log.Info("Could not take an outside account's access away; trying again", "account", a.Account, "error", err.Error())
			again = true
			continue
		}
		dropOutsideAccount(status, a.Agent)
		if err := r.saveStatus(ctx, problem, orig); err != nil {
			return ctrl.Result{}, err
		}
	}
	if issue := status.PlanIssue; issue != nil && (roundOver(status) || issue.Round != status.Round) {
		if err := closePlanIssue(gitCtx, host, repo, int(issue.Number), ""); err != nil {
			log.Info("Could not close the round's issue; trying again", "issue", issue.Number, "error", err.Error())
			again = true
		} else {
			status.PlanIssue = nil
			if err := r.saveStatus(ctx, problem, orig); err != nil {
				return ctrl.Result{}, err
			}
		}
	}
	if want != nil {
		retry, err := r.givePlannerAccess(ctx, gitCtx, host, repo, problem, orig, *want, operator, all)
		if err != nil {
			return ctrl.Result{}, err
		}
		again = again || retry
	}
	if len(status.OutsideAccounts) == 0 && status.PlanIssue == nil {
		if err := r.setFinalizer(ctx, problem, outsideAccessFinalizer, false); err != nil {
			return ctrl.Result{}, err
		}
	}
	if again {
		return later, nil
	}
	return ctrl.Result{}, nil
}

// takeAccess takes a's write access to repo away, if the operator gave it.
func (r *ProblemReconciler) takeAccess(ctx context.Context, host ports.GitHost, repo ports.Repository,
	problem *factoryv1beta1.Problem, a factoryv1beta1.UnitOutsideAccount) error {
	if !ours(a) {
		return nil
	}
	if err := host.RemoveAccountAccess(ctx, repo, a.Account); err != nil {
		return err
	}
	r.event(problem, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess", fmt.Sprintf(
		"Took account %s's write access to %s away: Agent %s plans no round there now", a.Account, repo.Name, a.Agent))
	return nil
}

func dropOutsideAccount(status *factoryv1beta1.ProblemStatus, agent string) {
	status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
		func(o factoryv1beta1.UnitOutsideAccount) bool { return o.Agent == agent })
}

// givePlannerAccess gives want's account write access to repo, and reports whether
// to look again. It is judged as a Unit's outside account is (judgeAccount). main
// is protected again first: from here on somebody else may push. So is CI turned
// off, before anything is given: a planning repository runs none.
func (r *ProblemReconciler) givePlannerAccess(ctx, gitCtx context.Context, host ports.GitHost, repo ports.Repository,
	problem, orig *factoryv1beta1.Problem, want model.OutsideAccount, operator string, all []model.OutsideAccount) (bool, error) {
	status, log := &problem.Status, logf.FromContext(ctx)
	find := func() *factoryv1beta1.UnitOutsideAccount {
		i := slices.IndexFunc(status.OutsideAccounts, func(o factoryv1beta1.UnitOutsideAccount) bool { return o.Agent == want.Agent })
		if i < 0 {
			return nil
		}
		return &status.OutsideAccounts[i]
	}
	have := find()
	if have != nil && ours(*have) && have.Reason != model.ReasonWaitingForAccess {
		return have.State == factoryv1beta1.OutsideAccessNotInvited && readInvited(gitCtx, host, repo, have), nil
	}
	if have == nil || !ours(*have) {
		entry, give := judgeAccount(gitCtx, host, repo, want, operator, problem.Namespace, all)
		if give {
			if err := host.DisableCI(gitCtx, repo); err != nil {
				give, entry.Reason = false, model.ReasonCINotOff
				entry.Message = model.Clip(fmt.Sprintf("Account %s gets no access to %s until its CI is off, as a planning "+
					"repository runs no CI, and the Git host did not turn it off: %v", want.Account, repo.Name, err), 1024)
			}
		}
		if !give && entry.Reason == "" {
			log.Info("Could not read an outside account's access; trying again", "account", want.Account, "error", entry.Message)
			return true, nil
		}
		if !give {
			if have == nil || *have != entry {
				r.event(problem, corev1.EventTypeWarning, eventOutsideAccessRefused, "GiveAccess", entry.Message)
			}
			setOutsideAccount(&status.OutsideAccounts, entry)
			return true, nil // the host may say otherwise once a person changed it
		}
		if err := r.setFinalizer(ctx, problem, outsideAccessFinalizer, true); err != nil {
			return false, err
		}
		entry.State, entry.Reason = factoryv1beta1.OutsideAccessNotInvited, model.ReasonWaitingForAccess
		entry.Message = "Giving the account write access"
		setOutsideAccount(&status.OutsideAccounts, entry)
		if err := r.saveStatus(ctx, problem, orig); err != nil {
			return false, err
		}
	}
	err := host.ProtectBranch(gitCtx, repo, ports.DefaultBranch, ports.BranchRule{OperatorPushes: true})
	if err == nil {
		err = host.GiveWriteAccess(gitCtx, repo, want.Account)
	}
	if err != nil {
		log.Info("Could not give an outside account write access; trying again", "account", want.Account, "error", err.Error())
		return true, nil
	}
	r.event(problem, corev1.EventTypeNormal, eventOutsideAccessGiven, "GiveAccess", fmt.Sprintf(
		"Gave account %s of external Agent %s write access to %s while it plans round %d", want.Account, want.Agent,
		repo.Name, status.Round))
	return readInvited(gitCtx, host, repo, find()), nil
}

// closePlanIssue closes a round's issue. With operator, the login that posts there,
// whoever works on it is told first that the run ended: nothing they post counts
// any more. An issue that is gone is closed.
func closePlanIssue(ctx context.Context, host outsideHost, repo ports.Repository, number int, operator string) error {
	if operator != "" {
		comments, err := host.ListIssueComments(ctx, repo, number)
		if errors.Is(err, ports.ErrIssueNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		told := false
		for _, c := range comments {
			if m, ok := model.ParseMarker(model.HostComment{Body: c.Body}); ok && strings.EqualFold(c.Author, operator) {
				told = m.Kind == model.MarkerEnded || told && m.Kind != model.MarkerOffer
			}
		}
		if len(comments) > 0 && !told {
			line, err := model.EndedMarker(model.EndLeft)
			if err != nil {
				return err
			}
			if _, err := host.PostIssueComment(ctx, repo, number, line+"\n\nThe operator ended this run: another agent "+
				"plans, or the round starts again. What is posted here counts for nothing."); err != nil {
				return err
			}
		}
	}
	if err := host.CloseIssue(ctx, repo, number); err != nil && !errors.Is(err, ports.ErrIssueNotFound) {
		return err
	}
	return nil
}

// replacePlanner starts the round again when the Problem names another planner
// and one of the two is outside (model.ReplacesPlanner): the outside run is told
// that it ended, its issue is closed, and the Task goes with its plan. What a
// person asked of that plan is kept for the next planner. It reports whether it
// did; the next reconcile makes the new Task, once the old account's access and
// branch are gone (readyRoundTask).
func (r *ProblemReconciler) replacePlanner(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	task *factoryv1beta1.Task) (bool, error) {
	status := &problem.Status
	agent, err := r.outsidePlannerAgent(ctx, problem)
	if err != nil {
		return false, err
	}
	facts := model.PlannerFacts{Phase: string(task.Status.Phase), Fixed: !offeredRound(status) || roundPasses(status) != nil,
		Agent: task.Spec.AgentRef.Name, Issue: int(task.Spec.Issue), Planner: problem.Spec.Agents.Planner.Name,
		Outside: isExternal(agent), Missing: agent == nil}
	if a := task.Status.Approval; a != nil {
		facts.Approved = a.ApprovedBy != ""
	}
	if issue := status.PlanIssue; issue != nil && issue.Round == status.Round {
		facts.OpenIssue = int(issue.Number)
	}
	if !model.ReplacesPlanner(facts) {
		return false, nil
	}
	if task.Status.ChangesAsked != nil && task.Status.Feedback != "" {
		status.PlanChanges = &factoryv1beta1.ProblemPlanChanges{Round: status.Round, Feedback: model.Clip(task.Status.Feedback, 65536)}
	}
	if err := r.dropPlanIssue(ctx, problem); err != nil {
		return false, err
	}
	status.Proposal = nil
	// The project's record may lack what the Task's runs cost, and it can't be
	// read once the Task is gone (#943).
	if err := r.recordProjectDay(ctx, problem.Namespace); err != nil {
		return false, err
	}
	if err := r.saveStatus(ctx, problem, orig); err != nil {
		return false, err
	}
	// The Task as it was read: an approval given since keeps it.
	err = r.Delete(ctx, task, client.Preconditions{UID: &task.UID, ResourceVersion: &task.ResourceVersion})
	if apierrors.IsConflict(err) {
		return false, fmt.Errorf("%w: %w", errStaleProblem, err)
	}
	if client.IgnoreNotFound(err) != nil {
		return false, err
	}
	logf.FromContext(ctx).Info("Started Problem round again with another planner", "round", status.Round,
		"planner", facts.Planner, "was", facts.Agent, "outside", facts.Outside)
	return true, nil
}

// dropPlanIssue ends the run on the round's issue, closes it, and takes it off the
// status, which the caller writes.
func (r *ProblemReconciler) dropPlanIssue(ctx context.Context, problem *factoryv1beta1.Problem) error {
	issue := problem.Status.PlanIssue
	if issue == nil {
		return nil
	}
	host, repo, operator, err := r.planningHost(ctx, problem)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	if err := closePlanIssue(gitCtx, host, repo, int(issue.Number), operator); err != nil {
		return fmt.Errorf("closing issue #%d of the round's last planner: %w", issue.Number, err)
	}
	problem.Status.PlanIssue = nil
	return nil
}

// readyRoundTask readies what task, a Plan Task about to be made, starts from, and
// reports whether it is there already. A branch of its name was pushed for a Task
// that is gone: it is deleted, once no account but the planner's can push to it
// again, so no planner goes on from what nobody has on record. A round planned
// outside gets its issue, which the Task names.
func (r *ProblemReconciler) readyRoundTask(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	task *factoryv1beta1.Task) (there bool, err error) {
	var live factoryv1beta1.Task
	err = r.APIReader.Get(ctx, client.ObjectKeyFromObject(task), &live)
	if err == nil {
		if err := r.planTaskInTheWay(problem, &live); err != nil {
			return false, err
		}
		if !live.DeletionTimestamp.IsZero() {
			return false, errWaitsForRemoval{fmt.Sprintf("Task %s is being removed: the round starts again once it is gone", live.Name)}
		}
		return true, nil
	}
	if !apierrors.IsNotFound(err) {
		return false, err
	}
	status := &problem.Status
	agent, err := r.outsidePlannerAgent(ctx, problem)
	if err != nil {
		return false, err
	}
	step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep])
	outside := isExternal(agent)
	if outside && step != "" {
		// The round's plan was made inside, and what follows it is too.
		var first factoryv1beta1.Task
		err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: planTaskName(problem.Name, status.Round)}, &first)
		if client.IgnoreNotFound(err) != nil {
			return false, err
		}
		if err == nil && first.Spec.Issue == 0 {
			task.Spec.AgentRef, outside = first.Spec.AgentRef, false
		}
	}
	if outside {
		if why := model.PlanNotOffered(tending(status), step); why != "" {
			return false, errNeedsInput{fmt.Sprintf("Agent %s plans outside the cluster, and round %d can't go there: %s. "+
				"Name an Agent of the cluster in spec.agents.planner, so the round can go on", agent.Name, status.Round, why)}
		}
		if err := r.needAgents(ctx, problem, "planner"); err != nil {
			return false, err
		}
	}
	for _, a := range status.OutsideAccounts {
		if ours(a) && (!outside || a.Agent != agent.Name || !strings.EqualFold(a.Account, agent.Spec.External.Account)) {
			return false, errWaitsForRemoval{fmt.Sprintf("Account %s still has write access to the Problem's repository: "+
				"the round starts once the Git host took it away", a.Account)}
		}
	}
	host, repo, _, err := r.planningHost(ctx, problem)
	if err != nil {
		return false, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	branch := model.PassBranch(int(status.Round), step)
	has, err := host.HasBranch(gitCtx, repo, branch)
	if err != nil {
		return false, err
	}
	if has {
		if err := host.DeleteBranch(gitCtx, repo, branch); err != nil {
			return false, fmt.Errorf("deleting branch %s of a planner that is gone: %w", branch, err)
		}
		logf.FromContext(ctx).Info("Deleted the branch of a planner that is gone", "branch", branch, "round", status.Round)
	}
	if step != "" {
		return false, nil
	}
	if outside {
		return false, r.openPlanIssue(ctx, gitCtx, host, repo, problem, orig, task)
	}
	if status.PlanIssue != nil {
		if err := r.dropPlanIssue(ctx, problem); err != nil {
			return false, err
		}
		return false, r.saveStatus(ctx, problem, orig)
	}
	return false, nil
}

// openPlanIssue has task name an issue of the round that nobody wrote on: the one
// on record, one the operator opened and had no time to record, or a new one. An
// older Task's holds its offers and claims, which would count for this one's, so
// it is closed.
func (r *ProblemReconciler) openPlanIssue(ctx, gitCtx context.Context, host outsideHost, repo ports.Repository,
	problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task) error {
	status := &problem.Status
	if err := r.setFinalizer(ctx, problem, outsideAccessFinalizer, true); err != nil {
		return err
	}
	if issue := status.PlanIssue; issue != nil {
		fresh, err := unusedIssue(gitCtx, host, repo, int(issue.Number))
		if err != nil {
			return err
		}
		if fresh && issue.Round == status.Round {
			task.Spec.Issue = issue.Number
			return nil
		}
		if err := r.dropPlanIssue(ctx, problem); err != nil {
			return err
		}
	}
	if err := host.EnsureLabels(gitCtx, repo, issueLabels()); err != nil {
		return err
	}
	open, err := host.ListIssues(gitCtx, repo, model.LabelInProgress)
	if err != nil {
		return err
	}
	var found *ports.Issue
	for i := range open {
		if !model.IsPlanIssueBody(open[i].Body, problem.Name, int(status.Round)) {
			continue
		}
		fresh, err := unusedIssue(gitCtx, host, repo, open[i].Number)
		if err != nil {
			return err
		}
		if fresh {
			found = &open[i]
			break
		}
	}
	if found == nil {
		made, err := host.CreateIssue(gitCtx, repo, model.PlanIssueTitle(int(status.Round)),
			model.PlanIssueBody(problem.Name, int(status.Round)), []string{model.LabelInProgress}, 0)
		if err != nil {
			return err
		}
		found = &made
	}
	status.PlanIssue = &factoryv1beta1.ProblemPlanIssue{Round: status.Round, Number: int32(found.Number), URL: model.Clip(found.URL, 2048)}
	if err := r.saveStatus(ctx, problem, orig); err != nil {
		return err
	}
	task.Spec.Issue = int32(found.Number)
	logf.FromContext(ctx).Info("Opened the issue of a round planned outside", "round", status.Round, "issue", found.Number)
	return nil
}

// unusedIssue reports whether the issue is open and has no comment.
func unusedIssue(ctx context.Context, host outsideHost, repo ports.Repository, number int) (bool, error) {
	issue, err := host.GetIssue(ctx, repo, number)
	if errors.Is(err, ports.ErrIssueNotFound) {
		return false, nil
	}
	if err != nil || issue.State != "open" {
		return false, err
	}
	comments, err := host.ListIssueComments(ctx, repo, number)
	return err == nil && len(comments) == 0, err
}

// leaveOutside takes what a round outside has in the repository old away before
// the Problem leaves it: the accounts' access, which is left with an Event when
// old is on another Git host by now, and the issue, whose Task starts again.
func (r *ProblemReconciler) leaveOutside(ctx, gitCtx context.Context, provider ports.GitHost,
	problem *factoryv1beta1.Problem, old ports.Repository) error {
	status := &problem.Status
	reached := old.WebURL == status.RepositoryURL
	for _, a := range slices.Clone(status.OutsideAccounts) {
		if !reached {
			if ours(a) {
				r.leftOutside(ctx, problem, a, "the Problem moved to another Git host")
			}
		} else if err := r.takeAccess(gitCtx, provider, old, problem, a); err != nil {
			return fmt.Errorf("taking account %s's access to %s away: %w", a.Account, old.Name, err)
		}
		dropOutsideAccount(status, a.Agent)
	}
	if issue := status.PlanIssue; issue != nil {
		if reached {
			return r.dropPlanIssue(ctx, problem)
		}
		status.PlanIssue = nil
	}
	return nil
}

// leftOutside records that a's access stays on the Git host, and why.
func (r *ProblemReconciler) leftOutside(ctx context.Context, problem *factoryv1beta1.Problem,
	a factoryv1beta1.UnitOutsideAccount, why string) {
	logf.FromContext(ctx).Info("Left an outside account's access on the Git host", "account", a.Account, "reason", why)
	r.event(problem, corev1.EventTypeWarning, eventOutsideAccessLeft, "LeaveAccess",
		model.OutsideAccessLeftMessage(a.Account, problem.Status.RepositoryURL, why))
}

// releaseOutside takes away the access a deleted Problem gave and closes its
// round's issue, before its bot goes. It returns when to try again, zero once the
// Problem may go. A host that fails is given up on as deleteBot does; what is left
// there is said in an OutsideAccessLeft Event.
func (r *ProblemReconciler) releaseOutside(ctx context.Context, problem *factoryv1beta1.Problem) (time.Duration, error) {
	if !controllerutil.ContainsFinalizer(problem, outsideAccessFinalizer) {
		return 0, nil
	}
	log, status, orig := logf.FromContext(ctx), &problem.Status, problem.DeepCopy()
	host, repo, operator, failed := r.planningHost(ctx, problem)
	if failed == nil && repo.WebURL != status.RepositoryURL {
		failed = fmt.Errorf("repository %s is not on GitProvider %s", status.RepositoryURL, problem.Spec.GitProviderRef.Name)
	}
	if failed == nil {
		gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
		defer cancel()
		for _, a := range slices.Clone(status.OutsideAccounts) {
			if err := r.takeAccess(gitCtx, host, repo, problem, a); err != nil {
				failed = errors.Join(failed, err)
				continue
			}
			dropOutsideAccount(status, a.Agent)
		}
		if issue := status.PlanIssue; issue != nil {
			if err := closePlanIssue(gitCtx, host, repo, int(issue.Number), operator); err != nil {
				failed = errors.Join(failed, err)
			} else {
				status.PlanIssue = nil
			}
		}
		if err := r.saveStatus(ctx, problem, orig); err != nil {
			return 0, client.IgnoreNotFound(err)
		}
	}
	if failed != nil {
		why := r.giveUpOnBot(ctx, problem)
		var gp factoryv1beta1.GitProvider
		err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: problem.Spec.GitProviderRef.Name}, &gp)
		if apierrors.IsNotFound(err) {
			why = fmt.Sprintf("GitProvider %s is gone, so no host could be asked", problem.Spec.GitProviderRef.Name)
		}
		if why == "" {
			log.Info("Could not end the outside planner's access; trying again", "error", failed.Error())
			r.event(problem, corev1.EventTypeWarning, eventOutsideAccessNotRemoved, "RemoveAccess", fmt.Sprintf(
				"Could not end the outside planner's access to %s: %v. Trying again.", status.RepositoryURL, failed))
			deadline := problem.DeletionTimestamp.Add(r.botDeleteTimeout())
			return min(botDeleteRetry, max(time.Until(deadline), time.Second)), nil
		}
		for _, a := range status.OutsideAccounts {
			if ours(a) {
				r.leftOutside(ctx, problem, a, why)
			}
		}
	}
	return 0, client.IgnoreNotFound(r.setFinalizer(ctx, problem, outsideAccessFinalizer, false))
}
