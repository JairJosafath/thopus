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

package ontology

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// A Task is a piece of work cut from a graph: what one agent builds in one
// sitting (#813).
type Task struct {
	// Unit is the part whose agent does it.
	Unit string
	// About are the boxes, links and rules it is about, by id.
	About []string
	// After are the tasks of the same list that come before it, by index.
	After []int
}

// A Rule is one a builder has to keep, as short text with its examples.
type Rule struct {
	ID, Text string
	// OK are examples that pass and No examples that fail.
	OK, No []string
	// Picks is what a choice picks, and Over what it was chosen over, each with
	// why not. A rule that is no choice has neither.
	Picks string
	Over  []string
}

// A Cut is what the builder of a task has to be told: the rules, what nobody
// has settled, and nothing else. Facts stay out (#804).
type Cut struct {
	Task
	Rules []Rule
	// Asked are the questions about it: open ones, which it goes on assuming,
	// and those the person answered.
	Asked []Question
	// Unsaid are the other parts it sends something to or gets something from,
	// when no rule on the link between the two says what that is.
	Unsaid []string
}

// Cut gathers what a task has to be told. A name that isn't there is an error
// with the nearest one.
func (g *Graph) Cut(t Task) (Cut, error) {
	if it, ok := g.byID[t.Unit]; !ok || !isUnit(it) {
		return Cut{}, fmt.Errorf("%q is no Unit", t.Unit)
	}
	if len(t.About) == 0 {
		return Cut{}, fmt.Errorf("a task is about something: a file, a link or a Unit")
	}
	for _, id := range t.About {
		it, ok := g.byID[id]
		if !ok {
			return Cut{}, fmt.Errorf("nothing is called %q%s", id, didYouMean(id, itemIDs(g.o.Items, func(*Item) bool { return true })))
		}
		if it.Class == Pin && it.Kind != cutting.Rule {
			return Cut{}, fmt.Errorf("%q is a %s; a task is about what is built or a rule for it, so name what the %s is about", id, it.Kind, it.Kind)
		}
	}
	h := g.holding(t)
	out := Cut{Task: t, Unsaid: h.unsaid}
	for _, id := range h.told {
		it := g.byID[id]
		switch it.Kind {
		case cutting.Rule:
			out.Rules = append(out.Rules, g.rule(it))
		case cutting.Asks:
			if it.is(fromElsewhere) || it.is(askWorld) && !blank(it.Text(answerField)) {
				continue
			}
			out.Asked = append(out.Asked, asQuestion(it))
		}
	}
	return out, nil
}

func (g *Graph) rule(it *Item) Rule {
	r := Rule{ID: it.ID, Text: oneLine(it.Text(textField))}
	if choosing(it) {
		r.Picks, r.Over = oneLine(it.Text(picksField)), it.List(overField)
	}
	for _, from := range append([]*Item{it}, g.pinned[it.ID]...) {
		if from != it && from.Kind != cutting.Example {
			continue
		}
		if ok := oneLine(from.Text(okField)); ok != "" {
			r.OK = append(r.OK, ok)
		}
		if no := oneLine(from.Text(noField)); no != "" {
			r.No = append(r.No, no)
		}
	}
	return r
}

// holding is all that a task rests on: a change to any of it touches the task.
type holding struct {
	items map[string]bool
	// told are the rules and questions in it, in the order found, and unsaid
	// is as Cut's.
	told, unsaid []string
}

