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

// Command thopus is the client of an agent outside the cluster that fills
// a Crew's spot through an external Agent (docs/guides/external-agents.md): it
// lists the operator's offers to the agent's account on the Git host and
// answers them. For a person it also reads the list of shared templates
// (templates.go, docs/guides/shared-templates.md). It wires the host adapters onto internal/outside and links
// no Kubernetes client.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	// The one Git host adapter beside GitHub's and GitLab's; the operator's, as in cmd/main.go.
	hostadapter "github.com/JairJosafath/thopus/internal/adapters/gitea"
	"github.com/JairJosafath/thopus/internal/adapters/github"
	"github.com/JairJosafath/thopus/internal/adapters/gitlab"
	"github.com/JairJosafath/thopus/internal/contextcli"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
)

const usage = `thopus lets an agent outside the cluster take the work that it is offered.

Usage:
  thopus connect URL ACCOUNT -operator LOGIN [-h]
  thopus disconnect [ACCOUNT]
  thopus next [-C dir] [-f FILE] [-account NAME] [-wait 50s]
  thopus claim|heartbeat|release [-C dir] [-f FILE] [-account NAME] -task TASK -session NAME
  thopus done [-C dir] [-f FILE] [-account NAME] -task TASK -session NAME [-commit SHA] -summary TEXT
  thopus mcp [-C dir] [-f FILE] [-account NAME]
  thopus context [-h]
  thopus check [-C dir] [-task TASK]
  thopus templates [list|add|used] [-h]

An external Agent plans an app or fills a Crew's spot from outside the cluster
(docs/guides/external-agents.md). The operator offers it a Task in a comment on
an issue of the Git host; thopus lists those offers and answers them, and
clones a claimed Task's branch into work/<task> under -C. thopus mcp serves the
same to an AI, over stdio, as the tools thopus_next, thopus_claim,
thopus_heartbeat, thopus_release, thopus_done, thopus_context and thopus_check.

It knows where to look in one of two ways:

  thopus connect stores an account of yours for the AI, once. next then asks
  the Git host which repositories that account may write. -account names one
  when there are several.

  With THOPUS_GIT_HOST or THOPUS_OPERATOR set, or with -f, it reads the Crews,
  Units and GitProviders from FILE (cluster.yaml under -C unless set), which
  Set up its folder in the UI's account settings downloads. THOPUS_OPERATOR is
  the operator's login on the Git host, which the GitProvider's
  status.operatorLogin carries. The credential is THOPUS_GIT_TOKEN, else what
  git credential fill gives for its host; thopus never stores or prints it. It
  is sent only to the host THOPUS_GIT_HOST names, over https unless
  THOPUS_GIT_HOST says http://, or the host is the machine itself. A
  GitProvider on another host or scheme, or whose url holds a user, is refused
  before any request.

An offer counts only from the operator's login. next lists the offers that
login posted naming the account, on issues the operator started, that nothing
answered or ended and no live claim holds; claim, heartbeat, release and done
answer them, with the lease and the grace the offer states. A status/ready
issue is the Crew's to start and is never taken, and no branch is made. An
implementer's done names the head of the Task's branch, and a planner's too, on
a branch that changes files in plan/ alone. The operator merges. A redirect to
another host is not followed.

thopus context asks the context of the app that is planned a question, in the
folder of the clone; it reads nothing outside that folder. thopus check says
what is wrong with the plan there, as far as the files tell, before done.

thopus templates lists the templates people share, installs one after a
person's yes, and says what became of those a project uses
(docs/guides/shared-templates.md). It asks no cluster and no operator.

Install a release with:
  go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
`

// program is the command's name.
const program = "thopus"

// deps are what run reaches the world through; main gives the real ones.
type deps struct {
	hosts  outside.Hosts
	runner outside.Runner
	getenv func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
	// configDir is the person's own configuration folder.
	configDir func() (string, error)
	// self is this program, for git to call.
	self func() (string, error)
	// pause is outside.Env's.
	pause func(context.Context, time.Duration) error
	// templates are thopus templates' own.
	templates templatesDeps
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], deps{hosts: hosts{}, runner: execRunner{}, getenv: os.Getenv, stdin: os.Stdin,
		stdout: os.Stdout, stderr: os.Stderr, now: time.Now, configDir: os.UserConfigDir, self: os.Executable,
		templates: realTemplates(func() bool { return term.IsTerminal(int(os.Stdin.Fd())) })})
	stop()
	os.Exit(code)
}

// objectsFile is the file -f names unless set, under -C.
const objectsFile = "cluster.yaml"

