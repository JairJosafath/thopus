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

	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// Processes are the actions that lead to each other: one process for each set
// that hangs together. An action that leads nowhere and comes from nowhere is
// no process.
func Processes(g *ontology.Graph) []One[bpmn.Process] {
	r := newReader(g)
	var sets [][]string
	been := map[string]bool{}
	for _, a := range r.kind(action) {
		if been[a.ID] {
			continue
		}
		been[a.ID] = true
		set := []string{a.ID}
		for i := 0; i < len(set); i++ {
			for _, l := range slices.Concat(r.from(set[i], leadsTo), r.to(set[i], leadsTo)) {
				for _, id := range []string{l.From, l.To} {
					if r.item(id).Kind == action && !been[id] {
						been[id] = true
						set = append(set, id)
					}
				}
			}
		}
		if len(set) > 1 {
			sets = append(sets, set)
		}
	}
	out := make([]One[bpmn.Process], len(sets))
	for i, set := range sets {
		p := process{reader: newReader(g), lane: map[string]string{}}
		// In the order in which things happen, so that names and lanes follow it.
		set = p.ordered(set)
		p.of.Name = p.name(whole)
		if len(sets) > 1 && p.of.Name != "" {
			p.of.Name += ": " + p.low(set[0])
		}
		p.build(set)
		out[i] = One[bpmn.Process]{set[0], p.of, p.gaps}
	}
	return out
}

type process struct {
	*reader
	of   bpmn.Process
	lane map[string]string // of an action
}

