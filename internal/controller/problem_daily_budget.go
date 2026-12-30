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
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// An app's daily budget (docs/plans/done/daily-budget.md, #755): the Problem
// keeps what its app's runs cost today in status.dailySpend, and each Task of
// the app reads that record and the Tasks themselves before it starts a run.

// appTasks lists the Tasks whose runs count for the Problem's app: those of
// its Units, whoever made them, and its planner's.
func appTasks(ctx context.Context, c client.Reader, problem *factoryv1beta1.Problem) ([]factoryv1beta1.Task, error) {
	var units factoryv1beta1.UnitList
	if err := c.List(ctx, &units, client.InNamespace(problem.Namespace),
		client.MatchingFields{indexProblem: problem.Name}); err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for _, u := range units.Items {
		mine[u.Name] = true
	}
	var tasks factoryv1beta1.TaskList
	if err := c.List(ctx, &tasks, client.InNamespace(problem.Namespace)); err != nil {
		return nil, err
	}
	var out []factoryv1beta1.Task
	for _, t := range tasks.Items {
		if planner := t.Spec.ProblemRef; mine[t.Spec.UnitRef.Name] || planner != nil && planner.Name == problem.Name {
			out = append(out, t)
		}
	}
	return out, nil
}

// dailyBudget is the Problem's budget for now's day and what tasks' runs cost
// in it, with the day's record; the zero budget while the Problem sets none.
func dailyBudget(problem *factoryv1beta1.Problem, tasks []factoryv1beta1.Task, now time.Time) (
	model.DailyBudget, model.DaySpend) {
	return budgetOfDay(problem.Spec.DailyBudgetUSD, problem.Status.DailySpend, tasks, now)
}

// budgetOfDay is a budget of usd for now's day, an app's or a project's, and
// what tasks' runs cost in it, given its record so far; the zero budget when
// usd is 0.
func budgetOfDay(usd int32, recorded *factoryv1beta1.ProblemDailySpend, tasks []factoryv1beta1.Task, now time.Time) (
	model.DailyBudget, model.DaySpend) {
	if usd == 0 {
		return model.DailyBudget{}, model.DaySpend{}
	}
	spends := make([]model.SpendTask, 0, len(tasks))
	for _, t := range tasks {
		s := model.SpendTask{UID: string(t.UID), CostMilliUSD: t.Status.CostMilliUSD,
			RunsWithoutCost: int(t.Status.RunsWithoutCost)}
		for _, run := range t.Status.Runs {
			s.Runs = append(s.Runs, model.SpendRun{EndedAt: run.EndedAt.Time, CostMilliUSD: run.CostMilliUSD})
		}
		spends = append(spends, s)
	}
	day := model.TallySpend(recordedSpend(recorded), spends, now)
	b := model.DailyBudget{BudgetMilliUSD: int64(usd) * 1000}
	b.SpentMilliUSD, b.RunsWithoutCost = day.Total()
	_, b.ResetsAt = model.SpendDay(now)
	return b, day
}

// recordedSpend is status.dailySpend as the model reads it.
func recordedSpend(s *factoryv1beta1.ProblemDailySpend) model.DaySpend {
	if s == nil {
		return model.DaySpend{}
	}
	out := model.DaySpend{Day: s.Day, Deleted: model.TaskSpend{CostMilliUSD: s.DeletedCostMilliUSD,
		RunsWithoutCost: int(s.DeletedRunsWithoutCost)}}
	for _, t := range s.Tasks {
		out.Tasks = append(out.Tasks, model.TaskSpend{UID: t.UID, CostMilliUSD: t.CostMilliUSD,
			RunsWithoutCost: int(t.RunsWithoutCost)})
	}
	return out
}

// dailyFacts is the daily budget that holds the Task's runs: its app's, which
// is its Unit's Problem's or a Plan Task's own, or its project's. A Problem or
// Project that is gone sets none. The Task itself counts as status has it,
// which the cache may not show yet.
func (t *taskTurn) dailyFacts(ctx context.Context) (model.DailyBudget, error) {
	app, err := t.appBudget(ctx)
	if err != nil {
		return model.DailyBudget{}, err
	}
	project, err := projectBudget(ctx, t.r.Client, t.task.Namespace, t.fresh, t.r.now())
	if err != nil {
		return model.DailyBudget{}, err
	}
	return model.HoldingBudget(app, project), nil
}

// fresh gives the turn's own Task among tasks the status the turn has.
func (t *taskTurn) fresh(tasks []factoryv1beta1.Task) {
	for i := range tasks {
		if tasks[i].UID == t.task.UID {
			tasks[i].Status = *t.status
		}
	}
}

// appBudget is the daily budget of the Task's app.
func (t *taskTurn) appBudget(ctx context.Context) (model.DailyBudget, error) {
	problem := t.problem
	if problem == nil {
		problem = &factoryv1beta1.Problem{}
		key := client.ObjectKey{Namespace: t.task.Namespace, Name: t.unit.Spec.ProblemRef.Name}
		if err := t.r.Get(ctx, key, problem); err != nil {
			if apierrors.IsNotFound(err) {
				return model.DailyBudget{}, nil
			}
			return model.DailyBudget{}, err
		}
	}
	if problem.Spec.DailyBudgetUSD == 0 {
		return model.DailyBudget{}, nil
	}
	tasks, err := appTasks(ctx, t.r.Client, problem)
	if err != nil {
		return model.DailyBudget{}, err
	}
	t.fresh(tasks)
	b, _ := dailyBudget(problem, tasks, t.r.now())
	return b, nil
}

