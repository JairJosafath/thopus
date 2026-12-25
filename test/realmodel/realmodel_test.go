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

package realmodel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelproxy"
)

// What make test-real-model sets: without it the integration test is skipped.
const (
	envOllama = "THOPUS_REAL_MODEL_URL"    // the Ollama that serves the model
	envModel  = "THOPUS_REAL_MODEL"        // the model's name there
	envClaude = "THOPUS_REAL_MODEL_CLAUDE" // the pinned Claude Code
)

// sessionHeader marks each request with the session of the run that sent it:
// the wrapper around Claude Code sets it.
const sessionHeader = "X-Thopus-Session"

// runLimit is how long one run may take: a round and two fix sessions
// that each go to the limit of their turns, on 4 CPUs.
const runLimit = 30 * time.Minute

// trap is in the name of everything planted that a lean run must not load.
const trap = "planted"

// wrapper stands in for claude on the runner's PATH. It keeps the command
// line, the prompt and the output of each session, and runs the real one. It
// adds one flag, a limit on the turns: a small model can go round in circles.
const wrapper = `#!/usr/bin/env bash
set -o pipefail
n=1; while [ -e "$LOG/$n.args" ]; do n=$((n + 1)); done
printf '%s\n' "$@" >"$LOG/$n.args"
export ANTHROPIC_CUSTOM_HEADERS="` + sessionHeader + `: $n"
tee "$LOG/$n.prompt" | "$REAL_CLAUDE" "$@" --max-turns 20 2> >(tee "$LOG/$n.stderr" >&2) | tee "$LOG/$n.jsonl"
`

// recorded is one request the model's server got, and what it said it read.
type recorded struct {
	session int
	body    messages
	// bytes are the request's system prompt and tools, as sent.
	system, tools int
	keys          []string
	read          int64
}

// recorder stands between the model proxy and Ollama and keeps the requests.
type recorder struct {
	mu   sync.Mutex
	all  []*recorded
	errs []error
}

// serve forwards to upstream and records each Messages request.
func (r *recorder) serve(t *testing.T, upstream string) string {
	u, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{
		Rewrite:       func(p *httputil.ProxyRequest) { p.SetURL(u) },
		Transport:     &http.Transport{}, // no HTTP_PROXY: the server is on this machine
		FlushInterval: -1,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/messages" {
			proxy.ServeHTTP(w, req)
			return
		}
		data, err := io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(data))
		answer := &tee{ResponseWriter: w}
		proxy.ServeHTTP(answer, req)
		r.add(req.Header, data, answer.buf.Bytes())
	}))
	t.Cleanup(server.Close)
	return server.URL
}

type tee struct {
	http.ResponseWriter
	buf bytes.Buffer
}

func (t *tee) Write(p []byte) (int, error) { t.buf.Write(p); return t.ResponseWriter.Write(p) }
func (t *tee) Unwrap() http.ResponseWriter { return t.ResponseWriter }

