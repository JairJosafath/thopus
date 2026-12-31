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

package github

import (
	"bytes"
	"cmp"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The six contract suites against a real organization on github.com or a
// GitHub Enterprise Server (#82): make test-github runs them, a person with
// a test organization starts it, and no pull request waits for it. Agents
// never hold a GitHub credential, so without THOPUS_GITHUB_ORG every test
// here skips, as the default host's integration tests do without their host.
//
// GitHub makes no organization through its API, so every subtest runs in
// the one THOPUS_GITHUB_ORG names: it must hold no repository when a subtest
// starts (the contract's "fresh owner"), and each subtest deletes every
// repository of the organization when it ends, and every hook it made.
// Use an organization of its own for this, never one that holds real work.
//
// The environment, which docs/dev/maintainer.md lists too:
//
//	THOPUS_GITHUB_ORG          the test organization (required)
//	THOPUS_GITHUB_TOKEN        the operator's token: a classic token with repo,
//	                           workflow, delete_repo and admin:org_hook (required)
//	THOPUS_GITHUB_URL          an Enterprise Server's address; github.com without it
//	THOPUS_GITHUB_APP_ID       the agents' App, installed on the organization:
//	THOPUS_GITHUB_APP_KEY_FILE its private key's PEM file (without both,
//	                           the AgentAccess suite skips)
//	THOPUS_GITHUB_APP_INSTALLATION_ID  the installation, where it is known
//	THOPUS_GITHUB_OUTSIDE_LOGIN  an account outside the organization, and
//	THOPUS_GITHUB_OUTSIDE_TOKEN  its token (repo scope), which accepts the
//	                           invitations (without both, the account subtests skip)
//	THOPUS_GITHUB_HOOK_BASES   two public base URLs, space-separated, that both
//	THOPUS_GITHUB_HOOK_PORT    forward to this local port, where the Events
//	                           suite listens (without both, only "ensures one
//	                           hook" runs)

// orgEnv is the test organization and the operator's credential.
type orgEnv struct {
	url, org string
	token    string
	login    string
	ops      *host
}

// newOrgEnv reads the test organization from the environment, skipping t
// when there is none.
func newOrgEnv(t *testing.T) orgEnv {
	t.Helper()
	org := os.Getenv("THOPUS_GITHUB_ORG")
	if org == "" {
		t.Skip("THOPUS_GITHUB_ORG not set: make test-github runs against a test organization a person names")
	}
	token := os.Getenv("THOPUS_GITHUB_TOKEN")
	if token == "" {
		t.Fatal("THOPUS_GITHUB_ORG is set but THOPUS_GITHUB_TOKEN is not")
	}
	e := orgEnv{url: os.Getenv("THOPUS_GITHUB_URL"), org: org, token: token}
	h, err := (Client{}).Host(e.config(nil))
	if err != nil {
		t.Fatal(err)
	}
	e.ops = h.(*host)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if e.login, err = e.ops.tokenUser(ctx); err != nil {
		t.Fatal(err)
	}
	return e
}

// config is the GitProvider's config of the test organization, with the
// Secret's other keys.
func (e orgEnv) config(secret map[string][]byte) ports.Config {
	return ports.Config{URL: e.url, Owner: e.org, Credentials: ports.Credentials{Token: e.token}, Secret: secret}
}

// call sends one API call as the operator and decodes its answer into out,
// failing t unless it answered one of want.
func (e orgEnv) call(t *testing.T, method, path string, body, out any, want ...int) {
	t.Helper()
	callAs(t, e.ops, e.token, method, path, body, out, want...)
}

func callAs(t *testing.T, h *host, token, method, path string, body, out any, want ...int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	status, data, err := h.doAs(ctx, token, method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(want, status) {
		t.Fatalf("%s %s answered %d: %s", method, path, status, data)
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

// repos are the names of the organization's repositories, at most 100.
func (e orgEnv) repos(t *testing.T) []string {
	t.Helper()
	var listed []struct {
		Name string `json:"name"`
	}
	e.call(t, http.MethodGet, "/orgs/"+url.PathEscape(e.org)+"/repos?per_page=100", nil, &listed, http.StatusOK)
	names := make([]string, 0, len(listed))
	for _, r := range listed {
		names = append(names, r.Name)
	}
	return names
}

// fresh fails t unless the organization holds no repository, and deletes
// every one it holds when t ends: the contract's fresh owner, in the one
// organization GitHub lets a test have.
func (e orgEnv) fresh(t *testing.T) {
	t.Helper()
	if held := e.repos(t); len(held) > 0 {
		t.Fatalf("the test organization %s holds repositories %q: make test-github needs one that holds none "+
			"(a run cut short leaves its own; delete them)", e.org, held)
	}
	t.Cleanup(func() {
		for _, name := range e.repos(t) {
			e.call(t, http.MethodDelete, "/repos/"+url.PathEscape(e.org)+"/"+url.PathEscape(name), nil, nil,
				http.StatusNoContent, http.StatusNotFound)
		}
	})
}

// host is a fresh Host of the test organization.
func (e orgEnv) host(t *testing.T, secret map[string][]byte) Host {
	t.Helper()
	e.fresh(t)
	h, err := (Client{}).Host(e.config(secret))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestGitHostContractIntegration runs the GitHost contract on the test
// organization. A check is a commit status, which any token may set (a
// check run only an App may), and the adapter reads both as one list. A
// release is made as the release run makes one.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestGitHostContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	accounts, cannot := e.accounts()
	contract.GitHost(t, contract.GitHostEnv{
		New:   func(t *testing.T) ports.GitHost { return e.host(t, nil) },
		Login: e.login,
		SetStatus: func(t *testing.T, repo ports.Repository, commit, context, state string) {
			e.call(t, http.MethodPost, e.ops.repoPath(repo)+"/statuses/"+commit,
				map[string]string{"state": state, "context": context}, nil, http.StatusCreated)
		},
		Release:  e.release,
		Accounts: accounts,
		RunsCI: func(t *testing.T, repo ports.Repository) bool {
			var now struct {
				Enabled bool `json:"enabled"`
			}
			e.call(t, http.MethodGet, e.ops.repoPath(repo)+"/actions/permissions", nil, &now, http.StatusOK)
			return now.Enabled
		},
		Cannot: cannot,
	})
}

// release makes the release of tag at commit with one asset, as a release
// run does: the release, then the asset at its upload_url.
func (e orgEnv) release(t *testing.T, repo ports.Repository, tag, commit, body, asset, content string) {
	t.Helper()
	var made struct {
		UploadURL string `json:"upload_url"`
	}
	e.call(t, http.MethodPost, e.ops.repoPath(repo)+"/releases",
		map[string]any{"tag_name": tag, "target_commitish": commit, "name": tag, "body": body}, &made,
		http.StatusCreated)
	upload, _, _ := strings.Cut(made.UploadURL, "{")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upload+"?name="+url.QueryEscape(asset),
		strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("uploading %s answered %d: %s", asset, resp.StatusCode, data)
	}
}

// noOutsider is why the account subtests skip without an outside account.
const noOutsider = "GitHub makes no account through its API: THOPUS_GITHUB_OUTSIDE_LOGIN and " +
	"THOPUS_GITHUB_OUTSIDE_TOKEN name one outside the organization, which these subtests need"

// noCustomRole is why the unknown level's subtest skips on a real organization.
const noCustomRole = "a level no adapter knows is a custom repository role, which only an organization on " +
	"GitHub Enterprise Cloud has; the fake GitHub covers it (TestGitHostContract)"

// accounts is the AccountsEnv of an outside account the environment names,
// whose invitations its own token accepts, and the subtests that can't run.
func (e orgEnv) accounts() (contract.AccountsEnv, map[string]string) {
	cannot := map[string]string{"reads a level it does not know as administration": noCustomRole}
	login, token := os.Getenv("THOPUS_GITHUB_OUTSIDE_LOGIN"), os.Getenv("THOPUS_GITHUB_OUTSIDE_TOKEN")
	if login == "" || token == "" {
		cannot["gives, reads back and removes an account's write access"] = noOutsider
		cannot["reads an administrator as one"] = noOutsider
		return contract.AccountsEnv{}, cannot
	}
	accept := func(t *testing.T, repo ports.Repository, login string) {
		t.Helper()
		var invitations []struct {
			ID         int64 `json:"id"`
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		}
		callAs(t, e.ops, token, http.MethodGet, "/user/repository_invitations?per_page=100", nil, &invitations,
			http.StatusOK)
		for _, inv := range invitations {
			if strings.EqualFold(inv.Repository.FullName, repo.Owner+"/"+repo.Name) {
				callAs(t, e.ops, token, http.MethodPatch, fmt.Sprintf("/user/repository_invitations/%d", inv.ID),
					nil, nil, http.StatusNoContent)
				return
			}
		}
		t.Fatalf("%s has no invitation to %s/%s to accept", login, repo.Owner, repo.Name)
	}
	return contract.AccountsEnv{
		// One account serves every subtest: each has a repository of its
		// own, which the account has no access to before it is given.
		Add: func(*testing.T, string) string { return login },
		Administer: func(t *testing.T, repo ports.Repository, login string) {
			t.Helper()
			e.call(t, http.MethodPut, e.ops.repoPath(repo)+"/collaborators/"+url.PathEscape(login),
				map[string]string{"permission": "admin"}, nil, http.StatusCreated, http.StatusNoContent)
			accept(t, repo, login)
		},
		Accept: accept,
	}, cannot
}

// TestIssuesContractIntegration runs the Issues contract on the test
// organization, the operator's own account the assignee.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestIssuesContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	contract.Issues(t, contract.IssuesEnv{
		New: func(t *testing.T) (ports.GitHost, ports.Issues) {
			h := e.host(t, nil)
			return h, h
		},
		Assignee: e.login,
	})
}

