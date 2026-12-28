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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
	"github.com/JairJosafath/thopus/docs/site/internal/repo"
	"github.com/JairJosafath/thopus/docs/site/internal/settings"
	"github.com/JairJosafath/thopus/docs/site/internal/shape"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

const (
	baseURL = "https://docs.example.com/thopus/"
	github  = "https://github.com/JairJosafath/thopus"
	module  = "../.." // docs/site: its theme, settings and landing page
)

// responsibility is the guide that the footer of every page leads to.
const responsibility = "docs/install/responsibility.md"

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
		Body: "What the chart takes at " + v.Ref + ".\n\n## `image` {#image}\n\n`" + strings.TrimSpace(string(b)) + "`, see [linked](/docs/linked.md#part-two).\n",
	}}, nil
}

// repository is a clone for one test, with this module's own theme, settings
// and landing page over it.
type repository struct {
	t     *testing.T
	dir   string
	shape func([]*content.Page) []content.Problem
	site  string // the folder of the theme and the settings, this module's when not set
}

func newRepository(t *testing.T) repository {
	t.Helper()
	r := repository{t: t, dir: t.TempDir()}
	r.git("init", "-q")
	page, err := readLanding(module)
	if err != nil {
		t.Fatal(err)
	}
	list := "title: From the first page\npages:\n"
	for _, l := range append(slices.Clone(page.Cards), page.Proof) {
		if !l.Planned && !strings.Contains(list, l.Source) {
			r.write(l.Source, "# "+l.Title+"\n\nText.\n")
			list += "  - source: " + l.Source + "\n"
		}
	}
	r.write(responsibility, "# Your responsibility\n\nText.\n")
	r.write(nav.Dir+"/10-first.yaml", list+"  - source: "+responsibility+"\n")
	r.write(page.Picture.Source, "<svg xmlns='http://www.w3.org/2000/svg'/>")
	r.write(page.Drawing.Source, "<svg xmlns='http://www.w3.org/2000/svg'/>")
	r.write(nav.Dir+"/20-guides.yaml", "title: Guides\npages:\n  - group: Some\n    pages:\n      - {source: docs/guide.md, menu: Guide}\n      - source: docs/linked.md\n")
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
[the values](../chart/values.yaml#image) and [the web](https://example.com/x#y),
[a line of the design](design.md?plain=1#L3).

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
	here, err := os.Getwd()
	if err != nil {
		r.t.Fatal(err)
	}
	relative, err := filepath.Rel(here, out)
	if err != nil {
		r.t.Fatal(err)
	}
	var b bytes.Buffer
	err = Build(Options{
		Repo: r.dir, Dir: cmp.Or(r.site, module), Out: relative, BaseURL: baseURL, Releases: tags, Only: only,
		Generators: []generate.Generator{values{}}, Shape: r.shape, Warnings: true, Log: &b,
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

[Not an address](a%zz.md), and ![a folder](images)
`, "'''", "```"))
	_, log, err := r.build()
	if !errors.Is(err, ErrProblems) {
		t.Errorf("the build of next gives %v", err)
	}
	wantAll(t, "the log", log, "next: ", " 13 problems\n",
		"docs/guide.md:3: dead link: docs/nowhere.md is not in the repository",
		"docs/guide.md:4: gone heading: docs/linked.md has no #no-such any more",
		"docs/guide.md:4: bad anchor: this page has no heading #no-such-here",
		"docs/guide.md:6: dead link: gone",
		"docs/guide.md:10: dead link: docs/nowhere2.md",
		"docs/guide.md:12: dead link: docs/images/none.png",
		"docs/guide.md:14: bad anchor: docs/design.md has no heading #no-fence",
		"docs/guide.md:14: bad anchor: chart/values.yaml has no heading #no-value",
		"docs/guide.md:16: raw HTML",
		"docs/guide.md:18: dead link: docs/nowhere3.md",
		"docs/guide.md:20: a Mermaid diagram",
		"docs/guide.md:27: bad link: a%zz.md is no address",
		"docs/guide.md:27: dead image: docs/images is a folder",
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

// What the version's own files can't show: each of these fails next too.
func TestProblems(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(repository)
		want   string
	}{
		"only the built page shows it": {
			func(r repository) { r.write("docs/guide.md", "# One\n\n# Two\n") },
			"next/guides/guide/index.html: 2 h1 headings",
		},
		"a guide without a place": {
			func(r repository) { r.write("docs/lost.md", "# Lost\n") },
			"docs/lost.md: no file of docs/site/nav lists this guide",
		},
		"the landing page's guide is gone": {
			func(r repository) { r.write(nav.Dir+"/10-first.yaml", "{title: First, pages: []}") },
			"docs/site/landing.yaml: docs/concepts/how-thopus-understands.md is not published",
		},
		"the footer's guide is gone": {
			func(r repository) { r.write(nav.Dir+"/10-first.yaml", "{title: First, pages: []}") },
			"docs/site/layouts/_partials/custom/footer.html: " + responsibility + " is not published",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepository(t)
			tc.change(r)
			_, log, err := r.build()
			if !errors.Is(err, ErrProblems) {
				t.Errorf("the build of next gives %v", err)
			}
			wantAll(t, "the log", log, tc.want)
		})
	}
}

// Every page says who is responsible, a release from before the guide too (#883).
func TestFooterResponsibility(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	guide := file(t, r.dir, responsibility)
	if err := os.Remove(filepath.Join(r.dir, responsibility)); err != nil {
		t.Fatal(err)
	}
	r.release("v0.33.0")
	r.write(responsibility, guide)
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	const line = `<p class=site-responsibility>You run thopus at your own responsibility: <a href=%s>what that means</a>.</p>`
	for page, url := range map[string]string{
		"next/index.html":               "/thopus/next/from-the-first-page/responsibility/",
		"next/guides/guide/index.html":  "/thopus/next/from-the-first-page/responsibility/",
		"v0.33/index.html":              github + "/blob/main/" + responsibility,
		"v0.33/guides/guide/index.html": github + "/blob/main/" + responsibility,
	} {
		wantAll(t, page, file(t, out, page), fmt.Sprintf(line, url))
	}
}

// A field that main's navigation doesn't have is a typo.
func TestUnknownNavField(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.write(nav.Dir+"/20-guides.yaml", "title: Guides\npages: [{source: docs/guide.md, tpye: how-to}]\n")
	if _, _, err := r.build(); err == nil || !strings.Contains(err.Error(), "tpye") {
		t.Errorf("a typo in the navigation gives %v", err)
	}
}

// A tag that can't be fixed gets main's navigation.
func TestBrokenNavOfATag(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	const guides = nav.Dir + "/20-guides.yaml"
	r.write(guides, "title: [\n")
	r.release("v0.33.0")
	r.write(guides, "title: Guides\npages: [{source: docs/guide.md}, {source: docs/linked.md}]\n")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	wantAll(t, "the log", log, "v0.33: its own navigation is broken")
	wantAll(t, "a page of the tag", file(t, out, "v0.33/guides/guide/index.html"), "A guide")
}

// The settings' number of minors keep a folder, and the older ones a link.
func TestMinors(t *testing.T) {
	t.Parallel()
	set, err := settings.Read(filepath.Join(module, "site.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	r := newRepository(t)
	for i := range set.Minors + 1 {
		r.release(fmt.Sprintf("v0.%d.0", 33+i))
	}
	out, log, err := r.build(versions.Next)
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	list := file(t, out, versionsFile)
	wantAll(t, "versions.json", list, github+"/tree/v0.33.0/docs")
	if strings.Contains(list, "v0.34") {
		t.Errorf("v0.34 has no folder: %s", list)
	}
}

// A guide's name or text is never an instruction to Hugo.
func TestHugoSyntax(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	const text = `Use {{< ref "x" >}}, {{% y %}} and {{</* z */>}}; {{ .Values.a }}.` + "\n\n```yaml\na: {{< b >}}\n```\n"
	r.write("docs/more/index.md", "# The index\n\n"+text)
	r.write("docs/more/_index.md", "# Another\n\n[index.md](index.md) {{< no end\n")
	r.write("docs/more/a.fr.md", "# Dots\n")
	r.write(nav.Dir+"/40-more.yaml", "title: More\npages:\n  - source: docs/more/a.fr.md\n  - source: docs/more/index.md\n  - {source: docs/more/_index.md, slug: other}\n")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	wantAll(t, "the section", file(t, out, "next/more/index.html"), "The index", "Dots")
	file(t, out, "next/more/a-fr/index.html")
	page := html.UnescapeString(file(t, out, "next/more/index/index.html"))
	wantAll(t, "the page", page, `Use {{< ref "x" >}}, {{% y %}} and {{</* z */>}}; {{ .Values.a }}.`)
	wantAll(t, "its Markdown", file(t, out, "next/more/index/index.md"), text)
	wantAll(t, "a link by a file's name", file(t, out, "next/more/other/index.html"), "href=/thopus/next/more/index/>The index<")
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
		"These are the docs of v0.33, which gets no more fixes", "Read this page for v0.34",
		"href=/thopus/next/guides/moved/", "href="+github+"/tree/v0.32.0/docs",
		"href=/thopus/v0.33/guides/guide/ aria-current=true",
		// Its links, each to where a reader of the site wants to be.
		"href=/thopus/v0.33/guides/linked/>a page", "href=/thopus/v0.33/guides/linked/#part-two",
		"href="+github+"/tree/v0.33.0/chart>", "href="+github+"/blob/v0.33.0/docs/design.md#the-fence",
		"href=\""+github+"/blob/v0.33.0/docs/design.md?plain=1#L3\"",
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
		"![A shot]("+baseURL+"v0.33/files/docs/images/shot.png)",
		"[the design]("+github+"/blob/v0.33.0/docs/design.md#the-fence)", "[the values]("+baseURL+"v0.33/reference/values/index.md#image)")
	wantAll(t, "a generated page's Markdown", file(t, out, "v0.33/reference/values/index.md"),
		"# Chart values\n\n> thopus docs v0.33. Every page, for agents: "+baseURL+"v0.33/llms.txt\n\nWhat the chart takes at v0.33.0.\n\n## `image`\n")
	wantAll(t, "the last page of a section", old, `rel=next href=/thopus/v0.33/guides/linked/><span>Next</span>Linked & more</a>`)
	if last := file(t, out, "v0.33/guides/linked/index.html"); strings.Contains(last, "rel=next") {
		t.Error("the last page of a tab leads out of it")
	}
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

// The bar has a tab for each name in the navigation, and the menu only the
// pages of the current one. A section without a tab is one by itself.
func TestTabs(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.write("docs/more.md", "# More\n\nText.\n")
	r.write(nav.Dir+"/40-more.yaml", "title: Extra\ntab: Guides\npages: [{source: docs/more.md}]\n")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	page := file(t, out, "next/extra/more/index.html")
	_, bar, _ := strings.Cut(page, "class=site-tabs>")
	bar, _, _ = strings.Cut(bar, "</ul>")
	wantAll(t, "the bar", bar, `<a href=/thopus/next/guides/ aria-current=true>Guides</a>`, `<a href=/thopus/next/reference/>Reference</a>`)
	if strings.Contains(bar, "Extra") {
		t.Errorf("a section of another's tab has its own: %s", bar)
	}
	_, menu, _ := strings.Cut(page, "aria-label=Guides>")
	menu, _, _ = strings.Cut(menu, "</aside>")
	wantAll(t, "the menu", menu, "/next/guides/guide/", "/next/guides/some/", "/next/extra/more/ class=hextra-sidebar-active-item aria-current=page")
	if strings.Contains(menu, "/next/reference/") {
		t.Error("the menu has another tab's pages")
	}
}

// A picture has its caption, a link to itself and its size, and the one for
// the dark theme beside it. One in a link of its own, or in a line, has less.
func TestPictures(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="60" viewBox="0 0 80 60"/>`
	page, err := readLanding(module)
	if err != nil {
		t.Fatal(err)
	}
	r.write(page.Picture.Source, svg)
	r.write(content.Dark(page.Picture.Source), svg)
	var shot bytes.Buffer
	if err := png.Encode(&shot, image.NewGray(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	r.write("docs/images/my shot.png", shot.String())
	r.write("docs/images/my shot-dark.png", shot.String())
	r.write("docs/images/one.svg", svg)
	r.write("docs/linked.md", `# Linked & more

![A & B](<images/my shot.png> "What it 'shows'")

![One](images/one.svg)

In ![a line](images/one.svg).

[![Linked](<images/my shot.png>)](guide.md)

## Part two
`)
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	const files = "/thopus/next/files/docs/images/"
	wantAll(t, "a page", file(t, out, "next/guides/linked/index.html"),
		`<figure class=picture><a href=`+files+`my%20shot.png class=only-light><img src=`+files+`my%20shot.png alt="A & B" class=only-light width=4 height=3 loading=lazy></a>`+
			`<a href=`+files+`my%20shot-dark.png class=only-dark><img src=`+files+`my%20shot-dark.png alt="A & B" class=only-dark width=4 height=3 loading=lazy></a>`+
			`<figcaption>What it 'shows'</figcaption></figure>`,
		`<figure class=picture><a href=`+files+`one.svg><img src=`+files+`one.svg alt=One class=drawing width=80 height=60 loading=lazy></a></figure>`,
		`In <img src=`+files+`one.svg alt="a line" class=drawing width=80 height=60 loading=lazy>.`,
		`<a href=/thopus/next/guides/guide/><img src=`+files+`my%20shot.png alt=Linked class=only-light width=4 height=3 loading=lazy><img `,
	)
	file(t, out, "next/files/docs/images/my shot-dark.png")
	wantAll(t, "the first page", file(t, out, "next/index.html"), "class=only-dark width=80 height=60")
	wantAll(t, "its Markdown", file(t, out, "next/guides/linked/index.md"), `"What it 'shows'")`)
}

// The words of the first page are the checkout's for every version, and so is
// its picture. A guide of a version shows the picture that the version had.
func TestLandingPicture(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	page, err := readLanding(module)
	if err != nil {
		t.Fatal(err)
	}
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="60"/>`
	source := page.Picture.Source
	if err := os.Remove(filepath.Join(r.dir, source)); err != nil {
		t.Fatal(err)
	}
	r.release("v0.33.0")
	r.write(source, fmt.Sprintf(svg, 70))
	r.write("docs/linked.md", "# Linked & more\n\n![Then](/"+source+")\n\n## Part two\n")
	r.release("v0.34.0")
	r.write(source, fmt.Sprintf(svg, 80))
	r.write(content.Dark(source), fmt.Sprintf(svg, 80))
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	light, dark := "landing/"+path.Base(source), "landing/"+path.Base(content.Dark(source))
	for _, folder := range []string{"next", "latest", "v0.33"} {
		home := "/thopus/" + folder + "/"
		wantAll(t, "the first page of "+folder, file(t, out, folder+"/index.html"),
			"src="+home+light, "src="+home+dark, "class=only-dark width=80 height=60")
		wantAll(t, "the picture of "+folder, file(t, out, folder+"/"+light), `width="80"`)
		file(t, out, folder+"/"+dark)
	}
	wantAll(t, "a guide of v0.34", file(t, out, "latest/guides/linked/index.html"), "src=/thopus/latest/files/"+source, "width=70 height=60")

	if err := os.Remove(filepath.Join(r.dir, source)); err != nil {
		t.Fatal(err)
	}
	_, log, err = r.build(versions.Next)
	if !errors.Is(err, ErrProblems) {
		t.Errorf("a first page without its picture gives %v", err)
	}
	wantAll(t, "the log", log, "docs/site/landing.yaml: "+source+" does not exist")
}

// The first page shows its drawing above the command, with the words of the
// drawing's own source for who can't see it.
func TestLandingDrawing(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	page, err := readLanding(module)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(module, "../..", strings.TrimSuffix(page.Drawing.Source, ".svg")+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var drawing struct {
		Alt string `yaml:"alt"`
	}
	if err := yaml.Unmarshal(source, &drawing); err != nil {
		t.Fatal(err)
	}
	if page.Drawing.Alt != drawing.Alt {
		t.Errorf("landing.yaml says of its drawing\n%s\nand the drawing\n%s", page.Drawing.Alt, drawing.Alt)
	}
	out, log, err := r.build(versions.Next)
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	first := file(t, out, "next/index.html")
	if d, c := strings.Index(first, "landing/"+path.Base(page.Drawing.Source)), strings.Index(first, "quickstart.sh"); d < 0 || d > c {
		t.Errorf("the drawing is at %d and the command at %d", d, c)
	}
}

// #66: the first page has the numbers of numbers.yaml, in the page and in its
// Markdown, and says nothing of them when there is no report.
func TestLandingNumbers(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.site = strict(t)
	name := filepath.Join(r.site, numbersFile)
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) { // the link to this module's
		t.Fatal(err)
	}
	out, log, err := r.build(versions.Next)
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	if page := file(t, out, "next/index.html") + file(t, out, "next/index.md"); strings.Contains(page, "landing-numbers") ||
		strings.Contains(page, "The factory's numbers") {
		t.Error("the first page speaks of numbers without a report")
	}

	if err := write(name, []byte("report: v0.5.0\nsource: docs/results/v0.5.0.md\nperiod: 6 October to 5 November 2026\n"+
		"numbers:\n  - {value: \"14\", text: changes merged}\n  - {value: $1.01, text: the median cost}\n")); err != nil {
		t.Fatal(err)
	}
	if out, log, err = r.build(versions.Next); err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	report := "https://github.com/JairJosafath/thopus/blob/main/docs/results/v0.5.0.md"
	wantAll(t, "the first page", file(t, out, "next/index.html"), "<strong>14</strong> changes merged",
		"<strong>$1.01</strong> the median cost", "6 October to 5 November 2026", report)
	wantAll(t, "its Markdown", file(t, out, "next/index.md"), "- 14 changes merged", "[the report of v0.5.0]("+report+")")
}

// A release from before one of the guides of the cards has the older cards, to
// guides that it has, though it has a card's guide too, and no link to the
// proof that it lacks.
func TestLandingOlder(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	page, err := readLanding(module)
	if err != nil {
		t.Fatal(err)
	}
	old := page.Older[0]
	first := nav.Dir + "/10-first.yaml"
	now := file(t, r.dir, first)
	r.write(old.Source, "# Old\n\nText.\n")
	r.write(first, "title: First\npages:\n  - source: "+old.Source+"\n")
	r.release("v0.33.0")
	if !slices.ContainsFunc(page.Cards, func(c lead) bool { return c.Source == old.Source }) {
		t.Fatalf("%s is no card of the newest first page: the release below has none of them", old.Source)
	}
	listed := "  - source: " + old.Source + "\n"
	r.write(first, strings.Replace(now, listed, listed+"    was: [first, first/"+strings.TrimSuffix(path.Base(old.Source), ".md")+"]\n", 1))
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	latest, next := file(t, out, "latest/index.html"), file(t, out, "next/index.html")
	wantAll(t, "the older first page", latest, old.Text)
	wantAll(t, "the newest first page", next, page.Proof.Title)
	if strings.Contains(latest, page.Proof.Title) || strings.Contains(next, old.Text) {
		t.Error("a first page has what belongs to the other")
	}
}

// A guide of next is one click from GitHub's editor. A generated page, a list
// and every page of a release lead to what they are made of.
func TestSourceLinks(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.release("v0.33.0")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	for page, want := range map[string]string{
		"next/guides/guide":       "/edit/main/docs/guide.md>Edit this page<",
		"next/reference/values":   "/blob/main/chart/values.yaml>View source on GitHub<",
		"next/guides":             "/tree/main/docs/site/nav>View source on GitHub<",
		"latest/guides/guide":     "/blob/v0.33.0/docs/guide.md>View source on GitHub<",
		"latest/reference/values": "/blob/v0.33.0/chart/values.yaml>View source on GitHub<",
	} {
		wantAll(t, page, file(t, out, page+"/index.html"), "href="+github+want)
	}
	// #694: the report has the page's title, and the version for the form's own field.
	for page, version := range map[string]string{
		"next/guides/guide":   "main+%28docs+of+next%29",
		"latest/guides/guide": "v0.33.0",
		"v0.33/guides/guide":  "v0.33.0",
	} {
		wantAll(t, page, html.UnescapeString(file(t, out, page+"/index.html")),
			"/issues/new?template=bug.yml&title=docs%3A+Guide%3A+&version="+version+`"`, "Report a problem with this page")
	}
}

// What the pages' shape lacks is a problem of next, and of no release.
func TestShape(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.release("v0.33.0")
	r.shape = func(pages []*content.Page) []content.Problem {
		return []content.Problem{{Where: pages[0].Listed, What: "is wrong"}}
	}
	_, log, err := r.build()
	if !errors.Is(err, ErrProblems) || strings.Count(log, "is wrong") != 1 {
		t.Errorf("the build gives %v:\n%s", err, log)
	}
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

func TestMissing(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	if err := write(filepath.Join(out, "guides/a/index.html"), nil); err != nil {
		t.Fatal(err)
	}
	got := missing(out, []*content.Page{{Where: "docs/a.md", URL: "guides/a/"}, {Where: "docs/b.md", URL: "guides/b/"}})
	if len(got) != 1 || got[0].Where != "docs/b.md" {
		t.Errorf("missing = %v", got)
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
	if err := os.Remove(filepath.Join(out, "thesis.txt")); err != nil {
		t.Fatal(err)
	}
	// The second time is after a build that failed halfway.
	for range 2 {
		if err := emptyOut(out); err != nil {
			t.Fatal(err)
		}
		if left, _ := os.ReadDir(out); len(left) != 1 || left[0].Name() != versionsFile {
			t.Errorf("left %v", left)
		}
		if err := os.Mkdir(filepath.Join(out, "next"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// strict is the module's folder with the setting that makes warnings fail.
func strict(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(module)
	if err != nil {
		t.Fatal(err)
	}
	here, err := filepath.Abs(module)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "site.yaml" {
			if err := os.Symlink(filepath.Join(here, e.Name()), filepath.Join(dir, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	set := file(t, module, "site.yaml")
	if strings.Count(set, "\nstrict: false\n") != 1 {
		t.Fatal("site.yaml has no strict: false")
	}
	if err := write(filepath.Join(dir, "site.yaml"), []byte(strings.Replace(set, "\nstrict: false\n", "\nstrict: true\n", 1))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A guide that moved leads on from its old address, in the version that has the
// pointer. One that is planned isn't there yet, and a hidden one is in no menu.
func TestMovedPlannedHidden(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.write("docs/old.md", "# Old\n\nWords that moved.\n")
	r.write("docs/side.md", "# Aside\n\nText.\n")
	const guides = nav.Dir + "/20-guides.yaml"
	r.write(guides, "title: Guides\npages:\n  - {source: docs/guide.md, menu: Guide}\n  - source: docs/linked.md\n"+
		"  - group: Some\n    pages: [{source: docs/old.md}, {source: docs/side.md}]\n")
	r.release("v0.33.0")
	r.write(guides, "title: Guides\nwas: [guides/some]\npages:\n  - {source: docs/guide.md, menu: Guide}\n  - source: docs/linked.md\n"+
		"  - source: docs/old.md\n  - {source: docs/later.md, planned: true}\n  - {source: docs/side.md, hidden: true}\n")
	r.write("docs/old.md", "<!-- moved: docs/linked.md#part-two -->\n# Old\n\n[Part two](linked.md#part-two)\n")
	r.write("docs/guide.md", "# A guide\n\nTo [the old one](old.md#gone), [old.md](old.md),\n[a part](linked.md#part-one) and [aside](side.md).\n")

	// A link to the pointer, or to a heading that is gone, fails; the site is
	// written all the same, and leads the reader on.
	out, log, err := r.build()
	if !errors.Is(err, ErrProblems) {
		t.Fatalf("the build gives %v\n%s", err, log)
	}
	wantAll(t, "the log", log, " 3 problems\n",
		"  docs/guide.md:3: docs/old.md has moved: link to docs/linked.md#part-two\n",
		"  docs/guide.md:4: gone heading: docs/linked.md has no #part-one any more")
	wantAll(t, "the old address", file(t, out, "next/guides/old/index.html"),
		`content="0; url=/thopus/next/guides/linked/#part-two"`, `<link rel="canonical" href="https://docs.example.com/thopus/next/guides/linked/">`, "<h1><a href=")
	wantAll(t, "its Markdown", file(t, out, "next/guides/old/index.md"), "# Old\n", "[Linked & more]("+baseURL+"next/guides/linked/index.md#part-two)")
	if strings.Contains(file(t, out, "next/guides/old/index.html"), "<script>") {
		t.Error("the marker's heading gives way to the reader's")
	}
	wantAll(t, "the old address of a group", file(t, out, "next/guides/some/index.html"),
		`<noscript><meta http-equiv="refresh" content="0; url=/thopus/next/guides/"></noscript>`, "<script>location.replace(document.links[0].href + location.hash)</script>")
	wantAll(t, "the version before", file(t, out, "latest/guides/old/index.html"), "Words that moved.",
		"href=/thopus/next/guides/linked/") // the version menu's
	page := file(t, out, "next/guides/guide/index.html")
	wantAll(t, "a page", page, "href=/thopus/next/guides/linked/#part-two>the old one", "href=/thopus/next/guides/linked/#part-two>Linked & more<",
		"href=/thopus/next/guides/linked/>a part", "href=/thopus/next/guides/side/>aside")
	wantAll(t, "its Markdown", file(t, out, "next/guides/guide/index.md"), "[the old one]("+baseURL+"next/guides/linked/index.md#part-two)")

	_, menu, _ := strings.Cut(page, "aria-label=Guides>")
	menu, _, _ = strings.Cut(menu, "</aside>")
	section := file(t, out, "next/guides/index.html")
	_, section, _ = strings.Cut(section, "<main")
	search, err := filepath.Glob(filepath.Join(out, "next", "*search-data*.json"))
	if err != nil || len(search) != 1 {
		t.Fatalf("the search data is %q, %v", search, err)
	}
	for what, text := range map[string]string{
		"the menu": menu, "the section's page": section, "the first page": file(t, out, "next/index.html"),
		"llms.txt": file(t, out, "next/llms.txt"), "the search": file(t, out, filepath.Join("next", filepath.Base(search[0]))),
	} {
		if strings.Contains(text, "guides/old/") || strings.Contains(text, "later") {
			t.Errorf("%s has a page that moved, or one that isn't there: %s", what, text)
		}
		if found := strings.Contains(text, "guides/side/"); found != (what == "llms.txt" || what == "the search") {
			t.Errorf("%s has the hidden page: %v", what, found)
		}
	}
	aside := file(t, out, "next/guides/side/index.html")
	wantAll(t, "the hidden page", aside, "<h1", "aria-label=Guides>")
	if strings.Contains(aside, "class=pager") {
		t.Error("the hidden page has a page before or after it")
	}

	// Released, the old address stays out of the sitemap.
	r.release("v0.34.0")
	out, log, err = r.build("latest")
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	sitemap := file(t, out, "sitemap.xml")
	wantAll(t, "the sitemap", sitemap, "latest/guides/side/")
	if strings.Contains(sitemap, "guides/old/") {
		t.Error("the sitemap has the old address")
	}
	file(t, out, "latest/guides/old/index.html")
}

// An address that a release published leads somewhere in next: the next release
// has it too.
func TestAddressesStay(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.release("v0.33.0")
	const guides = nav.Dir + "/20-guides.yaml"
	r.write(guides, "title: How it works\npages: [{source: docs/guide.md, url: guides/guide}, {source: docs/linked.md}]\n")
	_, log, err := r.build()
	if !errors.Is(err, ErrProblems) {
		t.Errorf("the build gives %v", err)
	}
	wantAll(t, "the log", log, " 3 problems\n",
		"docs/site/nav: /guides/, an address of v0.33.0, leads nowhere: name it under was",
		"docs/site/nav: /guides/some/, an address", "docs/site/nav: /guides/linked/, an address")

	r.write(guides, "title: How it works\nwas: [guides, guides/some]\npages: [{source: docs/guide.md, url: guides/guide}, {source: docs/linked.md, was: [guides/linked]}]\n")
	r.release("v0.34.0")
	if _, log, err = r.build(); err != nil {
		t.Fatalf("%v\n%s", err, log)
	}

	// Once it leads on in a release, it goes on doing so.
	r.write(guides, "title: How it works\nwas: [guides]\npages: [{source: docs/guide.md, url: guides/guide}, {source: docs/linked.md, was: [guides/linked]}]\n")
	if _, log, err = r.build(); !errors.Is(err, ErrProblems) {
		t.Errorf("the build gives %v", err)
	}
	wantAll(t, "the log", log, "/guides/some/, an old address that v0.34.0 leads on from, leads nowhere")
}

// A release without a navigation of its own has main's. The addresses it had on
// the site lead on there too when main's sections change, also those of a
// section that has none of its guides (#707).
func TestAddressesStayInARelease(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	const guides = nav.Dir + "/20-guides.yaml"
	first, reference, main := file(t, r.dir, nav.Dir+"/10-first.yaml"), file(t, r.dir, nav.Dir+"/30-reference.yaml"), file(t, r.dir, guides)
	if err := os.RemoveAll(filepath.Join(r.dir, nav.Dir)); err != nil {
		t.Fatal(err)
	}
	r.release("v0.33.0")
	r.write(nav.Dir+"/10-first.yaml", first)
	r.write(nav.Dir+"/30-reference.yaml", reference)

	r.site = strict(t)
	addresses := filepath.Join(r.site, published)
	if err := os.Remove(addresses); err != nil { // the link to this module's
		t.Fatal(err)
	}
	if err := write(filepath.Join(addresses, "v0.33.0.txt"), []byte("guides/\nguides/some/\nguides/guide/\nguides/linked/\n")); err != nil {
		t.Fatal(err)
	}
	r.write(guides, main)
	if _, log, err := r.build(); err != nil {
		t.Fatalf("before the change: %v\n%s", err, log)
	}

	const moved = "pages: [{source: docs/guide.md, url: guides/guide}, {source: docs/linked.md, url: guides/linked}]\n"
	r.write(guides, "title: Use it\n"+moved)
	_, log, err := r.build()
	if !errors.Is(err, ErrProblems) {
		t.Errorf("the build gives %v", err)
	}
	wantAll(t, "the log", log, "docs/site/addresses/v0.33.0.txt: /guides/ leads nowhere in v0.33.0", "/guides/some/ leads nowhere in v0.33.0")

	r.write("docs/newer.md", "# Newer\n\nText.\n")
	r.write(nav.Dir+"/25-new.yaml", "title: New\nwas: [guides]\npages:\n  - group: Newest\n    was: [guides/some]\n    pages: [{source: docs/newer.md}]\n")
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	for _, address := range []string{"guides", "guides/some", "new", "new/newest"} {
		wantAll(t, address, file(t, out, "latest/"+address+"/index.html"), "url=/thopus/latest/\"")
	}
	wantAll(t, "the Markdown", file(t, out, "latest/guides/index.md"), "("+baseURL+"latest/index.md)")
	wantAll(t, "next", file(t, out, "next/guides/index.html"), "url=/thopus/next/new/\"")
}

// What a guide's Markdown becomes: a badge beside its heading, whose anchor it
// leaves alone, and lit lines.
func TestBadgeAndLitLines(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.write("docs/reference/status.md", "# Feature status\n\nText.\n")
	r.write(nav.Dir+"/20-guides.yaml", "title: Guides\npages: [{source: docs/guide.md}, {source: docs/linked.md}]\n")
	var body strings.Builder
	body.WriteString("# A guide\n\n")
	for i, badge := range shape.Badges {
		fmt.Fprintf(&body, "## Part %d\n\n[`%s`](reference/status.md)\n\nText.\n\n", i, badge)
	}
	body.WriteString("In a [`experimental`](reference/status.md) line, [`other`](reference/status.md), [to](#part-1).\n\n" +
		"```yaml {filename=\"a.yaml\",hl_lines=[1,\"3-4\"]}\na: 1\nb: 2\nc: 3\nd: 4\n```\n")
	r.write("docs/guide.md", body.String())
	out, log, err := r.build()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	page := file(t, out, "next/guides/guide/index.html")
	for i, badge := range shape.Badges {
		start := strings.Index(page, fmt.Sprintf("<h2 data-hextra-search-id=part-%d>", i))
		if start < 0 {
			t.Fatalf("no heading #part-%d", i)
		}
		heading, _, _ := strings.Cut(page[start:], "</h2>")
		wantAll(t, "a heading", heading, "<a class=status-badge href=/thopus/next/", ">"+badge+"</a>")
	}
	if n := strings.Count(page, "class=status-badge"); n != len(shape.Badges)+1 {
		t.Errorf("the page has %d badges", n)
	}
	wantAll(t, "the page", page, "<code>other</code>", "In a <a class=status-badge ", "a.yaml</div>")
	if n := strings.Count(page, `class="line hl"`); n != 3 {
		t.Errorf("%d lines are lit", n)
	}
	markdown := file(t, out, "next/guides/guide/index.md")
	wantAll(t, "the Markdown", markdown, "## Part 0\n\n[`experimental`]("+baseURL+"next/")
}
