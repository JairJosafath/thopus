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
	"maps"
	"slices"
	"testing"
)

func TestSparingLabels(t *testing.T) {
	t.Parallel()
	rules := []ApprovalRule{
		{Labels: []string{"kind/docs", "size/small"}, Require: ApprovalNone},
		{Labels: []string{"kind/docs", "area/ui"}, Require: ApprovalReviewer},
		{Labels: []string{"risk/high"}, Require: ApprovalPerson},
	}
	got := SparingLabels(rules, []string{"risk/high", "area/ui", "kind/docs", "kind/bug"})
	if want := []string{"kind/docs", "area/ui"}; !slices.Equal(got, want) {
		t.Errorf("SparingLabels() = %v, want %v", got, want)
	}
}

func TestLabelsNoPersonPut(t *testing.T) {
	t.Parallel()
	const docs = "kind/docs"
	on := func(by string) LabelChange { return LabelChange{Label: docs, By: by} }
	off := func(by string) LabelChange { return LabelChange{Label: docs, Removed: true, By: by} }
	tests := []struct {
		name    string
		label   string
		changes []LabelChange
		want    map[string]string
	}{
		{"a person's", docs, []LabelChange{on("ada")}, nil},
		{"an agent's", docs, []LabelChange{on("agent")}, map[string]string{docs: "agent"}},
		{"the last to put it on decides: the agent", docs, []LabelChange{on("ada"), off("ada"), on("agent")},
			map[string]string{docs: "agent"}},
		{"the last to put it on decides: the person", docs, []LabelChange{on("agent"), off("agent"), on("ada")}, nil},
		{"no record of it", docs, []LabelChange{{Label: "kind/bug", By: "ada"}}, map[string]string{docs: ""}},
		{"nobody the host names", docs, []LabelChange{on("")}, map[string]string{docs: ""}},
		{"a record that ends with its removal", docs, []LabelChange{on("ada"), off("ada")}, map[string]string{docs: ""}},
		{"the operator's, from a plan", docs, []LabelChange{on("operator")}, map[string]string{docs: "operator"}},
		{"the operator's own", LabelBump, []LabelChange{{Label: LabelBump, By: "operator"}}, nil},
		{"the operator's own, by an agent", LabelBump, []LabelChange{{Label: LabelBump, By: "agent"}},
			map[string]string{LabelBump: "agent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := LabelsNoPersonPut([]string{tt.label}, tt.changes, func(by string) bool { return by == "ada" },
				func(by string) bool { return by == "operator" })
			if !maps.Equal(got, tt.want) {
				t.Errorf("LabelsNoPersonPut() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A label spares a change what a stricter rule asks when a person put it on.
func TestApprovalForLabelsNoPersonPut(t *testing.T) {
	t.Parallel()
	const docs = "kind/docs"
	none := ApprovalRule{Labels: []string{docs}, Require: ApprovalNone}
	reviewer := ApprovalRule{Labels: []string{docs}, Require: ApprovalReviewer}
	person := ApprovalRule{Paths: []string{"db/"}, Require: ApprovalPerson}
	agent, unknown := map[string]string{docs: "agent"}, map[string]string{docs: ""}
	const byAgent = "; the label kind/docs spares it nothing, as agent put it on, not a person with write access"
	const bySomebody = "; the label kind/docs spares it nothing, as the Git host doesn't say who put it on"
	const holds = "approval rule 2 (paths db/) asks for a person for db/a.sql"
	tests := []struct {
		name  string
		rules []ApprovalRule
		put   map[string]string
		want  ApprovalNeed
	}{
		{"a person's label", []ApprovalRule{none, person}, nil,
			ApprovalNeed{Require: ApprovalNone, Rule: 1, Why: "approval rule 1 (labels kind/docs) asks for no review"}},
		{"another's, before a stricter rule", []ApprovalRule{none, person}, agent,
			ApprovalNeed{Require: ApprovalPerson, Rule: 2, Why: holds + byAgent}},
		{"nobody the host names", []ApprovalRule{none, person}, unknown,
			ApprovalNeed{Require: ApprovalPerson, Rule: 2, Why: holds + bySomebody}},
		{"a Reviewer rule before a stricter one", []ApprovalRule{reviewer, person}, agent,
			ApprovalNeed{Require: ApprovalPerson, Rule: 2, Why: holds + byAgent}},
		{"with no other rule, the reviewer", []ApprovalRule{none}, agent,
			ApprovalNeed{Require: ApprovalReviewer, Why: "no other approval rule matches db/a.sql" + byAgent}},
		{"a Reviewer rule with nothing stricter after it", []ApprovalRule{reviewer, none}, agent,
			ApprovalNeed{Require: ApprovalReviewer, Rule: 1, Why: "approval rule 1 (labels kind/docs) asks for the reviewer"}},
		{"a rule for every change that asks for no more", []ApprovalRule{none, {Require: ApprovalNone}, person}, agent,
			ApprovalNeed{Require: ApprovalNone, Rule: 1, Why: "approval rule 1 (labels kind/docs) asks for no review"}},
		{"the strictest of two label rules", []ApprovalRule{none, {Labels: []string{docs}, Require: ApprovalPerson},
			{Require: ApprovalReviewer}}, agent,
			ApprovalNeed{Require: ApprovalPerson, Rule: 2, Why: "approval rule 2 (labels kind/docs) asks for a person" + byAgent}},
		{"another label of the rule that a person put on", []ApprovalRule{
			{Labels: []string{docs, "size/small"}, Require: ApprovalNone}, person}, agent,
			ApprovalNeed{Require: ApprovalNone, Rule: 1,
				Why: "approval rule 1 (labels kind/docs, size/small) asks for no review"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ApprovalFor(tt.rules, ApprovalChange{Files: []string{"db/a.sql"},
				Labels: []string{docs, "size/small"}, NoPersonPut: tt.put})
			if got != tt.want {
				t.Errorf("ApprovalFor() = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}
