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
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // the WebSocket handshake's own hash (RFC 6455)
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelproxy"
)

// envCodexCLI is the path of the real Codex CLI. The Codex CLI workflow
// sets it to the version the agent image pins; the test runs only with it.
const envCodexCLI = "THOPUS_TEST_CODEX_CLI"

// TestCodexCLIThroughTheModelProxy runs what the harness builds, on the real
// Codex CLI, through the real model proxy, to a stand-in for OpenAI's
// Responses API (#789): every call arrives at the stand-in with the proxy's
// key and never the placeholder, over a WebSocket or, when the upstream has
// none, over plain HTTP, and the run reports its answer and its tokens. A
// Codex version that takes its address another way fails here.
//
//nolint:paralleltest // it sets the environment the CLI inherits
func TestCodexCLIThroughTheModelProxy(t *testing.T) {
	cli := os.Getenv(envCodexCLI)
	if cli == "" {
		t.Skipf("%s names no Codex CLI (docs/dev/testenv.md)", envCodexCLI)
	}
	for _, tc := range []struct {
		name     string
		upstream string // THOPUS_MODEL_UPSTREAM
		refuse   int    // what the stand-in answers a WebSocket; 0: it takes one
		cut      bool   // the stand-in cuts its first WebSocket in the turn
	}{
		{"the shared key, over a WebSocket", "", 0, false},
		{"a WebSocket cut in its turn", "", 0, true},
		{"an upstream that asks for plain HTTP", "", http.StatusUpgradeRequired, false},
		{"the Agent's own upstream, which knows no WebSocket", "local", http.StatusMethodNotAllowed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := rand.Text()
			openAI := &openAIStandIn{refuse: tc.refuse}
			openAI.cut.Store(tc.cut)
			upstream := httptest.NewServer(openAI)
			defer upstream.Close()

			keys := t.TempDir()
			if err := os.WriteFile(filepath.Join(keys, "MODEL_KEY"), []byte(key), 0o600); err != nil {
				t.Fatal(err)
			}
			target, err := url.Parse(upstream.URL + "/v1")
			if err != nil {
				t.Fatal(err)
			}
			nowhere := &url.URL{Scheme: "http", Host: "127.0.0.1:1"}
			proxy, err := modelproxy.NewWithUpstreams(nowhere, []modelproxy.Upstream{
				{Name: cmp.Or(tc.upstream, codexUpstream), URL: target, Auth: modelproxy.AuthBearer, Key: "MODEL_KEY"},
			}, keys, slog.New(slog.NewTextHandler(t.Output(), nil)))
			if err != nil {
				t.Fatal(err)
			}
			front := httptest.NewServer(proxy)
			defer front.Close()

			// A home of its own, no key, and no way out but the loopback: a CLI
			// that calls OpenAI itself fails instead of reaching it.
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("CODEX_HOME", home)
			t.Setenv(envCodexAPIKey, "")
			t.Setenv(envOpenAIAPIKey, "")
			for _, v := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
				t.Setenv(v, "http://127.0.0.1:1")
			}
			t.Setenv("NO_PROXY", "127.0.0.1")
			t.Setenv("no_proxy", "127.0.0.1")

			vars := map[string]string{EnvModelBaseURL: front.URL, EnvModelUpstream: tc.upstream}
			agent, ok := codex.Agent(Job{Role: RoleImplement, Harness: HarnessCodex, Model: "gpt-5.1-codex"},
				func(name string) string { return vars[name] }, "").(CodexAgent)
			if !ok {
				t.Fatal("the codex harness's agent is no CodexAgent")
			}
			agent.Command = append([]string{cli}, DefaultCodexCommand[1:]...)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			answer, usage, err := agent.RunReportingUsage(ctx, t.TempDir(), "Say done.")
			calls := openAI.seen()
			t.Logf("the stand-in was called: %q", calls)
			if err != nil || answer != standInAnswer {
				t.Errorf("answer %q, error %v; want %q", answer, err, standInAnswer)
			}
			want := model.TokenUsage{Input: 40, CacheRead: 60, Output: 7, LargestSession: 100}
			if usage.Tokens == nil || *usage.Tokens != want {
				t.Errorf("tokens %+v, want %+v", usage.Tokens, want)
			}
			answered := "POST /v1/responses"
			if tc.refuse == 0 {
				answered = "WebSocket /v1/responses"
			}
			if !slices.ContainsFunc(calls, func(c standInCall) bool { return c.what == answered }) {
				t.Errorf("no %s among the stand-in's calls %q", answered, calls)
			}
			for _, c := range calls {
				if c.authorization != "Bearer "+key {
					t.Errorf("%s came with another key than the proxy's", c.what)
				}
			}
			if file := fileWith(t, home, key); file != "" {
				t.Errorf("the CLI's home holds the proxy's key, in %s", file)
			}
		})
	}
}

