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
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// A project's daily budget (docs/design.md, "Daily budget"; #943): what an
// app's is (problem_daily_budget.go), for the runs of every Task in the
// namespace. The Project keeps the day's record; each Task reads it and the
// Tasks themselves before it starts a run, and waits as it does for its app's.

// errStaleProject is a day's record that wasn't written because the Project
// changed since it was read.
var errStaleProject = errors.New("the Project changed since it was read")

func (r *ProjectReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// projectDay is the Project's budget for now's day and what tasks' runs cost
// in it, with the day's record; the zero budget while it sets none.
func projectDay(project *factoryv1beta1.Project, tasks []factoryv1beta1.Task, now time.Time) (
	model.DailyBudget, model.DaySpend) {
	b, day := budgetOfDay(project.Spec.DailyBudgetUSD, project.Status.DailySpend, tasks, now)
	b.Project = cmp.Or(project.Spec.DisplayName, project.Name)
	return b, day
}

// projectBudget is the daily budget of the namespace's Project and what the
// runs of all its Tasks cost today; zero when it sets none, or there is no
// Project. fresh, unless nil, corrects the Tasks as the cache has them.
func projectBudget(ctx context.Context, c client.Reader, namespace string, fresh func([]factoryv1beta1.Task),
	now time.Time) (model.DailyBudget, error) {
	var project factoryv1beta1.Project
	if err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: namespace}, &project); err != nil {
		return model.DailyBudget{}, client.IgnoreNotFound(err)
	}
	if project.Spec.DailyBudgetUSD == 0 {
		return model.DailyBudget{}, nil
	}
	var tasks factoryv1beta1.TaskList
	if err := c.List(ctx, &tasks, client.InNamespace(namespace)); err != nil {
		return model.DailyBudget{}, err
	}
	if fresh != nil {
		fresh(tasks.Items)
	}
	b, _ := projectDay(&project, tasks.Items, now)
	return b, nil
}

// recordProjectDay writes in the Project's status what the runs of its apps
// cost today and whether more may start, or clears both when it sets no
// budget. It writes under the optimistic lock, since a record made from a
// stale one could lose a deleted Task's part: errStaleProject then. It returns
// how long until the next day starts, 0 without a budget. A record compared
// with a cache that is behind is put right by the Project's own watch, which
// drops no status write (#969).
func recordProjectDay(ctx context.Context, c client.Client, project *factoryv1beta1.Project, now time.Time) (
	time.Duration, error) {
	orig := project.DeepCopy()
	status, next := &project.Status, time.Duration(0)
	if project.Spec.DailyBudgetUSD == 0 || project.Name != project.Namespace {
		status.DailySpend = nil
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)
	} else {
		var tasks factoryv1beta1.TaskList
		if err := c.List(ctx, &tasks, client.InNamespace(project.Namespace)); err != nil {
			return 0, err
		}
		b, day := projectDay(project, tasks.Items, now)
		status.DailySpend = recordDay(&status.Conditions, project.Generation, b, day, tasks.Items)
		next = untilNextDay(b, now)
	}
	if equality.Semantic.DeepEqual(orig.Status, project.Status) {
		return next, nil
	}
	err := c.Status().Patch(ctx, project, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{}))
	if apierrors.IsConflict(err) {
		return 0, fmt.Errorf("%w: %w", errStaleProject, err)
	}
	return next, err
}

// keepProjectDay gives status the day's record project has. A Problem writes it
// too, and may between two writes of one reconcile: the answer to the first
// puts it into project, and status, made before, would take it back, with what
// a Task that is gone by now had cost (#1014).
func keepProjectDay(project *factoryv1beta1.Project, status *factoryv1beta1.ProjectStatus) {
	status.DailySpend = project.Status.DailySpend.DeepCopy()
	within := meta.FindStatusCondition(project.Status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)
	if within == nil {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)
		return
	}
	if had := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget); had != nil {
		*had = *within
		return
	}
	status.Conditions = append(status.Conditions, *within)
}

// recordProjectDay brings the day's record of the Problem's project up to
// date before the Problem deletes a Task it counts.
func (r *ProblemReconciler) recordProjectDay(ctx context.Context, namespace string) error {
	var project factoryv1beta1.Project
	if err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: namespace}, &project); err != nil {
		return client.IgnoreNotFound(err)
	}
	_, err := recordProjectDay(ctx, r.Client, &project, r.now())
	if errors.Is(err, errStaleProject) {
		// Read both again, as after any stale read.
		return fmt.Errorf("%w: %w", errStaleProblem, err)
	}
	return err
}

// budgetedProjectOfTask maps a Task to its Project when that has a daily
// budget.
func budgetedProjectOfTask(c client.Reader) func(context.Context, client.Object) []reconcile.Request {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		var project factoryv1beta1.Project
		if err := c.Get(ctx, client.ObjectKey{Namespace: obj.GetNamespace(), Name: obj.GetNamespace()}, &project); err != nil ||
			project.Spec.DailyBudgetUSD == 0 {
			return nil
		}
		return []reconcile.Request{requestFor(project.Namespace, project.Name)}
	}
}

// openTasksOfProject maps a Project to every Task of its namespace that isn't
// final.
func openTasksOfProject(c client.Reader) func(context.Context, client.Object) []reconcile.Request {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		var tasks factoryv1beta1.TaskList
		if err := c.List(ctx, &tasks, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		var reqs []reconcile.Request
		for _, t := range tasks.Items {
			if !isFinal(t.Status.Phase) {
				reqs = append(reqs, requestFor(t.Namespace, t.Name))
			}
		}
		return reqs
	}
}
