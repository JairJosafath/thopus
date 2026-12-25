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

// Package example has the deposit example in every notation, written by hand,
// and for each a small drawing that breaks rules. The pictures in
// docs/notations and the tests are made from it.
package example

import (
	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/dmn"
	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
)

const (
	product  = "Deposit back"
	tenant   = "Tenant"
	landlord = "Landlord"
)

// Context is who works with the app.
func Context() c4.Diagram {
	return c4.Diagram{
		System: c4.Element{ID: "deposit", Name: product, Kind: c4.System, Says: "Helps a tenant in England get the deposit back."},
		Level:  c4.Context,
		Elements: []c4.Element{
			{ID: "tenant", Name: tenant, Kind: c4.Person, Says: "Rents a home in England and wants the deposit back."},
			{ID: "lawyer", Name: "Housing lawyer", Kind: c4.Person, Says: "Checks that the legal texts are right."},
			{ID: "mail", Name: "Mail server", Kind: c4.System, Says: "Delivers e-mail to the tenant and the landlord."},
			{ID: "court", Name: "County court", Kind: c4.System, Says: "Decides on a claim."},
			{ID: "scheme", Name: "Deposit scheme", Kind: c4.System, Says: "Protects deposits and settles disputes for free."},
		},
		Relations: []c4.Relation{
			{From: "tenant", To: "deposit", Says: "Describes the case and records replies in"},
			{From: "lawyer", To: "deposit", Says: "Corrects the legal texts in"},
			{From: "deposit", To: "mail", Says: "Sends letters and warnings with"},
			{From: "deposit", To: "court", Says: "Makes the claim pack for"},
			{From: "deposit", To: "scheme", Says: "Prepares the dispute for"},
		},
	}
}

// Software is what the app is made of.
func Software() c4.Diagram {
	d := Context()
	d.Level = c4.Container
	d.Elements = append(d.Elements,
		c4.Element{ID: "app", Name: "Case app", Kind: c4.Program, Form: c4.Web, Technology: "Python and Django", Says: "Keeps the case, works out what is owed and writes the letter."},
		c4.Element{ID: "jobs", Name: "Daily jobs", Kind: c4.Program, Technology: "Python", Says: "Warns before a deadline, and deletes old cases."},
		c4.Element{ID: "db", Name: "Case records", Kind: c4.Program, Form: c4.Store, Technology: "PostgreSQL", Says: "Cases, letters, evidence and the legal rules."})
	d.Relations = []c4.Relation{
		{From: "tenant", To: "app", Says: "Describes the case and records replies in", Technology: "HTTPS"},
		{From: "lawyer", To: "app", Says: "Corrects the legal texts in", Technology: "HTTPS"},
		{From: "app", To: "db", Says: "Reads and writes cases in", Technology: "SQL"},
		{From: "jobs", To: "db", Says: "Reads deadlines from, and deletes cases in", Technology: "SQL"},
		{From: "app", To: "mail", Says: "Sends the letter with", Technology: "SMTP"},
		{From: "jobs", To: "mail", Says: "Sends warnings with", Technology: "SMTP"},
		{From: "app", To: "court", Says: "Makes the claim pack for"},
		{From: "app", To: "scheme", Says: "Prepares the dispute for"},
	}
	return d
}

func wrongSoftware() c4.Diagram {
	return c4.Diagram{
		System: c4.Element{ID: "deposit", Name: product, Kind: c4.System, Says: "Helps a tenant."},
		Level:  c4.Container,
		Elements: []c4.Element{
			{ID: "tenant", Name: tenant, Kind: c4.Person, Says: "Wants the deposit back."},
			{ID: "app", Name: "Case app", Kind: c4.Program},
			{ID: "court", Name: "County court", Kind: c4.System, Says: "Decides on a claim."},
		},
		Relations: []c4.Relation{{From: "tenant", To: "app", Says: "Uses"}, {From: "court", To: "app", Says: "Claim pack"}},
	}
}

