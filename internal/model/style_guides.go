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

package model

import (
	"regexp"
	"slices"
	"strings"
)

// styleSection is the heading of AGENTS.md's section that names the style
// files that apply to the Unit, as its Standard rendered it.
const styleSection = "## Style guides"

// styleSources is the style folder's list of sources: no rules of its own.
const styleSources = "docs/style/SOURCES.md"

// styleFile matches a style file a list item names.
var styleFile = regexp.MustCompile("`(docs/style/[A-Za-z0-9._/-]+\\.md)`")

// StyleGuides returns the style files AGENTS.md's "Style guides" section
// names in its list, in its order, without the list of sources (#555). A
// Standard renders that section for the Unit's language and framework, so
// these are the files whose rules apply to it, not every file of
// docs/style/ (the ts-standard scaffolds react.md, node.md and vscode.md
// into every Unit). None when AGENTS.md has no such section.
func StyleGuides(agents string) []string {
	var files []string
	in := false
	for line := range strings.Lines(agents) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ") {
			in = strings.TrimSpace(line) == styleSection
			continue
		}
		if !in || !strings.HasPrefix(strings.TrimSpace(line), "- ") {
			continue
		}
		for _, m := range styleFile.FindAllStringSubmatch(line, -1) {
			if f := m[1]; f != styleSources && !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	return files
}
