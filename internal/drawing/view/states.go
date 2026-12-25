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

	"github.com/JairJosafath/thopus/internal/drawing/dmn"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// States is the life of each thing that has states. It starts in the first
// one, a link with an effect such as "open > asked" brings it on, and a state
// that nothing leads out of is an end.
func States(g *ontology.Graph) []One[uml.Machine] {
	var out []One[uml.Machine]
	for _, it := range newReader(g).kind(thing) {
		states := it.List("states")
		if len(states) == 0 {
			continue
		}
		r := newReader(g)
		m := uml.Machine{Of: r.name(it.ID), States: states, Transitions: []uml.Transition{{From: uml.Start, To: states[0]}}}
		left := map[string]bool{}
		for _, l := range r.to(it.ID, changes) {
			before, after, ok := strings.Cut(l.Text("effect"), ">")
			if !ok {
				continue
			}
			after = strings.TrimSpace(after)
			for from := range strings.SplitSeq(before, ",") {
				if from = strings.TrimSpace(from); from == "" {
					continue
				}
				left[from] = true
				m.Transitions = append(m.Transitions, uml.Transition{From: from, To: after, Trigger: r.name(l.From), Guard: l.Text(when)})
			}
		}
		// In the order of the states, so that the text reads as a life.
		slices.SortStableFunc(m.Transitions, func(a, b uml.Transition) int {
			return slices.Index(states, a.From) - slices.Index(states, b.From)
		})
		for _, s := range states {
			if !left[s] {
				m.Transitions = append(m.Transitions, uml.Transition{From: s, To: uml.End})
			}
		}
		out = append(out, One[uml.Machine]{it.ID, m, r.gaps})
	}
	return out
}

// Decisions are the rules that have a decision table: its first heading is
// the hit policy, then come the inputs, an empty heading, the outputs, and, after
// another empty one, a note. A heading may list its values: Answer (yes, no).
func Decisions(g *ontology.Graph) []One[dmn.Table] {
	var out []One[dmn.Table]
	for _, it := range newReader(g).kind(rule) {
		r := newReader(g)
		for _, t := range tablesIn(it.Text(text)) {
			at := slices.Index(t.head, "")
			if at < 1 || len(t.head[0]) != 1 {
				continue
			}
			end := len(t.head)
			if next := slices.Index(t.head[at+1:], ""); next >= 0 {
				end = at + 1 + next
			}
			d := dmn.Table{Name: r.name(it.ID), Hit: dmn.Hit(t.head[0]), Inputs: clauses(t.head[1:at]), Outputs: clauses(t.head[at+1 : end])}
			for _, row := range t.rows {
				one := dmn.Rule{In: row[1:at], Out: row[at+1 : end]}
				if end+1 < len(row) {
					one.Note = row[end+1]
				}
				d.Rules = append(d.Rules, one)
			}
			out = append(out, One[dmn.Table]{it.ID, d, r.gaps})
			break
		}
	}
	return out
}

func clauses(head []string) []dmn.Clause {
	out := make([]dmn.Clause, len(head))
	for i, h := range head {
		name, values, ok := strings.Cut(strings.TrimSuffix(h, ")"), " (")
		out[i].Name = name
		if !ok {
			continue
		}
		for v := range strings.SplitSeq(values, ",") {
			out[i].Values = append(out[i].Values, strings.TrimSpace(v))
		}
	}
	return out
}
