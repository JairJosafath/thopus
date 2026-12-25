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

	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// Privacy is what is done with personal data, one activity for each goal that
// needs it: the things that its actions read or change, whom they tell, and
// how the Units guard them. A thing says whose data it is, or nobody's.
func Privacy(g *ontology.Graph) (register.Register, []Gap) {
	r := newReader(g)
	out := register.Register{
		Law: r.detail(whole, law), Controller: r.detail(whole, controller), Contact: r.detail(whole, contact), Officer: r.detail(whole, officer),
		Representative: r.detail(whole, representative), Joint: r.list(whole, joint),
	}
	var personal, covered []string
	for _, it := range r.kind(thing) {
		switch strings.ToLower(r.detail(it.ID, whose)) {
		case "":
			if len(r.from(it.ID, keptBy)) > 0 {
				r.gap("30(1)(c)", r.name(it.ID), "it is kept, and nothing says whose data it is, or that it is nobody's")
			}
		case "nobody":
		default:
			personal = append(personal, it.ID)
		}
	}
	for _, to := range r.kind(goal) {
		a := register.Activity{Name: r.name(to.ID), Purpose: r.says(to.ID), Basis: r.detail(to.ID, basis), Transfers: r.detail(whole, transfers)}
		var erased, guarded []string
		add := func(to *[]string, all ...string) {
			for _, s := range all {
				if s != "" && !slices.Contains(*to, s) {
					*to = append(*to, s)
				}
			}
		}
		add(&a.Recipients, r.list(whole, processors)...)
		for _, l := range r.to(to.ID, serves) {
			if l.Text("sign") == "hurts" {
				continue
			}
			var parts []string
			for _, by := range r.from(l.From, performedBy) {
				add(&parts, by.To)
			}
			touched := 0
			for _, use := range slices.Concat(r.from(l.From, reads), r.from(l.From, changes)) {
				if !slices.Contains(personal, use.To) {
					continue
				}
				touched++
				add(&covered, use.To)
				add(&a.Data, r.low(use.To))
				add(&a.People, r.list(use.To, whose)...)
				if keep := r.detail(use.To, keptFor); keep != "" {
					add(&erased, keep)
				} else {
					r.gap("30(1)(f)", r.name(use.To), "nothing says how long it is kept")
				}
				for _, by := range r.from(use.To, keptBy) {
					add(&parts, by.To)
				}
			}
			if touched == 0 {
				continue
			}
			for _, who := range r.from(l.From, tells) {
				if r.outside(who.To) {
					add(&a.Recipients, r.low(who.To))
				}
			}
			for _, u := range parts {
				if s := r.detail(u, security); s != "" {
					for way := range strings.SplitSeq(s, ";") {
						add(&guarded, strings.TrimSpace(way))
					}
				} else {
					r.gap("30(1)(g)", r.name(u), "it works with personal data, and nothing says how that is secured")
				}
			}
		}
		if len(a.Data) == 0 {
			continue
		}
		a.Erased, a.Security = strings.Join(erased, "; "), strings.Join(guarded, "; ")
		out.Activities = append(out.Activities, a)
	}
	for _, id := range personal {
		if !slices.Contains(covered, id) {
			r.gap("30(1)(b)", r.name(id), "it is personal data, and no action that serves a goal uses it")
		}
	}
	return out, r.gaps
}

// The tables that say what a Unit runs as.
var (
	objectsHead  = []string{"Kind", nameHead, "Namespace"}
	servicesHead = []string{"AWS service", "ID", nameHead, "In"}
	groupsHead   = []string{"AWS group", "ID", nameHead, "In"}
	arrowsHead   = []string{"From", "To", forHead}
)

// A place is one of the two sides that Units run on: a cluster, or AWS.
type place struct {
	r      *reader
	tables []described
	// across are the Units that run on the other side only.
	across map[string]bool
}

// described is a table with the Units that its note is about.
type described struct {
	table
	units []string
}

// written are the files that may have a table of what a Unit runs as: the
// notes, and the choices of where one runs.
func (r *reader) written() []ontology.Item {
	out := r.kind(note)
	for _, c := range r.g.Choices() {
		if slices.ContainsFunc(c.Decides, func(d ontology.Decided) bool { return d.What == ontology.DecidesRoute }) {
			out = append(out, r.item(c.ID))
		}
	}
	return out
}

