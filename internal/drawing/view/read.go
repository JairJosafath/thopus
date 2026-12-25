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
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Words that several tables or details have.
const (
	person   = "person"
	nameHead = "Name"
	forHead  = "For"
)

// The words of the ontology that a diagram reads.
const (
	goal   = "goal"
	actor  = "actor"
	action = "action"
	thing  = "thing"
	unit   = "unit"
	note   = "note"
	rule   = "rule"

	does        = "does"
	performedBy = "performed by"
	tells       = "tells"
	uses        = "uses"
	leadsTo     = "leads to"
	changes     = "changes"
	reads       = "reads"
	keptBy      = "kept by"
	relates     = "relates"
	serves      = "serves"

	text  = "text"
	when  = "when"
	units = "units"
)

// The details that a table headed Detail and Says may give.
const (
	called         = "called"
	description    = "description"
	law            = "law"
	controller     = "controller"
	contact        = "contact"
	officer        = "officer"
	representative = "representative"
	joint          = "joint controllers"
	processors     = "processors"
	transfers      = "transfers"
	kindOf         = "type"
	question       = "question"
	message        = "message"
	whose          = "whose data"
	keptFor        = "kept for"
	basis          = "lawful basis"
	technology     = "technology"
	shape          = "shape"
	security       = "security"
)

// the whole is the software as one: it has no file of its own, so notes about
// no Unit in particular say its details.
const whole = ""

// details are the ones that each kind may have. The whole is a note.
var details = map[string][]string{
	note:   {called, description, law, controller, contact, officer, representative, joint, processors, transfers},
	goal:   {called, basis},
	actor:  {called, kindOf},
	action: {called, question, message},
	thing:  {called, whose, keptFor},
	unit:   {called, description, technology, shape, security},
	rule:   {called},
}

// reader collects what one diagram needs, and the gaps on the way.
type reader struct {
	g    *ontology.Graph
	all  []ontology.Item
	gaps []Gap
	been map[string]map[string]string
}

func newReader(g *ontology.Graph) *reader {
	return &reader{g: g, all: g.Ontology().Items, been: map[string]map[string]string{}}
}

func (r *reader) gap(key, at, format string, args ...any) {
	one := Gap{Rule: key, At: at, Says: fmt.Sprintf(format, args...)}
	if !slices.Contains(r.gaps, one) {
		r.gaps = append(r.gaps, one)
	}
}

// kind are the items of one kind, in the order of their files.
func (r *reader) kind(kind string) []ontology.Item {
	var out []ontology.Item
	for _, it := range r.all {
		if it.Kind == kind && it.Class != ontology.Link {
			out = append(out, it)
		}
	}
	return out
}

// from and to are the links of a kind that leave an item, and that reach it.
func (r *reader) from(id, kind string) []ontology.Item {
	return slices.DeleteFunc(r.g.Links(id), func(l ontology.Item) bool { return l.Kind != kind || l.From != id })
}

func (r *reader) to(id, kind string) []ontology.Item {
	return slices.DeleteFunc(r.g.Links(id), func(l ontology.Item) bool { return l.Kind != kind || l.To != id })
}

func (r *reader) item(id string) ontology.Item {
	it, _ := r.g.Get(id)
	return it
}

// texts are what is written about an item: its own text, for a Unit that of
// the notes about it alone, and for the whole that of the notes about none.
func (r *reader) texts(id string) []string {
	it := r.item(id)
	if id != whole && it.Kind != unit {
		return []string{it.Text(text)}
	}
	var out []string
	for _, n := range r.kind(note) {
		of := n.List(units)
		if id == whole && len(of) == 0 || len(of) == 1 && of[0] == id {
			out = append(out, n.Text(text))
		}
	}
	return out
}

// tables are the tables about an item with these headings.
func (r *reader) tables(id string, head ...string) []table {
	var out []table
	for _, s := range r.texts(id) {
		for _, t := range tablesIn(s) {
			if t.is(head...) {
				out = append(out, t)
			}
		}
	}
	return out
}

