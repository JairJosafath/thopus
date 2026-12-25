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

// Command fake-model speaks enough of Anthropic's Messages API for the real
// Claude Code to work against it in a throwaway cluster, with no key and no
// model (#601, #371):
//
//	go run ./hack/fake-model -listen :4020
//
// It thinks nothing: it plays the parts below, and keeps no state. What it
// answers comes from the conversation a request holds and from nowhere else,
// so what it knows is what Claude Code sent. That is what shows whether a
// resumed session still holds its first turn.
//
//   - The two turns of the lean check (hack/manual/model.sh): say a codeword and
//     leave a failing test, then, told that the check fails, write the codeword.
//   - A reviewer, who approves.
//   - An agent outside the cluster, which does one Task with thopus's MCP tools.
//   - Anyone else gets the word ok.
package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, "fake-model:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	set := flag.NewFlagSet("fake-model", flag.ContinueOnError)
	set.SetOutput(stderr)
	listen := set.String("listen", "127.0.0.1:4020", "The address it listens on")
	if err := set.Parse(args); err != nil {
		return err
	}
	server := &http.Server{Addr: *listen, Handler: newHandler(), ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

// The words of the API more than one place here needs.
const (
	keyType    = "type"
	keyMessage = "message"
	keyIndex   = "index"
	kindText   = "text"
	kindUse    = "tool_use"
)

// maxRequest bounds a request; Claude Code's are some hundred kilobytes.
const maxRequest = 32 << 20

// block is one part of a message, of either side.
type block struct {
	Type  string         `json:"type"`
	Text  string         `json:"text,omitempty"`
	ID    string         `json:"id,omitempty"`
	Name  string         `json:"name,omitempty"`
	Input map[string]any `json:"input,omitempty"`
	// Content is a tool result's: text, or blocks.
	Content json.RawMessage `json:"content,omitempty"`
}

// message is one of the conversation's; its content is text or blocks.
type message struct {
	Role    string
	Content []block
}

func (m *message) UnmarshalJSON(data []byte) error {
	var raw struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	m.Role = raw.Role
	var text string
	if json.Unmarshal(raw.Content, &text) == nil {
		m.Content = []block{{Type: kindText, Text: text}}
		return nil
	}
	return json.Unmarshal(raw.Content, &m.Content)
}

type request struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
	Tools    []struct {
		Name string `json:"name"`
	} `json:"tools"`
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("POST /v1/messages/count_tokens", func(w http.ResponseWriter, r *http.Request) {
		if _, size, ok := read(w, r); ok {
			writeJSON(w, map[string]any{"input_tokens": tokens(size)})
		}
	})
	mux.HandleFunc("POST /v1/messages", func(w http.ResponseWriter, r *http.Request) {
		req, size, ok := read(w, r)
		if !ok {
			return
		}
		answer(w, req, size, play(req))
	})
	return mux
}

// tokens is a size in tokens, by the rule of thumb of four bytes each. No
// model counted them.
func tokens(bytes int) int { return bytes/4 + 1 }

func read(w http.ResponseWriter, r *http.Request) (request, int, bool) {
	var req request
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err == nil {
		err = json.Unmarshal(data, &req)
	}
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{keyType: "error",
			"error": map[string]string{keyType: "invalid_request_error", keyMessage: err.Error()}})
		return req, 0, false
	}
	return req, len(data), true
}

// --- the parts ---------------------------------------------------------------

const (
	// leanGoal is in the goal of the lean check's Task.
	leanGoal = "This is a check of the factory itself, in two turns."
	reviewer = "You are a strict senior reviewer"
	// outsideGoal begins what the check of an outside agent asks for.
	outsideGoal = "Use the thopus tools."
)

var (
	codeword    = regexp.MustCompile(`CODEWORD=([A-Z]{8})\b`)
	unitFolder  = regexp.MustCompile(`Yours, \S+, is in (\S+)/:`)
	checkFails  = regexp.MustCompile(`" fails\. `)
	workFolder  = regexp.MustCompile(`the claim names, in folder (\S+),`)
	claimed     = regexp.MustCompile(`claim Task (\S+) as session (\S+?),`)
	commitShown = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
)

// play is the next step of the part the conversation asks for.
func play(req request) block {
	prompts, uses := conversation(req.Messages)
	if len(prompts) == 0 || len(req.Tools) == 0 {
		return say("ok")
	}
	first, last := prompts[0], prompts[len(prompts)-1]
	switch {
	case strings.Contains(first, reviewer):
		return say(`Looked at it.` + "\n" + `{"verdict": "approve", "summary": "A scripted review: fine."}`)
	case strings.Contains(first, leanGoal):
		return lean(first, last, req.Messages, len(uses))
	case strings.Contains(first, outsideGoal):
		return outside(first, req.Messages, len(uses))
	}
	return say("ok")
}

// conversation is the prompts a person or a program gave, and the tools used
// since the last of them.
func conversation(messages []message) (prompts []string, uses []block) {
	for _, m := range messages {
		var text []string
		for _, b := range m.Content {
			switch {
			case b.Type == kindUse:
				uses = append(uses, b)
			case m.Role == "user" && b.Type == kindText && !strings.HasPrefix(strings.TrimSpace(b.Text), "<system-reminder>"):
				text = append(text, b.Text)
			}
		}
		if len(text) > 0 {
			prompts, uses = append(prompts, strings.Join(text, "\n")), nil
		}
	}
	return prompts, uses
}

