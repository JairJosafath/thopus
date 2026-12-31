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

package gitlab

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The contract suites against a real group on gitlab.com or a self-managed
// GitLab (#369): make test-gitlab runs them, a person with a test group
// starts it, and no pull request waits for it. Agents never hold a GitLab
// credential, so without THOPUS_GITLAB_GROUP every test here skips.
// gitlab_unit_integration_test.go has the tests on a rendered repository.
//
// Every subtest works in a subgroup of its own, thopus-manual-<random>, and
// removes it when it ends, so nothing else in the group is touched.
//
// The environment, which docs/dev/maintainer.md lists too:
//
//	THOPUS_GITLAB_GROUP          the test group's full path (required)
//	THOPUS_GITLAB_TOKEN          a token of an owner of it, scope api (required)
//	THOPUS_GITLAB_URL            a self-managed GitLab's address; gitlab.com without it
//	THOPUS_GITLAB_OUTSIDE_LOGIN  an account outside the group (without it, the
//	                             account subtests skip)
//	THOPUS_GITLAB_HOOK_BASES     two public base URLs, space-separated, that both
//	THOPUS_GITLAB_HOOK_PORT      forward to this local port, where the Events
//	                             suite listens (without both, only "ensures one
//	                             hook" runs)
//	THOPUS_GITLAB_KEEP           the name of a subgroup the tests on a rendered
//	                             repository make once and leave
//	                             (without it, each has its own and removes it)

// manualName starts the name of everything these tests make: the manual kit
// clean, and a person, know by it what may go.
const manualName = "thopus-manual"

// integrationWait passes the time between two looks at the host. The
// harness test plays GitLab CI in it.
var integrationWait = func(d time.Duration) { time.Sleep(d) }

// groupEnv is the test group and the credential.
type groupEnv struct {
	url, group string
	// keep is the subgroup the rendered repositories stay in, "" for none.
	keep string
	// outside is the login of an account outside the group, "" for none.
	outside string
	token   string
	login   string
	id      int64
	ops     *host
}

// setting is what a person set name to for these tests, "" for nothing. Not
// os.Getenv: gosec (G704) follows that from a test into the adapter's request
// and reports the adapter, which takes no address from the environment.
func setting(name string) string {
	value, _ := os.LookupEnv(name)
	return value
}

// newGroupEnv reads the test group from the environment, skipping t when
// there is none.
func newGroupEnv(t *testing.T) groupEnv {
	t.Helper()
	group := strings.Trim(setting("THOPUS_GITLAB_GROUP"), "/")
	if group == "" {
		t.Skip("THOPUS_GITLAB_GROUP not set: make test-gitlab runs against a test group a person names")
	}
	token := setting("THOPUS_GITLAB_TOKEN")
	if token == "" {
		t.Fatal("THOPUS_GITLAB_GROUP is set but THOPUS_GITLAB_TOKEN is not")
	}
	e := groupEnv{url: setting("THOPUS_GITLAB_URL"), group: group, token: token,
		keep: setting("THOPUS_GITLAB_KEEP"), outside: setting("THOPUS_GITLAB_OUTSIDE_LOGIN")}
	e.ops = e.hostOf(t, group)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var err error
	if e.login, err = e.ops.Login(ctx); err != nil {
		t.Fatal(err)
	}
	e.id = e.groupID(t)
	return e
}

// groupID is the test group's ID.
func (e groupEnv) groupID(t *testing.T) int64 {
	t.Helper()
	var body struct {
		ID int64 `json:"id"`
	}
	e.call(t, http.MethodGet, "/groups/"+url.PathEscape(e.group), nil, &body, http.StatusOK)
	return body.ID
}

// hostOf is a Host of owner with the test group's credential.
func (e groupEnv) hostOf(t *testing.T, owner string) *host {
	t.Helper()
	h, err := (Client{}).Host(ports.Config{Kind: "gitlab", URL: e.url, Owner: owner,
		Credentials: ports.Credentials{Token: e.token}})
	if err != nil {
		t.Fatal(err)
	}
	return h.(*host)
}

