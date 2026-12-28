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

package content

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

// kinds is a generator: a page for each file under crds/.
type kinds struct{ err error }

func (kinds) Name() string { return "kinds" }
func (g kinds) Pages(v generate.Version) ([]generate.Page, error) {
	files, err := fs.Glob(v.Files, "crds/*.yaml")
	if err != nil || g.err != nil {
		return nil, errors.Join(err, g.err)
	}
	var pages []generate.Page
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(file, "crds/"), ".yaml")
		pages = append(pages, generate.Page{
			Slug: "resources/" + name, Title: name, Body: "\nThe kind " + name + " at " + v.Ref + ".\n",
			Source: file, StandsFor: []string{file},
		})
	}
	return pages, nil
}

func collect(t *testing.T, complete bool, gens []generate.Generator, files map[string]string) *Set {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	sections, err := nav.Read(fsys, true)
	if err != nil {
		t.Fatal(err)
	}
	set, err := Collect(Input{
		Version:  generate.Version{Name: "next", Ref: "main", Files: fsys},
		Sections: sections, Generators: gens, Complete: complete,
		MayBeUnlisted: func(guide string) bool { return strings.HasPrefix(guide, "docs/plans/") },
	})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func problems(s *Set) string {
	lines := make([]string, len(s.Problems))
	for i, p := range s.Problems {
		lines[i] = p.String()
	}
	return strings.Join(lines, "\n")
}

var site = map[string]string{
	nav.Dir + "/10-guides.yaml": `
title: Guides
description: How to use <name>.
pages:
  - {source: docs/adopt.md, menu: Adopt}
  - {source: docs/moved.md, url: old/place}
  - group: Git hosts
    pages:
      - {source: docs/github.md, type: how-to}
  - group: Nothing here
    pages: []
`,
	nav.Dir + "/20-reference.yaml": "{title: Reference, pages: [{generated: kinds}]}",
	nav.Dir + "/30-empty.yaml":     "{title: Empty, pages: []}",
	"docs/adopt.md":                "# Adopt a repository\n\nTake one you have.\n\n![shot](images/a.png) [spec](design.md#there) [kind](../crds/crew.yaml)\n",
	"docs/github.md":               "# GitHub\n\nYour organization.\n",
	"docs/moved.md":                "# Moved\n\nText.\n",
	"docs/design.md":               "# Design\n## There\n",
	"docs/images/a.png":            "",
	"docs/images/a-dark.png":       "",
	"docs/plans/later.md":          "# Later\n",
	"crds/crew.yaml":               "",
	"crds/unit.yaml":               "",
}

func with(changes map[string]string) map[string]string {
	files := map[string]string{}
	for _, m := range []map[string]string{site, changes} {
		for name, text := range m {
			if files[name] = text; text == "gone" {
				delete(files, name)
			}
		}
	}
	return files
}

func TestCollect(t *testing.T) {
	t.Parallel()
	set := collect(t, true, []generate.Generator{kinds{}}, with(map[string]string{
		nav.Dir + "/10-guides.yaml": strings.Replace(site[nav.Dir+"/10-guides.yaml"], "pages:\n", "pages:\n  - {source: docs/design.md}\n", 1),
	}))
	if len(set.Problems) > 0 {
		t.Fatal(problems(set))
	}
	got := make([]string, 0, len(set.All))
	for _, p := range set.All {
		got = append(got, p.File+" "+p.URL)
	}
	slices.Sort(got)
	want := []string{
		"guides/_index.md guides/",
		"guides/git-hosts/_index.md guides/git-hosts/",
		"guides/git-hosts/page-github.md guides/github/",
		"guides/page-adopt.md guides/adopt/",
		"guides/page-design.md guides/design/",
		"guides/page-moved.md old/place/",
		"reference/_index.md reference/",
		"reference/page-resources-crew.md reference/resources/crew/",
		"reference/page-resources-unit.md reference/resources/unit/",
	}
	if !slices.Equal(got, want) {
		t.Errorf("pages:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if p := set.Links["crds/crew.yaml"]; p == nil || p.Title != "crew" || p.Type != "reference" || !strings.Contains(p.Body, "at main") {
		t.Errorf("the page that stands for crds/crew.yaml = %+v", p)
	}
	if !set.Images["docs/images/a.png"] || !set.Images["docs/images/a-dark.png"] {
		t.Errorf("Images = %v", set.Images)
	}
	if p := set.Links["docs/github.md"]; p.Section != "guides" || p.Listed != nav.Dir+"/10-guides.yaml:10" || p.Described || !p.Guide {
		t.Errorf("the page of docs/github.md = %+v", p)
	}
	if guides := set.in.Guides; len(guides) != 4 || guides[3] != (generate.Guide{File: "docs/github.md", Section: "guides"}) {
		t.Errorf("Guides = %v", guides)
	}
	if set.Anchors["docs/design.md"] != nil {
		t.Error("the headings of a published page are Hugo's to know")
	}
	wantBody := `

How to use \<name>.

- [Design](/@guides/design)
- [Adopt](/@guides/adopt)
  Take one you have.
- [Moved](/@old/place)
  Text.

## Git hosts

- [GitHub](/@guides/github)
  Your organization.
`
	if body := set.Sections[0].Body; body != wantBody {
		t.Errorf("the section's page:\n%s", body)
	}
}

// The page of a section or a group links to the guides that its description
// names. A card and a search engine get the words alone.
func TestDescriptionLinks(t *testing.T) {
	t.Parallel()
	const guides = nav.Dir + "/10-guides.yaml"
	files := with(map[string]string{guides: `
title: Guides
description: Start with [an *old* app](docs/adopt.md), then [Lost](docs/lost.md) or [the web](https://example.com/x).
pages:
  - group: Git hosts
    description: Read [Adopt](docs/adopt.md#one) first.
    pages:
      - {source: docs/github.md, search: [octocat]}
      - {source: docs/adopt.md, description: "Take [one](docs/moved.md)."}
      - {source: docs/moved.md}
`})
	set := collect(t, false, nil, files)
	section, group := set.Sections[0], set.Sections[0].Children[0]
	if want := "Start with an *old* app, then Lost or the web."; section.Description != want {
		t.Errorf("the section's description is %q, want %q", section.Description, want)
	}
	// A tag may lack a guide that today's navigation links to.
	if want := "Start with [an \\*old\\* app](docs/adopt.md), then Lost or [the web](https://example.com/x).\n"; !strings.Contains(section.Body, want) {
		t.Errorf("the section's page is %s\nwithout %s", section.Body, want)
	}
	if !strings.Contains(group.Body, "Read [Adopt](docs/adopt.md#one) first.\n") || !strings.Contains(group.Body, "  Take one.\n") {
		t.Errorf("the group's page is %s", group.Body)
	}
	if got := set.Links["docs/github.md"].Search; !slices.Equal(got, []string{"octocat"}) {
		t.Errorf("the page is found by %q", got)
	}
	// On next the link stays, for the build to call it dead.
	if next := collect(t, true, []generate.Generator{kinds{}}, files); !strings.Contains(next.Sections[0].Body, "[Lost](docs/lost.md)") {
		t.Errorf("next leaves out a dead link: %s", next.Sections[0].Body)
	}
}

// A tab leads to its first section. The page of that one goes on with the
// pages of the others, or a reader who looks for them has only the menu.
func TestSectionsOfOneTab(t *testing.T) {
	t.Parallel()
	set := collect(t, false, nil, with(map[string]string{
		nav.Dir + "/10-guides.yaml": "title: Start\npages:\n  - {source: docs/adopt.md}\n",
		nav.Dir + "/20-more.yaml": "title: Install\ntab: Start\ndescription: Read [GitHub](docs/github.md) first.\n" +
			"pages:\n  - {source: docs/github.md, menu: GitHub, description: How.}\n",
	}))
	want := "\n## Install\n\nRead [GitHub](docs/github.md) first.\n\n- [GitHub](/@install/github)\n  How.\n"
	if body := set.Sections[0].Body; !strings.HasSuffix(body, want) {
		t.Errorf("the page of the tab is\n%s\nand doesn't end with\n%s", body, want)
	}
	if body := set.Sections[1].Body; strings.Contains(body, "adopt.md") || strings.Contains(body, "## ") {
		t.Errorf("the page of the second section is\n%s", body)
	}
}

func TestCollectAnchorsOnGitHub(t *testing.T) {
	t.Parallel()
	set := collect(t, false, nil, site)
	if !set.Anchors["docs/design.md"]["there"] {
		t.Errorf("Anchors = %v", set.Anchors)
	}
}

func TestCollectProblems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		files map[string]string
		gen   kinds
		want  string // the problem on next, and
		tag   bool   // whether a tag has it too
	}{
		{"a listed guide is missing", map[string]string{"docs/adopt.md": "gone"}, kinds{}, nav.Dir + "/10-guides.yaml:5: docs/adopt.md does not exist", false},
		{"a guide is not listed", map[string]string{"docs/deep/new.md": "# New\n"}, kinds{}, "docs/deep/new.md: no file of docs/site/nav lists this guide", false},
		{"a generator is not listed", map[string]string{nav.Dir + "/20-reference.yaml": "gone"}, kinds{}, `no file lists the generated pages "kinds"`, false},
		{"no title", map[string]string{"docs/adopt.md": "Adopt\n"}, kinds{}, "docs/adopt.md:1: line 1 is not a title", true},
		{"raw HTML", map[string]string{"docs/adopt.md": "# A\n\nfine\n\na <name> here\n"}, kinds{}, "docs/adopt.md:5: raw HTML, which the site leaves out: <name>:", true},
		{"one address twice", map[string]string{nav.Dir + "/15-more.yaml": "{title: More, slug: guides, pages: [{source: docs/plans/later.md, slug: adopt}]}"}, kinds{}, "docs/plans/later.md and docs/adopt.md have the same address, /guides/adopt/", true},
		{"one guide twice", map[string]string{nav.Dir + "/15-more.yaml": "{title: More, pages: [{source: docs/adopt.md}]}"}, kinds{}, "docs/adopt.md and docs/adopt.md both stand for docs/adopt.md", true},
		{"a generator fails", nil, kinds{errors.New("bad schema")}, `generated pages "kinds": bad schema`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := with(tc.files)
			delete(files, "docs/design.md")
			gens := []generate.Generator{tc.gen}
			if got := problems(collect(t, true, gens, files)); !strings.Contains(got, tc.want) || strings.Count(got, "\n") > 0 {
				t.Errorf("next: %s\nwant only: %s", got, tc.want)
			}
			if got := problems(collect(t, false, gens, files)); strings.Contains(got, tc.want) != tc.tag {
				t.Errorf("a tag: %q", got)
			}
		})
	}
}