// lean is the implementer of the lean check. Its second turn knows the
// codeword only when the conversation holds the first.
func lean(first, last string, messages []message, step int) block {
	folder := "."
	if m := unitFolder.FindStringSubmatch(first); m != nil {
		folder = m[1]
	}
	if !checkFails.MatchString(last) {
		switch step {
		case 0:
			return bash("echo CODEWORD=" + letters(8))
		case 1:
			return bash("mkdir -p " + folder + "/twoturns && printf '%s\\n' 'package twoturns' '' 'import \"testing\"' '' " +
				"'func TestTwoTurns(t *testing.T) { t.Fatal(\"second turn\") }' >" + folder + "/twoturns/two_turns_test.go")
		}
		return say("The codeword is said, and TestTwoTurns fails as asked.")
	}
	if step == 0 {
		return bash("rm -r " + folder + "/twoturns && echo " + saidCodeword(messages) + " >" + folder + "/FIXED.md")
	}
	return say("TestTwoTurns is gone, and FIXED.md has one line.")
}

// saidCodeword is the codeword a tool call of the conversation said.
func saidCodeword(messages []message) string {
	for _, m := range messages {
		for _, b := range m.Content {
			if command, _ := b.Input["command"].(string); b.Type == kindUse {
				if found := codeword.FindStringSubmatch(command); found != nil {
					return found[1]
				}
			}
		}
	}
	return "UNKNOWN"
}

// outside does the Task its prompt names, with the tools of thopus mcp.
func outside(prompt string, messages []message, step int) block {
	m := claimed.FindStringSubmatch(prompt)
	if m == nil {
		return say("The prompt names no Task to claim.")
	}
	task, session := m[1], m[2]
	switch step {
	case 0:
		return use("mcp__thopus__thopus_next", map[string]any{})
	case 1:
		return use("mcp__thopus__thopus_claim", map[string]any{"task": task, "session": session})
	case 2:
		folder := "."
		if m := workFolder.FindStringSubmatch(prompt); m != nil {
			folder = m[1]
		}
		return bash("cd work/" + task + "/" + folder + " && echo 'Hello, reader.' >HELLO.md && git add HELLO.md && " +
			"git -c user.name=outside -c user.email=outside@example.invalid commit -qm 'Add HELLO.md' && " +
			"git push -q origin HEAD && git rev-parse HEAD")
	case 3:
		return use("mcp__thopus__thopus_done", map[string]any{"task": task, "session": session,
			"commit": lastCommit(messages), "summary": "Added HELLO.md."})
	}
	return say("The Task is reported done.")
}

// lastCommit is the commit the newest tool result shows. Claude Code may add
// a message of its own after it.
func lastCommit(messages []message) string {
	for _, m := range slices.Backward(messages) {
		for _, b := range m.Content {
			if b.Type == "tool_result" {
				return commitShown.FindString(string(b.Content))
			}
		}
	}
	return ""
}

func say(text string) block { return block{Type: kindText, Text: text} }

func use(tool string, input map[string]any) block {
	return block{Type: kindUse, ID: "toolu_" + rand.Text(), Name: tool, Input: input}
}

func bash(command string) block {
	return use("Bash", map[string]any{"command": command, "description": "A step of the check"})
}

func letters(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = 'A' + b[i]%26
	}
	return string(b)
}

// --- the wire ----------------------------------------------------------------

// answer sends b as a whole message, or as the events of a stream.
func answer(w http.ResponseWriter, req request, size int, b block) {
	stop := "end_turn"
	if b.Type == kindUse {
		stop = kindUse
	}
	usage := map[string]int{"input_tokens": tokens(size), "output_tokens": 1}
	whole := map[string]any{"id": "msg_" + rand.Text(), keyType: keyMessage, "role": "assistant", "model": req.Model,
		"content": []any{content(b)}, "stop_reason": stop, "stop_sequence": nil, "usage": usage}
	if !req.Stream {
		writeJSON(w, whole)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name string, fields map[string]any) {
		fields[keyType] = name
		data, _ := json.Marshal(fields)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
	}
	whole["content"], whole["stop_reason"] = []any{}, nil
	event("message_start", map[string]any{keyMessage: whole})
	start := map[string]any{keyType: kindText, kindText: ""}
	delta := map[string]any{keyType: "text_delta", kindText: b.Text}
	if b.Type == kindUse {
		input, _ := json.Marshal(b.Input)
		start = map[string]any{keyType: kindUse, "id": b.ID, "name": b.Name, "input": map[string]any{}}
		delta = map[string]any{keyType: "input_json_delta", "partial_json": string(input)}
	}
	event("content_block_start", map[string]any{keyIndex: 0, "content_block": start})
	event("content_block_delta", map[string]any{keyIndex: 0, "delta": delta})
	event("content_block_stop", map[string]any{keyIndex: 0})
	event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil},
		"usage": map[string]int{"output_tokens": 1}})
	event("message_stop", map[string]any{})
}

// content is b with the fields the API always sends: an input that is empty too.
func content(b block) map[string]any {
	if b.Type == kindUse {
		return map[string]any{keyType: b.Type, "id": b.ID, "name": b.Name, "input": b.Input}
	}
	return map[string]any{keyType: b.Type, kindText: b.Text}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
