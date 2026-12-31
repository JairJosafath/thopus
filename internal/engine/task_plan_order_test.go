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

package engine_test

import (
	"context"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// #962: a planner's work order holds what its last try has to change, as an
// implementer's does: an agent outside reads nothing but the order.
func TestAPlannersOrderHoldsItsFeedback962(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	w.in.Plan = true
	const asked = "Two issues, please."
	rec, err := w.rt.TaskStore.Progress(context.Background(), w.in.Task)
	if err != nil {
		t.Fatal(err)
	}
	rec.Progress.Feedback = asked
	if err := w.rt.TaskStore.SaveProgress(context.Background(), w.in.Task, rec); err != nil {
		t.Fatal(err)
	}
	w.want(w.tick(), model.ActionStartImplement, model.TaskImplementing)
	offers := w.rt.Work.Offers()
	if len(offers) != 1 || offers[0].Role != model.RolePlanner || offers[0].Feedback != asked {
		t.Fatalf("#962 offers = %+v, want one planner's with the feedback %q", offers, asked)
	}
}