// The lines of a generated page count from its own first one.
// What a check finds is a problem of next, on a guide's own line, and no
// problem of a tag.
func TestChecks(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		nav.Dir + "/10-guides.yaml": {Data: []byte("{title: Guides, pages: [{source: docs/a.md}]}")},
		"docs/a.md":                 {Data: []byte("# A\n\nText.\n\nWrong.\n")},
	}
	sections, err := nav.Read(fsys, true)
	if err != nil {
		t.Fatal(err)
	}
	wrong := func(generate.Version) (func(string) []generate.Fault, error) {
		return func(body string) []generate.Fault {
			before, _, found := strings.Cut(body, "Wrong")
			if !found {
				return nil
			}
			return []generate.Fault{{Line: 1 + strings.Count(before, "\n"), What: "is wrong"}}
		}, nil
	}
	broken := func(generate.Version) (func(string) []generate.Fault, error) { return nil, errors.New("no schema") }
	for _, c := range []struct {
		complete       bool
		check          generate.Check
		problems, fail string
	}{
		{true, wrong, "docs/a.md:5: is wrong", ""},
		{false, wrong, "", ""},
		{true, broken, "", "no schema"},
	} {
		set, err := Collect(Input{
			Version: generate.Version{Files: fsys}, Sections: sections, Complete: c.complete,
			Checks: []generate.Check{c.check}, MayBeUnlisted: func(string) bool { return false },
		})
		if c.fail != "" {
			if err == nil || !strings.Contains(err.Error(), c.fail) {
				t.Errorf("the error is %v, want %s", err, c.fail)
			}
		} else if err != nil || problems(set) != c.problems {
			t.Errorf("the problems are %q, %v; want %q", problems(set), err, c.problems)
		}
	}
}

