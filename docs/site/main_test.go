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
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/docs/site/internal/site"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

func TestReadReleases(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "releases")
	if err := os.WriteFile(file, []byte("v0.34.0\n\n v0.33.2 \r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readReleases(file, "")
	if err != nil || !slices.Equal(got, []string{"v0.34.0", "v0.33.2"}) {
		t.Errorf("readReleases = %q, %v", got, err)
	}
	if _, err := readReleases(file+".none", ""); err == nil {
		t.Error("a file that isn't there gives no error")
	}
	for _, text := range []string{"", "\n", "v0.34.0-rc.1\n"} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := readReleases(file, ""); err == nil {
			t.Errorf("%q is read as the releases %q", text, got)
		}
	}
}

// newDocs is a repository with one guide, docs/a.md, and a function that
// writes a file of it.
func newDocs(t *testing.T) (dir string, write func(name, text string)) {
	t.Helper()
	dir = t.TempDir()
	write = func(name, text string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	write("docs/site/nav/10-guides.yaml", "title: Guides\npages: [{source: docs/a.md}]\n")
	write("docs/a.md", "# A\n\nBefore.\n")
	return dir, write
}

// #66: README, the site's numbers and the newest report's page are what
// hack/results writes from the newest report's JSON. The check runs here too,
// because a pull request of documents alone runs these tests and not make
// check's.
func TestNumbersAreTheNewestReports(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("go", "run", "./hack/results", "-check")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

// The landing page's guides are missing here, so next has problems.
func TestCheckFails(t *testing.T) {
	t.Parallel()
	dir, _ := newDocs(t)
	if err := check(site.Options{Repo: dir, Dir: ".", Log: io.Discard}); !errors.Is(err, site.ErrProblems) {
		t.Errorf("check of docs with problems = %v", err)
	}
}

// A preview shows an edit at the next request, a page with a problem too. A
// page that stops Hugo is an error until it is fixed.
func TestPreview(t *testing.T) {
	t.Parallel()
	dir, write := newDocs(t)
	p := &preview{options: site.Options{
		Repo: dir, Dir: ".", Out: t.TempDir(), BaseURL: "http://localhost" + servePath,
		Only: []string{versions.Next}, Log: io.Discard,
	}}
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		http.StripPrefix(servePath, p).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code, w.Body.String()
	}
	for _, text := range []string{"Before.", "After, with [a link](nowhere.md)."} {
		write("docs/a.md", "# A\n\n"+text+"\n")
		want, _, _ := strings.Cut(text, ",")
		if code, page := get(servePath + "next/guides/a/"); code != http.StatusOK || !strings.Contains(page, want) {
			t.Errorf("the page is %d and lacks %q", code, want)
		}
	}
	write("docs/a.md", "# A\n\n```go {x=[}\n```\n")
	code, page := get(servePath + "next/guides/a/")
	if code != http.StatusInternalServerError || !strings.Contains(page, "docs/a.md:") {
		t.Errorf("a page that stops Hugo is %d: %s", code, page)
	}
	write("docs/a.md", "# A\n\nFixed.\n")
	if code, page := get(servePath + "next/guides/a/"); code != http.StatusOK || !strings.Contains(page, "Fixed.") {
		t.Errorf("the page is %d after its fix: %s", code, page)
	}
	if code, page := get(servePath + "next/nowhere/"); code != http.StatusNotFound || !strings.Contains(page, "<h1") {
		t.Errorf("a page that isn't there is %d", code)
	}
}

// The theme is committed so that a build needs no network, and must be what
// its version is to everyone. Go checks what it downloads.
func TestVendoredTheme(t *testing.T) {
	t.Parallel()
	const vendor = "_vendor"
	list, err := os.ReadFile(filepath.Join(vendor, "modules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	module, version, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(string(list), "# ")), " ")
	cmd := exec.Command("go", "mod", "download", "-json", module+"@"+version)
	cmd.Dir = t.TempDir() // no go.mod, so none changes
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go mod download %s@%s: %v\n%s", module, version, err, out)
	}
	var download struct{ Dir string }
	if err := json.Unmarshal(out, &download); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(vendor, module)
	compared := 0
	err = filepath.WalkDir(vendor, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || file == filepath.Join(vendor, "modules.txt") {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		have, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if want, err := os.ReadFile(filepath.Join(download.Dir, name)); err != nil || !bytes.Equal(have, want) {
			t.Errorf("%s is not that of %s %s", file, module, version)
		}
		compared++
		return nil
	})
	if err != nil || compared == 0 {
		t.Errorf("compared %d files: %v", compared, err)
	}
}
