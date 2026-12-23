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

// Package repo reads the repository at a release's tag, or as it is on disk.
package repo

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Tags lists the tags of the repository in dir.
func Tags(dir string) ([]string, error) {
	out, err := git(dir, "tag", "--list")
	return strings.Fields(string(out)), err
}

// Tree is the repository's files at one point: a file system that holds
// exactly what git does, read file by file, since docs/ alone is 100 MB.
type Tree struct {
	children map[string][]string // a folder's names, sorted; "." is the root
	files    map[string]bool
	read     func(name string) ([]byte, error)
}

// AtTag is the tree of a tag.
func AtTag(dir, tag string) (*Tree, error) {
	ref := "refs/tags/" + tag
	out, err := git(dir, "ls-tree", "-r", "-z", "--name-only", "--full-tree", ref)
	if err != nil {
		return nil, fmt.Errorf("tag %s is not in this clone (git fetch --tags): %w", tag, err)
	}
	return newTree(split(out), func(name string) ([]byte, error) {
		return git(dir, "cat-file", "blob", ref+":"+name)
	}), nil
}

// Working is the tree on disk, with files not committed yet and without
// ignored ones, so a preview shows an edit before its commit.
func Working(dir string) (*Tree, error) {
	out, err := git(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	names := slices.DeleteFunc(split(out), func(name string) bool {
		info, err := os.Stat(filepath.Join(dir, name))
		return err != nil || info.IsDir() // deleted, or a nested clone
	})
	return newTree(names, func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a file git lists
	}), nil
}

func newTree(names []string, read func(string) ([]byte, error)) *Tree {
	t := &Tree{children: map[string][]string{".": nil}, files: map[string]bool{}, read: read}
	for _, name := range names {
		t.files[name] = true
		for name != "." {
			parent := path.Dir(name)
			_, known := t.children[parent]
			t.children[parent] = append(t.children[parent], path.Base(name))
			if known {
				break
			}
			name = parent
		}
	}
	for dir, names := range t.children {
		slices.Sort(names)
		t.children[dir] = slices.Compact(names)
	}
	return t
}

// Kinds maps every path to what GitHub calls it: blob for a file, tree for a
// folder.
func (t *Tree) Kinds() map[string]string {
	kinds := make(map[string]string, len(t.files)+len(t.children))
	for name := range t.files {
		kinds[name] = "blob"
	}
	for name := range t.children {
		kinds[name] = "tree"
	}
	return kinds
}

// Open implements fs.FS.
func (t *Tree) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if _, ok := t.children[name]; ok {
		return &dir{tree: t, name: name}, nil
	}
	b, err := t.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return &file{info: info{name: path.Base(name), size: int64(len(b))}, Reader: bytes.NewReader(b)}, nil
}

// ReadFile implements fs.ReadFileFS.
func (t *Tree) ReadFile(name string) ([]byte, error) {
	if !t.files[name] {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return t.read(name)
}

type info struct {
	name string
	size int64
	dir  bool
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.dir }
func (i info) Sys() any           { return nil }
func (i info) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

type file struct {
	*bytes.Reader
	info info
}

func (f *file) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *file) Close() error               { return nil }

type dir struct {
	tree *Tree
	name string
	next int
}

func (d *dir) Stat() (fs.FileInfo, error) { return info{name: path.Base(d.name), dir: true}, nil }
func (d *dir) Close() error               { return nil }
func (d *dir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: errors.New("is a directory")}
}

// ReadDir implements fs.ReadDirFile.
func (d *dir) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := d.tree.children[d.name][d.next:]
	if n > 0 {
		if len(rest) == 0 {
			return nil, io.EOF
		}
		rest = rest[:min(n, len(rest))]
	}
	d.next += len(rest)
	entries := make([]fs.DirEntry, len(rest))
	for i, name := range rest {
		entries[i] = entry{tree: d.tree, path: path.Join(d.name, name)}
	}
	return entries, nil
}

// entry reads its file only when asked for its size.
type entry struct {
	tree *Tree
	path string
}

func (e entry) Name() string { return path.Base(e.path) }
func (e entry) IsDir() bool  { return !e.tree.files[e.path] }
func (e entry) Type() fs.FileMode {
	if e.IsDir() {
		return fs.ModeDir
	}
	return 0
}
func (e entry) Info() (fs.FileInfo, error) { return fs.Stat(e.tree, e.path) }

func split(out []byte) []string {
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // the arguments are this package's
	cmd.Dir = dir
	out, err := cmd.Output()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		err = fmt.Errorf("git %s: %s", args[0], bytes.TrimSpace(exit.Stderr))
	}
	return out, err
}
