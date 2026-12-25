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

// runs are the notes with a table that has these headings: all their tables,
// and the Units they are about.
func (r *reader) runs(head []string) []table {
	var out []table
	about := map[string]bool{}
	for _, n := range r.kind(note) {
		all := tablesIn(n.Text(text))
		if !slices.ContainsFunc(all, func(t table) bool { return t.is(head...) }) {
			continue
		}
		for _, u := range n.List(units) {
			about[u] = true
		}
		out = append(out, all...)
	}
	for _, u := range r.kind(unit) {
		if !about[u.ID] {
			r.gap("symbols", r.name(u.ID), "no note about it has a table headed %s, so nothing says what it runs as", strings.Join(head, ", "))
		}
	}
	return out
}

// ends turns the end of an arrow into what the drawing calls it, and gives the
// actor when it is one.
func (r *reader) end(name string, seen func(name string, person bool)) string {
	if r.item(name).Kind != actor {
		return name
	}
	kind := strings.ToLower(r.detail(name, kindOf))
	if kind != person && kind != "system" {
		r.gap("type", r.name(name), "nothing says whether it is a person or a system")
	}
	seen(r.name(name), kind == person)
	return r.name(name)
}

// Cluster is what the Units run as in Kubernetes.
func Cluster(g *ontology.Graph) (kubernetes.Cluster, []Gap) {
	r := newReader(g)
	out := kubernetes.Cluster{Of: r.name(whole)}
	seen := func(name string, person bool) {
		if one := (kubernetes.Outsider{Name: name, Person: person}); !slices.Contains(out.Outside, one) {
			out.Outside = append(out.Outside, one)
		}
	}
	for _, t := range r.runs(objectsHead) {
		for _, row := range t.rows {
			switch {
			case t.is(objectsHead...):
				out.Objects = append(out.Objects, kubernetes.Object{Kind: row[0], Name: row[1], Namespace: row[2]})
			case t.is(arrowsHead...):
				out.Links = append(out.Links, kubernetes.Link{From: r.end(row[0], seen), To: r.end(row[1], seen), Says: row[2]})
			}
		}
	}
	return out, r.gaps
}

// OnAWS is what the Units run as in AWS.
func OnAWS(g *ontology.Graph) (aws.Architecture, []Gap) {
	r := newReader(g)
	out := aws.Architecture{Of: r.name(whole)}
	seen := func(name string, person bool) {
		if one := (aws.Outsider{Name: name, Person: person}); !slices.Contains(out.Outside, one) {
			out.Outside = append(out.Outside, one)
		}
	}
	for _, t := range r.runs(servicesHead) {
		for _, row := range t.rows {
			switch {
			case t.is(servicesHead...):
				out.Services = append(out.Services, aws.Service{Service: row[0], ID: row[1], Name: row[2], In: row[3]})
			case t.is(groupsHead...):
				out.Groups = append(out.Groups, aws.Group{Place: aws.Place(row[0]), ID: row[1], Name: row[2], In: row[3]})
			case t.is(arrowsHead...):
				out.Links = append(out.Links, aws.Link{From: r.end(row[0], seen), To: r.end(row[1], seen), Says: row[2]})
			}
		}
	}
	return out, r.gaps
}
