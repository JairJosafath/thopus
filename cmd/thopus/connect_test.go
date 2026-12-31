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
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TestMain lets git run this test's program as its credential helper, as it runs
// thopus in a clone (TestCloneAsksThopus962).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "git-credential" {
		os.Exit(run(context.Background(), os.Args[1:], deps{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
			getenv: os.Getenv, configDir: os.UserConfigDir}))
	}
	os.Exit(m.Run())
}

const (
	planOwner = "webshop"
	planRepo  = "problem-shop"
	planTask  = "shop-plan-2"
	myAI      = "webshop-my-ai"
)

// machine is a person's, with nothing on it but thopus, and the world's fake host.
type machine struct {
	*world
	config string
	stdin  string
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	p := &machine{world: newWorld(t), config: t.TempDir()}
	clear(p.vars)
	p.d.configDir = func() (string, error) { return p.config, nil }
	p.d.self = func() (string, error) { return "/usr/local/bin/thopus", nil }
	return p
}

func (p *machine) run(args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	d := p.d
	d.stdin, d.stdout, d.stderr = strings.NewReader(p.stdin), &stdout, &stderr
	code := run(context.Background(), args, d)
	return code, stdout.String(), stderr.String()
}

// connect connects p's machine as myAI, and returns the token.
func (p *machine) connect(t *testing.T) string {
	t.Helper()
	code := rand.Text() + rand.Text()
	if err := p.g.OpenOutsideAccount(t.Context(), "uid-1", myAI, code); err != nil {
		t.Fatal(err)
	}
	p.stdin = code + "\n"
	if exit, _, stderr := p.run("connect", hostURL, myAI, "--operator", outsideOperator); exit != 0 {
		t.Fatalf("#962 connect exited %d: %s", exit, stderr)
	}
	p.stdin = ""
	all, err := outside.Store{Dir: filepath.Join(p.config, "thopus")}.Load()
	if err != nil || len(all) != 1 {
		t.Fatalf("#962 connect stored %d connections, %v", len(all), err)
	}
	return all[0].Token
}

// #962: connect asks for the code, and neither it nor the token is on the
// screen; disconnect takes the token off the machine.
func TestConnectCommand962(t *testing.T) {
	t.Parallel()
	p := newMachine(t)
	if exit, _, stderr := p.run("next"); exit != 1 || !strings.Contains(stderr, "thopus connect") ||
		!strings.Contains(stderr, outside.HostVar) {
		t.Errorf("#962 next of nobody exited %d: %s", exit, stderr)
	}
	token := p.connect(t)
	code := rand.Text() + rand.Text()
	if err := p.g.OpenOutsideAccount(t.Context(), "uid-1", myAI, code); err != nil {
		t.Fatal(err)
	}
	p.stdin = code
	exit, stdout, stderr := p.run("connect", "--operator", outsideOperator, hostURL, myAI)
	if exit != 0 || !strings.Contains(stdout, "claude mcp add --scope user thopus -- thopus mcp") ||
		!strings.Contains(stdout, "thopus disconnect "+myAI) || !strings.Contains(stderr, "one-time code") {
		t.Errorf("#962 connect exited %d: %s%s", exit, stdout, stderr)
	}
	all, err := outside.Store{Dir: filepath.Join(p.config, "thopus")}.Load()
	if err != nil || len(all) != 1 {
		t.Fatalf("#962 %d connections, %v", len(all), err)
	}
	for _, secret := range []string{code, token, all[0].Token} {
		if strings.Contains(stdout+stderr, secret) {
			t.Error("#962 connect prints a secret")
		}
	}
	if exit, _, stderr := p.run("disconnect", "another"); exit != 1 || !strings.Contains(stderr, myAI) {
		t.Errorf("#962 disconnect of another account exited %d: %s", exit, stderr)
	}
	if exit, stdout, stderr := p.run("disconnect"); exit != 0 || !strings.Contains(stdout, "press Stop") {
		t.Errorf("#962 disconnect exited %d: %s%s", exit, stdout, stderr)
	}
	text, err := os.ReadFile(filepath.Join(p.config, "thopus", "connections.json"))
	if err != nil || strings.Contains(string(text), all[0].Token) {
		t.Errorf("#962 the token is still on the machine, %v", err)
	}
	if exit, _, _ := p.run("disconnect"); exit != 1 {
		t.Errorf("#962 disconnect of nobody exited %d", exit)
	}
}

