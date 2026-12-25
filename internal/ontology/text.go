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

// Every answer exists as text, one line for each item, so that an agent never
// needs a picture.

// Name is what an item is called: a box's name, a link as a sentence, a pin's
// text.
func (g *Graph) Name(id string) string {
	it, ok := g.byID[id]
	if !ok {
		return id
	}
	switch it.Class {
	case Link:
		return fmt.Sprintf("%s %s %s", g.Name(it.From), verb(it), g.Name(it.To))
	case Pin:
		return oneLine(it.Text("text"))
	}
	return oneLine(it.Name())
}

func verb(l *Item) string {
	if v := l.Text(verbField); v != "" {
		return oneLine(v)
	}
	return l.Kind
}

func (g *Graph) nameID(id string) string { return fmt.Sprintf("%s (%s)", g.Name(id), id) }

// Line is everything an item says, on one line.
func (g *Graph) Line(id string) string {
	it, ok := g.byID[id]
	if !ok {
		return id
	}
	var b strings.Builder
	shown := []string{standing.Name}
	switch it.Class {
	case Box:
		tags := []string{it.Kind}
		if it.Scope() != "" {
			tags = append(tags, it.Scope())
		}
		fmt.Fprintf(&b, "%s %s [%s]", it.ID, g.Name(id), strings.Join(append(tags, it.Standing()), ", "))
		shown = append(shown, nameField, scopeField)
	case Link:
		fmt.Fprintf(&b, "%s %s %s %s [%s]", it.ID, g.nameID(it.From), verb(it), g.nameID(it.To), it.Standing())
		shown = append(shown, verbField)
	case Pin:
		about := make([]string, len(it.About))
		for i, a := range it.About {
			about[i] = g.nameID(a)
			if g.byID[a].Class == Pin {
				about[i] = g.byID[a].Kind + " " + a
			}
		}
		fmt.Fprintf(&b, "%s %s about %s: %s", it.ID, it.Kind, strings.Join(about, ", "), g.Name(id))
		shown = append(shown, "text")
		if s := it.Text(standing.Name); s != "" {
			fmt.Fprintf(&b, " [%s]", s)
		}
	}
	for _, d := range fieldsOf(it.Class, it.Kind) {
		v := oneLine(it.Text(d.Name))
		if slices.Contains(shown, d.Name) || v == "" || d.Type == flagType && v == "false" {
			continue
		}
		label := d.Name
		if d.Name == whenField {
			label = "only when"
		}
		fmt.Fprintf(&b, "; %s: %s", label, v)
	}
	return b.String()
}

// TraceText is a trace as text, a line for each box.
func (g *Graph) TraceText(steps []Step) string {
	var b strings.Builder
	for _, s := range steps {
		fmt.Fprintf(&b, "%d %s: %s", s.Far, s.How, g.nameID(s.ID))
		if s.Via == "" {
			fmt.Fprintf(&b, ", which %s is about", s.From)
		} else {
			fmt.Fprintf(&b, ", as %s (%s)", g.Name(s.Via), s.Via)
		}
		if len(s.When) > 0 {
			quoted := make([]string, len(s.When))
			for i, w := range s.When {
				quoted[i] = fmt.Sprintf("%q", oneLine(w))
			}
			fmt.Fprintf(&b, "; this way only when %s", strings.Join(quoted, " and "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// GapText is a gap as one line of text.
func (g *Graph) GapText(one Gap) string {
	about := g.nameID(one.About)
	if one.Sort == SortQuestion {
		about = one.About
	}
	s := fmt.Sprintf("%s: %s: %s [%s]", one.Sort, about, oneLine(one.Text), one.Key)
	if one.State == StateOpen {
		return s
	}
	s += " " + string(one.State)
	if one.By != "" {
		s += " by " + one.By + ": " + g.Name(one.By)
	}
	return s
}

// oneLine keeps a text with line breaks in it from looking like two items.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Vocabulary is everything a file may say: the layers, the kinds of link and
// pin, their fields, and the keys of the gaps a pin may close.
func Vocabulary() string {
	var b strings.Builder
	b.WriteString("Boxes, by plane:\n")
	for _, l := range layers {
		fmt.Fprintf(&b, "  %s (%s): %s%s\n", l.ID, l.Name, says(fieldsOf(Box, l.ID)), closable(l.Checks))
	}
	b.WriteString("Links, by kind:\n")
	for _, k := range links {
		ends := make([]string, len(k.Ends))
		for i, e := range k.Ends {
			ends[i] = e[0] + " to " + e[1]
		}
		fmt.Fprintf(&b, "  %s, %s: %s\n", k.Name, strings.Join(ends, " or "), says(fieldsOf(Link, k.Name)))
	}
	b.WriteString("Pins, by kind:\n")
	for _, k := range pins {
		fmt.Fprintf(&b, "  %s: %s%s\n", k.Name, says(fieldsOf(Pin, k.Name)), closable(k.Checks))
	}
	return b.String()
}

func says(defs []fieldDef) string {
	out := make([]string, len(defs))
	for i, d := range defs {
		out[i] = d.Name
		switch {
		case len(d.OneOf) > 0:
			out[i] += " (" + strings.Join(d.OneOf, " | ") + ")"
		case d.Type == listType:
			out[i] += " (list)"
		case d.Type == flagType:
			out[i] += " (true | false)"
		}
		if d.Must {
			out[i] += "*"
		}
	}
	return strings.Join(out, ", ")
}

func closable(checks []checkDef) string {
	var out []string
	for _, c := range checks {
		switch {
		case c.Sort == SortQuestion:
		case c.Reach != nil:
			out = append(out, c.Key+" <state>")
		case c.Cross != nil:
			out = append(out, c.Key+" <id> (closed in the box it writes)")
		default:
			out = append(out, c.Key)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "\n    gaps: " + strings.Join(out, ", ")
}
