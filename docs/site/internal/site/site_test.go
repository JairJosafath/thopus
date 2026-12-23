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

package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
	"github.com/JairJosafath/thopus/docs/site/internal/repo"
)

const (
	baseURL = "https://docs.example.com/thopus/"
	github  = "https://github.com/JairJosafath/thopus"
)

// values is a generator: one page from the chart's values.
type values struct{}

func (values) Name() string { return "values" }
func (values) Pages(v generate.Version) ([]generate.Page, error) {
	const file = "chart/values.yaml"
	b, err := fs.ReadFile(v.Files, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return []generate.Page{{
		Slug: "values", Title: "Chart values", Source: file, StandsFor: []string{file},
		Body: "\nWhat the chart takes at " + v.Ref + ".\n\n## `image` {#image}\n\n`" + strings.TrimSpace(string(b)) + "`, see [linked](/docs/linked.md#part-two).\n",
	}}, nil
}

// repository is a clone for one test, with this module's own theme, settings
// and landing page over it.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	r := repository{t, t.TempDir()}
	r.git("init", "-q")
	page, err := readLanding("../..")
	if err != nil {
		t.Fatal(err)
	}
	list := "title: From the first page\npages:\n"
	for _, l := range append(page.Cards, page.Tiles.Items...) {
		if !l.Planned && !strings.Contains(list, l.Source) {
			r.write(l.Source, "# "+l.Title+"\n\nText.\n")
			list += "  - source: " + l.Source + "\n"
		}
	}
	r.write(nav.Dir+"/10-first.yaml", list)
	r.write(page.Picture.Source, "<svg xmlns='http://www.w3.org/2000/svg'/>")
	r.write(nav.Dir+"/20-guides.yaml", "title: Guides\npages:\n  - group: Some\n    pages:\n      - {source: docs/guide.md, menu: Guide}\n  - source: docs/linked.md\n")
	r.write(nav.Dir+"/30-reference.yaml", "title: Reference\npages:\n  - generated: values\n")
	r.write("docs/linked.md", "# Linked & more\n\nText.\n\n## Part two\n")
	r.write("docs/design.md", "# Design\n\n## The fence\n")
	r.write("docs/images/shot.png", "png")
	r.write("chart/values.yaml", "image: here\n")
	r.write("docs/guide.md", good)
	return r
}

var good = strings.ReplaceAll(`# A guide

To [a page](linked.md), [its part](linked.md#part-two), [its title](linked.md#linked--more),
[here](#lists), [a file](../chart/), [the design](design.md#the-fence),
[the values](../chart/values.yaml#image) and [the web](https://example.com/x#y).

![A shot](images/shot.png)

## Lists

'''md
[an example](linked.md) <b>
'''
`, "'''", "```")

func (r repository) write(name, text string) {
	r.t.Helper()
	file := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r repository) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r repository) release(tag string) {
	r.t.Helper()
	r.git("add", ".")
	r.git("commit", "-q", "--allow-empty", "-m", tag)
	r.git("tag", tag)
}

func (r repository) build(only ...string) (out, log string, err error) {
	r.t.Helper()
	tags, err := repo.Tags(r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	out = r.t.TempDir()
	var b bytes.Buffer
	err = Build(Options{
		Repo: r.dir, Dir: "../..", Out: out, BaseURL: baseURL, Releases: tags, Only: only,
		Generators: []generate.Generator{values{}}, Log: &b,
	})
	return out, b.String(), err
}

// file reads a file of the built site.
func file(t *testing.T, out, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q", what, want)
		}
	}
}

func TestBrokenPage(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.write("docs/guide.md", strings.ReplaceAll(`# A broken guide

A [dead link](nowhere.md) and
[a bad anchor](linked.md#no-such) and [one here](#no-such-here).

- a list with [a dead link](../gone/)

| a table |
| --- |
| [with one](nowhere2.md) |

![no shot](images/none.png)

[An anchor on GitHub](design.md#no-fence), and [a value](../chart/values.yaml#no-value).

A <placeholder> that a reader would not see.

[By reference][ref]

'''mermaid
flowchart LR
  a --> b
'''

[ref]: nowhere3.md
`, "'''", "```"))
	_, log, err := r.build()
	if !errors.Is(err, ErrProblems) {
		t.Errorf("the build of next gives %v", err)
	}
	wantAll(t, "the log", log, "next: ", "11 problems",
		"docs/guide.md:3: dead link: docs/nowhere.md is not in the repository",
		"docs/guide.md:4: bad anchor: docs/linked.md has no heading #no-such\n",
		"docs/guide.md:4: bad anchor: this page has no heading #no-such-here",
		"docs/guide.md:6: dead link: gone",
		"docs/guide.md:10: dead link: docs/nowhere2.md",
		"docs/guide.md:12: dead link: docs/images/none.png",
		"docs/guide.md:14: bad anchor: docs/design.md has no heading #no-fence",
		"docs/guide.md:14: bad anchor: chart/values.yaml has no heading #no-value",
		"docs/guide.md:16: raw HTML",
		"docs/guide.md:18: dead link: docs/nowhere3.md",
		"docs/guide.md:20: a diagram without accTitle",
	)
	if t.Failed() {
		t.Log(log)
	}

	// Released, it can't be fixed any more and stops nothing.
	r.release("v0.33.0")
	r.write("docs/guide.md", good)
	if _, log, err = r.build(); err != nil {
		t.Errorf("a fixed next after a broken release: %v\n%s", err, log)
	}
	wantAll(t, "the log", log, "v0.33: ", "docs/guide.md:3: dead link")
}

