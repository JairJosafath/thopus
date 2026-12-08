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

// agentsGuideSection is a section of a Standard's AGENTS.md that only some
// roles use, by the start of its "## " heading.
type agentsGuideSection struct {
	heading string
	roles   []string
}

// agentsGuideSections are the AGENTS.md sections a role may go without
// (#546, recommendation 5). Every other section, the guide's opening, "The
// one rule", "The domains", "Tools" and any a Standard adds, goes to every
// role.
//   - "Review rules" are the reviewer's checklist, and the judge's when a
//     Scorer's criterion asks whether the change follows them.
//   - "Lints" and "Style guides" say how code is written: the roles that
//     write it, plan it or judge it use them; the triager and the verifier
//     don't.
//   - "Workflow" is how a change is made and committed: the triager makes
//     none.
var agentsGuideSections = []agentsGuideSection{
	{"Workflow", []string{RoleImplementer, RoleSpecWriter, RoleReviewer, RoleSpecReviewer, RoleVerifier, RoleScorer}},
	{"Lints", []string{RoleImplementer, RoleSpecWriter, RoleReviewer, RoleSpecReviewer, RoleScorer}},
	{"Review rules", []string{RoleReviewer, RoleScorer}},
	{"Style guides", []string{RoleImplementer, RoleSpecWriter, RoleReviewer, RoleSpecReviewer, RoleScorer}},
}

// TrimAgentsGuide returns text, an AGENTS.md, without the "## " sections
// role doesn't use (agentsGuideSections), so a prompt can carry it whole.
// role is an approach's role (ApproachRole). A heading is matched by its
// start, so "## Review rules (lint can't check these)" is Review rules; a
// "#" line inside a fenced code block is never a heading.
func TrimAgentsGuide(role, text string) string {
	lines := strings.SplitAfter(text, "\n")
	out := make([]string, 0, len(lines))
	fenced, dropping := false, false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
		}
		if !fenced {
			switch {
			case strings.HasPrefix(line, "## "):
				dropping = !usesSection(role, strings.TrimSpace(strings.TrimPrefix(line, "## ")))
			case strings.HasPrefix(line, "# "):
				dropping = false
			}
		}
		if !dropping {
			out = append(out, line)
		}
	}
	return strings.Join(out, "")
}

// usesSection says whether role uses the section under heading.
func usesSection(role, heading string) bool {
	for _, s := range agentsGuideSections {
		if strings.HasPrefix(strings.ToLower(heading), strings.ToLower(s.heading)) {
			return slices.Contains(s.roles, role)
		}
	}
	return true
}
