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

// Package c4 draws a software system in the C4 notation: a system context
// diagram or a container diagram. Its rules and looks, with their source, are
// in docs/notations/c4.md.
package c4

import (
	"fmt"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// A Level is how far the diagram zooms in.
type Level string

// The levels that are drawn. C4 leaves the two below to who needs them.
const (
	Context   Level = "System Context"
	Container Level = "Container"
)

// A Kind is one of C4's abstractions.
type Kind string

// The kinds.
const (
	Person  Kind = "Person"
	System  Kind = "Software System"
	Program Kind = "Container"
)

// A Form is what a container is, for its outline.
type Form string

// The forms.
const (
	App   Form = ""
	Web   Form = "web"
	Store Form = "store"
	Queue Form = "queue"
)

// An Element is a box.
type Element struct {
	ID, Name   string
	Kind       Kind
	Form       Form
	Technology string // of a container: "Python and Django"
	Says       string // what it does, in one sentence
}

// A Relation is an arrow: From does something to or with To.
type Relation struct {
	From, To   string
	Says       string // "Sends the letter to"
	Technology string // between containers: "SQL"
}

// A Diagram is one C4 diagram of one software system.
type Diagram struct {
	System    Element // the system in scope
	Level     Level
	Elements  []Element
	Relations []Relation
}

const longest = 130 // of what an element says, in letters

// Check says which rules of C4 the diagram breaks.
func Check(d Diagram) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if d.System.Name == "" {
		add("scope", "", "the diagram doesn't say which software system it is about")
	}
	if d.Level != Context && d.Level != Container {
		add("level", "", "%q is no level that is drawn here: %q or %q", d.Level, Context, Container)
	}
	known := map[string]Element{}
	inside := 0
	all := d.Elements
	if d.Level == Context {
		all = append([]Element{d.System}, all...)
		inside++
	}
	for _, e := range all {
		if _, twice := known[e.ID]; twice || e.ID == "" || e.Name == "" {
			add("name", e.ID, "an element needs a name and an id of its own")
		}
		known[e.ID] = e
		out = append(out, checkElement(d.Level, e)...)
		if e.Kind == Program {
			inside++
		}
	}
	if inside == 0 {
		add("scope", d.System.Name, "a container diagram shows the containers in the system, and there are none")
	}
	out = append(out, checkRelations(d, known)...)
	return out
}

func checkElement(level Level, e Element) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: e.Name, Says: fmt.Sprintf(format, args...)})
	}
	switch e.Kind {
	case Person, System:
		if e.Form != App {
			add("symbols", "only a container is drawn as a %s", e.Form)
		}
	case Program:
		if level == Context {
			add("level", "a system context diagram shows people and software systems, no containers")
		}
		if e.Technology == "" {
			add("technology", "a container says what it is made with")
		}
	default:
		add("type", "%q is no type of C4", e.Kind)
	}
	if e.Says == "" {
		add("description", "it doesn't say what it does")
	}
	if len([]rune(e.Says)) > longest {
		add("description", "what it does takes %d letters; %d is the most that is read at a glance", len([]rune(e.Says)), longest)
	}
	return out
}

func checkRelations(d Diagram, known map[string]Element) []drawing.Broken {
	var out []drawing.Broken
	core := map[string]bool{}
	for id, e := range known {
		core[id] = e.Kind == Program || d.Level == Context && id == d.System.ID
	}
	linked := map[string]bool{}
	pairs := map[[2]string]bool{}
	for _, r := range d.Relations {
		at := r.From + " -> " + r.To
		add := func(rule, format string, args ...any) {
			out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
		}
		from, okFrom := known[r.From]
		to, okTo := known[r.To]
		if !okFrom || !okTo {
			add("loose-end", "one of its ends isn't in the diagram")
			continue
		}
		at = from.Name + " -> " + to.Name
		if r.From == r.To {
			add("relation", "an element has no arrow to itself")
		}
		if pairs[[2]string{r.From, r.To}] {
			add("relation", "two arrows go the same way between the same two; one arrow says it all")
		}
		pairs[[2]string{r.From, r.To}] = true
		if len(strings.Fields(r.Says)) < 2 {
			add("label", "%q doesn't say what the arrow is for; a single word such as \"uses\" is too little", r.Says)
		}
		if from.Kind == Program && to.Kind == Program && r.Technology == "" {
			add("protocol", "an arrow between containers says how they talk")
		}
		if !core[r.From] && !core[r.To] {
			add("scope", "neither end is in the system this diagram is about")
		}
		linked[r.From], linked[r.To] = true, true
	}
	for _, e := range append([]Element{d.System}, d.Elements...) {
		if _, shown := known[e.ID]; shown && !linked[e.ID] && e.Name != "" {
			out = append(out, drawing.Broken{Rule: "connected", At: e.Name, Says: "nothing goes to it or comes from it, so it says nothing about the system"})
		}
	}
	return out
}

// Text is the diagram for who reads text.
func Text(d Diagram, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n\nElements\n", Title(d), version)
	names := map[string]string{d.System.ID: d.System.Name}
	all := d.Elements
	if d.Level == Context {
		all = append([]Element{d.System}, all...)
	}
	for _, e := range all {
		names[e.ID] = e.Name
		fmt.Fprintf(&b, "- %s %s: %s\n", e.Name, kindText(e), e.Says)
	}
	b.WriteString("\nRelations\n")
	for _, r := range d.Relations {
		fmt.Fprintf(&b, "- %s -> %s: %s", names[r.From], names[r.To], r.Says)
		if r.Technology != "" {
			fmt.Fprintf(&b, " [%s]", r.Technology)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Title is the diagram's title: its type and its scope.
func Title(d Diagram) string { return fmt.Sprintf("%s diagram for %s", d.Level, d.System.Name) }

func kindText(e Element) string {
	if e.Technology != "" {
		return fmt.Sprintf("[%s: %s]", e.Kind, e.Technology)
	}
	return fmt.Sprintf("[%s]", e.Kind)
}
