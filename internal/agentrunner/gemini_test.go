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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// The Gemini CLI's words come in pieces, and its tokens count the cached
// input in the input and leave the thoughts out of the output (#787).
func TestGeminiOutput(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "harness", HarnessGeminiCLI, "change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := parseGeminiOutput(append(data, []byte("not json\n")...))
	want := model.TokenUsage{Input: 8757, CacheRead: 40000, Output: 616}
	if out.tokens == nil || *out.tokens != want || out.answer != "Added the handler and its test." || out.failed || !out.ended {
		t.Errorf("parseGeminiOutput = %+v (tokens %+v), want tokens %+v and the words after the last tool", out, out.tokens, want)
	}
}

// A sandbox on the model proxy sends the Gemini CLI to the proxy's Gemini
// upstream with a placeholder key and the login by key; one without the proxy
// is left alone (#787).
func TestGeminiProxy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		vars  map[string]string
		want  []string
		login bool
	}{
		{"no proxy", nil, []string{geminiNoSandbox}, false},
		{"the proxy, no key: a placeholder", map[string]string{EnvModelBaseURL: "http://p:8080/"},
			[]string{geminiNoSandbox, "GOOGLE_GEMINI_BASE_URL=http://p:8080/upstreams/gemini", envGeminiAPIKey + "=" + geminiProxyKeyHolder}, true},
		{"the Agent's own upstream and a key of its own", map[string]string{EnvModelBaseURL: "http://p:8080",
			EnvModelUpstream: "local", envGeminiAPIKey: t.Name()},
			[]string{geminiNoSandbox, "GOOGLE_GEMINI_BASE_URL=http://p:8080/upstreams/local"}, true},
		{"a home of the Agent's own: its settings", map[string]string{EnvModelBaseURL: "http://p:8080", envGeminiHome: "/gemini"},
			[]string{geminiNoSandbox, "GOOGLE_GEMINI_BASE_URL=http://p:8080/upstreams/gemini", envGeminiAPIKey + "=" + geminiProxyKeyHolder}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			agent, ok := AgentFor(Job{Harness: HarnessGeminiCLI, Model: "some-model"},
				func(name string) string { return tc.vars[name] }, "/self").(GeminiAgent)
			if !ok || agent.Model != "some-model" || !slices.Equal(agent.Env, tc.want) || agent.KeyLogin != tc.login {
				t.Errorf("AgentFor(gemini-cli) = %#v, want Env %q and KeyLogin %v", agent, tc.want, tc.login)
			}
		})
	}
}

// The login by key is in the settings of a home that is there while the CLI
// runs and gone after it (#787).
func TestGeminiKeyLogin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "gemini")
	body := "#!/bin/sh\ncat >/dev/null\necho \"$" + envGeminiHome + "\"\ncat \"$" + envGeminiHome + "/.gemini/settings.json\"\n"
	writeCLI(t, script, body)
	answer, err := GeminiAgent{Command: []string{script}, KeyLogin: true}.Run(context.Background(), dir, "p")
	home, settings, _ := strings.Cut(answer, "\n")
	if err != nil || settings != geminiKeyLogin {
		t.Fatalf("the CLI's settings are %q (%v), want %q", settings, err, geminiKeyLogin)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("%s is still there after the run (%v)", home, err)
	}
}

// Events with no result are a run that was cut short, not an empty answer.
func TestGeminiWithoutAResult(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "gemini")
	writeCLI(t, script, "#!/bin/sh\ncat >/dev/null\necho '{\"type\":\"init\"}'\n")
	if answer, err := (GeminiAgent{Command: []string{script}}).Run(context.Background(), dir, "p"); err == nil {
		t.Errorf("a run with no result: answer %q and no error", answer)
	}
}

// What the Gemini CLI says when the service is down, and what is the agent's
// own failure (#787).
func TestGeminiUnavailable(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"[API Error: The model is overloaded]":                  true,
		"at async Turn.run {\n  status: 429\n}":                 true,
		`{"error":{"code": 503, "status": "UNAVAILABLE"}}`:      true,
		"You have exhausted your capacity on this model.":       true,
		"API key not valid. Please pass a valid API key.":       true,
		"[API Error: The tool schema is invalid]\n status: 400": false,
		"the tool crashed":                    false,
		"make test: want status 200, got 500": false,
	} {
		if down, at := geminiUnavailable(s, time.Now()); down != want || !at.IsZero() {
			t.Errorf("geminiUnavailable(%q) = %v, %v; want %v and no time", s, down, at, want)
		}
	}
}

// writeCLI writes a program of the test's own.
func writeCLI(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil { //nolint:gosec // a test's own script
		t.Fatal(err)
	}
}
