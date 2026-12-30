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
	"reflect"
	"testing"
)

// TestRulesFor: the rules that hold for a change come from its Unit, whoever
// started its Task.
func TestRulesFor(t *testing.T) {
	t.Parallel()
	app := []ApprovalRule{{Require: ApprovalPerson}}
	own := []ApprovalRule{{Paths: []string{"docs/"}, Require: ApprovalNone}}
	crew := func(name string, rules []ApprovalRule, verifier string) UnitCrew {
		return UnitCrew{Name: name, Rules: rules, Reviewer: "opus", Verifier: verifier}
	}
	for name, c := range map[string]struct {
		started string
		crews   []UnitCrew
		app     []ApprovalRule
		judges  Judges
		want    ChangeRules
	}{
		"no Crew: the app's":       {app: app, judges: Judges{Reviewer: "any"}, want: ChangeRules{Rules: app}},
		"no Crew and no app rules": {judges: Judges{Reviewer: "any"}},
		"the Crew that started it is gone: the app's": {started: "gone", app: app, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{Rules: app}},
		"a Crew's own Task: its rules": {started: "web", crews: []UnitCrew{crew("web", own, "")}, app: app,
			judges: Judges{Reviewer: "opus"}, want: ChangeRules{Rules: own}},
		"a Crew without rules: the app's": {started: "web", crews: []UnitCrew{crew("web", nil, "")}, app: app,
			judges: Judges{Reviewer: "opus"}, want: ChangeRules{Rules: app}},
		"a Crew's own Task keeps the judges it started with": {started: "web",
			crews: []UnitCrew{crew("web", nil, "tester")}, judges: Judges{Reviewer: "route"}},
		"a Crew's own Task beside another Crew": {started: "web",
			crews: []UnitCrew{crew("docs", app, ""), crew("web", own, "")}, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{Rules: own}},
		"by hand: the Crew's rules": {crews: []UnitCrew{crew("web", own, "")}, app: app,
			judges: Judges{Reviewer: "opus"}, want: ChangeRules{Rules: own}},
		"by hand, with a Crew's label that is not the Unit's": {started: "other",
			crews: []UnitCrew{crew("web", app, "")}, judges: Judges{Reviewer: "opus"}, want: ChangeRules{Rules: app}},
		"by hand, with the Crew's judges": {crews: []UnitCrew{crew("web", nil, "tester")},
			judges: Judges{Reviewer: "opus", Verifier: "tester"}},
		"by hand, with another reviewer": {crews: []UnitCrew{crew("web", own, "")}, judges: Judges{Reviewer: "haiku"},
			want: ChangeRules{Rules: own,
				Person: "a person started it, and haiku reviews it in place of opus, the reviewer of Crew web"}},
		"by hand, without the Crew's verifier": {crews: []UnitCrew{crew("web", nil, "tester")},
			judges: Judges{Reviewer: "opus"}, want: ChangeRules{
				Person: "a person started it, and tester, the verifier of Crew web, doesn't verify it"}},
		"by hand, with the judges of one of two Crews": {
			crews:  []UnitCrew{crew("docs", nil, "tester"), crew("web", nil, "")},
			judges: Judges{Reviewer: "opus"}},
		"by hand, where two Crews have other rules": {
			crews: []UnitCrew{crew("docs", own, ""), crew("web", nil, "")}, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{
				Person: "a person started it, and Crews docs and web of its Unit have different approval rules"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := RulesFor(c.started, c.crews, c.app, c.judges); !reflect.DeepEqual(got, c.want) {
				t.Errorf("RulesFor()\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// TestChangeRulesNeed: a change whose judges are not its Crew's needs a person
// where its judges alone would have merged it, and nothing more where a rule
// asks for a person or for nobody.
func TestChangeRulesNeed(t *testing.T) {
	t.Parallel()
	change := ApprovalChange{Files: []string{"app.py"}}
	const why = "another reviewer"
	for name, c := range map[string]struct {
		rules ChangeRules
		want  ApprovalNeed
	}{
		"nothing holds": {},
		"no rules, other judges": {rules: ChangeRules{Person: why},
			want: ApprovalNeed{Require: ApprovalPerson, Why: why}},
		"a rule leaves it to the reviewer": {
			rules: ChangeRules{Rules: []ApprovalRule{{Require: ApprovalReviewer}}, Person: why},
			want:  ApprovalNeed{Require: ApprovalPerson, Why: why}},
		"a rule asks for a person": {rules: ChangeRules{Rules: []ApprovalRule{{Require: ApprovalPerson}}, Person: why},
			want: ApprovalNeed{Require: ApprovalPerson, Rule: 1,
				Why: "approval rule 1 (every change) asks for a person"}},
		"a rule asks for nobody": {rules: ChangeRules{Rules: []ApprovalRule{{Require: ApprovalNone}}, Person: why},
			want: ApprovalNeed{Require: ApprovalNone, Rule: 1,
				Why: "approval rule 1 (every change) asks for no review"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := c.rules.Need(change); got != c.want {
				t.Errorf("Need()\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
	same := []ApprovalRule{{Require: ApprovalReviewer}}
	if (ChangeRules{Rules: same}).Key() != ApprovalRulesKey(same) {
		t.Error("the key of rules alone changed: every Task under way would be asked again")
	}
	if (ChangeRules{Rules: same}).Key() == (ChangeRules{Rules: same, Person: why}).Key() {
		t.Error("the key doesn't say that a person is asked for")
	}
}
