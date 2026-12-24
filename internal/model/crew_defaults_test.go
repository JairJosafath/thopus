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

import "testing"

// #736: a Crew follows its Problem's defaults where it has nothing of its own.
func TestNextCrewDefaults(t *testing.T) {
	t.Parallel()
	person := []ApprovalRule{{Require: ApprovalPerson}}
	migrations := []ApprovalRule{{Paths: []string{"*migrations/*"}, Require: ApprovalPerson}}
	reviewer := []ApprovalRule{{Require: ApprovalReviewer}}
	key := ApprovalRulesKey
	for _, tc := range []struct {
		name           string
		defaults, crew CrewDefaults
		last           CrewDefaultsRecord
		want           CrewDefaultsStep
	}{
		{name: "nothing set anywhere changes nothing"},
		{name: "a Problem without defaults leaves a Crew's own values",
			crew: CrewDefaults{Approval: person, TaskBudgetUSD: 5}},
		{name: "a new Crew gets both",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			want: CrewDefaultsStep{SetApproval: true, SetTaskBudget: true,
				Record: CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20}}},
		{name: "a Crew that has them is left as it is",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			crew:     CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			last:     CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20},
			want:     CrewDefaultsStep{Record: CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20}}},
		{name: "a change of the Problem reaches a Crew that follows",
			defaults: CrewDefaults{Approval: migrations, TaskBudgetUSD: 30},
			crew:     CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			last:     CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20},
			want: CrewDefaultsStep{SetApproval: true, SetTaskBudget: true,
				Record: CrewDefaultsRecord{Approval: key(migrations), TaskBudgetUSD: 30}}},
		{name: "defaults taken off the Problem go from a Crew that follows",
			crew: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			last: CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20},
			want: CrewDefaultsStep{SetApproval: true, SetTaskBudget: true}},
		{name: "each field is judged by itself",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 30},
			crew:     CrewDefaults{Approval: person, TaskBudgetUSD: 5},
			last:     CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20},
			want:     CrewDefaultsStep{Record: CrewDefaultsRecord{Approval: key(person)}}},
		{name: "values set by hand stay, and are not recorded",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			crew:     CrewDefaults{Approval: reviewer, TaskBudgetUSD: 5}},
		{name: "values set by hand stay when the Problem has the same",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			crew:     CrewDefaults{Approval: person, TaskBudgetUSD: 20}},
		{name: "cleared by hand, the Crew gets the Problem's again: no rules is never weaker than the app's",
			defaults: CrewDefaults{Approval: person, TaskBudgetUSD: 20},
			last:     CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20},
			want: CrewDefaultsStep{SetApproval: true, SetTaskBudget: true,
				Record: CrewDefaultsRecord{Approval: key(person), TaskBudgetUSD: 20}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := NextCrewDefaults(tc.defaults, tc.crew, tc.last)
			if got != tc.want {
				t.Errorf("NextCrewDefaults() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCrewDefaultsRecord(t *testing.T) {
	t.Parallel()
	for _, r := range []CrewDefaultsRecord{{}, {Approval: "abc"}, {TaskBudgetUSD: 20}, {Approval: "abc", TaskBudgetUSD: 20}} {
		if got := ParseCrewDefaultsRecord(r.String()); got != r {
			t.Errorf("ParseCrewDefaultsRecord(%q) = %+v, want %+v", r.String(), got, r)
		}
	}
	if s := (CrewDefaultsRecord{}).String(); s != "" {
		t.Errorf("an empty record reads %q, want none", s)
	}
	for _, broken := range []string{"{", `{"approval": 3}`, `{"approval":"abc","taskBudgetUSD":"x"}`} {
		if got := ParseCrewDefaultsRecord(broken); got != (CrewDefaultsRecord{}) {
			t.Errorf("ParseCrewDefaultsRecord(%q) = %+v, want nothing recorded", broken, got)
		}
	}
}

// Stored Crews hold this key: if it changes, each stops following its Problem.
func TestApprovalRulesKeyIsStable(t *testing.T) {
	t.Parallel()
	const want = "b6511821765c1dcf"
	if got := ApprovalRulesKey(approvalExample); got != want {
		t.Errorf("ApprovalRulesKey() = %q, want %q as in the Crews of earlier releases", got, want)
	}
}

// #736: one rule on the app holds for the folder in every part of a shared repository.
func TestApprovalPathsAcrossUnits(t *testing.T) {
	t.Parallel()
	for pattern, want := range map[string]bool{"*migrations/*": true, "migrations/": false} {
		rules := []ApprovalRule{{Paths: []string{pattern}, Require: ApprovalPerson}}
		for _, file := range []string{"orders-api/migrations/001.sql", "catalog-api/db/migrations/002.sql"} {
			got := ApprovalFor(rules, ApprovalChange{Files: []string{file}}).Require == ApprovalPerson
			if got != want {
				t.Errorf("%s asks for a person for %s: %v, want %v", pattern, file, got, want)
			}
		}
	}
}
