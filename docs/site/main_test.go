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
	"io"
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
}

// A preview shows an edit at the next request, a page with a problem too.
func TestPreview(t *testing.T) {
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
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	write("docs/site/nav/10-guides.yaml", "title: Guides\npages: [{source: docs/a.md}]\n")
	write("docs/a.md", "# A\n\nBefore.\n")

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
	if code, page := get(servePath + "next/nowhere/"); code != http.StatusNotFound || !strings.Contains(page, "<h1") {
		t.Errorf("a page that isn't there is %d", code)
	}
}
