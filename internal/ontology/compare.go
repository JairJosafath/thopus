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
	// What it is: a box, link, pin or sighting.
	What string
	// ID is the item's, "" for a sighting.
	ID   string
	Name string
	// Edits are the fields that changed.
	Edits []Edit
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
	return b.String()
}

// Compare lists what is different from an older version, by id: a box with a
// new name is the same box, changed.
func (g *Graph) Compare(older *Graph) []Change {
	var out []Change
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
		out = append(out, c)
	}
	for _, was := range older.o.Items {
		if _, ok := g.byID[was.ID]; !ok {
			out = append(out, Change{How: Removed, What: string(was.Class), ID: was.ID, Name: older.Name(was.ID)})
		}
	}
	return append(out, compareSeen(older.o.Seen, g.o.Seen)...)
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

// String is the sighting without what it is about.
func (f Sighting) String() string {
	parts := []string{fmt.Sprintf("%s in %s at %s", f.Seen, f.Where, f.At)}
	for _, more := range []string{f.Say, f.Value, f.Because} {
		if more != "" {
			parts = append(parts, oneLine(more))
		}
	}
	return strings.Join(parts, ", ")
}

func (f Sighting) says() string {
	return cmp.Or(f.About, strings.Join(f.Near, ", ")) + ": " + f.String()
}

func compareSeen(before, after []Sighting) []Change {
	var out []Change
	count := map[string]int{}
	for _, f := range before {
		count[f.says()]++
	}
	for _, f := range after {
		if count[f.says()]--; count[f.says()] < 0 {
			out = append(out, Change{How: Added, What: "sighting of", Name: f.says()})
		}
	}
	for _, f := range before {
		if count[f.says()] > 0 {
			count[f.says()]--
			out = append(out, Change{How: Removed, What: "sighting of", Name: f.says()})
		}
	}
	return out
}
