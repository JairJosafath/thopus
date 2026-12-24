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
	const good = "\n\nText.\n\n## What you need\n"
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
		"headings of its own": {[]*content.Page{body("how-to", "\n\n## 1. Do it\n\n### More\n")}, nil},
		"what it takes after a step": {
			[]*content.Page{body("how-to", "\n\n## Choose\n\n### 1. Do it\n\n## What you need\n")},
			[]string{`docs/a.md:7: a how-to says what it takes before its first step, which is on line 5: move "## What you need" above it`},
		},
		"what it takes before a step": {[]*content.Page{body("how-to", "\n\n## Choose\n\n## What you need\n\n## 1. Do it\n")}, nil},
		"no headings":                 {[]*content.Page{body("explanation", "\n\nText.\n")}, nil},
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
		"a badge of its own words": {
			[]*content.Page{body("reference", "\n\n[`experimental`](reference/status.md) [`nearly done`](reference/status.md#x)\n[`x`](b.md) [status](reference/status.md)\n")},
			[]string{"docs/a.md:3: no badge says \"nearly done\": make it one of `experimental`, `tested against a stand-in`"},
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
		got := slices.DeleteFunc(Check(c.pages), func(p content.Problem) bool { return p.Warning }) // see TestLength
		ok := slices.EqualFunc(got, c.want, func(p content.Problem, want string) bool {
			return strings.HasPrefix(p.String(), want)
		})
		if !ok {
			t.Errorf("%s: the problems are %q, want %q", name, got, c.want)
		}
	}
}

func TestLength(t *testing.T) {
	t.Parallel()
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) + "\n\n" }
	const (
		drawing = "![A drawing with an alt text that is long](x.svg)\n\n"
		code    = "```sh\nmany words that nobody counts\n```\n\n"
	)
	for name, c := range map[string]struct {
		kind  string
		limit int
		body  string
		want  []string // the starts of the warnings
	}{
		"an explanation":        {"explanation", 0, words(60) + drawing + words(40) + words(40) + code + words(560), nil},
		"no drawing":            {"explanation", 0, words(10) + "![The UI](x.webp)\n\n" + code, []string{"docs/a.md:1: an explanation without a drawing"}},
		"a late drawing":        {"explanation", 0, words(61) + drawing, []string{"docs/a.md:1: the first drawing of this explanation comes after 61 words: at most 60"}},
		"a long explanation":    {"explanation", 0, drawing + words(701), []string{"docs/a.md:1: 701 words, and at most 700"}},
		"a tutorial":            {"tutorial", 0, words(650), nil},
		"a long tutorial":       {"tutorial", 0, words(651), []string{"docs/a.md:1: 651 words, and at most 650"}},
		"a how-to":              {"how-to", 0, words(750) + code, nil},
		"a long how-to":         {"how-to", 0, words(751), []string{"docs/a.md:1: 751 words, and at most 750"}},
		"a long reference":      {"reference", 0, code + words(5000) + code, nil},
		"a limit of its own":    {"how-to", 900, words(900), nil},
		"more than that":        {"reference", 90, words(91), []string{"docs/a.md:1: 91 words, and at most 90"}},
		"a caption is read too": {"how-to", 3, "![x](x.webp \"A caption of five words\")\n", []string{"docs/a.md:1: 5 words, and at most 3"}},
		"many words between":    {"how-to", 0, code + words(81) + code, []string{"docs/a.md:7: 81 words in 1 paragraphs before the next thing to look at: at most 80 in 2"}},
		"many paragraphs":       {"how-to", 0, drawing + words(1) + words(1) + words(1) + "| a |\n| - |\n", []string{"docs/a.md:5: 3 words in 3 paragraphs before"}},
		"a list between":        {"how-to", 0, code + "- " + words(41) + "- " + words(41) + code, []string{"docs/a.md:7: 82 words in 0 paragraphs before"}},
		"Mermaid":               {"how-to", 0, "```mermaid\nflowchart LR\n```\n", []string{"docs/a.md:4: a Mermaid diagram"}},
	} {
		page := &content.Page{
			Source: "docs/a.md", Menu: "A", Section: "guides", Type: c.kind, Limit: c.limit,
			Body: "\n\n" + c.body, Described: true, Guide: true,
		}
		got := Check([]*content.Page{page})
		ok := slices.EqualFunc(got, c.want, func(p content.Problem, want string) bool {
			return p.Warning && strings.HasPrefix(p.String(), want)
		})
		if !ok {
			t.Errorf("%s: the warnings are %+v, want %q", name, got, c.want)
		}
		if page.Section = "contribute"; len(Check([]*content.Page{page})) > 0 {
			t.Errorf("%s: a page of the project's own is held to it", name)
		}
	}
}
