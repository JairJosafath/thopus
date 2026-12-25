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

// The prompts name the style files AGENTS.md names for the Unit's framework,
// never "the rules in docs/style/", and nothing of style when it names none;
// under Codex, which loads AGENTS.md by itself, every prompt says it is
// loaded instead of asking for the read (#555, #546's recommendations 7 and 8).
func TestPromptsNameTheStyleFilesAndAgentsPerHarness(t *testing.T) {
	t.Parallel()
	react := Workspace{Style: []string{"docs/style/typescript.md", "docs/style/react.md", "docs/style/principles.md"}}
	goUnit := Workspace{Style: []string{"docs/style/go.md", "docs/style/principles.md"}}
	job := func(harness string) Job {
		return Job{Unit: "c", Project: "p", Issue: 4, Goal: "Issue #4", Branch: "task/x", Base: "main",
			Harness: harness, CheckCommand: []string{"make", "check"}}
	}
	spec := func(harness string) Job {
		j := job(harness)
		j.SpecPath = "docs/specs/4.md"
		return j
	}
	const loaded = "AGENTS.md is already in your context (codex loads it by itself)"
	cases := []struct {
		name   string
		prompt string
		want   []string
		not    []string
	}{
		{"implement, react, claude", ImplementPrompt(job(HarnessClaudeCode), react),
			[]string{"Read AGENTS.md first and follow it; the style rules are in docs/style/typescript.md, " +
				"docs/style/react.md and docs/style/principles.md"},
			[]string{"docs/style/ apply", "docs/style/node.md", "already in your context"}},
		{"implement, go, codex", ImplementPrompt(job(HarnessCodex), goUnit),
			[]string{loaded + ": follow it, and don't read it again; the style rules are in docs/style/go.md and " +
				"docs/style/principles.md"},
			[]string{"Read AGENTS.md", "docs/style/ apply"}},
		{"implement, go, opencode", ImplementPrompt(job(HarnessOpenCode), goUnit),
			[]string{"AGENTS.md is already in your context (opencode loads it by itself)"}, []string{"Read AGENTS.md"}},
		{"implement, go, gemini-cli", ImplementPrompt(job(HarnessGeminiCLI), goUnit),
			[]string{"Read AGENTS.md first and follow it"}, []string{"already in your context"}},
		{"implement, no style", ImplementPrompt(job(HarnessClaudeCode), Workspace{}),
			[]string{"Read AGENTS.md first and follow it.\n"}, []string{"docs/style", "style rules"}},
		{"review, react, claude", ReviewPrompt(job(HarnessClaudeCode), react),
			[]string{"Read AGENTS.md and docs/style/typescript.md, docs/style/react.md and docs/style/principles.md " +
				"for the rules the code must follow."},
			[]string{"AGENTS.md and docs/style/ for", "already in your context"}},
		{"review, go, codex", ReviewPrompt(job(HarnessCodex), goUnit),
			[]string{loaded + "; it and docs/style/go.md and docs/style/principles.md hold the rules"},
			[]string{"Read AGENTS.md"}},
		{"review, no style, codex", ReviewPrompt(job(HarnessCodex), Workspace{}),
			[]string{loaded + ": it holds the rules the code must follow."}, []string{"Read AGENTS.md", "docs/style"}},
		{"review, no style, claude", ReviewPrompt(job(HarnessClaudeCode), Workspace{}),
			[]string{"Read AGENTS.md for the rules the code must follow."}, []string{"docs/style"}},
		{"triage, claude", TriagePrompt(job(HarnessClaudeCode), react),
			[]string{"Read AGENTS.md, the code and the docs"}, []string{"already in your context"}},
		{"triage, codex", TriagePrompt(job(HarnessCodex), react),
			[]string{loaded + ". Read the code and the docs"}, []string{"Read AGENTS.md"}},
		{"verify, claude", VerifyPrompt(job(HarnessClaudeCode), react),
			[]string{"Read AGENTS.md first and follow it. If the repository has"}, []string{"already in your context"}},
		{"verify, codex", VerifyPrompt(job(HarnessCodex), react),
			[]string{loaded + ": follow it, and don't read it again. If the repository has"}, []string{"Read AGENTS.md"}},
		{"spec, claude", SpecPrompt(spec(HarnessClaudeCode), react),
			[]string{"- Read AGENTS.md, the code and the docs as much as you need to plan the issue."},
			[]string{"already in your context"}},
		{"spec, codex", SpecPrompt(spec(HarnessCodex), react),
			[]string{"- " + loaded + ". Read the code and the docs"}, []string{"Read AGENTS.md"}},
		{"spec review, claude", SpecReviewPrompt(spec(HarnessClaudeCode), react),
			[]string{"Read AGENTS.md and the code it plans to change."}, []string{"already in your context"}},
		{"spec review, codex", SpecReviewPrompt(spec(HarnessCodex), react),
			[]string{loaded + ". Read the code the spec plans to change."}, []string{"Read AGENTS.md"}},
		{"implement, stand-in", ImplementPrompt(job(HarnessStandIn), react),
			[]string{"Read AGENTS.md first and follow it"}, []string{"already in your context"}},
	}
	for _, c := range cases {
		for _, w := range c.want {
			if !strings.Contains(c.prompt, w) {
				t.Errorf("%s: prompt lacks %q:\n%s", c.name, w, c.prompt)
			}
		}
		for _, w := range c.not {
			if strings.Contains(c.prompt, w) {
				t.Errorf("%s: prompt has %q:\n%s", c.name, w, c.prompt)
			}
		}
	}
}

