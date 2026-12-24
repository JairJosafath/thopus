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

package nav

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func read(t *testing.T, strict bool, files map[string]string) ([]Section, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[Dir+"/"+name] = &fstest.MapFile{Data: []byte(text)}
	}
	return Read(fsys, strict)
}

func TestRead(t *testing.T) {
	t.Parallel()
	sections, err := read(t, true, map[string]string{
		"20-guides.yaml": `
title: Guides & more
tab: Learn
pages:
  - source: docs/adopt.md
    menu: Adopt a repository
    type: how-to
  - group: Git hosts
    pages:
      - {source: docs/github.md, slug: use-github, search: [octocat, app]}
      - generated: hosts
`,
		"10-get-started.yaml": "{title: Get started, slug: start, pages: [{source: docs/Quick_Start.md}]}",
		"README.md":           "not navigation",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sections[0].Tab != "Get started" || sections[1].Tab != "Learn" {
		t.Errorf("tabs = %q, %q", sections[0].Tab, sections[1].Tab)
	}
	if len(sections) != 2 || sections[0].Slug != "start" || sections[1].Slug != "guides-more" {
		t.Fatalf("sections = %+v", sections)
	}
	if got := sections[0].Pages[0].Slug; got != "quick-start" {
		t.Errorf("slug from the file's name = %q", got)
	}
	guides := sections[1].Pages
	if guides[0].Source != (Name{"docs/adopt.md", 5}) || guides[0].Slug != "adopt" {
		t.Errorf("guide = %+v", guides[0])
	}
	group := guides[1]
	if group.Slug != "git-hosts" || group.Pages[0].Slug != "use-github" || group.Pages[1].Generated.Value != "hosts" {
		t.Errorf("group = %+v", group)
	}
	if got := group.Pages[0].Search; !slices.Equal(got, []string{"octocat", "app"}) {
		t.Errorf("search = %q", got)
	}
}

func TestReadNone(t *testing.T) {
	t.Parallel()
	if sections, err := Read(fstest.MapFS{}, true); err != nil || sections != nil {
		t.Errorf("got %v, %v", sections, err)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, yaml, err string }{
		{"no title", "pages: []", "x.yaml: no title"},
		{"unknown field", "title: A\npages:\n  - {source: docs/a.md, titel: B}", "field titel not found"},
		{"nothing to show", "title: A\npages:\n  - menu: B", "entry 1 of a list has 0"},
		{"two things", "title: A\npages:\n  - {source: docs/a.md, group: B}", "entry 1 of a list has 2"},
		{"type", "title: A\npages:\n  - {source: docs/a.md, type: guide}", `x.yaml:3: type "guide" is none of`},
		{"no Markdown", "title: A\npages:\n  - source: docs/", "x.yaml:3: source"},
		{"pages of a guide", "title: A\npages:\n  - {source: docs/a.md, pages: [{source: docs/b.md}]}", "x.yaml:3: only a group"},
		{"after a group", "title: A\npages:\n  - {group: G, pages: [{source: docs/a.md}]}\n  - source: docs/b.md", `x.yaml:4: docs/b.md comes after the group "G"`},
		{"search of a group", "title: A\npages:\n  - {group: G, search: [a], pages: [{source: docs/a.md}]}", "x.yaml:3: a group has no search"},
		{"a planned group", "title: A\npages:\n  - {group: G, planned: true, pages: [{source: docs/a.md}]}", "x.yaml:3: only a guide is planned or hidden"},
		{"hidden generated pages", "title: A\npages:\n  - {generated: g, hidden: true}", "x.yaml:3: only a guide is planned or hidden"},
		{"an old address of generated pages", "title: A\npages:\n  - {generated: g, was: [a]}", "x.yaml:3: generated pages have no was"},
		{"a group's limit", "title: A\npages:\n  - {group: G, limit: 9, pages: [{source: docs/a.md}]}", "x.yaml:3: only a guide has a limit"},
		{"a limit below nothing", "title: A\npages:\n  - {source: docs/a.md, limit: -1}", "x.yaml:3: limit is -1"},
		{"inside a group", "title: A\npages:\n  - group: G\n    pages:\n      - {source: docs/a.md, type: x}", "x.yaml:5: type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := read(t, true, map[string]string{"x.yaml": tc.yaml})
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want %q", err, tc.err)
			}
		})
	}
	if _, err := read(t, false, map[string]string{"x.yaml": "{title: A, new: field}"}); err != nil {
		t.Errorf("a tag's unknown field: %v", err)
	}
}
