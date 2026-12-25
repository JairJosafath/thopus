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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The GitLab half of #369 on repositories rendered as the operator renders
// them (hack/render), pushed, protected, merged and released through the
// adapter: what GitLab CI and GitLab's own rules do with them is what no
// fake can say. make test-gitlab runs them with the contract suites, and
// the GitLab sitting (#361) one at a time. gitlab_group_integration_test.go
// lists the environment.

// pipelineTime is how long a pipeline may take: a free runner, the
// toolchain image's download and the whole make check.
const pipelineTime = 30 * time.Minute

// units is the Host of the subgroup the rendered repositories are in: the
// one THOPUS_GITLAB_KEEP names, made once and left, or one of t's own.
func (e groupEnv) units(t *testing.T) *host {
	t.Helper()
	if e.keep == "" {
		return e.fresh(t)
	}
	if !strings.HasPrefix(e.keep, manualName) {
		t.Fatalf("THOPUS_GITLAB_KEEP is %q: it starts with %s", e.keep, manualName)
	}
	full := e.group + "/" + e.keep
	if e.call(t, http.MethodGet, "/groups/"+url.PathEscape(full), nil, nil, http.StatusOK, http.StatusNotFound) ==
		http.StatusNotFound {
		e.subgroup(t, e.keep)
	}
	return e.hostOf(t, full)
}

// render renders a Unit into out with hack/render, as the operator scaffolds
// one for a GitLab host.
func render(t *testing.T, out string, args ...string) {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	args = append([]string{"run", "./hack/render", "-out", out, "-ci", model.CIGitLabCI}, args...)
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = root
	// The credential is the test's own alone.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "THOPUS_GITLAB_TOKEN=") })
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("hack/render: %v: %s", err, said)
	}
}

// goUnit is the arguments of a Go command line Unit.
func goUnit(name string, more ...string) []string {
	return slices.Concat([]string{"-type", "cli", "-unit", name}, more,
		[]string{"Framework=go-cli", "Standard=go-standard", "Deployment=" + model.DeploymentHostRelease})
}

// scaffolded is the project name holding what the renders make, with main
// protected as the operator protects it. One an earlier test made is taken
// as it is.
func scaffolded(t *testing.T, h *host, name string, renders ...[]string) ports.Repository {
	t.Helper()
	ctx := t.Context()
	repo, err := h.EnsureRepository(ctx, name, "Made by thopus' manual checks; it may go")
	if err != nil {
		t.Fatal(err)
	}
	head, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if head == "" {
		out := filepath.Join(t.TempDir(), name)
		for _, args := range renders {
			render(t, out, args...)
		}
		files, err := scaffold.ReadTree(os.DirFS(out))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.PushInitialCommit(ctx, repo, files, "Scaffold "+name, manualAuthor()); err != nil {
			t.Fatal(err)
		}
		t.Logf("pushed %d rendered files to %s", len(files), repo.WebURL)
	}
	ci, err := model.CIByName(model.CIGitLabCI)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{StatusContexts: ci.CheckContexts,
		ProtectedPaths: model.AgentProtectedPaths(ci, nil)}); err != nil {
		t.Fatal(err)
	}
	return repo
}

const cliProject = manualName + "-cli"