// noRunnerLabel is a label no runner has: a job that runs on it waits,
// queued, and sends no log.
const noRunnerLabel = "thopus-contract-no-runner"

// TestCIContractIntegration runs the CI contract on the test organization.
// The job that sent no log is one queued for a runner nobody has.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestCIContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	contract.CI(t, contract.CIEnv{
		New: func(t *testing.T) (ports.GitHost, ports.CI) {
			h := e.host(t, nil)
			return h, h
		},
		NoLog: e.queuedJob,
		Cannot: map[string]string{
			"lists the jobs that wait for a runner of their labels":                     noJobRunners,
			"registers a runner for one job, whose files hold its own credential alone": noJobRunners,
		},
	})
}

// queuedJob pushes a workflow whose one job runs on a label no runner has,
// and returns the page of that job once GitHub has queued it.
func (e orgEnv) queuedJob(t *testing.T, h ports.GitHost, repo ports.Repository) string {
	t.Helper()
	ctx := t.Context()
	head, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	workflow := "name: waits\non: push\njobs:\n  waits:\n    runs-on: " + noRunnerLabel + "\n" +
		"    steps:\n      - run: echo never\n"
	sha, err := h.PushDefaultBranch(ctx, repo, head, scaffold.Tree{".github/workflows/waits.yaml": {
		Data: []byte(workflow)}}, nil, "Add a job no runner takes", ports.Signature{Name: "thopus contract",
		Email: "contract@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		var runs struct {
			Runs []struct {
				ID int64 `json:"id"`
			} `json:"workflow_runs"`
		}
		e.call(t, http.MethodGet, e.ops.repoPath(repo)+"/actions/runs?head_sha="+sha, nil, &runs, http.StatusOK)
		for _, run := range runs.Runs {
			var jobs struct {
				Jobs []struct {
					HTMLURL string `json:"html_url"`
				} `json:"jobs"`
			}
			e.call(t, http.MethodGet, fmt.Sprintf("%s/actions/runs/%d/jobs", e.ops.repoPath(repo), run.ID), nil,
				&jobs, http.StatusOK)
			if len(jobs.Jobs) > 0 && strings.Contains(jobs.Jobs[0].HTMLURL, "/job/") {
				return jobs.Jobs[0].HTMLURL
			}
		}
		time.Sleep(5 * time.Second)
	}
	t.Fatalf("GitHub queued no job of %s at %s within 3 minutes", repo.Name, sha)
	return ""
}

