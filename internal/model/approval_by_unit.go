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
	// FollowsApp says that Rules are its app's, which the operator keeps in step.
	FollowsApp bool
	// Inherited are the rules it has beside its own since its Unit got code of
	// another.
	Inherited []InheritedRules
}

// InheritedRules are the approval rules that Crew had when code of its Unit went to
// another, in a split or a merge. They hold for the other Unit beside its own: what
// either list asks.
type InheritedRules struct {
	Crew  string
	Rules []ApprovalRule
}

// Inherit is what the Crew of a Unit split from another inherits, where crews are the
// Crews of the Unit it was split from: the rules they have of their own, and what they
// inherited, each list once. Rules that follow the app hold for the new Crew as they
// are, by its app.
func Inherit(crews []UnitCrew) []InheritedRules {
	var out []InheritedRules
	add := func(in InheritedRules) {
		if len(in.Rules) > 0 && !slices.ContainsFunc(out, func(o InheritedRules) bool {
			return ApprovalRulesKey(o.Rules) == ApprovalRulesKey(in.Rules)
		}) {
			out = append(out, in)
		}
	}
	for _, c := range crews {
		if !c.FollowsApp {
			add(InheritedRules{Crew: c.Name, Rules: c.Rules})
		}
		for _, in := range c.Inherited {
			add(in)
		}
	}
	return out
}

// Judges are the Agents that review and verify a Task's change; Verifier is empty
// where none does.
type Judges struct {
	Reviewer, Verifier string
}

// MaxInherited is the most lists of rules a Crew inherits: the CRD's cap.
const MaxInherited = 32

// InheritInto is what the Crew kept inherits once its Unit gets the code of the Unit
// whose Crews are from: what it has already, and then what Inherit says, without the
// lists it has, inherited or as its own. app are the rules of their app. Where kept has
// rules of its own, those of a Crew of from that follows the app would end with it, so
// they come along as they are now. Doing it again adds nothing. More lists than a Crew
// takes are an error, as leaving one out would let changes through.
func InheritInto(kept UnitCrew, from []UnitCrew, app []ApprovalRule) ([]InheritedRules, error) {
	if len(kept.Rules) > 0 && !kept.FollowsApp {
		from = slices.Clone(from)
		for i := range from {
			from[i].Rules, from[i].FollowsApp = heldFor(from[i], kept, app), false
		}
	}
	out := slices.Clone(kept.Inherited)
	for _, in := range Inherit(from) {
		key := ApprovalRulesKey(in.Rules)
		if key != ApprovalRulesKey(kept.Rules) && !slices.ContainsFunc(out, func(o InheritedRules) bool {
			return ApprovalRulesKey(o.Rules) == key
		}) {
			out = append(out, in)
		}
	}
	if len(out) > MaxInherited {
		return nil, fmt.Errorf("the crew would have %d lists of approval rules from other parts, and takes %d: "+
			"take away those it no longer needs, under What waits for you on its page", len(out), MaxInherited)
	}
	return out, nil
}

// heldFor are the rules that held for the changes of c: its own, else its app's. Where
// there are none its reviewer approved each change, which is a rule to keep only beside
// rules of kept that let one merge without.
func heldFor(c, kept UnitCrew, app []ApprovalRule) []ApprovalRule {
	switch {
	case len(c.Rules) > 0:
		return c.Rules
	case len(app) > 0:
		return app
	case slices.ContainsFunc(kept.Rules, func(r ApprovalRule) bool { return r.Require == ApprovalNone }):
		return []ApprovalRule{{Require: ApprovalReviewer}}
	}
	return nil
}

// ChangeRules are what holds for a Task's change: the approval rules, those the Unit's
// Crew inherited in a split or a merge and, when Person is set, that a person approves what they
// leave to the change's judges, and why.
type ChangeRules struct {
	Rules     []ApprovalRule
	Inherited []InheritedRules
	Person    string
}

// RulesFor says what holds for a change of a Unit whose Crews are crews, in an app
// with the rules app. started is the Crew its Task's label names, and judges who
// judges it. A Crew without rules of its own has the app's. A Task none of crews
// started, a person's or one whose Crew is gone, has the rules of the Unit's Crew,
// and needs a person where its judges are not that Crew's, or where the Unit's
// Crews don't agree on the rules. What a Crew inherited holds beside its rules. A Unit without a Crew has the app's rules, and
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
		return ChangeRules{Rules: rulesOf(crews[i]), Inherited: crews[i].Inherited}
	}
	var inherited []InheritedRules
	for _, c := range crews {
		inherited = append(inherited, c.Inherited...)
	}
	rules := rulesOf(crews[0])
	for _, c := range crews[1:] {
		if ApprovalRulesKey(rulesOf(c)) != ApprovalRulesKey(rules) {
			return ChangeRules{Inherited: inherited, Person: fmt.Sprintf(
				"a person started it, and Crews %s and %s of its Unit have different approval rules", crews[0].Name, c.Name)}
		}
	}
	why := ""
	for _, c := range crews {
		other := c.otherJudge(judges)
		if other == "" {
			return ChangeRules{Rules: rules, Inherited: inherited}
		}
		if why == "" {
			why = "a person started it, and " + other
		}
	}
	return ChangeRules{Rules: rules, Inherited: inherited, Person: why}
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
func (r ChangeRules) None() bool { return len(r.Rules) == 0 && len(r.Inherited) == 0 && r.Person == "" }

// All are the rules of every list, for what they name; which of them decides a change
// is Need's to say.
func (r ChangeRules) All() []ApprovalRule {
	all := slices.Clone(r.Rules)
	for _, in := range r.Inherited {
		all = append(all, in.Rules...)
	}
	return all
}

// Need is what the change c needs: the strictest of what each list asks (ApprovalFor),
// and a person in place of its reviewer where Person says so. A rule that asks for a
// person, or lists that all ask for nobody, have decided it. Rule is a number in Rules:
// an inherited list that decides says whose it is in Why alone.
func (r ChangeRules) Need(c ApprovalChange) ApprovalNeed {
	need := ApprovalFor(r.Rules, c)
	if len(r.Rules) == 0 && len(r.Inherited) > 0 {
		need = ApprovalNeed{Require: ApprovalReviewer, Why: "neither the Crew nor its app has approval rules"}
	}
	for _, in := range r.Inherited {
		if got := ApprovalFor(in.Rules, c); approvalRank(got.Require) > approvalRank(need.Require) {
			need = ApprovalNeed{Require: got.Require, Why: fmt.Sprintf(
				"%s, by the rules of Crew %s, which came here with its code", got.Why, in.Crew)}
		}
	}
	if r.Person == "" || need.Require == ApprovalPerson || need.Require == ApprovalNone {
		return need
	}
	return ApprovalNeed{Require: ApprovalPerson, Why: r.Person}
}

// Key names what holds, so a Task can tell that it changed since it asked; for
// rules alone it is their ApprovalRulesKey.
func (r ChangeRules) Key() string {
	key := ApprovalRulesKey(r.Rules)
	if len(r.Inherited) > 0 {
		h := sha256.New()
		_, _ = fmt.Fprintf(h, "%q\n", key)
		for _, in := range r.Inherited {
			_, _ = fmt.Fprintf(h, "%q %q\n", in.Crew, ApprovalRulesKey(in.Rules))
		}
		key = hex.EncodeToString(h.Sum(nil))[:16]
	}
	if r.Person == "" {
		return key
	}
	sum := sha256.Sum256([]byte(r.Person))
	return key + "!" + hex.EncodeToString(sum[:])[:16]
}
