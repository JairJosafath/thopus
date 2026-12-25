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

	"github.com/JairJosafath/thopus/internal/ontology"
)

var gameUnits = []ontology.Unit{{Name: "game"}}

// gameContext is a small typed context with three questions, one of them the
// person's.
func gameContext(t *testing.T) []ContextFile {
	t.Helper()
	return contextFiles(t, map[string]string{
		"erase":  "kind: Step\ncore: action\ntrigger: a player asks\nlinks: [{to: score, as: changes, effect: \"shown > gone\"}, {to: game, as: performed by}]",
		"score":  "kind: Record\ncore: thing\nstates: [shown, gone]\nlinks: [{to: game, as: kept by}]",
		"law":    "kind: Question\ncore: question\nask: world\nassume: a month\nabout: [erase, score]",
		"limits": "kind: Question\ncore: question\nask: world\nassume: ten a minute\nabout: [score]",
		"name":   "kind: Question\ncore: question\nassume: three letters\nabout: [score]",
	})
}

// contextFiles are context files by name, each given as its front matter.
func contextFiles(t *testing.T, fronts map[string]string) []ContextFile {
	t.Helper()
	out := make([]ContextFile, 0, len(fronts))
	for name, front := range fronts {
		out = append(out, contextFile(t, ContextFilePath(name), "---\nname: "+name+"\n"+front+"\n---\nAbout "+name+".\n"))
	}
	slices.SortFunc(out, func(a, b ContextFile) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func proposals(t *testing.T, text string) []ontology.Proposal {
	t.Helper()
	out, err := ontology.ParseProposals("answer", text)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPlanLookupsTakesWhatTheWorldKnows809(t *testing.T) {
	t.Parallel()
	context := gameContext(t)
	all := append(make([]string, 0, 6), "law", "limits", "name")
	got := PlanLookups(context, gameUnits, all)
	if len(got) != 2 || got[0].Question != "law" || got[1].Question != "limits" {
		t.Fatalf("PlanLookups() = %v, want law, which holds most, then limits, and never the person's", got)
	}
	if l := got[0]; l.Text != "About law." || l.Assume != "a month" || len(l.About) != 2 || len(l.Files) != 2 {
		t.Errorf("the lookup is %+v", l)
	}
	if got := PlanLookups(context, gameUnits, []string{"name", "limits"}); len(got) != 1 || got[0].Question != "limits" {
		t.Errorf("a question the round didn't write is looked up: %v", got)
	}
	for _, more := range []string{"a", "b", "c"} {
		context = append(context, contextFiles(t, map[string]string{more: "kind: Q\ncore: question\nask: world\nabout: [score]"})...)
		all = append(all, more)
	}
	if got := PlanLookups(context, gameUnits, all); len(got) != MaxLookups {
		t.Errorf("%d questions are looked up, want %d", len(got), MaxLookups)
	}
}

func TestApplyLookupsOneAfterTheOther809(t *testing.T) {
	t.Parallel()
	context := gameContext(t)
	lookups := PlanLookups(context, gameUnits, []string{"law", "limits"})
	fact := func(name, says string) ContextFile {
		return contextFiles(t, map[string]string{name: "kind: Fact\ncore: fact\nstanding: checked\nquote: " + says +
			"\nsource: https://example.com\ndate: 2026-12-25\nabout: [law]"})[0]
	}
	law := LookupAnswer{Question: "law", Files: []ContextFile{fact("within-a-month", "one month")},
		Changes: proposals(t, "- {set: law, key: answer, value: a month, why: the law says so}\n- {set: erase, key: trigger, value: within a month, why: the law}")}
	for _, tc := range []struct {
		name    string
		limits  LookupAnswer
		refused string
	}{
		{name: "both", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {set: limits, key: answer, value: ten, why: w}")}},
		{name: "the same said twice", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {set: erase, key: trigger, value: within a month, why: w}\n- {set: limits, key: answer, value: ten, why: w}")}},
		// Two experts set one trigger, and the last one won without a word (#805).
		{name: "another value", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {set: erase, key: trigger, value: at once, why: w}")},
			refused: `the answer to limits was left out: it says trigger of erase: "at once", and the answer to law says "within a month"`},
		{name: "another file of the same name", limits: LookupAnswer{Question: "limits", Files: []ContextFile{fact("within-a-month", "a year")}},
			refused: "and the answer to law says"},
		{name: "a file that is there", limits: LookupAnswer{Question: "limits", Files: []ContextFile{context[0]}}, refused: "erase is there already"},
		{name: "a removal", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {remove: name, why: w}")}, refused: "it would remove name, and an expert takes nothing away"},
		{name: "a key taken away", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {set: erase, key: trigger, value: null, why: w}")}, refused: "takes nothing away"},
		{name: "a link to nothing", limits: LookupAnswer{Question: "limits", Changes: proposals(t, "- {link: erase, to: nobody, as: tells, why: w}")}, refused: "nobody"},
		{name: "unknown", limits: LookupAnswer{Question: "limits", Unknown: "only a forum says so"}, refused: "no good source: only a forum says so"},
		{name: "nothing", limits: LookupAnswer{Question: "limits"}, refused: "it changes nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// The answers come in any order; the lookups' order is theirs.
			after, applied, refused := ApplyLookups(context, gameUnits, lookups, []LookupAnswer{tc.limits, law})
			if len(applied) == 0 || applied[0].Question != "law" {
				t.Fatalf("applied %v, want the answer to law first", applied)
			}
			if !strings.Contains(contextFileNamed(after, "erase").Text, "within a month") || contextFileNamed(after, "within-a-month").Name == "" {
				t.Errorf("the answer to law isn't in the context after")
			}
			if tc.refused == "" {
				if len(refused) != 0 || len(applied) != 2 {
					t.Errorf("refused %v", refused)
				}
				return
			}
			if len(refused) != 1 || !strings.Contains(refused[0].String(), tc.refused) {
				t.Errorf("refused %v, want %q", refused, tc.refused)
			}
		})
	}
}

func contextFileNamed(context []ContextFile, name string) ContextFile {
	for _, f := range context {
		if f.Name == name {
			return f
		}
	}
	return ContextFile{}
}
