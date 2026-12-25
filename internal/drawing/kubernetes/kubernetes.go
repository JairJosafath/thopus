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

// Package kubernetes draws what runs in a cluster, with the icons of the
// Kubernetes community. Its rules and looks, with their source, are in
// docs/notations/kubernetes.md.
package kubernetes

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// A kind is a Kubernetes kind, with its icon.
type kind struct {
	icon    string
	cluster bool // it is in no namespace
}

var kinds = map[string]kind{
	"ConfigMap":               {icon: "cm"},
	"CronJob":                 {icon: "cronjob"},
	"DaemonSet":               {icon: "ds"},
	"Deployment":              {icon: "deploy"},
	"HorizontalPodAutoscaler": {icon: "hpa"},
	"Ingress":                 {icon: "ing"},
	"Job":                     {icon: "job"},
	"NetworkPolicy":           {icon: "netpol"},
	"Node":                    {icon: "node", cluster: true},
	"PersistentVolume":        {icon: "pv", cluster: true},
	"PersistentVolumeClaim":   {icon: "pvc"},
	"Pod":                     {icon: "pod"},
	"ReplicaSet":              {icon: "rs"},
	"Secret":                  {icon: "secret"},
	"Service":                 {icon: "svc"},
	"ServiceAccount":          {icon: "sa"},
	"StatefulSet":             {icon: "sts"},
}

var workloads = []string{"CronJob", "DaemonSet", "Deployment", "Job", "Pod", "ReplicaSet", "StatefulSet"}

// An Object is one object in the cluster.
type Object struct {
	Kind, Name, Namespace string
}

// ID is how a link names the object: "Service/web", as kubectl does.
func (o Object) ID() string { return o.Kind + "/" + o.Name }

// An Outsider uses the cluster, or is used by it.
type Outsider struct {
	Name   string
	Person bool
}

// A Link goes the way of the request or of the reference.
type Link struct{ From, To, Says string }

// A Cluster is the drawing.
type Cluster struct {
	Of      string // the software that runs
	Objects []Object
	Outside []Outsider
	Links   []Link
}

// targets are the kinds that a link from a kind may go to; a kind that isn't
// here goes anywhere in the cluster and out of it.
var targets = map[string][]string{
	"Ingress":                 {"Service"},
	"Service":                 {"Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Pod", "Job"},
	"HorizontalPodAutoscaler": {"Deployment", "StatefulSet", "ReplicaSet"},
	"PersistentVolumeClaim":   {"PersistentVolume"},
	"NetworkPolicy":           workloads,
	"ConfigMap":               {},
	"Secret":                  {},
	"PersistentVolume":        {},
	"ServiceAccount":          {},
}

// name is a DNS subdomain name, which every kind here takes; a Service's is
// a label.
var (
	name  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
	label = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?$`)
)

const (
	longestName  = 253
	longestLabel = 63
)

// Check says which rules the drawing breaks.
func Check(c Cluster) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if c.Of == "" {
		add("name", "", "the drawing doesn't say what runs in the cluster")
	}
	if len(c.Objects) == 0 {
		add("name", c.Of, "nothing runs in the cluster")
	}
	kindOf := map[string]string{}
	for _, o := range c.Objects {
		if _, twice := kindOf[o.ID()]; twice {
			add("name", o.ID(), "two objects have this name")
		}
		kindOf[o.ID()] = o.Kind
		k, ok := kinds[o.Kind]
		if !ok {
			add("symbols", o.ID(), "%q is no kind with an icon here", o.Kind)
			continue
		}
		if !name.MatchString(o.Name) || len(o.Name) > longestName || o.Kind == "Service" && (!label.MatchString(o.Name) || len(o.Name) > longestLabel) {
			add("name", o.ID(), "a cluster refuses this name: small letters, digits and dashes")
		}
		switch {
		case k.cluster && o.Namespace != "":
			add("namespace", o.ID(), "%s is in no namespace", drawing.An(o.Kind))
		case !k.cluster && (!label.MatchString(o.Namespace) || len(o.Namespace) > longestLabel):
			add("namespace", o.ID(), "%s is in a namespace, and %q is no name of one", drawing.An(o.Kind), o.Namespace)
		}
	}
	for _, o := range c.Outside {
		if _, twice := kindOf[o.Name]; twice || o.Name == "" {
			add("name", o.Name, "who is outside has no name, or one that another has")
		}
		kindOf[o.Name] = ""
	}
	linked := map[string]bool{}
	for _, l := range c.Links {
		at := l.From + " -> " + l.To
		from, okFrom := kindOf[l.From]
		to, okTo := kindOf[l.To]
		if !okFrom || !okTo {
			add("connected", at, "one of its ends isn't in the drawing")
			continue
		}
		linked[l.From], linked[l.To] = true, true
		if l.From == l.To {
			add("connected", at, "it goes back to where it starts")
		}
		if may, set := targets[from]; set && !slices.Contains(may, to) {
			add("direction", at, "%s", wrongWay(from, to, may))
		}
		if from == "" && to != "Ingress" && to != "Service" {
			add("direction", at, "from outside a request comes in through an Ingress or a Service, not at %s", orOutside(to))
		}
	}
	for _, o := range c.Objects {
		if !linked[o.ID()] {
			add("connected", o.ID(), "nothing uses it and it uses nothing")
		}
	}
	for _, o := range c.Outside {
		if !linked[o.Name] {
			add("connected", o.Name, "it has nothing to do with the cluster")
		}
	}
	return out
}

func orOutside(kind string) string {
	if kind == "" {
		return "something outside"
	}
	return drawing.An(kind)
}

func wrongWay(from, to string, may []string) string {
	if len(may) == 0 {
		return fmt.Sprintf("%s is used: the line goes to it, and none goes on to %s", drawing.An(from), orOutside(to))
	}
	return fmt.Sprintf("%s leads to %s, not to %s", drawing.An(from), strings.Join(may, ", "), orOutside(to))
}

// Title is the drawing's title.
func Title(c Cluster) string { return c.Of + " in Kubernetes" }

// namespaces are those of the objects, in their order.
func (c Cluster) namespaces() []string {
	var out []string
	for _, o := range c.Objects {
		if o.Namespace != "" && !slices.Contains(out, o.Namespace) {
			out = append(out, o.Namespace)
		}
	}
	return out
}

// Text is the drawing for who reads text.
func Text(c Cluster, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n", Title(c), version)
	for _, ns := range append([]string{""}, c.namespaces()...) {
		first := true
		for _, o := range c.Objects {
			if o.Namespace != ns {
				continue
			}
			if first && ns == "" {
				b.WriteString("\nIn no namespace\n")
			} else if first {
				fmt.Fprintf(&b, "\nNamespace %s\n", ns)
			}
			first = false
			fmt.Fprintf(&b, "- %s\n", o.ID())
		}
	}
	if len(c.Outside) > 0 {
		b.WriteString("\nOutside the cluster\n")
	}
	for _, o := range c.Outside {
		fmt.Fprintf(&b, "- %s\n", o.Name)
	}
	b.WriteString("\nLinks\n")
	for _, l := range c.Links {
		fmt.Fprintf(&b, "- %s -> %s", l.From, l.To)
		if l.Says != "" {
			fmt.Fprintf(&b, ": %s", l.Says)
		}
		b.WriteString("\n")
	}
	return b.String()
}