func (g *Graph) holding(t Task) holding {
	h := holding{items: map[string]bool{}}
	pins := func(id string) {
		for _, p := range g.pinned[id] {
			g.hold(&h, t.Unit, p)
		}
	}
	var others []string
	for _, id := range t.About {
		it, ok := g.byID[id]
		// What was cut from may be gone since.
		h.items[id] = true
		if !ok {
			continue
		}
		switch it.Class {
		case Pin:
			g.hold(&h, "", it)
			for _, on := range it.About {
				h.items[on] = true
			}
		case Link:
			h.items[it.From], h.items[it.To] = true, true
			pins(id)
		case Box:
			pins(id)
			for _, l := range g.touching[id] {
				far := other(l, id)
				reached := g.hits(l, far)
				if l.From == id || reached {
					h.items[l.ID] = true
					pins(l.ID)
				}
				if again := g.def(l).Again; (reached || g.hits(l, id) && again != 0) && !isUnit(g.byID[far]) {
					h.items[far] = true
				}
			}
			for _, part := range g.across(t.Unit, id) {
				if !slices.Contains(others, part) {
					others = append(others, part)
				}
			}
		}
	}
	for _, part := range others {
		said := false
		for _, l := range g.touching[part] {
			if l.Kind == cutting.Knows && other(l, part) == t.Unit {
				h.items[l.ID] = true
				pins(l.ID)
				said = said || slices.ContainsFunc(g.pinned[l.ID], func(p *Item) bool { return p.Kind == cutting.Rule })
			}
		}
		if !said {
			h.unsaid = append(h.unsaid, part)
		}
	}
	return h
}

// hold adds a pin with what is stuck on it and the facts it rests on. A rule
// for other parts than the task's isn't the task's.
func (g *Graph) hold(h *holding, part string, p *Item) {
	if h.items[p.ID] && slices.Contains(h.told, p.ID) {
		return
	}
	if parts := p.List(unitsField); part != "" && len(parts) > 0 && !slices.Contains(parts, part) || p.is(fromElsewhere) {
		return
	}
	for _, id := range g.stuck(p) {
		h.items[id] = true
		if k := g.byID[id].Kind; (k == cutting.Rule || k == cutting.Asks) && !slices.Contains(h.told, id) {
			h.told = append(h.told, id)
		}
	}
}

// stuck is a pin with what is stuck on it and what it rests on. Of what a choice
// rests on, only the facts and questions count: while its pick stays, another
// rule or choice under it changes nothing for who builds it (#812).
func (g *Graph) stuck(p *Item) []string {
	if !choosing(p) {
		return g.withPin(nil, p.ID)
	}
	list := []string{p.ID}
	for _, ref := range refs(p) {
		if it := g.byID[ref]; it != nil && it.Class == Pin && it.Kind != cutting.Rule {
			list = g.withPin(list, ref)
		}
	}
	return g.pinsOn(list, p.ID)
}

// parts are the Units that do an action or keep a thing.
func (g *Graph) parts(id string) []string {
	var out []string
	for _, l := range g.touching[id] {
		if l.From == id && (l.Kind == cutting.Does || l.Kind == cutting.Keeps) && isUnit(g.byID[l.To]) {
			out = append(out, l.To)
		}
	}
	return out
}

