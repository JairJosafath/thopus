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

package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/memory"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

var testAuthor = ports.Signature{Name: "Test", Email: "test@example.com", When: time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)}

// bareRepo creates an empty bare repository and returns its path, usable as a URL.
func bareRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo.git")
	if _, err := git.PlainInitWithOptions(dir, &git.PlainInitOptions{
		Bare:        true,
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName(ports.DefaultBranch)},
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// templateRepo makes a template repository with v1.0.0 tagged on the first commit
// and one more commit on main after it. It returns the path and the first commit.
func templateRepo(t *testing.T) (string, string) {
	t.Helper()
	ctx := context.Background()
	dir := bareRepo(t)
	first, err := PushInitialCommit(ctx, dir, nil, scaffold.Tree{
		"README.md.tmpl":   {Data: []byte("# {{ .Unit }}\n")},
		"scripts/setup.sh": {Data: []byte("#!/bin/sh\necho hi\n"), Executable: true},
		".thopus/x.json":   {Data: []byte("{}")},
	}, "Template v1", testAuthor)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTag("v1.0.0", plumbing.NewHash(first), nil); err != nil {
		t.Fatal(err)
	}

	// A later commit on main, which a pinned fetch must not see.
	clone := t.TempDir()
	local, err := git.PlainClone(clone, false, &git.CloneOptions{URL: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "README.md.tmpl"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt, _ := local.Worktree()
	if _, err := wt.Add("README.md.tmpl"); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "Test", Email: "test@example.com", When: testAuthor.When.Add(time.Hour)}
	if _, err := wt.Commit("After v1", &git.CommitOptions{Author: sig}); err != nil {
		t.Fatal(err)
	}
	if err := local.Push(&git.PushOptions{}); err != nil {
		t.Fatal(err)
	}
	return dir, first
}

func TestFetchTemplate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, first := templateRepo(t)
	client := Client{}

	for _, ref := range []string{"v1.0.0", first} {
		t.Run("pinned to "+ref[:6], func(t *testing.T) {
			t.Parallel()
			tree, err := client.FetchTemplate(ctx, dir, ref, "", nil)
			if err != nil {
				t.Fatalf("FetchTemplate() error = %v", err)
			}
			if got := string(tree["README.md.tmpl"].Data); got != "# {{ .Unit }}\n" {
				t.Errorf("README.md.tmpl = %q, want the file at the pinned ref", got)
			}
			if !tree["scripts/setup.sh"].Executable {
				t.Error("scripts/setup.sh lost its executable bit")
			}
			if _, ok := tree[".thopus/x.json"]; !ok {
				t.Error(".thopus/ should be fetched; the renderer decides what to copy")
			}
			for p := range tree {
				if strings.HasPrefix(p, ".git/") {
					t.Errorf("tree contains %s", p)
				}
			}
		})
	}

	for _, tt := range []struct{ ref, want string }{
		{"main", "is a branch"},
		{"v9.9.9", "not found"},
		{strings.Repeat("a", 40), "not found"},
	} {
		t.Run("rejects "+tt.ref[:4], func(t *testing.T) {
			t.Parallel()
			_, err := client.FetchTemplate(ctx, dir, tt.ref, "", nil)
			if !errors.Is(err, ports.ErrUnpinnedRef) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("FetchTemplate(%q) error = %v, want ErrUnpinnedRef containing %q", tt.ref, err, tt.want)
			}
		})
	}
}

