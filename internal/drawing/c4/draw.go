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

package c4

import (
	"fmt"
	"slices"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
	"github.com/JairJosafath/thopus/internal/drawing/logos"
)

// The kinds of shapes and texts that are named more than once.
const (
	personKind      = "person"
	systemKind      = "system"
	otherSystemKind = "other system"
	containerKind   = "container"
	webKind         = "web container"
	storeKind       = "store container"
	boundaryKind    = "boundary"
)

// The colours. C4 prescribes none, and asks that they mean the same everywhere
// and survive a black and white printer: so each element says its type too.
var (
	green = drawing.Ink{Name: personKind, Light: "#256b12", Dark: "#86d471"}
	blue  = drawing.Ink{Name: "inside", Light: "#0f5ca8", Dark: "#82bdf7"}
	grey  = drawing.Ink{Name: "outside", Light: "#5b6470", Dark: "#b2bbc7"}
)

const (
	bold     = 30 // the weight of an outline, in tenths
	nameSize = 14
	kindSize = 11
	saysSize = 12
	textRoom = 176 // the widest line in a box
	padding  = 14
	logoSize = 16
)

var arrow = drawing.Look{Stroke: drawing.Soft, Width: 15, Dash: drawing.Dashed, End: drawing.Filled}

// elsewhere fills what isn't ours, so that it differs without colour too.
var elsewhere = drawing.Ink{Name: "elsewhere", Light: "#eceef1", Dark: "#2b313b"}

// Sheet is how a C4 diagram looks here.
var Sheet = drawing.Sheet{
	Legend: true,
	Plain:  []string{"logo"},
	Shapes: map[string]drawing.Look{
		personKind:        {Form: drawing.Person, Fill: drawing.Canvas, Stroke: green, Width: bold, Radius: 24},
		systemKind:        {Form: drawing.Box, Fill: drawing.Canvas, Stroke: blue, Width: bold, Radius: 6},
		otherSystemKind:   {Form: drawing.Box, Fill: elsewhere, Stroke: grey, Width: bold, Radius: 6},
		containerKind:     {Form: drawing.Box, Fill: drawing.Canvas, Stroke: blue, Width: bold, Radius: 6},
		webKind:           {Form: drawing.Browser, Fill: drawing.Canvas, Stroke: blue, Width: bold, Radius: 6},
		storeKind:         {Form: drawing.Cylinder, Fill: drawing.Canvas, Stroke: blue, Width: bold},
		"queue container": {Form: drawing.Pipe, Fill: drawing.Canvas, Stroke: blue, Width: bold},
		boundaryKind:      {Form: drawing.Box, Stroke: blue, Width: 15, Radius: 8},
		"logo":            {Form: drawing.Picture},
	},
	Lines: map[string]drawing.Look{"relation": arrow},
}

var meanings = []drawing.Meaning{
	{personKind, "Person"},
	{systemKind, "Software system in scope"},
	{otherSystemKind, "Other software system"},
	{boundaryKind, "What is in the software system"},
	{containerKind, "Container: an app that runs"},
	{webKind, "Container: a web application"},
	{storeKind, "Container: a data store"},
	{"queue container", "Container: a queue"},
	{"relation", "What one does with the other"},
}

func kindOf(d Diagram, e Element) string {
	switch {
	case e.Kind == Person:
		return personKind
	case e.Kind == System && e.ID == d.System.ID:
		return systemKind
	case e.Kind == System:
		return otherSystemKind
	case e.Form != App:
		return string(e.Form) + " container"
	}
	return containerKind
}

// block is an element's text, broken into lines, and the size it asks for.
type block struct {
	kind       string
	name, says []string
	typed      []string
	logos      []*drawing.Icon
	top        int // the room above the text
	w, h       int
}

func measure(d Diagram, e Element) block {
	b := block{
		kind:  kindOf(d, e),
		name:  drawing.Wrap(e.Name, nameSize, true, textRoom),
		says:  drawing.Wrap(e.Says, saysSize, false, textRoom),
		logos: logos.In(e.Technology + " " + e.Name),
		top:   padding,
	}
	b.typed = drawing.Wrap(kindText(e), kindSize, false, textRoom-len(b.logos)*(logoSize+4))
	switch b.kind {
	case personKind:
		b.top += 40
	case webKind:
		b.top += 14
	case storeKind:
		b.top += 14
	}
	w := max(drawing.Widest(b.name, nameSize, true), drawing.Widest(b.typed, kindSize, false)+len(b.logos)*(logoSize+4), drawing.Widest(b.says, saysSize, false))
	b.w = layout.Up(max(w+2*padding, 180))
	b.h = layout.Up(b.top + b.textHeight() + padding)
	return b
}

func (b block) textHeight() int {
	return len(b.name)*drawing.LineHeight(nameSize) + len(b.typed)*drawing.LineHeight(kindSize) + 4 + len(b.says)*drawing.LineHeight(saysSize)
}

