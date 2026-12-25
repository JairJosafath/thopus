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
	"path"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Reading a Problem's context with the ontology engine (docs/design.md, "Wrong,
// or missing"): what is wrong in it, which refuses the plan that brings it, and
// what is missing, which refuses nothing. It informs. Nothing here makes a
// Unit, a Task or a round.

// ContextGapsFile lists on main what is wrong and what is missing in the
// context, for the planner. It is there only when something is.
const ContextGapsFile = "gaps.md"

// coreRule and coreNote are kinds of the engine: a rule, and a file without
// core.
const (
	coreRule = "rule"
	coreNote = "note"
)

// ContextReading is a Problem's context as the engine reads it, with the
// Problem's Units.
type ContextReading struct {
	files []ContextFile
	graph *ontology.Graph
	wrong []contextMistake
}

// contextMistake is one thing wrong in a context file.
type contextMistake struct {
	Refusal
	// name is the file's, and same what it is known by in another reading.
	name, same string
}

// ReadContext reads a context whose files may be wrong already.
func ReadContext(context []ContextFile, units []ontology.Unit) ContextReading {
	texts, names := map[string]string{}, make([]string, len(units))
	for _, f := range context {
		texts[path.Base(f.Path)] = f.Text
	}
	for i, u := range units {
		names[i] = u.Name
	}
	graph, errs := ontology.OpenTexts(texts, units...)
	r := ContextReading{files: context, graph: graph}
	form := CheckContext(context, names)
	for _, f := range context {
		add := func(line int, reason, same string) {
			subject := f.Path
			// Line 1 is the file as a whole.
			if line > 1 {
				subject = fmt.Sprintf("%s:%d", f.Path, line)
			}
			r.wrong = append(r.wrong, contextMistake{Refusal{subject, reason}, f.Name, f.Name + ": " + same})
		}
		if f.Wrong != "" {
			add(0, f.Wrong, f.Wrong)
			continue
		}
		before := len(r.wrong)
		if f.Typed {
			for _, e := range errs {
				if e.Place.File == path.Base(f.Path) {
					add(e.Place.Line, oneLine(e.Text), e.Same())
				}
			}
		}
		if len(r.wrong) > before {
			continue
		}
		for _, e := range form {
			if e.Subject == f.Path {
				add(0, e.Reason, e.Reason)
			}
		}
	}
	return r
}

// PlanContextUnits are the Units the context of a plan may name: the plan's,
// and those a merge took or takes away, whose code lives on in the one it went
// into.
func PlanContextUnits(plan Plan, current CurrentModel) []ontology.Unit {
	return contextUnits(plan.Objects, append(mergingAway(plan, current), formerUnits(current)...))
}

// CurrentContextUnits are the same between two plans.
func CurrentContextUnits(objects []PlanObject, reshapes []ReshapeRecord) []ontology.Unit {
	return contextUnits(objects, formerUnits(CurrentModel{Objects: objects, Reshapes: reshapes}))
}

func contextUnits(objects []PlanObject, former []string) []ontology.Unit {
	names := map[string]bool{}
	for _, o := range objects {
		names[o.Name] = names[o.Name] || o.Kind == KindUnit
	}
	var units []ontology.Unit
	for _, o := range objects {
		if o.Kind != KindUnit {
			continue
		}
		u := ontology.Unit{Name: o.Name}
		for _, used := range o.Uses {
			// What a Unit may use is CheckPlan's to say.
			if names[used.Unit] && used.Unit != o.Name && !slices.Contains(u.Uses, used.Unit) {
				u.Uses = append(u.Uses, used.Unit)
			}
		}
		units = append(units, u)
	}
	for _, name := range former {
		if !names[name] {
			names[name] = true
			units = append(units, ontology.Unit{Name: name})
		}
	}
	return units
}

// Limits on gaps.md.
const (
	maxGapLines = 200
	maxGapLine  = 500
)

