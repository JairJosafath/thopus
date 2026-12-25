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

// Package aws draws what runs in Amazon Web Services as an AWS architecture
// diagram. Its rules and looks, with their source, are in docs/notations/aws.md.
//
// The icons aren't here: AWS lets its customers draw with them, and says
// nothing that lets others pass them on. Who has the package that AWS gives out
// hands it over as a file system; without it the drawing has none, and says so.
package aws

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// The load balancers have rules of their own.
const (
	loadBalancer    = "Application Load Balancer"
	networkBalancer = "Network Load Balancer"
)

// A Place is a kind of group.
type Place string

// The groups of AWS's guidelines that are drawn here.
const (
	Cloud         Place = "AWS Cloud"
	Account       Place = "AWS account"
	Region        Place = "Region"
	Zone          Place = "Availability Zone"
	Network       Place = "Virtual private cloud (VPC)"
	PublicSubnet  Place = "Public subnet"
	PrivateSubnet Place = "Private subnet"
	SecurityGroup Place = "Security group"
	AutoScaling   Place = "Auto Scaling group"
	DataCenter    Place = "Corporate data center"
)

// within is what each group may stand in.
var within = map[Place][]Place{
	Cloud:         {""},
	DataCenter:    {""},
	Account:       {Cloud},
	Region:        {Cloud, Account},
	Network:       {Region},
	Zone:          {Region, Network},
	PublicSubnet:  {Network, Zone},
	PrivateSubnet: {Network, Zone},
	SecurityGroup: {Network, Zone, PublicSubnet, PrivateSubnet, AutoScaling},
	AutoScaling:   {Network, Zone, PublicSubnet, PrivateSubnet},
}

// A Group is a place with things in it. ID names it for those.
type Group struct {
	ID, In string
	Place  Place
	Name   string // its own name, if it has one, as "eu-west-2"
}

// A Service is one use of an AWS service. Service is the name that AWS gives
// it, and Name what it is here.
type Service struct {
	ID, In        string
	Service, Name string
}

// An Outsider uses it, or is used by it.
type Outsider struct {
	Name      string
	Person    bool
	InCluster bool // it is a part of the same software that runs in Kubernetes
}

// A Link goes the way of the request.
type Link struct{ From, To, Says string }

// An Architecture is the drawing.
type Architecture struct {
	Of       string
	Groups   []Group
	Services []Service
	Outside  []Outsider
	Links    []Link
}

// Where a service lives, for those whose place people get wrong: global ones
// are in no Region, regional ones in no VPC, and the rest here in a VPC.
var (
	global = []string{"Amazon CloudFront", "Amazon Route 53", "AWS Identity and Access Management", "AWS Organizations"}
	region = []string{
		"Amazon Simple Storage Service", "Amazon S3", "Amazon Simple Email Service", "Amazon SES", "Amazon Simple Queue Service", "Amazon SQS",
		"Amazon Simple Notification Service", "Amazon SNS", "Amazon DynamoDB", "Amazon EventBridge", "Amazon EventBridge Scheduler",
		"Amazon CloudWatch", "Amazon Cognito", "Amazon API Gateway", "Amazon Elastic Container Registry", "AWS Secrets Manager",
		"AWS Key Management Service", "AWS Step Functions",
	}
	network = []string{"Amazon RDS", "Amazon Aurora", "Amazon EC2", "Amazon ElastiCache", loadBalancer, networkBalancer, "Elastic Load Balancing"}
)

// unnamed are the services that AWS names without itself in front.
var unnamed = []string{"Elastic Load Balancing", loadBalancer, networkBalancer, "NAT gateway", "Internet gateway"}

type checker struct {
	a      Architecture
	groups map[string]Group
	ids    map[string]bool
	found  []drawing.Broken
}