// TestUnitGateIntegration covers #369: the scaffolded pipeline takes in the
// templates' files (include: local), its check runs on a merge request, and
// GitLab and the adapter both hold the merge until it passed, and hold it to
// the head it is asked for.
//
//nolint:paralleltest // it shares the kept subgroup's projects with the others
func TestUnitGateIntegration(t *testing.T) {
	e := newGroupEnv(t)
	h := e.units(t)
	ctx := t.Context()
	repo := scaffolded(t, h, cliProject, goUnit(cliProject))

	var lint struct {
		Valid    bool     `json:"valid"`
		Errors   []string `json:"errors"`
		Includes []struct {
			Type     string `json:"type"`
			Location string `json:"location"`
		} `json:"includes"`
	}
	e.call(t, http.MethodGet, projectPath(repo)+"/ci/lint", nil, &lint, http.StatusOK)
	taken := make([]string, 0, len(lint.Includes))
	for _, i := range lint.Includes {
		taken = append(taken, i.Location)
	}
	if !lint.Valid || !slices.ContainsFunc(taken, func(f string) bool { return strings.HasSuffix(f, "/check.yaml") }) {
		t.Fatalf("GitLab reads the pipeline as valid=%t %q, taking in %q; want .gitlab/workflows/check.yaml",
			lint.Valid, lint.Errors, taken)
	}
	t.Logf("include: local takes in %s", strings.Join(taken, ", "))

	base, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	branch := "task/" + base[:8]
	push := func(text string) string {
		t.Helper()
		sha, err := h.PushBranch(ctx, repo, base, branch, scaffold.Tree{"manual.txt": {Data: []byte(text + "\n")}}, nil,
			"Add manual.txt", manualAuthor())
		if err != nil {
			t.Fatal(err)
		}
		return sha
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	old := push("first, " + stamp)
	pr, err := h.OpenPullRequest(ctx, repo, branch, ports.DefaultBranch, "Add manual.txt", "A manual check.")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("opened %s", pr.URL)
	head := push("second, " + stamp)
	await(t, 2*time.Minute, "GitLab sees the branch's new head", func() bool {
		pr, err = h.GetPullRequest(ctx, repo, pr.Number)
		if err != nil {
			t.Fatal(err)
		}
		return pr.HeadSHA == head
	})

	why := e.held(t, repo, pr.Number)
	a, err := h.tryMerge(ctx, repo, pr.Number, head, "Add manual.txt", "")
	if err == nil || a.status != http.StatusMethodNotAllowed {
		t.Fatalf("GitLab answered HTTP %d (%v) to a merge before the check passed, want 405", a.status, err)
	}
	t.Logf("GitLab holds the merge before the check passed: HTTP %d, %s", a.status, why)
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "Add manual.txt", ""); err == nil ||
		!strings.Contains(err.Error(), "has passed on") {
		t.Fatalf("MergePullRequest() before the check passed = %v, want its rule's refusal", err)
	} else {
		t.Logf("the adapter holds it too: %v", err)
	}

	began := time.Now()
	await(t, pipelineTime, "the check passes", func() bool {
		status, err := h.CombinedStatus(ctx, repo, head)
		if err != nil {
			t.Fatal(err)
		}
		if state := status.Contexts["check"]; state == ports.CheckFailure || state == ports.CheckError {
			t.Fatalf("the check is %s: %s/-/commit/%s/pipelines", state, repo.WebURL, head)
		}
		return status.Contexts["check"] == ports.CheckSuccess
	})
	t.Logf("GitLab CI ran the check on %s, green after %s", head, time.Since(began).Round(time.Second))
	await(t, 5*time.Minute, "GitLab calls the merge request mergeable", func() bool {
		return e.held(t, repo, pr.Number) == "mergeable"
	})

	a, err = h.tryMerge(ctx, repo, pr.Number, old, "Add manual.txt", "")
	if err == nil || a.status != http.StatusConflict {
		t.Fatalf("GitLab answered HTTP %d (%v) to a merge at the older head, want 409", a.status, err)
	}
	t.Logf("a merge at a head that moved is refused: %v", err)
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "Add manual.txt", ""); err != nil {
		t.Fatal(err)
	}
	merged, err := h.GetPullRequest(ctx, repo, pr.Number)
	if err != nil || !merged.Merged {
		t.Fatalf("after the merge the merge request is %+v, %v", merged, err)
	}
	t.Logf("merged as %s", merged.MergeCommit)
}

// held is GitLab's word for why merge request number can't merge now
// (detailed_merge_status), once it has looked: "mergeable" when it can.
func (e groupEnv) held(t *testing.T, repo ports.Repository, number int) string {
	t.Helper()
	var m struct {
		Status string `json:"detailed_merge_status"`
	}
	await(t, 2*time.Minute, "GitLab tests the merge request", func() bool {
		e.call(t, http.MethodGet, mergeRequestPath(repo, number), nil, &m, http.StatusOK)
		return !slices.Contains([]string{"", "unchecked", "checking", "preparing", "approvals_syncing"}, m.Status)
	})
	return m.Status
}