// call sends one API call and decodes its answer into out, failing t unless
// it answered one of want; it returns the status.
func (e groupEnv) call(t *testing.T, method, path string, body, out any, want ...int) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	a, err := e.ops.do(ctx, method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(want, a.status) {
		t.Fatalf("%s %s answered %d: %s", method, path, a.status, a.data)
	}
	if out != nil && a.status < http.StatusMultipleChoices {
		if err := json.Unmarshal(a.data, out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return a.status
}

// subgroup makes the subgroup name of the test group and returns its ID.
func (e groupEnv) subgroup(t *testing.T, name string) int64 {
	t.Helper()
	var made struct {
		ID int64 `json:"id"`
	}
	e.call(t, http.MethodPost, "/groups", map[string]any{"name": name, "path": name, "parent_id": e.id,
		"visibility": "private"}, &made, http.StatusCreated)
	return made.ID
}

// removeGroup removes the subgroup id for good: GitLab marks a group for
// deletion first, under another path, and takes a second call for one that
// is marked. An instance that lets nobody skip the wait keeps it, marked.
func (e groupEnv) removeGroup(t *testing.T, id int64) {
	t.Helper()
	at := "/groups/" + strconv.FormatInt(id, 10)
	e.call(t, http.MethodDelete, at, nil, nil, http.StatusAccepted, http.StatusNoContent, http.StatusNotFound)
	var left struct {
		FullPath string `json:"full_path"`
	}
	if e.call(t, http.MethodGet, at, nil, &left, http.StatusOK, http.StatusNotFound) == http.StatusNotFound {
		return
	}
	q := url.Values{"permanently_remove": {"true"}, "full_path": {left.FullPath}}
	if status := e.call(t, http.MethodDelete, at+"?"+q.Encode(), nil, nil, http.StatusAccepted,
		http.StatusNoContent, http.StatusNotFound, http.StatusBadRequest, http.StatusForbidden); status >=
		http.StatusBadRequest && status != http.StatusNotFound {
		t.Logf("GitLab removes %s after its waiting time: it answers %d to removing it now", left.FullPath, status)
	}
}

// fresh is a Host of a subgroup of its own, which goes when t ends: the
// contract's fresh owner.
func (e groupEnv) fresh(t *testing.T) *host {
	t.Helper()
	name := manualName + "-" + strings.ToLower(rand.Text()[:10])
	id := e.subgroup(t, name)
	t.Cleanup(func() { e.removeGroup(t, id) })
	return e.hostOf(t, e.group+"/"+name)
}

// setStatus reports a commit status, through the adapter: right after a
// project's first push GitLab may refuse one (#369).
func (e groupEnv) setStatus(t *testing.T, repo ports.Repository, commit, name, state string) {
	t.Helper()
	if err := e.hostOf(t, repo.Owner).SetCommitStatus(t.Context(), repo, commit,
		ports.CommitStatus{Context: name, State: state}); err != nil {
		t.Fatal(err)
	}
}

// release makes the release of tag at commit with one asset, as a release
// job does: a file in the generic package registry the release links.
func (e groupEnv) release(t *testing.T, repo ports.Repository, tag, commit, body, asset, content string) {
	t.Helper()
	at := e.ops.api.String() + projectPath(repo) + "/packages/generic/release/" + url.PathEscape(tag) + "/" +
		url.PathEscape(asset)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, at, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("uploading %s answered %d: %s", asset, resp.StatusCode, data)
	}
	e.call(t, http.MethodPost, projectPath(repo)+"/releases", map[string]any{"tag_name": tag, "name": tag,
		"ref": commit, "description": body, "assets": map[string]any{
			"links": []map[string]string{{"name": asset, "url": at, "link_type": "package"}}}}, nil, http.StatusCreated)
}

// noUnknownRole is why the unknown level's subtest skips on a real GitLab.
const noUnknownRole = "a level no adapter knows is a role GitLab doesn't have yet; the fake GitLab covers it " +
	"(TestGitHostContract299)"

// accounts is the AccountsEnv of the outside account the environment names,
// and the subtests that can't run.
func (e groupEnv) accounts() (contract.AccountsEnv, map[string]string) {
	cannot := map[string]string{"reads a level it does not know as administration": noUnknownRole}
	if e.outside == "" {
		const why = "THOPUS_GITLAB_OUTSIDE_LOGIN names no account outside the group, which this subtest needs"
		cannot["gives, reads back and removes an account's write access"] = why
		cannot["reads an administrator as one"] = why
	}
	return contract.AccountsEnv{
		// One account serves every subtest: each has a project of its own.
		Add: func(*testing.T, string) string { return e.outside },
		Administer: func(t *testing.T, repo ports.Repository, login string) {
			t.Helper()
			id, err := e.ops.userID(t.Context(), login)
			if err != nil {
				t.Fatal(err)
			}
			e.call(t, http.MethodPost, projectPath(repo)+"/members",
				map[string]any{"user_id": id, keyAccessLevel: accessMaintainer}, nil, http.StatusCreated)
		},
	}, cannot
}

// TestGitHostContractIntegration runs the GitHost contract on the test
// group. A check is a commit status an outside system reports, which
// GitLab lists with a job's.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestGitHostContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	accounts, cannot := e.accounts()
	contract.GitHost(t, contract.GitHostEnv{
		New:       func(t *testing.T) ports.GitHost { return e.fresh(t) },
		Login:     e.login,
		SetStatus: e.setStatus,
		Release:   e.release,
		Accounts:  accounts,
		RunsCI: func(t *testing.T, repo ports.Repository) bool {
			var project struct {
				Builds string `json:"builds_access_level"`
			}
			e.call(t, http.MethodGet, projectPath(repo), nil, &project, http.StatusOK)
			return project.Builds != "disabled"
		},
		Cannot: cannot,
	})
}

