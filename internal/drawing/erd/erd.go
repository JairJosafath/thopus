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

// Package erd draws the data as an entity-relationship diagram in crow's foot
// notation: tables with their columns, types and keys, and how many there are
// on each end. Its rules and looks, with their source, are in
// docs/notations/erd.md.
package erd

import (
	"fmt"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// Many is how many there are on one end of a relation.
type Many string

// The four ends of crow's foot.
const (
	One        Many = "exactly one"
	ZeroOrOne  Many = "none or one"
	OneOrMany  Many = "one or more"
	ZeroOrMany Many = "none or more"
)

// heads are how the ends look.
var heads = map[Many]drawing.Head{
	One: drawing.OneOnly, ZeroOrOne: drawing.ZeroOrOne, OneOrMany: drawing.OneOrMany, ZeroOrMany: drawing.ZeroOrMany,
}

// An Attribute is one column.
type Attribute struct {
	Name, Type string
	Primary    bool
	Foreign    string // the entity it points to
	Unique     bool
	Optional   bool // it may be empty
}

// An Entity is one table.
type Entity struct {
	Name       string
	Attributes []Attribute
}

// A Relation links two entities. FromMany is how many From there are for one
// To, and ToMany how many To for one From.
type Relation struct {
	From, To         string
	FromMany, ToMany Many
	Says             string // read from From to To: "is backed by"
}

// A Diagram is the data of one system.
type Diagram struct {
	System    string
	Entities  []Entity
	Relations []Relation
}

func several(m Many) bool { return m == OneOrMany || m == ZeroOrMany }

// Check says which rules of the notation the diagram breaks.
func Check(d Diagram) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if len(d.Entities) == 0 {
		add("entity", d.System, "there is no entity to draw")
	}
	known := map[string]Entity{}
	for _, e := range d.Entities {
		if _, twice := known[e.Name]; twice || e.Name == "" {
			add("entity", e.Name, "an entity needs a name of its own")
		}
		known[e.Name] = e
		out = append(out, checkAttributes(e)...)
	}
	linked := map[string]bool{}
	for _, r := range d.Relations {
		out = append(out, checkRelation(r, known)...)
		linked[r.From], linked[r.To] = true, true
	}
	for _, e := range d.Entities {
		if !linked[e.Name] && len(d.Entities) > 1 {
			add("connected", e.Name, "no relation says what it has to do with the rest")
		}
		for _, a := range e.Attributes {
			if a.Foreign != "" && !related(d, e.Name, a.Foreign) {
				add("foreign-key", e.Name+"."+a.Name, "it points to %s, and no relation is drawn between them", a.Foreign)
			}
		}
	}
	return out
}

func related(d Diagram, a, b string) bool {
	for _, r := range d.Relations {
		if r.From == a && r.To == b || r.From == b && r.To == a {
			return true
		}
	}
	return false
}

func checkAttributes(e Entity) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, says string) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: says})
	}
	keys, names := 0, map[string]bool{}
	for _, a := range e.Attributes {
		at := e.Name + "." + a.Name
		if a.Name == "" || names[a.Name] {
			add("attribute", at, "an attribute needs a name of its own")
		}
		names[a.Name] = true
		if a.Type == "" {
			add("type", at, "it has no type")
		}
		if a.Primary {
			keys++
			if a.Optional {
				add("primary-key", at, "a part of the primary key is never empty")
			}
		}
	}
	if keys == 0 {
		add("primary-key", e.Name, "nothing says what tells one record from another")
	}
	return out
}

func checkRelation(r Relation, known map[string]Entity) []drawing.Broken {
	var out []drawing.Broken
	at := r.From + " -> " + r.To
	add := func(rule, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	from, okFrom := known[r.From]
	to, okTo := known[r.To]
	if !okFrom || !okTo {
		add("loose-end", "one of its ends isn't in the diagram")
		return out
	}
	if r.Says == "" {
		add("label", "the relation has no verb")
	}
	if heads[r.FromMany] == "" || heads[r.ToMany] == "" {
		add("how-many", "each end says how many: %s, %s, %s or %s", One, ZeroOrOne, OneOrMany, ZeroOrMany)
		return out
	}
	if several(r.FromMany) && several(r.ToMany) {
		add("many-to-many", "tables can't hold this: an entity between the two, with a key to each, does")
		return out
	}
	// The key lies on the side of the many; between two ones on either.
	points := func(e Entity, other string, optional Many) (bool, bool) {
		for _, a := range e.Attributes {
			if a.Foreign == other {
				return true, a.Optional == (optional == ZeroOrOne)
			}
		}
		return false, false
	}
	inFrom, fitsFrom := points(from, r.To, r.ToMany)
	inTo, fitsTo := points(to, r.From, r.FromMany)
	switch {
	case several(r.FromMany) && !inFrom, several(r.ToMany) && !inTo, !inFrom && !inTo:
		add("foreign-key", "the entity on the side of the many has no foreign key to the other")
	case several(r.FromMany) && !fitsFrom, several(r.ToMany) && !fitsTo,
		!several(r.FromMany) && !several(r.ToMany) && !fitsFrom && !fitsTo:
		add("foreign-key", "the end says whether there can be none, and the foreign key says otherwise")
	}
	return out
}

// identifying says whether the record on the many side is known only by its
// parent: the foreign key is part of its primary key.
func (d Diagram) identifying(r Relation) bool {
	for _, e := range d.Entities {
		for _, a := range e.Attributes {
			if a.Primary && (e.Name == r.To && a.Foreign == r.From || e.Name == r.From && a.Foreign == r.To) {
				return true
			}
		}
	}
	return false
}

// Title is the diagram's title.
func Title(d Diagram) string { return "Entity-relationship diagram for " + d.System }

// marks are the words before a column's name.
func (a Attribute) marks() string {
	var m []string
	if a.Primary {
		m = append(m, "PK")
	}
	if a.Foreign != "" {
		m = append(m, "FK")
	}
	if a.Unique && !a.Primary {
		m = append(m, "UK")
	}
	return strings.Join(m, ",")
}

// Text is the diagram for who reads text.
func Text(d Diagram, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n", Title(d), version)
	for _, e := range d.Entities {
		fmt.Fprintf(&b, "\n%s\n", e.Name)
		for _, a := range e.Attributes {
			fmt.Fprintf(&b, "- %s: %s", a.Name, a.Type)
			if m := a.marks(); m != "" {
				fmt.Fprintf(&b, ", %s", m)
			}
			if a.Foreign != "" {
				fmt.Fprintf(&b, " to %s", a.Foreign)
			}
			if a.Optional {
				b.WriteString(", may be empty")
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\nRelations\n")
	for _, r := range d.Relations {
		fmt.Fprintf(&b, "- %s %s %s: for one %s %s %s, for one %s %s %s\n",
			r.From, r.Says, r.To, r.From, r.ToMany, r.To, r.To, r.FromMany, r.From)
	}
	return b.String()
}
