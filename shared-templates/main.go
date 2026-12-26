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
// Command shared-templates proves the entries of the list of shared templates
// beside it (docs/plans/done/share-templates.md, #816). From a checkout of thopus:
//
//	go run ./shared-templates                     every version that isn't withdrawn
//	go run ./shared-templates godot-web@v1.0.0    this one
//	go run ./shared-templates -base old.yaml      what changed since that list
//
// It fetches each version without a credential, runs go run ./hack/prove on
// it, and compares the result with what the list says. The proof itself runs
// in a container that gets nothing of the caller's.
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/scaffold"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], world{commit: pinnedCommit, fetch: fetch, prove: prove, now: time.Now}, os.Stdout)
	stop()
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "shared-templates:", err)
		os.Exit(1)
	}
}

// world is what a run reaches; tests give their own.
type world struct {
	// commit is the commit a tag is at.
	commit func(ctx context.Context, repository, ref string) (string, error)
	// fetch reads a folder of a repository at a commit.
	fetch func(ctx context.Context, repository, commit, dir string) (scaffold.Tree, error)
	// prove runs hack/prove with flags on the template in dir and returns its
	// proof.json.
	prove func(ctx context.Context, dir string, flags []string, out io.Writer) ([]byte, error)
	now   func() time.Time
}

func run(ctx context.Context, args []string, w world, out io.Writer) error {
	flags := flag.NewFlagSet("shared-templates", flag.ContinueOnError)
	file := flags.String("list", "shared-templates/list.yaml", "the list to prove")
	base := flags.String("base", "", "an earlier copy of the list: prove only what changed since")
	proveFlags := flags.String("prove-flags", "", "flags for hack/prove, such as \"-pass-env HTTPS_PROXY\"")
	if err := flags.Parse(args); err != nil {
		return err
	}
	list, err := readList(*file)
	if err != nil {
		return err
	}
	choices, err := choose(list, *base, flags.Args())
	if err != nil {
		return err
	}
	if len(choices) == 0 {
		_, err := fmt.Fprintln(out, "Nothing to prove.")
		return err
	}
	var wrong []string
	for _, c := range choices {
		name := c.Template.Name + "@" + c.Version.Ref
		_, _ = fmt.Fprintf(out, "== %s\n", name)
		got, err := w.proveOne(ctx, c, strings.Fields(*proveFlags), out)
		if err != nil {
			// One that can't be proven doesn't hide the ones after it.
			_, _ = fmt.Fprintf(out, "Could not prove it: %s\n", templatelist.Printable(err.Error()))
			wrong = append(wrong, name)
			continue
		}
		if why := differs(c.Version.Proof, got, w.now()); why != "" {
			wrong = append(wrong, name)
			block, err := yaml.Marshal(map[string]templatelist.Proof{"proof": got})
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "%s. This run says:\n%s", why, block)
			continue
		}
		_, _ = fmt.Fprintf(out, "The list is right: %s\n", c.Version.Result())
	}
	if len(wrong) > 0 {
		return fmt.Errorf("the list doesn't say what the proof says for %s", strings.Join(wrong, ", "))
	}
	return nil
}

func readList(file string) (templatelist.List, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the caller's own file
	if err != nil {
		return templatelist.List{}, err
	}
	list, err := templatelist.Parse(data)
	if err != nil {
		return list, fmt.Errorf("%s: %w", file, err)
	}
	return list, nil
}

// choose are the versions to prove: the named ones, else those that changed
// since base, else all.
func choose(list templatelist.List, base string, names []string) ([]templatelist.Choice, error) {
	var before *templatelist.List
	if base != "" {
		old, err := readList(base)
		if err != nil {
			return nil, err
		}
		before = &old
	}
	choices, err := templatelist.ToProve(before, list)
	if err != nil || len(names) == 0 {
		return choices, err
	}
	var out []templatelist.Choice
	for _, name := range names {
		i := slices.IndexFunc(choices, func(c templatelist.Choice) bool {
			return c.Template.Name+"@"+c.Version.Ref == name
		})
		if i < 0 {
			return nil, fmt.Errorf("%q is no NAME@VERSION of the list that is to be proven", name)
		}
		out = append(out, choices[i])
	}
	return out, nil
}

// record is what a run reads of hack/prove's proof.json.
type record struct {
	Proven  bool   `json:"proven"`
	Release string `json:"thopusRelease"`
	Steps   []struct {
		Name string `json:"name"`
		OK   bool   `json:"ok"`
		Log  string `json:"log"`
	} `json:"steps"`
}

