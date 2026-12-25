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

package example

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
)

// A slip is one mistake in the deposit example, and the rule that it breaks.
type slip[M any] struct {
	name, rule string
	make       func(*M)
}

func refuses[M any](t *testing.T, right func() M, check func(M) []drawing.Broken, slips []slip[M]) {
	t.Helper()
	if broken := check(right()); len(broken) > 0 {
		t.Fatal(broken)
	}
	for _, s := range slips {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			m := right()
			s.make(&m)
			broken := check(m)
			if !slices.ContainsFunc(broken, func(b drawing.Broken) bool { return b.Rule == s.rule }) {
				t.Errorf("want the rule %q broken, got %v", s.rule, broken)
			}
		})
	}
}

func TestC4Rules(t *testing.T) {
	t.Parallel()
	arrow := func(d *c4.Diagram, from, to string) *c4.Relation {
		return of(d.Relations, func(r c4.Relation) bool { return r.From == from && r.To == to })
	}
	refuses(t, Software, c4.Check, []slip[c4.Diagram]{
		{"no scope", "scope", func(d *c4.Diagram) { d.System.Name = "" }},
		{"no such level", "level", func(d *c4.Diagram) { d.Level = "Code" }},
		{"no description", "description", func(d *c4.Diagram) { d.Elements[0].Says = "" }},
		{"no technology", "technology", func(d *c4.Diagram) {
			of(d.Elements, func(e c4.Element) bool { return e.Kind == c4.Program }).Technology = ""
		}},
		{"a bare label", "label", func(d *c4.Diagram) { d.Relations[0].Says = "Uses" }},
		{"no label", "label", func(d *c4.Diagram) { d.Relations[0].Says = "" }},
		{"no protocol", "protocol", func(d *c4.Diagram) { arrow(d, "case-app", "case-records").Technology = "" }},
		{"an essay", "description", func(d *c4.Diagram) { d.Elements[0].Says = strings.Repeat("Rents a home. ", 12) }},
		{"a box that nothing goes to", "connected", func(d *c4.Diagram) { arrow(d, "case-app", "county-court").To = "landlord" }},
		{"an arrow between two outsiders", "scope", func(d *c4.Diagram) { arrow(d, "case-app", "county-court").From = "landlord" }},
		{"a container in a context diagram", "level", func(d *c4.Diagram) { d.Level = c4.Context }},
	})
}

func TestERDRules(t *testing.T) {
	t.Parallel()
	entity := func(d *erd.Diagram, name string) *erd.Entity {
		return of(d.Entities, func(e erd.Entity) bool { return e.Name == name })
	}
	between := func(a, b string) func(erd.Relation) bool {
		return func(r erd.Relation) bool { return r.From == a && r.To == b }
	}
	refuses(t, Data, erd.Check, []slip[erd.Diagram]{
		{"no type", "type", func(d *erd.Diagram) { entity(d, "Case").Attributes[2].Type = "" }},
		{"no primary key", "primary-key", func(d *erd.Diagram) { entity(d, "Case").Attributes[0].Primary = false }},
		{"many to many", "many-to-many", func(d *erd.Diagram) { of(d.Relations, between("Tenancy", "Case")).FromMany = erd.ZeroOrMany }},
		{"no verb", "label", func(d *erd.Diagram) { of(d.Relations, between("Tenancy", "Case")).Says = "" }},
		{"not how many", "how-many", func(d *erd.Diagram) { of(d.Relations, between("Tenancy", "Case")).ToMany = "some" }},
		{"a relation without its key", "foreign-key", func(d *erd.Diagram) { entity(d, "Case").Attributes[1].Foreign = "" }},
		{"a key without its relation", "foreign-key", func(d *erd.Diagram) { d.Relations = slices.DeleteFunc(d.Relations, between("Tenancy", "Case")) }},
		{"a key that may be empty, and one that must be there", "foreign-key", func(d *erd.Diagram) { entity(d, "Case").Attributes[1].Optional = true }},
	})
}