// Draw checks the diagram and makes its file. With anything broken there is no
// file.
func Draw(d Diagram, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(d); len(broken) > 0 {
		return nil, broken, nil
	}
	page, err := Lay(d, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(d, version))
	return file, broken, nil
}

// Lay puts the diagram on a page, checked by nobody yet.
func Lay(d Diagram, version string) (*drawing.Page, error) {
	graph := layout.Graph{Flow: layout.Down}
	blocks := map[string]block{}
	elements := d.Elements
	if d.Level == Context {
		elements = append([]Element{d.System}, elements...)
	} else {
		graph.Groups = []layout.Group{{ID: boundaryKind, Name: layout.NameBelow, Pad: 20, NameH: 40,
			NameW: drawing.TextWidth(d.System.Name, nameSize, true) + 20}}
	}
	for _, e := range elements {
		b := measure(d, e)
		blocks[e.ID] = b
		n := layout.Node{ID: e.ID, W: b.w, H: b.h}
		if e.Kind == Person {
			n.Head = drawing.PersonHead
		}
		if e.Kind == Program {
			n.In = boundaryKind
		}
		// Who starts things stands on top, where the reader starts.
		if e.Kind != Person || receives(d, e.ID) {
			n.Band = 1
		}
		graph.Nodes = append(graph.Nodes, n)
	}
	labels := make([][2][]string, len(d.Relations))
	for i, r := range d.Relations {
		says := drawing.Wrap(r.Says, saysSize, false, 130)
		var tech []string
		if r.Technology != "" {
			tech = drawing.Wrap("["+r.Technology+"]", kindSize, false, 130)
		}
		labels[i] = [2][]string{says, tech}
		graph.Edges = append(graph.Edges, layout.Edge{
			ID: fmt.Sprintf("relation %d", i+1), From: r.From, To: r.To,
			LabelW:    max(drawing.Widest(says, saysSize, false), drawing.Widest(tech, kindSize, false)) + 8,
			LabelH:    len(says)*drawing.LineHeight(saysSize) + len(tech)*drawing.LineHeight(kindSize) + 4,
			StartRoom: drawing.HeadRoom(drawing.NoHead), EndRoom: drawing.HeadRoom(drawing.Filled),
		})
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return nil, fmt.Errorf("the %s: %w", Title(d), err)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: map[Level]string{Context: "c4-context", Container: "c4-container"}[d.Level],
		Title:    Title(d), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d elements and %d relations; the text form names each.", len(d.Elements), len(d.Relations)),
	}}
	if d.Level == Container {
		boundary(b, d, res)
	}
	for _, e := range elements {
		element(b, e, blocks[e.ID], res.Nodes[e.ID])
	}
	for i, r := range d.Relations {
		id := graph.Edges[i].ID
		way := res.Edges[id]
		b.Line("relation", id, r.From, r.To, way.Points).Gaps = []drawing.Rect{way.Label}
		t := drawing.Text{Kind: "label", X: way.Label.Center().X, Anchor: drawing.AtMiddle, Size: saysSize, Ink: drawing.Black}
		y := b.Write(labels[i][0], way.Label.Y+2, t)
		t.Size = kindSize
		b.Write(labels[i][1], y, t)
	}
	b.Explain(meanings)
	b.Dress()
	return b.Page, nil
}

func boundary(b drawing.Builder, d Diagram, res *layout.Result) {
	name := res.Names[boundaryKind]
	b.Frame(boundaryKind, boundaryKind, res.Groups[boundaryKind], "")
	t := drawing.Text{Kind: "name", X: name.X + 12, Anchor: drawing.AtStart, Size: nameSize, Bold: true, Ink: blue, In: boundaryKind}
	y := b.Write([]string{d.System.Name}, name.Y, t)
	t.Size, t.Bold = kindSize, false
	b.Write([]string{"[Software System]"}, y-2, t)
}

func element(b drawing.Builder, e Element, bl block, r drawing.Rect) {
	b.Shape(bl.kind, e.ID, r, "")
	t := drawing.Text{Kind: "text", X: r.Center().X, Anchor: drawing.AtMiddle, Size: nameSize, Bold: true, Ink: Sheet.Shapes[bl.kind].Stroke, In: e.ID}
	y := b.Write(bl.name, r.Y+bl.top+(r.H-bl.top-padding-bl.textHeight())/2, t)
	// The products' logos stand before their names.
	room := len(bl.logos) * (logoSize + 4)
	x := t.X - (drawing.TextWidth(bl.typed[0], kindSize, false)+room)/2
	for i, logo := range bl.logos {
		b.Picture("logo", fmt.Sprintf("%s logo %d", e.ID, i+1), drawing.Rect{X: x + i*(logoSize+4), Y: y - 1, W: logoSize, H: logoSize}, e.ID, logo)
	}
	t.Size, t.Bold, t.X = kindSize, false, t.X+room/2
	y = b.Write(bl.typed, y, t)
	t.Size, t.X = saysSize, r.Center().X
	b.Write(bl.says, y+4, t)
}

func receives(d Diagram, id string) bool {
	return slices.ContainsFunc(d.Relations, func(r Relation) bool { return r.To == id })
}