// across are the other parts that work on a box sends something to, or gets
// something from: the box's own part when that is another, and those of the
// actions and things one link away.
func (g *Graph) across(part, id string) []string {
	var out []string
	add := func(id string) {
		for _, p := range g.parts(id) {
			if p != part && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	add(id)
	for _, l := range g.touching[id] {
		if slices.Contains([]string{cutting.Makes, cutting.Needs, cutting.Next}, l.Kind) {
			add(other(l, id))
		}
	}
	return out
}

// Tasks proposes how to cut what the parts do into small tasks: one for each
// action a part performs, with the data that part keeps for it and the rules on
// the part itself in its first. They are in an order in which each comes after
// what it needs. It is a start, for whoever plans to join, split and name.
func (g *Graph) Tasks() []Task {
	var out []Task
	for i := range g.o.Items {
		if u := &g.o.Items[i]; isUnit(u) {
			out = append(out, g.tasksOf(u.ID)...)
		}
	}
	return g.ordered(out)
}

func (g *Graph) tasksOf(part string) []Task {
	var out []Task
	var keeps []string
	for _, l := range g.touching[part] {
		switch {
		case l.To != part:
		case l.Kind == cutting.Does:
			out = append(out, Task{Unit: part, About: []string{l.From}})
		case l.Kind == cutting.Keeps:
			keeps = append(keeps, l.From)
		}
	}
	for _, thing := range keeps {
		at := -1
		for _, word := range []string{cutting.Makes, cutting.Needs} {
			if at < 0 {
				at = slices.IndexFunc(out, func(t Task) bool {
					return slices.ContainsFunc(g.into(thing, word), func(l *Item) bool { return l.From == t.About[0] })
				})
			}
		}
		if at < 0 {
			out = append(out, Task{Unit: part, About: []string{thing}})
			continue
		}
		out[at].About = append(out[at].About, thing)
	}
	if slices.ContainsFunc(g.pinned[part], func(p *Item) bool { return p.Kind == cutting.Rule }) {
		if len(out) == 0 {
			return []Task{{Unit: part, About: []string{part}}}
		}
		out[0].About = append(out[0].About, part)
	}
	return out
}

// ordered puts each task after those it needs. Two that need each other keep
// the order of the first reason found, as what leads to what goes before who
// reads what.
func (g *Graph) ordered(tasks []Task) []Task {
	n := len(tasks)
	before := make([][]int, n)
	var reaches func(from, to int) bool
	reaches = func(from, to int) bool {
		return from == to || slices.ContainsFunc(before[from], func(i int) bool { return reaches(i, to) })
	}
	need := func(later, earlier int) {
		if !reaches(later, earlier) && !reaches(earlier, later) {
			before[later] = append(before[later], earlier)
		}
	}
	about := func(id string) int {
		return slices.IndexFunc(tasks, func(t Task) bool { return slices.Contains(t.About, id) })
	}
	for i := range g.o.Items {
		l := &g.o.Items[i]
		if from, to := about(l.From), about(l.To); l.Class == Link && l.Kind == cutting.Next && from >= 0 && to >= 0 {
			need(to, from)
		}
	}
	for i := range g.o.Items {
		l := &g.o.Items[i]
		reader := about(l.From)
		if l.Class != Link || l.Kind != cutting.Needs || reader < 0 {
			continue
		}
		for _, made := range g.into(l.To, cutting.Makes) {
			if maker := about(made.From); maker >= 0 {
				need(reader, maker)
			}
		}
	}
	var out []Task
	place := make([]int, n)
	done := make([]bool, n)
	for len(out) < n {
		for i, t := range tasks {
			if done[i] || slices.ContainsFunc(before[i], func(b int) bool { return !done[b] }) {
				continue
			}
			for _, b := range before[i] {
				t.After = append(t.After, place[b])
			}
			slices.Sort(t.After)
			done[i], place[i] = true, len(out)
			out = append(out, t)
			break
		}
	}
	return out
}

// Uncut are the actions and things of a part, and the rules, that no task of a
// list is about, in file order: what nobody would be told to build.
func (g *Graph) Uncut(tasks []Task) []string {
	in := map[string]bool{}
	for _, t := range tasks {
		for _, id := range t.About {
			in[id] = true
			for _, l := range g.outOf(id, cutting.Makes) {
				in[l.To] = true
			}
		}
		for _, id := range g.holding(t).told {
			in[id] = true
		}
	}
	var out []string
	for i := range g.o.Items {
		it := &g.o.Items[i]
		if in[it.ID] || it.is(fromElsewhere) {
			continue
		}
		if it.Class == Pin && it.Kind == cutting.Rule || it.Class == Box && len(g.parts(it.ID)) > 0 {
			out = append(out, it.ID)
		}
	}
	return out
}

// A Touch is a task that a newer version touches.
type Touch struct {
	// At is its place in the list asked about.
	At int
	// Says are the changes, a sentence each.
	Says []string
}

// Touched compares with an older version: which tasks cut from that one rest on
// something that is different now. It also gives every task with the names its
// files have now, as a file that was only renamed touches nothing.
func (g *Graph) Touched(older *Graph, tasks []Task) ([]Touch, []Task) {
	names := g.renames(older)
	older = older.renamed(names)
	diff := g.Compare(older)
	followed := make([]Task, len(tasks))
	var out []Touch
	for i, t := range tasks {
		about := make([]string, len(t.About))
		for j, id := range t.About {
			about[j] = follow(id, names)
		}
		t.About = about
		followed[i] = t
		was, is := older.holding(t).items, g.holding(t).items
		touch := Touch{At: i}
		for _, c := range diff {
			if !was[c.ID] && !is[c.ID] {
				continue
			}
			c.Edits = slices.DeleteFunc(slices.Clone(c.Edits), func(e Edit) bool {
				return slices.Contains(cutting.Untold, e.Field) || e.Field == unitsField && was[c.ID] == is[c.ID]
			})
			if c.How == Changed && len(c.Edits) == 0 {
				continue
			}
			touch.Says = append(touch.Says, g.changeText(older, c))
		}
		if len(touch.Says) > 0 {
			out = append(out, touch)
		}
	}
	return out, followed
}

func (g *Graph) changeText(older *Graph, c Change) string {
	it := g.byID[c.ID]
	if it == nil {
		it = older.byID[c.ID]
	}
	what := fmt.Sprintf("%s %s", it.Kind, c.ID)
	if it.Class == Link {
		what = "link " + c.ID
	}
	switch c.How {
	case Added:
		if text := oneLine(it.Text(textField)); text != "" {
			return fmt.Sprintf("new %s: %s", what, text)
		}
		return "new " + what
	case Removed:
		return "gone: " + what
	}
	says := make([]string, len(c.Edits))
	for i, e := range c.Edits {
		says[i] = fmt.Sprintf("%s was %q, now %q", e.Field, oneLine(e.Before), oneLine(e.After))
	}
	return what + ": " + strings.Join(says, "; ")
}

// renames pairs a file that is gone with the one new file that says the same.
func (g *Graph) renames(older *Graph) map[string]string {
	same := func(a, b *Item) bool {
		if a.Class != b.Class || a.Kind != b.Kind {
			return false
		}
		x, y := maps.Clone(a.Fields), maps.Clone(b.Fields)
		delete(x, nameField)
		delete(y, nameField)
		return len(x) == len(y) && (len(x) == 0 || reflect.DeepEqual(x, y))
	}
	missing := func(from, in *Graph) []*Item {
		var out []*Item
		for i := range from.o.Items {
			if it := &from.o.Items[i]; it.Class != Link && !isUnit(it) && in.byID[it.ID] == nil {
				out = append(out, it)
			}
		}
		return out
	}
	gone, fresh := missing(older, g), missing(g, older)
	out := map[string]string{}
	for _, was := range gone {
		var is []*Item
		for _, it := range fresh {
			if same(was, it) {
				is = append(is, it)
			}
		}
		twins := slices.ContainsFunc(gone, func(it *Item) bool { return it != was && same(was, it) })
		if len(is) == 1 && !twins {
			out[was.ID] = is[0].ID
		}
	}
	return out
}

func follow(ref string, names map[string]string) string {
	for _, was := range sortedKeys(names) {
		ref = renamedRef(ref, was, names[was])
	}
	return ref
}

// renamed is the graph with other names for its files.
func (g *Graph) renamed(names map[string]string) *Graph {
	if len(names) == 0 {
		return g
	}
	o := g.Ontology()
	for i := range o.Items {
		it := &o.Items[i]
		it.ID, it.From, it.To = follow(it.ID, names), follow(it.From, names), follow(it.To, names)
		for j := range it.About {
			it.About[j] = follow(it.About[j], names)
		}
		for _, d := range fieldsOf(it.Class, it.Kind) {
			if len(d.Refs) > 0 || len(d.ChoiceRefs) > 0 {
				for j, ref := range it.List(d.Name) {
					it.List(d.Name)[j] = follow(ref, names)
				}
			}
		}
	}
	return build(o)
}
