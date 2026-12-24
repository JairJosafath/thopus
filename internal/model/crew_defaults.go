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

import "encoding/json"

// A Problem's spec.crewDefaults (docs/design.md, "Crew defaults"; #736) are the
// approval rules and the task budget of the Crews it made, where a Crew has
// none of its own.

// CrewDefaults are the fields of a Crew its Problem may set. A field with its
// zero value is unset.
type CrewDefaults struct {
	Approval      []ApprovalRule
	TaskBudgetUSD int32
}

// CrewDefaultsRecord is what a Problem last wrote on a Crew: the
// ApprovalRulesKey of its rules, and the budget. A field a person set since is
// left out, and stays the Crew's own.
type CrewDefaultsRecord struct {
	Approval      string `json:"approval,omitempty"`
	TaskBudgetUSD int32  `json:"taskBudgetUSD,omitempty"`
}

// ParseCrewDefaultsRecord reads a record as String wrote it. One that is
// missing or can't be read records nothing: whatever the Crew has is then its
// own, so a broken record never takes a rule away.
func ParseCrewDefaultsRecord(s string) CrewDefaultsRecord {
	var r CrewDefaultsRecord
	if json.Unmarshal([]byte(s), &r) != nil {
		return CrewDefaultsRecord{}
	}
	return r
}

// String is the record as JSON; "" when it records nothing.
func (r CrewDefaultsRecord) String() string {
	if r == (CrewDefaultsRecord{}) {
		return ""
	}
	data, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(data)
}

// CrewDefaultsStep is what a Problem does to one of its Crews: which fields it
// sets to its defaults, and the record it leaves.
type CrewDefaultsStep struct {
	SetApproval, SetTaskBudget bool
	Record                     CrewDefaultsRecord
}

// NextCrewDefaults decides, field by field, whether a Crew follows its
// Problem's defaults. It does where it has nothing, or still has what the
// Problem last wrote. Any other value is the Crew's own: it stays, and is no
// longer recorded, so it stays when the Problem later gets the same value and
// then another.
func NextCrewDefaults(defaults, crew CrewDefaults, last CrewDefaultsRecord) CrewDefaultsStep {
	var step CrewDefaultsStep
	step.Record.Approval, step.SetApproval = followDefault(
		ApprovalRulesKey(defaults.Approval), ApprovalRulesKey(crew.Approval), last.Approval)
	step.Record.TaskBudgetUSD, step.SetTaskBudget = followDefault(
		defaults.TaskBudgetUSD, crew.TaskBudgetUSD, last.TaskBudgetUSD)
	return step
}

// followDefault is NextCrewDefaults for one field: want is the Problem's
// value, have the Crew's and last the recorded one.
func followDefault[T comparable](want, have, last T) (record T, set bool) {
	var unset T
	if have != unset && have != last {
		return unset, false
	}
	return want, have != want
}