// TestIssuesContractIntegration runs the Issues and IssueComments contracts
// on the test group: labels whose scope is exclusive and dependencies that
// hold an issue open, which the free tier has neither of, included.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestIssuesContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	issues := func(t *testing.T) (ports.GitHost, ports.Issues) {
		h := e.fresh(t)
		return h, h
	}
	contract.Issues(t, contract.IssuesEnv{New: issues, Assignee: e.login})
	contract.IssueComments(t, contract.IssueCommentsEnv{New: issues})
	contract.IssueLabelHistory(t, contract.IssueCommentsEnv{New: issues})
}

// noRunnerTag is a tag no runner has: a job with it waits and sends no log.
const noRunnerTag = "thopus-contract-no-runner"

// TestCIContractIntegration runs the CI contract on the test group. The job
// that sent no log is one that waits for a runner nobody has.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestCIContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	const noJobRunners = "GitLab's runners take the jobs: the factory keeps none (ports.JobRunners)"
	contract.CI(t, contract.CIEnv{
		New: func(t *testing.T) (ports.GitHost, ports.CI) {
			h := e.fresh(t)
			return h, h
		},
		NoLog: waitingJob,
		Cannot: map[string]string{
			"lists the jobs that wait for a runner of their labels":                     noJobRunners,
			"registers a runner for one job, whose files hold its own credential alone": noJobRunners,
		},
	})
}

// waitingJob pushes a pipeline whose one job no runner takes, and returns
// that job's page once GitLab has made it.
func waitingJob(t *testing.T, gh ports.GitHost, repo ports.Repository) string {
	t.Helper()
	ctx, h := t.Context(), gh.(*host)
	head, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	pipeline := "waits:\n  tags: [" + noRunnerTag + "]\n  script: [echo never]\n"
	sha, err := h.PushDefaultBranch(ctx, repo, head, scaffold.Tree{gitlabEntry: {Data: []byte(pipeline)}}, nil,
		"Add a job no runner takes", manualAuthor())
	if err != nil {
		t.Fatal(err)
	}
	var page string
	await(t, 3*time.Minute, "GitLab makes the job", func() bool {
		runs, err := h.CommitRuns(ctx, repo, sha)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			var jobs []struct {
				WebURL string `json:"web_url"`
			}
			if _, err := h.call(ctx, "listing jobs", http.MethodGet, fmt.Sprintf("%s/pipelines/%d/jobs",
				projectPath(repo), run.ID), nil, &jobs, http.StatusOK); err != nil {
				t.Fatal(err)
			}
			if len(jobs) > 0 {
				page = jobs[0].WebURL
			}
		}
		return page != ""
	})
	return page
}

