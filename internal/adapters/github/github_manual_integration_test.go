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
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/oci/ocitest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// What the GitHub sitting of the manual kit (#361) asks of GitHub
// through the adapter, each asked of the fake GitHub too, so the two are held
// to the same thing. On GitHub they run on repositories the sitting made and
// GitHub's own runners have checked. They take THOPUS_GITHUB_ORG,
// THOPUS_GITHUB_TOKEN and THOPUS_GITHUB_URL as the contract suites do
// (github_org_integration_test.go), leave the organization's repositories
// alone, and are no part of make test-github, which empties it. One also takes
// THOPUS_GITHUB_UNSEEN, owner/name of a private repository the token can't see.

// What the sitting has made before it runs a test here.
const (
	manualGoRepo       = "thopus-manual-go"
	manualOperatorRepo = "thopus-manual-operator" // its release manualTag holds an image archive
	manualTag          = "v0.1.0"
)

// gitAnswer is the HTTP status the host answers Git's first request to repo,
// with token as its password, or without a credential for no token.
func gitAnswer(t *testing.T, h *host, repo ports.Repository, token string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, repo.CloneURL+"/info/refs?service=git-upload-pack", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.SetBasicAuth(h.creds.Username, token)
	}
	resp, err := h.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// apiAnswer is the HTTP status the host's API answers for repo.
func apiAnswer(t *testing.T, h *host, repo ports.Repository) int {
	t.Helper()
	status, _, err := h.do(t.Context(), http.MethodGet, h.repoPath(repo), nil)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

// answersForRepositories states what ports.ErrGitCredentialRefused rests on
// (#319, #372): with a credential the host takes, a repository it doesn't
// have and one the credential can't see are both 404, which History calls
// missing; a credential the host refuses is 401, which History calls refused.
// The API answers the same two, by which EnsureRepository makes a repository
// for a 404 alone. Git without a credential gets 401 for either repository.
func answersForRepositories(t *testing.T, h *host, missing, unseen ports.Repository) {
	t.Helper()
	wrong := *h
	wrong.creds.Token = rand.Text()
	for _, tc := range []struct {
		what   string
		h      *host
		repo   ports.Repository
		status int
		err    error
	}{
		{"a repository the host does not have", h, missing, http.StatusNotFound, ports.ErrRepositoryNotFound},
		{"a private repository the token can't see", h, unseen, http.StatusNotFound, ports.ErrRepositoryNotFound},
		{"a token the host refuses", &wrong, missing, http.StatusUnauthorized, ports.ErrGitCredentialRefused},
	} {
		status := gitAnswer(t, tc.h, tc.repo, tc.h.creds.Token)
		_, err := tc.h.History(t.Context(), tc.repo, 1)
		t.Logf("%s: HTTP %d, which History reads as: %v", tc.what, status, err)
		if api := apiAnswer(t, tc.h, tc.repo); api != tc.status {
			t.Errorf("%s: the API answers HTTP %d, want %d", tc.what, api, tc.status)
		}
		if status != tc.status {
			t.Errorf("%s: HTTP %d, want %d", tc.what, status, tc.status)
		}
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: History() = %v, want %v", tc.what, err, tc.err)
		}
	}
	for _, repo := range []ports.Repository{missing, unseen} {
		if status := gitAnswer(t, h, repo, ""); status != http.StatusUnauthorized {
			t.Errorf("%s/%s without a credential: HTTP %d, want %d", repo.Owner, repo.Name, status, http.StatusUnauthorized)
		}
		if _, err := git.History(t.Context(), repo.CloneURL, nil, 1); !errors.Is(err, ports.ErrGitCredentialRefused) {
			t.Errorf("%s/%s without a credential: History() = %v, want %v", repo.Owner, repo.Name, err,
				ports.ErrGitCredentialRefused)
		}
	}
}

