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

package repo

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestTrees(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write("docs/a.md", "old")
	write("docs/deep/er/b.md", "b")
	write("gone.md", "gone")
	write(".gitignore", "ignored\n")
	run("init", "-q")
	run("add", ".")
	run("commit", "-qm", "first")
	run("tag", "v1.0.0")
	write("docs/a.md", "new")
	write("docs/new.md", "not committed")
	write("ignored", "")
	if err := os.Remove(filepath.Join(dir, "gone.md")); err != nil {
		t.Fatal(err)
	}

	tag, err := AtTag(dir, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	disk, err := Working(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		tree  *Tree
		a     string
		files []string
		not   string
	}{
		{"tag", tag, "old", []string{"docs/a.md", "docs/deep/er/b.md", "gone.md"}, "docs/new.md"},
		{"working", disk, "new", []string{"docs/a.md", "docs/deep/er/b.md", "docs/new.md"}, "gone.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := fstest.TestFS(tc.tree, tc.files...); err != nil {
				t.Error(err)
			}
			if b, err := fs.ReadFile(tc.tree, "docs/a.md"); err != nil || string(b) != tc.a {
				t.Errorf("docs/a.md = %q, %v; want %q", b, err, tc.a)
			}
			kinds := tc.tree.Kinds()
			if kinds["docs/deep/er/b.md"] != "blob" || kinds["docs/deep"] != "tree" {
				t.Errorf("kinds = %v", kinds)
			}
			for _, name := range []string{tc.not, "ignored"} {
				if kinds[name] != "" {
					t.Errorf("%s is in the tree", name)
				}
			}
		})
	}
	if _, err := AtTag(dir, "v9.9.9"); err == nil {
		t.Error("a tag that is not in the clone gives no error")
	}
	if tags, err := Tags(dir); err != nil || len(tags) != 1 || tags[0] != "v1.0.0" {
		t.Errorf("Tags = %v, %v", tags, err)
	}
}
