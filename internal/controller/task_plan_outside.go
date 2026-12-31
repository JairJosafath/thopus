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
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A Plan Task whose planner is an agent outside the cluster (#962;
// docs/plans/done/plan-with-your-own-ai.md, step 6). The Problem opens the round's
// issue, names it in the Task and gives the account its access
// (problem_outside.go); the Task offers the turn on the issue as an
// implementer's is offered (task_outside.go), and never makes a Sandbox.

// planHandedIn reports whether the Task's plan is with the operator or a person:
// its Agent has nothing to do then, so what became of the Agent stops nothing.
func planHandedIn(status *factoryv1beta1.TaskStatus) bool {
	return status.Phase == factoryv1beta1.TaskChecking || status.Phase == factoryv1beta1.TaskAwaitingApproval
}

// planAgent is the Plan Task's Agent, nil once the status says why there is none.
// A plan that was handed in goes on without it: the stand-in has its name, and
// gets no work.
func (r *TaskReconciler) planAgent(ctx context.Context, task *factoryv1beta1.Task,
	status *factoryv1beta1.TaskStatus) (*factoryv1beta1.Agent, error) {
	if planHandedIn(status) {
		agent := &factoryv1beta1.Agent{}
		err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.AgentRef.Name}, agent)
		if apierrors.IsNotFound(err) {
			agent.Namespace, agent.Name = task.Namespace, task.Spec.AgentRef.Name
			return agent, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return r.taskAgent(ctx, task, status, task.Spec.AgentRef.Name)
}

// planOutside has the turns of a Plan Task that names an issue offered outside,
// for agent. stop says the Task waits instead, and the status says why: the Agent
// may not plan or was stopped, the Problem names another one, or the account has
// no access yet. A run under way is ended then, so its later markers count for
// nothing; it is offered again when the Agent may plan once more. A plan that was
// handed in waits for no Agent.
func (r *TaskReconciler) planOutside(ctx context.Context, t *taskTurn, agent *factoryv1beta1.Agent) (stop bool, err error) {
	task, status, problem := t.task, t.status, t.problem
	external := agent.Spec.External != nil
	if planHandedIn(status) {
		if external && task.Spec.Issue != 0 {
			t.planOutsideFor(agent)
		}
		return false, nil
	}
	refused := r.planRefused(task, problem, agent)
	if refused == "" && !external {
		return false, nil
	}
	if refused != "" {
		clearOutsideNeedsYou(status)
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, refused)
		if !external || task.Spec.Issue == 0 || status.Phase != factoryv1beta1.TaskImplementing {
			return true, nil
		}
		t.planOutsideFor(agent)
		run, err := t.outside.Run(ctx, task.Name, int(status.Round), model.RolePlanner)
		if err != nil || !run.Started || run.Done {
			return true, err
		}
		return true, t.outside.postEnded(ctx, model.EndLeft, int(status.Round))
	}
	if reason, message := outsideAccessWait("Problem", problem.Name, problem.Status.OutsideAccounts, agent); reason != "" {
		clearOutsideNeedsYou(status)
		r.progress(task, status, metav1.ConditionFalse, reason, message)
		return true, nil
	}
	t.planOutsideFor(agent)
	return false, nil
}

// planOutsideFor has the turns of the Plan Task offered to agent, on the Problem's
// repository and its round's branch.
func (t *taskTurn) planOutsideFor(agent *factoryv1beta1.Agent) {
	problem := t.problem
	t.outside = &outsideWorkers{t: t, agent: agent, at: outsidePlace{name: problem.Name, provider: problem.Spec.GitProviderRef.Name,
		repository: func(host ports.GitHost) (ports.Repository, error) {
			return host.Repository(problemRepository(problem)), nil
		},
		branch: planTaskBranch(t.task, t.problemRound), other: "let another agent plan"}}
}

// planRefused says why agent's turn of the Plan Task may not start or go on, ""
// when it may.
func (r *TaskReconciler) planRefused(task *factoryv1beta1.Task, problem *factoryv1beta1.Problem,
	agent *factoryv1beta1.Agent) string {
	outside, refused := model.ExternalRun(model.SpotPlanner, externalAgent(agent), task.Spec.Issue != 0)
	step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep])
	tends := task.Labels[factoryv1beta1.LabelProblemRoundKind] == factoryv1beta1.ProblemRoundKindTend
	switch {
	case refused != "":
		return refused
	case outside && model.PlanNotOffered(tends, step) != "":
		return fmt.Sprintf("Agent %s is external: %s", agent.Name, model.PlanNotOffered(tends, step))
	case outside && notConnectable(agent) != "":
		return notConnectable(agent)
	case task.Spec.Issue == 0:
		return ""
	case !problem.DeletionTimestamp.IsZero():
		return fmt.Sprintf("Problem %s is being deleted", problem.Name)
	case !outside || problem.Spec.Agents.Planner.Name != agent.Name:
		// Its branch holds what an outside agent pushed: no other Agent goes on from it.
		return fmt.Sprintf("Problem %s has another planner now, and starts the round again with it", problem.Name)
	}
	return ""
}

// prepareOutsidePlan readies a planner's turn outside: the Problem's repository is
// there, and the status says before the offer is posted that a person approves the
// plan. It needs no credential, as nothing of it runs in the cluster.
func (t *taskTurn) prepareOutsidePlan() bool {
	if t.problem.Status.RepositoryURL == "" {
		t.r.progress(t.task, t.status, metav1.ConditionFalse, "RepositoryNotFound",
			fmt.Sprintf("Problem %s has no repository to plan in yet", t.problem.Name))
		t.result = ctrl.Result{RequeueAfter: t.r.secretRecheck()}
		return false
	}
	t.status.Branch = planTaskBranch(t.task, t.problemRound)
	if t.status.Approval == nil {
		t.status.Approval = outsideApproval("")
	}
	t.planReady = true
	return true
}

// signed records in the Agent's status when its account last claimed, renewed or
// answered a run: what tells the person that their AI is there. It is no part of
// the run, so a write that fails is logged and left to the next look.
func (r *TaskReconciler) signed(ctx context.Context, agent *factoryv1beta1.Agent, m *model.MarkerRun, lease time.Duration) {
	if m == nil || agent.Status.External == nil {
		return
	}
	at := m.AnsweredAt
	if !m.Claim.Until.IsZero() && m.Claim.Until.Add(-lease).After(at) {
		at = m.Claim.Until.Add(-lease)
	}
	at = at.Truncate(time.Second)
	if last := agent.Status.External.LastSignAt; at.IsZero() || last != nil && !at.After(last.Time) {
		return
	}
	orig := agent.DeepCopy()
	agent.Status.External.LastSignAt = &metav1.Time{Time: at}
	if err := r.Status().Patch(ctx, agent, client.MergeFrom(orig)); err != nil {
		logf.FromContext(ctx).Info("Could not record the outside agent's sign", "agent", agent.Name, "error", err.Error())
	}
}