func TestGeneratedHTML(t *testing.T) {
	t.Parallel()
	set := collect(t, true, []generate.Generator{html{}}, map[string]string{
		nav.Dir + "/20-reference.yaml": "{title: Reference, pages: [{generated: html}]}",
	})
	if got, want := problems(set), "generated html/a:2: raw HTML, which the site leaves out: <name>:"; !strings.HasPrefix(got, want) {
		t.Errorf("problems = %s, want %s", got, want)
	}
}

type html struct{}

func (html) Name() string { return "html" }
func (html) Pages(generate.Version) ([]generate.Page, error) {
	return []generate.Page{{Slug: "a", Title: "A", Body: "one\ntwo <name>\n"}}, nil
}

func TestTwin(t *testing.T) {
	t.Parallel()
	old := collect(t, false, nil, site)
	now := collect(t, false, nil, with(map[string]string{
		nav.Dir + "/10-guides.yaml": "{title: Guides, pages: [{source: docs/adopt.md, slug: adopting}]}",
		"docs/adopt.md":             "gone",
	}))
	if now.Twin(old.Links["docs/adopt.md"]) != nil {
		t.Error("a guide that is gone has a twin")
	}
	now = collect(t, false, nil, with(map[string]string{
		nav.Dir + "/10-guides.yaml": "{title: Guides, pages: [{source: docs/adopt.md, slug: adopting}, {source: docs/new.md, slug: github}]}",
		"docs/new.md":               "# New\n",
	}))
	for source, want := range map[string]string{
		"docs/adopt.md":  "guides/adopting/", // moved: found by its file
		"docs/github.md": "guides/github/",   // rewritten in another file: found by its address
		"docs/moved.md":  "",
	} {
		url := ""
		if twin := now.Twin(old.Links[source]); twin != nil {
			url = twin.URL
		}
		if url != want {
			t.Errorf("the twin of %s is at %q, want %q", source, url, want)
		}
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	for _, tc := range [][3]string{
		{"docs/a.md", "b.md", "docs/b.md"},
		{"docs/x/a.md", "../../NOTES.md", "NOTES.md"},
		{"docs/a.md", "/config/crd/", "config/crd"},
		{"docs/a.md", "../../out.md", "../out.md"},
	} {
		if got := Resolve(tc[0], tc[1]); got != tc[2] {
			t.Errorf("Resolve(%s, %s) = %s, want %s", tc[0], tc[1], got, tc[2])
		}
	}
}

// place is a navigation with one guide of each sort: one that stays, a
// pointer, one that is planned and one that is hidden.
const place = `
title: Guides
description: First [Adopt](docs/adopt.md), then [Later](docs/later.md#x).
was: [start]
pages:
  - {source: docs/adopt.md, was: [adopt, /old/adopt/]}
  - {source: docs/moved.md, url: old/place, was: [older/place]}
  - {source: docs/later.md, planned: true}
  - {source: docs/github.md, hidden: true}
`

func TestMovedPlannedHidden(t *testing.T) {
	t.Parallel()
	files := with(map[string]string{
		nav.Dir + "/10-guides.yaml": place,
		"docs/adopt.md":             "# Adopt\n\nSee [this](moved.md#gone)\nand [that](https://example.com/moved.md).\n\n## The part\n",
		"docs/design.md":            "gone",
		"docs/moved.md":             "<!-- moved: docs/adopt.md#the-part -->\n# Moved\n\nSee [the part](adopt.md#the-part).\n",
	})
	set := collect(t, true, []generate.Generator{kinds{}}, files)
	if want := "docs/adopt.md:3: docs/moved.md has moved: link to docs/adopt.md#the-part"; problems(set) != want || set.Problems[0].Warning {
		t.Errorf("the problems are %+v, want the problem %q", set.Problems, want)
	}
	adopt := set.byURL["guides/adopt/"]
	want := []Moved{
		{URL: "old/place/", Source: "docs/moved.md", Title: "Moved", To: adopt, Anchor: "the-part"},
		{URL: "older/place/", Title: "Moved", To: adopt, Anchor: "the-part"},
		{URL: "adopt/", Title: "Adopt", To: adopt},
		{URL: "old/adopt/", Title: "Adopt", To: adopt},
		{URL: "start/", Title: "Guides", To: set.Sections[0]},
	}
	if !slices.Equal(set.Moved, want) {
		t.Errorf("moved = %+v, want %+v", set.Moved, want)
	}
	if got := set.Sections[0].Children; len(got) != 1 || got[0] != adopt {
		t.Errorf("the menu has %+v", got)
	}
	if body := set.Sections[0].Body; !strings.Contains(body, "then Later.") || strings.Contains(body, "GitHub") {
		t.Errorf("the section's page is %q", body)
	}
	hidden := set.Links["docs/github.md"]
	if hidden == nil || !hidden.Hidden || hidden.URL != "guides/github/" || hidden.File != "page-guides-github.md" || hidden.Tab != "Guides" {
		t.Errorf("the hidden page is %+v", hidden)
	}
	if set.Links["docs/moved.md"] != adopt {
		t.Error("a link to a pointer doesn't lead to its page")
	}

	files["docs/later.md"] = "# Later\n\n## X\n"
	set = collect(t, true, []generate.Generator{kinds{}}, files)
	if got := set.Sections[0].Children; len(got) != 2 || got[1].Title != "Later" || !strings.Contains(set.Sections[0].Body, "[Later](docs/later.md#x)") {
		t.Errorf("a planned page that exists isn't there: %+v", got)
	}

	// The version before has the guide where the pointer is now.
	old := collect(t, false, nil, site)
	if set.Twin(old.Links["docs/moved.md"]) != set.Links["docs/adopt.md"] {
		t.Error("the page of an older version doesn't lead to the one with its text")
	}
}

// An old address is a folder of the version that no page has. What else it says
// is written nowhere.
func TestWrongOldAddresses(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"", "/", ".", "..", "../../outside", "guides/../../outside", "a//b", "./a", `a\b`, "a#b", "a?b", "a%2e", "guides/adopt", "guides"} {
		for what, c := range map[string]struct{ old, line string }{
			"a section's": {"was: [start]", ""}, "a guide's": {"was: [adopt, /old/adopt/]", ":6"}, "a pointer's": {"was: [older/place]", ":7"},
		} {
			set := collect(t, true, []generate.Generator{kinds{}}, with(map[string]string{
				nav.Dir + "/10-guides.yaml": strings.Replace(place, c.old, "was: ['"+address+"']", 1),
				"docs/moved.md":             "<!-- moved: docs/adopt.md -->\n# Moved\n\n[Adopt](adopt.md)\n",
				"docs/adopt.md":             "# Adopt\n", "docs/design.md": "gone",
			}))
			got := problems(set)
			if !strings.HasPrefix(got, nav.Dir+"/10-guides.yaml"+c.line+": ") || strings.Contains(got, "\n") {
				t.Errorf("%s old address %q gives the problems %q", what, address, got)
			}
			if slices.ContainsFunc(set.Moved, func(m Moved) bool { return strings.Trim(m.URL, "/") == strings.Trim(address, "/") }) {
				t.Errorf("%s old address %q is written", what, address)
			}
		}
	}
}

