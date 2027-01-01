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
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// What GitHub itself answers a token that only reads (#362, #372): the
// token a job of this repository's own Actions gets, short-lived and of
// contents: read. On GitHub (.github/workflows/on-github.yml) runs these on
// each change to the adapter; without THOPUS_GITHUB_JOB_TOKEN they skip.
// They write nothing. The contract suites, which make and delete
// repositories, stay a person's (github_org_integration_test.go).

// jobHost is the Host of this repository's owner with the job's token, and
// this repository.
func jobHost(t *testing.T) (*host, ports.Repository) {
	t.Helper()
	token := os.Getenv("THOPUS_GITHUB_JOB_TOKEN")
	if token == "" {
		t.Skip("THOPUS_GITHUB_JOB_TOKEN not set: a job of On GitHub runs this with its own token")
	}
	owner, name, ok := strings.Cut(os.Getenv("GITHUB_REPOSITORY"), "/")
	if !ok {
		t.Fatal("GITHUB_REPOSITORY is not owner/name")
	}
	made, err := (Client{}).Host(ports.Config{Owner: owner, Credentials: ports.Credentials{Token: token}})
	if err != nil {
		t.Fatal(err)
	}
	h := made.(*host)
	return h, h.Repository(name)
}

// TestJobTokenAnswersIntegration372 asks GitHub what it answers for a
// repository that is missing or out of sight, as TestManualAnswersIntegration
// does with a person's token. github/github is GitHub's own source, private
// and known to be there.
func TestJobTokenAnswersIntegration372(t *testing.T) {
	t.Parallel()
	h, _ := jobHost(t)
	unseen := ports.Repository{Owner: "github", Name: "github", CloneURL: GitHubWebURL + "/github/github.git"}
	answersForRepositories(t, h, h.Repository("thopus-manual-no-such-repository"), unseen)
}

// jobReads is what the contract suites read, asked of this repository and the
// release its toolchain images are of.
type jobReads struct {
	h      *host
	repo   ports.Repository
	tag    string // the release's, vX.Y.Z
	commit string // of tag
}

const missingRef = "thopus-no-such-ref"

// jobRelease is the tag of the release to read: the one this commit names, or
// THOPUS_GITHUB_RELEASE, which On GitHub sets on the pull request that names
// a release still to be made (#896).
func jobRelease(t *testing.T) string {
	t.Helper()
	const own = "v" + model.ToolchainRelease
	tag := cmp.Or(os.Getenv("THOPUS_GITHUB_RELEASE"), own)
	if tag != own {
		t.Logf("reads %s; %s, which this commit names, is NOT tested", tag, own)
	}
	return tag
}

// TestJobTokenReadsIntegration362 runs on GitHub what the contract suites read.
func TestJobTokenReadsIntegration362(t *testing.T) {
	t.Parallel()
	h, repo := jobHost(t)
	tag := jobRelease(t)
	commit, err := h.GetTag(t.Context(), repo, tag)
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(commit) {
		t.Fatalf("GetTag(%s) = %q, %v; want its commit", tag, commit, err)
	}
	j := jobReads{h, repo, tag, commit}
	for name, reads := range map[string]func(*testing.T){
		"branches and tags":                    j.branches,
		"files, directories and missing paths": j.files,
		"a release and its asset":              j.release,
		"the source at a tag":                  j.source,
		"a merged pull request":                j.pullRequest,
		"issues":                               j.issues,
		"workflow runs":                        j.runs,
		"images":                               j.images,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reads(t)
		})
	}
}

func (j jobReads) branches(t *testing.T) {
	ctx := t.Context()
	if has, err := j.h.HasBranch(ctx, j.repo, ports.DefaultBranch); err != nil || !has {
		t.Errorf("HasBranch(main) = %v, %v", has, err)
	}
	if has, err := j.h.HasBranch(ctx, j.repo, missingRef); err != nil || has {
		t.Errorf("HasBranch() of a missing branch = %v, %v", has, err)
	}
	if got, err := j.h.GetTag(ctx, j.repo, missingRef); err != nil || got != "" {
		t.Errorf("GetTag() of a missing tag = %q, %v", got, err)
	}
	if tree, err := j.h.CommitTree(ctx, j.repo, j.commit); err != nil || len(tree) != 40 {
		t.Errorf("CommitTree(%s) = %q, %v", j.commit, tree, err)
	}
	if commits, err := j.h.History(ctx, j.repo, 3); err != nil || len(commits) != 3 {
		t.Errorf("History() = %d commits, %v; want 3", len(commits), err)
	}
}