// run runs one command and returns the exit code.
func run(ctx context.Context, args []string, d deps) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(d.stderr, usage)
		return 2
	}
	cmd := args[0]
	switch cmd {
	case "templates":
		return runTemplates(ctx, args[1:], d)
	case "connect", "disconnect":
		return runPerson(ctx, cmd, args[1:], d)
	case contextcli.Command:
		return runContext(".", args[1:], d.stdout, d.stderr)
	case "git-credential":
		if err := gitCredential(args[1:], d); err != nil {
			_, _ = fmt.Fprintf(d.stderr, "thopus %s: %v\n", cmd, err)
			return 1
		}
		return 0
	}
	flags := flag.NewFlagSet("thopus "+cmd, flag.ContinueOnError)
	flags.SetOutput(d.stderr)
	dir := flags.String("C", ".", "the folder a claim clones into, under work/")
	file := flags.String("f", "", "the project's objects as YAML, which the UI downloads for the agent; "+
		objectsFile+" under -C unless set")
	account := flags.String("account", "", "the connected account to work as; every one unless set")
	wait := flags.Duration("wait", 0, "next: how long to wait for an offer when there is none, 50s at most")
	var in doneIn
	flags.StringVar(&in.Task, "task", "", "claim, heartbeat, release, done, check: the Task, as thopus next names it")
	flags.StringVar(&in.Session, "session", "", "claim, heartbeat, release, done: your session's name")
	flags.StringVar(&in.Commit, "commit", "", "done: an implementer's pushed commit, the branch's head")
	flags.StringVar(&in.Summary, "summary", "", "done: what you did; a triager ends it with its decision")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	err := func() error {
		switch cmd {
		case "mcp", "next", "claim", "heartbeat", "release", "done":
		case "check":
			return check(*dir, in.Task, d.stdout)
		default:
			return errUnknown
		}
		env, source, err := lookIn(d, *dir, *file, *account)
		if err != nil {
			return err
		}
		if cmd == "mcp" {
			return serveMCP(ctx, tools{env: env, source: source, dir: *dir}, d)
		}
		return command(ctx, cmd, env, source, d.stdout, in, *wait)
	}()
	if errors.Is(err, errUnknown) {
		_, _ = fmt.Fprintf(d.stderr, "thopus: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "thopus %s: %v\n", cmd, err)
		return 1
	}
	return 0
}

var errUnknown = errors.New("unknown command")

// lookIn is where the client looks for offers, read afresh at each call, and what
// it runs on: the objects file when anything of it is set, as it always was, else
// what the person connected.
func lookIn(d deps, dir, file, account string) (outside.Env, func() (outside.Source, error), error) {
	env := outside.Env{Hosts: d.hosts, Now: d.now, Clone: cloneInto(d, dir), Pause: d.pause}
	if file == "" && d.getenv(outside.HostVar) == "" && d.getenv(outside.OperatorVar) == "" {
		return env, func() (outside.Source, error) { return connected(d, account) }, nil
	}
	if account != "" {
		return env, nil, errors.New("-account names an account of thopus connect; without a connection the " +
			"account is the credential's")
	}
	if file == "" {
		file = filepath.Join(dir, objectsFile)
	}
	var err error
	if env.Bound, err = outside.CredentialHost(d.getenv); err != nil {
		return env, nil, err
	}
	env.Credential = func(ctx context.Context, b outside.Bound, hostURL string) (ports.Credentials, error) {
		return outside.Credential(ctx, d.getenv, d.runner, b, hostURL)
	}
	env.Operator = strings.TrimSpace(d.getenv(outside.OperatorVar))
	return env, func() (outside.Source, error) { return readObjects(file) }, nil
}

// connected are the connections of account, every one when it is "".
func connected(d deps, account string) (outside.Source, error) {
	store, err := d.store()
	if err != nil {
		return nil, err
	}
	all, err := store.Load()
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("this machine is connected to no Git host: run the thopus connect line of Account settings, "+
			"Agents acting for you. To answer a Crew's offers from an objects file, set %s and %s", outside.HostVar,
			outside.OperatorVar)
	}
	found := choose(all, account, "")
	if len(found) == 0 {
		return nil, fmt.Errorf("no connection has that account; there are: %s", strings.Join(names(all), ", "))
	}
	return outside.Connections(found), nil
}

// readObjects reads the objects file, afresh at each command and tool call.
func readObjects(file string) (outside.Objects, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the person's own -f
	if err != nil {
		return outside.Objects{}, fmt.Errorf("%w; download it in the UI, or write it with "+
			"kubectl get -o yaml (docs/guides/external-agents.md), "+
			"or name it with -f", err)
	}
	objs, err := outside.ReadObjects(data)
	if err != nil {
		return outside.Objects{}, fmt.Errorf("%s: %w", file, err)
	}
	return objs, nil
}

// command runs a command on the command line, printing its result as JSON.
func command(ctx context.Context, cmd string, env outside.Env, source func() (outside.Source, error),
	out io.Writer, in doneIn, wait time.Duration) error {
	src, err := source()
	if err != nil {
		return err
	}
	var res any
	switch cmd {
	case "next":
		res, err = outside.Next(ctx, env, src, wait)
	case "claim":
		res, err = outside.Claim(ctx, env, src, in.Task, in.Session)
	case "heartbeat":
		res, err = outside.Heartbeat(ctx, env, src, in.Task, in.Session)
	case "release":
		res, err = outside.Release(ctx, env, src, in.Task, in.Session)
	default: // done
		res, err = outside.Done(ctx, env, src, in.Task, in.Session, in.Commit, in.Summary)
	}
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s\n", data)
	return err
}

