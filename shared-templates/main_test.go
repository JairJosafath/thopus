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
package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/scaffold"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

// The public list: its templates come over https, and each version has a
// proof or is withdrawn.
func TestPublicList816(t *testing.T) {
	t.Parallel()
	list, err := readList("list.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tpl := range list.Templates {
		if !strings.HasPrefix(tpl.Repository, "https://") {
			t.Errorf("%s: %s is not an https address", tpl.Name, tpl.Repository)
		}
		for _, v := range tpl.Versions {
			if v.Proof == nil && v.Withdrawn == "" && tpl.Withdrawn == "" {
				t.Errorf("%s@%s has no proof: run go run ./shared-templates %[1]s@%[2]s", tpl.Name, v.Ref)
			}
		}
	}
}

var commit = strings.Repeat("a", 40)

// provenWorld is a world whose one template is testdata/shell and whose
// proof ends as result says.
func provenWorld(t *testing.T, result string, change func(scaffold.Tree)) world {
	t.Helper()
	return world{
		commit: func(context.Context, string, string) (string, error) { return commit, nil },
		fetch: func(_ context.Context, _, at, _ string) (scaffold.Tree, error) {
			if at != commit {
				return nil, errors.New("not the commit the ref is at")
			}
			tree, err := scaffold.ReadTree(os.DirFS("testdata/shell"))
			if err == nil && change != nil {
				change(tree)
			}
			return tree, err
		},
		prove: func(_ context.Context, dir string, _ []string, _ io.Writer) ([]byte, error) {
			if _, err := os.Stat(filepath.Join(dir, "shell-cli", "main.sh.tmpl")); err != nil {
				return nil, err
			}
			if _, err := os.Stat(filepath.Join(dir, "proof")); err == nil {
				return nil, errors.New("the author's own proof is there")
			}
			return []byte(result), nil
		},
		now: func() time.Time { return time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) },
	}
}

const (
	passes = `{"proven": true, "thopusRelease": "v1", "steps": [{"name": "check", "ok": true}]}`
	fails  = `{"proven": false, "thopusRelease": "v1", "steps": [{"name": "check", "ok": false}]}`
)

func listFile(t *testing.T, proof string) string {
	t.Helper()
	text := "templates:\n  - name: shell\n    description: Shell.\n    repository: https://git.example.com/t\n" +
		"    license: MIT\n    needs: []\n    versions:\n      - ref: v1\n" + proof
	file := filepath.Join(t.TempDir(), "list.yaml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// The list has to say what the proof says: a failed one too.
func TestRun816(t *testing.T) {
	t.Parallel()
	proof := func(body string) string {
		return "        proof: {release: v1, commit: " + commit + ", " + body + "}\n"
	}
	good := proof("proven: true, date: 2026-12-25")
	for name, tt := range map[string]struct {
		listed, result string
		change         func(scaffold.Tree)
		says           string
		ok             bool
	}{
		"right":                  {good, passes, nil, "The list is right: proven", true},
		"a failure that says so": {proof("proven: false, date: 2026-12-25, failed: [check]"), fails, nil, "FAILED: check", true},
		"no proof":               {"", passes, nil, "commit: " + commit, false},
		"says proven, isn't":     {good, fails, nil, "proven: false", false},
		"a moved tag": {strings.Replace(good, commit, strings.Repeat("b", 40), 1), passes, nil, "another commit",
			false},
		"tomorrow's": {proof("proven: true, date: 2026-12-26"), passes, nil, "a day to come", false},
		"not installable": {good, passes, func(tree scaffold.Tree) { delete(tree, "catalog.yaml") },
			"catalog.yaml is missing", false},
		"an author's proof": {good, passes, func(tree scaffold.Tree) { tree["proof/proof.json"] = scaffold.File{} },
			"The list is right", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			err := run(context.Background(), []string{"-list", listFile(t, tt.listed)}, provenWorld(t, tt.result, tt.change),
				&out)
			if (err == nil) != tt.ok || !strings.Contains(out.String(), tt.says) {
				t.Errorf("error %v, want ok %v and %q:\n%s", err, tt.ok, tt.says, &out)
			}
		})
	}
}

func TestRunChoosesWhatChanged816(t *testing.T) {
	t.Parallel()
	file := listFile(t, "        proof: {proven: true, date: 2026-12-25, release: v1, commit: "+commit+"}\n")
	var out bytes.Buffer
	w := provenWorld(t, passes, nil)
	if err := run(context.Background(), []string{"-list", file, "-base", file}, w, &out); err != nil ||
		!strings.Contains(out.String(), "Nothing to prove") {
		t.Errorf("unchanged: %v, %s", err, &out)
	}
	if err := run(context.Background(), []string{"-list", file, "shell@v1"}, w, &out); err != nil {
		t.Errorf("by name: %v", err)
	}
	if err := run(context.Background(), []string{"-list", file, "shell@v2"}, w, &out); err == nil {
		t.Error("a version the list doesn't have is proven")
	}
	empty := filepath.Join(t.TempDir(), "list.yaml")
	if err := os.WriteFile(empty, []byte("templates: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"-list", empty, "-base", file}, w, &out); err == nil {
		t.Error("a version left the list and nothing said so")
	}
}

// The example of README.md is one an install takes.
func TestExample816(t *testing.T) {
	t.Parallel()
	tree, err := scaffold.ReadTree(os.DirFS("testdata/shell"))
	if err != nil {
		t.Fatal(err)
	}
	v := templatelist.Version{Ref: "v1", Proof: &templatelist.Proof{Commit: commit}}
	if entries, err := templatelist.Entries(templatelist.Template{Name: "shell"}, v, tree, "webshop", ""); err != nil ||
		len(entries) != 3 {
		t.Errorf("%d entries, %v", len(entries), err)
	}
}

// A template's words can't reach the CI system as a command.
func TestQuote816(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	quote(&out, "::add-mask::x\nsay ##[error]y\r::set-env::z")
	if got, want := out.String(), "| ::add-mask::x\n| say ## [error]y<U+000D>::set-env::z\n"; got != want {
		t.Errorf("quote = %q, want %q", got, want)
	}
}