// tagged makes the first free tag <prefix>N on main, waits for its pipeline
// and returns the tag. It fails t unless job passed.
func tagged(t *testing.T, h *host, repo ports.Repository, prefix string, from int, job string) string {
	t.Helper()
	ctx := t.Context()
	head, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	tag := ""
	for n := from; tag == ""; n++ {
		at, err := h.GetTag(ctx, repo, prefix+fmt.Sprint(n))
		if err != nil {
			t.Fatal(err)
		}
		if at == "" {
			tag = prefix + fmt.Sprint(n)
		}
	}
	if err := h.CreateTag(ctx, repo, tag, head, "Release "+tag); err != nil {
		t.Fatal(err)
	}
	var run ports.WorkflowRun
	await(t, pipelineTime, "the pipeline of "+tag+" ends", func() bool {
		runs, err := h.TagRuns(ctx, repo, tag, head)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) > 0 {
			run = runs[0]
		}
		return run.Status == runCompleted
	})
	var jobs []statusBody
	if _, err := h.call(ctx, "listing jobs", http.MethodGet, fmt.Sprintf("%s/pipelines/%d/jobs", projectPath(repo),
		run.ID), nil, &jobs, http.StatusOK); err != nil {
		t.Fatal(err)
	}
	passed := false
	for _, j := range jobs {
		t.Logf("job %s of %s: %s", j.Name, tag, j.Status)
		passed = passed || j.Name == job && j.Status == glSuccess
		if j.Status == glFailed {
			trace, err := h.CheckLog(ctx, repo, "/-/jobs/"+strconv.FormatInt(j.ID, 10))
			t.Logf("the end of its log (%v):\n%s", err, trace[max(0, len(trace)-6000):])
		}
	}
	if !passed {
		t.Fatalf("no job %s passed for %s: %s", job, tag, run.URL)
	}
	return tag
}

// released reads the release of tag and one of its files, and fails t
// unless it holds unit's binaries and nothing of others.
func released(t *testing.T, h *host, repo ports.Repository, tag, unit string) {
	t.Helper()
	ctx := t.Context()
	rel, err := h.GetRelease(ctx, repo, tag)
	if err != nil {
		t.Fatal(err)
	}
	if rel == nil {
		t.Fatalf("%s has no release", tag)
	}
	var sums *ports.ReleaseAsset
	for i, a := range rel.Assets {
		t.Logf("release %s has %s, %d bytes", tag, a.Name, a.Size)
		if a.Name == "SHA256SUMS" {
			sums = &rel.Assets[i]
		} else if !strings.HasPrefix(a.Name, unit+"_") || a.Size == 0 {
			t.Errorf("release %s has %s of %d bytes, want only the files of %s", tag, a.Name, a.Size, unit)
		}
	}
	if sums == nil || len(rel.Assets) < 2 {
		t.Fatalf("release %s has %d files, want SHA256SUMS and the binaries it sums", tag, len(rel.Assets))
	}
	body, _, err := h.OpenReleaseAsset(ctx, repo, *sums)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range rel.Assets {
		if a.Name != sums.Name && !strings.Contains(string(data), a.Name) {
			t.Errorf("SHA256SUMS of %s, read back through the adapter, doesn't sum %s", tag, a.Name)
		}
	}
}

// TestUnitReleaseIntegration covers #369: a version tag runs the release
// job, whose own token makes the release and uploads its files as packages.
//
//nolint:paralleltest // it shares the kept subgroup's projects with the others
func TestUnitReleaseIntegration(t *testing.T) {
	e := newGroupEnv(t)
	h := e.units(t)
	repo := scaffolded(t, h, cliProject, goUnit(cliProject))
	released(t, h, repo, tagged(t, h, repo, "v0.1.", 0, "release"), cliProject)
}

