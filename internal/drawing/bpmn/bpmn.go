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

// Package bpmn draws a process as a BPMN 2.0 collaboration diagram: one pool
// with a lane for who does each step, and closed pools for who is outside. Its
// rules and looks, with their source, are in docs/notations/bpmn.md.
package bpmn

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// A Kind is one of BPMN's symbols.
type Kind string

// The symbols that are drawn here.
const (
	Start       Kind = "start event"
	Catch       Kind = "intermediate event"
	End         Kind = "end event"
	Task        Kind = "task"
	UserTask    Kind = "user task"
	ServiceTask Kind = "service task"
	Exclusive   Kind = "exclusive gateway"
	Parallel    Kind = "parallel gateway"
	EventBased  Kind = "event-based gateway"
)

// A Trigger is what an event waits for.
type Trigger string

// The triggers.
const (
	Plain   Trigger = ""
	Message Trigger = "message"
	Timer   Trigger = "timer"
)

// A Node is an event, a task or a gateway.
type Node struct {
	ID, Name string
	Kind     Kind
	Trigger  Trigger
	Lane     string
}

// A Flow is the order of two nodes. Says is the condition on a way out of an
// exclusive gateway.
type Flow struct {
	From, To, Says string
	Default        bool
}

// A Letter is a message flow between the process and who is outside.
type Letter struct {
	From, To, Says string
}

// A Process is one pool, with who it talks to.
type Process struct {
	Name     string
	Lanes    []string
	Nodes    []Node
	Flows    []Flow
	Outside  []string // each a closed pool
	Messages []Letter
}

func isEvent(k Kind) bool   { return k == Start || k == Catch || k == End }
func isGateway(k Kind) bool { return k == Exclusive || k == Parallel || k == EventBased }
func isTask(k Kind) bool    { return k == Task || k == UserTask || k == ServiceTask }

type checker struct {
	p     Process
	nodes map[string]Node
	in    map[string][]Flow
	out   map[string][]Flow
	found []drawing.Broken
}

