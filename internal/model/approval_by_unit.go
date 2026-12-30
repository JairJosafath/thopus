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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
)

// Which approval rules hold for a change (docs/design.md, "Approval rules") comes
// from the Unit it is for, not from who started its Task: the rules of the Unit's
// Crew, else its app's. A Task a person started also names who judges it; where
// that isn't who the Unit's Crew has judge its changes, the change waits for a
// person.

// UnitCrew is a Crew of a change's Unit: its own approval rules, and who judges the
// changes it starts.
type UnitCrew struct {
	Name     string
	Rules    []ApprovalRule
	Reviewer string
	Verifier string
}

// Judges are the Agents that review and verify a Task's change; Verifier is empty
// where none does.
type Judges struct {
	Reviewer, Verifier string
}

// ChangeRules are what holds for a Task's change: the approval rules and, when
// Person is set, that a person approves what they leave to the change's judges, and
// why.
type ChangeRules struct {
	Rules  []ApprovalRule
	Person string
}

// RulesFor says what holds for a change of a Unit whose Crews are crews, in an app
// with the rules app. started is the Crew its Task's label names, and judges who
// judges it. A Crew without rules of its own has the app's. A Task none of crews
// started, a person's or one whose Crew is gone, has the rules of the Unit's Crew,
// and needs a person where its judges are not that Crew's, or where the Unit's
// Crews don't agree on the rules. A Unit without a Crew has the app's rules, and
// nobody said who judges its changes.
func RulesFor(started string, crews []UnitCrew, app []ApprovalRule, judges Judges) ChangeRules {
	rulesOf := func(c UnitCrew) []ApprovalRule {
		if len(c.Rules) > 0 {
			return c.Rules
		}
		return app
	}
	if len(crews) == 0 {
		return ChangeRules{Rules: app}
	}
	if i := slices.IndexFunc(crews, func(c UnitCrew) bool { return c.Name == started }); i >= 0 {
		return ChangeRules{Rules: rulesOf(crews[i])}
	}
	rules := rulesOf(crews[0])
	for _, c := range crews[1:] {
		if ApprovalRulesKey(rulesOf(c)) != ApprovalRulesKey(rules) {
			return ChangeRules{Person: fmt.Sprintf(
				"a person started it, and Crews %s and %s of its Unit have different approval rules", crews[0].Name, c.Name)}
		}
	}
	why := ""
	for _, c := range crews {
		other := c.otherJudge(judges)
		if other == "" {
			return ChangeRules{Rules: rules}
		}
		if why == "" {
			why = "a person started it, and " + other
		}
	}
	return ChangeRules{Rules: rules, Person: why}
}

// otherJudge says which of the Crew's judges doesn't judge a change that judges
// do; "" when they are the Crew's. A verifier the Crew doesn't have takes nothing
// away.
func (c UnitCrew) otherJudge(judges Judges) string {
	switch {
	case judges.Reviewer != c.Reviewer:
		return fmt.Sprintf("%s reviews it in place of %s, the reviewer of Crew %s", judges.Reviewer, c.Reviewer, c.Name)
	case c.Verifier != "" && judges.Verifier != c.Verifier:
		return fmt.Sprintf("%s, the verifier of Crew %s, doesn't verify it", c.Verifier, c.Name)
	}
	return ""
}

// None reports whether nothing holds: the reviewer merges the change.
func (r ChangeRules) None() bool { return len(r.Rules) == 0 && r.Person == "" }

// Need is what the change c needs (ApprovalFor): a person in place of its reviewer
// where Person says so. A rule that asks for a person or for nobody has decided it.
func (r ChangeRules) Need(c ApprovalChange) ApprovalNeed {
	need := ApprovalFor(r.Rules, c)
	if r.Person == "" || need.Require == ApprovalPerson || need.Require == ApprovalNone {
		return need
	}
	return ApprovalNeed{Require: ApprovalPerson, Why: r.Person}
}

// Key names what holds, so a Task can tell that it changed since it asked; for
// rules alone it is their ApprovalRulesKey.
func (r ChangeRules) Key() string {
	key := ApprovalRulesKey(r.Rules)
	if r.Person == "" {
		return key
	}
	sum := sha256.Sum256([]byte(r.Person))
	return key + "!" + hex.EncodeToString(sum[:])[:16]
}
