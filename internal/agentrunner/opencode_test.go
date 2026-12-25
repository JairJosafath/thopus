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
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// OpenCode's tokens: its input leaves out what the cache held and its output
// the reasoning; a step's whole prompt is how full the session got (#787).
func TestOpenCodeTokens(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "harness", HarnessOpenCode, "change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := parseOpenCodeOutput(append(data, []byte("not json\n")...))
	want := model.TokenUsage{Input: 1030, Output: 273, CacheRead: 11994, CacheWrite: 100, LargestSession: 6706}
	if out.steps != 2 || out.tokens != want || out.answer != "Added the handler and its test." || out.failed {
		t.Errorf("parseOpenCodeOutput = %+v, want two steps, tokens %+v and the last text", out, want)
	}
	agent, _, _ := standInCLI(t, openCode, "change", 0)
	if _, usage, err := agent.(UsageReporter).RunReportingUsage(t.Context(), t.TempDir(), "p"); err != nil ||
		!usage.Reported || usage.MilliUSD != 3 {
		t.Errorf("the change's cost: %+v, %v; want 3 thousandths of a dollar", usage, err)
	}
	agent, _, _ = standInCLI(t, openCode, "review", 0)
	if _, usage, err := agent.(UsageReporter).RunReportingUsage(t.Context(), t.TempDir(), "p"); err != nil || usage.Reported {
		t.Errorf("a model OpenCode has no price for: %+v, %v; want no cost, not one of 0", usage, err)
	}
}

// A sandbox on the model proxy gives OpenCode a provider that is the proxy's
// upstream, with no key; one without the proxy is left alone (#787).
func TestOpenCodeProxy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, model string
		vars        map[string]string
		wantModel   string
		wantURL     string
	}{
		{"no proxy: the Agent's own provider", "anthropic/some-model", nil, "anthropic/some-model", ""},
		{"the proxy: its OpenAI upstream", "some-model", map[string]string{EnvModelBaseURL: "http://p:8080/"},
			"thopus/some-model", "http://p:8080/upstreams/openai"},
		{"the Agent's own upstream, a model with a slash", "org/some-model",
			map[string]string{EnvModelBaseURL: "http://p:8080", EnvModelUpstream: "local"},
			"thopus/org/some-model", "http://p:8080/upstreams/local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			agent, ok := AgentFor(Job{Harness: HarnessOpenCode, Model: tc.model},
				func(name string) string { return tc.vars[name] }, "/self").(OpenCodeAgent)
			if !ok || agent.Model != tc.wantModel || agent.Command != nil {
				t.Fatalf("AgentFor(opencode) = %#v, want the model %q", agent, tc.wantModel)
			}
			if tc.wantURL == "" {
				if agent.Env != nil {
					t.Errorf("Env = %q, want none", agent.Env)
				}
				return
			}
			text, ok := strings.CutPrefix(agent.Env[0], envOpenCodeConfig+"=")
			var config struct {
				Share, Update string
				Providers     map[string]struct {
					Models   map[string]any
					Settings map[string]string
				}
			}
			if err := json.Unmarshal([]byte(text), &config); !ok || err != nil {
				t.Fatalf("Env = %q, want OpenCode's configuration first (%v)", agent.Env, err)
			}
			provider := config.Providers[openCodeProvider]
			if _, named := provider.Models[tc.model]; !named || provider.Settings["baseURL"] != tc.wantURL ||
				config.Share != "disabled" || config.Update != "disable" {
				t.Errorf("the configuration is %s, want the model %q at %s", text, tc.model, tc.wantURL)
			}
			if !slices.Contains(agent.Env, envOpenCodeNoFetch+"=1") {
				t.Errorf("Env = %q, want no download of the list of models", agent.Env)
			}
		})
	}
}

// What OpenCode says when the service is down, and what is the agent's own (#787).
func TestOpenCodeUnavailable(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"provider.internal: The model is overloaded (status 503)":           true,
		"provider.rate-limit: Rate limit reached (status 429)":              true,
		"provider.quota: out of credit":                                     true,
		"provider.auth: refused (status 401)":                               true,
		"provider.transport: Unable to connect":                             true,
		"provider.invalid-request: The tool schema is invalid (status 400)": false,
		"provider.unknown: the tool crashed":                                false,
		"make test: want status 200, got 500":                               false,
	} {
		if down, at := openCodeUnavailable(s, time.Now()); down != want || !at.IsZero() {
			t.Errorf("openCodeUnavailable(%q) = %v, %v; want %v and no time", s, down, at, want)
		}
	}
}
