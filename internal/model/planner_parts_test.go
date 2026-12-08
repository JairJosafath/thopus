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
	"strings"
	"testing"
)

// The guide's parts joined are the guide byte for byte, and every cut is found
// once, in order (#552).
func TestPlannerGuideCutsMatchOnce(t *testing.T) {
	t.Parallel()
	parts, ok := PlannerGuideParts(plannerGuideText)
	if !ok {
		t.Fatal("PlannerGuideParts(planner.md): a cut is missing, repeated or out of order")
	}
	if len(parts) != len(plannerCuts)+1 {
		t.Fatalf("got %d parts, want %d", len(parts), len(plannerCuts)+1)
	}
	var joined strings.Builder
	seen := map[string]bool{}
	for i, p := range parts {
		if p.Text == "" {
			t.Errorf("part %d (%s) is empty", i, p.Name)
		}
		seen[p.Name] = true
		joined.WriteString(p.Text)
	}
	if joined.String() != plannerGuideText {
		t.Error("the parts joined are not planner.md byte for byte")
	}
	for _, name := range []string{PlannerPartCore, PlannerPartPrompt, PlannerPartFailed} {
		if !seen[name] {
			t.Errorf("no part is %q", name)
		}
	}
}

// What each part holds, by the headings and rules a round reads.
func TestPlannerGuidePartsHold(t *testing.T) {
	t.Parallel()
	parts, _ := PlannerGuideParts(plannerGuideText)
	text := map[string]string{}
	for _, p := range parts {
		text[p.Name] += p.Text
	}
	for _, tc := range []struct {
		part string
		has  []string
	}{
		{PlannerPartCore, []string{"# The planner's guide", "## What you read", "## What you write", "## The rules",
			"6. **Write ready issues.**", "15. **File no issue that no change may make.**"}},
		{PlannerPartPrompt, []string{"## Start lean", "1. **Plan Units only.**", "9. **Name the Units that ship",
			"14. **Plan each request", "20. **Reshape what exists", "## The plan's format"}},
		{PlannerPartFailed, []string{"11. **Answer a failed issue", "12. **A tending round has no new prompt.**",
			"answer: wait", "answer: ask"}},
	} {
		for _, want := range tc.has {
			if !strings.Contains(text[tc.part], want) {
				t.Errorf("part %s lacks %q", tc.part, want)
			}
		}
	}
}

func TestPlannerGuideFor(t *testing.T) {
	t.Parallel()
	lean, _ := ApproachOf(ApproachLean)
	def, _ := ApproachOf(ApproachDefault)
	for _, tc := range []struct {
		name     string
		approach Approach
		tending  bool
		wantCut  bool
		has      []string
		lacks    []string
	}{
		{name: "default prompt round", approach: def},
		{name: "default tending round", approach: def, tending: true},
		{name: "lean prompt round", approach: lean},
		{name: "lean tending round", approach: lean, tending: true, wantCut: true,
			has: []string{"## What you read", "6. **Write ready issues.**", "11. **Answer a failed issue",
				"12. **A tending round has no new prompt.**", "15. **File no issue"},
			lacks: []string{"## Start lean", "1. **Plan Units only.**", "13. **Relay how much",
				"20. **Reshape what exists", "## The plan's format"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, cut := tc.approach.PlannerGuideFor(plannerGuideText, tc.tending)
			if cut != tc.wantCut {
				t.Fatalf("cut = %v, want %v", cut, tc.wantCut)
			}
			if !tc.wantCut {
				if got != plannerGuideText {
					t.Error("the guide is not whole")
				}
				return
			}
			// #546 recommendation 4: at least 8 KB less for a tending round.
			if saved := len(plannerGuideText) - len(got); saved < 8*1024 {
				t.Errorf("a lean tending round's guide is %d bytes smaller, want at least 8 KB", saved)
			}
			for _, want := range tc.has {
				if !strings.Contains(got, want) {
					t.Errorf("guide lacks %q", want)
				}
			}
			for _, not := range tc.lacks {
				if strings.Contains(got, not) {
					t.Errorf("guide holds %q", not)
				}
			}
		})
	}
}

// A guide the cuts don't fit, another version's, is given whole.
func TestPlannerGuideForOtherGuide(t *testing.T) {
	t.Parallel()
	lean, _ := ApproachOf(ApproachLean)
	moved := strings.Replace(plannerGuideText, "## Start lean", "## Begin small", 1)
	twice := plannerGuideText + "\n## Start lean\n"
	reordered := strings.Replace(plannerGuideText, "## Start lean", "## Begun", 1) + "\n## Start lean\n"
	for name, guide := range map[string]string{
		"a cut missing":      moved,
		"a cut twice":        twice,
		"a cut out of order": reordered,
		"another guide":      "# Some guide\n\nPlan well.\n",
		"empty":              "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, ok := PlannerGuideParts(guide); ok {
				t.Error("PlannerGuideParts() = ok")
			}
			if got, cut := lean.PlannerGuideFor(guide, true); cut || got != guide {
				t.Errorf("PlannerGuideFor() cut = %v, or changed the guide", cut)
			}
		})
	}
}

// A cut matches the start of a line only, never the middle of one.
func TestPlannerGuideCutAtLineStart(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		s, prefix string
		want      int
	}{
		{"## A\nb", "## A", 0},
		{"x\n## A\n", "## A", 2},
		{"x ## A\n", "## A", -1},
		{"", "## A", -1},
	} {
		if got := lineIndex(tc.s, tc.prefix); got != tc.want {
			t.Errorf("lineIndex(%q, %q) = %d, want %d", tc.s, tc.prefix, got, tc.want)
		}
	}
}
