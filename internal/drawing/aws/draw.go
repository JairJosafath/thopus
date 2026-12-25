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

package aws

import (
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"sync"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/icons"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

const (
	iconSize  = 64 // as in the package; an icon is never made larger or smaller
	smallIcon = 48
	room      = 80 // the square around an icon that the arrows touch
	cornerOf  = 32
	labelSize = 12
	labelWide = 150
	saysWide  = 110
	mostLines = 2
)

// The colours of AWS's groups, and lighter ones for a dark page.
var (
	squid  = drawing.Ink{Name: "squid", Light: "#232f3e", Dark: "#d5dbdb"}
	teal   = drawing.Ink{Name: "teal", Light: "#007a7a", Dark: "#2fc4bd"}
	purple = drawing.Ink{Name: "purple", Light: "#8c4fff", Dark: "#b08aff"}
	green  = drawing.Ink{Name: "green", Light: "#5a8a12", Dark: "#9cce4a"}
	red    = drawing.Ink{Name: "red", Light: "#dd344c", Dark: "#ff7488"}
	orange = drawing.Ink{Name: "orange", Light: "#c2560c", Dark: "#f59a56"}
	pink   = drawing.Ink{Name: "pink", Light: "#d3207a", Dark: "#ff7ab8"}
	grey   = drawing.Ink{Name: "slate", Light: "#5f6b7a", Dark: "#aab4c0"}
)

func frame(ink drawing.Ink, dash drawing.Dash) drawing.Look {
	return drawing.Look{Form: drawing.Box, Stroke: ink, Width: 15, Dash: dash}
}

// Sheet is how an AWS diagram looks. Its groups say their names, so there is no
// legend.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		string(Cloud):         frame(squid, drawing.Solid),
		string(Account):       frame(pink, drawing.Solid),
		string(Region):        frame(teal, drawing.Dotted),
		string(Zone):          frame(teal, drawing.Dashed),
		string(Network):       frame(purple, drawing.Solid),
		string(PublicSubnet):  frame(green, drawing.Solid),
		string(PrivateSubnet): frame(teal, drawing.Solid),
		string(SecurityGroup): frame(red, drawing.Solid),
		string(AutoScaling):   frame(orange, drawing.Dashed),
		string(DataCenter):    frame(grey, drawing.Solid),
		"corner":              {Form: drawing.Picture},
		"symbol":              {Form: drawing.NoOutline},
		"icon":                {Form: drawing.Picture},
		"no icon":             {Form: drawing.Box, Fill: drawing.Canvas, Stroke: squid, Width: 15},
		"person":              {Form: drawing.Figure, Stroke: squid, Width: 20},
		"name":                {Form: drawing.NoOutline},
	},
	Lines: map[string]drawing.Look{
		"link": {Stroke: drawing.Black, Width: 13, End: drawing.Open},
	},
}

// corners are the icons of the groups that have one.
var corners = map[Place]string{
	Cloud: "AWS-Cloud-logo", Account: "AWS-Account", Region: "Region", Network: "Virtual-private-cloud-VPC", PublicSubnet: "Public-subnet",
	PrivateSubnet: "Private-subnet", AutoScaling: "Auto-Scaling-group", DataCenter: "Corporate-data-center",
}

// Icons are AWS's icons, by the names of the files in its package.
type Icons struct {
	files   map[string][]byte
	release string
}

//go:embed files/*.svg
var files embed.FS

// bundled are the icons in thopus, as files/README.md says: unchanged from the
// package of this release.
var bundled = sync.OnceValue(func() *Icons {
	out := &Icons{files: map[string][]byte{}, release: "2026-07-31"}
	all, err := files.ReadDir("files")
	for _, f := range all {
		var b []byte
		if b, err = files.ReadFile("files/" + f.Name()); err != nil {
			break
		}
		out.files[strings.TrimSuffix(f.Name(), ".svg")] = b
	}
	if err != nil {
		panic(err) // they are embedded: a test reads each
	}
	return out
})

var dated = regexp.MustCompile(`Architecture-Service-Icons_(\d{2})(\d{2})(\d{4})`)

// ReadIcons reads the package that AWS gives out, unpacked, for who wants other
// services or another release than the icons here. It keeps the sizes that are
// drawn.
func ReadIcons(dir fs.FS) (*Icons, error) {
	out := &Icons{files: map[string][]byte{}}
	err := fs.WalkDir(dir, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(path, "__MACOSX") {
			return err
		}
		name, ok := strings.CutSuffix(d.Name(), ".svg")
		if !ok || !strings.Contains(name, "_64") && !strings.Contains(name, "_48") && !strings.Contains(name, "_32") {
			return nil
		}
		if m := dated.FindStringSubmatch(path); m != nil {
			out.release = m[3] + "-" + m[1] + "-" + m[2]
		}
		b, err := fs.ReadFile(dir, path)
		out.files[name] = b
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("the AWS icons: %w", err)
	}
	if out.release == "" {
		return nil, fmt.Errorf("this isn't the package of AWS Architecture Icons: %w", fs.ErrNotExist)
	}
	return out, nil
}

// find gives an icon and its size, or nil when the package has none.
func (i *Icons) find(name string, light, dark string) *drawing.Icon {
	if i.files[name+light] == nil {
		return nil
	}
	return &drawing.Icon{Name: name, SVG: i.files[name+light], Dark: i.files[name+dark]}
}

