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

// Package realmodel runs thopus-agent, the program of an agent's sandbox, with
// the real, pinned Claude Code on a real model that a local Ollama serves
// (#601): make test-real-model. No key, no person and no
// cluster. What it judges a run by is tested here without a model, in make
// test.
package realmodel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// turn is one thing a request to the model holds of the conversation: words,
// a tool call or a tool's result.
type turn struct{ role, kind, text string }

// messages is the part of a Messages API request the judge reads.
type messages struct {
	Model    string          `json:"model"`
	System   json.RawMessage `json:"system"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
}

const (
	kindText = "text"
	roleUser = "user"
)

// turns lists the conversation a request holds. What Claude Code adds around
// it is left out: its reminders, its system messages, and the model's
// thinking, none of which is what the agent was told, said or did.
func (m messages) turns() ([]turn, error) {
	var out []turn
	for _, msg := range m.Messages {
		if msg.Role == "system" {
			continue
		}
		var words string
		if json.Unmarshal(msg.Content, &words) == nil {
			out = appendWords(out, msg.Role, words)
			continue
		}
		var blocks []struct {
			Type    string          `json:"type"`
			Text    string          `json:"text"`
			Name    string          `json:"name"`
			Input   json.RawMessage `json:"input"`
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(msg.Content, &blocks); err != nil {
			return nil, fmt.Errorf("a message of %s: %w", msg.Role, err)
		}
		for _, b := range blocks {
			switch b.Type {
			case kindText:
				out = appendWords(out, msg.Role, b.Text)
			case "tool_use":
				out = append(out, turn{msg.Role, b.Type, b.Name + " " + canonical(b.Input)})
			case "tool_result":
				out = append(out, turn{msg.Role, b.Type, canonical(b.Content)})
			}
		}
	}
	return out, nil
}

func appendWords(out []turn, role, words string) []turn {
	words = strings.TrimSpace(words)
	if words == "" || strings.HasPrefix(words, "<system-reminder>") {
		return out
	}
	return append(out, turn{role, kindText, words})
}

// canonical is raw with its keys in order and without the cache marks, which
// move from request to request.
func canonical(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	data, _ := json.Marshal(withoutCacheMarks(v))
	return string(data)
}

func withoutCacheMarks(v any) any {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "cache_control")
		for k := range v {
			v[k] = withoutCacheMarks(v[k])
		}
	case []any:
		for i := range v {
			v[i] = withoutCacheMarks(v[i])
		}
	}
	return v
}

// keepsContext says what is wrong when resumed, a later session's first
// request, isn't the earlier session going on: every turn of that session's
// last request in its order, then its answer, then prompt, the new one,
// and nothing else.
func keepsContext(earlier []turn, answer string, resumed []turn, prompt string) error {
	want := append(slices.Clone(earlier), turn{"assistant", kindText, strings.TrimSpace(answer)},
		turn{roleUser, kindText, strings.TrimSpace(prompt)})
	for i, w := range want {
		if i >= len(resumed) {
			return fmt.Errorf("it holds %d turns of %d: turn %d is missing, %s %s %.200q", len(resumed), len(want),
				i+1, w.role, w.kind, w.text)
		}
		if resumed[i] != w {
			return fmt.Errorf("turn %d of %d is %s %s %.200q, want %s %s %.200q", i+1, len(want),
				resumed[i].role, resumed[i].kind, resumed[i].text, w.role, w.kind, w.text)
		}
	}
	if len(resumed) > len(want) {
		return fmt.Errorf("it holds %d turns, want %d", len(resumed), len(want))
	}
	return nil
}

// initLine is what the judge reads of stream-json's system/init line.
type initLine struct {
	Type       string   `json:"type"`
	Subtype    string   `json:"subtype"`
	SessionID  string   `json:"session_id"`
	Tools      []string `json:"tools"`
	MCPServers []struct {
		Name string `json:"name"`
	} `json:"mcp_servers"`
	Version string   `json:"claude_code_version"`
	Agents  []string `json:"agents"`
	Skills  []string `json:"skills"`
}

// laterStarts is how the prompt of each session after the first must start,
// from what the sessions answered. An agent that says it is blocked by a check
// that fails on main too is sent back for that once. Every session after that
// is told of the failed check, whatever the one before it answered.
func laterStarts(answers []string, check string, redOnMain bool) []string {
	fix := fmt.Sprintf("%q fails. Fix every failure", check)
	if redOnMain {
		fix = fmt.Sprintf("%q fails. It fails on main in this workspace too, before your change:", check)
	}
	var out []string
	for i := 1; i < len(answers); i++ {
		start := fix
		if i == 1 && redOnMain && model.BlockedNote(answers[0]) != "" {
			start = fmt.Sprintf("You stopped with a %q line. %q fails on main in this workspace too, before any change:",
				model.BlockedPrefix, check)
		}
		out = append(out, start)
	}
	return out
}

// stream is what one session printed.
type stream struct {
	init initLine
	// firstTurn is the prompt's size as the first turn reports it.
	firstTurn int64
	answer    string
	ids       []string
}

// readStream reads a session's stream-json.
func readStream(data []byte) (stream, error) {
	var s stream
	for raw := range bytes.SplitSeq(data, []byte("\n")) {
		var line struct {
			initLine
			Parent  string `json:"parent_tool_use_id"`
			Result  string `json:"result"`
			Message struct {
				Usage struct {
					Input      int64 `json:"input_tokens"`
					CacheRead  int64 `json:"cache_read_input_tokens"`
					CacheWrite int64 `json:"cache_creation_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &line) != nil {
			continue
		}
		if line.SessionID != "" && !slices.Contains(s.ids, line.SessionID) {
			s.ids = append(s.ids, line.SessionID)
		}
		switch line.Type {
		case "system":
			if line.Subtype == "init" && s.init.Type == "" {
				s.init = line.initLine
			}
		case "assistant":
			if u := line.Message.Usage; s.firstTurn == 0 && line.Parent == "" {
				s.firstTurn = u.Input + u.CacheRead + u.CacheWrite
			}
		case "result":
			s.answer = line.Result
		}
	}
	if s.init.Type == "" {
		return s, fmt.Errorf("no init line in %d bytes of output", len(data))
	}
	return s, nil
}

