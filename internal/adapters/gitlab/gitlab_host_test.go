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
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// groups numbers the groups the tests make, each host's own.
var groups atomic.Int64

const (
	hostLogin = "ada"
	hostToken = "glpat-ada"
)

// hostEnv builds the hosts under test on a fake GitLab.
type hostEnv struct {
	// New returns the host of a fresh group that holds no project.
	New func(t *testing.T) Host
	// SetStatus reports state for check context on commit, as a GitLab job
	// reports one.
	SetStatus func(t *testing.T, repo ports.Repository, commit, context, state string)
}

// newHostEnv is the hosts on gl, each in a group of its own.
func newHostEnv(gl *gitlabtest.Host) hostEnv {
	return hostEnv{
		New: func(t *testing.T) Host {
			t.Helper()
			group := fmt.Sprintf("group-%d", groups.Add(1))
			gl.AddGroup(group)
			h, err := (Client{}).Host(ports.Config{Kind: "gitlab", URL: gl.URL(), Owner: group,
				Credentials: ports.Credentials{Token: hostToken}})
			if err != nil {
				t.Fatal(err)
			}
			return h
		},
		SetStatus: func(t *testing.T, repo ports.Repository, commit, context, state string) {
			t.Helper()
			status := map[string]string{ports.CheckSuccess: "success", ports.CheckFailure: "failed",
				ports.CheckPending: "running"}[state]
			gl.SetStatus(repo.Owner+"/"+repo.Name, commit, context, status)
		},
	}
}