func (c *checker) add(rule, at, format string, args ...any) {
	c.found = append(c.found, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
}

// Check says which rules of BPMN the process breaks.
func Check(p Process) []drawing.Broken {
	c := &checker{p: p, nodes: map[string]Node{}, in: map[string][]Flow{}, out: map[string][]Flow{}}
	c.pools()
	c.symbols()
	c.flows()
	for _, n := range p.Nodes {
		c.connected(n)
		if isGateway(n.Kind) {
			c.gateway(n)
		}
	}
	c.messages()
	c.ways()
	return c.found
}

func (c *checker) pools() {
	if c.p.Name == "" {
		c.add(poolKind, "", "the pool has no name")
	}
	for i, l := range c.p.Lanes {
		if l == "" || slices.Contains(c.p.Lanes[:i], l) {
			c.add("lane", l, "a lane needs a name of its own")
		}
		if !slices.ContainsFunc(c.p.Nodes, func(n Node) bool { return n.Lane == l }) {
			c.add("lane", l, "nothing happens in this lane")
		}
	}
	if len(c.p.Lanes) == 0 {
		c.add("lane", c.p.Name, "no lane says who does the steps")
	}
}

func (c *checker) symbols() {
	count := map[Kind]int{}
	for _, n := range c.p.Nodes {
		if _, twice := c.nodes[n.ID]; twice || n.ID == "" {
			c.add(nameKind, n.ID, "two symbols have this id, or it is empty")
		}
		c.nodes[n.ID] = n
		count[n.Kind]++
		if !isEvent(n.Kind) && !isGateway(n.Kind) && !isTask(n.Kind) {
			c.add("symbols", n.ID, "%q is no symbol that is drawn here", n.Kind)
		}
		if n.Name == "" && !isGateway(n.Kind) {
			c.add(nameKind, n.ID, "%s says what happens", drawing.An(string(n.Kind)))
		}
		if !slices.Contains(c.p.Lanes, n.Lane) {
			c.add("lane", n.ID, "nobody does it: it is in no lane")
		}
		if n.Trigger != Plain && !isEvent(n.Kind) || n.Trigger == Timer && n.Kind == End {
			c.add("symbols", n.ID, "%s has no %s", drawing.An(string(n.Kind)), n.Trigger)
		}
		if n.Kind == Catch && n.Trigger == Plain {
			c.add("symbols", n.ID, "an intermediate event says what it waits for")
		}
	}
	if count[Start] == 0 {
		c.add("start", c.p.Name, "the process has no start event")
	}
	if count[End] == 0 {
		c.add("end", c.p.Name, "the process has no end event")
	}
}

func (c *checker) flows() {
	for _, f := range c.p.Flows {
		at := f.From + " -> " + f.To
		from, okFrom := c.nodes[f.From]
		_, okTo := c.nodes[f.To]
		if !okFrom || !okTo {
			c.add("sequence-flow", at, "a sequence flow stays in its pool, and one of its ends isn't in it")
			continue
		}
		c.out[f.From] = append(c.out[f.From], f)
		c.in[f.To] = append(c.in[f.To], f)
		if (f.Says != "" || f.Default) && from.Kind != Exclusive {
			c.add("condition", at, "only a way out of an exclusive gateway has a condition")
		}
		if f.Default && f.Says == "" {
			c.add("condition", at, "the default way says when it is taken too, for who doesn't know the stroke")
		}
	}
}

func (c *checker) connected(n Node) {
	in, out := len(c.in[n.ID]), len(c.out[n.ID])
	switch {
	case n.Kind == Start && in > 0:
		c.add("start", n.Name, "nothing goes into a start event")
	case n.Kind == End && out > 0:
		c.add("end", n.Name, "nothing goes out of an end event")
	}
	if n.Kind != Start && in == 0 {
		c.add("connected", n.ID, "nothing leads to it")
	}
	if n.Kind != End && out == 0 {
		c.add("connected", n.ID, "nothing follows it, and it is no end event")
	}
	if !isGateway(n.Kind) && out > 1 {
		c.add("gateway", n.ID, "%d ways go out; a gateway says whether one is taken or all", out)
	}
}

func (c *checker) gateway(n Node) {
	in, out := len(c.in[n.ID]), len(c.out[n.ID])
	if in < 2 && out < 2 {
		c.add("gateway", n.ID, "it neither splits nor joins")
	}
	if in > 1 && out > 1 {
		c.add("gateway", n.ID, "it joins and splits at once; two gateways say it more clearly")
	}
	if out < 2 {
		return
	}
	defaults := 0
	seen := map[string]bool{}
	for _, f := range c.out[n.ID] {
		at := n.ID + " -> " + f.To
		if f.Default {
			defaults++
		}
		if n.Kind == Exclusive && f.Says == "" {
			c.add("condition", at, "a way out of an exclusive gateway says when it is taken")
		}
		if f.Says != "" && seen[f.Says] {
			c.add("condition", at, "two ways out have the same condition")
		}
		seen[f.Says] = true
		if to := c.nodes[f.To]; n.Kind == EventBased && to.Kind != Catch {
			c.add("gateway", at, "after an event-based gateway comes an event to wait for")
		}
	}
	if defaults > 1 {
		c.add("condition", n.ID, "it has %d default ways", defaults)
	}
	if n.Kind == Exclusive && n.Name == "" {
		c.add(nameKind, n.ID, "the gateway doesn't say what is decided")
	}
}

func (c *checker) messages() {
	for _, m := range c.p.Messages {
		at := m.From + " -> " + m.To
		fromOut, toOut := slices.Contains(c.p.Outside, m.From), slices.Contains(c.p.Outside, m.To)
		from, okFrom := c.nodes[m.From]
		to, okTo := c.nodes[m.To]
		switch {
		case fromOut == toOut || !fromOut && !okFrom || !toOut && !okTo:
			c.add("message-flow", at, "a message flow connects two pools")
		case !fromOut && (isGateway(from.Kind) || from.Kind == Start || from.Kind == Catch):
			c.add("message-flow", at, "%s sends nothing", drawing.An(string(from.Kind)))
		case !toOut && (isGateway(to.Kind) || to.Kind == End || isEvent(to.Kind) && to.Trigger != Message):
			c.add("message-flow", at, "it doesn't wait for a message")
		}
		if m.Says == "" {
			c.add("label", at, "the message has no name")
		}
	}
	for _, o := range c.p.Outside {
		if !slices.ContainsFunc(c.p.Messages, func(m Letter) bool { return m.From == o || m.To == o }) {
			c.add("connected", o, "no message goes to it or comes from it")
		}
	}
	for _, n := range c.p.Nodes {
		if isEvent(n.Kind) && n.Kind != End && n.Trigger == Message && !slices.ContainsFunc(c.p.Messages, func(m Letter) bool { return m.To == n.ID }) {
			c.add("message-flow", n.Name, "it waits for a message that nobody sends")
		}
	}
}

// ways asks that each node lies on a way from a start to an end.
func (c *checker) ways() {
	reach := func(kind Kind, next map[string][]Flow, end func(Flow) string) map[string]bool {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(id string) {
			if seen[id] {
				return
			}
			seen[id] = true
			for _, f := range next[id] {
				visit(end(f))
			}
		}
		for _, n := range c.p.Nodes {
			if n.Kind == kind {
				visit(n.ID)
			}
		}
		return seen
	}
	forward := reach(Start, c.out, func(f Flow) string { return f.To })
	back := reach(End, c.in, func(f Flow) string { return f.From })
	for _, n := range c.p.Nodes {
		if !forward[n.ID] && len(c.in[n.ID]) > 0 {
			c.add("connected", n.ID, "no way leads to it from a start event")
		}
		if !back[n.ID] && len(c.out[n.ID]) > 0 {
			c.add("connected", n.ID, "no way leads from it to an end event")
		}
	}
}

// Title is the diagram's title.
func Title(p Process) string { return "Process of " + p.Name }

// Text is the process for who reads text.
func Text(p Process, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, in BPMN 2.0\nDrawn from the ontology at %s.\n", Title(p), version)
	names := map[string]string{}
	for _, n := range p.Nodes {
		names[n.ID] = n.label()
	}
	for _, o := range p.Outside {
		names[o] = o
	}
	for _, l := range p.Lanes {
		fmt.Fprintf(&b, "\nLane %s\n", l)
		for _, n := range p.Nodes {
			if n.Lane != l {
				continue
			}
			fmt.Fprintf(&b, "- %s: %s\n", n.kindText(), n.label())
			for _, f := range p.Flows {
				if f.From != n.ID {
					continue
				}
				when := ""
				if f.Says != "" {
					when = fmt.Sprintf("if %q, ", f.Says)
				}
				fmt.Fprintf(&b, "  - %sthen %s\n", when, names[f.To])
			}
		}
	}
	b.WriteString("\nMessages\n")
	for _, m := range p.Messages {
		fmt.Fprintf(&b, "- %s -> %s: %s\n", names[m.From], names[m.To], m.Says)
	}
	return b.String()
}

func (n Node) kindText() string {
	if n.Trigger != Plain {
		return string(n.Trigger) + " " + string(n.Kind)
	}
	return string(n.Kind)
}

func (n Node) label() string {
	if n.Name == "" {
		return n.ID
	}
	return n.Name
}
