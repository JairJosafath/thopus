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
		return oneLine(it.Text(textField))
	}
	return oneLine(it.Name())
}

func verb(l *Item) string {
	if v := l.Text(verbField); v != "" {
		return oneLine(v)
	}
	return l.Kind
}

func (g *Graph) nameID(id string) string {
	name := g.Name(id)
	if name == id {
		return id
	}
	return fmt.Sprintf("%s (%s)", name, id)
}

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
		b.WriteString(it.ID)
		if name := g.Name(id); name != it.ID {
			b.WriteString(" " + name)
		}
		// Nobody assumes a Unit, and a note doesn't say.
		if !isUnit(it) && it.Kind != note {
			tags = append(tags, it.Standing())
		}
		fmt.Fprintf(&b, " [%s]", strings.Join(tags, ", "))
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
		fmt.Fprintf(&b, "%s %s", it.ID, it.Kind)
		if len(about) > 0 {
			b.WriteString(" about " + strings.Join(about, ", "))
		}
		b.WriteString(": " + g.Name(id))
		shown = append(shown, textField)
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

// Vocabulary is everything a file may say: what core may be, the links each
// starts and which way a change travels over them, the keys, and the gaps a
// question may name.
func Vocabulary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Every typed file may say: %s\n", says(fileFields))
	fmt.Fprintf(&b, "Every link, as {to: NAME, as: WORD}, may say: %s\n", says(linkFields))
	b.WriteString("Files on a layer, by core:\n")
	for _, l := range layers {
		if l.Given {
			fmt.Fprintf(&b, "  %s (%s): no file; the caller names them%s\n", l.ID, l.Name, closable(l.Checks))
			continue
		}
		fmt.Fprintf(&b, "  %s (%s): %s\n    links: %s%s\n", l.ID, l.Name, says(l.Fields), strings.Join(starts(l.ID), ", "), closable(l.Checks))
	}
	b.WriteString("Files about others, by core:\n")
	for _, k := range pins {
		fmt.Fprintf(&b, "  %s: about (list), %s%s\n", k.Name, says(k.Fields), closable(k.Checks))
	}
	b.WriteString("Links, by word:\n")
	for _, k := range links {
		ends := make([]string, len(k.Ends))
		for i, e := range k.Ends {
			ends[i] = e[0] + " to " + e[1]
		}
		fmt.Fprintf(&b, "  %s, %s", k.Name, strings.Join(ends, " or "))
		if len(k.Fields) > 0 {
			b.WriteString(": " + says(k.Fields))
		}
		fmt.Fprintf(&b, "\n    %s\n", k.travels())
	}
	return b.String()
}

// travels says which way a change goes over a link. It is a sentence because
// two agents read one line of a table in opposite ways (#803).
func (k linkDef) travels() string {
	from, to := "A", "B"
	switch k.Hits {
	case hitsFrom:
		from, to = to, from
	case "":
		return fmt.Sprintf("A %s B: %s names the end that may break when the other changes.", k.Name, affectsField)
	}
	s := fmt.Sprintf("A %s B: when %s changes, %s may break", k.Name, from, to)
	if k.Again != 0 {
		s += fmt.Sprintf("; when %s changes, look at %s again", to, from)
	}
	return s + "."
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
			out = append(out, c.Key+" <unit> (of the thing it changes)")
		case c.Leak != nil:
			out = append(out, c.Key+" <action> (of the link that hides it)")
		case c.Silent != "":
			out = append(out, c.Key+" (of the link)")
		case c.Answered != "":
			// Only looking at it again closes it.
		default:
			out = append(out, c.Key)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "\n    gaps: " + strings.Join(out, ", ")
}