// about are the Units of the files that have a table with these headings.
func (r *reader) about(head []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range r.written() {
		if slices.ContainsFunc(tablesIn(n.Text(text)), func(t table) bool { return t.is(head...) }) {
			for _, u := range n.List(units) {
				out[u] = true
			}
		}
	}
	return out
}

// runs are the notes with a table that has these headings: all their tables.
// A Unit that no note is about is a gap, unless it runs on the other side. When
// a Unit is on both sides, they are two ways to run the whole, and each has to
// have every Unit (#817). A choice of where a Unit runs counts before any table
// does, and one that says otherwise than a table is a gap: the drawing follows
// the choices, or says that it doesn't (#812).
func (r *reader) runs(head, other []string, route string) place {
	p := place{r: r, across: r.about(other)}
	here := r.about(head)
	for u := range here {
		if p.across[u] {
			p.across = nil
			break
		}
	}
	elsewhere := map[string]bool{}
	for _, u := range r.kind(unit) {
		c, ok := r.g.Chosen(ontology.DecidesRoute, u.ID)
		if !ok {
			continue
		}
		if c.Picks == route {
			if !here[u.ID] {
				delete(p.across, u.ID)
			}
			continue
		}
		elsewhere[u.ID] = true
		if here[u.ID] {
			r.gap("route", r.name(u.ID), "%s chose %s for it, and a table headed %s says it runs here", c.ID, c.Picks, strings.Join(head, ", "))
		} else if c.Picks != ontology.RouteDevice && p.across != nil {
			p.across[u.ID] = true
		}
	}
	for _, n := range r.written() {
		all := tablesIn(n.Text(text))
		if !slices.ContainsFunc(all, func(t table) bool { return t.is(head...) }) {
			continue
		}
		for _, t := range all {
			p.tables = append(p.tables, described{t, n.List(units)})
		}
	}
	for _, u := range r.kind(unit) {
		if !here[u.ID] && !p.across[u.ID] && !elsewhere[u.ID] {
			r.gap("symbols", r.name(u.ID), "no note about it has a table headed %s, so nothing says what it runs as", strings.Join(head, ", "))
		}
	}
	return p
}

// An outsider is what an arrow ends at when that isn't in the drawing: an
// actor, or a Unit that runs on the other side.
type outsider struct {
	name         string
	person, ours bool
}

// end turns the end of an arrow into what the drawing calls it, and gives who
// is outside when it is one.
func (p place) end(name string, seen func(outsider)) string {
	r := p.r
	if p.across[name] {
		seen(outsider{name: r.name(name), ours: true})
		return r.name(name)
	}
	if r.item(name).Kind != actor {
		return name
	}
	kind := strings.ToLower(r.detail(name, kindOf))
	if kind != person && kind != "system" {
		r.gap("type", r.name(name), "nothing says whether it is a person or a system")
	}
	seen(outsider{name: r.name(name), person: kind == person})
	return r.name(name)
}

func (r *reader) uses(from, to string) bool {
	return slices.ContainsFunc(r.from(from, uses), func(l ontology.Item) bool { return l.To == to })
}

// A use is one Unit that uses another.
type use struct{ from, to string }

// arrows are the rows of the arrows' tables. One to or from the other side
// needs a use in the ontology, and a use of the other side needs an arrow; one
// that only logs in is no use.
func (p place) arrows(login func(row []string) bool, yield func(row []string)) {
	drawn := map[use]bool{}
	for _, t := range p.tables {
		if !t.is(arrowsHead...) {
			continue
		}
		for _, row := range t.rows {
			yield(row)
			from, to := []string{row[0]}, []string{row[1]}
			switch {
			case login(row) || p.across[row[0]] == p.across[row[1]]:
				continue
			case p.across[row[0]]:
				to = t.units
			default:
				from = t.units
			}
			known := false
			for _, f := range from {
				for _, u := range to {
					drawn[use{f, u}] = true
					known = known || p.r.uses(f, u)
				}
			}
			if !known {
				p.r.gap("relation", row[0]+" -> "+row[1], "the arrow goes between the cluster and AWS, and no Unit uses the other")
			}
		}
	}
	for _, u := range p.crossings() {
		if !drawn[u] {
			p.r.gap("connected", p.r.name(u.from)+" -> "+p.r.name(u.to), "the one uses the other from the other side, and no arrow says how it calls")
		}
	}
}