// await waits for done, at most for long, and fails t naming what.
func await(t *testing.T, long time.Duration, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(long); !done(); {
		if time.Now().After(end) {
			t.Fatalf("%s: not within %s", what, long)
		}
		integrationWait(5 * time.Second)
	}
}

func manualAuthor() ports.Signature {
	return ports.Signature{Name: "thopus manual", Email: "manual@example.com", When: time.Now()}
}

// noAgentToken is why the group's plan makes no agent's token, "" when it
// makes them.
func (e groupEnv) noAgentToken(t *testing.T) string {
	t.Helper()
	h := e.fresh(t)
	repo, err := h.EnsureRepository(t.Context(), "probe", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.EnsureAgentAccess(t.Context(), repo, "probe")
	if err == nil {
		return ""
	}
	return err.Error()
}

// TestAgentAccessContractIntegration runs the AgentAccess contract on the
// test group, the pushes going over Git as a sandbox's do. It skips on a
// plan without project access tokens, which TestAgentTokenRefusalIntegration
// is for.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestAgentAccessContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	if why := e.noAgentToken(t); why != "" {
		t.Skip(why)
	}
	contract.AgentAccess(t, contract.AgentAccessEnv{
		New: func(t *testing.T) (ports.GitHost, ports.AgentAccess) {
			h := e.fresh(t)
			return h, h
		},
		Push: func(t *testing.T, as ports.Credentials, repo ports.Repository, base, branch string,
			files scaffold.Tree) error {
			_, err := git.PushBranch(t.Context(), repo.CloneURL, &as, base, branch, files, nil, "By the agent",
				manualAuthor())
			return err
		},
	})
}

// TestTaskByOperatorContractIntegration takes an agent's work through GitLab
// as a Task does (#369): the agent's token pushes the branch, and GitLab
// refuses it the merge request and an approval; the operator, which may,
// opens it, approves its own and merges it by main's rule.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestTaskByOperatorContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	if why := e.noAgentToken(t); why != "" {
		t.Skip(why)
	}
	ctx, h := t.Context(), e.fresh(t)
	repo, err := h.EnsureRepository(ctx, "task", "")
	if err != nil {
		t.Fatal(err)
	}
	base, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"README.md": {Data: []byte("a\n")}}, "Scaffold",
		manualAuthor())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{StatusContexts: []string{"check"}}); err != nil {
		t.Fatal(err)
	}
	creds, err := h.EnsureAgentAccess(ctx, repo, "dev-1")
	if err != nil {
		t.Fatal(err)
	}
	head, err := git.PushBranch(ctx, repo.CloneURL, &creds, base, "task/a", scaffold.Tree{"a.txt": {Data: []byte("a\n")}},
		nil, "By the agent", manualAuthor())
	if err != nil {
		t.Fatal(err)
	}

	agent := *h
	agent.token = creds.Token
	_, err = agent.OpenPullRequest(ctx, repo, "task/a", ports.DefaultBranch, "A", "")
	refusedScope(t, "a merge request", err)
	if !h.OperatorOpensPullRequests() {
		t.Fatal("the adapter leaves opening the merge request to the agent")
	}
	pr, err := h.OpenPullRequest(ctx, repo, "task/a", ports.DefaultBranch, "A", "")
	if err != nil {
		t.Fatal(err)
	}
	refusedScope(t, "an approval", agent.ReviewPullRequest(ctx, repo, pr.Number, head, ports.ReviewApprove, ""))

	if err := h.ReviewPullRequest(ctx, repo, pr.Number, head, ports.ReviewApprove, "Fine."); err != nil {
		t.Fatalf("the operator's approval of its own merge request: %v", err)
	}
	reviews, err := h.PullRequestReviews(ctx, repo, pr.Number)
	if err != nil || len(reviews) != 1 || reviews[0].User != e.login {
		t.Fatalf("the approvals are %+v, %v; want %s's, whom the controller knows for the factory's", reviews, err, e.login)
	}
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "A", ""); err == nil {
		t.Fatal("main's rule let a merge through before its check passed")
	}
	e.setStatus(t, repo, head, "check", ports.CheckSuccess)
	await(t, 3*time.Minute, "GitLab calls the merge request mergeable", func() bool {
		return e.held(t, repo, pr.Number) == "mergeable"
	})
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "A", ""); err != nil {
		t.Fatal(err)
	}
	if merged, err := h.GetPullRequest(ctx, repo, pr.Number); err != nil || !merged.Merged {
		t.Fatalf("after the merge the merge request is %+v, %v", merged, err)
	}
	t.Logf("the agent pushed %s, and the operator %s opened, approved and merged !%d", head, e.login, pr.Number)
}