// #35: a template in a subdirectory of a repository that holds other files,
// non-Markdown ones and a CLAUDE.md, is read alone, at the pinned ref, by
// paths relative to it; a path the ref doesn't have fails permanently, naming
// the path and the ref.
func TestFetchTemplatePath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := bareRepo(t)
	first, err := PushInitialCommit(ctx, dir, nil, scaffold.Tree{
		"CLAUDE.md":                       {Data: []byte("# church-ops\n")},
		"model/system.yaml":               {Data: []byte("kind: Problem\n")},
		"domains/ops/README.md":           {Data: []byte("# Ops\n")},
		"domains/ops/glossary/members.md": {Data: []byte("# Members\n")},
	}, "church-ops v1", testAuthor)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTag("v1.0.0", plumbing.NewHash(first), nil); err != nil {
		t.Fatal(err)
	}

	for _, ref := range []string{"v1.0.0", first} {
		t.Run("pinned to "+ref[:6], func(t *testing.T) {
			t.Parallel()
			tree, err := Client{}.FetchTemplate(ctx, dir, ref, "domains/ops", nil)
			if err != nil {
				t.Fatalf("FetchTemplate() error = %v", err)
			}
			if got, want := tree.Paths(), []string{"README.md", "glossary/members.md"}; !slices.Equal(got, want) {
				t.Errorf("FetchTemplate(domains/ops) paths = %v, want %v", got, want)
			}
			if got := string(tree["README.md"].Data); got != "# Ops\n" {
				t.Errorf("README.md = %q, want the subdirectory's", got)
			}
		})
	}

	for _, path := range []string{"domains/billing", "CLAUDE.md", "domains/op"} {
		t.Run("rejects "+path, func(t *testing.T) {
			t.Parallel()
			_, err := Client{}.FetchTemplate(ctx, dir, "v1.0.0", path, nil)
			if !errors.Is(err, ports.ErrTemplatePathNotFound) || !strings.Contains(err.Error(), path) ||
				!strings.Contains(err.Error(), "v1.0.0") {
				t.Errorf("FetchTemplate(%q) error = %v, want ErrTemplatePathNotFound naming the path and the ref",
					path, err)
			}
		})
	}
}

