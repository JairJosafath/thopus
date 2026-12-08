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

package scaffold

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/JairJosafath/thopus/internal/model"
)

// ruleShingle is how many words in a row a Standard may share with a rule
// of the prompt before it counts as restating it: shorter runs are common
// phrases ("a change to a protected file"), longer ones are the rule.
const ruleShingle = 8

// words is text in lowercase words, without punctuation or Markdown, so a
// rule reads the same wrapped, quoted in backticks or as a list item.
func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// shingles are every run of n words of text, joined by spaces.
func shingles(text string, n int) map[string]bool {
	w := words(text)
	out := map[string]bool{}
	for i := 0; i+n <= len(w); i++ {
		out[strings.Join(w[i:i+n], " ")] = true
	}
	return out
}

// agentFile reports whether a rendered file is one an agent reads as
// instructions: AGENTS.md, a role or domain guide, or a subagent.
func agentFile(path string) bool {
	return path == model.AgentsGuidePath || strings.HasSuffix(path, ".md") &&
		(strings.HasPrefix(path, "docs/agents/") || strings.HasPrefix(path, ".claude/agents/"))
}

// The rules the factory's prompts state (model.PromptRules: protected files,
// Standard changes, what CI runs, a reviewer's two kinds of finding) are
// stated there alone: no Standard, with any Framework and either checks
// setting, renders a file its agents read that repeats ruleShingle words in a
// row of one (#555, #546's recommendation 8). And each Standard's AGENTS.md
// names the style files of the Unit's framework, which the prompts name in
// turn (model.StyleGuides): principles.md, and only files the Unit has.
func TestNoPromptRuleInAStandard(t *testing.T) {
	t.Parallel()
	rules := map[string]bool{}
	for _, rule := range model.PromptRules() {
		for s := range shingles(rule, ruleShingle) {
			rules[s] = true
		}
	}
	for _, c := range templateCombos {
		if !slices.ContainsFunc(c.layers, func(s side) bool { return s.Side == model.SideStandard }) {
			continue
		}
		for _, checks := range []string{"", model.ChecksBeforeRelease} {
			t.Run(c.name+"/"+checks, func(t *testing.T) {
				t.Parallel()
				_, result := renderComboChecks(t, c.typ, c.layers, checks)
				for path, file := range result.Files {
					if !agentFile(path) {
						continue
					}
					var found []string
					for s := range shingles(string(file.Data), ruleShingle) {
						if rules[s] {
							found = append(found, s)
						}
					}
					if len(found) > 0 {
						slices.Sort(found)
						t.Errorf("%s restates the prompt's rules, which it should refer to:\n%s", path,
							strings.Join(found, "\n"))
					}
				}
				agents, ok := result.Files[model.AgentsGuidePath]
				if !ok || !slices.ContainsFunc(guidedStandards, func(g string) bool {
					return slices.Contains(c.layers, side{model.SideStandard, g})
				}) {
					return
				}
				style := model.StyleGuides(string(agents.Data))
				if !slices.Contains(style, "docs/style/principles.md") {
					t.Errorf("AGENTS.md names style files %q, want docs/style/principles.md among them", style)
				}
				for _, f := range style {
					if _, ok := result.Files[f]; !ok {
						t.Errorf("AGENTS.md names %s, which the Unit doesn't have", f)
					}
				}
			})
		}
	}
}