// request makes a request of role and content pairs.
func request(t *testing.T, pairs ...any) []turn {
	t.Helper()
	var list []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		list = append(list, map[string]any{"role": pairs[i], "content": pairs[i+1]})
	}
	data, err := json.Marshal(map[string]any{"messages": list})
	if err != nil {
		t.Fatal(err)
	}
	var m messages
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	got, err := m.turns()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The gate of #601's second check fails for what a session that lost its
// context would send, and passes for one that kept it.
func TestKeepsContext601(t *testing.T) {
	t.Parallel()
	block := func(kv ...any) map[string]any {
		b := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			b[kv[i].(string)] = kv[i+1]
		}
		return b
	}
	mark := map[string]string{"type": "ephemeral"}
	reminder := block("type", kindText, "text", "<system-reminder>\ngit status\n</system-reminder>")
	issue := block("type", kindText, "text", "Build the issue.\n")
	call := block("type", "tool_use", "id", "a", "name", "Read", "input", block("file_path", "README.md"))
	read := block("type", "tool_result", "tool_use_id", "a", "content", "hi")
	readMarked := block("type", "tool_result", "tool_use_id", "a", "content", "hi", "cache_control", mark)
	thought := block("type", "thinking", "thinking", "hm")
	earlier := request(t, roleUser, []any{reminder, issue}, "system", "# Environment",
		"assistant", []any{thought, call}, roleUser, []any{readMarked})
	const answer, fix = "Done.", "The check fails."
	tests := []struct {
		name    string
		resumed []turn
		want    string
	}{
		{"it goes on", request(t, roleUser, []any{issue}, "assistant", []any{call}, roleUser, []any{read},
			"assistant", answer, roleUser, []any{reminder, block("type", kindText, "text", fix, "cache_control", mark)}), ""},
		{"a fresh session with the failure alone", request(t, roleUser, fix), "turn 1 of 5"},
		{"a fresh session with the round's prompt", request(t, roleUser, "Build the issue.\n\n---\n\n"+fix), "turn 1 of 5"},
		{"the work is gone, the issue is there", request(t, roleUser, []any{issue}, "assistant", answer, roleUser, fix),
			"turn 2 of 5"},
		{"its answer is gone", request(t, roleUser, []any{issue}, "assistant", []any{call}, roleUser, []any{read, fix2(fix)}),
			"turn 4 of 5"},
		{"told more than the failure", request(t, roleUser, []any{issue}, "assistant", []any{call}, roleUser, []any{read},
			"assistant", answer, roleUser, fix, roleUser, "Build the issue."), "6 turns, want 5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := keepsContext(earlier, answer, tt.resumed, fix)
			if got := fmt.Sprint(err); (err == nil) != (tt.want == "") || !strings.Contains(got, tt.want) && err != nil {
				t.Errorf("keepsContext() = %v, want %q", err, tt.want)
			}
		})
	}
}

