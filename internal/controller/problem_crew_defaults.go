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

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The approval rules and the task budget of the Crews a Problem made
// (docs/plans/done/crew-defaults.md, #736): spec.crewDefaults fills what a Crew
// doesn't set itself, and model.NextCrewDefaults decides which that is.

// setCrewDefaults brings crew's approval rules and task budget in line with
// its Problem's defaults, and reports whether it changed anything. The caller
// writes crew under an optimistic lock: the decision holds only for the
// Crew as read, and a person's edit since then must win.
func setCrewDefaults(crew *factoryv1beta1.Crew, problem *factoryv1beta1.Problem) (model.CrewDefaultsStep, bool) {
	defaults := problem.Spec.CrewDefaults
	before := crew.Annotations[factoryv1beta1.AnnotationProblemCrewDefaults]
	step := model.NextCrewDefaults(
		model.CrewDefaults{Approval: modelApprovalRules(defaults.Approval), TaskBudgetUSD: defaults.TaskBudgetUSD},
		model.CrewDefaults{Approval: approvalRules(crew), TaskBudgetUSD: crew.Spec.TaskBudgetUSD},
		model.ParseCrewDefaultsRecord(before))
	if step.SetApproval {
		crew.Spec.Approval = defaults.DeepCopy().Approval
	}
	if step.SetTaskBudget {
		crew.Spec.TaskBudgetUSD = defaults.TaskBudgetUSD
	}
	record := step.Record.String()
	switch record {
	case before:
	case "":
		delete(crew.Annotations, factoryv1beta1.AnnotationProblemCrewDefaults)
	default:
		if crew.Annotations == nil {
			crew.Annotations = map[string]string{}
		}
		crew.Annotations[factoryv1beta1.AnnotationProblemCrewDefaults] = record
	}
	return step, step.SetApproval || step.SetTaskBudget || record != before
}

// followedDefaults fills in, on crew as read and nowhere else, the approval
// rules and the task budget its Problem is about to give it: a Crew that has
// none follows its Problem's. A person who clears a Crew's own leaves it
// without any until the Problem's next reconcile, and a change that waits for
// a person must not merge in between (#994).
func followedDefaults(ctx context.Context, c client.Reader, crew *factoryv1beta1.Crew) error {
	name := crew.Labels[factoryv1beta1.LabelProblem]
	if name == "" || (len(crew.Spec.Approval) > 0 && crew.Spec.TaskBudgetUSD > 0) {
		return nil
	}
	var problem factoryv1beta1.Problem
	if err := c.Get(ctx, client.ObjectKey{Namespace: crew.Namespace, Name: name}, &problem); err != nil {
		return client.IgnoreNotFound(err)
	}
	if len(crew.Spec.Approval) == 0 {
		crew.Spec.Approval = problem.Spec.CrewDefaults.DeepCopy().Approval
	}
	if crew.Spec.TaskBudgetUSD == 0 {
		crew.Spec.TaskBudgetUSD = problem.Spec.CrewDefaults.TaskBudgetUSD
	}
	return nil
}

// logCrewDefaults says what setCrewDefaults set on a Crew, once it is written.
func logCrewDefaults(ctx context.Context, crew *factoryv1beta1.Crew, step model.CrewDefaultsStep) {
	log := logf.FromContext(ctx)
	if step.SetApproval {
		log.Info("Set the Crew's approval rules from the Problem", "crew", crew.Name, "rules", len(crew.Spec.Approval))
	}
	if step.SetTaskBudget {
		log.Info("Set the Crew's task budget from the Problem", "crew", crew.Name,
			"taskBudgetUSD", crew.Spec.TaskBudgetUSD)
	}
}
