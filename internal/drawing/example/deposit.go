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

// Package example has the deposit example in every notation, drawn from the
// ontology in deposit/, and for each a small drawing that breaks rules. The pictures in
// docs/notations and the tests are made from it.
package example

import (
	"embed"
	"fmt"
	"io/fs"
	"sync"

	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/dmn"
	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
	"github.com/JairJosafath/thopus/internal/drawing/view"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// What the wrong drawings name more than once.
const (
	app     = "app"
	aTenant = "tenant"
	caseApp = "Case app"
	aCase   = "Case"
	tell    = "tell"
	write   = "write"
	stop    = "stop"
	isOpen  = "open"
	vpc     = "vpc"
)

const (
	product  = "Deposit back"
	tenant   = "Tenant"
	landlord = "Landlord"
)

//go:embed deposit/*.md prices/*.md
var files embed.FS

// Files are the deposit example's files by path, for a test that reads them
// another way.
func Files() map[string]string {
	out := map[string]string{}
	entries, err := files.ReadDir("deposit")
	if err != nil {
		panic(err) // the files are in the binary, and a test reads them
	}
	for _, e := range entries {
		text, err := files.ReadFile("deposit/" + e.Name())
		if err != nil {
			panic(err)
		}
		out["context/"+e.Name()] = string(text)
	}
	return out
}

// Graph is the ontology of the deposit example. Its Units stand here, as they
// are custom resources and not files.
var Graph = sync.OnceValue(func() *ontology.Graph {
	dir, err := fs.Sub(files, "deposit")
	if err != nil {
		panic(err)
	}
	const records = "case-records"
	g, err := ontology.Open(dir,
		ontology.Unit{Name: "case-app", Uses: []string{records}}, ontology.Unit{Name: "daily-jobs", Uses: []string{records}}, ontology.Unit{Name: records})
	if err != nil {
		panic(err) // the files are in the binary, and a test reads them
	}
	return g
})

// Prices is the ontology of a second example, of which one Unit runs in a
// cluster and calls another on AWS (#817).
var Prices = sync.OnceValue(func() *ontology.Graph {
	dir, err := fs.Sub(files, "prices")
	if err != nil {
		panic(err)
	}
	const function = "price-function"
	g, err := ontology.Open(dir, ontology.Unit{Name: "price-watcher", Uses: []string{function}}, ontology.Unit{Name: function})
	if err != nil {
		panic(err) // the files are in the binary, and a test reads them
	}
	return g
})

// whole is a model without a gap: the example has none.
func whole[M any](model M, gaps []view.Gap) M {
	if len(gaps) > 0 {
		panic(fmt.Sprint(gaps))
	}
	return model
}

// only is the one diagram of its kind.
func only[M any](all []view.One[M]) M {
	if len(all) != 1 {
		panic(fmt.Sprintf("%d diagrams, and the example has one", len(all)))
	}
	return whole(all[0].Model, all[0].Gaps)
}

// Context is who works with the app.
func Context() c4.Diagram { return whole(view.Software(Graph(), c4.Context)) }

// Software is what the app is made of.
func Software() c4.Diagram { return whole(view.Software(Graph(), c4.Container)) }

func wrongSoftware() c4.Diagram {
	return c4.Diagram{
		System: c4.Element{ID: "deposit", Name: product, Kind: c4.System, Says: "Helps a tenant."},
		Level:  c4.Container,
		Elements: []c4.Element{
			{ID: aTenant, Name: tenant, Kind: c4.Person, Says: "Wants the deposit back."},
			{ID: app, Name: caseApp, Kind: c4.Program},
			{ID: "court", Name: "County court", Kind: c4.System, Says: "Decides on a claim."},
		},
		Relations: []c4.Relation{{From: aTenant, To: app, Says: "Uses"}, {From: "court", To: app, Says: "Claim pack"}},
	}
}

// Data is what the app keeps.
func Data() erd.Diagram { return whole(view.Data(Graph())) }

func wrongData() erd.Diagram {
	return erd.Diagram{System: product, Entities: []erd.Entity{
		{Name: aCase, Attributes: []erd.Attribute{{Name: "id", Type: "uuid", Primary: true}, {Name: "opened_on"}}},
		{Name: "Legal rule", Attributes: []erd.Attribute{{Name: "text", Type: "text"}}},
	}, Relations: []erd.Relation{{From: aCase, To: "Legal rule", FromMany: erd.ZeroOrMany, ToMany: erd.ZeroOrMany, Says: "is judged by"}}}
}

// Process is how a case goes.
func Process() bpmn.Process { return only(view.Processes(Graph())) }

func wrongProcess() bpmn.Process {
	return bpmn.Process{Name: product, Lanes: []string{tenant, caseApp}, Nodes: []bpmn.Node{
		{ID: "kept", Name: "Landlord keeps the deposit", Kind: bpmn.Start, Lane: tenant},
		{ID: tell, Name: "Describe the case", Kind: bpmn.UserTask, Lane: tenant},
		{ID: write, Name: "Write the letter", Kind: bpmn.ServiceTask, Lane: caseApp},
		{ID: stop, Name: "Tell the tenant", Kind: bpmn.ServiceTask, Lane: caseApp},
	}, Flows: []bpmn.Flow{{From: "kept", To: tell}, {From: tell, To: write}, {From: tell, To: stop}},
		Messages: []bpmn.Letter{{From: write, To: stop, Says: "letter"}}}
}

// States is the life of a case.
func States() uml.Machine { return only(view.States(Graph())) }

func wrongStates() uml.Machine {
	return uml.Machine{Of: aCase, States: []string{isOpen, "asked", "closed"}, Transitions: []uml.Transition{
		{From: uml.Start, To: isOpen}, {From: isOpen, To: "asked"}, {From: "closed", To: uml.End},
	}}
}

// Decision is what the tenant can do when the landlord has answered, or not.
func Decision() dmn.Table { return only(view.Decisions(Graph())) }

func wrongDecision() dmn.Table {
	return dmn.Table{
		Name: "What the tenant can do next", Hit: dmn.Unique,
		Inputs:  []dmn.Clause{{Name: "Days until the deposit was protected"}},
		Outputs: []dmn.Clause{{Name: "Next step"}},
		Rules:   []dmn.Rule{{In: []string{"[0..30]"}, Out: []string{"scheme dispute"}}, {In: []string{"[30..60]"}, Out: []string{"court claim"}}},
	}
}

// Register is what the app does with personal data.
func Register() register.Register { return whole(view.Privacy(Graph())) }

func wrongRegister() register.Register {
	return register.Register{Controller: product, Activities: []register.Activity{
		{Name: "Keep a case", Purpose: "Get the tenant's deposit back", People: []string{aTenant}, Data: []string{"name", "email"},
			Transfers: register.None, Erased: "as long as necessary", Security: "encrypted in transit"},
	}}
}

// Cluster is how the app runs.
func Cluster() kubernetes.Cluster { return whole(view.Cluster(Graph())) }

func wrongCluster() kubernetes.Cluster {
	const ns = "deposit-back"
	return kubernetes.Cluster{Of: product, Objects: []kubernetes.Object{
		{Kind: "Ingress", Name: "web", Namespace: ns}, {Kind: "Deployment", Name: "Case_App", Namespace: ns}, {Kind: "Secret", Name: "keys", Namespace: ns},
	}, Links: []kubernetes.Link{{From: "Ingress/web", To: "Deployment/Case_App"}, {From: "Secret/keys", To: "Deployment/Case_App"}}}
}

// OnAWS is how the app could run on AWS. The deposit example runs in
// Kubernetes: this one shows the notation.
func OnAWS() aws.Architecture { return whole(view.OnAWS(Graph())) }

func wrongOnAWS() aws.Architecture {
	return aws.Architecture{Of: product, Groups: []aws.Group{
		{ID: "cloud", Place: aws.Cloud}, {ID: vpc, In: "cloud", Place: aws.Network},
	}, Services: []aws.Service{{ID: app, In: vpc, Service: "Amazon ECS"}, {ID: "files", In: vpc, Service: "S3 bucket"}, {ID: "mail", In: vpc, Service: "Amazon SES"}},
		Links: []aws.Link{{From: app, To: "files"}, {From: app, To: "mail"}}}
}
