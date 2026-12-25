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
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Sort is what sort of gap it is.
type Sort string

// The sorts of gap.
const (
	// SortGap is something the ontology doesn't say yet.
	SortGap Sort = "gap"
	// SortQuestion is a question nobody has answered.
	SortQuestion Sort = "question"
	// SortReality is a difference between the plan and what was seen.
	SortReality Sort = "reality"
)

// State is what became of a gap that isn't filled; a filled one is gone.
type State string

// The states of a gap.
const (
	StateOpen State = "open"
	// StateAsked is a gap an unanswered question names. An answer that isn't in the
	// ontology leaves it open again: it still has to be filled in.
	StateAsked State = "asked"
	// StateOutside is a gap that isn't ours to fill.
	StateOutside State = "outside"
)

// A Gap is one thing that is missing.
type Gap struct {
	// About is the item it is missing in, and Key which check says so. A pin
	// about the item closes the gap by naming the key in its closes.
	About, Key string
	Text       string
	Sort       Sort
	State      State
	// By is the pin that closes it, if a pin does.
	By string
}

// Gaps lists what is missing, closed gaps included, so that a reader can tell
// filled from asked. With a view it also lists what was seen to differ from
// the plan there. An empty list says the shape is whole, not that the
// ontology is right or complete.
func (g *Graph) Gaps(v View) []Gap {
	var out []Gap
	for _, class := range []Class{Box, Pin} {
		for i := range g.o.Items {
			if it := &g.o.Items[i]; it.Class == class {
				out = append(out, g.gapsOf(it)...)
			}
		}
	}
	if v.where != "" {
		for _, class := range []Class{Box, Link} {
			for _, it := range g.o.Items {
				if it.Class != class {
					continue
				}
				seen := g.Look(it.ID, v).Seen
				for _, s := range sightings {
					if s.Seen == seen && s.Say != "" {
						out = append(out, g.settle(Gap{About: it.ID, Key: seen, Text: s.Say, Sort: SortReality}))
					}
				}
			}
		}
	}
	return out
}

// OpenGaps are the gaps nobody has filled, asked or marked as from outside.
func (g *Graph) OpenGaps(v View) []Gap {
	return slices.DeleteFunc(g.Gaps(v), func(one Gap) bool { return one.State != StateOpen })
}

func checksOf(it *Item) []checkDef {
	if l := layer(it.Kind); it.Class == Box && l != nil {
		return l.Checks
	}
	if k := pinKind(it.Kind); it.Class == Pin && k != nil {
		return k.Checks
	}
	return nil
}

func (g *Graph) gapsOf(it *Item) []Gap {
	var out []Gap
	for _, c := range checksOf(it) {
		if slices.ContainsFunc(c.Unless, it.is) {
			continue
		}
		for _, found := range g.run(c, it) {
			found.Sort = cmp.Or(c.Sort, SortGap)
			found = g.settle(found)
			if found.State == StateOpen && it.is(fromElsewhere) {
				found.State = StateOutside
			}
			if !slices.ContainsFunc(out, func(o Gap) bool { return o.About == found.About && o.Key == found.Key }) {
				out = append(out, found)
			}
		}
	}
	return out
}

// run returns what one check finds missing in an item.
func (g *Graph) run(c checkDef, it *Item) []Gap {
	switch {
	case c.One != "":
		if len(g.into(it.ID, c.One)) > 1 {
			return []Gap{{About: it.ID, Key: c.Key, Text: c.Say}}
		}
	case c.Reach != nil:
		var out []Gap
		reached := map[string]bool{}
		for _, l := range g.into(it.ID, c.Reach.By) {
			for _, s := range outcomes(l.Text(c.Reach.Effect)) {
				reached[s] = true
			}
		}
		for _, s := range laterStates(it, c.Reach) {
			if !reached[strings.ToLower(s)] {
				out = append(out, Gap{About: it.ID, Key: detail(c.Key, s), Text: fmt.Sprintf(c.Say, s)})
			}
		}
		return out
	case c.Cross != nil:
		return g.crossings(c, it)
	default:
		if !slices.ContainsFunc(c.Any, func(p proof) bool { return g.proven(p, it) }) {
			return []Gap{{About: it.ID, Key: c.Key, Text: cmp.Or(c.Say, it.Text("text"))}}
		}
	}
	return nil
}

func detail(key, of string) string { return key + " " + of }

// laterStates are the states something must bring a thing to: all but the one
// it starts in.
func laterStates(it *Item, r *reach) []string {
	if all := it.List(r.States); len(all) > 1 {
		return all[1:]
	}
	return nil
}

