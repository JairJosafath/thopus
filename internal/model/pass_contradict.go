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
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// What a pass changed in one place and not in another (#820; docs/design.md, "At
// most three passes"). Seven of the nine wrong facts of the run of all eleven
// ideas were a plan contradicting itself. A reader sees neither the issues nor
// the choices, so thopus compares the plan with the one before the pass.

// maxStale is how many changed files one finding names.
const maxStale = 8

// AddContradictions adds to a reading what the plan now contradicts itself in,
// as its last finding: s and after are the plan as it is, and before its files
// as they were before the pass that was read. The reader itself can't name
// files of the plan, so what it wrote there goes.
func (s PassState) AddContradictions(r Reading, before, after map[string]string) Reading {
	r.Findings = slices.Clone(r.Findings)
	for i := range r.Findings {
		r.Findings[i].Files = nil
	}
	f, ok := s.contradiction(before, after)
	if !ok {
		return r
	}
	r.Findings = append(r.Findings[:min(len(r.Findings), MaxFindings-1)], f)
	return r
}

// contradiction is one finding on all files that may still say what a changed
// one said before.
func (s PassState) contradiction(before, after map[string]string) (Finding, bool) {
	graph := contextGraph(s.After, s.Units)
	if graph == nil {
		return Finding{}, false
	}
	var changed, stale, places, says []string
	add := func(list *[]string, items ...string) {
		for _, i := range items {
			if !slices.Contains(*list, i) {
				*list = append(*list, i)
			}
		}
	}
	for _, file := range changedPlanFiles(before, after) {
		still := s.stillSays(graph, Finding{}, []string{file}, before, after)
		if len(still) == 0 || len(changed) == maxStale {
			continue
		}
		add(&changed, file)
		add(&stale, still...)
		add(&places, contextNames(append([]string{file}, still...))...)
		says = append(says, fmt.Sprintf("%s was changed, and what it said before may still be in %s.",
			fileNames([]string{file}), fileNames(still)))
	}
	f := Finding{Kind: findingWrong}
	if len(changed) > 0 {
		f.Change = fmt.Sprintf("Build what %s says now, also where %s says otherwise.", fileNames(changed), fileNames(stale))
	}
	if counts := countsQuestions(after); len(counts) > 0 {
		add(&stale, counts...)
		says = append(says, fmt.Sprintf("%s says how many questions are left, and the passes add some.", fileNames(counts)))
		f.Change = strings.TrimSpace(f.Change + " Name the questions without a number.")
	}
	for _, c := range s.After {
		if len(places) > 0 {
			break
		}
		if _, ok := graph.Get(c.Name); ok && c.Name != "" {
			add(&places, c.Name) // an issue or the choices are no place of the context
		}
	}
	f.Files, f.Places, f.Story = stale, places, strings.Join(says, " ")
	f, reason := findingOf(f, graph)
	return f, len(stale) > 0 && reason == ""
}

// changedPlanFiles are the files of a plan that say something else than before, sorted.
func changedPlanFiles(before, after map[string]string) []string {
	var out []string
	for file, text := range after {
		was, had := before[file]
		if had && was != text && (strings.HasPrefix(file, PlanContextDir+"/") || strings.HasPrefix(file, planIssuesDir) ||
			file == PlanChoicesFile || file == PlanSummaryFile) {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

func contextNames(files []string) []string {
	var out []string
	for _, file := range files {
		if name, ok := strings.CutPrefix(file, PlanContextDir+"/"); ok {
			out = append(out, strings.TrimSuffix(name, ".md"))
		}
	}
	return out
}

// fileNames are files of plan/ as a sentence names them.
func fileNames(files []string) string {
	out := make([]string, len(files))
	for i, file := range files {
		out[i] = "`" + strings.TrimPrefix(file, PlanDir+"/") + "`"
	}
	return strings.Join(out, ", ")
}

var questionCount = regexp.MustCompile(`(?i)\b(?:\d+|one|two|three|four|five|six|seven)(?: open)? questions? (?:is|are|was|were|remains?|left)\b`)

// countsQuestions are the texts for the person that say how many questions are
// left. The operator adds what the last reading found, so no number stays right.
func countsQuestions(files map[string]string) []string {
	return slices.DeleteFunc([]string{PlanChoicesFile, PlanSummaryFile}, func(file string) bool {
		return !questionCount.MatchString(strings.Join(strings.Fields(files[file]), " "))
	})
}

// sameWords is how many words two sentences share to be on the same thing.
const sameWords = 5

// saysOtherwise reports whether a text the person reads has a sentence on the
// same thing as one that was changed, with a word that the changed file no
// longer has: "keeps heater and vents as they are", when the rule for them
// says "off" now and said "keep the state" before.
func saysOtherwise(before, after, text string) bool {
	now := subjectWords(strings.ToLower(after))
	kept := sentencesOf(ontology.Body(after))
	for _, was := range sentencesOf(ontology.Body(before)) {
		if slices.Contains(kept, was) {
			continue
		}
		var gone, stays []string
		for _, w := range subjectWords(was) {
			if hasWord(now, w) {
				stays = append(stays, w)
			} else {
				gone = append(gone, w)
			}
		}
		for _, s := range sentencesOf(text) {
			words := subjectWords(s)
			shared := map[string]bool{}
			for _, w := range words {
				if hasWord(stays, w) {
					shared[w] = true
				}
			}
			if len(shared) >= sameWords && slices.ContainsFunc(words, func(w string) bool { return hasWord(gone, w) }) {
				return true
			}
		}
	}
	return false
}

func sentencesOf(text string) []string {
	var out []string
	for _, s := range sentenceEnd.Split(strings.ToLower(text), -1) {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// hasWord reports whether a list has a word, or the start of one.
func hasWord(list []string, w string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.HasPrefix(x, w) || strings.HasPrefix(w, x) })
}