func (c *checker) add(rule, at, format string, args ...any) {
	c.found = append(c.found, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
}

// Check says which rules the drawing breaks.
func Check(a Architecture) []drawing.Broken {
	c := &checker{a: a, groups: map[string]Group{}, ids: map[string]bool{}}
	if a.Of == "" {
		c.add("name", "", "the drawing doesn't say what runs in AWS")
	}
	for _, g := range a.Groups {
		if _, twice := c.groups[g.ID]; twice || g.ID == "" {
			c.add("name", g.ID, "two groups have this id, or it is empty")
		}
		c.groups[g.ID] = g
	}
	for _, g := range a.Groups {
		c.group(g)
	}
	for _, s := range a.Services {
		c.service(s)
	}
	for _, o := range a.Outside {
		if c.ids[o.Name] || o.Name == "" {
			c.add("name", o.Name, "who is outside has no name, or one that another has")
		}
		c.ids[o.Name] = true
	}
	c.links()
	return c.found
}

func (c *checker) group(g Group) {
	may, ok := within[g.Place]
	if !ok {
		c.add("groups", g.ID, "%q is no group of AWS's", g.Place)
		return
	}
	in, there := c.groups[g.In]
	if g.In != "" && !there {
		c.add("groups", g.ID, "it stands in %q, which isn't in the drawing", g.In)
	} else if !slices.Contains(may, in.Place) {
		c.add("groups", g.ID, "%s stands in %s, not in %s", drawing.An(string(g.Place)), places(may), places([]Place{in.Place}))
	}
	if !slices.ContainsFunc(c.a.Services, func(s Service) bool { return c.isIn(s.In, g.ID) }) {
		c.add("groups", g.ID, "nothing stands in this group")
	}
}

func places(all []Place) string {
	var out []string
	for _, p := range all {
		if p == "" {
			out = append(out, "no group")
		} else {
			out = append(out, drawing.An(string(p)))
		}
	}
	return strings.Join(out, " or ")
}

// isIn says whether group in is outer, or stands in it.
func (c *checker) isIn(in, outer string) bool {
	for range len(c.a.Groups) + 1 {
		if in == outer {
			return true
		}
		in = c.groups[in].In
	}
	return false
}

// inPlace says whether a service stands in a group of a kind.
func (c *checker) inPlace(s Service, p Place) bool {
	return slices.ContainsFunc(c.a.Groups, func(g Group) bool { return g.Place == p && c.isIn(s.In, g.ID) })
}

func (c *checker) service(s Service) {
	if c.ids[s.ID] || s.ID == "" {
		c.add("name", s.ID, "two things have this id, or it is empty")
	}
	c.ids[s.ID] = true
	if !strings.HasPrefix(s.Service, "Amazon ") && !strings.HasPrefix(s.Service, "AWS ") && !slices.Contains(unnamed, s.Service) {
		c.add("name", s.ID, "%q isn't how AWS names a service: Amazon or AWS goes first", s.Service)
	}
	if n := len(s.label()); n > mostLines {
		c.add("label", s.ID, "its name takes %d lines; AWS allows %d", n, mostLines)
	}
	if !c.inPlace(s, Cloud) {
		c.add("groups", s.ID, "a service of AWS stands in the AWS Cloud")
		return
	}
	inRegion, inNetwork := c.inPlace(s, Region), c.inPlace(s, Network)
	switch {
	case slices.Contains(global, s.Service) && inRegion:
		c.add("groups", s.ID, "%s is global: it stands in no Region", s.Service)
	case slices.Contains(region, s.Service) && inNetwork:
		c.add("groups", s.ID, "%s runs beside your VPC, not in it", s.Service)
	case slices.Contains(region, s.Service) && !inRegion:
		c.add("groups", s.ID, "%s is of one Region", s.Service)
	case slices.Contains(network, s.Service) && !inNetwork:
		c.add("groups", s.ID, "%s stands in a VPC", s.Service)
	}
}

func (c *checker) links() {
	linked := map[string]bool{}
	for _, l := range c.a.Links {
		at := l.From + " -> " + l.To
		if !c.ids[l.From] || !c.ids[l.To] || l.From == l.To {
			c.add("connected", at, "an arrow goes from one thing in the drawing to another")
			continue
		}
		linked[l.From], linked[l.To] = true, true
	}
	for _, s := range c.a.Services {
		if !linked[s.ID] {
			c.add("connected", s.ID, "nothing uses it and it uses nothing")
		}
	}
	for _, o := range c.a.Outside {
		if !linked[o.Name] {
			c.add("connected", o.Name, "it has nothing to do with the rest")
		}
	}
}

// Title is the drawing's title.
func Title(a Architecture) string { return a.Of + " on AWS" }

func (g Group) title() string {
	if g.Name == "" {
		return string(g.Place)
	}
	return string(g.Place) + ": " + g.Name
}

// Text is the drawing for who reads text.
func Text(a Architecture, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n\n", Title(a), version)
	names := map[string]string{}
	var list func(in, indent string)
	list = func(in, indent string) {
		for _, s := range a.Services {
			if s.In == in {
				names[s.ID] = s.Service
				if s.Name != "" {
					names[s.ID] += ", " + s.Name
				}
				fmt.Fprintf(&b, "%s- %s\n", indent, names[s.ID])
			}
		}
		for _, g := range a.Groups {
			if g.In == in {
				fmt.Fprintf(&b, "%s- %s\n", indent, g.title())
				list(g.ID, indent+"  ")
			}
		}
	}
	list("", "")
	b.WriteString("\nOutside AWS\n")
	for _, o := range a.Outside {
		names[o.Name] = o.Name
		fmt.Fprintf(&b, "- %s", o.Name)
		if o.InCluster {
			b.WriteString(", in Kubernetes")
		}
		b.WriteString("\n")
	}
	b.WriteString("\nLinks\n")
	for _, l := range a.Links {
		fmt.Fprintf(&b, "- %s -> %s", names[l.From], names[l.To])
		if l.Says != "" {
			fmt.Fprintf(&b, ": %s", l.Says)
		}
		b.WriteString("\n")
	}
	return b.String()
}