// #962: a code typed as an argument is refused before any request, and not
// repeated.
func TestConnectTakesNoCode962(t *testing.T) {
	t.Parallel()
	p := newMachine(t)
	code := rand.Text() + rand.Text()
	for _, args := range [][]string{
		{"connect", hostURL, myAI, code, "--operator", outsideOperator},
		{"connect", hostURL, myAI, "--operator", outsideOperator, "--code", code},
		{"connect", hostURL, myAI, "--operator", outsideOperator, "--code=" + code},
		{"connect", hostURL, myAI, "--operator", outsideOperator, "--token=" + code},
		{"connect", hostURL, "--operator", outsideOperator, "--" + code},
		{"connect", code},
		{"disconnect", myAI, code},
		{"disconnect", "-token", code},
	} {
		exit, stdout, stderr := p.run(args...)
		if exit != 2 || strings.Contains(stdout+stderr, code) || !strings.Contains(stderr, "make a new one") {
			t.Errorf("#962 %d arguments of %s exited %d: %s%s", len(args), args[0], exit, stdout, stderr)
		}
	}
	if n := p.hosts.built.Load(); n != 0 {
		t.Errorf("#962 %d hosts were reached", n)
	}
	if exit, _, stderr := p.run("connect", "-h"); exit != 0 || !strings.Contains(stderr, "-operator login") {
		t.Errorf("#962 connect -h exited %d: %s", exit, stderr)
	}
}

// #962: git's credential helper answers for the connection's host and scheme,
// and tells git to ask nobody else for another.
func TestGitCredential962(t *testing.T) {
	t.Parallel()
	p := newMachine(t)
	token := p.connect(t)
	host := strings.TrimPrefix(hostURL, "http://")
	mine := []string{"git-credential", "-url", hostURL, "-account", myAI}
	for _, tc := range []struct {
		name, protocol, host, do string
		args                     []string
		want                     string
	}{
		{"its host", "http", host, "get", mine, "username=" + myAI + "\npassword=" + token + "\n"},
		{"another host", "http", "evil.example.com", "get", mine, "quit=1\n"},
		{"a host that begins the same", "http", "localhost.evil.example.com", "get", mine, "quit=1\n"},
		{"another port", "http", "localhost:8443", "get", mine, "quit=1\n"},
		{"another scheme", "https", host, "get", mine, "quit=1\n"},
		{"nothing asked", "", "", "get", mine, "quit=1\n"},
		{"another account", "http", host, "get", []string{"git-credential", "-url", hostURL, "-account", "other"},
			"quit=1\n"},
		{"no account", "http", host, "get", []string{"git-credential"}, "quit=1\n"},
		{"store", "http", host, "store", mine, ""},
		{"erase", "http", host, "erase", mine, ""},
	} {
		p.stdin = "protocol=" + tc.protocol + "\nhost=" + tc.host + "\n\n"
		if exit, stdout, stderr := p.run(append(slices.Clone(tc.args), tc.do)...); exit != 0 || stdout != tc.want ||
			strings.Contains(stderr, token) {
			t.Errorf("#962 %s: exited %d and answered %d bytes, want %d: %s", tc.name, exit, len(stdout), len(tc.want), stderr)
		}
	}
}

// gitRunner runs git with a person's own configuration folder, and keeps what
// another program could see of it: its arguments and its environment.
type gitRunner struct {
	home string
	mu   sync.Mutex
	seen []string
}

func (r *gitRunner) Run(ctx context.Context, stdin, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.home, "XDG_CONFIG_HOME=" + r.home, "GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1"}
	r.mu.Lock()
	r.seen = append(append(r.seen, args...), cmd.Env...)
	r.mu.Unlock()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	r.mu.Lock()
	r.seen = append(r.seen, stderr.String())
	r.mu.Unlock()
	return out, err
}

