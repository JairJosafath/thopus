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
	"strconv"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reconcilePlan takes the next step of a Plan Task, one round of a Problem
// (docs/plans/done/problem.md, step 5): the planner pushes a plan to the problem
// repository's plan/<round>, and the Problem checks it. The Problem made the Task,
// owned and labelled; its verdict comes back as annotations on the Task.
func (r *TaskReconciler) reconcilePlan(ctx context.Context, task *factoryv1beta1.Task) (ctrl.Result, error) {
	status := task.Status.DeepCopy()
	if status.Phase == "" {
		status.Phase = factoryv1beta1.TaskPending
	}
	if isFinal(status.Phase) {
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}

	var problem factoryv1beta1.Problem
	err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.ProblemRef.Name}, &problem)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "ProblemNotFound", "Problem "+task.Spec.ProblemRef.Name+" not found")
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	round, err := strconv.Atoi(task.Labels[factoryv1beta1.LabelProblemRound])
	if err != nil || round < 1 {
		message := fmt.Sprintf("A Plan Task needs label %s with the Problem's round, a number from 1; it has %q",
			factoryv1beta1.LabelProblemRound, task.Labels[factoryv1beta1.LabelProblemRound])
		if err := r.failPlan(ctx, task, status, model.TaskStep{Action: model.ActionFail, Message: message}); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	agent, err := r.planAgent(ctx, task, status)
	if err != nil {
		return ctrl.Result{}, err
	}
	if agent == nil {
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if asked := problem.Status.PlanChanges; asked != nil && int(asked.Round) == round && status.Round == 0 &&
		task.Labels[factoryv1beta1.LabelProblemStep] == "" {
		// What a person asked of the plan before this planner took the round over.
		status.Feedback = asked.Feedback
	}

	// The engine's Task tick reads the facts, decides and carries out the
	// step; what it says in the status is the reconciler's (task_kinds.go).
	turn := r.newTaskTurn(task, status, nil, taskAgents{implementer: agent, reviewer: agent})
	turn.problem, turn.problemRound = &problem, round
	if stop, err := r.planOutside(ctx, turn, agent); stop || err != nil {
		return ctrl.Result{}, errors.Join(r.writeStatus(ctx, task, status), err)
	}
	return r.tickKind(ctx, turn)
}

// planTries is how many tries a Plan Task has: its Agent's, or fewer where its
// Problem says so. A step of a drafting has one, as the Problem counts its
// tries itself (model.NextDraftStep).
func planTries(task *factoryv1beta1.Task, agent *factoryv1beta1.Agent) int32 {
	if step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep]); step.Drafts() || step.Proves() {
		return 1
	}
	most := cmp.Or(agent.Spec.MaxRounds, 3)
	if n, err := strconv.ParseInt(task.Annotations[factoryv1beta1.AnnotationPlanTries], 10, 32); err == nil && n > 0 {
		return min(most, int32(n))
	}
	return most
}

// planFacts gathers what a Plan Task's next step depends on, with run the
// planner's run, which the engine's Task tick read through the Task's
// Workers.
func (r *TaskReconciler) planFacts(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	agent *factoryv1beta1.Agent, run model.RunState) (model.TaskFacts, error) {
	facts := model.TaskFacts{
		Phase:     string(status.Phase),
		Round:     int(status.Round),
		MaxRounds: int(planTries(task, agent)),
		Reruns:    int(status.Reruns),
		Resumes:   int(status.Resumes),
		Feedback:  status.Feedback,
		Plan:      true,
		Run:       run,
	}
	// A verdict counts only for the plan this try pushed.
	if checked := task.Annotations[factoryv1beta1.AnnotationPlanChecked]; checked != "" && checked == status.Commit {
		facts.PlanChecked = true
		facts.PlanRefusals = task.Annotations[factoryv1beta1.AnnotationPlanRefusals]
		facts.PlanAsks = task.Annotations[factoryv1beta1.AnnotationPlanAsks] == checked
	}
	if asked := status.ChangesAsked; asked != nil {
		facts.TriesFrom = int(asked.Round)
		if asked.Commit == status.Commit {
			// Whatever the Problem said of it before.
			facts.PlanChecked, facts.PlanRefusals = true, model.PlanUnchanged(asked.By)
		}
	}
	outsideFacts(task, status, &facts)
	if status.PhaseChangedAt != nil {
		facts.InPhase = r.now().Sub(status.PhaseChangedAt.Time)
	}
	if status.AgentBackAt != nil {
		facts.AgentBackIn = status.AgentBackAt.Sub(r.now())
	}
	if r.slotsLimited() {
		noSlot, err := r.noFreeSlot(ctx, task)
		if err != nil {
			return facts, err
		}
		facts.NoFreeSlot = noSlot
	}
	return facts, nil
}