func TestWrongPointers(t *testing.T) {
	t.Parallel()
	const text = "\n# Moved\n\n[Adopt](adopt.md)\n"
	for name, c := range map[string]struct{ nav, moved, want string }{
		"no such page":    {place, "<!-- moved: docs/none.md -->" + text, "docs/moved.md:1: moved to docs/none.md, which is no page of the site"},
		"to a planned":    {place, "<!-- moved: docs/later.md -->" + text, "docs/moved.md:1: moved to docs/later.md, which is no page"},
		"no such heading": {place, "<!-- moved: docs/adopt.md#none -->" + text, "docs/moved.md:1: moved to docs/adopt.md, which has no heading #none"},
		"to itself":       {place, "<!-- moved: docs/moved.md -->" + text, "docs/moved.md:1: moved to docs/moved.md, which has moved itself"},
		"no title":        {place, "<!-- moved: docs/adopt.md -->\n[Adopt](adopt.md)\n", "docs/moved.md:1: a pointer has its title"},
		"no link":         {place, "<!-- moved: docs/adopt.md -->\n# Moved\n", "docs/moved.md:1: a pointer has a link to docs/adopt.md"},
		"not the marker":  {place, "<!-- moved docs/adopt.md -->" + text, "docs/moved.md:1: line 1 is not a title"},
		"a page's address": {strings.Replace(place, "url: old/place", "url: guides/adopt", 1), "<!-- moved: docs/adopt.md -->" + text,
			nav.Dir + "/10-guides.yaml:7: /guides/adopt/ is the address of docs/adopt.md"},
		"one address twice": {strings.Replace(place, "url: old/place", "url: adopt", 1), "<!-- moved: docs/adopt.md -->" + text,
			nav.Dir + "/10-guides.yaml:6: " + nav.Dir + "/10-guides.yaml:7 has the old address /adopt/ too"},
		"raw HTML":         {place, "<!-- moved: docs/adopt.md -->" + text + "\nA <br> word.\n", "docs/moved.md:6: raw HTML, which the site leaves out: <br>"},
		"a gone heading":   {place, "<!-- moved: docs/adopt.md -->\n" + text + "[x](adopt.md#none)\n", "docs/moved.md:6: gone heading: docs/adopt.md has no #none"},
		"its own heading":  {place, "<!-- moved: docs/adopt.md -->" + text + "[x](#none)\n", "docs/moved.md:5: bad anchor: this page has no heading #none"},
		"a file's heading": {place, "<!-- moved: docs/adopt.md -->" + text + "[x](plans/later.md#none)\n", "docs/moved.md:5: bad anchor: docs/plans/later.md has no heading #none"},
		"a kind's heading": {place, "<!-- moved: docs/adopt.md -->" + text + "[x](/crds/crew.yaml#none)\n", "docs/moved.md:5: bad anchor: crds/crew.yaml has no heading #none"},
		"a dead link":      {place, "<!-- moved: docs/adopt.md -->" + text + "[x](none.md)\n", "docs/moved.md:5: dead link: docs/none.md is not in the repository"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			set := collect(t, true, []generate.Generator{kinds{}}, with(map[string]string{
				nav.Dir + "/10-guides.yaml": c.nav, "docs/moved.md": c.moved, "docs/design.md": "gone", "docs/adopt.md": "# Adopt\n",
			}))
			if got := problems(set); !strings.HasPrefix(got, c.want) || strings.Contains(got, "\n") {
				t.Errorf("the problems are %q, want %q", got, c.want)
			}
		})
	}
}

