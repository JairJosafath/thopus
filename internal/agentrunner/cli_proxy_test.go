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
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelproxy"
)

// envHarnessCLIs is the folder with the real opencode and gemini programs, as
// npm installs the ones the agent image pins. The Codex CLI workflow sets it;
// the test runs only then.
const envHarnessCLIs = "THOPUS_TEST_HARNESS_CLIS"

const cliModel, cliAnswer = "some-model", "Done, said the stand-in."

// TestCLIsThroughTheModelProxy runs what the opencode and gemini-cli harnesses
// build, on the real CLIs, through the real model proxy, to a stand-in for the
// vendor's API (#787): the CLI reaches the upstream the Agent names, every call
// arrives with the proxy's key and never the placeholder, the CLI's home keeps
// no key, and the answer and the tokens come back. A CLI that takes its address another way fails here,
// as Codex once did (#789).
//
//nolint:paralleltest // it sets the environment the CLI inherits
func TestCLIsThroughTheModelProxy(t *testing.T) {
	bin := os.Getenv(envHarnessCLIs)
	if bin == "" {
		t.Skipf("%s names no folder with the CLIs", envHarnessCLIs)
	}
	for _, tc := range []struct {
		harness, upstream string // upstream is THOPUS_MODEL_UPSTREAM
		name              string // the proxy's upstream the CLI must reach
		program           string
		auth, header      string
		root              string // the upstream's own path
		called            string // what the stand-in is asked
		events            []string
		want              model.TokenUsage
	}{
		{HarnessOpenCode, "", openCodeUpstream, "opencode", modelproxy.AuthBearer, "Authorization", "/v1",
			"/v1/chat/completions", chatEvents, model.TokenUsage{Input: 40, CacheRead: 60, Output: 7, LargestSession: 100}},
		{HarnessOpenCode, "local", "local", "opencode", modelproxy.AuthBearer, "Authorization", "/v1",
			"/v1/chat/completions", chatEvents, model.TokenUsage{Input: 40, CacheRead: 60, Output: 7, LargestSession: 100}},
		{HarnessGeminiCLI, "", geminiUpstream, "gemini", modelproxy.AuthHeaderPrefix + "x-goog-api-key", "X-Goog-Api-Key", "",
			"/v1beta/models/" + cliModel + ":streamGenerateContent", geminiEvents,
			model.TokenUsage{Input: 40, CacheRead: 60, Output: 7}},
	} {
		t.Run(tc.harness+" to "+tc.name, func(t *testing.T) {
			key := rand.Text()
			vendor := &vendorStandIn{events: tc.events, header: tc.header}
			upstream := httptest.NewServer(vendor)
			defer upstream.Close()
			target, err := url.Parse(upstream.URL + tc.root)
			if err != nil {
				t.Fatal(err)
			}
			keys := t.TempDir()
			if err := os.WriteFile(filepath.Join(keys, "MODEL_KEY"), []byte(key), 0o600); err != nil {
				t.Fatal(err)
			}
			named, err := modelproxy.ParseUpstream(fmt.Sprintf("%s=%s,auth=%s,key=MODEL_KEY", tc.name, target, tc.auth))
			if err != nil {
				t.Fatal(err)
			}
			proxy, err := modelproxy.NewWithUpstreams(&url.URL{Scheme: "http", Host: "127.0.0.1:1"},
				[]modelproxy.Upstream{named}, keys, slog.New(slog.NewTextHandler(t.Output(), nil)))
			if err != nil {
				t.Fatal(err)
			}
			front := httptest.NewServer(proxy)
			defer front.Close()

			// A home of its own, no key, and no way out but the loopback.
			home := t.TempDir()
			t.Setenv("HOME", home)
			for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", envGeminiAPIKey} {
				t.Setenv(v, "")
			}
			for _, v := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
				t.Setenv(v, "http://127.0.0.1:1")
			}
			t.Setenv("NO_PROXY", "127.0.0.1,localhost")
			t.Setenv("no_proxy", "127.0.0.1,localhost")

			h, _ := harnessOf(tc.harness)
			vars := map[string]string{EnvModelBaseURL: front.URL, EnvModelUpstream: tc.upstream}
			agent := h.Agent(Job{Role: RoleImplement, Harness: tc.harness, Model: cliModel},
				func(name string) string { return vars[name] }, "")
			switch a := agent.(type) {
			case OpenCodeAgent:
				a.Command = append([]string{filepath.Join(bin, tc.program)}, DefaultOpenCodeCommand[1:]...)
				agent = a
			case GeminiAgent:
				a.Command = append([]string{filepath.Join(bin, tc.program)}, DefaultGeminiCommand[1:]...)
				agent = a
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			answer, usage, err := agent.(UsageReporter).RunReportingUsage(ctx, t.TempDir(), "Say done.")
			paths, credentials := vendor.seen()
			t.Logf("the stand-in was asked: %q", paths)
			if err != nil || answer != cliAnswer {
				t.Errorf("answer %q, error %v; want %q", answer, err, cliAnswer)
			}
			if usage.Tokens == nil || *usage.Tokens != tc.want {
				t.Errorf("tokens %+v, want %+v", usage.Tokens, tc.want)
			}
			if !slices.Contains(paths, tc.called) {
				t.Errorf("no %s among the stand-in's calls %q", tc.called, paths)
			}
			for i, got := range credentials {
				if strings.TrimPrefix(got, "Bearer ") != key {
					t.Errorf("%s came with another key than the proxy's", paths[i])
				}
			}
			if file := fileWith(t, home, key); file != "" {
				t.Errorf("the CLI's home holds the proxy's key, in %s", file)
			}
		})
	}
}