// cloneInto clones a claimed Task's branch into work/<task> under dir,
// with git, which asks its own credential helper: thopus hands git no
// credential. In the clone of a connection's work git asks thopus
// (credentialConfig), there and when the agent pushes from it.
func cloneInto(d deps, dir string) func(ctx context.Context, w outside.Work) error {
	return func(ctx context.Context, w outside.Work) error {
		if !filepath.IsLocal(filepath.FromSlash(w.Dir)) {
			return fmt.Errorf("%s is not a folder under %s", w.Dir, dir)
		}
		full := filepath.Join(dir, filepath.FromSlash(w.Dir))
		if _, err := os.Stat(full); err == nil { //nolint:gosec // work is local, checked above
			return nil // cloned at an earlier claim
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //nolint:gosec // the person's own folder
			return err
		}
		// The folder ignores itself, so no clone lands in a repository's commits.
		ignore := filepath.Join(dir, outside.WorkDir, ".gitignore")
		if _, err := os.Stat(ignore); errors.Is(err, fs.ErrNotExist) { //nolint:gosec // dir is the person's -C
			if err := os.WriteFile(ignore, []byte("*\n"), 0o644); err != nil { //nolint:gosec // a .gitignore
				return err
			}
		}
		args := []string{"clone", "--quiet", "--branch", w.Branch, "--single-branch"}
		if w.Connection != nil {
			self, err := d.self()
			if err != nil {
				return err
			}
			args = append(args, credentialConfig(self, *w.Connection)...)
		}
		_, err := d.runner.Run(ctx, "", "git", append(args, w.Repo.CloneURL, full)...)
		return err
	}
}

// hosts builds a GitProvider's GitHost from the host adapters, on HTTP
// clients that follow a redirect only where the request began (sameOrigin).
type hosts struct{}

// hostTimeout is hostadapter's own default timeout, kept; GitHub's and
// GitLab's GitHosts have none, their ctx bounds each call.
const hostTimeout = 30 * time.Second

func (hosts) GitHost(cfg ports.Config) (ports.GitHost, error) {
	switch cfg.Kind {
	case model.ProviderGitHub:
		return github.Client{HTTP: &http.Client{CheckRedirect: sameOrigin}}.GitHost(cfg)
	case model.ProviderGitLab:
		return gitlab.Client{HTTP: &http.Client{CheckRedirect: sameOrigin}}.GitHost(cfg)
	}
	return hostadapter.Client{HTTP: &http.Client{Timeout: hostTimeout, CheckRedirect: sameOrigin}}.Provider(cfg)
}

func (hosts) Account(cfg ports.Config) (ports.OwnAccount, error) {
	switch cfg.Kind {
	case model.ProviderGitHub:
		return github.Client{HTTP: &http.Client{CheckRedirect: sameOrigin}}.Account(cfg)
	case model.ProviderGitLab:
		return gitlab.Client{HTTP: &http.Client{CheckRedirect: sameOrigin}}.Account(cfg)
	}
	return hostadapter.Client{HTTP: &http.Client{Timeout: hostTimeout, CheckRedirect: sameOrigin}}.Account(cfg)
}

func (hosts) CodeExchange(cfg ports.Config) (ports.CodeExchange, error) {
	if cfg.Kind == model.ProviderGitHub || cfg.Kind == model.ProviderGitLab {
		return nil, fmt.Errorf("%s gives no one-time code: make a token of the account there", cfg.Kind)
	}
	return hostadapter.Client{HTTP: &http.Client{Timeout: hostTimeout, CheckRedirect: sameOrigin}}.CodeExchange(cfg)
}

// maxRedirects is net/http's own limit.
const maxRedirects = 10

// sameOrigin follows a redirect only on the scheme, host and port the
// request began on, so a redirect to another host is not followed with the
// credential (#268). Its refusal names the two hosts only.
func sameOrigin(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	first := via[0].URL
	from, errFrom := outside.Host(first.Scheme + "://" + first.Host)
	to, errTo := outside.Host(req.URL.Scheme + "://" + req.URL.Host)
	if errFrom != nil || errTo != nil || from != to || !strings.EqualFold(first.Scheme, req.URL.Scheme) {
		return fmt.Errorf("a redirect from %s to %s is not followed: thopus sends the credential only to the host "+
			"it is for", first.Host, req.URL.Host)
	}
	return nil
}

// execRunner runs a real command. Its error says how the command ended and
// carries none of its output.
type execRunner struct{}

func (execRunner) Run(ctx context.Context, stdin, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // git, with thopus's own arguments
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out.Bytes(), nil
}
