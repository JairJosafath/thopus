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
	var agent factoryv1beta1.Agent
	err = r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.AgentRef.Name}, &agent)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "AgentNotFound", "Agent "+task.Spec.AgentRef.Name+" not found")
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if stop, _, err := r.stopsOutside(ctx, task, status); stop || err != nil {
		if err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}

	// The engine's Task tick reads the facts, decides and carries out the
	// step; what it says in the status is the reconciler's (task_kinds.go).
	turn := r.newTaskTurn(task, status, nil, taskAgents{implementer: &agent, reviewer: &agent})
	turn.problem, turn.problemRound = &problem, round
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
	}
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
