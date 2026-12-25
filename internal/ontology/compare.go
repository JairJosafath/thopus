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
	"reflect"
	"slices"
	"strings"
)

// The ways a thing may differ between two versions.
const (
	Added   = "added"
	Removed = "removed"
	Changed = "changed"
)

// A Change is one difference between two versions.
type Change struct {
	// How is Added, Removed or Changed.
	How string
	// What it is: a box, link, pin, scope, fact, or the title or idea.
	What string
	// ID is the item's or the scope's, "" for the rest.
	ID   string
	Name string
	// Edits are the fields that changed.
	Edits []Edit
	// Note warns about something the fields alone don't show.
	Note string
}

// An Edit is one field before and after, "" when it isn't there.
type Edit struct{ Field, Before, After string }

func (c Change) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", c.How, c.What)
	if c.ID != "" {
		b.WriteString(" " + c.ID)
	}
	if c.Name != "" {
		b.WriteString(" " + c.Name)
	}
	for i, e := range c.Edits {
		sep := ";"
		if i == 0 {
			sep = ":"
		}
		fmt.Fprintf(&b, "%s %s %q > %q", sep, e.Field, e.Before, e.After)
	}
	if c.Note != "" {
		b.WriteString(" (" + c.Note + ")")
	}
	return b.String()
}

// Compare lists what is different from an older version, by id: a box with a
// new name is the same box, changed.
func (g *Graph) Compare(older *Graph) []Change {
	var out []Change
	for _, t := range []struct{ what, before, after string }{
		{"title", older.o.Title, g.o.Title}, {"idea", older.o.Idea, g.o.Idea},
	} {
		if t.before != t.after {
			out = append(out, Change{How: Changed, What: t.what, Edits: []Edit{{"text", t.before, t.after}}})
		}
	}
	out = append(out, compareScopes(older.o.Scopes, g.o.Scopes)...)
	for i := range g.o.Items {
		now := &g.o.Items[i]
		c := Change{What: string(now.Class), ID: now.ID, Name: g.Name(now.ID)}
		was, ok := older.byID[now.ID]
		if !ok {
			c.How = Added
			out = append(out, c)
			continue
		}
		if c.Edits = edits(was, now); len(c.Edits) == 0 {
			continue
		}
		c.How = Changed
		if rewired(was, now) && g.stillSeen(older, now.ID) {
			c.Note = "what was seen of it was seen of the old one"
		}
		out = append(out, c)
	}
	for _, was := range older.o.Items {
		if _, ok := g.byID[was.ID]; !ok {
			out = append(out, Change{How: Removed, What: string(was.Class), ID: was.ID, Name: older.Name(was.ID)})
		}
	}
	return append(out, compareFacts(older.o.Facts, g.o.Facts)...)
}

func compareScopes(before, after []Scope) []Change {
	var out []Change
	find := func(in []Scope, id string) int { return slices.IndexFunc(in, func(s Scope) bool { return s.ID == id }) }
	for _, s := range after {
		if i := find(before, s.ID); i < 0 {
			out = append(out, Change{How: Added, What: scopeField, ID: s.ID, Name: s.Name})
		} else if before[i].Name != s.Name {
			out = append(out, Change{How: Changed, What: scopeField, ID: s.ID, Name: s.Name, Edits: []Edit{{nameField, before[i].Name, s.Name}}})
		}
	}
	for _, s := range before {
		if find(after, s.ID) < 0 {
			out = append(out, Change{How: Removed, What: scopeField, ID: s.ID, Name: s.Name})
		}
	}
	return out
}

func edits(was, now *Item) []Edit {
	var out []Edit
	add := func(field, before, after string) {
		if before != after {
			out = append(out, Edit{field, before, after})
		}
	}
	add("class", string(was.Class), string(now.Class))
	add("kind", was.Kind, now.Kind)
	add("from", was.From, now.From)
	add("to", was.To, now.To)
	add("about", strings.Join(was.About, ", "), strings.Join(now.About, ", "))
	names := append(sortedKeys(was.Fields), sortedKeys(now.Fields)...)
	slices.Sort(names)
	for _, f := range slices.Compact(names) {
		if !reflect.DeepEqual(was.Fields[f], now.Fields[f]) {
			out = append(out, Edit{f, was.Text(f), now.Text(f)})
		}
	}
	return out
}

// rewired tells a link that now says something else from one that says more.
func rewired(was, now *Item) bool {
	return was.Class != now.Class || was.Kind != now.Kind || was.From != now.From || was.To != now.To
}

func (g *Graph) stillSeen(older *Graph, id string) bool {
	return slices.ContainsFunc(g.o.Facts, func(f Fact) bool {
		return f.About == id && slices.ContainsFunc(older.o.Facts, func(o Fact) bool { return f.says() == o.says() })
	})
}

// String is the fact without what it is about.
func (f Fact) String() string {
	parts := []string{fmt.Sprintf("%s in %s at %s", f.Seen, f.Where, f.At)}
	for _, more := range []string{f.Value, f.Because} {
		if more != "" {
			parts = append(parts, oneLine(more))
		}
	}
	return strings.Join(parts, ", ")
}

func (f Fact) says() string { return f.About + ": " + f.String() }

func compareFacts(before, after []Fact) []Change {
	var out []Change
	count := map[string]int{}
	for _, f := range before {
		count[f.says()]++
	}
	for _, f := range after {
		if count[f.says()]--; count[f.says()] < 0 {
			out = append(out, Change{How: Added, What: "fact about", Name: f.says()})
		}
	}
	for _, f := range before {
		if count[f.says()] > 0 {
			count[f.says()]--
			out = append(out, Change{How: Removed, What: "fact about", Name: f.says()})
		}
	}
	return out
}