// Data is what the app keeps.
func Data() erd.Diagram {
	id := erd.Attribute{Name: "id", Type: "uuid", Primary: true}
	points := func(n, to string) erd.Attribute { return erd.Attribute{Name: n, Type: "uuid", Foreign: to} }
	must := func(n, t string) erd.Attribute { return erd.Attribute{Name: n, Type: t} }
	may := func(n, t string) erd.Attribute { return erd.Attribute{Name: n, Type: t, Optional: true} }
	ofCase := points("case_id", "Case")
	entity := func(name string, all ...erd.Attribute) erd.Entity { return erd.Entity{Name: name, Attributes: all} }
	perCase := func(to, says string, many erd.Many) erd.Relation {
		return erd.Relation{From: "Case", To: to, FromMany: erd.One, ToMany: many, Says: says}
	}
	const text, date, money = "text", "date", "money"
	return erd.Diagram{System: product, Entities: []erd.Entity{
		entity("Case", id, points("tenancy_id", "Tenancy"), must("opened_on", date), may("lowest_owed", money), may("highest_owed", money), must("status", text), may("closed_on", date)),
		entity("Tenancy", id, must("address", text), must("start", date), may("end", date), must("rent", money)),
		entity("Deposit", id, erd.Attribute{Name: "tenancy_id", Type: "uuid", Foreign: "Tenancy", Unique: true}, must("amount", money), must("paid_on", date), must("lookup_result", text), may("protected_on", date), may("scheme", text)),
		entity("Evidence", id, ofCase, must("kind", text), must("file", "bytes"), must("taken_on", date)),
		entity("Letter", id, ofCase, must("text", text), may("sent_on", date), may("reply_by", date)),
		entity("Legal rule", id, must("text", text), must("source", "url"), must("valid_from", date), may("days", "integer")),
		entity("Case rule", erd.Attribute{Name: "case_id", Type: "uuid", Primary: true, Foreign: "Case"}, erd.Attribute{Name: "rule_id", Type: "uuid", Primary: true, Foreign: "Legal rule"}),
		entity("Deadline", id, ofCase, must("what_for", text), must("last_day", date)),
		entity("Deduction", id, ofCase, must("reason", text), must("amount", money), must("accepted", "boolean")),
		entity("Contact", id, ofCase, must("name", text), must("role", text), may("email", text)),
		entity("Claim pack", id, ofCase, must("facts", text), must("amount", money), must("made_on", date)),
	}, Relations: []erd.Relation{
		{From: "Tenancy", To: "Case", FromMany: erd.One, ToMany: erd.ZeroOrMany, Says: "is the subject of"},
		{From: "Tenancy", To: "Deposit", FromMany: erd.One, ToMany: erd.One, Says: "has"},
		perCase("Letter", "sends", erd.ZeroOrMany),
		perCase("Evidence", "is backed by", erd.ZeroOrMany),
		perCase("Deadline", "must meet", erd.ZeroOrMany),
		perCase("Deduction", "argues about", erd.ZeroOrMany),
		perCase("Contact", "involves", erd.OneOrMany),
		perCase("Claim pack", "ends in", erd.ZeroOrMany),
		perCase("Case rule", "is judged by", erd.ZeroOrMany),
		{From: "Legal rule", To: "Case rule", FromMany: erd.One, ToMany: erd.ZeroOrMany, Says: "judges"},
	}}
}

func wrongData() erd.Diagram {
	return erd.Diagram{System: product, Entities: []erd.Entity{
		{Name: "Case", Attributes: []erd.Attribute{{Name: "id", Type: "uuid", Primary: true}, {Name: "opened_on"}}},
		{Name: "Legal rule", Attributes: []erd.Attribute{{Name: "text", Type: "text"}}},
	}, Relations: []erd.Relation{{From: "Case", To: "Legal rule", FromMany: erd.ZeroOrMany, ToMany: erd.ZeroOrMany, Says: "is judged by"}}}
}