// What CI runs on a change is the prompt's to say, from the Unit's checks as
// CI applies them: under BeforeRelease the implementer's run is the only full
// check until a release, and the reviewer takes the tests' result from the
// summary; otherwise CI runs the same check (#555).
func TestPromptsSayWhatCIRuns(t *testing.T) {
	t.Parallel()
	every := Job{Unit: "c", Project: "p", Issue: 4, Goal: "Issue #4", Branch: "task/x", Base: "main",
		CheckCommand: []string{"make", "check"}}
	light := every
	light.ChecksBeforeRelease = true
	cases := []struct {
		name   string
		prompt string
		want   []string
		not    []string
	}{
		{"implement, every change", ImplementPrompt(every, Workspace{}),
			[]string{"leave that one to CI, which runs the same check"}, []string{"light check"}},
		{"implement, before release", ImplementPrompt(light, Workspace{}),
			[]string{"CI runs only the light check on each change", "is the only full check this change gets",
				"which tests you could not run"},
			[]string{"runs the same check"}},
		{"review, every change", ReviewPrompt(every, Workspace{}),
			[]string{`CI runs "make check" on this head too`}, []string{"light check"}},
		{"review, before release", ReviewPrompt(light, Workspace{}),
			[]string{"CI runs only the light check on this head", "take the tests' result from the implementer's summary",
				"judge the tests in the diff yourself"},
			[]string{`CI runs "make check" on this head`}},
	}
	for _, c := range cases {
		prompt := strings.Join(strings.Fields(c.prompt), " ") // phrases may wrap
		for _, w := range c.want {
			if !strings.Contains(prompt, w) {
				t.Errorf("%s: prompt lacks %q:\n%s", c.name, w, c.prompt)
			}
		}
		for _, w := range c.not {
			if strings.Contains(prompt, w) {
				t.Errorf("%s: prompt has %q:\n%s", c.name, w, c.prompt)
			}
		}
	}
}

// Every rule paragraph model.PromptRules holds is in the prompt that states
// it, word for word: the rules no Standard restates come from one place.
func TestPromptsStateTheSharedRules(t *testing.T) {
	t.Parallel()
	issue := Job{Unit: "c", Project: "p", Issue: 4, Goal: "Issue #4", Branch: "task/x", Base: "main",
		ProtectedPaths: []string{"Makefile"}, CheckCommand: []string{"make", "check"}}
	gated := issue
	gated.AllowedPaths = []string{"Makefile"}
	check, protected := "make check", protectedList(issue)
	cases := []struct {
		name, prompt, rule string
	}{
		{"implement", ImplementPrompt(issue, Workspace{}), model.ImplementProtectedRule(protected, "main", neverList(issue))},
		{"implement", ImplementPrompt(issue, Workspace{}), model.ImplementCheckRule(check, "main", false)},
		{"implement gated", ImplementPrompt(gated, Workspace{}), model.ImplementStandardChangeRule(gated.AllowedPaths,
			check, "main")},
		{"review", ReviewPrompt(issue, Workspace{}), model.ReviewProtectedRule(protected)},
		{"review", ReviewPrompt(issue, Workspace{}), model.ReviewHolesRule()},
		{"review", ReviewPrompt(issue, Workspace{}), model.ReviewCheckRule(check, "main", false)},
		{"review gated", ReviewPrompt(gated, Workspace{}), model.ReviewStandardChangeRule(gated.AllowedPaths, check,
			"main", "task/x", model.BlockedPrefix)},
	}
	for _, c := range cases {
		if !strings.Contains(c.prompt, c.rule) {
			t.Errorf("%s prompt lacks the rule:\n%s", c.name, c.rule)
		}
	}
}

func TestJobFromEnvChecks(t *testing.T) {
	t.Parallel()
	got, err := JobFromEnv(env(map[string]string{EnvChecks: model.ChecksBeforeRelease}))
	if err != nil || !got.ChecksBeforeRelease {
		t.Errorf("JobFromEnv(BeforeRelease) = %v, %v; want ChecksBeforeRelease", got.ChecksBeforeRelease, err)
	}
	if got, err := JobFromEnv(env(nil)); err != nil || got.ChecksBeforeRelease {
		t.Errorf("JobFromEnv() = %v, %v; want the full check on every change", got.ChecksBeforeRelease, err)
	}
	if _, err := JobFromEnv(env(map[string]string{EnvChecks: "Sometimes"})); err == nil ||
		!strings.Contains(err.Error(), EnvChecks) {
		t.Errorf("JobFromEnv(Sometimes) error = %v, want it to name %s", err, EnvChecks)
	}
}

// The style files a prompt names come from AGENTS.md on the base branch, as
// the role guide does, so a branch can't change the rules its review reads.
func TestStyleFilesComeFromTheBase(t *testing.T) {
	t.Parallel()
	url := bareRepo(t, map[string]string{"AGENTS.md": "# Rules\n\n## Style guides\n\n" +
		"- `docs/style/go.md`: Go\n- `docs/style/principles.md`: principles\n- `docs/style/SOURCES.md`: sources\n"})
	ctx := context.Background()
	if got := Run(ctx, testJob(t, url, RoleImplement, 1), editAgent{path: "AGENTS.md"}, t.TempDir()); got.Commit == "" {
		t.Fatalf("implement = %+v", got)
	}
	agent := &promptAgent{reply: `{"verdict": "approve", "summary": "ok"}`}
	Run(ctx, testJob(t, url, RoleReview, 1), agent, t.TempDir())
	if !strings.Contains(agent.prompt, "Read AGENTS.md and docs/style/go.md and docs/style/principles.md for the rules") {
		t.Errorf("review prompt doesn't name main's style files:\n%s", agent.prompt)
	}
}