// imageSettings are the files the agent image gives the CLIs that have no
// variable to turn their updates and usage reports off.
const imageSettings = "../../hack/agent/harnesses/etc"

// TestCLIsCallNothingButTheModel runs the real CLIs with the agent image's
// settings, on a network whose only way out notes what is called (#787): no
// usage, no metrics and no look for an update. The settings are in the CLI's home
// here, as /etc is root's.
//
//nolint:paralleltest // it sets the environment the CLI inherits
func TestCLIsCallNothingButTheModel(t *testing.T) {
	bin := os.Getenv(envHarnessCLIs)
	if bin == "" {
		t.Skipf("%s names no folder with the CLIs", envHarnessCLIs)
	}
	settings := func(t *testing.T, file string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(imageSettings, file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, tc := range []struct {
		harness string
		model   http.Handler
	}{
		{HarnessCodex, &openAIStandIn{refuse: http.StatusUpgradeRequired}},
		{HarnessGeminiCLI, &vendorStandIn{events: geminiEvents}},
		{HarnessOpenCode, &vendorStandIn{events: chatEvents}},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// As the model proxy has it: /upstreams/<name>/ is the upstream's own path.
				if parts := strings.SplitN(r.URL.Path, "/", 4); len(parts) == 4 {
					r.URL.Path = "/v1/" + strings.TrimPrefix(parts[3], "v1/")
				}
				tc.model.ServeHTTP(w, r)
			}))
			defer front.Close()
			var mu sync.Mutex
			var called []string
			out := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				called = append(called, r.Host)
				mu.Unlock()
				w.WriteHeader(http.StatusBadGateway)
			}))
			defer out.Close()

			home := t.TempDir()
			for _, v := range []string{"HOME", "CODEX_HOME", envGeminiHome} {
				t.Setenv(v, home)
			}
			for _, v := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
				envGeminiAPIKey, envCodexAPIKey, envOpenAIAPIKey} {
				t.Setenv(v, "")
			}
			for _, v := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
				t.Setenv(v, out.URL)
			}
			t.Setenv("NO_PROXY", "127.0.0.1,localhost")
			t.Setenv("no_proxy", "127.0.0.1,localhost")
			t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", "1") // the image's
			if err := os.WriteFile(filepath.Join(home, "config.toml"), settings(t, "codex/config.toml"), 0o600); err != nil {
				t.Fatal(err)
			}
			// The Gemini CLI merges the image's settings with its home's: here they are one file.
			merged := map[string]any{}
			for _, part := range [][]byte{settings(t, "gemini-cli/settings.json"), []byte(geminiKeyLogin)} {
				if err := json.Unmarshal(part, &merged); err != nil {
					t.Fatal(err)
				}
			}
			data, err := json.Marshal(merged)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(home, ".gemini"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".gemini", "settings.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}

			h, _ := harnessOf(tc.harness)
			vars := map[string]string{EnvModelBaseURL: front.URL, envGeminiHome: home}
			agent := h.Agent(Job{Role: RoleImplement, Harness: tc.harness, Model: cliModel},
				func(name string) string { return vars[name] }, "")
			switch a := agent.(type) {
			case CodexAgent:
				a.Command = append([]string{filepath.Join(bin, "codex")}, DefaultCodexCommand[1:]...)
				agent = a
			case OpenCodeAgent:
				a.Command = append([]string{filepath.Join(bin, "opencode")}, DefaultOpenCodeCommand[1:]...)
				agent = a
			case GeminiAgent:
				a.Command = append([]string{filepath.Join(bin, "gemini")}, DefaultGeminiCommand[1:]...)
				agent = a
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if answer, err := agent.Run(ctx, t.TempDir(), "Say done."); err != nil || answer == "" {
				t.Errorf("answer %q, error %v", answer, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(called) > 0 {
				t.Errorf("the CLI called %q besides the model", called)
			}
		})
	}
}

// chatEvents is an answer of OpenAI's Chat Completions API, streamed.
var chatEvents = []string{
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"some-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Done, said "},"finish_reason":null}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"some-model","choices":[{"index":0,"delta":{"content":"the stand-in."},"finish_reason":null}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"some-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"some-model","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":7,"total_tokens":107,"prompt_tokens_details":{"cached_tokens":60}}}`,
	`[DONE]`,
}

// geminiEvents is an answer of the Gemini API's streamGenerateContent. Of its
// 7 tokens of output, 2 are thoughts.
var geminiEvents = []string{
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"Done, said "}]},"index":0}],"modelVersion":"some-model"}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"the stand-in."}]},"finishReason":"STOP","index":0}],` +
		`"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":60,"candidatesTokenCount":5,"thoughtsTokenCount":2,"totalTokenCount":107},"modelVersion":"some-model"}`,
}

// vendorStandIn answers every call with events, and keeps what was asked and
// the credential in header.
type vendorStandIn struct {
	events []string
	header string

	mu                 sync.Mutex
	paths, credentials []string
}

func (s *vendorStandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	s.mu.Lock()
	s.paths, s.credentials = append(s.paths, r.URL.Path), append(s.credentials, r.Header.Get(s.header))
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range s.events {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", e)
	}
}

func (s *vendorStandIn) seen() (paths, credentials []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paths), slices.Clone(s.credentials)
}
