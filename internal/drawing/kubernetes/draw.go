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

package kubernetes

import (
	"embed"
	"fmt"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/icons"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

//go:embed files/*.svg
var files embed.FS

const (
	iconSize  = 60
	nameWide  = 150
	labelWide = 110
	corner    = 26
)

// blue is the community's own.
var blue = drawing.Ink{Name: "kubernetes", Light: "#326ce5", Dark: "#7ba4f4"}

// Sheet is how the drawing looks. The icons say their kind in letters, so
// there is no legend.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		clusterKind: {Form: drawing.Box, Stroke: blue, Width: 25, Radius: 12},
		"namespace": {Form: drawing.Box, Stroke: blue, Width: 15, Dash: drawing.Dashed, Radius: 8},
		"corner":    {Form: drawing.Picture},
		"symbol":    {Form: drawing.NoOutline},
		"icon":      {Form: drawing.Picture},
		"no icon":   {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Soft, Width: 15, Radius: 6},
		"name":      {Form: drawing.NoOutline},
	},
	Lines: map[string]drawing.Look{
		"link": {Stroke: drawing.Black, Width: 13, End: drawing.Filled},
	},
}

func icon(name string) *drawing.Icon {
	b, err := files.ReadFile("files/" + name + ".svg")
	if err != nil {
		panic(err) // the file is embedded: a test reads each
	}
	return &drawing.Icon{Name: name, SVG: b}
}

// Draw checks the cluster and makes its file. With anything broken there is no
// file.
func Draw(c Cluster, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(c); len(broken) > 0 {
		return nil, broken, nil
	}
	page, err := Lay(c, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(c, version))
	return file, broken, nil
}

// Lay puts the cluster on a page, checked by nobody yet.
func Lay(c Cluster, version string) (*drawing.Page, error) {
	graph := layout.Graph{Flow: layout.Right, Beside: true, Gutter: 60}
	spaces := c.namespaces()
	groups := make([]icons.Group, 0, 1+len(spaces))
	groups = append(groups, icons.Group{ID: clusterKind, Kind: clusterKind, Name: "Kubernetes cluster", Icon: icon("logo"), Size: corner, Inset: 8})
	for _, ns := range spaces {
		groups = append(groups, icons.Group{ID: "namespace " + ns, In: clusterKind, Kind: "namespace", Name: "Namespace: " + ns, Icon: icon("ns"), Size: corner, Inset: 8})
	}
	for _, g := range groups {
		graph.Groups = append(graph.Groups, g.Layout())
	}
	items := make([]icons.Item, 0, len(c.Outside)+len(c.Objects))
	for _, o := range c.Outside {
		i := icons.Item{ID: o.Name, Size: iconSize, Room: iconSize, Name: drawing.Wrap(o.Name, 12, false, nameWide), Short: "not here", Plain: true}
		if o.Person {
			i.Icon = icon("user")
		}
		if o.OnAWS {
			i.Short = "on AWS"
		}
		items = append(items, i)
	}
	for _, o := range c.Objects {
		in := clusterKind
		if o.Namespace != "" {
			in = "namespace " + o.Namespace
		}
		items = append(items, icons.Item{ID: o.ID(), In: in, Icon: icon(kinds[o.Kind].icon), Size: iconSize, Room: iconSize, Name: []string{o.Name, o.Kind}})
	}
	for _, i := range items {
		graph.Nodes = append(graph.Nodes, i.Node())
	}
	links := make([]icons.Link, 0, len(c.Links))
	for n, l := range c.Links {
		link := icons.Link{Kind: "link", ID: fmt.Sprintf("link %d", n+1), From: l.From, To: l.To, Says: drawing.Wrap(l.Says, 12, false, labelWide)}
		links = append(links, link)
		graph.Edges = append(graph.Edges, link.Edge())
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Title(c), err)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "kubernetes", Title: Title(c), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d objects and %d links; the text form names each.", len(c.Objects), len(c.Links)),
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
	b.Notes = []string{"Icons: the Kubernetes community, CC BY 4.0, unchanged."}
	b.Dress()
	return b.Page, nil
}