// #296: the instance's address is the GitProvider's url, gitlab.com only its
// default: on an instance under a path, as a self-managed GitLab may be,
// the GitLab adapter passes the GitHost, Issues and IssueComments
// contracts as at the root of its host.
func TestUnderAPath296(t *testing.T) {
	t.Parallel()
	gl := gitlabtest.NewHostUnder(t, "/gitlab", hostLogin, hostToken)
	contract.GitHost(t, gitHostEnv(gl))
	issues := func(t *testing.T) (ports.GitHost, ports.Issues) {
		h := newHostEnv(gl).New(t)
		return h, h
	}
	contract.Issues(t, contract.IssuesEnv{New: issues, Assignee: hostLogin})
	contract.IssueComments(t, contract.IssueCommentsEnv{New: issues})
	contract.IssueLabelHistory(t, contract.IssueCommentsEnv{New: issues})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// #296: the GitLab adapter passes the whole Issues contract, milestones
// included, and IssueComments'.
func TestIssuesContract296(t *testing.T) {
	t.Parallel()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	env := newHostEnv(gl)
	issues := func(t *testing.T) (ports.GitHost, ports.Issues) {
		h := env.New(t)
		return h, h
	}
	contract.Issues(t, contract.IssuesEnv{New: issues, Assignee: hostLogin})
	contract.IssueComments(t, contract.IssueCommentsEnv{New: issues})
	contract.IssueLabelHistory(t, contract.IssueCommentsEnv{New: issues})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// #296: a rule with checks and paths makes the project merge only a merge
// request whose pipeline passed.
func TestProtectBranchHoldsWhatGitLabCan296(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := newHostEnv(gl).New(t)
	repo, err := h.EnsureRepository(ctx, "rules", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{StatusContexts: []string{"check*"},
		ProtectedPaths: []string{"docs/"}}); err != nil {
		t.Fatal(err)
	}
}

// #296: an issue's dependencies are markers at the end of its description:
// GetIssue reads them off, EditIssueBody keeps them, and an issue whose
// dependency is open stays open.
func TestDependenciesOutliveAnEditedBody296(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := newHostEnv(gl).New(t)
	repo, err := h.EnsureRepository(ctx, "deps", "")
	if err != nil {
		t.Fatal(err)
	}
	blocker, err := h.CreateIssue(ctx, repo, "Blocker", "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := h.CreateIssue(ctx, repo, "Blocked", "The body.", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.AddIssueDependency(ctx, repo, blocked.Number, repo, blocker.Number); err != nil {
		t.Fatal(err)
	}
	if err := h.EditIssueBody(ctx, repo, blocked.Number, "A new body."); err != nil {
		t.Fatal(err)
	}
	got, err := h.GetIssue(ctx, repo, blocked.Number)
	if err != nil || got.Body != "A new body." {
		t.Errorf("GetIssue() = %+v, %v; want the new body, the markers read off", got, err)
	}
	if err := h.CloseIssue(ctx, repo, blocked.Number); !errors.Is(err, ports.ErrOpenDependencies) {
		t.Errorf("CloseIssue() after the body changed = %v, want ErrOpenDependencies: the edit kept the marker", err)
	}
	if err := h.AddIssueDependency(ctx, repo, blocked.Number, repo, blocker.Number+100); err == nil ||
		!strings.Contains(err.Error(), "no such issue") {
		t.Errorf("AddIssueDependency() on an issue that isn't there = %v, want it refused", err)
	}
}

// #296: the adapter takes gitlab.com when the GitProvider names no url, and
// refuses an address that is none.
func TestHostAddress296(t *testing.T) {
	t.Parallel()
	h, err := (Client{}).Host(ports.Config{Owner: "acme", Credentials: ports.Credentials{Token: "t"}})
	if err != nil {
		t.Fatal(err)
	}
	repo := h.Repository("shop")
	if repo.CloneURL != "https://gitlab.com/acme/shop.git" || repo.GoPrivate != "gitlab.com/acme" ||
		repo.NpmScope != "@acme" || repo.NpmRegistry != "https://gitlab.com/api/v4/packages/npm/" {
		t.Errorf("Repository() = %+v, want gitlab.com's", repo)
	}
	sub, err := (Client{}).Host(ports.Config{URL: "https://git.example.com/gitlab", Owner: "Acme/web",
		Credentials: ports.Credentials{Token: "t"}})
	if err != nil {
		t.Fatal(err)
	}
	if repo := sub.Repository("shop"); repo.CloneURL != "https://git.example.com/gitlab/Acme/web/shop.git" ||
		repo.NpmScope != "@acme" {
		t.Errorf("Repository() on a self-managed instance in a subgroup = %+v", repo)
	}
	for _, bad := range []ports.Config{{URL: "ftp://x", Owner: "a", Credentials: ports.Credentials{Token: "t"}},
		{Owner: "a"}, {Credentials: ports.Credentials{Token: "t"}}} {
		if _, err := (Client{}).Host(bad); err == nil {
			t.Errorf("Host(%+v) = nil error", bad)
		}
	}
}

// #296: the fake hands git no name a request could turn into an option or a
// path outside its own directories (CodeQL's command built from a request).
func TestFakeRefusesNamesGitWouldMisread296(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := newHostEnv(gl).New(t)
	if _, err := h.EnsureRepository(ctx, "../escape", ""); err == nil {
		t.Error("EnsureRepository(../escape) went through")
	}
	repo, err := h.EnsureRepository(ctx, "names", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"--upload-pack=x", "a/../b"} {
		if err := h.CreateBranch(ctx, repo, name, "main"); err == nil {
			t.Errorf("CreateBranch(%q) went through", name)
		}
		if has, err := h.HasBranch(ctx, repo, name); err != nil || has {
			t.Errorf("HasBranch(%q) = %v, %v", name, has, err)
		}
	}
}

// #296: GitLab counts a merge request's changes as a string, "1000+" past
// its limit; a count past 32 bits reads as none (CodeQL's conversion of an
// integer to a smaller type, into the Task's int32 status).
func TestMergeRequestChangesCount296(t *testing.T) {
	t.Parallel()
	for count, want := range map[string]int{"3": 3, "1000+": 1000, "": 0, "99999999999": 0} {
		if got := (mergeRequestBody{ChangesCount: count}).pullRequest().ChangedFiles; got != want {
			t.Errorf("changes_count %q read as %d, want %d", count, got, want)
		}
	}
}
