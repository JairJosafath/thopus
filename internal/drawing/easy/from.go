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

package easy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/dmn"
	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
)

// Software is the easy view of a C4 diagram.
func Software(d c4.Diagram) View {
	v := View{Title: "What " + d.System.Name + " is made of"}
	elements := d.Elements
	if d.Level == c4.Context {
		v.Title = "Who works with " + d.System.Name
		elements = append([]c4.Element{d.System}, elements...)
	}
	for _, e := range elements {
		b := Box{ID: e.ID, Name: e.Name, Says: e.Says}
		switch {
		case e.Kind == c4.Person:
			b.What, b.Is = Person, "a person"
		case e.ID == d.System.ID && e.Kind == c4.System:
			b.What, b.Is = Part, "what we make"
		case e.Kind == c4.System:
			b.What, b.Is = Other, "somebody else's"
		case e.Form == c4.Store:
			b.What, b.Is = Thing, "where things are kept"
		case e.Form == c4.Queue:
			b.What, b.Is = Thing, "where things wait"
		default:
			b.What, b.Is = Part, "a part of it"
		}
		v.Boxes = append(v.Boxes, b)
	}
	for _, r := range d.Relations {
		v.Arrows = append(v.Arrows, Arrow{From: r.From, To: r.To, Says: small(r.Says)})
	}
	return v
}

// many says how many in plain words.
var many = map[erd.Many]string{
	erd.One: "one", erd.ZeroOrOne: "at most one", erd.OneOrMany: "at least one", erd.ZeroOrMany: "any number of",
}

// Data is the easy view of an entity-relationship diagram.
func Data(d erd.Diagram) View {
	v := View{Title: "What " + d.System + " keeps"}
	for _, e := range d.Entities {
		var words []string
		for _, a := range e.Attributes {
			if a.Foreign == "" && (!a.Primary || !strings.HasSuffix(a.Name, "id")) {
				words = append(words, strings.ReplaceAll(a.Name, "_", " "))
			}
		}
		v.Boxes = append(v.Boxes, Box{ID: e.Name, What: Thing, Is: "we keep", Name: strings.ReplaceAll(e.Name, "_", " "), Says: list(words)})
	}
	for _, r := range d.Relations {
		v.Arrows = append(v.Arrows, Arrow{From: r.From, To: r.To, Says: r.Says + " " + many[r.ToMany]})
	}
	return v
}

// Process is the easy view of a BPMN process. Gateways that only join, or only
// wait, are left out: the arrows go on to what comes next.
func Process(p bpmn.Process) View {
	v := View{Title: "How " + p.Name + " goes, step by step"}
	quiet, first := map[string]bool{}, map[string]bool{}
	for _, n := range p.Nodes {
		first[n.ID] = n.Kind == bpmn.EventBased
		out := 0
		for _, f := range p.Flows {
			if f.From == n.ID {
				out++
			}
		}
		if (n.Kind == bpmn.Exclusive || n.Kind == bpmn.Parallel || n.Kind == bpmn.EventBased) && (n.Name == "" || out < 2) {
			quiet[n.ID] = true
			continue
		}
		b := Box{ID: n.ID, Name: n.Name, What: Doing, Is: "the " + small(n.Lane) + " does this"}
		switch n.Kind {
		case bpmn.Start:
			b.What, b.Is = Thing, "it starts when"
		case bpmn.End:
			b.What, b.Is = Thing, "it ends with"
		case bpmn.Catch:
			b.What, b.Is = Thing, "then this happens"
		case bpmn.Exclusive:
			b.What, b.Is = Asking, "a question"
		}
		v.Boxes = append(v.Boxes, b)
	}
	for _, f := range p.Flows {
		if quiet[f.From] {
			continue
		}
		for _, to := range follow(p, f.To, quiet, 0) {
			says := f.Says
			if first[f.To] {
				says = "or, if sooner"
			}
			v.Arrows = append(v.Arrows, Arrow{From: f.From, To: to, Says: says})
		}
	}
	for _, o := range p.Outside {
		v.Boxes = append(v.Boxes, Box{ID: "outside " + o, What: Other, Is: "somebody outside", Name: o})
	}
	end := func(id string) string {
		if slices.Contains(p.Outside, id) {
			return "outside " + id
		}
		return id
	}
	for _, m := range p.Messages {
		v.Arrows = append(v.Arrows, Arrow{From: end(m.From), To: end(m.To), Says: "sends: " + m.Says, Sent: true})
	}
	return v
}