// TestAgentAccessContractIntegration runs the AgentAccess contract on the
// test organization, the agents' App the environment names minting the
// credentials and the pushes going over Git as a sandbox's do.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestAgentAccessContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	id, keyFile := os.Getenv("THOPUS_GITHUB_APP_ID"), os.Getenv("THOPUS_GITHUB_APP_KEY_FILE")
	if id == "" || keyFile == "" {
		t.Skip("THOPUS_GITHUB_APP_ID and THOPUS_GITHUB_APP_KEY_FILE not set: the agents' App mints the credentials")
	}
	key, err := os.ReadFile(keyFile) //nolint:gosec // a file the person running the test names
	if err != nil {
		t.Fatal(err)
	}
	secret := map[string][]byte{model.GitHubSecretAppID: []byte(id), model.GitHubSecretPrivateKey: key}
	if installation := os.Getenv("THOPUS_GITHUB_APP_INSTALLATION_ID"); installation != "" {
		secret[model.GitHubSecretInstallationID] = []byte(installation)
	}
	contract.AgentAccess(t, contract.AgentAccessEnv{
		New: func(t *testing.T) (ports.GitHost, ports.AgentAccess) {
			h := e.host(t, secret)
			return h, h
		},
		Push: func(_ *testing.T, as ports.Credentials, repo ports.Repository, base, branch string,
			files scaffold.Tree) error {
			return pushAs(as, repo, base, branch, files)
		},
		Cannot: map[string]string{},
	})
}

