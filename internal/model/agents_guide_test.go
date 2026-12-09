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

// agentsGuideFixture is an AGENTS.md shaped like the Standards', with a
// fenced block whose "##" line is code, not a heading.
const agentsGuideFixture = "# Agent guide\n\nThis repository is shop.\n\n" +
	"## The one rule\n\n`make check` passes.\n\n" +
	"## Workflow\n\n1. Read the issue.\n\n" +
	"## Lints\n\n- Fix every finding.\n\n```sh\n## not a heading\nmake fmt\n```\n\n" +
	"## Review rules (lint can't check these)\n\n- No TODO.\n\n" +
	"## Style guides\n\n- docs/style/typescript.md\n\n" +
	"## kubebuilder\n\nRun make manifests.\n"

// TrimAgentsGuide keeps each role's sections of AGENTS.md and drops the
// rest by heading: the Review rules go to the reviewer and the judge alone
// (docs/plans/done/harness-choice.md, step 3).
func TestTrimAgentsGuide(t *testing.T) {
	t.Parallel()
	all := []string{"# Agent guide", "## The one rule", "## Workflow", "## Lints", "## not a heading",
		"## Review rules", "## Style guides", "## kubebuilder"}
	for _, tc := range []struct {
		role string
		drop []string
	}{
		{RoleImplementer, []string{"## Review rules"}},
		{RoleSpecWriter, []string{"## Review rules"}},
		{RoleReviewer, nil},
		{RoleScorer, nil},
		{RoleSpecReviewer, []string{"## Review rules"}},
		{RoleVerifier, []string{"## Lints", "## not a heading", "## Review rules", "## Style guides"}},
		{RoleTriager, []string{"## Workflow", "## Lints", "## not a heading", "## Review rules", "## Style guides"}},
		{"a role no table names", []string{"## Workflow", "## Lints", "## not a heading", "## Review rules",
			"## Style guides"}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			t.Parallel()
			got := TrimAgentsGuide(tc.role, agentsGuideFixture)
			for _, part := range all {
				dropped := false
				for _, d := range tc.drop {
					dropped = dropped || d == part
				}
				if has := strings.Contains(got, part); has == dropped {
					t.Errorf("%s: has %q is %v, want %v:\n%s", tc.role, part, has, !dropped, got)
				}
			}
			if !strings.HasPrefix(got, "# Agent guide\n\nThis repository is shop.\n") ||
				!strings.HasSuffix(got, "## kubebuilder\n\nRun make manifests.\n") {
				t.Errorf("%s: the guide's opening or a section every role uses is lost:\n%s", tc.role, got)
			}
		})
	}
}

// A guide with nothing to drop comes back as it is, and a reviewer's is
// the whole guide.
func TestTrimAgentsGuideKeepsWhatTheRoleUses(t *testing.T) {
	t.Parallel()
	if got := TrimAgentsGuide(RoleReviewer, agentsGuideFixture); got != agentsGuideFixture {
		t.Errorf("the reviewer's guide is\n%s\nwant it whole", got)
	}
	if got := TrimAgentsGuide(RoleTriager, ""); got != "" {
		t.Errorf("an empty guide trims to %q", got)
	}
}

// Lean quotes 4 KB of the slice to the roles that judge a change, and
// leaves the rest, and the default, to the runner (#546, recommendation 11).
func TestApproachSliceLimit(t *testing.T) {
	t.Parallel()
	lean, _ := ApproachOf(ApproachLean)
	def, _ := ApproachOf(ApproachDefault)
	for role, want := range map[string]int{
		RoleReviewer: LeanSliceLimit, RoleVerifier: LeanSliceLimit, RoleScorer: LeanSliceLimit,
		RoleImplementer: 0, RoleSpecWriter: 0, RoleSpecReviewer: 0, RoleTriager: 0, RolePlanner: 0,
	} {
		if got := lean.SliceLimit(role); got != want {
			t.Errorf("lean's slice limit for %s is %d, want %d", role, got, want)
		}
		if got := def.SliceLimit(role); got != 0 {
			t.Errorf("the default's slice limit for %s is %d, want none", role, got)
		}
	}
	if !lean.InlineAgentsGuide || def.InlineAgentsGuide {
		t.Errorf("lean inlines AGENTS.md: %v, the default: %v; want true, false", lean.InlineAgentsGuide,
			def.InlineAgentsGuide)
	}
}
