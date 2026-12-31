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
// can see: that a reader finds what a guide is about, and what it needs before
// its first step.
package shape

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

const need = "What you need"

// Badges are the words that say how far a feature is tested, or since when it
// is there. A link in code to Status with one of them is a badge on the site
// (layouts/_markup/render-link.html), and looks like one on GitHub.
// "after v0.33.2", "after v0.34.1" and "after v0.35.0" are for what that release lacks: they stay true once the next
// one has it, so nobody has to take it out on the day of a release.
var Badges = []string{"experimental", "tested against a stand-in", "after v0.33.2", "after v0.34.1", "after v0.35.0"}

// Status is the page that says what they mean.
const Status = "docs/reference/status.md"

// limits are the most words of a page by its type. A reference has none.
var limits = map[string]int{"explanation": 700, "tutorial": 650, "how-to": 750}

// What a page may have between two things to look at, and an explanation before
// its first drawing.
const (
	mostWords      = 80
	mostParagraphs = 2
	beforeDrawing  = 60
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
			length(p, func(line int, format string, args ...any) {
				problem(fmt.Sprintf("%s:%d", p.Source, line), format, args...)
				problems[len(problems)-1].Warning = true
			})
		}
	}
	return problems
}

func text(p *content.Page, problem func(line int, format string, args ...any)) {
	needs, steps := 0, 0 // the lines of the heading and of the first step
	for _, h := range markdown.Headings([]byte(p.Body)) {
		if h.Level == 2 && h.Text == need && needs == 0 {
			needs = h.Line
		}
		if step.MatchString(h.Text) && steps == 0 {
			steps = h.Line
		}
	}
	if slices.Contains([]string{"tutorial", "how-to"}, p.Type) && steps != 0 && steps < needs {
		problem(needs, "a %s says what it takes before its first step, which is on line %d: move \"## %s\" above it", p.Type, steps, need)
	}
	for _, link := range markdown.Links([]byte(p.Body)) {
		if plan.MatchString(link.Dest) || strings.HasPrefix(content.Resolve(p.Source, link.Dest)+"/", "docs/plans/") {
			problem(link.Line, "a link to %s, a plan for who builds thopus: say here what a reader needs of it, or link to a guide", link.Dest)
		}
		file, _, _ := strings.Cut(link.Dest, "#")
		if link.Code != "" && content.Resolve(p.Source, file) == Status && !slices.Contains(Badges, link.Code) {
			problem(link.Line, "no badge says %q: make it one of `%s`", link.Code, strings.Join(Badges, "`, `"))
		}
	}
}

// length looks at how much there is to read, and how little to see.
func length(p *content.Page, warn func(line int, format string, args ...any)) {
	if p.Type == "" {
		return
	}
	blocks := markdown.Blocks([]byte(p.Body))
	words, drawn := 0, -1 // the words before the first drawing, -1 without one
	// The text since the last thing to look at.
	type run struct{ line, words, paragraphs int }
	var since *run
	for _, b := range blocks {
		if b.Kind == markdown.PictureBlock && drawn < 0 && path.Ext(b.Dest) == ".svg" {
			drawn = words
		}
		words += b.Words
		switch b.Kind {
		case markdown.PictureBlock, markdown.CodeBlock, markdown.TableBlock:
			if since != nil && (since.words > mostWords || since.paragraphs > mostParagraphs) && p.Type != "reference" {
				warn(since.line, "%d words in %d paragraphs before the next thing to look at: at most %d in %d, so show something, or say less",
					since.words, since.paragraphs, mostWords, mostParagraphs)
			}
			since = &run{}
		default:
			if since == nil {
				continue // before the first one
			}
			since.line = cmp.Or(since.line, b.Line)
			since.words += b.Words
			if b.Kind == markdown.ParagraphBlock {
				since.paragraphs++
			}
		}
	}
	if limit := cmp.Or(p.Limit, limits[p.Type]); limit > 0 && words > limit {
		warn(1, "%d words, and at most %d: cut it, or give it a limit of its own in %s", words, limit, nav.Dir)
	}
	switch {
	case p.Type != "explanation":
	case drawn < 0:
		warn(1, "an explanation without a drawing: show the idea in its first %d words", beforeDrawing)
	case drawn > beforeDrawing:
		warn(1, "the first drawing of this explanation comes after %d words: at most %d", drawn, beforeDrawing)
	}
}