func TestVersions(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.release("v0.32.0")
	r.release("v0.33.0")
	if err := os.Remove(filepath.Join(r.dir, "docs/linked.md")); err != nil {
		t.Fatal(err)
	}
	r.write(nav.Dir+"/20-guides.yaml", "title: Guides\npages: [{source: docs/guide.md, slug: moved}]\n")
	r.write("docs/guide.md", "# A guide\n\nNew text.\n")
	r.write("chart/values.yaml", "image: there\n")
	r.write("docs/linked.md", "# Linked\n\n## Part two\n")
	r.write(nav.Dir+"/40-more.yaml", "title: More\npages: [{source: docs/linked.md}]\n")
	r.release("v0.34.0")
	r.release("v0.34.1")
	r.write("docs/new.md", "# New\n\nText.\n")
	r.write(nav.Dir+"/50-new.yaml", "title: New\npages: [{source: docs/new.md}]\n")

	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	var menu []link
	if err := json.Unmarshal([]byte(file(t, out, "versions.json")), &menu); err != nil {
		t.Fatal(err)
	}
	want := []link{
		{Name: "next", URL: baseURL + "next/"},
		{Name: "v0.34 (latest)", URL: baseURL + "latest/", Tag: "v0.34.1", Latest: true},
		{Name: "v0.33", URL: baseURL + "v0.33/", Tag: "v0.33.0"},
		{Name: "v0.32.0", URL: github + "/tree/v0.32.0/docs", Tag: "v0.32.0"},
	}
	if !slices.Equal(menu, want) {
		t.Errorf("versions.json = %+v", menu)
	}
	for _, folder := range []string{"next", "latest", "v0.34", "v0.33"} {
		if _, err := os.Stat(filepath.Join(out, folder, "index.html")); err != nil {
			t.Error(err)
		}
	}

	// The minifier drops the quotes it can.
	old := file(t, out, "v0.33/guides/guide/index.html")
	wantAll(t, "a page that moved", old,
		"<title>A guide – thopus docs v0.33</title>",
		"rel=canonical href="+baseURL+"latest/guides/moved/",
		"These are the docs of v0.33", "Read this page for v0.34",
		"href=/thopus/next/guides/moved/", "href="+github+"/tree/v0.32.0/docs",
		// Its links, each to where a reader of the site wants to be.
		"href=/thopus/v0.33/guides/linked/>a page", "href=/thopus/v0.33/guides/linked/#part-two",
		"href="+github+"/tree/v0.33.0/chart>", "href="+github+"/blob/v0.33.0/docs/design.md#the-fence",
		"href=/thopus/v0.33/reference/values/#image", "src=/thopus/v0.33/files/docs/images/shot.png",
		"type=text/markdown href="+baseURL+"v0.33/guides/guide/index.md",
	)
	if n := strings.Count(old, "<h1"); n != 1 {
		t.Errorf("a page has %d h1", n)
	}
	wantAll(t, "a page no release has", file(t, out, "next/new/new/index.html"),
		`content="noindex`, "Go to the docs of v0.34", "href=/thopus/v0.33/ ")
	if latest := file(t, out, "latest/guides/moved/index.html"); strings.Contains(latest, "version-notice") || strings.Contains(latest, "noindex") {
		t.Error("the latest version steps back too")
	}
	for name, text := range map[string]string{"v0.33": "image: here", "latest": "image: there"} {
		wantAll(t, "the generated page of "+name, file(t, out, name+"/reference/values/index.html"), text)
	}
	wantAll(t, "a page's Markdown", file(t, out, "v0.33/guides/guide/index.md"),
		"# A guide\n", baseURL+"v0.33/llms.txt",
		"[a page]("+baseURL+"v0.33/guides/linked/index.md)", "[an example](linked.md) <b>",
		"![A shot]("+baseURL+"v0.33/files/docs/images/shot.png)")
	wantAll(t, "llms.txt", file(t, out, "llms.txt"),
		"## Guides\n", "- [A guide]("+baseURL+"latest/guides/moved/index.md): New text.")
	wantAll(t, "the root", file(t, out, "index.html"), "url=/thopus/latest/")
	sitemap := file(t, out, "sitemap.xml")
	wantAll(t, "the sitemap", sitemap, baseURL+"latest/guides/moved/")
	if strings.Contains(sitemap, "/next/") || strings.Contains(sitemap, "/v0.33/") {
		t.Error("the sitemap has other versions")
	}
	wantAll(t, "the first page of v0.33", file(t, out, "v0.33/index.html"), "releases/download/v0.33.0/quickstart.sh")
}

func TestBeforeAnyRelease(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	wantAll(t, "the root", file(t, out, "index.html"), "url=/thopus/next/")
	wantAll(t, "a page", file(t, out, "next/guides/guide/index.html"), "main branch", `content="noindex`)
	file(t, out, "404.html")
}

func TestOnly(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.release("v0.33.0")
	out, log, err := r.build("next")
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	if _, err := os.Stat(filepath.Join(out, "latest")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("latest was built too: %v", err)
	}
	if strings.Contains(file(t, out, "next/index.html"), "/thopus/latest/") {
		t.Error("next leads to a version that is not there")
	}
	if _, _, err := r.build("v9.9"); err == nil {
		t.Error("a version that does not exist gives no error")
	}
}

func TestOutHoldsOtherFiles(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "thesis.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := emptyOut(out); err == nil {
		t.Error("a folder with somebody's files is emptied")
	}
	if err := os.WriteFile(filepath.Join(out, versionsFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := emptyOut(out); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(out); len(left) > 0 {
		t.Errorf("left %v", left)
	}
}