// TestAnswersForRepositories372 asks the fake GitHub, the token an
// installation's that reaches one of two repositories.
func TestAnswersForRepositories372(t *testing.T) {
	t.Parallel()
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	secret, _ := agentsSecret(gh, "acme", agentPermissions())
	made, err := (Client{HTTP: gh.Client()}).Host(ports.Config{URL: gh.URL(), Owner: "acme", Secret: secret,
		Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	h := made.(*host)
	seen, err := h.EnsureRepository(t.Context(), "seen", "")
	if err != nil {
		t.Fatal(err)
	}
	unseen, err := h.EnsureRepository(t.Context(), "unseen", "")
	if err != nil {
		t.Fatal(err)
	}
	creds, err := h.EnsureReadAccess(t.Context(), []ports.Repository{seen}, "reader")
	if err != nil {
		t.Fatal(err)
	}
	reader := *h
	reader.creds.Token = creds.Token
	answersForRepositories(t, &reader, h.Repository("no-such-repository"), unseen)
}

// TestManualAnswersIntegration asks GitHub itself.
func TestManualAnswersIntegration(t *testing.T) {
	t.Parallel()
	e := newOrgEnv(t)
	owner, name, ok := strings.Cut(os.Getenv("THOPUS_GITHUB_UNSEEN"), "/")
	if !ok {
		t.Skip("THOPUS_GITHUB_UNSEEN not set: owner/name of a private repository the token can't see")
	}
	elsewhere := e.config(nil)
	elsewhere.Owner = owner
	other, err := (Client{}).Host(elsewhere)
	if err != nil {
		t.Fatal(err)
	}
	answersForRepositories(t, e.ops, e.ops.Repository("thopus-manual-no-such-repository"), other.Repository(name))
}

// requiredCheck is the check a Standard's workflow reports, and its pattern
// in the rule the operator puts on main.
const (
	requiredCheck        = "check"
	requiredCheckPattern = "check*"
)

// gatesMerges states what a Unit's main relies on (#369): under the rule the
// operator sets, a pull request merges only once its required check, run by
// the host's CI, has passed, and never when it failed. ran waits until the
// CI has reported the check on commit, which should pass or not.
func gatesMerges(t *testing.T, h ports.GitHost, repo ports.Repository,
	ran func(t *testing.T, commit string, pass bool)) {
	t.Helper()
	ctx := t.Context()
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{
		StatusContexts: []string{requiredCheckPattern}, ProtectedPaths: []string{".github/"}}); err != nil {
		t.Fatal(err)
	}
	base, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	run := fmt.Sprintf("%d", time.Now().UnixNano())
	author := ports.Signature{Name: "thopus manual", Email: "manual@example.com", When: time.Now()}
	open := func(branch, title string, files scaffold.Tree) (ports.PullRequest, string) {
		t.Helper()
		sha, err := h.PushBranch(ctx, repo, base, branch, files, nil, title, author)
		if err != nil {
			t.Fatal(err)
		}
		pr, err := h.OpenPullRequest(ctx, repo, branch, ports.DefaultBranch, title, "By the GitHub sitting of #361.")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %s/pull/%d", title, repo.WebURL, pr.Number)
		return pr, sha
	}
	good, goodSHA := open("manual/passes-"+run, "Passes its check",
		scaffold.Tree{"notes.txt": {Data: []byte("sitting " + run + "\n")}})
	bad, badSHA := open("manual/fails-"+run, "Fails its check",
		scaffold.Tree{"broken_test.go": {Data: []byte("package main\n\nthis does not compile\n")}})

	refused := func(pr ports.PullRequest, sha, when string) {
		t.Helper()
		err := h.MergePullRequest(ctx, repo, pr.Number, sha, "Merge", "")
		if err == nil {
			t.Fatalf("pull request %d merged %s", pr.Number, when)
		}
		// Refused by the rule, not by a merge the host could not make yet.
		if !strings.Contains(err.Error(), "refused by the rule") {
			t.Errorf("pull request %d %s: %v; want the rule's refusal", pr.Number, when, err)
		}
		t.Logf("pull request %d %s: %v", pr.Number, when, err)
	}
	refused(good, goodSHA, "before its check has passed")
	ran(t, badSHA, false)
	refused(bad, badSHA, "after its check failed")
	ran(t, goodSHA, true)
	if err := h.MergePullRequest(ctx, repo, good.Number, goodSHA, "Passes its check", ""); err != nil {
		t.Fatalf("pull request %d after its check passed: %v", good.Number, err)
	}
	if merged, err := h.GetPullRequest(ctx, repo, good.Number); err != nil || !merged.Merged {
		t.Errorf("GetPullRequest(%d) = %+v, %v; want it merged", good.Number, merged, err)
	}
	t.Logf("pull request %d merged after its check passed", good.Number)
	if err := h.ClosePullRequest(ctx, repo, bad.Number); err != nil {
		t.Error(err)
	}
}

// TestGatesMerges369 runs it on the fake GitHub, which reports the check runs.
func TestGatesMerges369(t *testing.T) {
	t.Parallel()
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	h := registryHost(t, gh, "acme", ports.Packages{})
	repo, err := h.EnsureRepository(t.Context(), "gate", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.PushInitialCommit(t.Context(), repo, scaffold.Tree{shopReadme: {Data: []byte("gate\n")}}, "Scaffold",
		ports.Signature{Name: "Ada", Email: "ada@example.com", When: time.Now()}); err != nil {
		t.Fatal(err)
	}
	gatesMerges(t, h, repo, func(_ *testing.T, commit string, pass bool) {
		conclusion := ports.CheckFailure
		if pass {
			conclusion = ports.CheckSuccess
		}
		gh.AddCheckRun(repo.Owner, repo.Name, commit, requiredCheck, "completed", conclusion)
	})
}

// TestManualGateIntegration runs it on GitHub, whose own runners run the
// check of a repository rendered from go-cli and go-standard.
func TestManualGateIntegration(t *testing.T) {
	t.Parallel()
	e := newOrgEnv(t)
	repo := e.ops.Repository(manualGoRepo)
	gatesMerges(t, e.ops, repo, func(t *testing.T, commit string, pass bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Minute)
		for time.Now().Before(deadline) {
			got, err := e.ops.CombinedStatus(t.Context(), repo, commit)
			if err != nil {
				t.Fatal(err)
			}
			switch state := got.Contexts[requiredCheck]; {
			case state == "" || state == ports.CheckPending:
				time.Sleep(10 * time.Second)
			case (state == ports.CheckSuccess) != pass:
				t.Fatalf("the check of %s says %s: %s", commit, state, got.URL)
			default:
				t.Logf("the check of %s says %s: %s", commit, state, got.URL)
				return
			}
		}
		t.Fatalf("no result of the check on %s within 20 minutes: %+v", commit, checksOn(e.ops, repo, commit))
	})
}

// checksOn is what the checks on commit say, for a message.
func checksOn(h *host, repo ports.Repository, commit string) map[string]string {
	status, _ := h.CombinedStatus(context.Background(), repo, commit)
	return status.Contexts
}

// publishesArchive states what a release run is read for (#375): the
// operator pushes the image archive the run attached to tag's release under
// the tag, and reads back the digest it pushed, which it returns.
func publishesArchive(t *testing.T, h ports.Provider, repo ports.Repository, tag string) string {
	t.Helper()
	image, err := h.PublishImage(t.Context(), repo, tag)
	if err != nil {
		t.Fatal(err)
	}
	if image.Outcome != ports.ImagePublished {
		t.Fatalf("PublishImage() = %+v, want it published", image)
	}
	held, err := h.ImageDigest(t.Context(), repo, tag)
	if err != nil || held != image.Digest {
		t.Fatalf("ImageDigest() = %q, %v; want %s", held, err, image.Digest)
	}
	t.Logf("pushed %s:%s@%s for %s", image.Repository, tag, held, strings.Join(image.Platforms, ", "))
	return held
}

// TestPublishesArchive375 runs it on the fake GitHub.
func TestPublishesArchive375(t *testing.T) {
	t.Parallel()
	archive, digest := ocitest.TwoPlatforms(t)
	r := newReleased(t, ports.Packages{}, scaffold.Tree{shopReadme: {Data: []byte("hello\n")}})
	r.gh.AddReleaseAsset("acme", "orders", releasedTag, "orders-"+releasedTag+".oci.tar", archive)
	if got := publishesArchive(t, r.h, r.repo, releasedTag); got != digest {
		t.Errorf("published %s, want %s", got, digest)
	}
}

// TestManualPublishIntegration pushes the archive GitHub's runner built to
// GitHub's container registry: the operator's, or that of the repository
// THOPUS_GITHUB_IMAGE_REPOSITORY names (hack/on-github.sh).
func TestManualPublishIntegration(t *testing.T) {
	t.Parallel()
	e := newOrgEnv(t)
	publishesArchive(t, e.ops, e.ops.Repository(cmp.Or(os.Getenv("THOPUS_GITHUB_IMAGE_REPOSITORY"), manualOperatorRepo)), manualTag)
}
