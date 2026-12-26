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
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// What the last pass does with what was found (#809). Rules that are in a
// round's plan get built and rules that aren't mostly don't (#804), so an answer
// says which files of the plan it changed, and the operator looks whether it did.

// PlanAnswersFile holds the last pass's answers, on its branch.
const PlanAnswersFile = "plan/answers.yaml"

// PlanLookupsFile holds the answers the look-up left out, and why.
const PlanLookupsFile = "plan/lookups.json"

// A PassItem is one thing the last pass has to work in.
type PassItem struct {
	// ID is what an answer calls it.
	ID string
	// Text is what was found, and what is proposed.
	Text string
}

// PassItems are what a reading and the lookups left to work in: each finding by
// its number, each thing the files don't tell by its key, and each answer that
// was left out by its question.
func PassItems(r Reading, refused []LookupRefusal) []PassItem {
	out := make([]PassItem, 0, len(r.Findings)+len(refused))
	for i, f := range r.Findings {
		out = append(out, PassItem{strconv.Itoa(i + 1),
			fmt.Sprintf("%s, in %s. %s Proposed: %s", f.Kind, strings.Join(f.Places, ", "), f.Story, f.Change)})
	}
	for _, k := range r.Unsaid() {
		out = append(out, PassItem{k.Key, "the files don't tell: " + k.Ask})
	}
	for _, l := range refused {
		out = append(out, PassItem{"lookup " + l.Question, l.String()})
	}
	return out
}

// The ways to answer an item. Nobody has to add anything: that something isn't
// ours, or isn't so, is as good an answer.
const (
	passFixed   = "fixed"
	passAsked   = "asked"
	passOutside = "outside"
	passNo      = "no"
	// passRefused is thopus-agent's: a correction that was taken back (#820).
	passRefused = "refused"
)

// A PassAnswer is what the last pass did with one item.
type PassAnswer struct {
	To  string   `yaml:"to"`
	Did string   `yaml:"did"`
	In  []string `yaml:"in,flow,omitempty"`
	// Question is the file that asks it, for asked.
	Question string `yaml:"question,omitempty"`
	Why      string `yaml:"why,omitempty"`
	// Left is what a correction leaves of a finding, in a sentence (#820).
	Left string `yaml:"left,omitempty"`
}

// ParsePassAnswers reads plan/answers.yaml.
func ParsePassAnswers(text string) ([]PassAnswer, error) {
	var out []PassAnswer
	d := yaml.NewDecoder(strings.NewReader(text))
	d.KnownFields(true)
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("%s: %w", PlanAnswersFile, err)
	}
	return out, nil
}

// PassPlans are the plan's files before and after the last pass, by path, and
// the context the plan then leaves with its Units.
type PassPlans struct {
	Before, After map[string]string
	Context       []ContextFile
	Units         []ontology.Unit
	// Brought are the typed files the round writes or changes.
	Brought []string
}

// CheckPassAnswers says why the last pass's answers can't stand: an item left
// out, a fix that changed nothing, or more questions than a person reads.
func CheckPassAnswers(items []PassItem, answers []PassAnswer, p PassPlans) []Refusal {
	var out []Refusal
	refuse := func(id, format string, args ...any) {
		out = append(out, Refusal{PlanAnswersFile, fmt.Sprintf("%s: %s", id, fmt.Sprintf(format, args...))})
	}
	open := map[string]ontology.Question{}
	if graph := contextGraph(p.Context, p.Units); graph != nil {
		for _, q := range graph.Questions() {
			open[q.ID] = q
		}
	}
	seen := map[string]bool{}
	for _, a := range answers {
		switch {
		case !slices.ContainsFunc(items, func(i PassItem) bool { return i.ID == a.To }):
			refuse(a.To, "nothing was found by that name")
			continue
		case seen[a.To]:
			refuse(a.To, "is answered twice")
			continue
		}
		seen[a.To] = true
		if reason := passAnswerReason(a, open, p); reason != "" {
			refuse(a.To, "%s", reason)
		}
	}
	for _, i := range items {
		if !seen[i.ID] {
			refuse(i.ID, "has no answer; %s, %s, %s and %s are all fine", passFixed, passAsked, passOutside, passNo)
		}
	}
	var asks []string
	for _, id := range p.Brought {
		if q, ok := open[id]; ok && !q.World {
			asks = append(asks, id)
			if q.Assume == "" {
				out = append(out, Refusal{ContextFilePath(id), "has no assume: say what the plan goes on until the person answers"})
			}
		}
	}
	if len(asks) > MaxQuestions {
		out = append(out, Refusal{PlanContextDir + "/", fmt.Sprintf("leaves %d questions for the person (%s); at most %d, so keep those "+
			"whose answer changes most, and decide the rest", len(asks), strings.Join(asks, ", "), MaxQuestions)})
	}
	return out
}

