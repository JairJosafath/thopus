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

package ontology

import (
	"slices"
	"strings"
	"testing"
)

// #810: who may say that something was checked is for the caller to decide, so
// the engine tells whatever newly says it.
func TestVouched(t *testing.T) {
	t.Parallel()
	const fact = `---
kind: Fact
core: fact
name: deadline
standing: checked
about: [stock]
quote: within 30 days
source: https://law.example/213
date: 2026-12-25
where: England
field: law
professional: nobody yet
---
A deposit is protected within 30 days.
`
	law := func(old, new string) string { return strings.Replace(fact, old, new, 1) }
	now := with(Files{"context/deadline.md": fact})
	for _, tc := range []struct {
		name  string
		now   Files
		files Files
		ask   string
		want  []string
	}{
		{"a new checked fact", shopFiles, Files{"context/deadline.md": fact}, "", []string{"deadline says standing: checked"}},
		{"the same with a professional", shopFiles, Files{"context/deadline.md": law("nobody yet", "A. Solicitor")}, "",
			[]string{"deadline says standing: checked", "deadline says professional: A. Solicitor"}},
		{"an assumed one", shopFiles, Files{"context/deadline.md": law("standing: checked", "standing: assumed")}, "", nil},
		{"set on its own", with(Files{"context/deadline.md": law("standing: checked\n", "")}), nil,
			"- {set: deadline, key: standing, value: checked, why: I read it}", []string{"deadline says standing: checked"}},
		{"other words under the old mark", now, Files{"context/deadline.md": law("within 30 days.", "within 14 days.")}, "",
			[]string{"deadline says standing: checked"}},
		{"another quote", now, nil, "- {set: deadline, key: quote, value: within 14 days, why: w}", []string{"deadline says standing: checked"}},
		{"about something else as well", now, nil, "- {set: deadline, key: about, value: [stock, gift-wrap], why: w}", nil},
		{"renamed", now, nil, "- {rename: deadline, to: protect-by, why: w}", nil},
		{"no longer checked", now, nil, "- {set: deadline, key: standing, value: assumed, why: w}", nil},
		{"a checked link", shopFiles, nil, "- {link: reserve-stock, to: gift-wrap, as: changes, standing: checked, why: w}",
			[]string{"reserve-stock/changes/gift-wrap says standing: checked"}},
		// What was wrong on main before stops no plan, and hides nothing of it.
		{"in a file that was wrong before", with(Files{"context/deadline.md": law("standing: checked\n", "colour: red\n")}), nil,
			"- {set: deadline, key: standing, value: checked, why: I read it}", []string{"deadline says standing: checked"}},
		{"put right in a file that was wrong before", with(Files{"context/deadline.md": law("kind: Fact\n", "kind: Fact\ncolour: red\n")}), nil,
			"- {set: deadline, key: colour, value: null, why: no such key}", nil},
		{"put right and reworded", with(Files{"context/deadline.md": law("kind: Fact\n", "kind: Fact\ncolour: red\n")}), nil,
			"- {set: deadline, key: colour, value: null, why: w}\n- {set: deadline, key: quote, value: within 14 days, why: w}",
			[]string{"deadline says standing: checked"}},
		{"beside a file that was wrong before", with(Files{"context/x.md": "---\nkind: Fact\ncore: fact\nname: x\ncolour: red\n---\nX.\n"}),
			Files{"context/deadline.md": fact}, "", []string{"deadline says standing: checked"}},
		{"nothing to do with it", now, nil, "- {set: reserve-stock, key: trigger, value: the customer pays, why: w}", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := Plan(tc.now, shopUnits, Ask{Proposals: proposals(t, tc.ask), Files: tc.files})
			if len(o.Broken) > 0 {
				t.Fatalf("Broken = %v", o.Broken)
			}
			if got := texts(o.Vouched(), Vouched.String); !slices.Equal(got, tc.want) {
				t.Errorf("Vouched() = %q, want %q", got, tc.want)
			}
		})
	}
}

// #810: a fact about law, medicine or money always says who of that
// profession looked at it.
func TestAProfessionSaysWhoCheckedIt(t *testing.T) {
	t.Parallel()
	file := func(more string) Files {
		return Files{"context/f.md": "---\nkind: Fact\ncore: fact\nname: f\n" + more + "---\nTrue.\n"}
	}
	for more, want := range map[string]string{
		"field: law\n":                             "professional: nobody yet",
		"field: medicine\n":                        "professional: nobody yet",
		"field: money\n":                           "professional: nobody yet",
		"field: law\nprofessional: nobody yet\n":   "",
		"field: law\nprofessional: A. Solicitor\n": "",
		"":                                       "",
		"field: tax\nprofessional: nobody yet\n": "use one of: law, medicine, money",
		"against: [g]\n":                         "names \"g\", which is no fact",
	} {
		o := Plan(shopFiles, shopUnits, Ask{Files: file(more)})
		if got := o.Broken.Error(); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%q: Broken = %q, want %q in it", more, got, want)
		}
	}
}