// fileWith returns a file under dir that holds s, or "".
func fileWith(t *testing.T, dir, s string) (found string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // the test's own folder
		if strings.Contains(string(data), s) {
			found = path
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

const standInAnswer = "Done, said the stand-in."

// standInEvents is a turn of OpenAI's Responses API: one message, its tokens.
var standInEvents = []string{
	`{"type":"response.created","response":{"id":"resp_1"}}`,
	`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant",` +
		`"content":[{"type":"output_text","text":"` + standInAnswer + `"}]}}`,
	`{"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":100,` +
		`"input_tokens_details":{"cached_tokens":60},"output_tokens":7,` +
		`"output_tokens_details":{"reasoning_tokens":0},"total_tokens":107}}}`,
}

// standInCall is one request the stand-in got.
type standInCall struct{ what, authorization string }

func (c standInCall) String() string { return c.what }

// openAIStandIn stands in for OpenAI's Responses API, over server-sent
// events and over a WebSocket, unless it answers those with refuse.
type openAIStandIn struct {
	refuse int
	cut    atomic.Bool // whether to cut the next WebSocket in its turn

	mu    sync.Mutex
	calls []standInCall
}

func (s *openAIStandIn) seen() []standInCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func (s *openAIStandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upgrade := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
	what := r.Method
	if upgrade {
		what = "WebSocket"
	}
	s.mu.Lock()
	s.calls = append(s.calls, standInCall{what + " " + r.URL.Path, r.Header.Get("Authorization")})
	s.mu.Unlock()
	switch {
	case r.URL.Path != "/v1/responses":
		http.NotFound(w, r)
	case upgrade && s.refuse == 0:
		s.serveWebSocket(w, r)
	case r.Method == http.MethodPost:
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range standInEvents {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", event)
		}
	default:
		http.Error(w, "no WebSocket here", s.refuse)
	}
}

// serveWebSocket answers each response.create on a WebSocket with a turn.
func (s *openAIStandIn) serveWebSocket(w http.ResponseWriter, r *http.Request) {
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // RFC 6455
	w.Header().Set("Upgrade", "websocket")
	w.Header().Set("Connection", "Upgrade")
	w.Header().Set("Sec-WebSocket-Accept", base64.StdEncoding.EncodeToString(sum[:]))
	w.WriteHeader(http.StatusSwitchingProtocols)
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	for {
		message, err := readMessage(rw.Reader)
		if err != nil {
			return
		}
		var request struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(message, &request) != nil || request.Type != "response.create" {
			continue
		}
		for _, event := range standInEvents {
			if writeText(conn, event) != nil || s.cut.CompareAndSwap(true, false) {
				return
			}
		}
	}
}

// readMessage reads a client's next text message. It ends at a close frame.
func readMessage(r *bufio.Reader) ([]byte, error) {
	var message []byte
	for {
		var head [2]byte
		if _, err := io.ReadFull(r, head[:]); err != nil {
			return nil, err
		}
		size := uint64(head[1] & 0x7f)
		switch size {
		case 126:
			var n uint16
			if err := binary.Read(r, binary.BigEndian, &n); err != nil {
				return nil, err
			}
			size = uint64(n)
		case 127:
			if err := binary.Read(r, binary.BigEndian, &size); err != nil {
				return nil, err
			}
		}
		var mask [4]byte
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return nil, err
		}
		payload, err := io.ReadAll(io.LimitReader(r, int64(size))) //nolint:gosec // the CLI's own frames
		if err != nil {
			return nil, err
		}
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
		switch head[0] & 0x0f {
		case 0x0, 0x1: // a text message, or more of it
			if message = append(message, payload...); head[0]&0x80 != 0 {
				return message, nil
			}
		case 0x8:
			return nil, io.EOF
		}
	}
}

// writeText writes s as one text frame, unmasked, as a server does.
func writeText(w io.Writer, s string) error {
	frame := binary.BigEndian.AppendUint16([]byte{0x81, 126}, uint16(len(s))) //nolint:gosec // an event of under 64 KiB
	_, err := w.Write(append(frame, s...))
	return err
}