func TestBPMNRules(t *testing.T) {
	t.Parallel()
	node := func(p *bpmn.Process, id string) *bpmn.Node {
		return &p.Nodes[slices.IndexFunc(p.Nodes, func(n bpmn.Node) bool { return n.ID == id })]
	}
	flow := func(p *bpmn.Process, from, to string) {
		p.Flows = append(p.Flows, bpmn.Flow{From: from, To: to})
	}
	way := func(p *bpmn.Process, from, to string) *bpmn.Flow {
		return of(p.Flows, func(f bpmn.Flow) bool { return f.From == from && f.To == to })
	}
	letter := func(p *bpmn.Process, from string) *bpmn.Letter {
		return of(p.Messages, func(m bpmn.Letter) bool { return m.From == from })
	}
	const describe, record, send, silence, start = "describe-the-case", "record-the-reply", "send-the-letter", "no-reply-in-time", "describe-the-case (start)"
	const owed, choose = "check-what-is-owed (split)", "choose-what-now (join)"
	refuses(t, Process, bpmn.Check, []slip[bpmn.Process]{
		{"a pool without a name", "pool", func(p *bpmn.Process) { p.Name = "" }},
		{"an empty lane", "lane", func(p *bpmn.Process) { p.Lanes = append(p.Lanes, "Nobody") }},
		{"a task that nobody does", "lane", func(p *bpmn.Process) { node(p, describe).Lane = "" }},
		{"a flow into the start", "start", func(p *bpmn.Process) { flow(p, record, start) }},
		{"a flow out of an end", "end", func(p *bpmn.Process) { flow(p, "money-comes-back", record) }},
		{"a choice straight from a task", "gateway", func(p *bpmn.Process) { flow(p, describe, "check-what-is-owed") }},
		{"a flow to another pool", "sequence-flow", func(p *bpmn.Process) { flow(p, send, landlord) }},
		{"a message within the pool", "message-flow", func(p *bpmn.Process) { letter(p, send).To = record }},
		{"a message to a clock", "message-flow", func(p *bpmn.Process) { letter(p, landlord).To = silence }},
		{"a message without a name", "label", func(p *bpmn.Process) { letter(p, send).Says = "" }},
		{"a way without a condition", "condition", func(p *bpmn.Process) { way(p, owed, "nothing-is-owed").Says = "" }},
		{"two ways with one condition", "condition", func(p *bpmn.Process) { way(p, owed, "nothing-is-owed").Says = "yes" }},
		{"a condition on a task's way out", "condition", func(p *bpmn.Process) { way(p, start, describe).Says = "always" }},
		{"a gateway without a question", "name", func(p *bpmn.Process) { node(p, owed).Name = "" }},
		{"waiting for a task", "gateway", func(p *bpmn.Process) { way(p, "send-the-letter (split)", "landlord-replies").To = record }},
		{"an event that waits for nothing", "symbols", func(p *bpmn.Process) { node(p, "landlord-replies").Trigger = bpmn.Plain }},
		{"a task that leads nowhere", "connected", func(p *bpmn.Process) {
			way(p, "file-the-claim", "decision-comes-in (join)").From = "prepare-a-court-claim"
		}},
		{"an outsider without a message", "connected", func(p *bpmn.Process) { p.Outside = append(p.Outside, "Bank") }},
		{"joining and splitting at once", "gateway", func(p *bpmn.Process) { flow(p, choose, "money-comes-back") }},
	})
}

func TestUMLRules(t *testing.T) {
	t.Parallel()
	from := func(m *uml.Machine, state string) *uml.Transition {
		return of(m.Transitions, func(t uml.Transition) bool { return t.From == state })
	}
	refuses(t, States, uml.Check, []slip[uml.Machine]{
		{"no name", "name", func(m *uml.Machine) { m.Of = "" }},
		{"two states with one name", "state", func(m *uml.Machine) { m.States[1] = "open" }},
		{"no trigger", "trigger", func(m *uml.Machine) { from(m, "open").Trigger = "" }},
		{"two ways at once", "guard", func(m *uml.Machine) {
			m.Transitions = append(m.Transitions, uml.Transition{From: "asked", To: "open", Trigger: "Open a scheme dispute"})
		}},
		{"brackets in a guard", "label", func(m *uml.Machine) { from(m, "asked").Guard = "[protected]" }},
		{"a condition at the start", "start", func(m *uml.Machine) { from(m, uml.Start).Guard = "it rains" }},
		{"two starts", "start", func(m *uml.Machine) {
			m.Transitions = append(m.Transitions, uml.Transition{From: uml.Start, To: "asked", Trigger: "Call"})
		}},
		{"a state that nothing leads to", "reachable", func(m *uml.Machine) { m.States = append(m.States, "lost") }},
		{"a state without a way out", "end", func(m *uml.Machine) { m.Transitions = m.Transitions[:len(m.Transitions)-1] }},
	})
}