func (j jobReads) files(t *testing.T) {
	ctx := t.Context()
	files, at, err := j.h.ReadFiles(ctx, j.repo, ports.DefaultBranch, []string{"go.mod", "hack/render/", missingRef, missingRef + "/"})
	if err != nil || len(at) != 40 {
		t.Fatalf("ReadFiles() at %q, %v", at, err)
	}
	if paths := files.Paths(); !slices.Contains(paths, "go.mod") || !slices.Contains(paths, "hack/render/main.go") ||
		slices.ContainsFunc(paths, func(p string) bool { return p != "go.mod" && !strings.HasPrefix(p, "hack/render/") }) {
		t.Errorf("ReadFiles() = %q, want go.mod and the files of hack/render/", paths)
	}
	if _, _, err := j.h.ReadFiles(ctx, j.repo, missingRef, []string{"go.mod"}); !errors.Is(err, ports.ErrBranchNotFound) {
		t.Errorf("ReadFiles() of a missing branch = %v, want ErrBranchNotFound", err)
	}
}

func (j jobReads) release(t *testing.T) {
	ctx := t.Context()
	rel, err := j.h.GetRelease(ctx, j.repo, j.tag)
	if err != nil || rel == nil {
		t.Fatalf("GetRelease(%s) = %v, %v", j.tag, rel, err)
	}
	i := slices.IndexFunc(rel.Assets, func(a ports.ReleaseAsset) bool { return a.Name == "SHA256SUMS" })
	if rel.Tag != j.tag || i < 0 {
		t.Fatalf("GetRelease(%s) = %+v, want its SHA256SUMS", j.tag, rel)
	}
	body, size, err := j.h.OpenReleaseAsset(ctx, j.repo, rel.Assets[i])
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || int64(len(data)) != size || !strings.Contains(string(data), "thopus-linux-amd64") {
		t.Errorf("SHA256SUMS is %d bytes of %d, %v: %s", len(data), size, err, data)
	}
	if rel, err := j.h.GetRelease(ctx, j.repo, missingRef); err != nil || rel != nil {
		t.Errorf("GetRelease() of a missing tag = %+v, %v; want none", rel, err)
	}
}

func (j jobReads) source(t *testing.T) {
	ctx := t.Context()
	var paths []string
	if err := j.h.ReadSource(ctx, j.repo, j.tag, func(f ports.SourceFile, _ io.Reader) error {
		paths = append(paths, f.Path)
		return nil
	}); err != nil || !slices.Contains(paths, "go.mod") {
		t.Errorf("ReadSource(%s) = %d files, %v; want go.mod among them", j.tag, len(paths), err)
	}
	if err := j.h.ReadSource(ctx, j.repo, missingRef, func(ports.SourceFile, io.Reader) error { return nil }); err == nil ||
		errors.Is(err, zip.ErrFormat) {
		t.Errorf("ReadSource() of a missing tag = %v, want GitHub's refusal", err)
	}
}

func (j jobReads) pullRequest(t *testing.T) {
	ctx := t.Context()
	const merged = 790 // "update minimatch and semver past their advisories"
	pr, err := j.h.GetPullRequest(ctx, j.repo, merged)
	if err != nil || !pr.Merged {
		t.Fatalf("GetPullRequest(%d) = %+v, %v; want it merged", merged, pr, err)
	}
	if files, err := j.h.PullRequestFiles(ctx, j.repo, merged); err != nil || len(files) == 0 {
		t.Errorf("PullRequestFiles(%d) = %q, %v", merged, files, err)
	}
	if commits, err := j.h.PullRequestCommits(ctx, j.repo, merged); err != nil || len(commits) == 0 {
		t.Errorf("PullRequestCommits(%d) = %v, %v", merged, commits, err)
	}
	if _, err := j.h.PullRequestReviews(ctx, j.repo, merged); err != nil {
		t.Errorf("PullRequestReviews(%d): %v", merged, err)
	}
	// Every number up to the newest is an issue's or a pull request's.
	if _, err := j.h.GetPullRequest(ctx, j.repo, 372); !errors.Is(err, ports.ErrPullRequestNotFound) {
		t.Errorf("GetPullRequest() of an issue = %v, want ErrPullRequestNotFound", err)
	}
	status, err := j.h.CombinedStatus(ctx, j.repo, pr.HeadSHA)
	if err != nil || status.State != ports.CheckSuccess || len(status.Contexts) == 0 {
		t.Errorf("CombinedStatus(%s) = %+v, %v; want its checks, passed", pr.HeadSHA, status, err)
	}
}