// refusedScope fails t unless err is GitLab's refusal of a token's scopes.
func refusedScope(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "insufficient_scope") {
		t.Errorf("%s with the agent's token = %v, want insufficient_scope", what, err)
		return
	}
	t.Logf("GitLab refuses the agent's token %s: %v", what, err)
}

// TestRegistryContractIntegration runs the Registry contract on the test
// group: a Go module is served from its project, and nothing is uploaded.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestRegistryContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	contract.Registry(t, contract.RegistryEnv{
		New: func(t *testing.T) (ports.GitHost, ports.Registry) {
			h := e.fresh(t)
			return h, h
		},
		ModulePath: func(repo ports.Repository) string { return repo.GoPrivate + "/" + repo.Name },
		NoUpload:   true,
	})
}

// hooks are the URLs of the webhooks at path, a group's or a project's, and
// whether GitLab lists them at all: a group on the free tier has none.
func (e groupEnv) hooks(t *testing.T, path string) (urls []string, listed bool) {
	t.Helper()
	var hooks []hookBody
	if e.call(t, http.MethodGet, path+"/hooks?per_page=100", nil, &hooks, http.StatusOK, http.StatusForbidden,
		http.StatusNotFound) != http.StatusOK {
		return nil, false
	}
	for _, h := range hooks {
		urls = append(urls, h.URL)
	}
	return urls, true
}

// TestEventsContractIntegration runs the Events contract on the test group.
// Its hook delivers to a listener on THOPUS_GITLAB_HOOK_PORT that the two
// public bases reach; without them only the hook's own subtest runs. Where
// the group has no webhooks (the free tier) the contract's owner's hook
// can't be, and a project's own takes its place.
//
//nolint:paralleltest // the contract suites share one test group's rate limit: they run in turn
func TestEventsContractIntegration(t *testing.T) {
	e := newGroupEnv(t)
	if _, listed := e.hooks(t, "/groups/"+url.PathEscape(e.group)); !listed {
		t.Log("the group has no webhooks, as on GitLab's free tier: each project gets its own")
		t.Run("ensures one hook in the project", e.projectHook)
		return
	}
	bases, port := strings.Fields(setting("THOPUS_GITLAB_HOOK_BASES")), setting("THOPUS_GITLAB_HOOK_PORT")
	cannot := map[string]string{}
	if len(bases) != 2 || port == "" {
		bases, port = []string{"https://example.com", "https://example.org"}, ""
		for _, name := range []string{"edits a hook whose URL changed", "takes a new secret",
			"delivers changes to issues, pull requests and statuses", "refuses a wrong signature"} {
			cannot[name] = "GitLab delivers only to an address it can reach: THOPUS_GITLAB_HOOK_BASES names two " +
				"public base URLs that forward to THOPUS_GITLAB_HOOK_PORT, where the suite listens"
		}
	}
	contract.Events(t, contract.EventsEnv{
		New: func(t *testing.T) ports.GitHost { return e.fresh(t) },
		Receiver: func(t *testing.T, _ ports.GitHost) contract.Receiver {
			rcv := contract.Receiver{Bases: [2]string{bases[0], bases[1]},
				Received: func() []contract.Delivery { return nil }}
			if port != "" {
				rcv.Received = listenOn(t, port, rcv.Bases).received
			}
			return rcv
		},
		Hooks: func(t *testing.T, h ports.GitHost) []string {
			urls, _ := e.hooks(t, "/groups/"+url.PathEscape(h.Repository("any").Owner))
			return urls
		},
		Cannot: cannot,
	})
}

