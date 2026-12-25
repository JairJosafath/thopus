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
	"fmt"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The context of a shop on main: a note others link to, and a goal the
// person stated.
func shopContext(t *testing.T) []ContextFile {
	t.Helper()
	return []ContextFile{
		contextFile(t, "context/gift-wrap.md", "---\nkind: Concept\nname: gift-wrap\nunits: [storefront]\n---\nPaper.\n"),
		contextFile(t, "context/no-overselling.md", "---\nkind: Goal\ncore: goal\nname: no-overselling\nstanding: stated\n"+
			"measure: nobody is refunded for an empty shelf\n---\n"),
		contextFile(t, "context/checkout.md", "---\nkind: Concept\nname: checkout\nlinks: [{to: gift-wrap, as: offers}]\n---\n"),
	}
}

// checkChanges checks a plan with these files over the shop's context.
func checkChanges(t *testing.T, files map[string]string, newPrompt bool) string {
	t.Helper()
	files[PlanModelFile] = ""
	plan, err := ParsePlan(files)
	if err != nil {
		return err.Error()
	}
	plan.Objects = []PlanObject{{Kind: KindUnit, Name: "storefront"}}
	var refusals []Refusal
	checkPlanContext(plan, CurrentModel{Context: shopContext(t), NewPrompt: newPrompt}, func(subject, format string, args ...any) {
		refusals = append(refusals, Refusal{subject, fmt.Sprintf(format, args...)})
	})
	return RefusalText(refusals)
}

func TestCheckPlanChecksItsContextChanges808(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, changes string
		files         map[string]string
		old           bool // no new prompt
		want          string
	}{
		{name: "a removal with its link", changes: "- {unlink: checkout, to: gift-wrap, as: offers, why: w}\n- {remove: gift-wrap, why: w}"},
		{name: "a rename", changes: "- {rename: gift-wrap, to: wrapping, why: w}"},
		{name: "a stated file, asked for by a new prompt", changes: "- {set: no-overselling, key: measure, value: x, why: prompt 4}"},
		{name: "a removal in use", changes: "- {remove: gift-wrap, why: w}", want: "plan/changes.yaml:1: remove gift-wrap: gift-wrap is still named by checkout"},
		{name: "a removal without a why", changes: "- {remove: gift-wrap}", want: "plan/changes.yaml:1: remove needs a why"},
		{name: "a stated file without a new prompt", old: true, changes: "- {set: no-overselling, key: measure, value: x, why: w}",
			want: "plan/changes.yaml: changes no-overselling, which the person said themselves"},
		{name: "a stated file written anew without a new prompt", old: true, files: map[string]string{
			"plan/context/no-overselling.md": "---\nkind: Goal\ncore: goal\nname: no-overselling\nstanding: assumed\nmeasure: x\n---\n"},
			want: "changes no-overselling, which the person said themselves"},
		{name: "a rewrite that drops a key", files: map[string]string{
			"plan/context/no-overselling.md": "---\nkind: Goal\ncore: goal\nname: no-overselling\nstanding: stated\n---\n"},
			want: "plan/context/no-overselling.md: is written without its measure"},
		{name: "a new kind that is no word", changes: "- {set: checkout, key: kind, value: two words, why: w}",
			want: `context/checkout.md: kind "two words" is not one word`},
		{name: "a rename to a Unit's name", changes: "- {rename: gift-wrap, to: storefront, why: w}", want: "is named like Unit storefront"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{PlanChangesFile: tc.changes}
			for p, text := range tc.files {
				files[p] = text
			}
			got := checkChanges(t, files, !tc.old)
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("the plan is refused with %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContextWhysTellTheHistory808(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(map[string]string{PlanModelFile: "",
		PlanChangesFile: "- {remove: gift-wrap, why: \"the shop doesn't\\n offer it\"}\n- {rename: cart, to: basket, why: prompt 4}"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ContextWhys(plan.ContextChanges), "- remove gift-wrap: the shop doesn't offer it\n- rename cart to basket: prompt 4\n"; got != want {
		t.Errorf("ContextWhys() = %q, want %q", got, want)
	}
}

// The guide's example is one the operator takes, and shows every verb (#808).
func TestPlannerGuideShowsTheContextChanges808(t *testing.T) {
	t.Parallel()
	_, after, ok := strings.Cut(plannerGuideText, "`plan/changes.yaml`, a list")
	if !ok {
		t.Fatal("PLANNER.md doesn't introduce plan/changes.yaml")
	}
	_, after, _ = strings.Cut(after, "```yaml\n")
	example, _, _ := strings.Cut(after, "```")
	changes, err := ontology.ParseProposals(PlanChangesFile, example)
	if err != nil {
		t.Fatalf("the example is refused: %v", err)
	}
	said := map[ontology.Verb]bool{}
	for _, c := range changes {
		said[c.Verb] = true
	}
	if len(said) != 5 {
		t.Errorf("the example shows %v, want set, link, unlink, remove and rename", said)
	}
}
