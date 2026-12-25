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
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

func TestOperationsStatusRoundTrips(t *testing.T) {
	t.Parallel()
	days := int32(0)
	unit := &factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{Operations: &factoryv1beta1.OperationsSpec{
		Backups: &factoryv1beta1.OperationsBackups{RetentionDays: &days, CopyToRegion: "eu-west-1"},
	}}}
	recorded := operationsStatus(specOperations(unit))
	got := scaffoldedOperations(unit, &factoryv1beta1.UnitStatus{Operations: recorded})
	if got != specOperations(unit) {
		t.Errorf("status.operations reads back as %+v, want %+v", got, specOperations(unit))
	}
	if *recorded.Backups.RetentionDays != 0 || recorded.Recovery.RPO != "1h" || recorded.Recovery.RTO != "4h" {
		t.Errorf("status.operations = %+v, want every field set, retention 0 kept", recorded)
	}
}

func TestReportOperationsApplied(t *testing.T) {
	t.Parallel()
	rpo := func(s string) *factoryv1beta1.OperationsSpec {
		return &factoryv1beta1.OperationsSpec{Recovery: &factoryv1beta1.OperationsRecovery{RPO: s}}
	}
	scaffoldedWith := func(spec *factoryv1beta1.OperationsSpec) *factoryv1beta1.OperationsSpec {
		return operationsStatus(specOperations(&factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{Operations: spec}}))
	}
	const updates = "the update acts"
	for _, tt := range []struct {
		name     string
		phase    factoryv1beta1.UnitPhase
		spec     *factoryv1beta1.OperationsSpec
		recorded *factoryv1beta1.OperationsSpec
		want     string // the reason; empty for no condition, updates for the update's pass to act
	}{
		{"not scaffolded yet", factoryv1beta1.UnitScaffolding, rpo("15m"), nil, ""},
		{"scaffolded without the block", factoryv1beta1.UnitReady, nil, scaffoldedWith(nil),
			factoryv1beta1.ReasonAppliedAtScaffold},
		{"scaffolded with the block", factoryv1beta1.UnitReady, rpo("15m"), scaffoldedWith(rpo("15m")),
			factoryv1beta1.ReasonAppliedAtScaffold},
		{"the defaults written out are no change", factoryv1beta1.UnitReady, rpo("1h"), scaffoldedWith(nil),
			factoryv1beta1.ReasonAppliedAtScaffold},
		// An operations update carries these (#1119).
		{"changed after the scaffold", factoryv1beta1.UnitReady, rpo("5m"), scaffoldedWith(rpo("15m")), updates},
		{"added after the scaffold", factoryv1beta1.UnitReady, rpo("5m"), scaffoldedWith(nil), updates},
		// The Framework doesn't read the block, or the Unit was scaffolded
		// before the factory kept it (#1209).
		{"not read by the Framework, no block", factoryv1beta1.UnitReady, nil, nil, ""},
		{"not read by the Framework, an empty block", factoryv1beta1.UnitReady,
			&factoryv1beta1.OperationsSpec{}, nil, ""},
		{"not read by the Framework, a block", factoryv1beta1.UnitReady, rpo("5m"), nil,
			factoryv1beta1.ReasonNotReadByFramework},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			unit := &factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{Operations: tt.spec,
				FrameworkRef: factoryv1beta1.LocalRef{Name: "go-cli"}}}
			status := &factoryv1beta1.UnitStatus{Phase: tt.phase, Operations: tt.recorded}
			reported := (&UnitReconciler{}).reportOperationsApplied(unit, status, "")
			c := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionOperationsApplied)
			if reported == (tt.want == updates) {
				t.Fatalf("reportOperationsApplied() = %v, want %v", reported, tt.want != updates)
			}
			if tt.want == updates {
				tt.want = ""
			}
			switch {
			case tt.want == "" && c != nil:
				t.Errorf("OperationsApplied = %s/%s, want none", c.Status, c.Reason)
			case tt.want != "" && c == nil:
				t.Errorf("no OperationsApplied, want reason %s", tt.want)
			case c != nil && c.Reason != tt.want:
				t.Errorf("OperationsApplied reason = %s (%s), want %s", c.Reason, c.Message, tt.want)
			case c != nil && c.Reason == factoryv1beta1.ReasonNotReadByFramework &&
				!strings.Contains(c.Message, "Framework go-cli doesn't read spec.operations"):
				t.Errorf("OperationsApplied message = %q, want it to name the Framework", c.Message)
			}
		})
	}
}

func TestOperationsInFlight(t *testing.T) {
	t.Parallel()
	block := func(rpo string) *factoryv1beta1.OperationsSpec {
		return operationsStatus(specOperations(&factoryv1beta1.Unit{Spec: factoryv1beta1.UnitSpec{
			Operations: &factoryv1beta1.OperationsSpec{Recovery: &factoryv1beta1.OperationsRecovery{RPO: rpo}}}}))
	}
	open := func(edit func(*factoryv1beta1.OperationsUpdateStatus)) *factoryv1beta1.OperationsUpdateStatus {
		u := &factoryv1beta1.OperationsUpdateStatus{Operations: block("5m"), Branch: "operations-update/1",
			Commit: "c0ffee", PullRequest: 7, PullRequestURL: "http://forge/shop/api/pulls/7"}
		if edit != nil {
			edit(u)
		}
		return u
	}
	for _, tt := range []struct {
		name   string
		update *factoryv1beta1.OperationsUpdateStatus
		// recorded is status.operations, the block main was last rendered with.
		recorded     *factoryv1beta1.OperationsSpec
		want, merged bool
	}{
		{"no update", nil, block("1h"), false, false},
		{"an open pull request", open(nil), block("1h"), true, false},
		{"merged at a commit", open(func(u *factoryv1beta1.OperationsUpdateStatus) { u.MergeCommit = "beef" }),
			block("5m"), false, true},
		// #1119: a merge the host named no commit for, and main couldn't be read.
		{"merged without a commit", open(nil), block("5m"), false, true},
		// #1119: a person closed it, so reading it again at each recheck finds nothing new.
		{"closed by a person", open(func(u *factoryv1beta1.OperationsUpdateStatus) {
			u.Stopped = factoryv1beta1.ReasonUpdateClosed
		}), block("1h"), false, false},
		{"refused, still open", open(func(u *factoryv1beta1.OperationsUpdateStatus) {
			u.Stopped = factoryv1beta1.ReasonUpdateRefused
		}), block("1h"), false, false},
		{"stopped before a pull request", &factoryv1beta1.OperationsUpdateStatus{Operations: block("5m"),
			Stopped: factoryv1beta1.ReasonChangedAfterScaffold}, block("1h"), false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status := &factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitReady, Operations: tt.recorded,
				OperationsUpdate: tt.update}
			if got := operationsInFlight(status); got != tt.want {
				t.Errorf("operationsInFlight() = %v, want %v", got, tt.want)
			}
			if got := operationsMerged(status); got != tt.merged {
				t.Errorf("operationsMerged() = %v, want %v", got, tt.merged)
			}
		})
	}
}