// ordered puts first what nothing leads to, and then what each leads to.
func (p *process) ordered(set []string) []string {
	out := make([]string, 0, len(set))
	add := func(id string) {
		if slices.Contains(set, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	all := slices.Clone(set)
	slices.Sort(all)
	for _, id := range all {
		if len(p.to(id, leadsTo)) == 0 {
			add(id)
		}
	}
	for i := 0; len(out) < len(set); i++ {
		if i == len(out) {
			// Only circles are left: start at the first name.
			add(all[slices.IndexFunc(all, func(id string) bool { return !slices.Contains(out, id) })])
		}
		for _, l := range p.from(out[i], leadsTo) {
			add(l.To)
		}
	}
	return out
}

func (p *process) build(set []string) {
	for _, id := range set {
		if p.lane[id] = p.doer(id); p.lane[id] == "" && !p.event(id) {
			p.gap("lane", p.name(id), "nobody does it, and no part performs it")
		}
	}
	// An event that nobody does stands with what leads to it, or with what it leads to.
	for range set {
		for _, id := range set {
			for _, l := range p.to(id, leadsTo) {
				if p.lane[id] == "" {
					p.lane[id] = p.lane[l.From]
				}
			}
		}
	}
	for _, id := range slices.Backward(set) {
		for _, l := range p.from(id, leadsTo) {
			if p.lane[id] == "" {
				p.lane[id] = p.lane[l.To]
			}
		}
	}
	for _, id := range set {
		if l := p.lane[id]; l != "" && !slices.Contains(p.of.Lanes, l) {
			p.of.Lanes = append(p.of.Lanes, l)
		}
	}
	for _, id := range set {
		p.step(id)
	}
	for _, id := range set {
		p.after(id)
	}
}

// doer is who does an action: a person or system that isn't outside, or else
// the Unit that performs it.
func (p *process) doer(id string) string {
	for _, l := range p.to(id, does) {
		if !p.outside(l.From) {
			return p.name(l.From)
		}
	}
	for _, l := range p.from(id, performedBy) {
		return p.name(l.To)
	}
	return ""
}

func (p *process) node(id, name string, kind bpmn.Kind, trigger bpmn.Trigger, lane string) {
	p.of.Nodes = append(p.of.Nodes, bpmn.Node{ID: id, Name: name, Kind: kind, Trigger: trigger, Lane: lane})
}

func (p *process) flow(from, to, says string) {
	p.of.Flows = append(p.of.Flows, bpmn.Flow{From: from, To: to, Says: says})
}

// event says whether an action only happens. Nobody here does an event: it happens, or
// somebody outside does it.
func (p *process) event(id string) bool {
	if p.item(id).Text("nature") == "true" {
		return true
	}
	doers := p.to(id, does)
	return len(doers) > 0 && len(p.from(id, performedBy)) == 0 &&
		!slices.ContainsFunc(doers, func(l ontology.Item) bool { return !p.outside(l.From) })
}

// join is the id of the gateway in front of an action, and entry where a flow
// to it goes.
func join(id string) string { return id + " (join)" }

func (p *process) entry(id string) string {
	if len(p.to(id, leadsTo)) > 1 {
		return join(id)
	}
	return id
}

// step makes an action's symbol, with what goes in front of it and what goes to
// and from outside.
func (p *process) step(id string) {
	in, out, lane := p.to(id, leadsTo), p.from(id, leadsTo), p.lane[id]
	kind, trigger := bpmn.ServiceTask, bpmn.Plain
	switch {
	case p.event(id) && len(in) == 0:
		kind = bpmn.Start
	case p.event(id) && len(out) == 0:
		kind = bpmn.End
	case p.event(id):
		kind = bpmn.Catch
		if slices.ContainsFunc(in, func(l ontology.Item) bool { return l.Text("time") != "" }) {
			trigger = bpmn.Timer
		}
	case slices.ContainsFunc(p.to(id, does), func(l ontology.Item) bool { return !p.outside(l.From) }):
		kind = bpmn.UserTask
	}
	for _, l := range p.to(id, does) {
		if (kind == bpmn.Catch || kind == bpmn.Start) && p.outside(l.From) {
			trigger = bpmn.Message
			p.letter(l.From, p.name(l.From), id, id)
		}
	}
	if kind != bpmn.Start && len(in) == 0 {
		start := id + " (start)"
		p.node(start, capital(p.item(id).Text("trigger")), bpmn.Start, bpmn.Plain, lane)
		p.flow(start, id, "")
	}
	if len(in) > 1 {
		p.node(join(id), "", bpmn.Exclusive, bpmn.Plain, lane)
		p.flow(join(id), id, "")
		p.both(id, in)
	}
	p.node(id, p.name(id), kind, trigger, lane)
	if kind == bpmn.UserTask || kind == bpmn.ServiceTask {
		for _, l := range p.from(id, tells) {
			if p.outside(l.To) {
				p.letter(l.To, id, p.name(l.To), id)
			}
		}
	}
}

// letter is a message between an action and somebody outside.
func (p *process) letter(who, from, to, in string) {
	if name := p.name(who); !slices.Contains(p.of.Outside, name) {
		p.of.Outside = append(p.of.Outside, name)
	}
	p.of.Messages = append(p.of.Messages, bpmn.Letter{From: from, To: to, Says: p.detail(in, message)})
}

// both asks what a join waits for, when two ways to it are taken at once.
func (p *process) both(id string, in []ontology.Item) {
	for _, a := range p.kind(action) {
		if p.split(a.ID) != bpmn.Parallel {
			continue
		}
		reach := 0
		for _, l := range p.from(a.ID, leadsTo) {
			if slices.ContainsFunc(in, func(i ontology.Item) bool { return p.leads(l.To, i.From) || l.To == id && i.From == a.ID }) {
				reach++
			}
		}
		if reach > 1 {
			p.gap("gateway", p.name(id), "more than one way from %q leads here at the same time, and nothing says whether it waits for all", p.name(a.ID))
		}
	}
}

func (p *process) leads(from, to string) bool {
	been := []string{from}
	for i := 0; i < len(been); i++ {
		if been[i] == to {
			return true
		}
		for _, l := range p.from(been[i], leadsTo) {
			if !slices.Contains(been, l.To) {
				been = append(been, l.To)
			}
		}
	}
	return false
}

// split is the gateway behind an action, "" when it leads to one other: with
// conditions a choice, without them a wait for the first of some events, or
// else everything at once.
func (p *process) split(id string) bpmn.Kind {
	out := p.from(id, leadsTo)
	switch {
	case len(out) < 2:
		return ""
	case slices.ContainsFunc(out, func(l ontology.Item) bool { return l.Text(when) != "" }):
		return bpmn.Exclusive
	case !slices.ContainsFunc(out, func(l ontology.Item) bool { return !p.event(l.To) }):
		return bpmn.EventBased
	}
	return bpmn.Parallel
}

// after makes the flows out of an action.
func (p *process) after(id string) {
	out := p.from(id, leadsTo)
	if len(out) == 0 && !p.event(id) {
		p.gap("end", p.name(id), "nothing says what it leads to: how does this way end?")
	}
	if len(out) == 1 && out[0].Text(when) != "" {
		p.gap("condition", p.name(id), "it leads to %q when %s, and nothing says what happens when not", p.name(out[0].To), out[0].Text(when))
	}
	from, kind := id, p.split(id)
	if kind != "" {
		from = id + " (split)"
		name := ""
		if kind == bpmn.Exclusive {
			name = p.detail(id, question)
		}
		p.node(from, name, kind, bpmn.Plain, p.lane[id])
		p.flow(id, from, "")
	}
	for _, l := range out {
		says := ""
		if kind == bpmn.Exclusive {
			says = l.Text(when)
		}
		p.flow(from, p.entry(l.To), says)
	}
}