// Process is how a case goes.
func Process() bpmn.Process {
	const app = "Case app"
	return bpmn.Process{Name: product, Lanes: []string{tenant, app}, Nodes: []bpmn.Node{
		{ID: "kept", Name: "Landlord keeps the deposit", Kind: bpmn.Start, Lane: tenant},
		{ID: "tell", Name: "Describe the case", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "look", Name: "Look up protection", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "assess", Name: "Check what is owed", Kind: bpmn.ServiceTask, Lane: app},
		{ID: "owed", Name: "Is something owed?", Kind: bpmn.Exclusive, Lane: app},
		{ID: "nothing", Name: "Nothing is owed", Kind: bpmn.End, Lane: app},
		{ID: "write", Name: "Write the letter", Kind: bpmn.ServiceTask, Lane: app},
		{ID: "send", Name: "Send the letter", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "wait", Kind: bpmn.EventBased, Lane: tenant},
		{ID: "reply", Name: "Landlord replies", Kind: bpmn.Catch, Trigger: bpmn.Message, Lane: tenant},
		{ID: "silence", Name: "The reply-by date passes", Kind: bpmn.Catch, Trigger: bpmn.Timer, Lane: tenant},
		{ID: "record", Name: "Record the reply", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "join", Kind: bpmn.Exclusive, Lane: tenant},
		{ID: "next", Name: "What now?", Kind: bpmn.Exclusive, Lane: tenant},
		{ID: "paid", Name: "Money comes back", Kind: bpmn.End, Lane: tenant},
		{ID: "dispute", Name: "Open a scheme dispute", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "claim", Name: "Prepare a court claim", Kind: bpmn.ServiceTask, Lane: app},
		{ID: "file", Name: "File the claim", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "decided", Name: "The scheme or the court decides", Kind: bpmn.End, Lane: tenant},
	}, Flows: []bpmn.Flow{
		{From: "kept", To: "tell"}, {From: "tell", To: "look"}, {From: "look", To: "assess"}, {From: "assess", To: "owed"},
		{From: "owed", To: "nothing", Says: "no"}, {From: "owed", To: "write", Says: "yes"}, {From: "write", To: "send"}, {From: "send", To: "wait"},
		{From: "wait", To: "reply"}, {From: "wait", To: "silence"}, {From: "reply", To: "record"}, {From: "record", To: "join"},
		{From: "silence", To: "join"}, {From: "join", To: "next"},
		{From: "next", To: "paid", Says: "the landlord agrees"},
		{From: "next", To: "dispute", Says: "the deposit is protected"},
		{From: "next", To: "claim", Says: "the 30-day rule was broken"},
		{From: "dispute", To: "decided"}, {From: "claim", To: "file"}, {From: "file", To: "decided"},
	}, Outside: []string{landlord, "Deposit scheme", "County court"}, Messages: []bpmn.Letter{
		{From: "send", To: landlord, Says: "letter"}, {From: landlord, To: "reply", Says: "answer"},
		{From: "dispute", To: "Deposit scheme", Says: "dispute"}, {From: "file", To: "County court", Says: "claim pack"},
	}}
}

func wrongProcess() bpmn.Process {
	return bpmn.Process{Name: product, Lanes: []string{tenant, "Case app"}, Nodes: []bpmn.Node{
		{ID: "kept", Name: "Landlord keeps the deposit", Kind: bpmn.Start, Lane: tenant},
		{ID: "tell", Name: "Describe the case", Kind: bpmn.UserTask, Lane: tenant},
		{ID: "write", Name: "Write the letter", Kind: bpmn.ServiceTask, Lane: "Case app"},
		{ID: "stop", Name: "Tell the tenant", Kind: bpmn.ServiceTask, Lane: "Case app"},
	}, Flows: []bpmn.Flow{{From: "kept", To: "tell"}, {From: "tell", To: "write"}, {From: "tell", To: "stop"}},
		Messages: []bpmn.Letter{{From: "write", To: "stop", Says: "letter"}}}
}

// States is the life of a case.
func States() uml.Machine {
	const back = "Money comes back"
	return uml.Machine{Of: "Case", States: []string{"open", "asked", "disputed", "in court", "closed"}, Transitions: []uml.Transition{
		{From: uml.Start, To: "open", Trigger: "Describe the case"},
		{From: "open", To: "asked", Trigger: "Send the letter"},
		{From: "asked", To: "disputed", Trigger: "Open a scheme dispute", Guard: "the deposit is protected"},
		{From: "asked", To: "in court", Trigger: "File the claim", Guard: "the 30-day rule was broken"},
		{From: "disputed", To: "in court", Trigger: "File the claim"},
		{From: "open", To: "closed", Trigger: "Close without money"},
		{From: "asked", To: "closed", Trigger: back},
		{From: "disputed", To: "closed", Trigger: back},
		{From: "in court", To: "closed", Trigger: back},
		{From: "closed", To: uml.End},
	}}
}