// follow gives what comes after a flow, past the quiet gateways.
func follow(p bpmn.Process, id string, quiet map[string]bool, deep int) []string {
	if !quiet[id] || deep > len(p.Nodes) {
		return []string{id}
	}
	var out []string
	for _, f := range p.Flows {
		if f.From == id {
			out = append(out, follow(p, f.To, quiet, deep+1)...)
		}
	}
	return out
}

// States is the easy view of a state machine.
func States(m uml.Machine) View {
	v := View{Title: "What happens to a " + small(m.Of)}
	uses := func(name string) bool {
		return slices.ContainsFunc(m.Transitions, func(t uml.Transition) bool { return t.From == name || t.To == name })
	}
	if uses(uml.Start) {
		v.Boxes = append(v.Boxes, Box{ID: uml.Start, What: Doing, Is: "here it starts", Name: "New"})
	}
	for _, s := range m.States {
		v.Boxes = append(v.Boxes, Box{ID: s, What: Thing, Is: "the " + small(m.Of) + " is", Name: s})
	}
	if uses(uml.End) {
		v.Boxes = append(v.Boxes, Box{ID: uml.End, What: Doing, Is: "here it stops", Name: "Done"})
	}
	for _, t := range m.Transitions {
		says := small(t.Trigger)
		if t.Guard != "" {
			says += ", if " + t.Guard
		}
		if t.Effect != "" {
			says += "; then " + small(t.Effect)
		}
		v.Arrows = append(v.Arrows, Arrow{From: t.From, To: t.To, Says: says})
	}
	return v
}

// Decision is the easy view of a decision table: a sentence for each rule.
func Decision(t dmn.Table) View {
	v := View{Title: t.Name}
	for _, r := range t.Rules {
		var when, then []string
		for i, e := range r.In {
			if e != "-" && i < len(t.Inputs) {
				when = append(when, small(t.Inputs[i].Name)+" is "+plain(e, t.Inputs[i].Values))
			}
		}
		for i, e := range r.Out {
			if i < len(t.Outputs) {
				then = append(then, small(t.Outputs[i].Name)+" is "+quoted([]string{e}))
			}
		}
		s := "Always: " + list(then) + "."
		if len(when) > 0 {
			s = "When " + list(when) + ": " + list(then) + "."
		}
		if r.Note != "" {
			s += " Why: " + r.Note
		}
		v.Sentences = append(v.Sentences, s)
	}
	return v
}

// quoted are values as the table has them, so that they read as values.
func quoted(values []string) string {
	return "\"" + strings.Join(values, "\" or \"") + "\""
}

// plain says a test in words. When the values are known, not one of them is
// one of the others.
func plain(test string, values []string) string {
	if in, ok := strings.CutPrefix(test, "not("); ok {
		var not, left []string
		for v := range strings.SplitSeq(strings.TrimSuffix(in, ")"), ",") {
			not = append(not, strings.TrimSpace(v))
		}
		for _, v := range values {
			if !slices.Contains(not, v) {
				left = append(left, v)
			}
		}
		if len(left) > 0 {
			return quoted(left)
		}
		return "anything but " + quoted(not)
	}
	for _, c := range [][2]string{{"<=", "at most"}, {">=", "at least"}, {"<", "less than"}, {">", "more than"}} {
		if rest, ok := strings.CutPrefix(test, c[0]); ok {
			return c[1] + " " + strings.TrimSpace(rest)
		}
	}
	if from, to, ok := strings.Cut(strings.Trim(test, "[]()"), ".."); ok {
		return "from " + strings.TrimSpace(from) + " to " + strings.TrimSpace(to)
	}
	return "\"" + strings.Join(strings.Split(strings.ReplaceAll(test, ", ", ","), ","), "\" or \"") + "\""
}

