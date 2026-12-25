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

	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// Data is what the Units keep. The columns are in a table headed Field, Type
// and Key; a type that ends in ? may be empty, and a key is primary, unique, or
// to another thing. How many of one go with the other follows from the keys.
func Data(g *ontology.Graph) (erd.Diagram, []Gap) {
	r := newReader(g)
	d := erd.Diagram{System: r.name(whole)}
	kept := func(id string) bool { return r.item(id).Kind == thing && len(r.from(id, keptBy)) > 0 }
	tied := map[[2]string]bool{}
	for _, it := range r.kind(thing) {
		if !kept(it.ID) {
			continue
		}
		e := erd.Entity{Name: r.name(it.ID)}
		for _, t := range r.tables(it.ID, "Field", "Type", "Key") {
			for _, row := range t.rows {
				a, to := r.column(e.Name, row)
				if to != "" && !kept(to) {
					r.gap("foreign-key", e.Name+"."+a.Name, "it points to %q, and no Unit keeps a thing of that name", to)
					to = ""
				}
				if to != "" {
					a.Foreign = r.name(to)
					tied[[2]string{it.ID, to}], tied[[2]string{to, it.ID}] = true, true
					d.Relations = append(d.Relations, r.relation(it.ID, to, a))
				}
				e.Attributes = append(e.Attributes, a)
			}
		}
		d.Entities = append(d.Entities, e)
	}
	for i := range d.Relations {
		// An only column that is the whole primary key can't have two rows with one value.
		rel := &d.Relations[i]
		for _, e := range d.Entities {
			keys := slices.DeleteFunc(slices.Clone(e.Attributes), func(a erd.Attribute) bool { return !a.Primary })
			if len(keys) != 1 {
				continue
			}
			if keys[0].Foreign == rel.To && e.Name == rel.From && rel.FromMany == erd.ZeroOrMany {
				rel.FromMany = erd.ZeroOrOne
			}
			if keys[0].Foreign == rel.From && e.Name == rel.To && rel.ToMany == erd.ZeroOrMany {
				rel.ToMany = erd.ZeroOrOne
			}
		}
	}
	for _, l := range r.all {
		if l.Kind == relates && l.Class == ontology.Link && kept(l.From) && kept(l.To) && !tied[[2]string{l.From, l.To}] {
			r.gap("foreign-key", r.name(l.From)+" - "+r.name(l.To),
				"no field says which goes with which; many to many needs a thing between the two, with a key to each")
		}
	}
	return d, r.gaps
}

func (r *reader) column(entity string, row []string) (erd.Attribute, string) {
	a, to := erd.Attribute{Name: row[0]}, ""
	a.Type, a.Optional = strings.CutSuffix(row[1], "?")
	for key := range strings.SplitSeq(row[2], ",") {
		key = strings.TrimSpace(key)
		if other, ok := strings.CutPrefix(key, "to "); ok {
			to = strings.TrimSpace(other)
			continue
		}
		switch key {
		case "":
		case "primary":
			a.Primary = true
		case "unique":
			a.Unique = true
		default:
			r.gap("attribute", entity+"."+a.Name, "%q is no key; use primary, unique, or to and the name of a thing", key)
		}
	}
	return a, to
}

// relation is the line that a foreign key makes, with the verb of the link
// between the two, read the way that the link goes.
func (r *reader) relation(child, parent string, a erd.Attribute) erd.Relation {
	one, many := erd.One, erd.ZeroOrMany
	if a.Optional {
		one = erd.ZeroOrOne
	}
	if a.Unique {
		many = erd.ZeroOrOne
	}
	for _, l := range r.from(child, relates) {
		if l.To == parent {
			return erd.Relation{From: r.name(child), To: r.name(parent), FromMany: many, ToMany: one, Says: l.Text("verb")}
		}
	}
	rel := erd.Relation{From: r.name(parent), To: r.name(child), FromMany: one, ToMany: many}
	for _, l := range r.from(parent, relates) {
		if l.To == child {
			rel.Says = l.Text("verb")
			break
		}
	}
	return rel
}
