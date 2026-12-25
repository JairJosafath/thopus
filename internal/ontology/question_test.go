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

import "testing"

func TestQuestionsAreThoseNobodyAnswered809(t *testing.T) {
	t.Parallel()
	q := func(name, more string) string {
		return "---\nkind: Question\ncore: question\nname: " + name + "\nabout: [stock]\n" + more + "---\nHow long?\n"
	}
	g, errs := OpenFiles(Files{
		"context/stock.md":    "---\nkind: Thing\ncore: thing\nname: stock\n---\n",
		"context/person.md":   q("person", "assume: a day\n"),
		"context/world.md":    q("world", "ask: world\nassume: a week\n"),
		"context/answered.md": q("answered", "answer: two days\n"),
		"context/outside.md":  q("outside", "origin: outside\nwhy: the bank decides\n"),
	}, nil)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	got := make([]string, 0, len(g.Questions()))
	for _, one := range g.Questions() {
		s := one.ID + ": " + one.Assume
		if one.World {
			s += ", world"
		}
		got = append(got, s)
	}
	same(t, "questions", got, []string{"person: a day", "world: a week, world"})
}

func TestWriteProposalsIsWhatParseReads809(t *testing.T) {
	t.Parallel()
	const text = `- {set: a, key: trigger, value: "yes: it #1", why: w}
- {set: a, key: states, value: [open, closed], why: w}
- {set: a, key: trigger, value: null, why: w}
- {link: a, to: b, as: changes, effect: "x > y", when: "on time", why: w}
- {unlink: a, to: b, as: changes, why: w}
- {remove: a, why: w}
- {rename: a, to: b, why: "the word: theirs"}
`
	first, err := ParseProposals("x", text)
	if err != nil {
		t.Fatal(err)
	}
	written, err := WriteProposals(first)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ParseProposals("x", written)
	if err != nil {
		t.Fatalf("%v in\n%s", err, written)
	}
	line := func(all []Proposal) (out []string) {
		for _, p := range all {
			out = append(out, p.String()+" "+p.ValueText()+" "+p.Why)
		}
		return out
	}
	same(t, "proposals", line(second), line(first))
}