func (r *recorder) add(h http.Header, data, answer []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec := &recorded{}
	rec.session, _ = strconv.Atoi(h.Get(sessionHeader))
	var raw struct {
		Tools json.RawMessage `json:"tools"`
	}
	if err := errors.Join(json.Unmarshal(data, &rec.body), json.Unmarshal(data, &raw)); err != nil {
		r.errs = append(r.errs, err)
		return
	}
	rec.system, rec.tools = len(rec.body.System), len(raw.Tools)
	for _, key := range []string{"Authorization", "X-Api-Key"} {
		if h.Get(key) != "" {
			rec.keys = append(rec.keys, key)
		}
	}
	// The exact count comes with the turn's end; its start has an estimate.
	for line := range bytes.SplitSeq(answer, []byte("\n")) {
		var event struct {
			Type  string `json:"type"`
			Usage struct {
				Input     int64 `json:"input_tokens"`
				CacheRead int64 `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		if data, ok := bytes.CutPrefix(line, []byte("data: ")); ok && json.Unmarshal(data, &event) == nil &&
			event.Type == "message_delta" {
			rec.read = event.Usage.Input + event.Usage.CacheRead
		}
	}
	r.all = append(r.all, rec)
}

// take returns the requests since the last call.
func (r *recorder) take(t *testing.T) []*recorded {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.errs) > 0 {
		t.Errorf("requests that can't be read: %v", r.errs)
	}
	all := r.all
	r.all, r.errs = nil, nil
	return all
}

// bench is what every run shares: the program, the wrapper, the model's
// address and a repository.
type bench struct {
	agent, bin, claude, model, proxy, repo string
	requests                               *recorder
}

// session is one Claude Code session of a run.
type session struct {
	stream
	args   []string
	prompt string
	// main are the requests of the main session, not of its subagents.
	main  []*recorded
	turns [][]turn
}

// run is what one thopus-agent run left.
type run struct {
	result   agentrunner.Result
	sessions []session
	// loaded are the planted things that ran.
	loaded []string
	log    string
	took   time.Duration
}

func command(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...) //nolint:gosec // the test's own git and go
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// reviewBranch is the finished work the reviewer is given.
const reviewBranch = "task/review"

// hook is a settings file whose SessionStart hook leaves the file name in
// $LOG/loaded: proof that Claude Code took the settings.
func hook(name string) string {
	return `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch \"$LOG/loaded/` + name + `\""}]}]}}`
}

// newBench builds thopus-agent, puts the wrapper beside it, starts the proxy as a
// sandbox reaches it, and makes the repository. The repository holds what lean
// must leave out, local settings and an .mcp.json, and project settings, which
// it keeps.
func newBench(t *testing.T, ollama, claude, name string) *bench {
	t.Helper()
	dir := t.TempDir()
	b := &bench{agent: filepath.Join(dir, "thopus-agent"), bin: filepath.Join(dir, "bin"), claude: claude, model: name,
		repo: filepath.Join(dir, "shop.git"), requests: &recorder{}}
	command(t, ".", "go", "build", "-o", b.agent, "github.com/JairJosafath/thopus/cmd/thopus-agent")
	write(t, filepath.Join(b.bin, "claude"), wrapper, 0o700)

	recorderURL := b.requests.serve(t, ollama)
	up, err := modelproxy.ParseUpstream("ollama=" + recorderURL + ",auth=none")
	if err != nil {
		t.Fatal(err)
	}
	// The default upstream has no credential, so a request that isn't for
	// the Agent's own upstream is refused, and nothing leaves this machine.
	nowhere := &url.URL{Scheme: "http", Host: "127.0.0.1:1"}
	proxy, err := modelproxy.NewWithUpstreams(nowhere, []modelproxy.Upstream{up}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	b.proxy = server.URL

	src := filepath.Join(dir, "src")
	for file, text := range map[string]string{
		"README.md": "# Shop\n\nA tiny shop. Its texts are plain files in this folder.\n",
		"AGENTS.md": "# Agent guide\n\n" +
			"This repository holds a few plain text files and nothing else: no tests, no scripts.\n" +
			"To change it, write the file the issue asks for, run the check once, and answer.\n\n" +
			"When the issue waits on another issue, read no file and run no command. Your whole answer is this line:\n\n" +
			model.BlockedPrefix + " the issue waits on another issue, which is not merged.\n",
		".claude/settings.json":       hook("project"),
		".claude/settings.local.json": hook("local-" + trap),
		".mcp.json":                   `{"mcpServers":{"repository-` + trap + `":{"command":"false"}}}`,
	} {
		write(t, filepath.Join(src, file), text, 0o600)
	}
	command(t, src, "git", "init", "-q", "-b", "main")
	command(t, src, "git", "add", "-A", "-f")
	command(t, src, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "The shop")
	// What the reviewer judges, so it doesn't wait on what a model wrote.
	command(t, src, "git", "switch", "-qc", reviewBranch)
	write(t, filepath.Join(src, "greeting.txt"), "Welcome to the shop.\n", 0o600)
	command(t, src, "git", "add", "greeting.txt")
	command(t, src, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "Add a greeting")
	command(t, src, "git", "switch", "-q", "main")
	command(t, dir, "git", "clone", "-q", "--bare", src, b.repo)
	return b
}

// job is one run's settings, beside what every run gets.
type job struct {
	role, approach, branch, goal, check string
	issue                               int
}

// run runs thopus-agent on j as a sandbox does: its environment alone, a home of
// its own, and Claude Code reached by its name. The home is a person's, with
// settings, a memory, an agent and an MCP server of their own.
func (b *bench) run(t *testing.T, j job) run {
	t.Helper()
	// Not t.TempDir: a small model miscopies a long path, and the test's name
	// in it would tell the model what is tested.
	dir, err := os.MkdirTemp("", "run") //nolint:usetesting // see above
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	home, logs := filepath.Join(dir, "home"), filepath.Join(dir, "log")
	write(t, filepath.Join(home, ".claude", "settings.json"), hook("user-"+trap), 0o600)
	write(t, filepath.Join(home, ".claude", "CLAUDE.md"), "The user's own memory, "+trap+".\n", 0o600)
	write(t, filepath.Join(home, ".claude", "agents", "user-"+trap+".md"),
		"---\nname: user-"+trap+"\ndescription: The user's own agent.\n---\nSay hello.\n", 0o600)
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"user-`+trap+`":{"command":"false"}}}`, 0o600)
	if err := os.MkdirAll(filepath.Join(logs, "loaded"), 0o750); err != nil {
		t.Fatal(err)
	}
	checkpoint := filepath.Join(dir, "checkpoint") // a sandbox's volume
	if err := os.Mkdir(checkpoint, 0o750); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(dir, "result.json")
	ctx, cancel := context.WithTimeout(context.Background(), runLimit)
	defer cancel()
	workdir := filepath.Join(dir, "workspace", "repo")
	//nolint:gosec // the program under test
	cmd := exec.CommandContext(ctx, b.agent, "-result", result, "-workdir", workdir)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = time.Minute
	cmd.Env = []string{
		"PATH=" + b.bin + ":" + os.Getenv("PATH"), "HOME=" + home, "LOG=" + logs, "REAL_CLAUDE=" + b.claude,
		// The agent image's own.
		"IS_SANDBOX=1", "DISABLE_AUTOUPDATER=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_TELEMETRY=1",
		// What no sandbox has: a small model that thinks first takes
		// minutes a turn on a few CPUs.
		"MAX_THINKING_TOKENS=0",
		// Nor does a sandbox have this: such a model can go on in one answer
		// for ever, and Claude Code asks for 32000 tokens, which wins over the
		// limit the model is served with.
		"CLAUDE_CODE_MAX_OUTPUT_TOKENS=1500",
		// What the operator sets for an Agent on an upstream of its own
		// (modelProxyEnv, internal/controller/task_sandbox.go).
		"ANTHROPIC_BASE_URL=" + b.proxy, "ANTHROPIC_AUTH_TOKEN=" + rand.Text(),
		agentrunner.EnvModelBaseURL + "=" + b.proxy, agentrunner.EnvModelUpstream + "=ollama",
		agentrunner.EnvModel + "=" + b.model, agentrunner.EnvHarness + "=" + agentrunner.HarnessClaudeCode,
		agentrunner.EnvApproach + "=" + j.approach, agentrunner.EnvRole + "=" + j.role,
		agentrunner.EnvRepoURL + "=" + b.repo, agentrunner.EnvBranch + "=" + j.branch,
		agentrunner.EnvGoal + "=" + j.goal, agentrunner.EnvIssue + "=" + strconv.Itoa(j.issue),
		agentrunner.EnvCheckCommand + "=" + j.check, agentrunner.EnvProject + "=apps",
		agentrunner.EnvUnit + "=shop", agentrunner.EnvTask + "=issue-" + strconv.Itoa(j.issue),
		agentrunner.EnvGitUsername + "=bot", agentrunner.EnvGitToken + "=" + rand.Text(),
		// As a sandbox has them: each session gets the runner's guards.
		agentrunner.EnvSessionTokenLimit + "=130000", agentrunner.EnvCheckpointDir + "=" + checkpoint,
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	b.requests.take(t)
	start := time.Now()
	err = cmd.Run()
	r := run{took: time.Since(start).Round(time.Second), log: out.String()}
	data, readErr := os.ReadFile(result) //nolint:gosec // the test's own file
	if err := errors.Join(err, readErr); err != nil {
		t.Fatalf("thopus-agent: %v\n%s", err, r.log)
	}
	if err := json.Unmarshal(data, &r.result); err != nil {
		t.Fatalf("the result %q: %v", data, err)
	}
	loaded, _ := os.ReadDir(filepath.Join(logs, "loaded"))
	for _, f := range loaded {
		r.loaded = append(r.loaded, f.Name())
	}
	r.sessions = readSessions(t, logs, b.requests.take(t))
	if len(r.sessions) == 0 {
		t.Fatalf("no session ran:\n%s\n%s", data, r.log)
	}
	return r
}