// detail is one thing that a table says of an item, "" when none does.
func (r *reader) detail(id, name string) string {
	if said, ok := r.been[id]; ok {
		return said[name]
	}
	said := map[string]string{}
	r.been[id] = said
	kind := r.item(id).Kind
	if id == whole {
		kind = note
	}
	for _, t := range r.tables(id, "Detail", "Says") {
		for _, row := range t.rows {
			key := strings.ToLower(row[0])
			switch old, twice := said[key]; {
			case !slices.Contains(details[kind], key):
				r.gap("detail", r.name(id), "%q is no detail of it; use one of: %s", row[0], strings.Join(details[kind], ", "))
			case twice && old != row[1]:
				r.gap("detail", r.name(id), "%q is said twice: %q and %q", key, old, row[1])
			default:
				said[key] = row[1]
			}
		}
	}
	return said[name]
}

// list is a detail that holds more than one, with commas between.
func (r *reader) list(id, name string) []string {
	var out []string
	for one := range strings.SplitSeq(r.detail(id, name), ",") {
		if one = strings.TrimSpace(one); one != "" {
			out = append(out, one)
		}
	}
	return out
}

// name is how a drawing calls an item: what it says it is called, or the name
// of its file as words.
func (r *reader) name(id string) string {
	if id == whole {
		return r.detail(whole, called)
	}
	if said := r.detail(id, called); said != "" {
		return said
	}
	return capital(strings.ReplaceAll(id, "-", " "))
}

// low is a name within a sentence.
func (r *reader) low(id string) string {
	if said := r.detail(id, called); said != "" {
		return said
	}
	return strings.ReplaceAll(id, "-", " ")
}

func capital(s string) string {
	first, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + s[n:]
}

// says is the first paragraph of an item's text, on one line.
func (r *reader) says(id string) string {
	for part := range strings.SplitSeq(r.item(id).Text(text), "\n\n") {
		part = strings.TrimSpace(part)
		if part != "" && part[0] != '|' && part[0] != '#' {
			return strings.Join(strings.Fields(part), " ")
		}
	}
	return ""
}

// outside says whether an actor isn't ours: neither somebody who works with
// the software nor a part of it.
func (r *reader) outside(id string) bool { return r.item(id).Text("origin") == "outside" }

// A table is one of Markdown, with the marks for code taken away.
type table struct {
	head []string
	rows [][]string
}

func (t table) is(head ...string) bool {
	return slices.EqualFunc(t.head, head, strings.EqualFold)
}

// tablesIn finds the tables in a text. Each row has as many cells as the head.
func tablesIn(s string) []table {
	var out []table
	lines := strings.Split(s, "\n")
	for i := 0; i+1 < len(lines); i++ {
		head, line := cells(lines[i]), cells(lines[i+1])
		if len(head) == 0 || len(line) != len(head) ||
			slices.ContainsFunc(line, func(c string) bool { return c == "" || strings.Trim(c, "-:") != "" }) {
			continue
		}
		t := table{head: head}
		for i += 2; i < len(lines); i++ {
			row := cells(lines[i])
			if len(row) == 0 {
				break
			}
			full := make([]string, len(head))
			copy(full, row)
			t.rows = append(t.rows, full)
		}
		out = append(out, t)
	}
	return out
}

func cells(line string) []string {
	line = strings.TrimSpace(line)
	if len(line) < 2 || line[0] != '|' || line[len(line)-1] != '|' {
		return nil
	}
	const bar = "\x00"
	line = strings.ReplaceAll(line[1:len(line)-1], `\|`, bar)
	var out []string
	for c := range strings.SplitSeq(line, "|") {
		c = strings.ReplaceAll(strings.ReplaceAll(c, "`", ""), bar, "|")
		out = append(out, strings.TrimSpace(c))
	}
	return out
}
