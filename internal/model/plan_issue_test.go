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

package model

import (
	"strings"
	"testing"
)

// #962: a round's issue is found again by its whole body, not by another round's
// or by one with words of somebody else, and no marker of a run is in it.
func TestPlanIssue962(t *testing.T) {
	t.Parallel()
	body := PlanIssueBody("shop", 2)
	if !IsPlanIssueBody(strings.ReplaceAll(body, "\n", "\r\n"), "shop", 2) || IsPlanIssueBody(body, "shop", 1) ||
		IsPlanIssueBody(body, "shop-2", 2) || IsPlanIssueBody("Read this first.\n"+body, "shop", 2) {
		t.Errorf("#962 the round's issue is not told apart by:\n%s", body)
	}
	if _, ok := ParseMarker(HostComment{Body: body}); ok || !strings.Contains(body, "`plan/2`") || PlanIssueTitle(2) != "Plan round 2" {
		t.Errorf("#962 the issue reads as a run's marker, or misses its branch:\n%s", body)
	}
}

// #962: when a round starts again with another planner.
func TestReplacesPlanner962(t *testing.T) {
	t.Parallel()
	outside := PlannerFacts{Phase: TaskImplementing, Agent: "your-ai", Issue: 3, Planner: "your-ai", Outside: true, OpenIssue: 3}
	inside := PlannerFacts{Phase: TaskImplementing, Agent: "planner", Planner: "planner"}
	for _, tt := range []struct {
		name   string
		from   PlannerFacts
		change func(*PlannerFacts)
		want   bool
	}{
		{"nothing changed outside", outside, func(*PlannerFacts) {}, false},
		{"nothing changed inside", inside, func(*PlannerFacts) {}, false},
		{"outside to inside", outside, func(f *PlannerFacts) { f.Planner, f.Outside = "planner", false }, true},
		{"outside to another outside", outside, func(f *PlannerFacts) { f.Planner = "other-ai" }, true},
		{"the same Agent runs inside now", outside, func(f *PlannerFacts) { f.Outside = false }, true},
		{"its issue is another repository's", outside, func(f *PlannerFacts) { f.OpenIssue = 0 }, true},
		{"inside to outside", inside, func(f *PlannerFacts) { f.Planner, f.Outside = "your-ai", true }, true},
		{"inside to inside", inside, func(f *PlannerFacts) { f.Planner = "other" }, false},
		{"not started", outside, func(f *PlannerFacts) { f.Phase, f.Planner = "", "other-ai" }, true},
		{"a missing planner", outside, func(f *PlannerFacts) { f.Planner, f.Outside, f.Missing = "gone", false, true }, false},
		{"a pass", inside, func(f *PlannerFacts) { f.Outside, f.Fixed = true, true }, false},
		{"a plan being checked", outside, func(f *PlannerFacts) { f.Phase, f.Planner = TaskChecking, "other-ai" }, true},
		{"a plan that waits for a person", outside, func(f *PlannerFacts) { f.Phase, f.Outside = TaskAwaitingApproval, false }, true},
		{"a plan a person approved", outside, func(f *PlannerFacts) {
			f.Phase, f.Outside, f.Approved = TaskAwaitingApproval, false, true
		}, false},
		{"an accepted plan", outside, func(f *PlannerFacts) { f.Phase, f.Outside = TaskMerged, false }, false},
		{"a failed one", outside, func(f *PlannerFacts) { f.Phase, f.Outside = TaskFailed, false }, false},
	} {
		f := tt.from
		if tt.change(&f); ReplacesPlanner(f) != tt.want {
			t.Errorf("#962 %s: ReplacesPlanner = %v, want %v", tt.name, !tt.want, tt.want)
		}
	}
}

// #962: an outside planner that says why it can't is heard, and one that says
// nothing pushed nothing.
func TestPlannerStopsWithItsReason962(t *testing.T) {
	t.Parallel()
	f := TaskFacts{Plan: true, Phase: TaskImplementing, Round: 1, MaxRounds: 1, Run: RunState{Started: true, Done: true,
		Result: &RunResult{Blocked: "The idea names no user."}}}
	if step := NextTaskStep(f); step.Action != ActionFail || !strings.Contains(step.Message, "The idea names no user.") {
		t.Errorf("#962 a blocked planner: %+v", step)
	}
}
