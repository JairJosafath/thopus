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
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #1014: a reconcile that writes its Unit's status twice leaves the context
// the Problem recorded, or cleared, between the two writes.
func TestUnitStatusKeepsTheContextTheProblemRecorded1014(t *testing.T) {
	t.Parallel()
	const ns = "shop"
	slice := map[string]string{"orders-api": "slices/orders-api.md"}
	for _, tc := range []struct {
		name          string
		before, after map[string]string
	}{
		{"recorded", nil, slice},
		{"cleared", slice, nil},
	} {
		for _, second := range []struct {
			name  string
			write func(*UnitReconciler, context.Context, *factoryv1beta1.Unit, *factoryv1beta1.UnitStatus) error
		}{
			{"writeStatus", (*UnitReconciler).writeStatus},
			{"recordOutside", (*UnitReconciler).recordOutside},
		} {
			t.Run(tc.name+" before "+second.name, func(t *testing.T) {
				t.Parallel()
				ctx := context.Background()
				problem := newHandProblem(ns, "webshop")
				c := fake.NewClientBuilder().WithScheme(problemScheme(t)).
					WithObjects(newUnit(ns, "orders-api", problem.Name, factoryv1beta1.UnitTypeService)).
					WithStatusSubresource(&factoryv1beta1.Unit{}).Build()
				problems := &ProblemReconciler{Client: c, APIReader: c}
				units := &UnitReconciler{Client: c, APIReader: c}
				if err := problems.recordContexts(ctx, problem, tc.before); err != nil {
					t.Fatal(err)
				}

				var unit factoryv1beta1.Unit
				if err := c.Get(ctx, key(ns, "orders-api"), &unit); err != nil {
					t.Fatal(err)
				}
				status := unit.Status.DeepCopy()
				if err := problems.recordContexts(ctx, problem, tc.after); err != nil {
					t.Fatal(err)
				}
				status.Phase = factoryv1beta1.UnitScaffolding
				if err := units.writeStatus(ctx, &unit, status); err != nil {
					t.Fatal(err)
				}
				status.Phase = factoryv1beta1.UnitReady
				if err := second.write(units, ctx, &unit, status); err != nil {
					t.Fatal(err)
				}

				var got factoryv1beta1.Unit
				if err := c.Get(ctx, key(ns, "orders-api"), &got); err != nil {
					t.Fatal(err)
				}
				if got.Status.Phase != factoryv1beta1.UnitReady {
					t.Errorf("phase = %s, want the second write's", got.Status.Phase)
				}
				if has := got.Status.Context != nil; has != (tc.after != nil) {
					t.Errorf("context = %+v, want what the Problem %s", got.Status.Context, tc.name)
				}
			})
		}
	}
}

// #1014: a reconcile that writes its Project's status twice leaves the day's
// record a Problem made between the two writes, which has the cost of a Task
// that is gone by now.
func TestProjectStatusKeepsTheDayAProblemRecorded1014(t *testing.T) {
	t.Parallel()
	const ns = "shop"
	ctx, now := context.Background(), time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	project := &factoryv1beta1.Project{ObjectMeta: objectMeta(ns, ns),
		Spec: factoryv1beta1.ProjectSpec{DisplayName: "Shop", DailyBudgetUSD: 2}}
	task := newTask(ns, "add-crop", "Do it")
	task.UID = types.UID("add-crop")
	task.Status.Runs = []factoryv1beta1.TaskAgentRun{{Role: "implement", CostMilliUSD: new(int64(2500)),
		EndedAt: metav1.NewTime(now.Add(-time.Hour))}}
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(project).
		WithStatusSubresource(&factoryv1beta1.Project{}, &factoryv1beta1.Task{}).Build()
	clock := func() time.Time { return now }
	projects := &ProjectReconciler{Client: c, APIReader: c, Now: clock}

	var read factoryv1beta1.Project
	if err := c.Get(ctx, key(ns, ns), &read); err != nil {
		t.Fatal(err)
	}
	if _, err := recordProjectDay(ctx, c, &read, now); err != nil {
		t.Fatal(err)
	}
	status := read.Status.DeepCopy()

	// A Problem records what the Task cost, then deletes it.
	runs := task.Status
	if err := c.Create(ctx, task); err != nil {
		t.Fatal(err)
	}
	task.Status = runs
	if err := c.Status().Update(ctx, task); err != nil {
		t.Fatal(err)
	}
	if err := (&ProblemReconciler{Client: c, APIReader: c, Now: clock}).recordProjectDay(ctx, ns); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, task); err != nil {
		t.Fatal(err)
	}

	// The first write changes no condition, so it leaves the Problem's as they are.
	projects.rollUp(status)
	if err := projects.writeStatus(ctx, &read, status); err != nil {
		t.Fatal(err)
	}
	setCondition(&status.Conditions, 1, ConditionNameMatchesNamespace, metav1.ConditionTrue, "NameMatches", "")
	if err := projects.writeStatus(ctx, &read, status); err != nil {
		t.Fatal(err)
	}

	var got factoryv1beta1.Project
	if err := c.Get(ctx, client.ObjectKeyFromObject(project), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status.DailySpend == nil || got.Status.DailySpend.CostMilliUSD != 2500 {
		t.Errorf("dailySpend = %+v, want the 2500 the Problem recorded", got.Status.DailySpend)
	}
	if cond := condition(got.Status.Conditions, factoryv1beta1.ConditionWithinDailyBudget); cond == nil ||
		cond.Status != metav1.ConditionFalse {
		t.Errorf("WithinDailyBudget = %+v, want False, as the Problem recorded", cond)
	}
	if condition(got.Status.Conditions, ConditionNameMatchesNamespace) == nil {
		t.Error("the second write's own condition is gone")
	}
}
