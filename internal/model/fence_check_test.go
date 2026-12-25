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
	"time"
)

// #778: "refused" counts only beside a control that got through, so a probe
// that couldn't run, or a broken network, never passes for a fence.
func TestJudgeFence778(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name            string
		control, fenced DialResult
		want            FenceState
		why             string
	}{
		{"the policy stops it", DialReached, DialRefused, FenceEnforced, ""},
		{"the policy is ignored", DialReached, DialReached, FenceOpen, ""},
		{"a fenced pod that got through is proof without a control", DialRefused, DialReached, FenceOpen, ""},
		{"nothing reaches the listener", DialRefused, DialRefused, FenceUnknown, "proves nothing"},
		{"the control told nothing", "", DialRefused, FenceUnknown, "without an answer"},
		{"the fenced pod told nothing", DialReached, "", FenceUnknown, "without an answer"},
		{"another word is no answer", DialReached, "OOMKilled", FenceUnknown, "prove nothing"},
		{"the fenced pod's came and went", DialReached, DialMixed, FenceUnknown, "came and went"},
		{"the control's came and went", DialMixed, DialRefused, FenceUnknown, "came and went"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, why := JudgeFence(tt.control, tt.fenced)
			if got != tt.want || !strings.Contains(why, tt.why) || (why == "") != (tt.why == "") {
				t.Errorf("JudgeFence(%q, %q) = %q, %q; want %q, %q", tt.control, tt.fenced, got, why, tt.want, tt.why)
			}
		})
	}
}

// #778: a check that couldn't tell is no news until three in a row, and never
// closes an open fence.
func TestFenceCheckAfter778(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name    string
		answers []FenceState
		want    []string
	}{
		{"enforced at once", []FenceState{FenceEnforced}, []string{ReasonFenceEnforced}},
		{"open at once, then repaired", []FenceState{FenceOpen, FenceEnforced},
			[]string{ReasonFenceOpen, ReasonFenceEnforced}},
		{"never an answer", []FenceState{FenceUnknown, FenceUnknown, FenceUnknown},
			[]string{ReasonFenceChecking, ReasonFenceChecking, ReasonFenceUnchecked}},
		{"enforced stands for two failures",
			[]FenceState{FenceEnforced, FenceUnknown, FenceUnknown, FenceUnknown, FenceEnforced},
			[]string{ReasonFenceEnforced, ReasonFenceEnforced, ReasonFenceEnforced, ReasonFenceUnchecked, ReasonFenceEnforced}},
		{"open stands until it is closed", []FenceState{FenceOpen, FenceUnknown, FenceUnknown, FenceUnknown, FenceUnknown},
			[]string{ReasonFenceOpen, ReasonFenceOpen, ReasonFenceOpen, ReasonFenceOpen, ReasonFenceOpen}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var c FenceCheck
			if got := c.FenceReason(); got != ReasonFenceChecking {
				t.Errorf("before the first check: %s, want %s", got, ReasonFenceChecking)
			}
			for i, a := range tt.answers {
				c = c.After(a, "no node had room", now, "n")
				if got := c.FenceReason(); got != tt.want[i] {
					t.Errorf("after answer %d (%q): %s, want %s", i+1, a, got, tt.want[i])
				}
			}
		})
	}
}