func passAnswerReason(a PassAnswer, open map[string]ontology.Question, p PassPlans) string {
	switch a.Did {
	case passFixed:
		if len(a.In) == 0 {
			return "says fixed, with no in: naming the files of the plan you changed for it"
		}
		inIssue := false
		for _, file := range a.In {
			if file == PlanAnswersFile || !strings.HasPrefix(file, PlanDir+"/") {
				return fmt.Sprintf("in: names %s; name files of %s/", file, PlanDir)
			}
			if p.After[file] == p.Before[file] {
				return fmt.Sprintf("says fixed in %s, which is as it was before", file)
			}
			inIssue = inIssue || strings.HasPrefix(file, planIssuesDir)
		}
		if !inIssue && strings.TrimSpace(a.Why) == "" {
			return "changes no issue, and a builder follows the issue: change the one it is about, or say why: none needs it"
		}
	case passAsked:
		q, ok := open[a.Question]
		switch {
		case !ok:
			return fmt.Sprintf("says asked, and question: %q is no open question; name the file that asks it", a.Question)
		case q.Assume == "":
			return fmt.Sprintf("says asked, and %s has no assume: say what the plan goes on until the person answers", a.Question)
		}
	case passOutside, passNo:
		if strings.TrimSpace(a.Why) == "" {
			return fmt.Sprintf("says %s without a why", a.Did)
		}
	default:
		return fmt.Sprintf("did: %q is none of %s, %s, %s, %s", a.Did, passFixed, passAsked, passOutside, passNo)
	}
	return ""
}

// LeftoverQuestions are the findings no pass works in any more, each made a
// question that goes on the change its reader proposed: it is marked
// assumed, reaches the builders of the Units it is about, and the person can
// say otherwise. Without this a finding of the last reading would be lost.
func LeftoverQuestions(context []ContextFile, units []ontology.Unit, findings []Finding, round int) []ContextFile {
	graph := contextGraph(context, units)
	if graph == nil {
		return nil
	}
	taken := map[string]bool{}
	for _, f := range context {
		taken[f.Name] = true
	}
	var out []ContextFile
	n := 0
	for _, f := range findings {
		about := leftoverAbout(f.Places, graph)
		concerns := leftoverUnits(about, graph, units)
		if len(about) == 0 {
			about = concerns
		}
		if len(about) == 0 {
			continue
		}
		name := ""
		for name == "" || taken[name] {
			n++
			name = fmt.Sprintf("%s%d-%d", leftoverPrefix, round, n)
		}
		taken[name] = true
		holds := ""
		if f.Kind == findingWrong {
			holds = " Where a file it is about says otherwise, that file is wrong and `assume` holds."
		}
		found := "A fresh reader found this after the last pass."
		if len(f.Files) > 0 {
			found = "The operator found this when it compared the plan with the one before."
		}
		if file, err := questionFile(name, about, f.Change, concerns, f.Story+"\n\n"+found+" Build what `assume` says."+holds); err == nil {
			out = append(out, file) // the form is right for any text
		}
	}
	return out
}