// TestGuideInAnotherFolder: a guide that changes folder keeps its page in a
// release that has main's navigation and the guide at its old place, and the
// file left there leads on, for a reader of GitHub (#880).
func TestGuideInAnotherFolder(t *testing.T) {
	t.Parallel()
	const list = "{title: Guides, description: \"Start with [Adopt](docs/guides/adopt.md#one).\", pages: [{source: docs/guides/adopt.md, before: docs/adopt.md}]}"
	const pointer = "<!-- moved: docs/guides/adopt.md -->\n# Adopt\n\nThis is now [Adopt](guides/adopt.md).\n"
	files := func(guide, old string) map[string]string {
		all := map[string]string{nav.Dir + "/10-guides.yaml": list, "docs/guides/adopt.md": guide, "docs/adopt.md": old}
		for name, text := range all {
			if text == "" {
				delete(all, name)
			}
		}
		return all
	}

	release := collect(t, false, nil, files("", "# Adopt\n\n## One\n"))
	p := release.byURL["guides/adopt/"]
	if p == nil || p.Source != "docs/adopt.md" || p.Named != "docs/guides/adopt.md" || problems(release) != "" {
		t.Fatalf("a release with the guide at its old place has %+v, problems %q", p, problems(release))
	}
	if release.Links["docs/adopt.md"] != p || release.Links["docs/guides/adopt.md"] != p {
		t.Error("a link by the old or the new place doesn't lead to the page")
	}
	if g := release.in.Guides; len(g) != 1 || g[0].File != "docs/adopt.md" {
		t.Errorf("the generators read %+v", g)
	}

	for name, c := range map[string]struct {
		guide, old, want string
	}{
		"no file left": {"# Adopt\n\n## One\n", "", ""},
		"a pointer":    {"# Adopt\n\n## One\n", pointer, ""},
		"a link to it": {"# Adopt\n\n## One\n\n[x](../adopt.md)\n", pointer, "docs/guides/adopt.md:5: docs/adopt.md has moved: link to docs/guides/adopt.md"},
		"a copy":       {"# Adopt\n\n## One\n", "# Adopt\n", "docs/adopt.md:1: docs/adopt.md has moved to docs/guides/adopt.md: make this a pointer to it, or delete it"},
	} {
		set := collect(t, true, nil, files(c.guide, c.old))
		if got := problems(set); !strings.HasPrefix(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%s: the problems are %q, want %q", name, got, c.want)
		}
		if p := set.byURL["guides/adopt/"]; p == nil || p.Source != "docs/guides/adopt.md" || len(set.Moved) != 0 {
			t.Errorf("%s: the page is %+v, and %+v lead on", name, p, set.Moved)
		}
	}
}