func TestFenceCheckDue778(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for _, tt := range []struct {
		name  string
		check FenceCheck
		nodes string
		fits  bool
		want  bool
	}{
		{"never checked", FenceCheck{}, "a", true, true},
		{"never checked, and no node yet: an autoscaler may need the pods to add one", FenceCheck{}, "", false, true},
		{"enforced a while ago", FenceCheck{State: FenceEnforced, At: ago(59 * time.Minute), Nodes: "a"}, "a", true, false},
		{"enforced an hour ago", FenceCheck{State: FenceEnforced, At: ago(time.Hour), Nodes: "a"}, "a", true, true},
		{"enforced, no node for an agent", FenceCheck{State: FenceEnforced, At: ago(3 * time.Hour), Nodes: "a"}, "", false, false},
		{"a node joined", FenceCheck{State: FenceEnforced, At: ago(10 * time.Minute), Nodes: "a"}, "a b", true, true},
		{"a node joined right after a check", FenceCheck{State: FenceEnforced, At: ago(9 * time.Minute), Nodes: "a"}, "a b", true, false},
		{"open", FenceCheck{State: FenceOpen, At: ago(4 * time.Minute), Nodes: "a"}, "a", true, false},
		{"open for five minutes", FenceCheck{State: FenceOpen, At: ago(5 * time.Minute), Nodes: "a"}, "a", true, true},
		{"couldn't tell once", FenceCheck{Failed: 1, At: ago(time.Minute), Nodes: "a"}, "a", true, true},
		{"enforced, couldn't tell since", FenceCheck{State: FenceEnforced, Failed: 2, At: ago(time.Minute)}, "a", true, true},
		{"couldn't tell three times", FenceCheck{Failed: 3, At: ago(4 * time.Minute)}, "a", true, false},
		{"couldn't tell three times, five minutes ago", FenceCheck{Failed: 3, At: ago(5 * time.Minute)}, "a", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.check.Due(now, DefaultFenceInterval, tt.nodes, tt.fits); got != tt.want {
				t.Errorf("Due = %v, want %v", got, tt.want)
			}
		})
	}
}

// #778: the message says whether agents run, and a check that couldn't run
// never says that the fence is open.
func TestFenceMessage778(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		reason string
		hold   bool
		want   string
		not    string
	}{
		{ReasonFenceOpen, false, "Agents still run, and can reach the cluster's own services. Install a network plugin", "No agent starts"},
		{ReasonFenceOpen, true, "No agent starts until", "still run"},
		{ReasonFenceUnchecked, false, "couldn't check whether the cluster enforces NetworkPolicies: no room. Agents still run.", "ignores"},
		{ReasonFenceUnchecked, true, "No agent starts until", "ignores"},
		{ReasonFenceChecking, false, "the last check couldn't tell: no room", "ignores"},
		{ReasonFenceChecking, true, "no room. No agent starts until", "ignores"},
		{ReasonFenceEnforced, false, "enforces NetworkPolicies", "ignores"},
		{ReasonFenceCheckOff, false, "the check is off", "ignores"},
	} {
		got := FenceMessage(tt.reason, "no room", tt.hold)
		if !strings.Contains(got, tt.want) || strings.Contains(got, tt.not) {
			t.Errorf("FenceMessage(%s, hold %v) = %q; want %q in it, not %q", tt.reason, tt.hold, got, tt.want, tt.not)
		}
	}
}

// #778: a held install starts and resumes no agent in the cluster; an agent
// outside the cluster has no fence to miss, and a run under way goes on.
func TestNextTaskStepHeldForFence778(t *testing.T) {
	t.Parallel()
	const why = "The cluster ignores NetworkPolicies"
	start := TaskFacts{Phase: TaskPending, Unit: "orders-api", UnitReady: true, Protected: true, Round: 1, MaxRounds: 3}
	outside := start
	outside.Outside = true
	running := TaskFacts{Phase: TaskImplementing, Unit: "orders-api", Round: 1, MaxRounds: 3, Run: RunState{Started: true}}
	for _, tt := range []struct {
		name  string
		facts TaskFacts
		hold  bool
		want  TaskAction
	}{
		{"starts without a hold", start, false, ActionStartImplement},
		{"waits", start, true, ActionWait},
		{"offers a run outside the cluster", outside, true, ActionStartImplement},
		{"goes on", running, true, ActionWait},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.hold {
				tt.facts.FenceHold = why
			}
			got := NextTaskStep(tt.facts)
			if got.Action != tt.want {
				t.Fatalf("NextTaskStep = %+v, want %s", got, tt.want)
			}
			if held := got.Reason == ReasonFenceNotEnforced; held != (tt.name == "waits") {
				t.Errorf("reason %q, message %q", got.Reason, got.Message)
			} else if held && got.Message != why {
				t.Errorf("message %q, want %q", got.Message, why)
			}
		})
	}
}
