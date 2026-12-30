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
	"slices"
	"strings"
	"testing"
)

func TestPersonLabels(t *testing.T) {
	t.Parallel()
	rules := []ApprovalRule{
		{Labels: []string{"risk/high", "status/ready"}, Require: ApprovalPerson},
		{Labels: []string{"kind/docs"}, Require: ApprovalNone},
		{Labels: []string{"area/pay", "risk/high"}, Paths: []string{"pay/"}, Require: ApprovalPerson},
		{Paths: []string{"db/"}, Require: ApprovalPerson},
	}
	if got, want := PersonLabels(rules), []string{"risk/high", "area/pay"}; !slices.Equal(got, want) {
		t.Errorf("PersonLabels() = %v, want %v", got, want)
	}
}

// A label rule goes on holding a change once its label was seen, until a
// person who may loosen it takes the label off.
func TestHeldLabels(t *testing.T) {
	t.Parallel()
	const risk = "risk/high"
	asking := []string{risk, "area/pay"}
	on := func(by string) LabelChange { return LabelChange{Label: risk, By: by} }
	off := func(by string) LabelChange { return LabelChange{Label: risk, Removed: true, By: by} }
	tests := []struct {
		name    string
		seen    []string
		onIssue []string
		changes []LabelChange
		want    []string
	}{
		{name: "no label, none seen"},
		{name: "a label on the issue", onIssue: []string{"kind/bug", risk}, want: []string{risk}},
		{name: "a label no rule asks a person for", onIssue: []string{"kind/bug"}, seen: []string{"kind/bug"}},
		{name: "a label seen, with no changes read", seen: []string{risk}, want: []string{risk}},
		{name: "a label seen, that a person took off", seen: []string{risk},
			changes: []LabelChange{on("ada"), off("ada")}},
		{name: "a label seen, that an agent took off", seen: []string{risk},
			changes: []LabelChange{on("ada"), off("agent")}, want: []string{risk}},
		{name: "a label never seen, that an agent took off", changes: []LabelChange{on("ada"), off("agent")},
			want: []string{risk}},
		{name: "a label taken off by nobody the host names", changes: []LabelChange{on("ada"), off("")},
			want: []string{risk}},
		{name: "the last change of the label decides: the person's",
			changes: []LabelChange{on("ada"), off("agent"), on("ada"), off("ada")}},
		{name: "the last change of the label decides: the agent's",
			changes: []LabelChange{on("ada"), off("ada"), on("agent"), off("agent")}, want: []string{risk}},
		{name: "another label's removal says nothing of it", seen: []string{risk},
			changes: []LabelChange{{Label: "area/pay", Removed: true, By: "ada"}}, want: []string{risk}},
		{name: "a label put back is on the issue", onIssue: []string{risk},
			changes: []LabelChange{on("ada"), off("ada"), on("agent")}, want: []string{risk}},
		{name: "a label gone from the repository", changes: []LabelChange{on("ada")}, want: []string{risk}},
		{name: "a label gone with its changes", seen: []string{risk}, want: []string{risk}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := HeldLabels(asking, tt.seen, tt.onIssue, tt.changes, func(by string) bool { return by == "ada" })
			if !slices.Equal(got, tt.want) {
				t.Errorf("HeldLabels() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAppAccount(t *testing.T) {
	t.Parallel()
	for login, want := range map[string]bool{"ada": false, "": false, "ada-bot": false, "robot": false,
		"project_x_bot": false, "dependabot[bot]": true, "Helper[Bot]": true, "project_12_bot": true,
		"project_12_bot1": true, "project_12_bot_a1b2": true, "group_7_bot_a1b2": true} {
		if got := AppAccount(login); got != want {
			t.Errorf("AppAccount(%q) = %v, want %v", login, got, want)
		}
	}
}

// A Git host shows what a deleted account did as by its ghost user.
func TestDeletedAccount(t *testing.T) {
	t.Parallel()
	for login, want := range map[string]bool{"Ghost": true, "ghost": true, "ghost1": true, "ghost12": true, "": true,
		"ada": false, "ghostwriter": false, "ada-ghost": false, "ghost-1": false, "ghosts": false} {
		if got := DeletedAccount(login); got != want {
			t.Errorf("DeletedAccount(%q) = %v, want %v", login, got, want)
		}
	}
}

func TestPersonLabelsMessage(t *testing.T) {
	t.Parallel()
	labels := []string{"risk/high", `a "quoted", label`, `back\slash`, "größe: XL"}
	if got := PersonLabelsSeen(PersonLabelsMessage(labels)); !slices.Equal(got, labels) {
		t.Errorf("read back %q, want %q", got, labels)
	}
	if got := PersonLabelsSeen(`Another message names "risk/high"`); got != nil {
		t.Errorf("read %q of another message, want none", got)
	}
}

func TestHeldLabelsKey(t *testing.T) {
	t.Parallel()
	if HeldLabelsKey(nil) != "" {
		t.Error("no labels have a key")
	}
	ab, ba, a := HeldLabelsKey([]string{"a", "b"}), HeldLabelsKey([]string{"b", "a"}), HeldLabelsKey([]string{"a"})
	if ab != ba || ab == a || !strings.HasPrefix(ab, "+") {
		t.Errorf("keys %q, %q, %q: want the set named, whatever its order", ab, ba, a)
	}
	if n := len(ApprovalRulesKey(approvalExample) + ab); n > 64 {
		t.Errorf("the key with the rules' has %d characters, status.approval.rules holds 64", n)
	}
}

// The change's labels are read with those that go on asking, and the reason
// says so of one no longer on the issue.
func TestApprovalForHeldLabels(t *testing.T) {
	t.Parallel()
	const gone = "approval rule 1 (labels risk/high) asks for a person, as the issue had the label risk/high and no " +
		"person with write access took it off"
	held := []string{"risk/high"}
	tests := []struct {
		name   string
		change ApprovalChange
		want   ApprovalNeed
	}{
		{"on the issue", ApprovalChange{Files: []string{"app.go"}, Labels: held, Held: held},
			ApprovalNeed{Require: ApprovalPerson, Rule: 1, Why: "approval rule 1 (labels risk/high) asks for a person"}},
		{"no longer on it", ApprovalChange{Files: []string{"app.go"}, Held: held},
			ApprovalNeed{Require: ApprovalPerson, Rule: 1, Why: gone}},
		{"no longer on it, with too many files", ApprovalChange{TooManyFiles: true, Held: held},
			ApprovalNeed{Require: ApprovalPerson, Rule: 1,
				Why: gone + ", and the pull request changes more files than the Git host lists"}},
		{"a docs label beside it", ApprovalChange{Files: []string{"app.go"}, Labels: []string{"kind/docs"}, Held: held},
			ApprovalNeed{Require: ApprovalPerson, Rule: 1, Why: gone}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ApprovalFor(approvalExample[1:], tt.change); got != tt.want {
				t.Errorf("ApprovalFor() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// An accepted change whose branch took in main is reviewed again when a label
// asks for a person since, and merges once a person approved it.
func TestLabelledWhileMainMergedIn(t *testing.T) {
	t.Parallel()
	f := TaskFacts{Phase: TaskChecking, Round: 1, MaxRounds: 3, Checks: "success", MergeWhenChecksPass: true}
	tests := []struct {
		name string
		need ApprovalNeed
		want TaskAction
	}{
		{"no rules", ApprovalNeed{}, ActionMerge},
		{"left to the reviewer", ApprovalNeed{Require: ApprovalReviewer}, ActionMerge},
		{"a person approved", ApprovalNeed{Require: ApprovalPerson, Approved: true}, ActionMerge},
		{"no person approved", ApprovalNeed{Require: ApprovalPerson, Why: "approval rule 1 asks for a person"},
			ActionReviewAgain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := f
			f.Approval = tt.need
			if got := checksPassedStep(f); got.Action != tt.want {
				t.Errorf("checksPassedStep() = %+v, want %s", got, tt.want)
			}
		})
	}
}