// outcomes are the states an effect such as "open, asked > closed" ends in, in
// lower case. It compares whole names, so "unpaid" is no "paid", and a name
// with a comma or an "and" in it counts as well as the names between them.
func outcomes(effect string) []string {
	parts := strings.Split(strings.ToLower(effect), ">")
	last := parts[len(parts)-1]
	out := []string{strings.TrimSpace(last)}
	for _, part := range strings.FieldsFunc(last, func(r rune) bool { return r == ',' || r == '/' }) {
		out = append(out, strings.TrimSpace(part))
		for or := range strings.SplitSeq(part, " or ") {
			for and := range strings.SplitSeq(or, " and ") {
				out = append(out, strings.TrimSpace(and))
			}
		}
	}
	return out
}

func (g *Graph) crossings(c checkDef, part *Item) []Gap {
	var out []Gap
	for _, does := range g.outOf(part.ID, c.Cross.Does) {
		for _, writes := range g.outOf(does.To, c.Cross.Writes) {
			keeps := g.into(writes.To, c.Cross.Keeps)
			if len(keeps) == 0 || slices.ContainsFunc(keeps, func(l *Item) bool { return l.From == part.ID }) {
				continue
			}
			keeper := keeps[0].From
			if !slices.ContainsFunc(g.touching[part.ID], func(l *Item) bool {
				return l.Kind == c.Cross.Knows && (l.From == keeper || l.To == keeper)
			}) {
				out = append(out, Gap{
					About: writes.To, Key: detail(c.Key, part.ID),
					Text: fmt.Sprintf(c.Say, part.Name(), g.Name(keeper)),
				})
			}
		}
	}
	return out
}

func (g *Graph) proven(p proof, it *Item) bool {
	if p.Linked {
		return len(g.touching[it.ID]) > 0
	}
	if len(p.Fields) > 0 {
		return !slices.ContainsFunc(p.Fields, func(f string) bool { return it.Text(f) == "" })
	}
	from := []string{it.ID}
	for i := 0; p.Through != "" && i < len(from); i++ {
		for _, l := range g.outOf(from[i], p.Through) {
			if !slices.Contains(from, l.To) {
				from = append(from, l.To)
			}
		}
	}
	for _, id := range from {
		ls := g.into(id, p.In)
		if p.Out != "" {
			ls = g.outOf(id, p.Out)
		}
		if slices.ContainsFunc(ls, func(l *Item) bool { return !l.is(p.Not) }) {
			return true
		}
	}
	return false
}

func (g *Graph) into(id, kind string) []*Item {
	return g.touch(id, func(l *Item) bool { return l.Kind == kind && l.To == id })
}

func (g *Graph) outOf(id, kind string) []*Item {
	return g.touch(id, func(l *Item) bool { return l.Kind == kind && l.From == id })
}

func (g *Graph) touch(id string, want func(*Item) bool) []*Item {
	var out []*Item
	for _, l := range g.touching[id] {
		if want(l) {
			out = append(out, l)
		}
	}
	return out
}

// settle looks for a pin that closes the gap by name. A question about the
// item alone doesn't: it may ask something else.
func (g *Graph) settle(one Gap) Gap {
	one.State = StateOpen
	for _, p := range g.pinned[one.About] {
		k := pinKind(p.Kind)
		if k.Closes == "" || !slices.Contains(p.List(closesField), one.Key) || k.Closes == StateAsked && p.Text(answerField) != "" {
			continue
		}
		if one.State != StateOutside {
			one.State, one.By = k.Closes, p.ID
		}
	}
	return one
}

// gapKeys are the keys of every gap an item could have, which a pin about it
// may close.
func gapKeys(it *Item, byID map[string]*Item) []string {
	var keys []string
	for _, c := range checksOf(it) {
		switch {
		case c.Sort == SortQuestion, c.Cross != nil:
		case c.Reach != nil:
			for _, s := range laterStates(it, c.Reach) {
				keys = append(keys, detail(c.Key, s))
			}
		default:
			keys = append(keys, c.Key)
		}
	}
	if it.Class == Pin {
		return keys
	}
	// A crossing is found in the part that writes, and is about what it writes.
	for _, l := range layers {
		for _, c := range l.Checks {
			if c.Cross == nil || it.Class != Box || !slices.ContainsFunc(linkKind(c.Cross.Writes).Ends,
				func(e [2]string) bool { return e[1] == it.Kind }) {
				continue
			}
			for _, id := range sortedKeys(byID) {
				if b := byID[id]; b.Class == Box && b.Kind == l.ID {
					keys = append(keys, detail(c.Key, id))
				}
			}
		}
	}
	for _, s := range sightings {
		if s.Say != "" {
			keys = append(keys, s.Seen)
		}
	}
	return keys
}