// #816: at a commit, a host that can sends the template's folder and not the
// rest of the repository, whose history and files would fill the operator's
// memory. What comes is what a clone gives; and a commit that no branch or tag
// reaches is refused though the host would send it, as GitHub does with one
// of a fork.
func TestFetchFolder816(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, first := templateRepo(t)
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: remoteName, URLs: []string{dir}}).
		List(&git.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fetchFolder(ctx, dir, refs, plumbing.NewHash(first), "", nil); !errors.Is(err, errNoPartialFetch) {
		t.Fatalf("a host that sends no part: error = %v", err)
	}
	cloned, err := Client{}.FetchTemplate(ctx, dir, first, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, setting := range []string{"uploadpack.allowFilter", "uploadpack.allowAnySHA1InWant"} {
		//nolint:gosec // the test's own repository
		if out, err := exec.Command("git", "-C", dir, "config", setting, "true").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	tree, err := fetchFolder(ctx, dir, refs, plumbing.NewHash(first), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tree, cloned) {
		t.Errorf("fetchFolder() = %v, want the clone's %v", tree, cloned)
	}
	part, err := fetchFolder(ctx, dir, refs, plumbing.NewHash(first), "scripts", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (scaffold.Tree{"setup.sh": cloned["scripts/setup.sh"]}); !reflect.DeepEqual(part, want) {
		t.Errorf("fetchFolder(scripts) = %v, want %v", part, want)
	}
	if _, err := (Client{}).FetchTemplate(ctx, dir, first, "nothing", nil); !errors.Is(err, ports.ErrTemplatePathNotFound) {
		t.Errorf("a folder that isn't there: error = %v", err)
	}

	// A commit on no branch and no tag, as somebody's fork has.
	was, err := repo.CommitObject(plumbing.NewHash(first))
	if err != nil {
		t.Fatal(err)
	}
	was.Message, was.ParentHashes = "Of a fork", nil
	stray := repo.Storer.NewEncodedObject()
	if err := was.Encode(stray); err != nil {
		t.Fatal(err)
	}
	fork, err := repo.Storer.SetEncodedObject(stray)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (Client{}).FetchTemplate(ctx, dir, fork.String(), "", nil); !errors.Is(err, ports.ErrUnpinnedRef) {
		t.Errorf("a commit no branch or tag reaches: error = %v, want ErrUnpinnedRef", err)
	}
}

// A template's version is a commit of the repository's own: one that only a pull or
// merge request's ref holds, or none, is refused by a host that sends any commit
// asked for and by one that sends whole branches alone; and a host that can't be
// reached is no refusal, so the caller tries again.
func TestFetchTemplateOfItsOwnRepository(t *testing.T) {
	t.Parallel()
	for name, settings := range map[string][]string{
		"a host that sends any commit":     {"uploadpack.allowFilter", "uploadpack.allowAnySHA1InWant"},
		"a host that sends whole branches": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			dir, first := templateRepo(t)
			for _, setting := range settings {
				//nolint:gosec // the test's own repository
				if out, err := exec.Command("git", "-C", dir, "config", setting, "true").CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
			repo, err := git.PlainOpen(dir)
			if err != nil {
				t.Fatal(err)
			}
			was, err := repo.CommitObject(plumbing.NewHash(first))
			if err != nil {
				t.Fatal(err)
			}
			for _, ref := range []plumbing.ReferenceName{"", "refs/pull/1/head", "refs/merge-requests/1/head"} {
				was.Message = "Proposed at " + ref.String()
				object := repo.Storer.NewEncodedObject()
				if err := was.Encode(object); err != nil {
					t.Fatal(err)
				}
				commit, err := repo.Storer.SetEncodedObject(object)
				if err != nil {
					t.Fatal(err)
				}
				if ref != "" {
					if err := repo.Storer.SetReference(plumbing.NewHashReference(ref, commit)); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := (Client{}).FetchTemplate(ctx, dir, commit.String(), "", nil); !errors.Is(err, ports.ErrUnpinnedRef) {
					t.Errorf("a commit on %q alone: error = %v, want ErrUnpinnedRef", ref, err)
				}
			}
			if _, err := (Client{}).FetchTemplate(ctx, dir, first, "", nil); err != nil {
				t.Errorf("a commit of main's history: error = %v", err)
			}
			if _, err := (Client{}).FetchTemplate(ctx, dir+"-gone", first, "", nil); err == nil ||
				errors.Is(err, ports.ErrUnpinnedRef) {
				t.Errorf("a host that isn't there: error = %v, want one that a retry may clear", err)
			}
		})
	}
}

// A commit reachable only from a tag, such as a release cut from a branch that
// has since been deleted, is still a valid pin.
func TestFetchTemplateTaggedCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, _ := templateRepo(t)
	clone := t.TempDir()
	local, err := git.PlainClone(clone, false, &git.CloneOptions{URL: dir})
	if err != nil {
		t.Fatal(err)
	}
	wt, _ := local.Worktree()
	if err := wt.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName("release"), Create: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "README.md.tmpl"), []byte("# release\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md.tmpl"); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "Test", Email: "test@example.com", When: testAuthor.When.Add(2 * time.Hour)}
	release, err := wt.Commit("Release", &git.CommitOptions{Author: sig})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := local.CreateTag("v2.0.0", release, nil); err != nil {
		t.Fatal(err)
	}
	// Only the tag is pushed; no branch on the remote holds the commit.
	if err := local.Push(&git.PushOptions{RefSpecs: []config.RefSpec{"refs/tags/v2.0.0:refs/tags/v2.0.0"}}); err != nil {
		t.Fatal(err)
	}

	tree, err := Client{}.FetchTemplate(ctx, dir, release.String(), "", nil)
	if err != nil {
		t.Fatalf("FetchTemplate() error = %v", err)
	}
	if got := string(tree["README.md.tmpl"].Data); got != "# release\n" {
		t.Errorf("README.md.tmpl = %q, want the file at the tagged commit", got)
	}
}

// #268: History of a repository the host doesn't have is
// ports.ErrRepositoryNotFound, as the ports' fake gives.
func TestHistoryOfAMissingRepository268(t *testing.T) {
	t.Parallel()
	_, err := History(context.Background(), filepath.Join(t.TempDir(), "missing.git"), nil, 2)
	if !errors.Is(err, ports.ErrRepositoryNotFound) {
		t.Errorf("History() of a missing repository: %v, want %v", err, ports.ErrRepositoryNotFound)
	}
}

func TestHistoryAndInitialCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := bareRepo(t)

	commits, err := History(ctx, dir, nil, 2)
	if err != nil || len(commits) != 0 {
		t.Fatalf("history(empty) = %v, %v; want no commits", commits, err)
	}

	files := scaffold.Tree{"a.txt": {Data: []byte("a")}, "dir/run.sh": {Data: []byte("#!/bin/sh"), Executable: true}}
	hash, err := PushInitialCommit(ctx, dir, nil, files, "Scaffold x\n\nthopus-Unit: p/x\n", testAuthor)
	if err != nil {
		t.Fatalf("pushInitialCommit() error = %v", err)
	}

	commits, err = History(ctx, dir, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Hash != hash || !strings.Contains(commits[0].Message, "thopus-Unit: p/x") {
		t.Fatalf("history() = %+v, want the one initial commit %s", commits, hash)
	}

	if _, err := PushInitialCommit(ctx, dir, nil, files, "again", testAuthor); err == nil {
		t.Error("a second initial commit was pushed over an existing branch")
	}

	// The pushed files, modes included, come back as they went in.
	tree, err := Client{}.FetchTemplate(ctx, dir, hash, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(tree["a.txt"].Data) != "a" || !tree["dir/run.sh"].Executable {
		t.Errorf("round trip lost content or modes: %+v", tree)
	}
}

// A repository whose history is on another branch isn't empty, so the operator
// mustn't scaffold into it.
func TestHistoryOnAnotherBranch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "repo.git")
	if _, err := git.PlainInitWithOptions(dir, &git.PlainInitOptions{
		Bare:        true,
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("master")},
	}); err != nil {
		t.Fatal(err)
	}
	clone := t.TempDir()
	local, err := git.PlainInitWithOptions(clone, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("master")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, "README.md"), []byte("# theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wt, _ := local.Worktree()
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "Someone", Email: "someone@example.com", When: testAuthor.When}
	hash, err := wt.Commit("Their commit", &git.CommitOptions{Author: sig})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := local.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{dir}}); err != nil {
		t.Fatal(err)
	}
	if err := local.Push(&git.PushOptions{}); err != nil {
		t.Fatal(err)
	}

	commits, err := History(ctx, dir, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Hash != hash.String() {
		t.Fatalf("history() = %+v, want their commit %s on master", commits, hash)
	}

	// #1908: main itself is missing, which readFiles reports as such, so a
	// caller fails instead of retrying.
	if _, _, err := ReadFiles(ctx, dir, nil, ports.DefaultBranch, []string{"README.md"}); !errors.Is(err, ports.ErrBranchNotFound) {
		t.Fatalf("readFiles(main) error = %v, want ErrBranchNotFound", err)
	}
	files, _, err := ReadFiles(ctx, dir, nil, "master", []string{"README.md"})
	if err != nil {
		t.Fatal(err)
	}
	if string(files["README.md"].Data) != "# theirs\n" {
		t.Fatalf("readFiles(master) = %q, want their README", files["README.md"].Data)
	}
}

func TestCheckoutError(t *testing.T) {
	t.Parallel()
	other := errors.New("disk full")
	for _, tt := range []struct {
		name     string
		err      error
		unpinned bool
	}{
		{"missing commit", plumbing.ErrObjectNotFound, true},
		{"wrapped missing commit", fmt.Errorf("get commit: %w", plumbing.ErrObjectNotFound), true},
		{"any other error", other, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := checkoutError(tt.err, "abc", "repo")
			if got := errors.Is(err, ports.ErrUnpinnedRef); got != tt.unpinned {
				t.Errorf("errors.Is(%v, ErrUnpinnedRef) = %v, want %v", err, got, tt.unpinned)
			}
			if !tt.unpinned && !errors.Is(err, tt.err) {
				t.Errorf("checkoutError() = %v, want it to wrap %v", err, tt.err)
			}
		})
	}
}

// #816: a tag's commit, the commit an annotated tag is of, and nothing for a
// branch.
func TestPinnedCommit816(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, first := templateRepo(t)
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTag("v1.0.1", plumbing.NewHash(first), &git.CreateTagOptions{Message: "v1.0.1",
		Tagger: &object.Signature{Name: "Test", When: testAuthor.When}}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"v1.0.0", "v1.0.1", first} {
		if got, err := PinnedCommit(ctx, dir, ref, nil); err != nil || got != first {
			t.Errorf("PinnedCommit(%s) = %s, %v; want %s", ref, got, err, first)
		}
	}
	if got, err := PinnedCommit(ctx, dir, "main", nil); !errors.Is(err, ports.ErrUnpinnedRef) {
		t.Errorf("PinnedCommit(main) = %s, %v; want ErrUnpinnedRef", got, err)
	}
}
