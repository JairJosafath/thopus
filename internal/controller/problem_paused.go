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
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// A Problem pauses and resumes every Crew it made in one step (decisions 4 and
// 5 of docs/plans/done/upgrade-in-place.md).

const (
	reasonProblemPaused  = "Paused"
	reasonProblemResumed = "Resumed"
)

// pausedByProblem reports whether the Problem paused the Crew, so its resume
// unpauses it.
func pausedByProblem(crew *factoryv1beta1.Crew) bool {
	return crew.Annotations[factoryv1beta1.AnnotationPausedBy] == factoryv1beta1.PausedByProblem
}

// markPaused pauses a Crew for its Problem, marking it so, and its runs too
// when runs says so.
func markPaused(crew *factoryv1beta1.Crew, runs bool) {
	crew.Spec.Paused, crew.Spec.PauseRuns = true, runs
	if crew.Annotations == nil {
		crew.Annotations = map[string]string{}
	}
	crew.Annotations[factoryv1beta1.AnnotationPausedBy] = factoryv1beta1.PausedByProblem
}

// syncPaused brings the Crews the Problem made in line with its spec.paused,
// whatever its round is doing, and says on the Paused condition what still
// runs. A paused Problem pauses and marks each Crew that isn't paused, and sets
// one it marked back to paused; a Crew already paused without its mark was
// paused by hand and is left unmarked. The Crews it marked get its pauseRuns
// too. A resumed Problem unpauses only the Crews it marked, their runs
// included, and removes the mark. A Crew the Problem didn't make is never
// touched.
func (r *ProblemReconciler) syncPaused(ctx context.Context, problem *factoryv1beta1.Problem) error {
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return err
	}
	paused, runs := problem.Spec.Paused, problem.Spec.Paused && problem.Spec.PauseRuns
	for i := range crews.Items {
		crew := &crews.Items[i]
		orig := crew.DeepCopy()
		switch {
		case paused && !crew.Spec.Paused,
			paused && pausedByProblem(crew) && crew.Spec.PauseRuns != runs:
			markPaused(crew, runs)
		case !paused && pausedByProblem(crew):
			crew.Spec.Paused, crew.Spec.PauseRuns = false, false
			delete(crew.Annotations, factoryv1beta1.AnnotationPausedBy)
		default:
			continue
		}
		if err := r.Patch(ctx, crew, client.MergeFrom(orig)); err != nil {
			return fmt.Errorf("pausing or resuming Crew %s: %w", crew.Name, err)
		}
		logf.FromContext(ctx).Info("Set the Crew's paused from the Problem", "crew", crew.Name, "paused", paused,
			"pauseRuns", runs)
	}
	return r.setPausedCondition(ctx, problem, crews.Items)
}

// setPausedCondition sets the Paused condition of a paused Problem to the Tasks
// still running in its Crews and its planner Task, and to False once the
// Problem is resumed. A Problem that was never paused has none.
func (r *ProblemReconciler) setPausedCondition(ctx context.Context, problem *factoryv1beta1.Problem,
	crews []factoryv1beta1.Crew) error {
	status := &problem.Status
	if !problem.Spec.Paused {
		if meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionPaused) != nil {
			setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionPaused,
				metav1.ConditionFalse, reasonProblemResumed, "Not paused")
		}
		return nil
	}
	tasks, err := r.problemTasks(ctx, problem, crews, problem.Spec.PauseRuns)
	if err != nil {
		return err
	}
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionPaused,
		metav1.ConditionTrue, reasonProblemPaused, pausedConditionMessage(tasks, problem.Spec.PauseRuns))
	return nil
}

// problemTasks are the Tasks that are not final in the Problem's Crews and its
// planner's, sorted by name. With runs, only those whose runs the pause
// stops (#1995): a Crew paused by hand without pauseRuns, which the Problem
// leaves as it is, lets its Tasks' runs go on to their end, and they would
// never count as stopped.
func (r *ProblemReconciler) problemTasks(ctx context.Context, problem *factoryv1beta1.Problem,
	crews []factoryv1beta1.Crew, runs bool) ([]*factoryv1beta1.Task, error) {
	mine := make(map[string]bool, len(crews))
	for i := range crews {
		mine[crews[i].Name] = !runs || crewPause(&crews[i]) != ""
	}
	var tasks factoryv1beta1.TaskList
	if err := r.List(ctx, &tasks, client.InNamespace(problem.Namespace)); err != nil {
		return nil, err
	}
	var running []*factoryv1beta1.Task
	for i, t := range tasks.Items {
		if t.Status.Phase == factoryv1beta1.TaskMerged || t.Status.Phase == factoryv1beta1.TaskFailed {
			continue
		}
		planner := t.Labels[factoryv1beta1.LabelProblem] == problem.Name && t.Spec.Kind == factoryv1beta1.TaskPlan
		if planner || mine[t.Labels[LabelCrew]] {
			running = append(running, &tasks.Items[i])
		}
	}
	slices.SortFunc(running, func(a, b *factoryv1beta1.Task) int { return strings.Compare(a.Name, b.Name) })
	return running, nil
}
