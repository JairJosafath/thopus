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

package shape

import (
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	const good = "\n\nText.\n\n## What you need\n\n## Next steps\n"
	// guide is a right one, for a case to change.
	guide := func(change func(*content.Page)) *content.Page {
		p := &content.Page{
			Source: "docs/a.md", Listed: "nav/a.yaml:3", Menu: "A", Section: "guides",
			Type: "how-to", Body: good, Described: true, Guide: true,
		}
		if change != nil {
			change(p)
		}
		return p
	}
	body := func(kind, text string) *content.Page {
		return guide(func(p *content.Page) { p.Type, p.Body = kind, text })
	}
	for name, c := range map[string]struct {
		pages []*content.Page
		want  []string // the starts of the problems
	}{
		"right": {[]*content.Page{guide(nil)}, nil},
		"no description": {
			[]*content.Page{guide(func(p *content.Page) { p.Described = false })},
			[]string{"nav/a.yaml:3: docs/a.md has no description"},
		},
		"nothing about what it takes": {
			[]*content.Page{body("how-to", "\n\n### What you need\n\n## Next steps\n")},
			[]string{`docs/a.md:1: a how-to says what it takes before its first step: add a heading "## What you need"`},
		},
		"no way on": {
			[]*content.Page{body("tutorial", "\n\n## What you need\n\n## Next steps\n\n## More\n\n### Deep\n")},
			[]string{"docs/a.md:7: a page of type tutorial ends by saying where to go"},
		},
		"what it takes after a step": {
			[]*content.Page{body("how-to", "\n\n## Choose\n\n### 1. Do it\n\n## What you need\n\n## Next steps\n")},
			[]string{`docs/a.md:7: a how-to says what it takes before its first step, which is on line 5: move "## What you need" above it`},
		},
		"what it takes before a step": {[]*content.Page{body("how-to", "\n\n## Choose\n\n## What you need\n\n## 1. Do it\n\n## Next steps\n")}, nil},
		"no headings":                 {[]*content.Page{body("explanation", "\n\nText.\n")}, []string{"docs/a.md:1: a page of type explanation ends"}},
		"a reference":                 {[]*content.Page{body("reference", "\n\nText.\n")}, nil},
		"a page of no type": {
			[]*content.Page{body("", "\n\nText.\n")},
			[]string{"nav/a.yaml:3: docs/a.md has no type"},
		},
		"links to plans": {
			[]*content.Page{body("reference", "\n\n[a](plans/x.md#y), [b](design.md) and\n[c](../docs/plans/).\n"+
				"[d](https://github.com/JairJosafath/thopus/blob/main/docs/plans/x.md#y), and [e](https://example.com/docs/plans/).\n")},
			[]string{"docs/a.md:3: a link to plans/x.md#y, a plan", "docs/a.md:4: a link to ../docs/plans/, a plan", "docs/a.md:5: a link to https://"},
		},
		"a page of the project's own": {
			[]*content.Page{guide(func(p *content.Page) { p.Section, p.Body = "contribute", "\n\n[a](plans/x.md)\n" })}, nil,
		},
		"two of one title": {
			[]*content.Page{{Menu: "A", Listed: "nav/b.yaml:1"}, guide(nil)},
			[]string{`nav/a.yaml:3: the menu has "A" twice, here and at nav/b.yaml:1`},
		},
		"a generated page": {[]*content.Page{{Menu: "B", Type: "how-to", Body: "\n[a](/docs/plans/x.md)\n"}}, nil},
	} {
		got := Check(c.pages)
		ok := slices.EqualFunc(got, c.want, func(p content.Problem, want string) bool {
			return strings.HasPrefix(p.String(), want)
		})
		if !ok {
			t.Errorf("%s: the problems are %q, want %q", name, got, c.want)
		}
	}
}
