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
)

// The parts of the planner's guide (planner.md), by the rounds that use them
// (docs/plans/done/harness-choice.md, step 4).
const (
	// PlannerPartCore is what every round needs: what it reads and writes,
	// how an issue is written, and the paths no issue may change.
	PlannerPartCore = "core"
	// PlannerPartPrompt is what a round with a new prompt needs to plan the
	// story: Units, the catalog, releases, context, preferences, reshapes
	// and the plan's format.
	PlannerPartPrompt = "prompt"
	// PlannerPartFailed is how failed issues are answered: by a new prompt,
	// or by the planner alone in a tending round.
	PlannerPartFailed = "failed"
)

// PlannerPart is a run of the planner's guide that one kind of round needs.
type PlannerPart struct {
	// Name is one of the PlannerPart constants.
	Name string
	// Text is the guide's bytes, cut where the next part starts.
	Text string
}

// plannerCut is where a part starts: the first line of a heading or of a rule,
// matched at the start of a line.
type plannerCut struct {
	line string
	part string
}

// plannerCuts cut the guide in the order the guide has them. The guide stays
// one file a person reads and edits whole; the cuts name where its parts
// start, so the parts joined are the guide byte for byte by construction. A
// cut that no longer matches, after an edit of the guide, fails
// TestPlannerGuideCutsMatchOnce rather than send a part short.
var plannerCuts = []plannerCut{
	{"## Start lean", PlannerPartPrompt},
	{"## The rules", PlannerPartCore},
	{"1. **Plan Units only.**", PlannerPartPrompt},
	{"6. **Write ready issues.**", PlannerPartCore},
	{"7. **Explain each choice in `choices.md`", PlannerPartPrompt},
	{"11. **Answer a failed issue only when a new prompt speaks to it,**", PlannerPartFailed},
	{"13. **Relay how much is built at once", PlannerPartPrompt},
	{"15. **File no issue that no change may make.**", PlannerPartCore},
	{"16. **Set when an app's CI runs its full check", PlannerPartPrompt},
}

// PlannerGuideText is planner.md, the guide the operator writes as PLANNER.md.
func PlannerGuideText() string { return plannerGuideText }

// PlannerGuideParts cuts guide into its parts, in order, the first part
// PlannerPartCore. It returns false when a cut isn't found once, in order, at
// the start of a line: a guide of another version, which is then used whole.
func PlannerGuideParts(guide string) ([]PlannerPart, bool) {
	parts := make([]PlannerPart, 0, len(plannerCuts)+1)
	name, from := PlannerPartCore, 0
	for _, cut := range plannerCuts {
		at := lineIndex(guide, cut.line)
		if at <= from || lineIndex(guide[at+len(cut.line):], cut.line) >= 0 {
			return nil, false
		}
		parts = append(parts, PlannerPart{Name: name, Text: guide[from:at]})
		name, from = cut.part, at
	}
	return append(parts, PlannerPart{Name: name, Text: guide[from:]}), true
}

// lineIndex is the index of the first line of s that starts with prefix, or -1.
func lineIndex(s, prefix string) int {
	if strings.HasPrefix(s, prefix) {
		return 0
	}
	if i := strings.Index(s, "\n"+prefix); i >= 0 {
		return i + 1
	}
	return -1
}

// PlannerRoundParts are the parts a round needs: a tending round decides
// failed issues and plans no story; a round with a new prompt may do both.
func PlannerRoundParts(tending bool) []string {
	if tending {
		return []string{PlannerPartCore, PlannerPartFailed}
	}
	return []string{PlannerPartCore, PlannerPartPrompt, PlannerPartFailed}
}

// PlannerGuideFor is the guide a planner is given: the parts its round needs
// when the approach splits the guide, and the guide whole otherwise. It
// reports whether it left anything out.
func (a Approach) PlannerGuideFor(guide string, tending bool) (string, bool) {
	if !a.SplitPlannerGuide {
		return guide, false
	}
	parts, ok := PlannerGuideParts(guide)
	if !ok {
		return guide, false
	}
	want := PlannerRoundParts(tending)
	var b strings.Builder
	cut := false
	for _, p := range parts {
		if !slices.Contains(want, p.Name) {
			cut = true
			continue
		}
		b.WriteString(p.Text)
	}
	return b.String(), cut
}
