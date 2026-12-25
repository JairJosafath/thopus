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
	"slices"
	"strings"
)

// A Slice is what one agent needs to know for one box, as the text it reads.
type Slice struct {
	For string
	// Items are the ids of the boxes, links and pins in it.
	Items []string
	// LeftOut are the ids of the boxes near it that didn't fit, nearest first,
	// and of the rules, facts, questions and examples about them.
	LeftOut []string
	// Apart counts the boxes with no way to or from it.
	Apart int
	// Over is set when what is the box's own alone is more than the budget. It
	// is in the text all the same.
	Over bool
	Text string
}

// Slice gathers what is around a box, nearest first, in a text of at most
// budget bytes. The box's own work and data, and every rule and question about
// those, are never dropped: when they alone don't fit, the slice is Over and
// says so.
func (g *Graph) Slice(id string, budget int) (Slice, error) {
	if it, ok := g.byID[id]; !ok || it.Class != Box {
		return Slice{}, fmt.Errorf("%q is no box; a slice is made around one", id)
	}
	if budget <= 0 {
		return Slice{}, fmt.Errorf("a budget of %d holds nothing", budget)
	}
	s := slicer{g: g, id: id, budget: budget, own: map[string]bool{id: true}, in: map[string]bool{id: true}, lines: map[string]string{}}
	near := []string{id}
	for _, l := range g.touching[id] {
		if g.def(l).Own && l.To == id {
			s.own[l.From], s.in[l.From] = true, true
			near = append(near, l.From)
		}
	}
	// Then what says that it concerns this Unit.
	for _, it := range g.o.Items {
		if !slices.Contains(it.List(unitsField), id) {
			continue
		}
		if it.Class == Pin {
			s.pins = append(s.pins, it.ID)
		} else {
			near = append(near, it.ID)
		}
	}
	for _, l := range g.touching[id] {
		near = append(near, other(l, id))
	}
	for _, d := range []Direction{Rests, Breaks} {
		for _, step := range g.Trace(id, d, 0) {
			near = append(near, step.ID)
		}
	}
	for _, one := range near {
		if !slices.Contains(s.near, one) {
			s.near = append(s.near, one)
		}
	}
	for _, it := range g.o.Items {
		if it.Class == Box && !slices.Contains(s.near, it.ID) {
			s.apart++
		}
	}
	// A quarter is for the list of what isn't there, but its own comes first.
	list := budget / 4
	best := s.build(list)
	if over := len(best.Text) - budget; over > 0 {
		best = s.build(len(leftOut(best.LeftOut, list)) - over)
		best.Over = len(best.Text) > budget
	}
	for _, one := range s.near {
		if best.Over || s.in[one] || s.size(best.Items)+len(s.line(one)) > budget {
			continue
		}
		s.in[one] = true
		if with := s.build(list); len(with.Text) <= budget {
			best = with
		} else {
			delete(s.in, one)
		}
	}
	if best.Over {
		best.Text = fmt.Sprintf("OVER BUDGET: its own work, data and rules alone take more than %d bytes. None of them is left out.\n", budget) + best.Text
	}
	return best, nil
}

type slicer struct {
	g       *Graph
	id      string
	budget  int
	near    []string
	apart   int
	pins    []string // those that name the Unit
	own, in map[string]bool
	lines   map[string]string
}

// build writes the slice, with at most list bytes for what was left out.
func (s *slicer) build(list int) Slice {
	out := Slice{For: s.id, Apart: s.apart}
	var boxes, joins, stuck, left, leftPins []string
	for _, id := range s.near {
		if s.in[id] {
			boxes = append(boxes, id)
		} else {
			left = append(left, id)
		}
	}
	for _, id := range s.pins {
		stuck = s.g.withPin(stuck, id)
	}
	for _, id := range boxes {
		stuck = s.g.pinsOn(stuck, id)
	}
	for _, id := range boxes {
		for _, l := range s.g.touching[id] {
			whole := s.in[l.From] && s.in[l.To]
			if whole && !slices.Contains(joins, l.ID) {
				joins = append(joins, l.ID)
			}
			// A rule on the box's own link stays, though the other end may not.
			if whole || s.own[id] {
				stuck = s.g.pinsOn(stuck, l.ID)
			}
		}
	}
	for _, id := range left {
		leftPins = s.g.pinsOn(leftPins, id)
		for _, l := range s.g.touching[id] {
			leftPins = s.g.pinsOn(leftPins, l.ID)
		}
	}
	leftPins = slices.DeleteFunc(leftPins, func(id string) bool { return slices.Contains(stuck, id) })
	out.Items = slices.Concat(boxes, joins, stuck)
	out.LeftOut = slices.Concat(left, leftPins)

	var b strings.Builder
	for _, part := range []struct {
		title string
		ids   []string
	}{{"Boxes", boxes}, {"Links", joins}, {"Rules, facts, questions and examples", stuck}} {
		if len(part.ids) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s:\n", part.title)
		for _, id := range part.ids {
			b.WriteString(s.line(id))
		}
	}
	// What isn't there stands first, so that a reader who is cut off knows it.
	head := fmt.Sprintf("What %s needs, from version %s\n", s.g.nameID(s.id), s.g.version) + leftOut(out.LeftOut, list)
	if s.apart > 0 {
		head += fmt.Sprintf("Not connected to it: %d boxes\n", s.apart)
	}
	out.Text = head + b.String()
	return out
}

// size is how many bytes of the text the items take.
func (s *slicer) size(ids []string) int {
	n := 0
	for _, id := range ids {
		n += len(s.line(id))
	}
	return n
}

func (s *slicer) line(id string) string {
	l, ok := s.lines[id]
	if !ok {
		l = s.g.Line(id) + "\n"
		s.lines[id] = l
	}
	return l
}

// pinsOn adds the pins stuck on an item, those stuck on them and the facts they
// rest on, to a list that has each once.
func (g *Graph) pinsOn(list []string, id string) []string {
	for _, p := range g.pinned[id] {
		list = g.withPin(list, p.ID)
	}
	return list
}

func (g *Graph) withPin(list []string, id string) []string {
	if slices.Contains(list, id) {
		return list
	}
	list = append(list, id)
	for _, ref := range refs(g.byID[id]) {
		list = g.withPin(list, ref)
	}
	return g.pinsOn(list, id)
}

// leftOut says what isn't there: by id as far as room bytes go, and by number
// beyond that.
func leftOut(ids []string, room int) string {
	if len(ids) == 0 {
		return "Left out: nothing\n"
	}
	head := fmt.Sprintf("Left out for size, nearest first (%d):", len(ids))
	var b strings.Builder
	for i, id := range ids {
		rest := fmt.Sprintf(" and %d more", len(ids)-i)
		if len(head)+b.Len()+1+len(id)+len(rest)+1 > room {
			b.WriteString(rest)
			break
		}
		b.WriteString(" " + id)
	}
	return head + b.String() + "\n"
}