// GapsFile is gaps.md, or "" when nothing is wrong and nothing is missing: a
// Problem with free notes only has no gaps.
func (r ContextReading) GapsFile(problem string) string {
	wrong := make([]string, 0, len(r.wrong))
	var missing, questions, settled []string
	for _, m := range r.wrong {
		wrong = append(wrong, m.String())
	}
	for _, g := range r.graph.Gaps(ontology.View{}) {
		text := r.graph.GapText(g)
		switch {
		case g.State != ontology.StateOpen:
			settled = append(settled, text)
		case g.Sort == ontology.SortQuestion:
			questions = append(questions, text)
		default:
			missing = append(missing, text)
		}
	}
	fails, unplanned := r.seenLines()
	if len(wrong)+len(missing)+len(questions)+len(settled)+len(fails)+len(unplanned) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# What Problem %s's context lacks\n\n"+
		"The operator writes this file from %s/ and the Problem's Units; don't edit it. Nothing here refuses a plan, "+
		"and the number of gaps is no score. Close a gap only with what you know: fill it in, ask with a question "+
		"file whose `closes` has the word in brackets, or mark it `origin: outside` with a `why`. Never make up a "+
		"link to close one.\n", problem, ContextDir)
	section := func(heading, text string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n\n", heading, text)
		for _, l := range lines[:min(len(lines), maxGapLines)] {
			fmt.Fprintf(&b, "- %s\n", clip(l, maxGapLine))
		}
		if more := len(lines) - maxGapLines; more > 0 {
			fmt.Fprintf(&b, "- and %d more\n", more)
		}
	}
	section("Wrong", "These were on main already. What is wrong in a file isn't used, and the rest is. "+
		"Put it right in "+PlanChangesFile+": set a wrong key; unlink a wrong link and link the right one.", wrong)
	section("Worked before, and fails now", "The checks saw these work, and fail now. Nothing in the context changed for it, "+
		"and a person is asked. Change a link only when it should no longer hold.", fails)
	section("Seen, and in no plan", "These were built and pass, and nothing in the context says so. Plan them, or close them "+
		"with a rule or a question whose `closes` has the word in brackets.", unplanned)
	section("Missing", "Nobody has said these yet.", missing)
	section("Not answered", "Questions that wait for an answer.", questions)
	section("Asked, or not ours", "These need nothing now.", settled)
	return b.String()
}

// Limits on the context a Problem's status shows.
const (
	// MaxStatusContextFiles is how many context files the status lists.
	MaxStatusContextFiles = 300
	// MaxStatusContextRefs is how many links, Units, gaps and things it is
	// about the status keeps of one file.
	MaxStatusContextRefs = 20
	// maxStatusContextBytes is the most the list holds as JSON: one object
	// has to hold it with the rest of the Problem.
	maxStatusContextBytes = 256 << 10
	// maxStatusContextWord is the longest kind, name, link or Unit it keeps,
	// maxStatusContextText the longest condition, effect or gap, and
	// maxStatusContextWrong the longest mistake.
	maxStatusContextWord  = 63
	maxStatusContextText  = 200
	maxStatusContextWrong = 500
	// unreadableKind stands for the kind of a file that can't be read.
	unreadableKind = "Unreadable"
)

// ContextStatus is a context as a Problem's status shows it.
type ContextStatus struct {
	// Items are the first files by name, as many as the limits allow.
	Items []ContextItem
	// Files, Gaps and Wrong count all files, all open gaps, those about a Unit
	// too, and all files with a mistake.
	Files, Gaps, Wrong int
}

// ContextItem is one file: its form and no text. Its JSON is the status's.
type ContextItem struct {
	Kind     string            `json:"kind"`
	Name     string            `json:"name"`
	Core     string            `json:"core,omitempty"`
	Scope    string            `json:"scope,omitempty"`
	Standing string            `json:"standing,omitempty"`
	Links    []ContextItemLink `json:"links,omitempty"`
	Origin   string            `json:"origin,omitempty"`
	About    []string          `json:"about,omitempty"`
	Because  []string          `json:"because,omitempty"`
	Units    []string          `json:"units,omitempty"`
	Gaps     []ContextItemGap  `json:"gaps,omitempty"`
	Wrong    string            `json:"wrong,omitempty"`
}