// syncDailyBudget records in the Problem's status what its app's runs cost
// today and whether more may start, or clears both when it sets no budget. It
// returns when the next day starts, for what waits then.
func (r *ProblemReconciler) syncDailyBudget(ctx context.Context, problem *factoryv1beta1.Problem) (ctrl.Result, error) {
	status := &problem.Status
	if problem.Spec.DailyBudgetUSD == 0 {
		status.DailySpend = nil
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)
		return ctrl.Result{}, nil
	}
	tasks, err := appTasks(ctx, r.Client, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	now := r.now()
	b, day := dailyBudget(problem, tasks, now)
	status.DailySpend = recordDay(&status.Conditions, problem.Generation, b, day, tasks)
	return ctrl.Result{RequeueAfter: untilNextDay(b, now)}, nil
}

// untilNextDay is how long until what waits for b goes on.
func untilNextDay(b model.DailyBudget, now time.Time) time.Duration {
	return max(b.ResetsAt.Sub(now), time.Second)
}

// recordDay is the status.dailySpend of a Problem or a Project with budget b
// and the day's record, and sets its WithinDailyBudget condition. tasks are
// those the budget counts.
func recordDay(conditions *[]metav1.Condition, generation int64, b model.DailyBudget, day model.DaySpend,
	tasks []factoryv1beta1.Task) *factoryv1beta1.ProblemDailySpend {
	spend := &factoryv1beta1.ProblemDailySpend{Day: day.Day, ResetsAt: metav1.NewTime(b.ResetsAt),
		CostMilliUSD: b.SpentMilliUSD, RunsWithoutCost: int32(b.RunsWithoutCost),
		DeletedCostMilliUSD: day.Deleted.CostMilliUSD, DeletedRunsWithoutCost: int32(day.Deleted.RunsWithoutCost)}
	for _, t := range day.Tasks[:min(len(day.Tasks), model.MaxTaskSpends)] {
		spend.Tasks = append(spend.Tasks, factoryv1beta1.ProblemTaskSpend{UID: t.UID, CostMilliUSD: t.CostMilliUSD,
			RunsWithoutCost: int32(t.RunsWithoutCost)})
	}
	state, reason := metav1.ConditionTrue, model.ReasonWithinBudget
	if b.Spent() {
		state, reason = metav1.ConditionFalse, b.Reason()
		for i := range tasks {
			if dayWait(&tasks[i]) == b.Reason() {
				spend.WaitingTasks++
			}
		}
	}
	setCondition(conditions, generation, factoryv1beta1.ConditionWithinDailyBudget, state, reason, b.Message())
	return spend
}

// dayWait is the reason of a Task that waits for the next day's budget, its
// app's (OverDailyBudget) or its project's (OverProjectDailyBudget); empty for
// any other.
func dayWait(t *factoryv1beta1.Task) string {
	cond := meta.FindStatusCondition(t.Status.Conditions, ConditionProgressing)
	if isFinal(t.Status.Phase) || cond == nil || !model.WaitsForDay(cond.Reason) {
		return ""
	}
	return cond.Reason
}

// dailyBudgetNeedsYou is the app's own item under Needs you, as
// syncDailyBudget recorded the day.
func dailyBudgetNeedsYou(problem *factoryv1beta1.Problem) []model.NeedsYou {
	spend := problem.Status.DailySpend
	if spend == nil {
		return nil
	}
	var since time.Time
	if cond := meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionWithinDailyBudget); cond != nil {
		since = cond.LastTransitionTime.Time
	}
	return model.DailyBudgetNeedsYou(problem.Name, model.DailyBudget{
		BudgetMilliUSD: int64(problem.Spec.DailyBudgetUSD) * 1000, SpentMilliUSD: spend.CostMilliUSD,
		RunsWithoutCost: int(spend.RunsWithoutCost), ResetsAt: spend.ResetsAt.Time}, int(spend.WaitingTasks), since)
}

// budgetedProblemOfTask maps a Task to the Problem of its app when that has a
// daily budget, or the Task waits for one, its project's too: the Problem goes
// on without a pass that would wait (#943).
func budgetedProblemOfTask(c client.Reader) func(context.Context, client.Object) []reconcile.Request {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		task, ok := obj.(*factoryv1beta1.Task)
		if !ok {
			return nil
		}
		name := ""
		if ref := task.Spec.ProblemRef; ref != nil {
			name = ref.Name
		} else {
			var unit factoryv1beta1.Unit
			if err := c.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.UnitRef.Name}, &unit); err != nil {
				return nil
			}
			name = unit.Spec.ProblemRef.Name
		}
		var problem factoryv1beta1.Problem
		if err := c.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: name}, &problem); err != nil ||
			problem.Spec.DailyBudgetUSD == 0 && dayWait(task) == "" {
			return nil
		}
		return []reconcile.Request{requestFor(task.Namespace, name)}
	}
}