// questionFile is a question the operator asks the person.
func questionFile(name string, about []string, assume string, units []string, text string) (ContextFile, error) {
	front, err := yaml.Marshal(struct {
		Kind     string   `yaml:"kind"`
		Core     string   `yaml:"core"`
		Name     string   `yaml:"name"`
		Standing string   `yaml:"standing"`
		About    []string `yaml:"about,flow"`
		Assume   string   `yaml:"assume"`
		Units    []string `yaml:"units,flow"`
	}{"Question", coreQuestion, name, "assumed", about, assume, units})
	if err != nil {
		return ContextFile{}, err
	}
	return ParseContextFile(PlanContextDir+"/"+name+".md", "---\n"+string(front)+"---\n"+text+"\n")
}

// leftoverAbout is what a question may be about of a finding's places: of a
// question, which no other may be about, what that one is on; and no note.
func leftoverAbout(places []string, graph *ontology.Graph) []string {
	var out []string
	for _, p := range places {
		it, ok := graph.Get(p)
		ids := []string{p}
		switch {
		case !ok || it.Kind == ontology.NoteKind:
			continue
		case it.Class == ontology.Pin && it.Kind == ontology.QuestionKind:
			ids = it.About
		}
		for _, id := range ids {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// leftoverUnits are the Units a question is for: those it is about, those of
// a link's ends and those what it is about links to; all of them when none is.
func leftoverUnits(about []string, graph *ontology.Graph, units []ontology.Unit) []string {
	named := map[string]bool{}
	var visit func(id string, deep bool)
	visit = func(id string, deep bool) {
		named[id] = true
		it, ok := graph.Get(id)
		if !ok || !deep {
			return
		}
		switch it.Class {
		case ontology.Link:
			visit(it.From, true)
			visit(it.To, true)
		case ontology.Pin:
			for _, a := range it.About {
				visit(a, false)
				for _, l := range graph.Links(a) {
					named[l.From], named[l.To] = true, true
				}
			}
		default:
			for _, l := range graph.Links(id) {
				named[l.From], named[l.To] = true, true
			}
		}
	}
	for _, id := range about {
		visit(id, true)
	}
	var out []string
	all := make([]string, 0, len(units))
	for _, u := range units {
		all = append(all, u.Name)
		if named[u.Name] {
			out = append(out, u.Name)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// FoldLookups works applied answers into a plan's files, by path, so that the
// plan the round applies holds them: a new file goes in plan/context/, a file
// the plan writes is written with its change, and a change to a file of main
// goes in plan/changes.yaml. after is the context ApplyLookups left.
//
// Answers that were left out go in PlanLookupsFile, for the last pass.
func FoldLookups(files map[string]string, after []ContextFile, applied []LookupAnswer, refused []LookupRefusal) (
	map[string]string, error) {
	out := map[string]string{}
	maps.Copy(out, files)
	text := func(name string) string {
		if i := slices.IndexFunc(after, func(f ContextFile) bool { return f.Name == name }); i >= 0 {
			return after[i].Text
		}
		return ""
	}
	var changes []ontology.Proposal
	for _, a := range applied {
		for _, f := range a.Files {
			out[PlanContextDir+"/"+f.Name+".md"] = text(f.Name)
		}
		for _, p := range a.Changes {
			name, _, _ := strings.Cut(p.On, "/")
			if _, ours := out[PlanContextDir+"/"+name+".md"]; ours {
				out[PlanContextDir+"/"+name+".md"] = text(name)
			} else {
				changes = append(changes, p)
			}
		}
	}
	more, err := ontology.WriteProposals(changes)
	if err != nil {
		return nil, err
	}
	if more != "" {
		before := strings.TrimRight(out[PlanChangesFile], "\n")
		if before != "" {
			before += "\n"
		}
		out[PlanChangesFile] = before + more
	}
	if len(refused) > 0 {
		raw, err := json.MarshalIndent(refused, "", "  ")
		if err != nil {
			return nil, err
		}
		out[PlanLookupsFile] = string(raw) + "\n"
	}
	return out, nil
}