// crossings are the uses between a Unit here and one on the other side.
func (p place) crossings() []use {
	var out []use
	for _, u := range p.r.kind(unit) {
		for _, l := range p.r.from(u.ID, uses) {
			if p.across[u.ID] != p.across[l.To] {
				out = append(out, use{u.ID, l.To})
			}
		}
	}
	return out
}

// routed reports whether a choice has a Unit run there, and whether one has any
// Unit run anywhere.
func routed(g *ontology.Graph, route string) (there, chosen bool) {
	for _, c := range g.Choices() {
		if slices.ContainsFunc(c.Decides, func(d ontology.Decided) bool { return d.What == ontology.DecidesRoute }) {
			there, chosen = there || c.Picks == route, true
		}
	}
	return there, chosen
}

// Cluster is what the Units run as in Kubernetes.
func Cluster(g *ontology.Graph) (kubernetes.Cluster, []Gap) {
	r := newReader(g)
	out := kubernetes.Cluster{Of: r.name(whole)}
	seen := func(o outsider) {
		if one := (kubernetes.Outsider{Name: o.name, Person: o.person, OnAWS: o.ours}); !slices.Contains(out.Outside, one) {
			out.Outside = append(out.Outside, one)
		}
	}
	p := r.runs(objectsHead, servicesHead, ontology.RouteKubernetes)
	for _, t := range p.tables {
		if t.is(objectsHead...) {
			for _, row := range t.rows {
				out.Objects = append(out.Objects, kubernetes.Object{Kind: row[0], Name: row[1], Namespace: row[2]})
			}
		}
	}
	var called []use
	account := map[string]bool{}
	toAccount := func(row []string) bool { return strings.HasPrefix(row[1], "ServiceAccount/") }
	p.arrows(toAccount, func(row []string) {
		if p.across[row[1]] {
			called = append(called, use{row[0], row[1]})
		}
		if toAccount(row) {
			account[row[0]] = true
		}
		out.Links = append(out.Links, kubernetes.Link{From: p.end(row[0], seen), To: p.end(row[1], seen), Says: row[2]})
	})
	for _, c := range called {
		if !account[c.from] {
			r.gap("login", c.from, "it calls %s on AWS, and no arrow to a ServiceAccount says as whom it logs in", r.name(c.to))
		}
	}
	return out, r.gaps
}

// logins are the services that turn a cluster's token into a role.
var logins = []string{"AWS Identity and Access Management", "AWS Security Token Service"}

// OnAWS is what the Units run as in AWS.
func OnAWS(g *ontology.Graph) (aws.Architecture, []Gap) {
	r := newReader(g)
	out := aws.Architecture{Of: r.name(whole)}
	seen := func(o outsider) {
		if one := (aws.Outsider{Name: o.name, Person: o.person, InCluster: o.ours}); !slices.Contains(out.Outside, one) {
			out.Outside = append(out.Outside, one)
		}
	}
	p := r.runs(servicesHead, objectsHead, ontology.RouteAWS)
	login := map[string]bool{}
	for _, t := range p.tables {
		for _, row := range t.rows {
			switch {
			case t.is(servicesHead...):
				login[row[1]] = slices.Contains(logins, row[0])
				out.Services = append(out.Services, aws.Service{Service: row[0], ID: row[1], Name: row[2], In: row[3]})
			case t.is(groupsHead...):
				out.Groups = append(out.Groups, aws.Group{Place: aws.Place(row[0]), ID: row[1], Name: row[2], In: row[3]})
			}
		}
	}
	logsIn := map[string]bool{}
	toLogin := func(row []string) bool { return login[row[1]] }
	p.arrows(toLogin, func(row []string) {
		if toLogin(row) {
			logsIn[row[0]] = true
		}
		out.Links = append(out.Links, aws.Link{From: p.end(row[0], seen), To: p.end(row[1], seen), Says: row[2]})
	})
	for _, c := range p.crossings() {
		if p.across[c.from] && !logsIn[c.from] {
			r.gap("login", r.name(c.from), "it calls %s from the cluster, and no arrow to %s says how it logs in", r.name(c.to), strings.Join(logins, " or "))
		}
	}
	return out, r.gaps
}