// TestRegistryContractIntegration runs the Registry contract on the test
// organization: a Go module is served from its repository, whose path it
// takes, and nothing is uploaded.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestRegistryContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	contract.Registry(t, contract.RegistryEnv{
		New: func(t *testing.T) (ports.GitHost, ports.Registry) {
			h := e.host(t, nil)
			return h, h
		},
		ModulePath: func(repo ports.Repository) string { return repo.GoPrivate + "/" + repo.Name },
		NoUpload:   true,
		Cannot:     map[string]string{},
	})
}

// noReceiver is why the delivery subtests skip without a public receiver.
const noReceiver = "GitHub delivers only to an address it can reach: THOPUS_GITHUB_HOOK_BASES names two public " +
	"base URLs that forward to THOPUS_GITHUB_HOOK_PORT, where the suite listens"

// TestEventsContractIntegration runs the Events contract on the test
// organization. Its hook delivers to a listener on THOPUS_GITHUB_HOOK_PORT
// that the two public bases reach; without them, only the hook's own
// subtest runs, its URLs on example.com and example.org.
//
//nolint:paralleltest // the contract suites share one test organization's repositories: they run in turn
func TestEventsContractIntegration(t *testing.T) {
	e := newOrgEnv(t)
	bases, port := strings.Fields(os.Getenv("THOPUS_GITHUB_HOOK_BASES")), os.Getenv("THOPUS_GITHUB_HOOK_PORT")
	cannot := map[string]string{}
	if len(bases) != 2 || port == "" {
		bases = []string{"https://example.com", "https://example.org"}
		port = ""
		for _, name := range []string{"edits a hook whose URL changed", "takes a new secret",
			"delivers changes to issues, pull requests and statuses", "refuses a wrong signature"} {
			cannot[name] = noReceiver
		}
	}
	contract.Events(t, contract.EventsEnv{
		New: func(t *testing.T) ports.GitHost {
			h := e.host(t, nil)
			e.noHooks(t)
			return h
		},
		Receiver: func(t *testing.T, _ ports.GitHost) contract.Receiver {
			rcv := contract.Receiver{Bases: [2]string{bases[0], bases[1]}}
			rcv.Received = func() []contract.Delivery { return nil }
			if port != "" {
				rcv.Received = publicListener(t, port, rcv.Bases)
			}
			return rcv
		},
		Hooks: func(t *testing.T, _ ports.GitHost) []string {
			hooks := e.hooks(t)
			urls := make([]string, 0, len(hooks))
			for _, hook := range hooks {
				urls = append(urls, hook.URL)
			}
			return urls
		},
		Cannot: cannot,
	})
}

// orgHook is one of the organization's webhooks.
type orgHook struct {
	ID  int64
	URL string
}

func (e orgEnv) hooks(t *testing.T) []orgHook {
	t.Helper()
	var listed []struct {
		ID     int64 `json:"id"`
		Config struct {
			URL string `json:"url"`
		} `json:"config"`
	}
	e.call(t, http.MethodGet, "/orgs/"+url.PathEscape(e.org)+"/hooks?per_page=100", nil, &listed, http.StatusOK)
	hooks := make([]orgHook, 0, len(listed))
	for _, h := range listed {
		hooks = append(hooks, orgHook{ID: h.ID, URL: h.Config.URL})
	}
	return hooks
}

