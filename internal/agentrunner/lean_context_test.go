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
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// leanAgentsGuide is an AGENTS.md with the sections TrimAgentsGuide tells
// apart.
const leanAgentsGuide = "# Agent guide\n\nThis repository is shop.\n\n## The one rule\n\nmake check passes.\n\n" +
	"## Workflow\n\nCommit small.\n\n## Lints\n\nFix every finding.\n\n" +
	"## Review rules (lint can't check these)\n\nNo TODO without an issue.\n\n## Style guides\n\nRead docs/style/.\n"

// The prompt's sentence on AGENTS.md, per role, when the agent reads it
// and when the prompt quotes it.
var agentsSentences = map[string][2]string{
	"implement":   {"Read AGENTS.md first and follow it", "AGENTS.md is quoted above, as on the base branch: follow it"},
	"review":      {"Read AGENTS.md for the rules", "AGENTS.md, quoted above, holds the rules"},
	"verify":      {"Read AGENTS.md first and follow it", "AGENTS.md is quoted above, as on the base branch: follow it"},
	"triage":      {"Read AGENTS.md, the code and the docs", "AGENTS.md is quoted above. Read the code and the docs"},
	"spec":        {"Read AGENTS.md, the code and the docs", "AGENTS.md is quoted above. Read the code and the docs"},
	"spec-review": {"Read AGENTS.md and the code it plans to change.", "AGENTS.md is quoted above. Read the code"},
	"score":       {"", ""},
}

// promptsOf is every role's prompt for job and ws, by the role's name in
// agentsSentences, each with its approach's role.
func promptsOf(job Job, ws Workspace) map[string]string {
	spec := job
	spec.SpecPath = model.SpecPath(7)
	return map[string]string{
		"implement": ImplementPrompt(job, ws), "review": ReviewPrompt(job, ws), "verify": VerifyPrompt(job, ws),
		"triage": TriagePrompt(job, ws), "score": ScorePrompt(job, ws), "spec": SpecPrompt(spec, ws),
		"spec-review": SpecReviewPrompt(spec, ws),
	}
}

// approachRoles are the approach's role of each prompt in promptsOf.
var approachRoles = map[string]string{
	"implement": model.RoleImplementer, "review": model.RoleReviewer, "verify": model.RoleVerifier,
	"triage": model.RoleTriager, "score": model.RoleScorer, "spec": model.RoleSpecWriter,
	"spec-review": model.RoleSpecReviewer,
}

// Each role's prompt under each approach (docs/plans/done/harness-choice.md,
// step 3): the default asks the agent to read AGENTS.md and quotes 16 KB of
// the slice; lean quotes AGENTS.md trimmed to the role's sections, says so
// instead of asking for the read, and quotes 4 KB of the slice, with its
// path, to the reviewer, verifier and judge.
func TestPromptsPerRoleAndApproach(t *testing.T) {
	t.Parallel()
	slice := strings.Repeat("q", 20<<10)
	job := Job{Unit: "shop", Project: "p", Issue: 7, Goal: "Add a cart.", Base: "main", Branch: "thopus/7",
		CheckCommand: []string{"make", "check"}, Criteria: []string{"has tests"}}
	for _, approach := range []string{model.ApproachDefault, model.ApproachLean} {
		a, _ := model.ApproachOf(approach)
		for name, role := range approachRoles {
			t.Run(approach+"/"+name, func(t *testing.T) {
				t.Parallel()
				ws := Workspace{Slice: &ContextSlice{File: "/ctx/shop.md", Text: slice}, SliceLimit: a.SliceLimit(role)}
				if a.InlineAgentsGuide {
					ws.AgentsGuide = model.TrimAgentsGuide(role, leanAgentsGuide)
				}
				prompt := promptsOf(job, ws)[name]
				lean := approach == model.ApproachLean
				if got := strings.Contains(prompt, "This repository is shop."); got != lean {
					t.Errorf("quotes AGENTS.md: %v, want %v:\n%s", got, lean, prompt)
				}
				reviews := role == model.RoleReviewer || role == model.RoleScorer
				if got := strings.Contains(prompt, "No TODO without an issue."); got != (lean && reviews) {
					t.Errorf("quotes the Review rules: %v, want %v:\n%s", got, lean && reviews, prompt)
				}
				read, quoted := agentsSentences[name][0], agentsSentences[name][1]
				if lean {
					read, quoted = quoted, read
				}
				if !strings.Contains(prompt, read) || (quoted != "" && strings.Contains(prompt, quoted)) {
					t.Errorf("says %q: %v, says %q: %v; want the first only:\n%s", read,
						strings.Contains(prompt, read), quoted, strings.Contains(prompt, quoted), prompt)
				}
				want := maxSliceInPrompt
				if lean && (role == model.RoleReviewer || role == model.RoleVerifier || role == model.RoleScorer) {
					want = model.LeanSliceLimit
				}
				if got := longestRun(prompt, 'q'); got != want {
					t.Errorf("quotes %d bytes of the slice, want %d", got, want)
				}
				if !strings.Contains(prompt, "/ctx/shop.md") || !strings.Contains(prompt, "read the rest there") {
					t.Errorf("a clipped slice doesn't say where the rest is:\n%s", prompt)
				}
			})
		}
	}
}

