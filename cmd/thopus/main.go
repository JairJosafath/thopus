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
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
)

const usage = `thopus answers a Crew's offers for an agent outside the cluster.

Usage:
  thopus next [-C dir] [-f FILE]
  thopus claim|heartbeat|release [-C dir] [-f FILE] -task TASK -session NAME
  thopus done [-C dir] [-f FILE] -task TASK -session NAME [-commit SHA] -summary TEXT
  thopus mcp [-C dir] [-f FILE]
  thopus templates [list|add|used] [-h]

An external Agent fills a Crew's spot from outside the cluster
(docs/guides/external-agents.md). The operator offers it a Task in a comment on
the Task's issue; thopus lists those offers and answers them. It reads the
Crews, Units and GitProviders from FILE (cluster.yaml under -C unless set),
which Set up its folder in the UI's account settings downloads, and clones a
claimed Task's branch into work/<task> under -C.

THOPUS_OPERATOR is the operator's login on the Git host, which the
GitProvider's status.operatorLogin carries: an offer counts only from it.
next lists the offers that login posted naming the credential's account,
on issues the operator started, that nothing answered or ended and no live
claim holds; claim, heartbeat, release and done answer them, with the lease
and the grace the offer states. A status/ready issue is the Crew's to start
and is never taken, no branch is made, an implementer's done names the head
of the Task's branch, and the operator merges. thopus mcp serves the same
over stdio as the tools thopus_next, thopus_claim, thopus_heartbeat,
thopus_release and thopus_done.

thopus templates lists the templates people share, installs one after a
person's yes, and says what became of those a project uses
(docs/guides/shared-templates.md). It asks no cluster and no operator.

The credential is THOPUS_GIT_TOKEN, else what git credential fill gives for
its host; thopus never stores or prints it. It is sent only to the host
THOPUS_GIT_HOST names, over https unless THOPUS_GIT_HOST says http://, or
the host is the machine itself. A GitProvider on another host or scheme,
or whose url holds a user, is refused before any request, and a redirect
to another host is not followed.

Install a release with:
  go install github.com/JairJosafath/thopus/cmd/thopus@<tag>
`

// deps are what run reaches the world through; main gives the real ones.
type deps struct {
	hosts  outside.Hosts
	runner outside.Runner
	getenv func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
	// templates are thopus templates' own.
	templates templatesDeps
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], deps{hosts: hosts{}, runner: execRunner{}, getenv: os.Getenv, stdin: os.Stdin,
		stdout: os.Stdout, stderr: os.Stderr, now: time.Now,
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
	if cmd == "templates" {
		return runTemplates(ctx, args[1:], d)
	}
	flags := flag.NewFlagSet("thopus "+cmd, flag.ContinueOnError)
	flags.SetOutput(d.stderr)
	dir := flags.String("C", ".", "the folder a claim clones into, under work/")
	file := flags.String("f", "", "the project's objects as YAML, which the UI downloads for the agent; "+
		objectsFile+" under -C unless set")
	var in doneIn
	flags.StringVar(&in.Task, "task", "", "claim, heartbeat, release, done: the Task, as thopus next names it")
	flags.StringVar(&in.Session, "session", "", "claim, heartbeat, release, done: your session's name")
	flags.StringVar(&in.Commit, "commit", "", "done: an implementer's pushed commit, the branch's head")
	flags.StringVar(&in.Summary, "summary", "", "done: what you did; a triager ends it with its decision")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *file == "" {
		*file = filepath.Join(*dir, objectsFile)
	}
	err := func() error {
		switch cmd {
		case "mcp", "next", "claim", "heartbeat", "release", "done":
		default:
			return errUnknown
		}
		bound, err := outside.CredentialHost(d.getenv)
		if err != nil {
			return err
		}
		env := outside.Env{Hosts: d.hosts, Bound: bound, Now: d.now,
			Credential: func(ctx context.Context, b outside.Bound, hostURL string) (ports.Credentials, error) {
				return outside.Credential(ctx, d.getenv, d.runner, b, hostURL)
			},
			Clone:    cloneInto(d, *dir),
			Operator: strings.TrimSpace(d.getenv(outside.OperatorVar))}
		objects := func() (outside.Objects, error) { return readObjects(*file) }
		if cmd == "mcp" {
			return serveMCP(ctx, env, objects, d)
		}
		return command(ctx, cmd, env, objects, d.stdout, in)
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
func command(ctx context.Context, cmd string, env outside.Env, objects func() (outside.Objects, error),
	out io.Writer, in doneIn) error {
	objs, err := objects()
	if err != nil {
		return err
	}
	var res any
	switch cmd {
	case "next":
		res, err = outside.Next(ctx, env, objs)
	case "claim":
		res, err = outside.Claim(ctx, env, objs, in.Task, in.Session)
	case "heartbeat":
		res, err = outside.Heartbeat(ctx, env, objs, in.Task, in.Session)
	case "release":
		res, err = outside.Release(ctx, env, objs, in.Task, in.Session)
	default: // done
		res, err = outside.Done(ctx, env, objs, in.Task, in.Session, in.Commit, in.Summary)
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
// credential.
func cloneInto(d deps, dir string) func(ctx context.Context, repo ports.Repository, branch, work string) error {
	return func(ctx context.Context, repo ports.Repository, branch, work string) error {
		if !filepath.IsLocal(filepath.FromSlash(work)) {
			return fmt.Errorf("%s is not a folder under %s", work, dir)
		}
		full := filepath.Join(dir, filepath.FromSlash(work))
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
		_, err := d.runner.Run(ctx, "", "git", "clone", "--quiet", "--branch", branch, "--single-branch",
			repo.CloneURL, full)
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
