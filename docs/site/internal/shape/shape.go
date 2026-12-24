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

// Package shape checks what docs/dev/writing.md asks of a page and a program
// can see: that a reader finds what a guide is about, what it needs, and where
// to go next.
package shape

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

const (
	need = "What you need"
	next = "Next steps"
)

// contribute is the section that is exempt from the rules of a guide's text:
// its pages are the repository's own documents.
const contribute = "contribute"

var (
	step = regexp.MustCompile(`^(?:Step )?\d+[.:] `)
	// plan is a plan by its whole address, at any version.
	plan = regexp.MustCompile(`^https://github\.com/JairJosafath/thopus/\w+/[^/]+/docs/plans(?:/|$)`)
)

// Check looks at every page of a version, and at the guides' text.
func Check(pages []*content.Page) []content.Problem {
	var problems []content.Problem
	problem := func(where, format string, args ...any) {
		problems = append(problems, content.Problem{Where: where, What: fmt.Sprintf(format, args...)})
	}
	menu := map[string]*content.Page{}
	for _, p := range pages {
		if other := menu[p.Menu]; other != nil {
			problem(p.Listed, "the menu has %q twice, here and at %s: give one of them another title with menu", p.Menu, other.Listed)
		} else {
			menu[p.Menu] = p
		}
		if !p.Guide {
			continue
		}
		if !p.Described {
			problem(p.Listed, "%s has no description: add a sentence that says what a reader gets from it", p.Source)
		}
		if p.Type == "" {
			problem(p.Listed, "%s has no type: say which kind of page it is, one of %s", p.Source, strings.Join(nav.Types, ", "))
		}
		if p.Section != contribute {
			text(p, func(line int, format string, args ...any) {
				problem(fmt.Sprintf("%s:%d", p.Source, line), format, args...)
			})
		}
	}
	return problems
}

func text(p *content.Page, problem func(line int, format string, args ...any)) {
	last := markdown.Heading{Line: 1}
	needs, steps := 0, 0 // the lines of the heading and of the first step
	for _, h := range markdown.Headings([]byte(p.Body)) {
		if h.Level == 2 {
			last = h
			if h.Text == need && needs == 0 {
				needs = h.Line
			}
		}
		if step.MatchString(h.Text) && steps == 0 {
			steps = h.Line
		}
	}
	if slices.Contains([]string{"tutorial", "how-to"}, p.Type) {
		switch {
		case needs == 0:
			problem(1, "a %s says what it takes before its first step: add a heading \"## %s\"", p.Type, need)
		case steps != 0 && steps < needs:
			problem(needs, "a %s says what it takes before its first step, which is on line %d: move \"## %s\" above it", p.Type, steps, need)
		}
	}
	if last.Text != next && p.Type != "" && p.Type != "reference" {
		problem(last.Line, "a page of type %s ends by saying where to go: make \"## %s\" its last ## heading", p.Type, next)
	}
	for _, link := range markdown.Links([]byte(p.Body)) {
		if plan.MatchString(link.Dest) || strings.HasPrefix(content.Resolve(p.Source, link.Dest)+"/", "docs/plans/") {
			problem(link.Line, "a link to %s, a plan for who builds thopus: say here what a reader needs of it, or link to a guide", link.Dest)
		}
	}
}
