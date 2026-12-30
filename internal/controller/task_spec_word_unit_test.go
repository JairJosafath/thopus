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

	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// TestSpecApprovalIsTheUnitsCrews: a Crew that has its reviewer approve specs says so
// for its own Unit's; a spec started by hand, or for another Unit, waits for a person.
func TestSpecApprovalIsTheUnitsCrews(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		crew, unit, want string
	}{
		"its own Unit's": {"docs", "docs", model.SpecApprovalReviewer},
		"another Unit's": {"docs", "orders-api", ""},
		"by hand":        {"", "docs", ""},
		"a Crew gone":    {"gone", "docs", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			crew := newCrewOf("shop", "docs")
			crew.Spec.SpecApproval = factoryv1beta1.SpecApprovalReviewer
			r := &TaskReconciler{Client: fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(crew).Build()}
			task := newTask("shop", "spec", "")
			task.Labels, task.Spec.UnitRef.Name = map[string]string{LabelCrew: c.crew}, c.unit
			var facts model.TaskFacts
			if err := r.crewFacts(t.Context(), task, &task.Status, &facts); err != nil {
				t.Fatal(err)
			}
			if facts.SpecApproval != c.want {
				t.Errorf("SpecApproval %q, want %q", facts.SpecApproval, c.want)
			}
		})
	}
}
