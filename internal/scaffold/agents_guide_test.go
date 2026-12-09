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

package scaffold

import (
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// The sections of a guided Standard's AGENTS.md TrimAgentsGuide tells
// apart, by the start of their heading.
const (
	reviewRulesHeading = "\n## Review rules"
	lintsHeading       = "\n## Lints"
	workflowHeading    = "\n## Workflow"
	styleHeading       = "\n## Style guides"
	oneRuleHeading     = "\n## The one rule"
)

// TrimAgentsGuide on every Framework's render of the aws and ts Standards'
// AGENTS.md (docs/plans/done/harness-choice.md, step 3): the Review rules reach
// the reviewer and the judge alone; the triager and the verifier go without
// the Lints and the Style guides, the triager without the Workflow too;
// every role keeps the one rule; and a lean verifier's guide is smaller by
// at least the Review rules. The Standards hold their headings, so a
// heading renamed in a template shows here, not as a trim that does nothing.
func TestTrimAgentsGuideOnTheStandards(t *testing.T) {
	t.Parallel()
	for _, standard := range []string{"aws-standard", "ts-standard"} {
		for _, c := range templateCombos {
			if !slices.Contains(c.layers, side{model.SideStandard, standard}) {
				continue
			}
			t.Run(standard+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				_, result := renderCombo(t, c.typ, c.layers)
				file, ok := result.Files[model.AgentsGuidePath]
				if !ok {
					t.Fatalf("%s writes no %s", standard, model.AgentsGuidePath)
				}
				guide := string(file.Data)
				for _, h := range []string{reviewRulesHeading, lintsHeading, workflowHeading, styleHeading,
					oneRuleHeading} {
					if !strings.Contains(guide, h) {
						t.Fatalf("%s's AGENTS.md has no %q section:\n%s", standard, h, guide)
					}
				}
				for _, tc := range []struct {
					role string
					drop []string
				}{
					{model.RoleImplementer, []string{reviewRulesHeading}},
					{model.RoleSpecWriter, []string{reviewRulesHeading}},
					{model.RoleSpecReviewer, []string{reviewRulesHeading}},
					{model.RoleReviewer, nil},
					{model.RoleScorer, nil},
					{model.RoleVerifier, []string{reviewRulesHeading, lintsHeading, styleHeading}},
					{model.RoleTriager, []string{reviewRulesHeading, lintsHeading, styleHeading, workflowHeading}},
				} {
					got := model.TrimAgentsGuide(tc.role, guide)
					for _, h := range []string{reviewRulesHeading, lintsHeading, workflowHeading, styleHeading,
						oneRuleHeading} {
						if want := !slices.Contains(tc.drop, h); strings.Contains(got, h) != want {
							t.Errorf("the %s's AGENTS.md has %q: %v, want %v", tc.role, h, !want, want)
						}
					}
					if !strings.HasPrefix(got, "# Agent guide\n") {
						t.Errorf("the %s's AGENTS.md lost its opening:\n%s", tc.role, got)
					}
				}
				rules := len(section(guide, reviewRulesHeading))
				if verifier := model.TrimAgentsGuide(model.RoleVerifier, guide); len(guide)-len(verifier) < rules {
					t.Errorf("the verifier's AGENTS.md is %d of %d bytes, want at least the %d of the Review "+
						"rules less", len(verifier), len(guide), rules)
				}
			})
		}
	}
}

// section is the "## " section of guide that starts with heading, up to the
// next "## " heading.
func section(guide, heading string) string {
	i := strings.Index(guide, heading)
	if i < 0 {
		return ""
	}
	rest := guide[i+1:]
	if j := strings.Index(rest[1:], "\n## "); j >= 0 {
		return rest[:j+1]
	}
	return rest
}
