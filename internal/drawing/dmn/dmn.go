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

// Package dmn draws the rules of a decision as a DMN decision table, with its
// rules as rows. Its rules and looks, with their source, are in
// docs/notations/decisions.md.
package dmn

import (
	"fmt"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// A Hit is what a table does when more than one rule holds, by its letter.
type Hit string

// The hit policies of DMN.
const (
	Unique      Hit = "U"
	Any         Hit = "A"
	Priority    Hit = "P"
	First       Hit = "F"
	Collect     Hit = "C"
	OutputOrder Hit = "O"
	RuleOrder   Hit = "R"
)

// hits is each policy for who doesn't know the letter.
var hits = map[Hit]string{
	Unique:      "U (unique): exactly one rule holds.",
	Any:         "A (any): more rules may hold, and then they say the same.",
	Priority:    "P (priority): of the rules that hold, the output that is listed first counts.",
	First:       "F (first): the first rule that holds counts.",
	Collect:     "C (collect): all rules that hold count, in no order.",
	OutputOrder: "O (output order): all rules that hold count, in the order of the outputs.",
	RuleOrder:   "R (rule order): all rules that hold count, in the order of the rules.",
}

// A Clause is an input or an output: what it is about, and the values it can
// have, when they are known.
type Clause struct {
	Name   string
	Values []string
}

// A Rule has a test for each input and a value for each output. A test is
// written in S-FEEL: "-" for any value, a value, more values with commas,
// not(...), a comparison as in "< 30", or a range as in "[1..5]".
type Rule struct {
	In, Out []string
	Note    string
}

// A Table is one decision.
type Table struct {
	Name    string // the decision
	Hit     Hit
	Inputs  []Clause
	Outputs []Clause
	Rules   []Rule
}

// Check says which rules of DMN the table breaks.
func Check(t Table) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if t.Name == "" {
		add("name", "", "the table doesn't say which decision it is")
	}
	if _, ok := hits[t.Hit]; !ok {
		add("hit-policy", t.Name, "%q is no hit policy; it is one of U, A, P, F, C, O and R", t.Hit)
	}
	if len(t.Inputs) == 0 || len(t.Outputs) == 0 || len(t.Rules) == 0 {
		add("clauses", t.Name, "a table has an input, an output and a rule")
		return out
	}
	seen := map[string]bool{}
	for _, c := range append(append([]Clause{}, t.Inputs...), t.Outputs...) {
		if c.Name == "" || seen[c.Name] {
			add("clauses", c.Name, "an input or an output has no name, or one that another has")
		}
		seen[c.Name] = true
	}
	whole := true
	for i, r := range t.Rules {
		at := fmt.Sprintf("rule %d", i+1)
		if len(r.In) != len(t.Inputs) || len(r.Out) != len(t.Outputs) {
			add("entries", at, "it has %d tests and %d outcomes for %d inputs and %d outputs", len(r.In), len(r.Out), len(t.Inputs), len(t.Outputs))
			whole = false
			continue
		}
		for k, e := range r.Out {
			if strings.TrimSpace(e) == "" || e == "-" {
				add("entries", at, "it doesn't say what %q becomes", t.Outputs[k].Name)
			} else if v := t.Outputs[k].Values; len(v) > 0 && !has(v, e) {
				add("values", at, "%q is no value that %q can have", e, t.Outputs[k].Name)
			}
		}
		for k, e := range r.In {
			if _, err := parse(e); err != nil {
				add("entries", at, "the test of %q: %v", t.Inputs[k].Name, err)
				whole = false
			}
		}
	}
	if t.Hit == Priority || t.Hit == OutputOrder {
		for _, c := range t.Outputs {
			if len(c.Values) == 0 {
				add("hit-policy", c.Name, "with %s the values of the output are listed, the most important first", t.Hit)
			}
		}
	}
	if whole {
		out = append(out, t.cover()...)
	}
	return out
}

func has(all []string, s string) bool {
	for _, a := range all {
		if a == s {
			return true
		}
	}
	return false
}

// Title is the drawing's title.
func Title(t Table) string { return "Decision table: " + t.Name }

// Text is the table for who reads text.
func Text(t Table, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, in DMN\nDrawn from the ontology at %s.\n\nHit policy %s\n\n", Title(t), version, hits[t.Hit])
	b.WriteString("| " + string(t.Hit))
	for _, c := range t.Inputs {
		b.WriteString(" | in: " + c.Name)
	}
	for _, c := range t.Outputs {
		b.WriteString(" | out: " + c.Name)
	}
	b.WriteString(" | note |\n|" + strings.Repeat(" --- |", len(t.Inputs)+len(t.Outputs)+2) + "\n")
	for i, r := range t.Rules {
		fmt.Fprintf(&b, "| %d | %s | %s | %s |\n", i+1, strings.Join(r.In, " | "), strings.Join(r.Out, " | "), r.Note)
	}
	return b.String()
}