func fix2(words string) map[string]any { return map[string]any{"type": kindText, "text": words} }

func TestReadStream601(t *testing.T) {
	t.Parallel()
	s, err := readStream([]byte(`{"type":"system","subtype":"init","session_id":"s","tools":["Read"],` +
		`"mcp_servers":[{"name":"m"}],"claude_code_version":"1"}
{"type":"assistant","parent_tool_use_id":"x","session_id":"s","message":{"usage":{"input_tokens":9}}}
{"type":"assistant","session_id":"s","message":{"usage":{"input_tokens":2,"cache_read_input_tokens":3}}}
{"type":"assistant","session_id":"s","message":{"usage":{"input_tokens":70}}}
{"type":"result","session_id":"s","result":"Done."}
`))
	if err != nil || s.firstTurn != 5 || s.answer != "Done." || !slices.Equal(s.ids, []string{"s"}) ||
		!slices.Equal(s.init.Tools, []string{"Read"}) || len(s.init.MCPServers) != 1 || s.init.Version != "1" {
		t.Errorf("readStream() = %+v, %v", s, err)
	}
	if _, err := readStream([]byte("No conversation found\n")); err == nil {
		t.Error("readStream() takes an output with no init line")
	}
}

// A small model that was sent back for its blocked note may answer without
// one, and the runner then runs the check: a run on #851 had these answers,
// the longer ones as far as its log gives them.
func TestLaterStarts601(t *testing.T) {
	t.Parallel()
	const (
		blocked  = "Blocked: the issue waits on issue #3, which is not merged."
		sentBack = `You stopped with a "Blocked:" line. ` +
			`"check-prices" fails on main in this workspace too, before any change:`
		redToo = `"check-prices" fails. It fails on main in this workspace too, before your change:`
		broken = `"check-prices" fails. Fix every failure`
	)
	for _, tc := range []struct {
		name      string
		answers   []string
		redOnMain bool
		want      []string
	}{
		{name: "sent back once, then the check", redOnMain: true, answers: []string{
			blocked,
			"**Summary:**\n\nThe issue is **blocked**: `check-prices` cannot be run because the repository contains no " +
				"actual code or scripts - only placeholder files (AGENTS.md, README.md) and configuration metadata. Issue #3 is " +
				"not merged, but there's nothing to merge anyway since this is an empty sandbox setup.",
			"**Summary:**\n\nThe issue is **blocked**: There's no code or check-prices script in this repository to run. " +
				"The CI check fails with \"download: 404 Not Found\" because it tries to download from an external service " +
				"that isn't accessible in this sandbox environment. Issue #3 is not merged, but there's not",
			"",
		}, want: []string{sentBack, redToo, redToo}},
		{name: "a fix session that says it is blocked is not sent back for it", redOnMain: true,
			answers: []string{blocked, "Done.", blocked, "Done."}, want: []string{sentBack, redToo, redToo}},
		{name: "not blocked, and main fails too", redOnMain: true, answers: []string{"Done.", "Done."},
			want: []string{redToo}},
		{name: "the change breaks the check", answers: []string{"Done.", blocked, "Done."}, want: []string{broken, broken}},
		{name: "one session", answers: []string{blocked}, redOnMain: true},
	} {
		if got := laterStarts(tc.answers, "check-prices", tc.redOnMain); !slices.Equal(got, tc.want) {
			t.Errorf("%s: later sessions start with\n%q, want\n%q", tc.name, got, tc.want)
		}
	}
}
