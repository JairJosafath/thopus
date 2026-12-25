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

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const goal = "You are the implementer.\nGoal of this task:\n" + leanGoal + " Follow it.\n" +
	"- Yours, demo, is in apps/demo/:\n"

func user(text string) message { return message{Role: "user", Content: []block{say(text)}} }
func did(b block) message      { return message{Role: "assistant", Content: []block{b}} }
func got(result string) message {
	content, _ := json.Marshal(result)
	return message{Role: "user", Content: []block{{Type: "tool_result", Content: content}}}
}

func asked(messages ...message) request {
	req := request{Messages: messages}
	req.Tools = append(req.Tools, struct {
		Name string `json:"name"`
	}{"Bash"})
	return req
}

func command(t *testing.T, b block) string {
	t.Helper()
	c, ok := b.Input["command"].(string)
	if !ok {
		t.Fatalf("got %+v, want a command", b)
	}
	return c
}

// #601: the second turn knows the codeword from the conversation alone.
func TestLean(t *testing.T) {
	t.Parallel()
	first := play(asked(user(goal)))
	said := codeword.FindStringSubmatch(command(t, first))
	if said == nil {
		t.Fatalf("the first step %+v says no codeword", first)
	}
	second := play(asked(user(goal), did(first), got("ok")))
	if c := command(t, second); !strings.Contains(c, "apps/demo/twoturns/two_turns_test.go") {
		t.Errorf("the second step runs %q", c)
	}
	end := play(asked(user(goal), did(first), got("ok"), did(second), got("")))
	if end.Type != "text" {
		t.Errorf("the first turn ends with %+v", end)
	}

	failure := `"make check" fails. Fix every failure, then run it again until it passes. Output:` + "\nsecond turn"
	reminder := user("<system-reminder>\nToday is a day.\n</system-reminder>")
	for name, tc := range map[string]struct {
		messages []message
		want     string
	}{
		"a resumed session": {[]message{user(goal), did(first), got("ok"), did(second), got(""), did(end),
			reminder, user(failure)}, said[1]},
		"a fresh session": {[]message{user(goal + "\n---\n\n" + failure)}, "UNKNOWN"},
	} {
		if c := command(t, play(asked(tc.messages...))); !strings.Contains(c, "echo "+tc.want+" >apps/demo/FIXED.md") {
			t.Errorf("%s: runs %q, want %s in FIXED.md", name, c, tc.want)
		}
	}
}

// #371: next, claim, the work, done with the commit the work showed.
func TestOutside(t *testing.T) {
	t.Parallel()
	messages := make([]message, 0, 13)
	messages = append(messages, user(outsideGoal+" List the open offers, claim Task demo-7 as session check-1, "+
		"do its work order in the clone the claim names, in folder apps/demo, commit."))
	commit := strings.Repeat("0a", 20)
	const done = "mcp__thopus__thopus_done"
	for _, want := range []string{"mcp__thopus__thopus_next", "mcp__thopus__thopus_claim", "Bash", done} {
		b := play(asked(messages...))
		if b.Name != want {
			t.Fatalf("got %+v, want %s", b, want)
		}
		if want == "Bash" && !strings.HasPrefix(command(t, b), "cd work/demo-7/apps/demo && ") {
			t.Errorf("the work is %v", b.Input)
		}
		if want == done &&
			(b.Input["commit"] != commit || b.Input["task"] != "demo-7" || b.Input["session"] != "check-1") {
			t.Errorf("done says %v", b.Input)
		}
		messages = append(messages, did(b), got(commit+"\n"), user("<system-reminder>\nA word.\n</system-reminder>"))
	}
	if b := play(asked(messages...)); b.Type != "text" {
		t.Errorf("it goes on with %+v", b)
	}
}

func TestOthers(t *testing.T) {
	t.Parallel()
	const verdict = `{"verdict": "approve", "summary": "A scripted review: fine."}`
	if b := play(asked(user(reviewer + " for demo.\n" + goal))); !strings.HasSuffix(b.Text, verdict) {
		t.Errorf("the reviewer says %+v", b)
	}
	if b := play(asked(user("Answer with the word ok."))); b.Text != "ok" {
		t.Errorf("got %+v", b)
	}
	if b := play(request{Messages: []message{user(goal)}}); b.Text != "ok" {
		t.Errorf("a call without tools, such as for a title, gets %+v", b)
	}
}

func TestWire(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(newHandler())
	defer server.Close()
	post := func(path, body string) *http.Response {
		t.Helper()
		resp, err := http.Post(server.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}
	resp := post("/v1/messages?beta=true", `{"model":"m","stream":true,"tools":[{"name":"Bash"}],`+
		`"messages":[{"role":"user","content":"`+leanGoal+`"}]}`)
	var events []string
	var input strings.Builder
	for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
		if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			events = append(events, name)
		}
		var data struct {
			Delta struct {
				Partial string `json:"partial_json"`
			} `json:"delta"`
		}
		if line, ok := strings.CutPrefix(lines.Text(), "data: "); ok && json.Unmarshal([]byte(line), &data) == nil {
			input.WriteString(data.Delta.Partial)
		}
	}
	want := "message_start content_block_start content_block_delta content_block_stop message_delta message_stop"
	if got := strings.Join(events, " "); got != want {
		t.Errorf("events %s, want %s", got, want)
	}
	if !codeword.MatchString(input.String()) {
		t.Errorf("the streamed input is %s", input.String())
	}
	var whole struct {
		Content []block `json:"content"`
		Stop    string  `json:"stop_reason"`
	}
	resp = post("/v1/messages", `{"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`)
	if err := json.NewDecoder(resp.Body).Decode(&whole); err != nil ||
		len(whole.Content) != 1 || whole.Content[0].Text != "ok" || whole.Stop != "end_turn" {
		t.Errorf("got %+v, %v", whole, err)
	}
	if resp := post("/v1/messages", "{"); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a broken body gets %d", resp.StatusCode)
	}
}
