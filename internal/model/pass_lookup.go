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
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Looking things up (#809, #810; docs/design.md, "At most three passes"). In
// the second pass the operator has questions about the world looked up. Which
// ones, and in which order their answers go in, is decided here. How one is
// looked up, and that a second agent opens the source, is the experts' (#810).

// MaxLookups is how many questions a round has looked up.
const MaxLookups = 3

// A Lookup is one question an expert gets, with all it may know: never the
// person's idea, the Problem's name or what another expert found.
type Lookup struct {
	// Question is the name of the question's file, and Text what it asks.
	Question, Text string
	// Assume is what the plan goes on until there is an answer.
	Assume string
	// Whole says it is on software that may do most of what the person wants.
	Whole bool
	// About is what the question is on, each in one line, as the engine says it.
	About []string
	// Files are those things' own files, for an answer that changes one.
	Files []ContextFile
}

// A LookupAnswer is what came back on one Lookup. It changes nothing itself:
// ApplyLookups tries it out, in the form everybody uses for a change.
type LookupAnswer struct {
	// Question is the Lookup's.
	Question string
	// Unknown says why no good source answers it. The question then stays
	// open on its assumption, and the rest of the answer must be empty.
	Unknown string
	// Changes are the lines it changes of files that are there, such as the
	// question's own answer: only set and link, as an expert takes nothing away.
	Changes []ontology.Proposal
	// Files are new files: a fact with its quote, source and date, and a rule
	// that rests on it.
	Files []ContextFile
}

// PlanLookups are the questions of a context to look up: the open ones that
// say ask: world, those that hold most first, at most MaxLookups. A round
// looks up only what it brings, so changed names the files it wrote.
func PlanLookups(context []ContextFile, units []ontology.Unit, changed []string) []Lookup {
	graph := contextGraph(context, units)
	if graph == nil {
		return nil
	}
	var out []Lookup
	for _, q := range graph.Questions() {
		if !q.World || !slices.Contains(changed, q.ID) {
			continue
		}
		one := Lookup{Question: q.ID, Text: q.Text, Assume: q.Assume, Whole: q.Whole}
		for _, id := range q.About {
			one.About = append(one.About, graph.Line(id))
			name, _, _ := strings.Cut(id, "/")
			if i := slices.IndexFunc(context, func(f ContextFile) bool { return f.Name == name }); i >= 0 &&
				!slices.ContainsFunc(one.Files, func(f ContextFile) bool { return f.Name == name }) {
				one.Files = append(one.Files, context[i])
			}
		}
		out = append(out, one)
	}
	slices.SortStableFunc(out, func(a, b Lookup) int {
		if a.Whole != b.Whole {
			// Whether there is anything to build goes first (#925).
			if a.Whole {
				return -1
			}
			return 1
		}
		return cmp.Compare(len(b.About), len(a.About))
	})
	return out[:min(len(out), MaxLookups)]
}

// contextGraph opens a context that a check let through; nil when it can't.
func contextGraph(context []ContextFile, units []ontology.Unit) *ontology.Graph {
	graph, _ := ontology.OpenFiles(contextTexts(context), units)
	return graph
}

// A LookupRefusal is an answer that didn't go in, and why.
type LookupRefusal struct {
	Question string `json:"question"`
	Reason   string `json:"reason"`
}

func (r LookupRefusal) String() string {
	return fmt.Sprintf("the answer to %s was left out: %s", r.Question, r.Reason)
}

// ApplyLookups works answers into a context, one after the other in the order
// of the lookups and each planned on the result of the last. One that breaks
// a rule, takes something away or says another thing than an answer before it
// goes in whole or not at all: it is refused, with both values, and never
// wins by coming last (#805).
func ApplyLookups(context []ContextFile, units []ontology.Unit, lookups []Lookup, answers []LookupAnswer) (
	after []ContextFile, applied []LookupAnswer, refused []LookupRefusal) {
	after = context
	said := map[string]lookupSaid{}
	for _, l := range lookups {
		i := slices.IndexFunc(answers, func(a LookupAnswer) bool { return a.Question == l.Question })
		if i < 0 {
			continue
		}
		a := answers[i]
		if a.Unknown != "" {
			refused = append(refused, LookupRefusal{a.Question, "no good source: " + oneParagraph(a.Unknown)})
			continue
		}
		if len(a.Changes)+len(a.Files) == 0 {
			refused = append(refused, LookupRefusal{a.Question, "it changes nothing"})
			continue
		}
		says, reason := lookupSays(a, after, said)
		if reason == "" {
			var next []ContextFile
			if next, reason = tryLookup(after, units, a); reason == "" {
				after, applied = next, append(applied, a)
				for key, value := range says {
					said[key] = lookupSaid{a.Question, value}
				}
				continue
			}
		}
		refused = append(refused, LookupRefusal{a.Question, reason})
	}
	return after, applied, refused
}

// lookupSaid is what the answer to a question said of one thing.
type lookupSaid struct{ by, value string }

// lookupSays is what an answer says of each thing it touches, or why it may
// not: it takes something away, writes over a file that is there, or says
// otherwise than an earlier answer.
func lookupSays(a LookupAnswer, context []ContextFile, said map[string]lookupSaid) (map[string]string, string) {
	says := map[string]string{}
	for _, p := range a.Changes {
		switch {
		case p.Verb == ontology.Set && p.Value != nil:
			says[p.Key+" of "+p.On] = p.ValueText()
		case p.Verb == ontology.AddLink:
			says["link "+ontology.LinkID(p.On, p.As, p.To)] = p.ValueText()
		default:
			return nil, fmt.Sprintf("it would %s, and an expert takes nothing away", p)
		}
	}
	for _, f := range a.Files {
		says["file "+f.Name] = strings.TrimSpace(f.Text)
	}
	for _, key := range slices.Sorted(maps.Keys(says)) {
		if before, ok := said[key]; ok && before.value != says[key] {
			return nil, fmt.Sprintf("it says %s: %q, and the answer to %s says %q", key, oneParagraph(says[key]), before.by,
				oneParagraph(before.value))
		}
	}
	for _, f := range a.Files {
		_, before := said["file "+f.Name]
		if !before && slices.ContainsFunc(context, func(c ContextFile) bool { return c.Name == f.Name }) {
			return nil, fmt.Sprintf("%s is there already; it may change lines of it, not write it anew", f.Name)
		}
	}
	return says, ""
}

func tryLookup(context []ContextFile, units []ontology.Unit, a LookupAnswer) ([]ContextFile, string) {
	ask := contextAsk(a.Files, a.Changes)
	outcome := ontology.Plan(contextTexts(context), units, ask)
	if len(outcome.Broken) > 0 {
		return nil, oneParagraph(outcome.Broken.Error())
	}
	if len(outcome.Stated) > 0 {
		return nil, fmt.Sprintf("it changes %s, which the person said themselves", strings.Join(outcome.Stated, ", "))
	}
	after, refusals := ContextAfter(context, a.Files, a.Changes)
	if len(refusals) > 0 {
		return nil, RefusalText(refusals)
	}
	for i := range after {
		after[i].Path = ContextFilePath(after[i].Name)
	}
	return after, ""
}

// countryQuestion is the file of the operator's question for the country.
const countryQuestion = "which-country"

// waitsLookedUp is what a question about the world says while it waits for the country.
const waitsLookedUp = "Not looked up: the answer depends on the country, and nobody named it yet. What we assume is not checked against a source."

var (
	countryWord = regexp.MustCompile(`(?i)\b(?:country|countries)\b`)
	namedPlace  = regexp.MustCompile(`\S\s+["(]?\p{Lu}`)
)

// unnamedCountry reports whether a where: speaks of a country and names none,
// as in "the country the shop is in".
func unnamedCountry(where string) bool {
	return countryWord.MatchString(where) && !namedPlace.MatchString(where)
}

// waitsForCountry reports whether the answer to a question about the world
// depends on a country that its where: doesn't name. No source answers that
// (#820), so it isn't looked up until where: names one. Only law, medicine and
// money differ by country: what a tomato needs doesn't, whatever where: says.
func waitsForCountry(text string) bool {
	return ontology.Key(text, "ask") == "world" && ontology.Key(text, "field") != "" && unnamedCountry(flat(ontology.Key(text, "where")))
}

// askCountry is one question for the country, for all the look-ups that wait
// for it; none when the plan asks the person already.
func (s PassState) askCountry() []ContextFile {
	graph := contextGraph(s.After, s.Units)
	if graph == nil {
		return nil
	}
	var about, waiting []string
	for _, q := range graph.Questions() {
		i := slices.IndexFunc(s.After, func(f ContextFile) bool { return f.Name == q.ID })
		switch {
		case !q.World && countryWord.MatchString(q.Text), q.ID == countryQuestion:
			return nil
		case !q.World || i < 0 || !waitsForCountry(s.After[i].Text):
			continue
		}
		waiting = append(waiting, "`"+q.ID+"`")
		for _, on := range leftoverAbout([]string{q.ID}, graph) {
			if !slices.Contains(about, on) {
				about = append(about, on)
			}
		}
	}
	if len(waiting) == 0 || len(about) == 0 || slices.ContainsFunc(s.After, func(f ContextFile) bool { return f.Name == countryQuestion }) {
		return nil
	}
	file, err := questionFile(countryQuestion, about, "No country yet: each of these questions goes on what it assumes itself.",
		leftoverUnits(about, graph, s.Units), "In which country, or countries, will this be used?\n\nWhat has to be looked up depends on it: "+
			strings.Join(waiting, ", ")+".")
	if err != nil {
		return nil
	}
	return []ContextFile{file}
}