func TestRegisterRules(t *testing.T) {
	t.Parallel()
	one := func(rule string, change func(*register.Activity)) slip[register.Register] {
		return slip[register.Register]{"without " + rule, rule, func(r *register.Register) { change(&r.Activities[1]) }}
	}
	refuses(t, Register, register.Check, []slip[register.Register]{
		{"no contact", "30(1)(a)", func(r *register.Register) { r.Contact = "" }},
		{"no activity", "30(1)", func(r *register.Register) { r.Activities = nil }},
		{"no purpose at all", "30(1)(b)", func(r *register.Register) { r.Activities[0].Purpose = register.None }},
		{"an answer that says nothing", "30(1)(f)", func(r *register.Register) { r.Activities[0].Erased = "As long as needed" }},
		{"a basis for some", "6(1)", func(r *register.Register) { r.Activities[0].Basis = "" }},
		one("30(1)(b)", func(a *register.Activity) { a.Purpose = "" }),
		one("30(1)(c)", func(a *register.Activity) { a.Data = nil }),
		one("30(1)(d)", func(a *register.Activity) { a.Recipients = nil }),
		one("30(1)(e)", func(a *register.Activity) { a.Transfers = "" }),
		one("30(1)(f)", func(a *register.Activity) { a.Erased = "" }),
		one("30(1)(g)", func(a *register.Activity) { a.Security = "" }),
	})
}

func TestKubernetesRules(t *testing.T) {
	t.Parallel()
	isApp := func(o kubernetes.Object) bool { return o.Kind == "Deployment" }
	link := func(from, to string) func(*kubernetes.Cluster) {
		return func(c *kubernetes.Cluster) { c.Links = append(c.Links, kubernetes.Link{From: from, To: to}) }
	}
	refuses(t, Cluster, kubernetes.Check, []slip[kubernetes.Cluster]{
		{"no such kind", "symbols", func(c *kubernetes.Cluster) { c.Objects[0].Kind = "Database" }},
		{"a name that a cluster refuses", "name", func(c *kubernetes.Cluster) { of(c.Objects, isApp).Name = "Case App" }},
		{"no namespace", "namespace", func(c *kubernetes.Cluster) { of(c.Objects, isApp).Namespace = "" }},
		{"a node in a namespace", "namespace", func(c *kubernetes.Cluster) {
			c.Objects = append(c.Objects, kubernetes.Object{Kind: "Node", Name: "one", Namespace: "deposit-back"})
		}},
		{"an Ingress past its Service", "direction", link("Ingress/deposit-back", "Deployment/deposit-back-app")},
		{"a Secret that uses the app", "direction", link("Secret/deposit-back-secrets", "Deployment/deposit-back-app")},
		{"a person at a Deployment", "direction", link(tenant, "Deployment/deposit-back-app")},
		{"a line to nothing", "connected", link("Deployment/deposit-back-app", "Service/none")},
		{"an object that nothing uses", "connected", func(c *kubernetes.Cluster) {
			c.Objects = append(c.Objects, kubernetes.Object{Kind: "ConfigMap", Name: "settings", Namespace: "deposit-back"})
		}},
	})
}