// general are the names of services whose file is called something else.
var general = map[string]string{ //nolint:gosec // the names of services and files, not a credential
	"Amazon S3": "Amazon-Simple-Storage-Service", "Amazon SES": "Amazon-Simple-Email-Service", "Amazon SQS": "Amazon-Simple-Queue-Service",
	"Amazon SNS": "Amazon-Simple-Notification-Service", "Amazon ECS": "Amazon-Elastic-Container-Service", "Amazon EKS": "Amazon-Elastic-Kubernetes-Service",
	loadBalancer: "Elastic-Load-Balancing_Application-Load-Balancer", networkBalancer: "Elastic-Load-Balancing_Network-Load-Balancer",
	"Amazon EventBridge Scheduler": "Amazon-EventBridge_Scheduler", "AWS Security Token Service": "AWS-Identity-Access-Management_AWS-STS",
	"NAT gateway": "Amazon-VPC_NAT-Gateway", "Internet gateway": "Amazon-VPC_Internet-Gateway",
}

func (i *Icons) service(name string) (*drawing.Icon, int) {
	file := strings.ReplaceAll(name, " ", "-")
	if g, ok := general[name]; ok {
		file = g
	}
	if icon := i.find("Arch_"+file, "_64", "_64_Dark"); icon != nil {
		return icon, iconSize
	}
	return i.find("Res_"+file, "_48", "_48_Dark"), smallIcon
}

// service is the service's name alone.
func (s Service) service() []string {
	return drawing.Wrap(s.Service, labelSize, s.Name != "", labelWide)
}

// label is the service's name, and under it what it is here.
func (s Service) label() []string {
	lines := s.service()
	if s.Name != "" {
		lines = append(lines, drawing.Wrap(s.Name, labelSize, false, labelWide)...)
	}
	return lines
}

// short is what stands in the box of a service without its icon.
func (s Service) short() string {
	return strings.TrimPrefix(strings.TrimPrefix(s.Service, "Amazon "), "AWS ")
}

// Draw checks the architecture and makes its file. The icons are those in
// thopus, unless a set is given; a service without one is a box. With anything
// broken there is no file.
func Draw(a Architecture, set *Icons, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(a); len(broken) > 0 {
		return nil, broken, nil
	}
	page, err := Lay(a, set, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(a, version))
	return file, broken, nil
}

// Lay puts the architecture on a page, checked by nobody yet.
func Lay(a Architecture, set *Icons, version string) (*drawing.Page, error) {
	if set == nil {
		set = bundled()
	}
	graph := layout.Graph{Flow: layout.Right, Beside: true, Gutter: 60}
	groups := make([]icons.Group, 0, len(a.Groups))
	for _, g := range a.Groups {
		one := icons.Group{ID: "group " + g.ID, Kind: string(g.Place), Name: g.title(), Size: cornerOf}
		if g.In != "" {
			one.In = "group " + g.In
		}
		if c, ok := corners[g.Place]; ok {
			one.Icon = set.find(c, "_32", "_32_Dark")
		}
		groups = append(groups, one)
		graph.Groups = append(graph.Groups, one.Layout())
	}
	items := make([]icons.Item, 0, len(a.Outside)+len(a.Services))
	missing := false
	for _, o := range a.Outside {
		i := icons.Item{ID: o.Name, Size: smallIcon, Room: room, Name: drawing.Wrap(o.Name, labelSize, false, labelWide), Short: "not AWS", Plain: true}
		if o.Person {
			i.Person = true
			i.Icon = set.find("Res_User", "_48_Light", "_48_Dark")
		}
		if o.InCluster {
			i.Short = "in the cluster"
		}
		items = append(items, i)
	}
	for _, s := range a.Services {
		i := icons.Item{ID: s.ID, Room: room, Size: iconSize, Name: s.label(), Short: s.short(), More: len(s.service()) - 1}
		if s.In != "" {
			i.In = "group " + s.In
		}
		if icon, size := set.service(s.Service); icon != nil {
			i.Icon, i.Size = icon, size
		} else {
			missing = true
		}
		items = append(items, i)
	}
	for _, i := range items {
		graph.Nodes = append(graph.Nodes, i.Node())
	}
	links := make([]icons.Link, 0, len(a.Links))
	for n, l := range a.Links {
		link := icons.Link{Kind: "link", ID: fmt.Sprintf("link %d", n+1), From: l.From, To: l.To, Says: drawing.Wrap(l.Says, labelSize, false, saysWide)}
		links = append(links, link)
		graph.Edges = append(graph.Edges, link.Edge())
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Title(a), err)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "aws", Title: Title(a), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d services and %d links; the text form names each.", len(a.Services), len(a.Links)),
	}}
	for _, g := range groups {
		g.Draw(b, res)
	}
	for _, i := range items {
		i.Draw(b, res.Nodes[i.ID])
	}
	for _, l := range links {
		l.Draw(b, res)
	}
	b.Notes = append(b.Notes, "Icons: Amazon Web Services, AWS Architecture Icons of "+set.release+", CC BY-ND 2.0, unchanged.")
	if missing {
		b.Notes = append(b.Notes, "A service in a plain box has no icon here.")
	}
	b.Dress()
	return b.Page, nil
}
