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

// Package noform keeps the guides from sending a user to a file for an
// everyday setting (#994): each has its form in the UI. A sentence that says
// there is none belongs in the sections that site.yaml names. On a page for
// users it may stand only beside a link to one of the things on site.yaml's
// list, which stay with whoever runs the cluster.
package noform

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

// File is where the list is.
const File = "docs/site/site.yaml"

// List is the setting noForm of site.yaml.
type List struct {
	// Sections are the slugs of the sections that may say it of anything.
	Sections []string `yaml:"sections"`
	// Stays are the things without a form that stay so.
	Stays []Item `yaml:"stays"`
}

// Item is one thing that whoever runs the cluster does.
type Item struct {
	What string `yaml:"what"`
	// Page is the guide that says how, with a heading's anchor if it is one part of it.
	Page string `yaml:"page"`
}

// says are the words for a setting that the UI lacks.
var says = regexp.MustCompile(`(?i)\bno (?:web )?form\b|\bform (?:for it )?yet\b|\bin the UI yet\b|\bUI (?:can't|doesn't|does not|has no)\b[^.]*\byet\b|\bonly in files\b`)

var (
	link  = regexp.MustCompile(`\]\(([^)\s]+)`)
	space = regexp.MustCompile(`\s+`)
	// alone starts a line that is a block of its own: a row, an item, a heading.
	alone = regexp.MustCompile(`^\s*(?:\||[-*] |\d+\. |#)`)
	fence = regexp.MustCompile("^\\s*(?:```|~~~)")
)

// Check holds the guides to the list. An entry that no page for users links to
// is a warning: the thing has a form by now, or the guides forgot to say who
// does it.
func Check(pages []*content.Page, list List) []content.Problem {
	var problems []content.Problem
	used := make([]bool, len(list.Stays))
	for _, p := range pages {
		if !p.Guide || slices.Contains(list.Sections, p.Section) {
			continue
		}
		for _, b := range blocks(p) {
			listed := false
			for i, item := range list.Stays {
				if linksTo(p.Source, b.text, item.Page) {
					used[i], listed = true, true
				}
			}
			if words := says.FindString(b.text); words != "" && !listed {
				problems = append(problems, content.Problem{
					Where: fmt.Sprintf("%s:%d", p.Source, b.line),
					What: fmt.Sprintf("says %q: name the place in the UI. What stays with whoever runs the cluster is in noForm.stays of %s, "+
						"and the sentence links to its page", words, File),
				})
			}
		}
	}
	for i, item := range list.Stays {
		if !used[i] {
			problems = append(problems, content.Problem{Where: File, Warning: true, What: fmt.Sprintf(
				"no page for users links to %s: say there who does it, or take %q out of noForm.stays", item.Page, item.What)})
		}
	}
	return problems
}

type block struct {
	line int
	text string
}

// blocks are the page's paragraphs, rows, items and headings, each on one
// line, as a sentence often runs over two. Code is none.
func blocks(p *content.Page) []block {
	var all []block
	open, code := false, false
	for i, text := range strings.Split(p.Title+p.Body, "\n") { // the title's line in Body is empty
		if fence.MatchString(text) {
			code, open = !code, false
			continue
		}
		if code || strings.TrimSpace(text) == "" {
			open = false
			continue
		}
		if !open || alone.MatchString(text) {
			all, open = append(all, block{line: i + 1}), true
		}
		last := &all[len(all)-1]
		last.text = strings.TrimSpace(last.text + " " + space.ReplaceAllString(text, " "))
	}
	return all
}

// linksTo reports whether the text of the page at source links to target. A
// target without an anchor is all of its page.
func linksTo(source, text, target string) bool {
	for _, m := range link.FindAllStringSubmatch(text, -1) {
		file, anchor, _ := strings.Cut(m[1], "#")
		if file == "" || strings.Contains(file, "://") {
			continue
		}
		to := path.Join(path.Dir(source), file)
		if to == target || anchor != "" && to+"#"+anchor == target {
			return true
		}
	}
	return false
}
