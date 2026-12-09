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

package agentrunner

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// claudeArgs runs job's Claude Code agent on a stand-in for the claude
// program, with Claude Code's own flags, and returns the arguments it was
// given after the program's name, the session's ID replaced by "ID".
func claudeArgs(t *testing.T, job Job) []string {
	t.Helper()
	transcript, err := filepath.Abs(filepath.Join("testdata", "harness", HarnessClaudeCode, "change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	args, script := filepath.Join(dir, "args"), filepath.Join(dir, "claude")
	body := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" >'%s'\ncat >/dev/null\ncat '%s'\n", args, transcript)
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	agent, ok := claudeCode.Agent(job, func(string) string { return "" }, "").(ClaudeAgent)
	if !ok {
		t.Fatal("Claude Code's agent is not a ClaudeAgent")
	}
	// Through sh, not exec'd: a script another parallel test is writing
	// could make exec fail with "text file busy".
	agent.Command = append([]string{"/bin/sh", script}, DefaultClaudeCommand[1:]...)
	if _, err := agent.Run(context.Background(), t.TempDir(), "the prompt"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(args) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	given := strings.Fields(string(data))
	if i := slices.Index(given, "--session-id"); i >= 0 && i+1 < len(given) {
		given[i+1] = "ID"
	}
	return given
}

// TestClaudeCodeCommandPerRoleAndApproach is the command each role runs
// under each approach (docs/plans/done/harness-choice.md, step 2): the default
// is today's command, flag for flag; lean names the role's tools, loads the
// project's settings alone and no MCP server.
func TestClaudeCodeCommandPerRoleAndApproach(t *testing.T) {
	t.Parallel()
	today := []string{"-p", "--dangerously-skip-permissions", "--output-format", "stream-json", "--verbose"}
	lean := func(tools string) []string {
		return append(slices.Clone(today), "--tools", tools, "--setting-sources", "project", "--strict-mcp-config",
			"--session-id", "ID")
	}
	const (
		write    = "Read,Grep,Glob,Edit,Write,NotebookEdit,Bash,Monitor,TaskStop,Agent,Skill"
		verdict  = "Read,Grep,Glob,Bash,Monitor,TaskStop,Agent,Skill"
		planner  = "Read,Grep,Glob,Edit,Write,NotebookEdit,Agent,Skill"
		readOnly = "Read,Grep,Glob"
	)
	for _, tc := range []struct {
		name     string
		role     string
		spec     bool
		approach string
		want     []string
	}{
		{"default implementer", RoleImplement, false, model.ApproachDefault, append(slices.Clone(today), "--session-id", "ID")},
		{"unset approach", RoleTriage, false, "", append(slices.Clone(today), "--session-id", "ID")},
		{"default triager", RoleTriage, false, model.ApproachDefault, append(slices.Clone(today), "--session-id", "ID")},
		{"lean implementer", RoleImplement, false, model.ApproachLean, lean(write)},
		{"lean spec writer", RoleImplement, true, model.ApproachLean, lean(write)},
		{"lean reviewer", RoleReview, false, model.ApproachLean, lean(verdict)},
		{"lean spec reviewer", RoleReview, true, model.ApproachLean, lean(verdict)},
		{"lean verifier", RoleVerify, false, model.ApproachLean, lean(verdict)},
		{"lean judge", RoleScore, false, model.ApproachLean, lean(verdict)},
		{"lean planner", RolePlan, false, model.ApproachLean, lean(planner)},
		{"lean triager", RoleTriage, false, model.ApproachLean, lean(readOnly)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			job := Job{Role: tc.role, Harness: HarnessClaudeCode, Approach: tc.approach}
			if tc.spec {
				job.SpecPath = model.SpecPath(7)
			}
			if got := claudeArgs(t, job); !slices.Equal(got, tc.want) {
				t.Errorf("the command is\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// TestLeanOffersNoWebAndNoEditToAVerdict holds the classes' names to what
// the roles may do, whatever order the recipe lists them in.
func TestLeanOffersNoWebAndNoEditToAVerdict(t *testing.T) {
	t.Parallel()
	for _, role := range []string{RoleImplement, RoleReview, RoleVerify, RoleScore, RolePlan, RoleTriage} {
		flags := claudeApproachFlags(Job{Role: role, Approach: model.ApproachLean})
		i := slices.Index(flags, "--tools")
		if i < 0 || i+1 >= len(flags) {
			t.Fatalf("lean %s: no --tools in %q", role, flags)
		}
		tools := strings.Split(flags[i+1], ",")
		for _, web := range claudeTools[model.ToolsWeb] {
			if slices.Contains(tools, web) {
				t.Errorf("lean %s is offered %s", role, web)
			}
		}
		edits := slices.ContainsFunc(tools, func(tool string) bool { return tool == "Edit" || tool == "Write" })
		if want := role == RoleImplement || role == RolePlan; edits != want {
			t.Errorf("lean %s is offered %q", role, tools)
		}
	}
	if flags := claudeApproachFlags(Job{Role: RoleTriage, Approach: model.ApproachDefault}); len(flags) != 0 {
		t.Errorf("the default adds %q", flags)
	}
}

// TestEveryToolClassHasClaudeCodesTools: a class lean names that Claude
// Code has no tool for would offer nothing.
func TestEveryToolClassHasClaudeCodesTools(t *testing.T) {
	t.Parallel()
	for _, class := range model.ToolClasses {
		if len(claudeTools[class]) == 0 {
			t.Errorf("the tool class %s has none of Claude Code's tools", class)
		}
	}
}

// TestJobFromEnvReadsTheApproach: the approach reaches the job, the
// default when unset, and one the harness doesn't honour is refused.
func TestJobFromEnvReadsTheApproach(t *testing.T) {
	t.Parallel()
	base := map[string]string{EnvRole: RoleTriage, EnvRepoURL: "https://git.example/u.git", EnvBranch: "b",
		EnvGoal: "g", EnvUnit: "u", EnvGitUsername: "bot", EnvGitToken: "t"}
	read := func(extra map[string]string) (Job, error) {
		vars := map[string]string{}
		maps.Copy(vars, base)
		maps.Copy(vars, extra)
		return JobFromEnv(func(name string) string { return vars[name] })
	}
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{nil, model.ApproachDefault},
		{map[string]string{EnvApproach: model.ApproachLean}, model.ApproachLean},
		{map[string]string{EnvApproach: model.ApproachLean, EnvHarness: HarnessStandIn}, model.ApproachLean},
		{map[string]string{EnvApproach: model.ApproachDefault, EnvHarness: HarnessCodex}, model.ApproachDefault},
	} {
		job, err := read(tc.env)
		if err != nil || job.Approach != tc.want {
			t.Errorf("%v: approach %q (%v), want %q", tc.env, job.Approach, err, tc.want)
		}
	}
	for _, bad := range []map[string]string{
		{EnvApproach: "fast"},
		{EnvApproach: model.ApproachLean, EnvHarness: HarnessCodex},
	} {
		if _, err := read(bad); err == nil || !strings.Contains(err.Error(), EnvApproach) {
			t.Errorf("%v: error %v, want one naming %s", bad, err, EnvApproach)
		}
	}
}