// TestUnitFolderReleaseIntegration covers #748: in a repository two Units
// share, the tag cli/v1.2.3 puts the files of cli/ on its release, and none
// of the other Unit's.
//
//nolint:paralleltest // it shares the kept subgroup's projects with the others
func TestUnitFolderReleaseIntegration(t *testing.T) {
	e := newGroupEnv(t)
	h := e.units(t)
	repo := scaffolded(t, h, manualName+"-shop", goUnit(manualName+"-orders", "-path", "cli"),
		goUnit(manualName+"-tool", "-path", "tool"))
	released(t, h, repo, tagged(t, h, repo, "cli/v1.2.", 3, "release"), manualName+"-orders")
}

// TestUnitImageIntegration covers #369: a version tag builds the image with
// Docker-in-Docker and pushes it to the project's container registry, for
// both platforms.
//
//nolint:paralleltest // it shares the kept subgroup's projects with the others
func TestUnitImageIntegration(t *testing.T) {
	e := newGroupEnv(t)
	h := e.units(t)
	const name = manualName + "-service"
	repo := scaffolded(t, h, name, []string{"-type", "service", "-unit", name, "Framework=python-fastapi",
		"Standard=python-standard", "Deployment=k8s-manifests"})
	tag := tagged(t, h, repo, "v0.1.", 0, "build-image")
	digest, err := h.ImageDigest(t.Context(), repo, tag)
	if err != nil || digest == "" {
		t.Fatalf("ImageDigest(%s) = %q, %v; want the image the job pushed", tag, digest, err)
	}
	// Copied to a registry in this process, as a deploy to one elsewhere
	// copies it, and read there.
	reg := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(reg.Close)
	if err := h.CopyImage(t.Context(), repo, digest, ports.ImageRegistry{Host: strings.TrimPrefix(reg.URL, "http://"),
		Insecure: true}, "copy", tag); err != nil {
		t.Fatal(err)
	}
	platforms := platformsAt(t, reg.URL+"/v2/copy/manifests/"+digest)
	for _, want := range []string{"linux/amd64", "linux/arm64"} {
		if !slices.Contains(platforms, want) {
			t.Errorf("the image %s is for %q, want %s too", digest, platforms, want)
		}
	}
	t.Logf("the project's registry has %s:%s, %s, for %s", repo.Name, tag, digest, strings.Join(platforms, ", "))
}

// platformsAt lists the platforms of the image index at address.
func platformsAt(t *testing.T, address string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var index struct {
		Manifests []struct {
			Platform struct {
				OS   string `json:"os"`
				Arch string `json:"architecture"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&index); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range index.Manifests {
		if m.Platform.OS != "" && m.Platform.OS != "unknown" {
			out = append(out, m.Platform.OS+"/"+m.Platform.Arch)
		}
	}
	return out
}

// TestAgentTokenRefusalIntegration covers #751: a plan without project
// access tokens refuses the agents' credential, and the error, which the
// Task's status repeats, says what GitLab answered and what it needs.
//
//nolint:paralleltest // it shares the test group's rate limit with the others
func TestAgentTokenRefusalIntegration(t *testing.T) {
	e := newGroupEnv(t)
	h := e.fresh(t)
	repo, err := h.EnsureRepository(t.Context(), "agents", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.EnsureAgentAccess(t.Context(), repo, "dev-1")
	if err == nil {
		t.Skip("this plan makes project access tokens, so nothing is refused: only a group on a plan without " +
			"them (gitlab.com's free tier) can show it")
	}
	var unavailable *ports.AgentAccessUnavailable
	if !errors.As(err, &unavailable) || unavailable.Reason != ReasonNeedsProjectAccessTokens {
		t.Fatalf("EnsureAgentAccess() = %v, want AgentAccessUnavailable, %s", err, ReasonNeedsProjectAccessTokens)
	}
	for _, want := range []string{"HTTP 40", "gitlab.com from Premium", repo.Owner + "/" + repo.Name} {
		if !strings.Contains(unavailable.Message, want) {
			t.Errorf("the message %q lacks %q", unavailable.Message, want)
		}
	}
	t.Logf("%s: %s", unavailable.Reason, unavailable.Message)
}