// ContextItemLink is one link of a file.
type ContextItemLink struct {
	To       string `json:"to"`
	As       string `json:"as,omitempty"`
	When     string `json:"when,omitempty"`
	Effect   string `json:"effect,omitempty"`
	Verb     string `json:"verb,omitempty"`
	Affects  string `json:"affects,omitempty"`
	Sign     string `json:"sign,omitempty"`
	Standing string `json:"standing,omitempty"`
}

// ContextItemGap is one thing missing in a file or a link it starts.
type ContextItemGap struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// Status is the context for the UI to draw: the first files by name, each with
// its kind, name, links and Units, of a typed file also what the engine reads
// in it, and what is missing or wrong. A link or a Unit named twice is kept
// once.
func (r ContextReading) Status() ContextStatus {
	files := slices.SortedFunc(slices.Values(r.files), func(a, b ContextFile) int { return strings.Compare(a.Name, b.Name) })
	wrong := map[string][]string{}
	for _, m := range r.wrong {
		wrong[m.name] = append(wrong[m.name], m.Reason)
	}
	open := r.graph.OpenGaps(ontology.View{})
	gaps := map[string][]ContextItemGap{}
	for _, g := range open {
		name := g.About
		if it, ok := r.graph.Get(name); ok && it.Class == ontology.Link {
			name = it.From
		}
		text := g.Text
		if g.Sort == ontology.SortQuestion {
			// The gap's text is the question's, and the status holds no file's text.
			text = "Nobody has answered this yet"
		}
		gaps[name] = appendRef(gaps[name], ContextItemGap{clip(g.Key, maxStatusContextText),
			clip(oneLine(text), maxStatusContextText)})
	}
	out := ContextStatus{Files: len(files), Gaps: len(open), Wrong: len(wrong)}
	size := len("[]")
	for _, f := range files[:min(len(files), MaxStatusContextFiles)] {
		item := r.item(f)
		item.Gaps = gaps[f.Name]
		item.Wrong = clip(strings.Join(wrong[f.Name], "; "), maxStatusContextWrong)
		data, err := json.Marshal(item)
		if size += len(data) + 1; err != nil || size > maxStatusContextBytes {
			break
		}
		out.Items = append(out.Items, item)
	}
	return out
}

func (r ContextReading) item(f ContextFile) ContextItem {
	word := func(s string) string { return clip(s, maxStatusContextWord) }
	item := ContextItem{Kind: word(f.Kind), Name: word(f.Name)}
	if f.Wrong != "" {
		item.Kind = unreadableKind
	}
	for _, u := range f.Units {
		if u != "" {
			item.Units = appendRef(item.Units, word(u))
		}
	}
	it, ok := r.graph.Get(f.Name)
	if !f.Typed || f.Wrong != "" || !ok || it.Kind == coreNote {
		// A free note, or a typed file that is wrong and counts as one.
		for _, l := range f.Links {
			item.Links = appendRef(item.Links, ContextItemLink{To: word(l.To), As: word(l.As)})
		}
		return item
	}
	item.Core, item.Scope, item.Standing = word(it.Kind), word(it.Scope()), word(it.Standing())
	for _, about := range it.About {
		item.About = appendRef(item.About, clip(about, maxStatusContextText))
	}
	item.Origin = word(it.Text("origin"))
	for _, fact := range it.List("because") {
		item.Because = appendRef(item.Because, word(fact))
	}
	for _, l := range r.graph.Links(f.Name) {
		if l.From == f.Name {
			text := func(key string) string { return clip(oneLine(l.Text(key)), maxStatusContextText) }
			// A link takes its file's standing, so only another is worth saying.
			own := l.Text("standing")
			if own == it.Standing() {
				own = ""
			}
			item.Links = appendRef(item.Links, ContextItemLink{To: word(l.To), As: word(l.Kind),
				When: text("when"), Effect: text("effect"), Verb: text("verb"), Affects: word(l.Text("affects")),
				Sign: word(l.Text("sign")), Standing: word(own)})
		}
	}
	return item
}

// appendRef adds one to a list the status keeps short, once.
func appendRef[T comparable](list []T, one T) []T {
	if len(list) >= MaxStatusContextRefs || slices.Contains(list, one) {
		return list
	}
	return append(list, one)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
