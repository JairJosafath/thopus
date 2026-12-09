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
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// contextFixture is a stream-json run with an init line that names its
// tools, MCP servers and version, and a subagent with an init line and a
// turn of its own (docs/plans/done/harness-choice.md, step 1, #549).
const contextFixture = "testdata/claude-context.jsonl"

func TestClaudeAgentReportsTheContext(t *testing.T) {
	t.Parallel()
	withContext, err := filepath.Abs(contextFixture)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := filepath.Abs(streamFixture)
	if err != nil {
		t.Fatal(err)
	}
	printing := func(output string) []string {
		return []string{"sh", "-c", "cat >/dev/null; printf '%s' '" + output + "'"}
	}
	catting := func(path string) []string { return []string{"sh", "-c", "cat >/dev/null; cat " + path} }
	const prompt = "do it"
	tests := []struct {
		name    string
		command []string
		want    *model.RunContext
	}{
		{"the first turn, the init line's tools, MCP servers and version; the subagent's ignored", catting(withContext),
			&model.RunContext{FirstTurnTokens: 21003, PromptBytes: 5, Tools: 12, MCPServers: 2, HarnessVersion: "2.1.333"}},
		{"a recorded run, its init line without tools: the first turn alone", catting(recorded),
			&model.RunContext{FirstTurnTokens: 33829, PromptBytes: 5}},
		{"a subagent's turn before the main session's: the main session's",
			printing(`{"type":"assistant","message":{"id":"a","usage":{"input_tokens":900}},"parent_tool_use_id":"toolu_1"}` + "\n" +
				`{"type":"assistant","message":{"id":"b","usage":{"input_tokens":2,"cache_read_input_tokens":100}},"parent_tool_use_id":null}` + "\n" +
				`{"type":"result","result":"done"}`),
			&model.RunContext{FirstTurnTokens: 102, PromptBytes: 5}},
		{"a stream without an init line: the first turn",
			printing(`{"type":"assistant","message":{"id":"a","usage":{"input_tokens":7,"cache_creation_input_tokens":20}}}` + "\n" +
				`{"type":"result","result":"done"}`),
			&model.RunContext{FirstTurnTokens: 27, PromptBytes: 5}},
		{"an init line and no turn: what it offered",
			printing(`{"type":"system","subtype":"init","tools":["Read","Grep"],"claude_code_version":"2.1.333"}`),
			&model.RunContext{PromptBytes: 5, Tools: 2, HarnessVersion: "2.1.333"}},
		{"one JSON object: none", printing(`{"result": "done", "usage": {"input_tokens": 3}}`), nil},
		{"plain text: none", printing(`done`), nil},
		{"nothing said: none", printing(``), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, usage, _ := ClaudeAgent{Command: tt.command}.RunReportingUsage(context.Background(), t.TempDir(), prompt)
			if !reflect.DeepEqual(usage.Context, tt.want) {
				t.Errorf("context = %+v, want %+v", usage.Context, tt.want)
			}
		})
	}
}

func TestClaudeAgentReportsNoContextForAResumedSession(t *testing.T) {
	t.Parallel()
	fixture, err := filepath.Abs(contextFixture)
	if err != nil {
		t.Fatal(err)
	}
	agent := ClaudeAgent{Command: []string{"sh", "-c", "cat >/dev/null; cat " + fixture}}
	s := agent.runSession(context.Background(), t.TempDir(), "go on", nil, "6f939513-2952-4af8-a5ff-eabf1241d017")
	if s.err != nil || s.usage.Context != nil {
		t.Errorf("a resumed session = %+v, %v; want no context: its first turn holds the session it goes on with",
			s.usage.Context, s.err)
	}
}

// contextAgent approves, and says the next of contexts was what each call's
// first session held.
type contextAgent struct {
	contexts []*model.RunContext
	calls    *int
}

func (a contextAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	answer, _, err := a.RunReportingUsage(ctx, dir, prompt)
	return answer, err
}

func (a contextAgent) RunReportingUsage(context.Context, string, string) (string, Usage, error) {
	usage := Usage{Context: a.contexts[*a.calls]}
	*a.calls++
	return `{"verdict": "approve", "summary": "fine"}`, usage, nil
}

func TestUsageMeterKeepsTheFirstCallsContext(t *testing.T) {
	t.Parallel()
	first := &model.RunContext{FirstTurnTokens: 20000, PromptBytes: 4000}
	tests := []struct {
		name     string
		contexts []*model.RunContext
		want     *model.RunContext
	}{
		{"the first call's, not a later fix session's", []*model.RunContext{first, {FirstTurnTokens: 30000}}, first},
		{"none when the first call said none", []*model.RunContext{nil, {FirstTurnTokens: 30000}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			meter := &usageMeter{agent: contextAgent{contexts: tt.contexts, calls: &calls}}
			for range tt.contexts {
				if _, err := meter.Run(context.Background(), t.TempDir(), "do it"); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(meter.context, tt.want) {
				t.Errorf("context = %+v, want %+v", meter.context, tt.want)
			}
		})
	}
}

func TestRunReportsTheStandInsContext(t *testing.T) {
	t.Parallel()
	url := bareRepo(t, map[string]string{"README.md": "hi\n"})
	ctx := context.Background()
	Run(ctx, testJob(t, url, RoleImplement, 1), FakeAgent{Role: RoleImplement, Round: 1}, t.TempDir())

	reviewed := Run(ctx, testJob(t, url, RoleReview, 1), FakeAgent{Role: RoleReview, Round: 1}, t.TempDir())
	c := reviewed.Context
	if c == nil || c.PromptBytes == 0 || c.FirstTurnTokens != StandInOverheadTokens+c.PromptBytes/4 ||
		c.Tools != StandInTools || c.HarnessVersion != StandInVersion {
		t.Fatalf("the stand-in's run = %+v, want its scripted context", c)
	}
	if reviewed.CostMilliUSD != nil || reviewed.Tokens != nil {
		t.Errorf("the stand-in's run cost %v and used %+v, want neither reported", reviewed.CostMilliUSD, reviewed.Tokens)
	}
	var decoded Result
	if err := json.Unmarshal(reviewed.Encode(), &decoded); err != nil || !reflect.DeepEqual(decoded.Context, c) {
		t.Errorf("decoded = %+v, %v; want the context kept", decoded.Context, err)
	}

	calls := 0
	silent := Run(ctx, testJob(t, url, RoleReview, 1), usageAgent{milliUSD: 1, calls: &calls}, t.TempDir())
	if silent.Context != nil {
		t.Errorf("a run whose agent said nothing of its context = %+v, want none, not zeros", silent.Context)
	}
	if data := silent.Encode(); json.Valid(data) && containsKey(t, data, "context") {
		t.Errorf("its result %s has a context, want none", data)
	}
}

func containsKey(t *testing.T, data []byte, key string) bool {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	_, ok := fields[key]
	return ok
}
