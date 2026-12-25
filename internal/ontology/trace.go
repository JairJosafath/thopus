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

import "slices"

// Direction is which way a trace runs.
type Direction string

// The directions of a trace.
const (
	// Breaks follows what a change reaches.
	Breaks Direction = "breaks"
	// Rests follows what something depends on.
	Rests Direction = "rests"
)

// How says what a trace means for the box it reached.
type How string

// What a trace may say of a box.
const (
	MayBreak  How = "may break"
	LookAgain How = "look at it again"
	RestsOn   How = "rests on"
)

// A Step is one box a trace reached.
type Step struct {
	ID string
	// From is the box or pin it came from, and Via the link, "" for what a
	// pin is stuck on.
	From, Via string
	// Far is how many links away it is.
	Far int
	How How
	// When are the conditions this way holds under, all of them; there may be
	// another way under other conditions. A box some way reaches without any
	// condition has none here. They are sentences, so whether they hold is
	// for the reader to say.
	When []string
}

// Trace follows a change (Breaks) or what something depends on (Rests) from a
// box, a link or a pin, at most depth links far; 0 is any distance. It names
// each box once, nearest first; twice only when it has to be looked at again
// nearby and may also break by a longer way.
//
// What may break is followed further. What has to be looked at again is not,
// but for the parts that do the work: only when it turns out to change does
// the change go on, and that is the next question.
func (g *Graph) Trace(id string, d Direction, depth int) []Step {
	start, ok := g.byID[id]
	if !ok {
		return nil
	}
	t := tracer{g: g, dir: d, depth: depth, done: map[string]int{}, asked: map[string]bool{}}
	switch start.Class {
	case Box:
		t.done[id] = 0
		t.steps = []Step{{ID: id}}
	case Link:
		t.link(start)
	case Pin:
		t.pin(start)
	}
	t.spread()
	if d == Breaks {
		t.again(id)
	}
	out := slices.DeleteFunc(t.steps, func(s Step) bool { return s.Far == 0 })
	slices.SortStableFunc(out, func(a, b Step) int { return a.Far - b.Far })
	return out
}

// DefaultDepth is how far a trace goes when nobody says: past it #802 found
// only people who are told, and without it one change reached a whole file.
const DefaultDepth = 3

// Beyond counts the boxes a trace doesn't reach within depth links, and would
// without that limit.
func (g *Graph) Beyond(id string, d Direction, depth int) int {
	if depth == 0 {
		return 0
	}
	boxes := func(depth int) int {
		found := map[string]bool{}
		for _, s := range g.Trace(id, d, depth) {
			found[s.ID] = true
		}
		return len(found)
	}
	return boxes(0) - boxes(depth)
}

// refs are the pins an item names in its own fields, as a rule does its facts.
func refs(it *Item) []string {
	var out []string
	for _, d := range fieldsOf(it.Class, it.Kind) {
		if len(d.Refs) > 0 {
			out = append(out, it.List(d.Name)...)
		}
	}
	return out
}

type tracer struct {
	g     *Graph
	dir   Direction
	depth int
	// done is how far each box is, by the way it was reached first.
	done  map[string]int
	steps []Step
	// asked are the pins it started from, as a rule and a fact may name each other.
	asked map[string]bool
}

func (t *tracer) add(s Step) {
	far, done := t.done[s.ID]
	if done && s.How == LookAgain && s.Far < far {
		done = false
	}
	if !done && (t.depth == 0 || s.Far <= t.depth) {
		t.done[s.ID] = s.Far
		t.steps = append(t.steps, s)
	}
}

// hits says whether a change travels over a link from one of its ends.
func (g *Graph) hits(l *Item, from string) bool {
	way := g.def(l).Hits
	if own := l.Text(affectsField); own != "" {
		way = own
	}
	return way == hitsTo && l.From == from || way == hitsFrom && l.To == from
}

// def is what the engine knows of a link: nothing when it touches a note.
func (g *Graph) def(l *Item) *linkDef {
	if g.loose[l.ID] {
		return &free
	}
	return linkKind(l.Kind)
}

func other(l *Item, end string) string {
	if l.From == end {
		return l.To
	}
	return l.From
}

func when(before []string, l *Item) []string {
	w := l.Text(whenField)
	if w == "" || slices.Contains(before, w) {
		return before
	}
	return append(slices.Clone(before), w)
}

// spread follows what may break, or what it all rests on. It first goes as far
// as it can without a condition, so that a box is only said to depend on one
// when every way to it does.
func (t *tracer) spread() {
	how := MayBreak
	if t.dir == Rests {
		how = RestsOn
	}
	for _, certain := range []bool{true, false} {
		for far := 0; ; far++ {
			any := false
			for i := 0; i < len(t.steps); i++ {
				s := t.steps[i]
				any = any || s.Far >= far
				if s.Far != far || s.How == LookAgain {
					continue
				}
				for _, l := range t.g.touching[s.ID] {
					to := other(l, s.ID)
					from := s.ID
					if t.dir == Rests {
						from = to
					}
					if to == s.ID || !t.g.hits(l, from) || certain && l.Text(whenField) != "" {
						continue
					}
					t.add(Step{ID: to, From: s.ID, Via: l.ID, Far: far + 1, How: how, When: when(s.When, l)})
				}
			}
			if !any {
				break
			}
		}
	}
}

// again adds what has to be looked at again: the other end of the links that
// ask for it, from what changed and from what may break.
func (t *tracer) again(start string) {
	for i := 0; i < len(t.steps); i++ {
		s := t.steps[i]
		changed := s.ID == start || s.How == LookAgain
		for _, l := range t.g.touching[s.ID] {
			a, from := t.g.def(l).Again, other(l, s.ID)
			if t.g.hits(l, from) && (a == againWhenHit || a == againWhenChanged && changed) {
				t.add(Step{ID: from, From: s.ID, Via: l.ID, Far: s.Far + 1, How: LookAgain, When: when(s.When, l)})
			}
		}
	}
}

// link starts from a changed link: the end a change travels to may break, the
// other has to be looked at again.
func (t *tracer) link(l *Item) {
	for _, end := range []string{l.From, l.To} {
		from := other(l, end)
		switch {
		case t.dir == Rests:
			t.add(Step{ID: end, From: l.ID, Via: l.ID, Far: 1, How: RestsOn, When: when(nil, l)})
		case t.g.hits(l, from):
			t.add(Step{ID: end, From: l.ID, Via: l.ID, Far: 1, How: MayBreak, When: when(nil, l)})
		}
	}
	if t.dir == Breaks {
		for _, end := range []string{l.From, l.To} {
			t.add(Step{ID: end, From: l.ID, Via: l.ID, Far: 1, How: LookAgain, When: when(nil, l)})
		}
	}
}

// pin starts from a changed rule, fact, question or example: what it is about
// has to be looked at again, and so has what the rules that rest on it are about.
func (t *tracer) pin(p *Item) {
	if t.dir == Rests || t.asked[p.ID] {
		return
	}
	t.asked[p.ID] = true
	for i := range t.g.o.Items {
		if r := &t.g.o.Items[i]; r.Class == Pin && slices.Contains(refs(r), p.ID) {
			t.pin(r)
		}
	}
	for _, id := range p.About {
		switch on := t.g.byID[id]; on.Class {
		case Box:
			t.add(Step{ID: id, From: p.ID, Far: 1, How: LookAgain})
		case Link:
			for _, end := range []string{on.From, on.To} {
				t.add(Step{ID: end, From: p.ID, Via: id, Far: 1, How: LookAgain, When: when(nil, on)})
			}
		case Pin:
			t.pin(on)
		}
	}
}
