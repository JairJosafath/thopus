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
	"testing"

	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// #994: a person takes a Crew's own rules and limit away to follow the app's
// again. Its Tasks go by the app's from that moment, before the Problem writes
// them on the Crew: a change that waits for a person doesn't merge in between.
func TestAClearedCrewFollowsItsProblemAtOnce994(t *testing.T) {
	t.Parallel()
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "shop")}
	problem.Spec.CrewDefaults = factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 20}
	own := personFor("docs/")
	for name, tc := range map[string]struct {
		problem          string
		rules, wantRules []factoryv1beta1.ApprovalRule
		budget, want     int32
	}{
		"cleared":                       {problem: "shop", wantRules: personFor(), want: 20},
		"rules of its own":              {problem: "shop", rules: own, wantRules: own, want: 20},
		"a limit of its own":            {problem: "shop", budget: 5, wantRules: personFor(), want: 5},
		"both its own":                  {problem: "shop", rules: own, budget: 5, wantRules: own, want: 5},
		"written by hand, for no app":   {},
		"of an app that is gone by now": {problem: "gone"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			crew := &factoryv1beta1.Crew{ObjectMeta: objectMeta("apps", "orders")}
			if tc.problem != "" {
				crew.Labels = map[string]string{factoryv1beta1.LabelProblem: tc.problem}
			}
			crew.Spec.Approval, crew.Spec.TaskBudgetUSD = tc.rules, tc.budget
			crew.Spec.UnitRef.Name = "orders"
			unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "orders")}
			unit.Spec.ProblemRef.Name = tc.problem
			task := &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "orders-1")}
			task.Labels, task.Spec.UnitRef.Name = map[string]string{LabelCrew: crew.Name}, unit.Name
			r := &TaskReconciler{Client: fake.NewClientBuilder().WithScheme(problemScheme(t)).
				WithIndex(&factoryv1beta1.Crew{}, indexUnit, func(o client.Object) []string {
					return []string{o.(*factoryv1beta1.Crew).Spec.UnitRef.Name}
				}).WithObjects(problem.DeepCopy(), crew).Build()}
			var facts model.TaskFacts
			if err := r.crewFacts(t.Context(), task, &task.Status, &facts); err != nil {
				t.Fatal(err)
			}
			rules, err := r.changeRules(t.Context(), task, unit)
			if err != nil {
				t.Fatal(err)
			}
			if want := (model.ChangeRules{Rules: modelApprovalRules(tc.wantRules)}); !equality.Semantic.DeepEqual(rules, want) {
				t.Errorf("the Task goes by the rules %+v, want %+v", rules, want)
			}
			if want := int64(tc.want) * 1000; facts.BudgetMilliUSD != want {
				t.Errorf("the Task may cost %d, want %d", facts.BudgetMilliUSD, want)
			}
		})
	}
}