// projectHook ensures a project's own webhook twice, and has GitLab deliver a
// new issue to it when the environment names a port that GitLab reaches.
func (e groupEnv) projectHook(t *testing.T) {
	h := e.fresh(t)
	repo, err := h.EnsureRepository(t.Context(), "hooked", "")
	if err != nil {
		t.Fatal(err)
	}
	base, port := "https://example.com", setting("THOPUS_GITLAB_HOOK_PORT")
	var heard *listener
	if bases := strings.Fields(setting("THOPUS_GITLAB_HOOK_BASES")); len(bases) == 2 && port != "" {
		base, heard = bases[0], listenOn(t, port, [2]string{bases[0], bases[1]})
	}
	hook := ports.EventHook{URL: base + "/git-events/contract", Secret: rand.Text(),
		Repositories: []string{repo.Name}}
	for i, want := range []bool{true, false} {
		if changed, err := h.EnsureEventHook(t.Context(), hook); err != nil || changed != want {
			t.Fatalf("EnsureEventHook() #%d = %t, %v; want %t", i+1, changed, err, want)
		}
	}
	if urls, _ := e.hooks(t, projectPath(repo)); len(urls) != 1 || !strings.HasPrefix(urls[0], hook.URL) {
		t.Errorf("the project's hooks = %q, want one to %s", urls, hook.URL)
	}
	if heard == nil {
		t.Log("no delivery was looked for: THOPUS_GITLAB_HOOK_BASES and THOPUS_GITLAB_HOOK_PORT name no address")
		return
	}
	issue, err := h.CreateIssue(t.Context(), repo, "An issue", "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 60 {
		for _, d := range heard.received() {
			event, err := h.ParseEvent(d.Header, d.Body, []byte(hook.Secret))
			if err != nil {
				t.Fatalf("a delivery to %s: %v", d.URL, err)
			}
			if _, err := h.ParseEvent(d.Header, d.Body, []byte(rand.Text())); !errors.Is(err, ports.ErrBadSignature) {
				t.Errorf("the delivery checked with another secret gave %v, want ErrBadSignature", err)
			}
			if event.Repository == repo.Name && event.Number == issue.Number {
				t.Logf("GitLab delivered issue #%d to %s, signed", issue.Number, d.URL)
				return
			}
		}
		integrationWait(time.Second)
	}
	t.Errorf("GitLab delivered no event of issue #%d within a minute", issue.Number)
}

// listenOn listens on port for what the public bases forward, until t ends.
// A delivery's URL is the base whose host it was sent to, not the local
// address it came in on.
func listenOn(t *testing.T, port string, bases [2]string) *listener {
	t.Helper()
	ln, err := net.Listen("tcp", net.JoinHostPort("", port))
	if err != nil {
		t.Fatal(err)
	}
	l := &listener{}
	l.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		host := cmp.Or(r.Header.Get("X-Forwarded-Host"), r.Host)
		sent := "http://" + host
		for _, base := range bases {
			if u, err := url.Parse(base); err == nil && strings.EqualFold(u.Host, host) {
				sent = u.Scheme + "://" + u.Host
			}
		}
		header := r.Header.Clone()
		l.mu.Lock()
		l.got = append(l.got, contract.Delivery{URL: sent + r.URL.RequestURI(), Header: header.Get, Body: body})
		l.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	_ = l.srv.Listener.Close()
	l.srv.Listener = ln
	l.srv.Start()
	t.Cleanup(l.srv.Close)
	return l
}
