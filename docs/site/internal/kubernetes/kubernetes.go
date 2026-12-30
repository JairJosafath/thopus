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

// Package kubernetes keeps Kubernetes off the pages for users (#926): a line
// that takes kubectl, helm or a manifest belongs in the sections that
// site.yaml names, and the pages that have such lines still are on its list,
// each with how many. A count may only fall.
package kubernetes

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

// File is where the list is.
const File = "docs/site/site.yaml"

// List is the setting kubernetes of site.yaml.
type List struct {
	// Sections are the slugs of the sections that may have such lines.
	Sections []string `yaml:"sections"`
	// Pages are the guides that have some still, with how many.
	Pages map[string]int `yaml:"pages"`
}

// line is one that asks a reader to know Kubernetes: it names a command, or
// starts a manifest. Helm, the product, is a word like any other.
var line = regexp.MustCompile(`\b(?:kubectl|helm)\b|^\s*(?:- )?apiVersion:`)

const instead = "show the way through the UI, or move it to the section for people who know Kubernetes"

// Check holds the guides to the list. More lines than a page's count are a
// problem. Fewer are a warning: two pull requests that each take a line out of
// a page both write the same lower count, which merges without a conflict and
// is one too high. As a problem that would fail main, and every pull request
// after it, for a change that nobody made.
func Check(pages []*content.Page, list List) []content.Problem {
	var problems []content.Problem
	have := map[string]int{}
	for _, p := range pages {
		if !p.Guide || slices.Contains(list.Sections, p.Section) {
			continue
		}
		lines := find(p)
		have[p.Source] = len(lines)
		allowed := list.Pages[p.Source]
		if len(lines) <= allowed {
			continue
		}
		what := fmt.Sprintf("%s kubectl, helm or a manifest, and a page for users has none: %s", has(lines), instead)
		if allowed > 0 {
			what = fmt.Sprintf("%s kubectl, helm or a manifest, and %s allows %d, which may only fall: %s", has(lines), File, allowed, instead)
		}
		problems = append(problems, content.Problem{Where: fmt.Sprintf("%s:%d", p.Source, lines[0]), What: what})
	}
	for _, page := range slices.Sorted(maps.Keys(list.Pages)) {
		what := ""
		switch n, allowed := have[page], list.Pages[page]; {
		case n == 0:
			what = fmt.Sprintf("no page for users at %s has kubectl, helm or a manifest any more: take its line out of kubernetes.pages", page)
		case n < allowed:
			what = fmt.Sprintf("%s has fewer lines with kubectl, helm or a manifest than its count: lower it from %d to %d", page, allowed, n)
		default:
			continue
		}
		problems = append(problems, content.Problem{Where: File, What: what, Warning: true})
	}
	return problems
}

// find lists the numbers of the page's lines that take Kubernetes.
func find(p *content.Page) []int {
	var found []int
	for i, text := range strings.Split(p.Title+p.Body, "\n") { // the title's line in Body is empty
		if line.MatchString(text) {
			found = append(found, i+1)
		}
	}
	return found
}

func has(lines []int) string {
	if len(lines) == 1 {
		return fmt.Sprintf("line %d has", lines[0])
	}
	numbers := make([]string, len(lines))
	for i, n := range lines {
		numbers[i] = strconv.Itoa(n)
	}
	return fmt.Sprintf("%d lines (%s) have", len(lines), strings.Join(numbers, ", "))
}