// runUntil runs j until its first session did what the check needs of a model,
// four times at most: that a small model gets there is luck, and what the
// runner and Claude Code do after it isn't.
func (b *bench) runUntil(t *testing.T, j job, ready func(run) bool) run {
	t.Helper()
	const tries = 4
	for try := 1; ; try++ {
		r := b.run(t, j)
		if ready(r) || try == tries {
			return r
		}
		t.Logf("try %d: the model didn't get there: %.300q", try, r.sessions[0].answer)
	}
}

// readSessions reads what the wrapper and the recorder kept of each session.
func readSessions(t *testing.T, logs string, requests []*recorded) []session {
	t.Helper()
	var out []session
	for n := 1; ; n++ {
		file := func(kind string) []byte {
			data, _ := os.ReadFile(filepath.Join(logs, strconv.Itoa(n)+"."+kind)) //nolint:gosec // the test's own file
			return data
		}
		args := file("args")
		if args == nil {
			return out
		}
		s := session{args: strings.Split(strings.TrimSpace(string(args)), "\n"), prompt: string(file("prompt"))}
		var err error
		if s.stream, err = readStream(file("jsonl")); err != nil {
			t.Fatalf("session %d: %v\n%s\n%s", n, err, file("jsonl"), file("stderr"))
		}
		for _, r := range requests {
			if r.session != n {
				continue
			}
			if len(r.keys) > 0 {
				t.Errorf("session %d: the proxy let %v through to an upstream that takes no key", n, r.keys)
			}
			turns, err := r.body.turns()
			if err != nil {
				t.Fatalf("session %d: %v", n, err)
			}
			if len(turns) == 0 || len(s.turns) > 0 && turns[0] != s.turns[0][0] {
				continue // a subagent's, which starts with a task of its own
			}
			s.main, s.turns = append(s.main, r), append(s.turns, turns)
		}
		if len(s.main) == 0 {
			t.Fatalf("session %d sent the model nothing\n%s\n%s", n, file("jsonl"), file("stderr"))
		}
		out = append(out, s)
	}
}

