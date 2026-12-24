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

	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// How much a Problem's Crews build at once (docs/plans/done/problem-parallel.md): the
// Problem owns the parallel of every Crew it made.

// problemParallel is how many issues the Problem's Crews work on at once.
func problemParallel(problem *factoryv1beta1.Problem) int32 {
	return model.ProblemParallel(problem.Spec.Parallel, problem.Status.Parallel)
}

// applyParallel records the number the round's plan relays from a prompt in
// status.parallel (decision 4), before the round makes its Crews, and sets
// the Crews the Problem made already. spec.parallel still wins over it.
func (r *ProblemReconciler) applyParallel(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan) error {
	if plan.Parallel == nil {
		return nil
	}
	status := &problem.Status
	if status.Parallel != plan.Parallel.N || status.ParallelRound != status.Round {
		status.Parallel, status.ParallelRound = plan.Parallel.N, status.Round
		logf.FromContext(ctx).Info("Recorded the parallel a prompt asked for", "round", status.Round,
			"parallel", plan.Parallel.N, "why", plan.Parallel.Why)
	}
	return r.syncParallel(ctx, problem)
}

// syncParallel sets the parallel and the release cadence of every Crew the
// Problem made, earlier rounds' included, whatever its round is doing (decision
// 1; docs/plans/done/release-cadence.md, C2): a change to the Problem reaches them
// without waiting for a round, and a hand edit of one is set back. In the same
// write it sets the approval rules and the task budget of those that follow
// the Problem's (setCrewDefaults), whose hand edits stay. A Crew the Problem
// didn't make is never touched.
func (r *ProblemReconciler) syncParallel(ctx context.Context, problem *factoryv1beta1.Problem) error {
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return err
	}
	parallel, cadence := problemParallel(problem), problemCadence(problem)
	for i := range crews.Items {
		crew := &crews.Items[i]
		orig := crew.DeepCopy()
		step, defaulted := setCrewDefaults(crew, problem)
		if !defaulted && crew.Spec.Parallel == parallel &&
			equality.Semantic.DeepEqual(crew.Spec.ReleaseCadence, cadence) {
			continue
		}
		crew.Spec.Parallel, crew.Spec.ReleaseCadence = parallel, cadence.DeepCopy()
		write := client.MergeFrom(orig)
		if defaulted {
			// Rules a person sets on the Crew right now must not be written
			// over from an older read: the next reconcile judges them.
			write = client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})
		}
		if err := r.Patch(ctx, crew, write); err != nil {
			return fmt.Errorf("setting the parallel, release cadence and defaults of Crew %s: %w", crew.Name, err)
		}
		logCrewDefaults(ctx, crew, step)
		if orig.Spec.Parallel != parallel {
			logf.FromContext(ctx).Info("Set the Crew's parallel from the Problem", "crew", crew.Name,
				"from", orig.Spec.Parallel, "parallel", parallel)
		}
		if !equality.Semantic.DeepEqual(orig.Spec.ReleaseCadence, cadence) {
			logf.FromContext(ctx).Info("Set the Crew's release cadence from the Problem", "crew", crew.Name,
				"every", cadence.Every, "at", cadence.At, "timeZone", cadence.TimeZone)
		}
	}
	return nil
}