// A lean verifier's prompt holds AGENTS.md, as on the base branch, without
// its Review rules; a lean reviewer's holds them; a default run's prompt
// holds none of it, and a base without AGENTS.md leaves the read to the
// agent (#551).
func TestLeanRunQuotesAGENTSFromTheBase(t *testing.T) {
	t.Parallel()
	url := bareRepo(t, map[string]string{model.AgentsGuidePath: leanAgentsGuide, "README.md": "shop\n"})
	ctx := context.Background()
	// The implementer rewrites AGENTS.md on its branch; the review must not see it.
	if got := Run(ctx, testJob(t, url, RoleImplement, 1), editAgent{path: model.AgentsGuidePath}, t.TempDir()); got.Commit == "" {
		t.Fatalf("implement = %+v", got)
	}
	for _, tc := range []struct {
		role, approach string
		quotes, rules  bool
	}{
		{RoleVerify, model.ApproachLean, true, false},
		{RoleReview, model.ApproachLean, true, true},
		{RoleTriage, model.ApproachLean, true, false},
		{RoleVerify, model.ApproachDefault, false, false},
		{RoleReview, model.ApproachDefault, false, false},
	} {
		t.Run(tc.approach+"/"+tc.role, func(t *testing.T) {
			t.Parallel()
			job := testJob(t, url, tc.role, 1)
			job.Approach = tc.approach
			job.Issue, job.Goal = 7, "Add a cart."
			agent := &promptAgent{reply: `{"verdict": "approve", "summary": "ok", "decision": "ready", "reason": "ok"}`}
			Run(ctx, job, agent, t.TempDir())
			if got := strings.Contains(agent.prompt, "This repository is shop."); got != tc.quotes {
				t.Errorf("quotes AGENTS.md: %v, want %v:\n%s", got, tc.quotes, agent.prompt)
			}
			if got := strings.Contains(agent.prompt, "No TODO without an issue."); got != tc.rules {
				t.Errorf("quotes the Review rules: %v, want %v:\n%s", got, tc.rules, agent.prompt)
			}
			if strings.Contains(agent.prompt, "changed\n") {
				t.Errorf("the prompt quotes the branch's AGENTS.md, not the base's:\n%s", agent.prompt)
			}
		})
	}
	bare := bareRepo(t, map[string]string{"README.md": "shop\n"})
	if got := Run(ctx, testJob(t, bare, RoleImplement, 1), editAgent{path: "x.txt"}, t.TempDir()); got.Commit == "" {
		t.Fatalf("implement = %+v", got)
	}
	job := testJob(t, bare, RoleVerify, 1)
	job.Approach, job.Issue, job.Goal = model.ApproachLean, 7, "Add a cart."
	agent := &promptAgent{reply: `{"verdict": "approve", "summary": "ok"}`}
	Run(ctx, job, agent, t.TempDir())
	if !strings.Contains(agent.prompt, "Read AGENTS.md first and follow it.") {
		t.Errorf("a lean verifier on a base without AGENTS.md isn't asked to read it:\n%s", agent.prompt)
	}
}

// longestRun is the length of the longest run of r in s.
func longestRun(s string, r rune) int {
	longest, run := 0, 0
	for _, c := range s {
		if c != r {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}