func wrongStates() uml.Machine {
	return uml.Machine{Of: "Case", States: []string{"open", "asked", "closed"}, Transitions: []uml.Transition{
		{From: uml.Start, To: "open"}, {From: "open", To: "asked"}, {From: "closed", To: uml.End},
	}}
}

// Decision is what the tenant can do when the landlord has answered, or not.
func Decision() dmn.Table {
	const not, claim, none = "not(agrees)", "court claim", "none"
	return dmn.Table{
		Name: "What the tenant can do next", Hit: dmn.Unique,
		Inputs: []dmn.Clause{
			{Name: "Landlord's answer", Values: []string{"agrees", "refuses", "none in time"}},
			{Name: "Days until the deposit was protected"},
			{Name: "Landlord takes part in a dispute", Values: []string{"yes", "no"}},
		},
		Outputs: []dmn.Clause{{Name: "Next step", Values: []string{"wait for the money", "scheme dispute", claim}}, {Name: "Penalty to ask for"}},
		Rules: []dmn.Rule{
			{In: []string{"agrees", "-", "-"}, Out: []string{"wait for the money", none}, Note: "The case closes when the money is back."},
			{In: []string{not, "<= 30", "yes"}, Out: []string{"scheme dispute", none}, Note: "The scheme's dispute is free, and both sides must agree to it."},
			{In: []string{not, "<= 30", "no"}, Out: []string{claim, none}, Note: "If one side refuses, only the court is left."},
			{In: []string{not, "> 30", "-"}, Out: []string{claim, "1 to 3 times the deposit"}, Note: "Housing Act 2004, sections 213 and 214."},
		},
	}
}

func wrongDecision() dmn.Table {
	return dmn.Table{
		Name: "What the tenant can do next", Hit: dmn.Unique,
		Inputs:  []dmn.Clause{{Name: "Days until the deposit was protected"}},
		Outputs: []dmn.Clause{{Name: "Next step"}},
		Rules:   []dmn.Rule{{In: []string{"[0..30]"}, Out: []string{"scheme dispute"}}, {In: []string{"[30..60]"}, Out: []string{"court claim"}}},
	}
}

// Register is what the app does with personal data.
func Register() register.Register {
	const contract, years, transit = "(b) contract", "6 years after the case closes", "encrypted in transit"
	both := []string{"tenant", "landlord"}
	return register.Register{Controller: product, Contact: "privacy@deposit-back.example", Activities: []register.Activity{
		{Name: "Keep a case", Purpose: "Get the tenant's deposit back", Basis: contract, People: both, Data: []string{"name", "email", "postal address", "tenancy", "deposit", "evidence"},
			Recipients: []string{register.None}, Transfers: register.None, Erased: years, Security: "encrypted in transit and at rest; only the tenant opens the case"},
		{Name: "Send the letter", Purpose: "Ask the landlord for the deposit", Basis: contract, People: both, Data: []string{"name", "email", "postal address", "letter"},
			Recipients: []string{"landlord", "mail provider"}, Transfers: register.None, Erased: years, Security: transit},
		{Name: "Open a scheme dispute", Purpose: "Let the scheme decide on the deposit", Basis: contract, People: both, Data: []string{"case", "evidence"},
			Recipients: []string{"deposit scheme"}, Transfers: register.None, Erased: years, Security: transit},
	}}
}

func wrongRegister() register.Register {
	return register.Register{Controller: product, Activities: []register.Activity{
		{Name: "Keep a case", Purpose: "Get the tenant's deposit back", People: []string{"tenant"}, Data: []string{"name", "email"},
			Transfers: register.None, Erased: "as long as necessary", Security: "encrypted in transit"},
	}}
}