// proveOne proves one version, at the commit its ref is at now.
func (w world) proveOne(ctx context.Context, c templatelist.Choice, flags []string, out io.Writer) (
	templatelist.Proof, error) {
	proof := templatelist.Proof{Date: w.now().UTC().Format(time.DateOnly)}
	var err error
	if proof.Commit, err = w.commit(ctx, c.Template.Repository, c.Version.Ref); err != nil {
		return proof, err
	}
	tree, err := w.fetch(ctx, c.Template.Repository, proof.Commit, c.Template.Path)
	if err != nil {
		return proof, err
	}
	dir, err := os.MkdirTemp("", "shared-template-")
	if err != nil {
		return proof, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := write(dir, tree); err != nil {
		return proof, err
	}
	data, err := w.prove(ctx, dir, flags, out)
	if err != nil {
		return proof, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return proof, fmt.Errorf("proof.json: %w", err)
	}
	proof.Proven, proof.Release = r.Proven, r.Release
	for _, s := range r.Steps {
		if !s.OK {
			proof.Failed = append(proof.Failed, s.Name)
		}
	}
	// What an install would refuse is no proven template either.
	pinned := templatelist.Version{Ref: c.Version.Ref, Proof: &proof}
	if _, err := templatelist.Entries(c.Template, pinned, tree, "webshop", templatelist.Public); err != nil {
		proof.Proven = false
		proof.Failed = append(proof.Failed, err.Error())
	}
	return proof, nil
}

// write puts the template's files in dir, and nothing outside it. What the
// repository holds of an earlier proof is left out: it is the author's word.
func write(dir string, tree scaffold.Tree) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, p := range tree.Paths() {
		if strings.HasPrefix(p, scaffold.ProofDir+"/") {
			continue
		}
		name := filepath.FromSlash(p)
		if err := root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if tree[p].Executable {
			mode = 0o700
		}
		if err := root.WriteFile(name, tree[p].Data, mode); err != nil {
			return err
		}
	}
	return nil
}

// differs says why the list's own words of a proof can't stay, or "".
func differs(listed *templatelist.Proof, got templatelist.Proof, now time.Time) string {
	switch {
	case listed == nil:
		return "The list has no proof of it"
	case listed.Commit != got.Commit:
		return "The ref is at another commit than the list says"
	case listed.Proven != got.Proven:
		return "The proof ends otherwise than the list says"
	case cmp.Compare(listed.Date, now.UTC().Format(time.DateOnly)) > 0:
		return "The list's proof is of a day to come"
	}
	return ""
}

func pinnedCommit(ctx context.Context, repository, ref string) (string, error) {
	return git.PinnedCommit(ctx, repository, ref, nil)
}

func fetch(ctx context.Context, repository, commit, dir string) (scaffold.Tree, error) {
	return git.Client{}.FetchTemplate(ctx, repository, commit, dir, nil)
}

// prove runs hack/prove from the checkout this runs in. Its exit code says
// "not proven" and "couldn't run" alike, so the record it wrote decides.
func prove(ctx context.Context, dir string, flags []string, out io.Writer) ([]byte, error) {
	args := append([]string{"run", "./hack/prove"}, flags...)
	cmd := exec.CommandContext(ctx, "go", append(args, dir)...) //nolint:gosec // the caller's flags
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	runErr := cmd.Run()
	// Where hack/prove kept its files says nothing: the folder is gone when this ends.
	text, _, _ := strings.Cut(said.String(), "\nKept in ")
	quote(out, text+"\n")
	kept, err := os.OpenRoot(filepath.Join(dir, scaffold.ProofDir))
	if err != nil {
		return nil, fmt.Errorf("hack/prove kept no result: %w", errors.Join(runErr, err))
	}
	defer func() { _ = kept.Close() }()
	data, err := kept.ReadFile("proof.json")
	if err != nil {
		return nil, fmt.Errorf("hack/prove kept no result: %w", errors.Join(runErr, err))
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("proof.json: %w", err)
	}
	for _, s := range r.Steps {
		if s.OK || s.Log == "" {
			continue
		}
		if log, err := kept.ReadFile(s.Log); err == nil {
			_, _ = fmt.Fprintf(out, "The end of what it printed at %q:\n", s.Name)
			lines := slices.Collect(strings.Lines(string(log)))
			quote(out, strings.Join(lines[max(0, len(lines)-logLines):], ""))
		}
	}
	return data, nil
}

// logLines is how much of a failed step's output a run shows.
const logLines = 30

// quote prints text that is partly the template's: no line of it may start as
// a command to the CI system does, or hide in a terminal.
func quote(out io.Writer, text string) {
	for line := range strings.Lines(templatelist.Printable(text)) {
		_, _ = fmt.Fprintf(out, "| %s\n", strings.ReplaceAll(strings.TrimSuffix(line, "\n"), "##[", "## ["))
	}
}