func (j jobReads) issues(t *testing.T) {
	ctx := t.Context()
	if issue, err := j.h.GetIssue(ctx, j.repo, 372); err != nil || !strings.Contains(issue.Title, "GitHub answers") {
		t.Errorf("GetIssue(372) = %+v, %v", issue, err)
	}
	if closed, err := j.h.ListClosedIssues(ctx, j.repo, 5); err != nil || len(closed) != 5 {
		t.Errorf("ListClosedIssues() = %d, %v; want 5", len(closed), err)
	}
	if _, err := j.h.OpenBlockers(ctx, j.repo, 372); err != nil {
		t.Errorf("OpenBlockers(372): %v", err)
	}
}

func (j jobReads) runs(t *testing.T) {
	if err := j.readRuns(t.Context()); err != nil {
		t.Error(err)
	}
}

// readRuns reads the release's run and its jobs, and what TagRuns makes of
// it. Release runs on the tag either way, but a push starts it only when the
// tag was pushed by hand: Cut a release starts it on the tag, and TagRuns
// leaves that run out (#1057). So that TagRuns always has real runs to find,
// it is also asked for main, which GitHub names where it names a tag: a
// release's commit was pushed there, however its tag was made.
func (j jobReads) readRuns(ctx context.Context) error {
	onTag, err := j.h.runs(ctx, j.repo, j.commit, url.Values{"branch": {j.tag}})
	if err != nil {
		return err
	}
	release := slices.IndexFunc(onTag, func(r ghRun) bool { return path.Base(r.Path) == "release.yml" })
	if release < 0 {
		return fmt.Errorf("the runs on %s are %+v; want Release's among them", j.tag, onTag)
	}
	if jobs, err := j.h.RunJobs(ctx, j.repo, onTag[release].ID); err != nil || len(jobs) == 0 {
		return fmt.Errorf("RunJobs(%d) = %v, %v; want Release's jobs", onTag[release].ID, jobs, err)
	}
	var pushed, got []int64
	for _, r := range onTag {
		if r.Event == eventPush {
			pushed = append(pushed, r.ID)
		}
	}
	runs, err := j.h.TagRuns(ctx, j.repo, j.tag, j.commit)
	for _, r := range runs {
		got = append(got, r.ID)
	}
	if err != nil || !slices.Equal(got, pushed) {
		return fmt.Errorf("TagRuns(%s) = %v, %v; want %v, those a push started", j.tag, got, err, pushed)
	}
	if runs, err := j.h.TagRuns(ctx, j.repo, ports.DefaultBranch, j.commit); err != nil || len(runs) == 0 {
		return fmt.Errorf("TagRuns(main) at %s = %v, %v; want the runs its push to main started", j.commit, runs, err)
	}
	return nil
}

func (j jobReads) images(t *testing.T) {
	ctx := t.Context()
	// The release's images are <owner>/<repository>/<name>, as the images
	// of a Unit in a folder are.
	held := j.repo
	held.Folder = "base"
	version := strings.TrimPrefix(j.tag, "v")
	if digest, err := j.h.ImageDigest(ctx, held, version); err != nil || !strings.HasPrefix(digest, "sha256:") {
		t.Errorf("ImageDigest(%s) = %q, %v", version, digest, err)
	}
	if digest, err := j.h.ImageDigest(ctx, held, missingRef); err != nil || digest != "" {
		t.Errorf("ImageDigest() of a missing tag = %q, %v; want none", digest, err)
	}
	digest, err := j.h.ImageDigest(ctx, j.h.Repository(missingRef), missingRef)
	t.Logf("ImageDigest() of a package that is not there = %q, %v", digest, err)
}