// Cluster is how the app runs.
func Cluster() kubernetes.Cluster {
	const ns = "deposit-back"
	const app, db, jobs, old = "Deployment/deposit-back-app", "Service/deposit-back-db", "CronJob/warn-deadlines", "CronJob/delete-old-cases"
	const store, mail = "StatefulSet/deposit-back-postgres", "Mail server"
	object := func(kind, name string) kubernetes.Object {
		return kubernetes.Object{Kind: kind, Name: name, Namespace: ns}
	}
	return kubernetes.Cluster{Of: product, Objects: []kubernetes.Object{
		object("Ingress", ns), object("Service", "deposit-back-web"), object("Deployment", "deposit-back-app"),
		object("Service", "deposit-back-db"), object("StatefulSet", "deposit-back-postgres"), object("PersistentVolumeClaim", "deposit-back-data"),
		object("CronJob", "warn-deadlines"), object("CronJob", "delete-old-cases"), object("Secret", "deposit-back-secrets"),
	}, Outside: []kubernetes.Outsider{{Name: tenant, Person: true}, {Name: mail}}, Links: []kubernetes.Link{
		{From: tenant, To: "Ingress/deposit-back", Says: "HTTPS"},
		{From: "Ingress/deposit-back", To: "Service/deposit-back-web"}, {From: "Service/deposit-back-web", To: app},
		{From: app, To: db, Says: "SQL"}, {From: db, To: store}, {From: store, To: "PersistentVolumeClaim/deposit-back-data", Says: "stores"},
		{From: jobs, To: db, Says: "SQL"}, {From: old, To: db, Says: "SQL"},
		{From: app, To: "Secret/deposit-back-secrets", Says: "reads"},
		{From: jobs, To: mail, Says: "SMTP"}, {From: app, To: mail, Says: "SMTP"},
	}}
}

func wrongCluster() kubernetes.Cluster {
	const ns = "deposit-back"
	return kubernetes.Cluster{Of: product, Objects: []kubernetes.Object{
		{Kind: "Ingress", Name: "web", Namespace: ns}, {Kind: "Deployment", Name: "Case_App", Namespace: ns}, {Kind: "Secret", Name: "keys", Namespace: ns},
	}, Links: []kubernetes.Link{{From: "Ingress/web", To: "Deployment/Case_App"}, {From: "Secret/keys", To: "Deployment/Case_App"}}}
}

// OnAWS is how the app would run on AWS. The deposit example runs in
// Kubernetes: this one shows the notation.
func OnAWS() aws.Architecture {
	return aws.Architecture{Of: product, Groups: []aws.Group{
		{ID: "cloud", Place: aws.Cloud}, {ID: "region", In: "cloud", Place: aws.Region, Name: "eu-west-2"}, {ID: "vpc", In: "region", Place: aws.Network},
		{ID: "public", In: "vpc", Place: aws.PublicSubnet}, {ID: "private", In: "vpc", Place: aws.PrivateSubnet},
	}, Services: []aws.Service{
		{ID: "lb", In: "public", Service: "Application Load Balancer"},
		{ID: "app", In: "private", Service: "Amazon ECS", Name: "Case app"}, {ID: "jobs", In: "private", Service: "Amazon ECS", Name: "Daily jobs"},
		{ID: "db", In: "private", Service: "Amazon RDS", Name: "Case records"},
		{ID: "files", In: "region", Service: "Amazon S3", Name: "Evidence"}, {ID: "mail", In: "region", Service: "Amazon SES", Name: "Letters"},
		{ID: "timer", In: "region", Service: "Amazon EventBridge", Name: "Every morning"},
	}, Outside: []aws.Outsider{{Name: tenant, Person: true}, {Name: landlord, Person: true}}, Links: []aws.Link{
		{From: tenant, To: "lb", Says: "HTTPS"}, {From: "lb", To: "app"}, {From: "app", To: "db", Says: "SQL"}, {From: "app", To: "files", Says: "photos"},
		{From: "app", To: "mail", Says: "letter"}, {From: "mail", To: landlord, Says: "e-mail"}, {From: "timer", To: "jobs", Says: "starts"},
		{From: "jobs", To: "db", Says: "SQL"}, {From: "jobs", To: "mail", Says: "warning"},
	}}
}

func wrongOnAWS() aws.Architecture {
	return aws.Architecture{Of: product, Groups: []aws.Group{
		{ID: "cloud", Place: aws.Cloud}, {ID: "vpc", In: "cloud", Place: aws.Network},
	}, Services: []aws.Service{{ID: "app", In: "vpc", Service: "Amazon ECS"}, {ID: "files", In: "vpc", Service: "S3 bucket"}, {ID: "mail", In: "vpc", Service: "Amazon SES"}},
		Links: []aws.Link{{From: "app", To: "files"}, {From: "app", To: "mail"}}}
}