// Privacy is the easy view of a record of processing activities.
func Privacy(r register.Register) View {
	v := View{Title: "What happens to personal data"}
	for _, a := range r.Activities {
		s := fmt.Sprintf("%s: we use the %s of the %s. Why: %s.", a.Name, list(a.Data), list(a.People), small(strings.TrimSuffix(a.Purpose, ".")))
		if got := list(a.Recipients); got == register.None {
			s += " Nobody else gets it."
		} else {
			s += " Who else gets it: " + got + "."
		}
		if a.Transfers != register.None {
			s += " It leaves the EU: " + a.Transfers + "."
		}
		v.Sentences = append(v.Sentences, s+" We erase it "+a.Erased+". How it is kept safe: "+a.Security+".")
	}
	v.Sentences = append(v.Sentences, "Questions about your data: "+r.Contact+".")
	return v
}

// objects are the kinds of Kubernetes in plain words.
var objects = map[string]struct {
	what What
	is   string
}{
	"ConfigMap":               {Thing, "settings"},
	"CronJob":                 {Part, "a program that runs at set times"},
	"DaemonSet":               {Part, "a program that runs on every machine"},
	"Deployment":              {Part, "a program that always runs"},
	"HorizontalPodAutoscaler": {Part, "adds copies when it is busy"},
	"Ingress":                 {Doing, "the door to the outside"},
	"Job":                     {Part, "a program that runs once"},
	"NetworkPolicy":           {Asking, "who may talk to whom"},
	"Node":                    {Part, "a machine"},
	"PersistentVolume":        {Thing, "a disk"},
	"PersistentVolumeClaim":   {Thing, "the disk where it is kept"},
	"Pod":                     {Part, "a program that runs"},
	"ReplicaSet":              {Part, "copies of a program"},
	"Secret":                  {Thing, "passwords and keys"},
	"Service":                 {Doing, "the address of a program"},
	"ServiceAccount":          {Person, "the name a program goes by"},
	"StatefulSet":             {Part, "a program that keeps data"},
}

// Running is the easy view of a cluster.
func Running(c kubernetes.Cluster) View {
	v := View{Title: "How " + c.Of + " runs"}
	for _, o := range c.Outside {
		v.Boxes = append(v.Boxes, outsider(o.Name, o.Person, o.OnAWS, "runs at Amazon"))
	}
	for _, o := range c.Objects {
		k := objects[o.Kind]
		v.Boxes = append(v.Boxes, Box{ID: o.ID(), What: k.what, Is: k.is, Name: o.Name})
	}
	for _, l := range c.Links {
		v.Arrows = append(v.Arrows, Arrow{From: l.From, To: l.To, Says: protocol(l.Says)})
	}
	return v
}

// OnAWS is the easy view of an AWS architecture.
func OnAWS(a aws.Architecture) View {
	v := View{Title: "What " + a.Of + " uses at Amazon"}
	for _, o := range a.Outside {
		v.Boxes = append(v.Boxes, outsider(o.Name, o.Person, o.InCluster, "runs in the cluster"))
	}
	for _, s := range a.Services {
		b := Box{ID: s.ID, What: Part, Is: "runs at Amazon", Name: s.Name, Says: "with " + s.Service}
		if b.Name == "" {
			b.Name, b.Says = s.Service, ""
		}
		v.Boxes = append(v.Boxes, b)
	}
	for _, l := range a.Links {
		v.Arrows = append(v.Arrows, Arrow{From: l.From, To: l.To, Says: protocol(l.Says)})
	}
	return v
}

// outsider is who stands outside: a person, a part of ours that runs on the
// other side, or somebody else's.
func outsider(name string, person, ours bool, where string) Box {
	if ours {
		return Box{ID: name, What: Part, Is: where, Name: name}
	}
	if person {
		return Box{ID: name, What: Person, Is: "a person", Name: name}
	}
	return Box{ID: name, What: Other, Is: "somebody else's", Name: name}
}

// protocol says in plain words what goes over a line.
func protocol(says string) string {
	switch says {
	case "HTTPS", "HTTP":
		return "opens"
	case "SQL":
		return "reads and writes"
	case "SMTP":
		return "sends mail to"
	}
	return says
}