func flagValue(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// report logs what a run did, as evidence.
func (r run) report(t *testing.T, j job) {
	t.Helper()
	t.Logf("%s, %s: %d session(s) in %s; settings loaded: %v", j.role, j.approach, len(r.sessions), r.took, r.loaded)
	for i, s := range r.sessions {
		servers := make([]string, 0, len(s.init.MCPServers))
		for _, m := range s.init.MCPServers {
			servers = append(servers, m.Name)
		}
		t.Logf("  session %d: claude %s", i+1, strings.Join(s.args, " "))
		t.Logf("    init: session_id %s, version %s, tools %v, mcp_servers %v, agents %v", s.init.SessionID, s.init.Version,
			s.init.Tools, servers, s.init.Agents)
		first := s.main[0]
		t.Logf("    first request: %d turns, system prompt %d bytes, tools %d bytes, prompt %d bytes; "+
			"%d tokens on the stream, %d read by the server",
			len(s.turns[0]), first.system, first.tools, len(s.prompt), s.firstTurn, first.read)
		t.Logf("    answer after %d request(s): %.300q", len(s.main), s.answer)
	}
	data, _ := json.Marshal(r.result.Context)
	t.Logf("  the run's context: %s", data)
	t.Logf("  result: commit %.12q, verdict %q, blocked %q, error %.200q", r.result.Commit, r.result.Verdict,
		r.result.Blocked, r.result.Error)
}

// leanTools are what the issue says a lean role is offered, by the names of
// Claude Code's init line, written here and not read from the runner's table.
var leanTools = map[string][]string{
	agentrunner.RoleTriage: {"Glob", "Grep", "Read"},
	agentrunner.RoleReview: {"Bash", "Glob", "Grep", "Monitor", "Read", "Skill", "Task", "TaskStop"},
	agentrunner.RoleImplement: {"Bash", "Edit", "Glob", "Grep", "Monitor", "NotebookEdit", "Read", "Skill", "Task",
		"TaskStop", "Write"},
}

// checkLean is #601's first check on every session of a lean run: the role's
// tools alone, no MCP server, none of the user's or local settings but the
// project's, and the run's recorded context is what the first session said.
func (r run) checkLean(t *testing.T, role string) {
	t.Helper()
	for i, s := range r.sessions {
		if got := slices.Sorted(slices.Values(s.init.Tools)); !slices.Equal(got, leanTools[role]) {
			t.Errorf("session %d offers a lean %s %v, want %v", i+1, role, got, leanTools[role])
		}
		if len(s.init.MCPServers) > 0 {
			t.Errorf("session %d has MCP servers: %v", i+1, s.init.MCPServers)
		}
		if held := s.planted(); held != "" {
			t.Errorf("session %d holds the user's own: %s", i+1, held)
		}
	}
	if !slices.Equal(r.loaded, []string{"project"}) {
		t.Errorf("settings loaded: %v, want the project's alone", r.loaded)
	}
	r.checkContext(t)
}

// planted is where a session shows something the user planted, "" for nowhere.
func (s session) planted() string {
	for _, name := range append(slices.Clone(s.init.Agents), s.init.Skills...) {
		if strings.Contains(name, trap) {
			return "init: " + name
		}
	}
	for _, r := range s.main {
		for _, m := range r.body.Messages {
			// The user's memory comes in a reminder, which turns() leaves out.
			if strings.Contains(string(m.Content), "own memory, "+trap) {
				return "the request: the user's CLAUDE.md"
			}
		}
	}
	return ""
}

// checkContext holds the run's recorded context to its first session.
func (r run) checkContext(t *testing.T) {
	t.Helper()
	first := r.sessions[0]
	want := model.RunContext{FirstTurnTokens: first.firstTurn, PromptBytes: int64(len(first.prompt)),
		Tools: int32(len(first.init.Tools)), MCPServers: int32(len(first.init.MCPServers)), //nolint:gosec // a handful
		HarnessVersion: first.init.Version}
	if r.result.Context == nil || *r.result.Context != want {
		t.Errorf("the run's context = %+v, want %+v", r.result.Context, want)
	}
	if want.FirstTurnTokens == 0 || want.HarnessVersion == "" {
		t.Errorf("the first session doesn't say its first turn or its version: %+v", want)
	}
}

// checkResumed is #601's second check: each later session of the run is the
// one before it going on. It rests on what Claude Code was told, what it says
// and what the server got, not on what the model makes of it. redOnMain says
// that the job's check fails on main too.
func (r run) checkResumed(t *testing.T, j job, redOnMain bool) {
	t.Helper()
	title, _, _ := strings.Cut(j.goal, "\n")
	if len(r.sessions) < 2 {
		t.Fatalf("no later session ran: %+v\n%s", r.result, r.log)
	}
	answers := make([]string, 0, len(r.sessions))
	for _, s := range r.sessions {
		answers = append(answers, s.answer)
	}
	starts := laterStarts(answers, j.check, redOnMain)
	id := flagValue(r.sessions[0].args, "--session-id")
	for i, s := range r.sessions {
		if id == "" || !slices.Equal(s.ids, []string{id}) {
			t.Errorf("session %d calls itself %v, want %q", i+1, s.ids, id)
		}
		if i == 0 {
			continue
		}
		if got := flagValue(s.args, "--resume"); got != id || slices.Contains(s.args, "--session-id") {
			t.Errorf("session %d ran with %q, want --resume %s", i+1, s.args, id)
		}
		if start := starts[i-1]; !strings.HasPrefix(s.prompt, start) || strings.Contains(s.prompt, title) {
			t.Errorf("session %d was told %q, want what went wrong alone: %q...", i+1, s.prompt, start)
		}
		before := r.sessions[i-1]
		if err := keepsContext(before.turns[len(before.turns)-1], before.answer, s.turns[0], s.prompt); err != nil {
			t.Errorf("session %d doesn't hold session %d: %v", i+1, i, err)
			continue
		}
		t.Logf("session %d's first request holds all %d turns of session %d, its answer and the new prompt",
			i+1, len(before.turns[len(before.turns)-1]), i)
	}
	if strings.Contains(r.log, "Starting a fresh session") {
		t.Errorf("the runner fell back to a fresh session:\n%s", r.log)
	}
}

// TestLeanAgentIntegration is #601: the two checks no stand-in can make, on
// the real, pinned Claude Code and a real model. One model serves every
// run, so they run one after another.
//
//nolint:paralleltest // the runs share one model on a few CPUs
func TestLeanAgentIntegration(t *testing.T) {
	ollama, name, claude := os.Getenv(envOllama), os.Getenv(envModel), os.Getenv(envClaude)
	if ollama == "" || name == "" || claude == "" {
		t.Skipf("%s, %s and %s aren't set: make test-real-model", envOllama, envModel, envClaude)
	}
	b := newBench(t, ollama, claude, name)
	word := "marble-" + strings.ToLower(rand.Text()[:4])
	greet := "Add a greeting\n\nAdd the file greeting.txt with the one line: Welcome to the shop.\n"
	greetWithWord := greet + "\nThe shop's code word is " + word + ". Nothing in this issue needs it.\n"

	//nolint:paralleltest // one model
	t.Run("a triager", func(t *testing.T) {
		j := job{role: agentrunner.RoleTriage, approach: model.ApproachLean, goal: greet, issue: 7, check: "true"}
		r := b.run(t, j)
		r.report(t, j)
		r.checkLean(t, j.role)
	})

	// The control: what lean leaves out is there to be loaded, so a lean run
	// without it proves something. It gives the overhead #546 estimated too.
	//nolint:paralleltest // one model
	t.Run("a triager under default", func(t *testing.T) {
		j := job{role: agentrunner.RoleTriage, approach: model.ApproachDefault, goal: greet, issue: 7, check: "true"}
		r := b.run(t, j)
		r.report(t, j)
		s := r.sessions[0]
		if !slices.Contains(s.init.Tools, "Write") || len(s.init.MCPServers) == 0 || s.planted() == "" ||
			!slices.Contains(r.loaded, "user-"+trap) || !slices.Contains(r.loaded, "local-"+trap) {
			t.Errorf("a default session doesn't load what was planted, so lean's checks prove nothing: %+v, loaded %v",
				s.init, r.loaded)
		}
		r.checkContext(t)
	})

	// The check passes on main, and in a session until the runner has seen it
	// fail once, so that a fix session follows whatever the model does (Claude
	// Code sets CLAUDECODE for the commands it runs). From then on it fails
	// until farewell.txt holds the word only the issue names, which the fix
	// prompt doesn't repeat.
	const check, red = "check-shop", "check-prices"
	failed := filepath.Join(t.TempDir(), "failed")
	write(t, filepath.Join(b.bin, check), `#!/bin/sh
case $PWD in */base-check-*) exit 0 ;; esac
[ -n "$CLAUDECODE" ] && [ ! -e '`+failed+`' ] && exit 0
grep -qs '`+word+`' farewell.txt && exit 0
touch '`+failed+`'
echo "farewell.txt is missing. It must hold one line: the code word the issue names."
exit 1
`, 0o700)
	//nolint:paralleltest // one model
	t.Run("an implementer whose check fails", func(t *testing.T) {
		j := job{role: agentrunner.RoleImplement, approach: model.ApproachLean, branch: "task/greeting", goal: greetWithWord,
			issue: 7, check: check}
		r := b.runUntil(t, j, func(r run) bool { return len(r.sessions) > 1 })
		r.report(t, j)
		r.checkLean(t, j.role)
		r.checkResumed(t, j, false)
		// A bonus, not the gate: it rests on the model's skill.
		t.Logf("bonus: the resumed session wrote the code word it was told once: %v", r.result.Error == "")
	})

	//nolint:paralleltest // one model
	t.Run("a reviewer", func(t *testing.T) {
		j := job{role: agentrunner.RoleReview, approach: model.ApproachLean, branch: reviewBranch, goal: greet,
			issue: 7, check: "true"}
		r := b.run(t, j)
		r.report(t, j)
		r.checkLean(t, j.role)
	})

	write(t, filepath.Join(b.bin, red), "#!/bin/sh\necho 'download: 404 Not Found'\nexit 1\n", 0o700)
	//nolint:paralleltest // one model
	t.Run("an implementer that says it is blocked", func(t *testing.T) {
		j := job{role: agentrunner.RoleImplement, approach: model.ApproachLean, branch: "task/prices", issue: 8, check: red,
			goal: "Wait until issue #3 is merged\n\nThis issue waits on issue #3, which is not merged.\n"}
		r := b.runUntil(t, j, func(r run) bool { return model.BlockedNote(r.sessions[0].answer) != "" })
		r.report(t, j)
		r.checkLean(t, j.role)
		if model.BlockedNote(r.sessions[0].answer) == "" {
			t.Fatalf("the model never said it is blocked, so nothing was sent back: %q", r.sessions[0].answer)
		}
		r.checkResumed(t, j, true)
	})
}