// planHarnesses are the harnesses a Plan Task's plan was written with. A
// person's approval the Task needs already stands for an outside run: runs keeps
// the newest alone, and no later one frees a plan.
func planHarnesses(status *factoryv1beta1.TaskStatus) []string {
	out := make([]string, 0, len(status.Runs)+1)
	for _, run := range status.Runs {
		out = append(out, run.Harness)
	}
	if a := status.Approval; a != nil && a.Require == factoryv1beta1.ApprovalPerson {
		out = append(out, model.HarnessExternal)
	}
	return out
}

// plannedOutside reports whether an agent outside the cluster had a part in a
// Plan Task's plan (#962), from the Task's record and never from its Agent, whose
// edit would free the plan. A Plan Task names an issue only to be offered on it,
// and keeps it for life.
func plannedOutside(task *factoryv1beta1.Task) bool {
	return task.Spec.Issue != 0 || model.PlannedOutside(planHarnesses(&task.Status))
}

// outsideApproval is the approval that a plan written outside needs, at commit.
func outsideApproval(commit string) *factoryv1beta1.TaskApproval {
	return &factoryv1beta1.TaskApproval{Require: factoryv1beta1.ApprovalPerson, Commit: commit,
		Reason: "an agent outside the cluster wrote the plan"}
}

// outsideFacts adds what holds an outside agent's plan for a person: that it was
// planned outside, which status.approval keeps with the commit that waits, and
// the person's word on the Task while it waits. The word is recorded with the
// facts, so in the same write as the step it decides, and applying the plan reads
// it there. Nothing on the Git host counts: the agent has an account there.
func outsideFacts(task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus, facts *model.TaskFacts) {
	if task.Spec.Issue == 0 && !model.PlannedOutside(planHarnesses(status)) {
		return
	}
	facts.PlanOutside = true
	if a := status.Approval; a == nil || a.Commit != status.Commit {
		status.Approval = outsideApproval(status.Commit)
	}
	if status.Phase != factoryv1beta1.TaskAwaitingApproval {
		return
	}
	people, ignored := model.ChatSpecVerdict(model.ChatWordOf(task.Annotations, model.ChatAnnotationApproveSpec),
		model.ChatWordOf(task.Annotations, model.ChatAnnotationSpecChanges), status.Commit)
	facts.WaitingPull.People, facts.WaitingPull.Ignored = people, ignored
	status.Approval.ApprovedBy, status.Approval.ApprovedInChat = people.ApprovedBy, people.ApprovedInChat
}

// planWaitMessage is the status of a Plan Task that waits for a person.
func planWaitMessage(task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus) string {
	round, _ := strconv.Atoi(task.Labels[factoryv1beta1.LabelProblemRound])
	return model.PlanWaitMessage(task.Spec.ProblemRef.Name, round, status.Commit)
}

// failPlan ends the run and fails the Plan Task; its Problem reads why from it.
func (r *TaskReconciler) failPlan(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	step model.TaskStep) error {
	if err := r.endRun(ctx, task, status); err != nil {
		return err
	}
	status.Feedback = step.Feedback
	r.finish(task, status, factoryv1beta1.TaskFailed, metav1.ConditionFalse, "Failed", step.Message)
	logf.FromContext(ctx).Info("Failed Task", "reason", "Failed", "message", step.Message)
	return nil
}