func TestAWSRules(t *testing.T) {
	t.Parallel()
	service := func(a *aws.Architecture, id string) *aws.Service {
		return of(a.Services, func(s aws.Service) bool { return s.ID == id })
	}
	refuses(t, OnAWS, aws.Check, []slip[aws.Architecture]{
		{"a VPC without a Region", "groups", func(a *aws.Architecture) { a.Groups[2].In = "cloud" }},
		{"no such group", "groups", func(a *aws.Architecture) { a.Groups[2].Place = "Box" }},
		{"an empty group", "groups", func(a *aws.Architecture) {
			a.Groups = append(a.Groups, aws.Group{ID: "spare", In: "vpc", Place: aws.PrivateSubnet})
		}},
		{"SES in the VPC", "groups", func(a *aws.Architecture) { service(a, "mail").In = "vpc" }},
		{"RDS out of the VPC", "groups", func(a *aws.Architecture) { service(a, "db").In = "region" }},
		{"CloudFront in a Region", "groups", func(a *aws.Architecture) { service(a, "mail").Service = "Amazon CloudFront" }},
		{"a service that isn't in AWS", "groups", func(a *aws.Architecture) { service(a, "mail").In = "" }},
		{"not AWS's name", "name", func(a *aws.Architecture) { service(a, "db").Service = "RDS" }},
		{"a name of three lines", "label", func(a *aws.Architecture) {
			service(a, "db").Name = "The records of all the cases that were ever opened here"
		}},
		{"a service that nothing uses", "connected", func(a *aws.Architecture) {
			a.Links = slices.DeleteFunc(a.Links, func(l aws.Link) bool { return l.From == "timer" })
		}},
	})
}

// The services have the icons in thopus, or those of a package that is given,
// and the drawing says whose they are and which service has none.
func TestAWSIcons(t *testing.T) {
	t.Parallel()
	const why, whose = "A service in a plain box has no icon here", "Icons: Amazon Web Services, AWS Architecture Icons of 2026-07-31, CC BY-ND 2.0, unchanged."
	for _, theme := range []drawing.Theme{drawing.Light, drawing.Dark, drawing.Auto} {
		file, broken, err := aws.Draw(OnAWS(), nil, Version, theme)
		if err != nil || len(broken) > 0 {
			t.Fatal(broken, err)
		}
		if contains(file.SVG, why) || !contains(file.SVG, "data:image") || !contains(file.SVG, whose) {
			t.Error("an icon is missing, or nothing says whose they are")
		}
	}
	rare := OnAWS()
	of(rare.Services, func(s aws.Service) bool { return s.ID == "mail" }).Service = "Amazon Chime"
	if file, broken, err := aws.Draw(rare, nil, Version, drawing.Light); err != nil || len(broken) > 0 || !contains(file.SVG, why) {
		t.Error("a service without an icon doesn't say so", broken, err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"/>`)
	const services = "Architecture-Service-Icons_07312026/Arch_Any/64/"
	dir := fstest.MapFS{"Architecture-Group-Icons_07312026/Region_32.svg": {Data: svg}, "Resource-Icons_07312026/Res_Elastic-Load-Balancing_Application-Load-Balancer_48.svg": {Data: svg}}
	for _, s := range []string{"Amazon-Elastic-Container-Service", "Amazon-RDS", "Amazon-Simple-Storage-Service", "Amazon-Simple-Email-Service", "Amazon-EventBridge"} {
		dir[services+"Arch_"+s+"_64.svg"] = &fstest.MapFile{Data: svg}
	}
	set, err := aws.ReadIcons(dir)
	if err != nil {
		t.Fatal(err)
	}
	drawn, broken, err := aws.Draw(OnAWS(), set, Version, drawing.Light)
	if err != nil || len(broken) > 0 {
		t.Fatal(broken, err)
	}
	if contains(drawn.SVG, why) || !contains(drawn.SVG, "data:image") || !contains(drawn.SVG, whose) {
		t.Error("the icons of the package aren't drawn, or their release isn't named")
	}
	if _, err := aws.ReadIcons(fstest.MapFS{"other.svg": {Data: svg}}); err == nil {
		t.Error("any directory passes as the package")
	}
}

// of is the first of some that fits; the example has one.
func of[T any](all []T, fits func(T) bool) *T { return &all[slices.IndexFunc(all, fits)] }

func contains(svg []byte, s string) bool { return bytes.Contains(svg, []byte(s)) }
