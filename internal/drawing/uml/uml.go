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

// Package uml draws the life of one thing as a UML state machine diagram. Its
// rules and looks, with their source, are in docs/notations/states.md.
package uml

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// Where a life begins and ends: the names of the two that are no states.
const (
	Start = "(start)"
	End   = "(end)"
)

// A Transition is one arrow.
type Transition struct {
	From, To string
	Trigger  string // what happens
	Guard    string // only when this holds, without the brackets
	Effect   string // what is done on the way
}

// Label is the arrow's text as UML writes it: trigger [guard] / effect.
func (t Transition) Label() string {
	s := t.Trigger
	if t.Guard != "" {
		s += " [" + t.Guard + "]"
	}
	if t.Effect != "" {
		s += " / " + t.Effect
	}
	return strings.TrimSpace(s)
}

// A Machine is the states of one thing.
type Machine struct {
	Of          string // the thing: "Case"
	States      []string
	Transitions []Transition
}

// Check says which rules of the notation the machine breaks.
func Check(m Machine) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if m.Of == "" {
		add("name", "", "the diagram doesn't say whose states these are")
	}
	for i, s := range m.States {
		if s == "" || s == Start || s == End || slices.Contains(m.States[:i], s) {
			add("state", s, "a state needs a name of its own")
		}
	}
	starts := 0
	for i, t := range m.Transitions {
		if t.From == Start {
			starts++
		}
		out = append(out, m.checkOne(t, m.Transitions[:i])...)
	}
	if starts != 1 {
		add("start", m.Of, "one arrow leaves the start, and here %d do", starts)
	}
	forward, back := m.reach(Start, false), m.reach(End, true)
	for _, s := range m.States {
		if !forward[s] {
			add("reachable", s, "nothing brings %s to this state", m.Of)
		}
		if !back[s] {
			add("end", s, "from this state no way leads to the end")
		}
	}
	return out
}

func (m Machine) checkOne(t Transition, earlier []Transition) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: t.From + " -> " + t.To, Says: fmt.Sprintf(format, args...)})
	}
	if t.From != Start && !slices.Contains(m.States, t.From) || t.To != End && !slices.Contains(m.States, t.To) {
		add("loose-end", "one of its ends is no state of this diagram")
	}
	if strings.ContainsAny(t.Guard, "[]") || strings.ContainsAny(t.Trigger, "[]/") {
		add("label", "the parts of a label are given without brackets or a stroke")
	}
	switch {
	case t.From == Start && t.Guard != "":
		add("start", "the arrow from the start has no condition")
	case t.From != Start && t.To != End && t.Trigger == "":
		add("trigger", "nothing says what brings it from one state to the other")
	}
	for _, o := range earlier {
		if o.From == t.From && o.Trigger == t.Trigger && (o.Guard == t.Guard || o.Guard == "" || t.Guard == "") {
			add("guard", "%q also leads to %s, and no condition on each says which", t.Trigger, o.To)
		}
	}
	return out
}

func (m Machine) reach(from string, back bool) map[string]bool {
	seen := map[string]bool{from: true}
	for grew := true; grew; {
		grew = false
		for _, t := range m.Transitions {
			a, b := t.From, t.To
			if back {
				a, b = b, a
			}
			if seen[a] && !seen[b] {
				seen[b], grew = true, true
			}
		}
	}
	return seen
}

// Title is the diagram's title.
func Title(m Machine) string { return "State machine diagram for " + m.Of }

// Text is the diagram for who reads text.
func Text(m Machine, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n\nStates: %s\n\nTransitions\n", Title(m), version, strings.Join(m.States, ", "))
	for _, t := range m.Transitions {
		fmt.Fprintf(&b, "- %s -> %s", t.From, t.To)
		if l := t.Label(); l != "" {
			fmt.Fprintf(&b, ": %s", l)
		}
		b.WriteString("\n")
	}
	return b.String()
}
