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

package contract

import (
	"context"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// RegistryEnv builds the Registries under test.
type RegistryEnv struct {
	// New returns the GitHost of a fresh owner that holds no repository,
	// where the suite makes the repositories, and the owner's Registry.
	New func(t *testing.T) (ports.GitHost, ports.Registry)
	// GoMod, when set, is told that the go.mod pushed to repo declares module
	// path, before the suite publishes it: a host that keeps what a go.mod
	// declares apart from the files pushed records it, and a host that
	// keeps modules after a test may remove this one when t ends.
	GoMod func(t *testing.T, repo ports.Repository, path string)
	// ModulePath, when set, is the module path the go.mod of repo declares
	// in the suite: a host that serves a module from its repository takes
	// that repository's path and no other. Unset, the suite declares
	// example.com/<owner>/<name>.
	ModulePath func(repo ports.Repository) string
	// NoUpload says the host serves a module from its repository and has
	// nothing to upload: a module's tag is its publication, so publishing
	// says the module exists, the first time as every time.
	NoUpload bool
	// Cannot names the subtests the host can't run, with why; they are
	// skipped.
	Cannot map[string]string
}

// Registry states what the controllers rely on of every Registry's Go
// modules: a repository with no go.mod is an outcome, not an error, and a
// module is published once, a repeat publishing nothing. A host with
// nothing to upload (RegistryEnv.NoUpload) says the module exists both
// times.
func Registry(t *testing.T, env RegistryEnv) {
	t.Helper()
	ctx, cancel := suiteContext()
	defer cancel()
	runSubtests(t, registrySuite{ctx: ctx, env: env}, env.Cannot, []subtest[registrySuite]{
		{"has no Go module to publish without a go.mod", registrySuite.noGoMod},
		{"publishes a Go module once", registrySuite.publishesGoModule},
		{"publishes the Go module of a folder at the folder's tag", registrySuite.publishesFolderGoModule},
	})
}

// registrySuite holds what every subtest of Registry shares.
type registrySuite struct {
	ctx context.Context
	env RegistryEnv
}

// tagged is a fresh owner's Registry and the contract repository holding the
// files files gives of it, tagged v0.1.0.
func (s registrySuite) tagged(t *testing.T, files func(repo ports.Repository) scaffold.Tree) (ports.Registry,
	ports.Repository) {
	t.Helper()
	h, registry := s.env.New(t)
	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the Registry contract suite"))(t)
	head := must(h.PushInitialCommit(s.ctx, repo, files(repo), "Scaffold\n", contractAuthor))(t)
	if err := h.CreateTag(s.ctx, repo, firstTag, head, "Release v0.1.0"); err != nil {
		t.Fatal(err)
	}
	return registry, repo
}

func (s registrySuite) noGoMod(t *testing.T) {
	registry, repo := s.tagged(t, func(ports.Repository) scaffold.Tree { return seedFiles })
	want := ports.GoModule{Outcome: ports.GoModuleNoGoMod, Version: firstTag}
	for range 2 {
		if got, err := registry.PublishGoModule(s.ctx, repo, firstTag); err != nil || got != want {
			t.Errorf("PublishGoModule() of a repository with no go.mod = %+v, %v; want %+v", got, err, want)
		}
	}
}

func (s registrySuite) publishesGoModule(t *testing.T) {
	path := func(repo ports.Repository) string { return "example.com/" + repo.Owner + "/" + repo.Name }
	if s.env.ModulePath != nil {
		path = s.env.ModulePath
	}
	registry, repo := s.tagged(t, func(repo ports.Repository) scaffold.Tree {
		return scaffold.Tree{
			"go.mod": {Data: []byte("module " + path(repo) + "\n\ngo 1.24\n")},
			"greet/greet.go": {Data: []byte(
				"package greet\n\n// Hello greets.\nfunc Hello() string { return \"hello\" }\n")},
		}
	})
	if s.env.GoMod != nil {
		s.env.GoMod(t, repo, path(repo))
	}
	first := ports.GoModulePublished
	if s.env.NoUpload {
		first = ports.GoModuleExists
	}
	for _, want := range []ports.GoModuleOutcome{first, ports.GoModuleExists} {
		got, err := registry.PublishGoModule(s.ctx, repo, firstTag)
		if w := (ports.GoModule{Outcome: want, Path: path(repo), Version: firstTag}); err != nil || got != w {
			t.Errorf("PublishGoModule() = %+v, %v; want %+v", got, err, w)
		}
	}
}

// publishesFolderGoModule follows #753: a repository Units share holds a
// module per folder, each released by its folder's tag, <folder>/v0.1.0. The
// module's version is the tag's v0.1.0, and a folder without a go.mod, whose
// neighbour has one, is no module.
func (s registrySuite) publishesFolderGoModule(t *testing.T) {
	const folder, other = "services/greet", "docs"
	h, registry := s.env.New(t)
	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the Registry contract suite"))(t)
	repo.Folder = folder
	path := "example.com/" + repo.Owner + "/" + repo.Name
	if s.env.ModulePath != nil {
		path = s.env.ModulePath(repo)
	}
	path += "/" + folder
	head := must(h.PushInitialCommit(s.ctx, repo, scaffold.Tree{
		"README.md":          {Data: []byte("# Shared\n")},
		folder + "/go.mod":   {Data: []byte("module " + path + "\n\ngo 1.24\n")},
		folder + "/greet.go": {Data: []byte("package greet\n")},
		other + "/index.md":  {Data: []byte("# Docs\n")},
	}, "Scaffold\n", contractAuthor))(t)
	for _, f := range []string{folder, other} {
		if err := h.CreateTag(s.ctx, repo, f+"/"+firstTag, head, "Release "+f); err != nil {
			t.Fatal(err)
		}
	}
	if s.env.GoMod != nil {
		s.env.GoMod(t, repo, path)
	}
	first := ports.GoModulePublished
	if s.env.NoUpload {
		first = ports.GoModuleExists
	}
	for _, want := range []ports.GoModuleOutcome{first, ports.GoModuleExists} {
		got, err := registry.PublishGoModule(s.ctx, repo, firstTag)
		if w := (ports.GoModule{Outcome: want, Path: path, Version: firstTag}); err != nil || got != w {
			t.Errorf("PublishGoModule() of a folder = %+v, %v; want %+v", got, err, w)
		}
	}
	repo.Folder = other
	want := ports.GoModule{Outcome: ports.GoModuleNoGoMod, Version: firstTag}
	if got, err := registry.PublishGoModule(s.ctx, repo, firstTag); err != nil || got != want {
		t.Errorf("PublishGoModule() of a folder with no go.mod = %+v, %v; want %+v", got, err, want)
	}
}
