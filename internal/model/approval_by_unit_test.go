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
	shop := []InheritedRules{{Crew: "shop", Rules: app}}
	from := func(c UnitCrew, inherited []InheritedRules) UnitCrew {
		c.Inherited = inherited
		return c
	}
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
		"a Crew's own Task, in a part split from another": {started: "web",
			crews: []UnitCrew{from(crew("web", nil, ""), shop)}, app: own, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{Rules: own, Inherited: shop}},
		"by hand, in a part split from another": {crews: []UnitCrew{from(crew("web", own, ""), shop)},
			judges: Judges{Reviewer: "opus"}, want: ChangeRules{Rules: own, Inherited: shop}},
		"by hand, where one of two Crews has a split's rules": {
			crews: []UnitCrew{crew("docs", own, ""), from(crew("web", own, ""), shop)}, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{Rules: own, Inherited: shop}},
		"by hand, where two Crews have other rules and a split's": {
			crews: []UnitCrew{crew("docs", own, ""), from(crew("web", nil, ""), shop)}, judges: Judges{Reviewer: "opus"},
			want: ChangeRules{Inherited: shop,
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

// TestInheritedRules: a part that was split from another has the stricter of its own
// rules and the ones its old Crew had, change by change, and says whose asked.
func TestInheritedRules(t *testing.T) {
	t.Parallel()
	list := func(rules ...ApprovalRule) []ApprovalRule { return rules }
	person, reviewer, none := ApprovalRule{Require: ApprovalPerson}, ApprovalRule{Require: ApprovalReviewer},
		ApprovalRule{Require: ApprovalNone}
	pay := ApprovalRule{Paths: []string{"pay/"}, Require: ApprovalPerson}
	const of = ", by the rules of Crew shop, which came here with its code"
	for name, c := range map[string]struct {
		rules  []ApprovalRule
		shop   []ApprovalRule
		person string
		files  []string
		want   ApprovalNeed
	}{
		"the old Crew's are stricter": {rules: list(none), shop: list(person), want: ApprovalNeed{
			Require: ApprovalPerson, Why: "approval rule 1 (every change) asks for a person" + of}},
		"its own are stricter": {rules: list(person), shop: list(none), want: ApprovalNeed{
			Require: ApprovalPerson, Rule: 1, Why: "approval rule 1 (every change) asks for a person"}},
		"both ask the same: its own say it": {rules: list(reviewer), shop: list(reviewer), want: ApprovalNeed{
			Require: ApprovalReviewer, Rule: 1, Why: "approval rule 1 (every change) asks for the reviewer"}},
		"both ask for nobody": {rules: list(none), shop: list(none), want: ApprovalNeed{
			Require: ApprovalNone, Rule: 1, Why: "approval rule 1 (every change) asks for no review"}},
		"no rules of its own, and a file of the old one's": {shop: list(pay), files: []string{"pay/card.go"},
			want: ApprovalNeed{Require: ApprovalPerson,
				Why: "approval rule 1 (paths pay/) asks for a person for pay/card.go" + of}},
		"no rules of its own, and nothing the old one asks more for": {shop: list(none), want: ApprovalNeed{
			Require: ApprovalReviewer, Why: "neither the Crew nor its app has approval rules"}},
		"each file by both lists: a file its own let through waits by the old one's": {
			rules: list(ApprovalRule{Paths: []string{"pay/"}, Require: ApprovalNone}, reviewer), shop: list(pay, none),
			files: []string{"pay/card.go", "docs/a.md"}, want: ApprovalNeed{Require: ApprovalPerson,
				Why: "approval rule 1 (paths pay/) asks for a person for pay/card.go" + of}},
		"another judge, where the old one's leave it to the reviewer": {rules: list(reviewer), shop: list(reviewer),
			person: "another reviewer", want: ApprovalNeed{Require: ApprovalPerson, Why: "another reviewer"}},
		"another judge, where only the old one's want a review": {rules: list(none), shop: list(reviewer),
			person: "another reviewer", want: ApprovalNeed{Require: ApprovalPerson, Why: "another reviewer"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := c.files
			if files == nil {
				files = []string{"app.py"}
			}
			r := ChangeRules{Rules: c.rules, Person: c.person, Inherited: []InheritedRules{{Crew: "shop", Rules: c.shop}}}
			if r.None() {
				t.Error("None() with an old Crew's rules")
			}
			if got := r.Need(ApprovalChange{Files: files}); got != c.want {
				t.Errorf("Need()\n got %+v\nwant %+v", got, c.want)
			}
		})
	}

	labelled := ApprovalRule{Labels: []string{"risk/high"}, Require: ApprovalPerson}
	r := ChangeRules{Rules: list(none), Inherited: []InheritedRules{{Crew: "shop", Rules: list(labelled)}}}
	if got := PersonLabels(r.All()); !reflect.DeepEqual(got, []string{"risk/high"}) {
		t.Errorf("the labels that ask for a person = %v, want the old Crew's too", got)
	}
	// The UI works the same name out (ui/src/model/changeRules.test.ts).
	if got := (ChangeRules{Rules: list(reviewer), Inherited: []InheritedRules{{Crew: "shop", Rules: list(pay)}}}).Key(); got !=
		"c2d5f4134b2726a3" {
		t.Errorf("Key() = %q, and the UI would no longer know the answer", got)
	}
	keys := map[string]bool{}
	for _, r := range []ChangeRules{{Rules: list(none)}, r, {Rules: r.All()}, {Rules: list(none), Person: "x"},
		{Rules: list(none), Person: "x", Inherited: r.Inherited}} {
		if key := r.Key(); keys[key] || len(key) > 33 {
			t.Errorf("Key() = %q, taken or too long for the status", key)
		} else {
			keys[key] = true
		}
	}
}

// TestInherit: the new part of a split has the rules that were the old Crew's own, and
// those that Crew had from a split before, each once.
func TestInherit(t *testing.T) {
	t.Parallel()
	person, docs := []ApprovalRule{{Require: ApprovalPerson}}, []ApprovalRule{{Paths: []string{"docs/"}, Require: ApprovalNone}}
	early := InheritedRules{Crew: "mall", Rules: docs}
	for name, c := range map[string]struct {
		crews []UnitCrew
		want  []InheritedRules
	}{
		"no Crew":                     {},
		"a Crew that follows its app": {crews: []UnitCrew{{Name: "shop", Rules: person, FollowsApp: true}}},
		"a Crew without rules":        {crews: []UnitCrew{{Name: "shop"}}},
		"a Crew's own": {crews: []UnitCrew{{Name: "shop", Rules: person}},
			want: []InheritedRules{{Crew: "shop", Rules: person}}},
		"and those of a split before": {crews: []UnitCrew{{Name: "shop", Rules: person, Inherited: []InheritedRules{early}}},
			want: []InheritedRules{{Crew: "shop", Rules: person}, early}},
		"a Crew that follows its app, split before": {
			crews: []UnitCrew{{Name: "shop", Rules: person, FollowsApp: true, Inherited: []InheritedRules{early}}},
			want:  []InheritedRules{early}},
		"the same rules twice": {crews: []UnitCrew{{Name: "a", Rules: docs, Inherited: []InheritedRules{early}}},
			want: []InheritedRules{{Crew: "a", Rules: docs}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := Inherit(c.crews); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Inherit()\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// TestInheritInto: the Crew that is kept when two parts become one has what the Crew of
// the part that goes away had, beside what it inherited before and never twice.
func TestInheritInto(t *testing.T) {
	t.Parallel()
	person, docs := []ApprovalRule{{Require: ApprovalPerson}}, []ApprovalRule{{Paths: []string{"docs/"}, Require: ApprovalNone}}
	app, nobody := []ApprovalRule{{Paths: []string{"db/"}, Require: ApprovalPerson}}, []ApprovalRule{{Require: ApprovalNone}}
	mall := InheritedRules{Crew: "mall", Rules: docs}
	pay := InheritedRules{Crew: "pay", Rules: person}
	from := []UnitCrew{{Name: "pay", Rules: person, Inherited: []InheritedRules{mall}}}
	for name, c := range map[string]struct {
		kept UnitCrew
		from []UnitCrew
		app  []ApprovalRule
		want []InheritedRules
	}{
		"nothing to take over":       {kept: UnitCrew{Inherited: []InheritedRules{mall}}, want: []InheritedRules{mall}},
		"after what it has":          {kept: UnitCrew{Inherited: []InheritedRules{mall}}, from: from, want: []InheritedRules{mall, pay}},
		"both, where it has none":    {from: from, want: []InheritedRules{pay, mall}},
		"a second time":              {kept: UnitCrew{Inherited: []InheritedRules{pay, mall}}, from: from, want: []InheritedRules{pay, mall}},
		"the list it has as its own": {kept: UnitCrew{Rules: person}, from: from, want: []InheritedRules{mall}},
		"a Crew that follows its app, as the kept one does": {kept: UnitCrew{Rules: person, FollowsApp: true},
			from: []UnitCrew{{Name: "pay", Rules: person, FollowsApp: true, Inherited: []InheritedRules{mall}}}, app: person,
			want: []InheritedRules{mall}},
		"a Crew that follows its app, where the kept one has its own": {kept: UnitCrew{Rules: docs},
			from: []UnitCrew{{Name: "pay", Rules: app, FollowsApp: true}}, app: app, want: []InheritedRules{{Crew: "pay", Rules: app}}},
		"a Crew without rules, where the kept one has its own": {kept: UnitCrew{Rules: docs},
			from: []UnitCrew{{Name: "pay"}}, app: app, want: []InheritedRules{{Crew: "pay", Rules: app}}},
		"the app's rules, which the kept one has as its own": {kept: UnitCrew{Rules: app},
			from: []UnitCrew{{Name: "pay", Rules: app, FollowsApp: true}}, app: app},
		"a reviewer, where no rule held and the kept one lets some merge without": {kept: UnitCrew{Rules: nobody},
			from: []UnitCrew{{Name: "pay"}}, want: []InheritedRules{{Crew: "pay", Rules: []ApprovalRule{{Require: ApprovalReviewer}}}}},
		"nothing, where no rule held and the kept one asks as much": {kept: UnitCrew{Rules: person}, from: []UnitCrew{{Name: "pay"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := InheritInto(c.kept, c.from, c.app)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("InheritInto()\n got %+v, %v\nwant %+v", got, err, c.want)
			}
		})
	}

	full := UnitCrew{}
	for i := range MaxInherited {
		full.Inherited = append(full.Inherited, InheritedRules{Crew: "old",
			Rules: []ApprovalRule{{ChangedLinesOver: i + 1, Require: ApprovalPerson}}})
	}
	if got, err := InheritInto(full, []UnitCrew{full}, nil); err != nil || len(got) != MaxInherited {
		t.Errorf("a full Crew that gets nothing new: %d lists, %v", len(got), err)
	}
	if _, err := InheritInto(full, from, nil); err == nil {
		t.Error("a list too many was left out without a word")
	}
}
