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

package view

import (
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// A pair is who talks to whom, and the actions in which they do.
type pair struct {
	from, to string
	in       []string
}

// Software is the software at one level: the actors around it, and the Units
// in it. An actor who does an action that a Unit performs works with that
// Unit, and a Unit whose action tells an actor reaches them.
func Software(g *ontology.Graph, level c4.Level) (c4.Diagram, []Gap) {
	r := newReader(g)
	d := c4.Diagram{Level: level, System: c4.Element{ID: "(system)", Name: r.name(whole), Kind: c4.System, Says: r.detail(whole, description)}}
	if d.System.Says == "" {
		r.gap(description, "the software", "no note about no Unit in particular says what the software does")
	}
	pairs := r.pairs()
	for _, a := range r.kind(actor) {
		if !slices.ContainsFunc(pairs, func(p pair) bool { return p.from == a.ID || p.to == a.ID }) {
			continue
		}
		e := c4.Element{ID: a.ID, Name: r.name(a.ID), Says: r.says(a.ID)}
		switch strings.ToLower(r.detail(a.ID, kindOf)) {
		case person:
			e.Kind = c4.Person
		case "system":
			e.Kind = c4.System
		}
		d.Elements = append(d.Elements, e)
	}
	if level == c4.Container {
		d.Elements = append(d.Elements, r.parts()...)
		for _, p := range pairs {
			says, how := r.talk(p)
			d.Relations = append(d.Relations, c4.Relation{From: p.from, To: p.to, Says: says, Technology: how})
		}
		r.strays(pairs)
		return d, r.gaps
	}
	d.Relations = append(d.Relations, r.joined(pairs, d.System.ID)...)
	return d, r.gaps
}

func (r *reader) parts() []c4.Element {
	units := r.kind(unit)
	out := make([]c4.Element, 0, len(units))
	for _, u := range units {
		e := c4.Element{ID: u.ID, Name: r.name(u.ID), Kind: c4.Program, Technology: r.builtWith(u.ID), Says: r.detail(u.ID, description)}
		switch form := strings.ToLower(r.detail(u.ID, shape)); form {
		case "", "app":
		case string(c4.Web), string(c4.Store), string(c4.Queue):
			e.Form = c4.Form(form)
		default:
			r.gap(shape, e.Name, "%q is no shape; use one of: app, web, store, queue", form)
		}
		out = append(out, e)
	}
	return out
}

// pairs are who talks to whom, in the order of the files.
func (r *reader) pairs() []pair {
	var out []pair
	add := func(from, to, in string) {
		i := slices.IndexFunc(out, func(p pair) bool { return p.from == from && p.to == to })
		if i < 0 {
			i, out = len(out), append(out, pair{from: from, to: to})
		}
		if in != "" && !slices.Contains(out[i].in, in) {
			out[i].in = append(out[i].in, in)
		}
	}
	for _, a := range r.kind(action) {
		for _, by := range r.from(a.ID, performedBy) {
			for _, who := range r.to(a.ID, does) {
				add(who.From, by.To, a.ID)
			}
			for _, who := range r.from(a.ID, tells) {
				add(by.To, who.To, a.ID)
			}
		}
	}
	for _, u := range r.kind(unit) {
		for _, l := range r.from(u.ID, uses) {
			add(u.ID, l.To, "")
		}
	}
	return out
}

// The tables that say what an arrow is for: from what the text is about, and
// to it.
var (
	talksTo = []string{"Talks to", forHead, "How"}
	usedBy  = []string{"Used by", forHead, "How"}
)

// talk is what an arrow is for, and how. Where no table says it, and there is
// one action, that is what it is for.
func (r *reader) talk(p pair) (says, how string) {
	for _, side := range []struct {
		about, other string
		head         []string
	}{{p.from, p.to, talksTo}, {p.to, p.from, usedBy}} {
		if r.item(side.about).Kind != unit {
			continue
		}
		for _, t := range r.tables(side.about, side.head...) {
			for _, row := range t.rows {
				if row[0] == side.other {
					return row[1], row[2]
				}
			}
		}
	}
	if len(p.in) == 1 {
		return r.name(p.in[0]), ""
	}
	return "", ""
}

// strays are rows about an arrow that no link of the ontology makes.
func (r *reader) strays(pairs []pair) {
	for _, u := range r.kind(unit) {
		for _, side := range [][]string{talksTo, usedBy} {
			for _, t := range r.tables(u.ID, side...) {
				for _, row := range t.rows {
					p := pair{from: u.ID, to: row[0]}
					if side[0] == usedBy[0] {
						p.from, p.to = p.to, p.from
					}
					if !slices.ContainsFunc(pairs, func(o pair) bool { return o.from == p.from && o.to == p.to }) {
						r.gap("relation", r.name(u.ID), "a table says that %s talks to %s, and no link does", p.from, p.to)
					}
				}
			}
		}
	}
}

// joined are the arrows of the software as one. What an arrow is for is said by
// a table about the whole, or by the one arrow that it stands for.
func (r *reader) joined(pairs []pair, system string) []c4.Relation {
	var out []c4.Relation
	for _, p := range pairs {
		in, rel := r.item(p.from).Kind == actor, c4.Relation{From: p.from, To: system}
		who, head := p.from, usedBy
		if !in {
			rel, who, head = c4.Relation{From: system, To: p.to}, p.to, talksTo
		}
		if r.item(who).Kind != actor || slices.ContainsFunc(out, func(o c4.Relation) bool { return o.From == rel.From && o.To == rel.To }) {
			continue
		}
		var same []pair
		for _, o := range pairs {
			if in && o.from == who || !in && o.to == who {
				same = append(same, o)
			}
		}
		if len(same) == 1 {
			rel.Says, _ = r.talk(p)
		}
		for _, t := range r.tables(whole, head...) {
			for _, row := range t.rows {
				if row[0] == who {
					rel.Says = row[1]
				}
			}
		}
		out = append(out, rel)
	}
	return out
}

// builtWith is what a Unit is written in: as a table says it, or else a choice.
func (r *reader) builtWith(id string) string {
	if said := r.detail(id, technology); said != "" {
		return said
	}
	c, _ := r.g.Chosen(ontology.DecidesLanguage, id)
	return c.Picks
}