// noHooks fails t unless the organization has no webhook, and deletes
// every one it has when t ends.
func (e orgEnv) noHooks(t *testing.T) {
	t.Helper()
	if held := e.hooks(t); len(held) > 0 {
		t.Fatalf("the test organization %s has webhooks %+v: the Events contract needs one with none", e.org, held)
	}
	t.Cleanup(func() {
		for _, hook := range e.hooks(t) {
			e.call(t, http.MethodDelete, fmt.Sprintf("/orgs/%s/hooks/%d", url.PathEscape(e.org), hook.ID), nil, nil,
				http.StatusNoContent, http.StatusNotFound)
		}
	})
}

// publicListener listens on port for what the public bases forward, until
// t ends, and returns what arrived. A delivery's URL is the base whose host
// it was sent to, as GitHub sent it, not the local address it came in on.
func publicListener(t *testing.T, port string, bases [2]string) func() []contract.Delivery {
	t.Helper()
	ln, err := net.Listen("tcp", net.JoinHostPort("", port))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []contract.Delivery
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			host := cmp.Or(r.Header.Get("X-Forwarded-Host"), r.Host)
			sent := "http://" + host
			for _, base := range bases {
				if u, err := url.Parse(base); err == nil && strings.EqualFold(u.Host, host) {
					sent = u.Scheme + "://" + u.Host
				}
			}
			header := r.Header.Clone()
			mu.Lock()
			got = append(got, contract.Delivery{URL: sent + r.URL.RequestURI(), Header: header.Get,
				Body: bytes.Clone(body)})
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return func() []contract.Delivery {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// TestOrgHarness82 covers #82: make test-github's own code, run against the
// fake GitHub as if it were a test organization. Agents never reach a real
// one, so this is where a mistake in finding, emptying and naming the
// organization shows before a person spends a run on it. The suites that
// need what only a real GitHub does (Actions running a workflow, a
// release's upload host) run on a real organization alone.
//
//nolint:paralleltest // t.Setenv names the fake organization; its last subtest checks what the suites before it left
func TestOrgHarness82(t *testing.T) {
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("thopus-test")
	appID, installation := gh.AddApp("thopus-agents", "thopus-test", &agentsKey().PublicKey, agentPermissions())
	key := filepath.Join(t.TempDir(), "agents.pem")
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(agentsKey())}), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THOPUS_GITHUB_ORG", "thopus-test")
	t.Setenv("THOPUS_GITHUB_TOKEN", hostToken)
	t.Setenv("THOPUS_GITHUB_URL", gh.URL())
	t.Setenv("THOPUS_GITHUB_APP_ID", strconv.FormatInt(appID, 10))
	t.Setenv("THOPUS_GITHUB_APP_KEY_FILE", key)
	t.Setenv("THOPUS_GITHUB_APP_INSTALLATION_ID", strconv.FormatInt(installation, 10))
	// The fake delivers to the hook's URL itself, so two local names of one
	// free port stand in for the two public bases.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	t.Setenv("THOPUS_GITHUB_HOOK_BASES", "http://127.0.0.1:"+port+" http://localhost:"+port)
	t.Setenv("THOPUS_GITHUB_HOOK_PORT", port)

	t.Run("Issues", TestIssuesContractIntegration)
	t.Run("Registry", TestRegistryContractIntegration)
	t.Run("AgentAccess", TestAgentAccessContractIntegration)
	t.Run("Events", TestEventsContractIntegration)

	t.Run("the suites leave the organization without repositories or hooks", func(t *testing.T) {
		e := newOrgEnv(t)
		if held := e.repos(t); len(held) != 0 {
			t.Errorf("the suites left %q in the organization", held)
		}
		if hooks := e.hooks(t); len(hooks) != 0 {
			t.Errorf("the suites left the hooks %+v", hooks)
		}
	})
	if calls := gh.Unserved(); len(calls) > 0 {
		t.Errorf("make test-github made calls the fake GitHub doesn't serve: %q", calls)
	}
}
