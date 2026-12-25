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

// The kinds that more than one rule speaks of, and the frame around them all.
const (
	clusterKind      = "cluster"
	daemonSet        = "DaemonSet"
	deployment       = "Deployment"
	ingress          = "Ingress"
	job              = "Job"
	persistentVolume = "PersistentVolume"
	pod              = "Pod"
	replicaSet       = "ReplicaSet"
	service          = "Service"
	statefulSet      = "StatefulSet"
)

// A kind is a Kubernetes kind, with its icon.
type kind struct {
	icon    string
	cluster bool // it is in no namespace
}

var kinds = map[string]kind{
	"ConfigMap":               {icon: "cm"},
	"CronJob":                 {icon: "cronjob"},
	daemonSet:                 {icon: "ds"},
	deployment:                {icon: "deploy"},
	"HorizontalPodAutoscaler": {icon: "hpa"},
	ingress:                   {icon: "ing"},
	job:                       {icon: "job"},
	"NetworkPolicy":           {icon: "netpol"},
	"Node":                    {icon: "node", cluster: true},
	persistentVolume:          {icon: "pv", cluster: true},
	"PersistentVolumeClaim":   {icon: "pvc"},
	pod:                       {icon: "pod"},
	replicaSet:                {icon: "rs"},
	"Secret":                  {icon: "secret"},
	service:                   {icon: "svc"},
	"ServiceAccount":          {icon: "sa"},
	statefulSet:               {icon: "sts"},
}

var workloads = []string{"CronJob", daemonSet, deployment, job, pod, replicaSet, statefulSet}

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
	OnAWS  bool // it is a part of the same software that runs on AWS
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
	ingress:                   {service},
	service:                   {deployment, statefulSet, daemonSet, replicaSet, pod, job},
	"HorizontalPodAutoscaler": {deployment, statefulSet, replicaSet},
	"PersistentVolumeClaim":   {persistentVolume},
	"NetworkPolicy":           workloads,
	"ConfigMap":               {},
	"Secret":                  {},
	persistentVolume:          {},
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
		if !name.MatchString(o.Name) || len(o.Name) > longestName || o.Kind == service && (!label.MatchString(o.Name) || len(o.Name) > longestLabel) {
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
	return append(out, c.checkLinks(kindOf)...)
}

// checkLinks says what is wrong with the lines, given the kind of each name;
// who is outside has none.
func (c Cluster) checkLinks(kindOf map[string]string) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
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
		if from == "" && to != ingress && to != service {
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
		fmt.Fprintf(&b, "- %s", o.Name)
		if o.OnAWS {
			b.WriteString(", on AWS")
		}
		b.WriteString("\n")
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