// #962, with git itself: a claimed plan is cloned with the connection's token,
// which stands in no argument, no variable and no file of the clone, and git
// asks thopus again when it runs in the clone.
func TestCloneAsksThopus962(t *testing.T) {
	t.Parallel()
	bare := filepath.Join(t.TempDir(), "problem-shop.git")
	source := t.TempDir()
	home := t.TempDir()
	runner := &gitRunner{home: home}
	git := func(args ...string) {
		t.Helper()
		if _, err := runner.Run(t.Context(), "", "git", args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, runner.seen[len(runner.seen)-1])
		}
	}
	git("init", "--quiet", "-b", "plan/2", source)
	git("-C", source, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet",
		"--allow-empty", "-m", "One")
	git("clone", "--quiet", "--bare", source, bare)
	git("-C", bare, "update-server-info")

	var mu sync.Mutex
	var passwords []string
	files := http.StripPrefix("/problem-shop.git", http.FileServer(http.Dir(bare)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != myAI {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		passwords = append(passwords, password)
		mu.Unlock()
		files.ServeHTTP(w, r)
	}))
	defer srv.Close()

	c, err := outside.NewConnection(srv.URL, myAI, outsideOperator, "")
	if err != nil {
		t.Fatal(err)
	}
	c.Token = rand.Text()
	// Where os.UserConfigDir looks, on Linux and on a Mac.
	for _, dir := range []string{home, filepath.Join(home, "Library", "Application Support")} {
		if err := (outside.Store{Dir: filepath.Join(dir, "thopus")}).Put(c); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	clone := cloneInto(deps{runner: runner, self: func() (string, error) { return self, nil }}, dir)
	if err := clone(t.Context(), outside.Work{Repo: ports.Repository{CloneURL: srv.URL + "/problem-shop.git"},
		Branch: "plan/2", Dir: "work/" + planTask, Connection: &c}); err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(runner.seen, "\n"))
	}
	work := filepath.Join(dir, "work", planTask)
	before := len(passwords)
	git("-C", work, "fetch", "--quiet", "origin")
	if len(passwords) <= before || slices.ContainsFunc(passwords, func(p string) bool { return p != c.Token }) {
		t.Errorf("#962 git sent %d credentials, %d of them for the clone; want the connection's each time",
			len(passwords), before)
	}
	said := strings.Join(runner.seen, "\n")
	for _, form := range []string{c.Token, base64.StdEncoding.EncodeToString([]byte(myAI + ":" + c.Token))} {
		if strings.Contains(said, form) {
			t.Error("#962 the token is in an argument, a variable or what git says")
		}
		err := filepath.WalkDir(dir, func(name string, d os.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if text, err := os.ReadFile(name); err != nil || bytes.Contains(text, []byte(form)) {
				t.Errorf("#962 the token is in %s, %v", name, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// offerPlan makes a planning repository with a round open on it, offered to myAI.
func (p *machine) offerPlan(t *testing.T) (issue int) {
	t.Helper()
	p.g.SeedRepoFiles(planOwner, planRepo, "Start", scaffold.Tree{"problem.md": {Data: []byte("A shop.")}})
	p.g.SetAccess(planOwner, planRepo, myAI, "write")
	issue = p.g.AddIssue(planOwner, planRepo, "Plan round 2", "", []string{model.LabelInProgress})
	p.g.PushPlan(planOwner, planRepo, 2, scaffold.Tree{"plan/summary.md": {Data: []byte("Round 2.")}})
	line, err := model.OutsideOfferMarker(planTask, 1, model.RolePlanner, "my-ai", myAI, time.Hour, time.Minute)
	if err == nil {
		line, err = model.OnBranch(line, planTask, model.PlanBranch(2))
	}
	if err != nil {
		t.Fatal(err)
	}
	p.g.CommentAs(planOwner, planRepo, issue, outsideOperator, line+"\n\nPlan it.")
	return issue
}

// #962: an AI plans over MCP with what connect stored. thopus_context and
// thopus_check read the claimed clone and nothing around it, whatever the AI was
// talked into passing.
func TestPlanOverMCP962(t *testing.T) {
	t.Parallel()
	p := newMachine(t)
	p.connect(t)
	issue := p.offerPlan(t)
	s := mcpClient(t, p.d, p.dir)
	var next outside.NextResult
	call(t, s, "thopus_next", map[string]any{"wait": 1}, &next)
	if len(next.Offers) != 1 || next.Offers[0].Task != planTask || next.Offers[0].Repository != planOwner+"/"+planRepo {
		t.Fatalf("#962 thopus_next is %+v", next)
	}
	var c outside.ClaimResult
	call(t, s, "thopus_claim", map[string]any{"task": planTask, "session": "s-1"}, &c)
	if !c.Held || c.Branch != "plan/2" || len(p.runner.clones) != 1 {
		t.Fatalf("#962 thopus_claim is %+v", c)
	}

	word := rand.Text()
	clone := filepath.Join(p.dir, "work", planTask)
	secret := filepath.Join(p.dir, "secret.yaml")
	if err := os.WriteFile(secret, []byte(word), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"plan", "context"} {
		if err := os.MkdirAll(filepath.Join(clone, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(clone, "linked.yaml")); err != nil {
		t.Fatal(err)
	}
	text := func(tool string, args map[string]any) (string, bool) {
		res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				b.WriteString(tc.Text)
			}
		}
		return b.String(), res.IsError
	}
	if said, failed := text("thopus_context", map[string]any{"task": planTask, "args": []string{"-h"}}); failed ||
		!strings.Contains(said, "thopus context") {
		t.Errorf("#962 thopus_context -h, failed %v: %s", failed, said)
	}
	for _, from := range []string{secret, "../../secret.yaml", "linked.yaml", "plan/../linked.yaml"} {
		for _, args := range [][]string{{"-in", from, "list"}, {"seen", "-from", from}, {"plan", "-changes", from}} {
			said, failed := text("thopus_context", map[string]any{"task": planTask, "args": args})
			if !failed || strings.Contains(said, word) ||
				!strings.Contains(said, "outside") && !strings.Contains(said, "escapes") {
				t.Errorf("#962 thopus_context %v, failed %v: %s", args, failed, said)
			}
		}
	}
	for _, tool := range []string{"thopus_context", "thopus_check"} {
		args := map[string]any{"task": "..", "args": []string{"find"}}
		if tool == "thopus_check" {
			delete(args, "args")
		}
		if said, failed := text(tool, args); !failed || !strings.Contains(said, "no Task's name") {
			t.Errorf("#962 %s of .., failed %v: %s", tool, failed, said)
		}
	}

	call(t, s, "thopus_done", map[string]any{"task": planTask, "session": "s-1", "summary": "Planned."}, &c)
	posted := p.g.Issue(planOwner, planRepo, issue).Comments
	if head := p.g.BranchHead(planOwner, planRepo, "plan/2"); !strings.Contains(posted[len(posted)-1], head) {
		t.Errorf("#962 done posted %q, want the head %s", posted[len(posted)-1], head)
	}
}

// #962: which of the two ways the client looks, and that the old one needs
// nothing of the new.
func TestWhereToLook962(t *testing.T) {
	t.Parallel()
	p := newMachine(t)
	p.connect(t)
	p.offerPlan(t)
	if exit, stdout, stderr := p.run("next", "-C", p.dir); exit != 0 || !strings.Contains(stdout, planTask) {
		t.Errorf("#962 next of a connection exited %d: %s%s", exit, stdout, stderr)
	}
	if exit, _, stderr := p.run("next", "-C", p.dir, "-account", "another"); exit != 1 || !strings.Contains(stderr, myAI) {
		t.Errorf("#962 next of another account exited %d: %s", exit, stderr)
	}
	p.vars[outside.HostVar], p.vars[outside.OperatorVar], p.vars[outside.TokenVar] = hostURL, outsideOperator, p.token
	p.d.configDir = func() (string, error) { return "", io.ErrUnexpectedEOF }
	if exit, stdout, stderr := p.run("next", "-C", p.dir); exit != 0 || strings.Contains(stdout, planTask) {
		t.Errorf("#962 next of the objects file exited %d: %s%s", exit, stdout, stderr)
	}
	if exit, _, _ := p.run("next", "-C", p.dir, "-account", myAI); exit != 1 {
		t.Errorf("#962 -account with the objects file exited %d", exit)
	}
}
