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
	"testing"
)

func TestApproachOf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, want string
		ok         bool
	}{
		{"", ApproachDefault, true},
		{ApproachDefault, ApproachDefault, true},
		{ApproachLean, ApproachLean, true},
		{"fast", "", false},
	} {
		a, ok := ApproachOf(tc.name)
		if ok != tc.ok || a.Name != tc.want {
			t.Errorf("ApproachOf(%q) = %q, %v; want %q, %v", tc.name, a.Name, ok, tc.want, tc.ok)
		}
	}
	if got := ApproachNames(); !slices.Equal(got, []string{ApproachDefault, ApproachLean}) {
		t.Errorf("ApproachNames() = %q", got)
	}
}

// TestLeanToolsPerRole holds lean's recipe to decision 4 of
// docs/plans/done/harness-choice.md: the triager reads, the roles that give a
// verdict write nothing, the planner runs nothing, and no role has the web.
func TestLeanToolsPerRole(t *testing.T) {
	t.Parallel()
	lean, _ := ApproachOf(ApproachLean)
	for _, tc := range []struct {
		role string
		spec bool
		want []ToolClass
	}{
		{RoleImplementer, false, []ToolClass{ToolsRead, ToolsWrite, ToolsShell, ToolsSubagents}},
		{RoleImplementer, true, []ToolClass{ToolsRead, ToolsWrite, ToolsShell, ToolsSubagents}},
		{RoleReviewer, false, []ToolClass{ToolsRead, ToolsShell, ToolsSubagents}},
		{RoleReviewer, true, []ToolClass{ToolsRead, ToolsShell, ToolsSubagents}},
		{RoleVerifier, false, []ToolClass{ToolsRead, ToolsShell, ToolsSubagents}},
		{RoleScorer, false, []ToolClass{ToolsRead, ToolsShell, ToolsSubagents}},
		{RolePlanner, false, []ToolClass{ToolsRead, ToolsWrite, ToolsSubagents}},
		{RoleTriager, false, []ToolClass{ToolsRead}},
		{"a role no recipe knows", false, []ToolClass{ToolsRead}},
	} {
		got, narrowed := lean.ToolsFor(ApproachRole(tc.role, tc.spec))
		if !narrowed || !slices.Equal(got, tc.want) {
			t.Errorf("lean %s (spec %v): %q, %v; want %q", tc.role, tc.spec, got, narrowed, tc.want)
		}
		if slices.Contains(got, ToolsWeb) {
			t.Errorf("lean %s has the web", tc.role)
		}
	}
	if !lean.ProjectSettingsOnly || !lean.NoMCP {
		t.Errorf("lean loads more than the project's settings: %+v", lean)
	}
	def, _ := ApproachOf(ApproachDefault)
	if !lean.ResumeSessions || def.ResumeSessions {
		t.Errorf("lean resumes sessions %v, default %v; want lean alone (#553)", lean.ResumeSessions, def.ResumeSessions)
	}
	if tools, narrowed := def.ToolsFor(RoleTriager); narrowed || tools != nil {
		t.Errorf("default narrows the triager's tools to %q", tools)
	}
	if def.ProjectSettingsOnly || def.NoMCP {
		t.Errorf("default changes what the harness loads: %+v", def)
	}
}

func TestApproachRole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		role string
		spec bool
		want string
	}{
		{RoleImplementer, false, RoleImplementer},
		{RoleImplementer, true, RoleSpecWriter},
		{RoleReviewer, true, RoleSpecReviewer},
		{RoleVerifier, true, RoleVerifier},
		{RoleTriager, false, RoleTriager},
	} {
		if got := ApproachRole(tc.role, tc.spec); got != tc.want {
			t.Errorf("ApproachRole(%q, %v) = %q, want %q", tc.role, tc.spec, got, tc.want)
		}
	}
}
