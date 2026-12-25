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

package erd

import (
	"fmt"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

// The kinds of shapes and texts that are named more than once.
const (
	nameKind = "name"
)

const (
	nameSize = 13
	rowSize  = 12
	rowRoom  = 20
	gap      = 10
	headRoom = 30 // the bar with the entity's name
)

var header = drawing.Ink{Name: "header", Light: "#dfe6f0", Dark: "#2c3a4f"}

// Sheet is how an entity-relationship diagram looks here.
var Sheet = drawing.Sheet{
	Legend: true,
	Ends:   true,
	Plain:  []string{"entity", nameKind, "key column", "keys end"},
	Shapes: map[string]drawing.Look{
		"entity":     {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15},
		nameKind:     {Form: drawing.Box, Fill: header, Stroke: drawing.Black, Width: 15},
		"key column": {Form: drawing.Rule, Stroke: drawing.Black, Width: 10},
		"keys end":   {Form: drawing.Rule, Stroke: drawing.Black, Width: 10},
	},
	Lines: lines(),
}

// lines has a kind for each pair of ends, solid for an identifying relation
// and dashed for another.
func lines() map[string]drawing.Look {
	out := map[string]drawing.Look{}
	for from, start := range heads {
		for to, end := range heads {
			look := drawing.Look{Stroke: drawing.Black, Width: 13, Start: start, End: end}
			out[lineKind(from, to, true)] = look
			look.Dash = drawing.Dashed
			out[lineKind(from, to, false)] = look
		}
	}
	return out
}

func lineKind(from, to Many, identifying bool) string {
	if identifying {
		return fmt.Sprintf("identifying, %s to %s", from, to)
	}
	return fmt.Sprintf("%s to %s", from, to)
}

// widths are the columns of one entity: the keys, the names, the types.
func widths(e Entity) (keys, names, types int) {
	for _, a := range e.Attributes {
		keys = max(keys, drawing.TextWidth(a.marks(), rowSize, true))
		names = max(names, drawing.TextWidth(a.Name, rowSize, a.Primary))
		types = max(types, drawing.TextWidth(typed(a), rowSize, false))
	}
	return keys + 2*gap, names, types
}

func typed(a Attribute) string {
	if a.Optional {
		return a.Type + ", optional"
	}
	return a.Type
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
	graph := layout.Graph{Flow: layout.Right, Gutter: 80}
	for _, e := range d.Entities {
		keys, names, types := widths(e)
		graph.Nodes = append(graph.Nodes, layout.Node{
			ID: e.Name,
			W:  layout.Up(max(keys+names+types+3*gap, drawing.TextWidth(e.Name, nameSize, true)+2*gap)),
			H:  layout.Up(headRoom + len(e.Attributes)*rowRoom + 8),
		})
	}
	room := drawing.HeadRoom(drawing.OneOnly)
	for i, r := range d.Relations {
		graph.Edges = append(graph.Edges, layout.Edge{
			ID: fmt.Sprintf("relation %d", i+1), From: r.From, To: r.To,
			LabelW: drawing.TextWidth(r.Says, rowSize, false) + 8, LabelH: 20,
			StartRoom: room, EndRoom: room,
		})
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return nil, fmt.Errorf("the %s: %w", Title(d), err)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "erd", Title: Title(d), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d entities and %d relations; the text form names each.", len(d.Entities), len(d.Relations)),
	}}
	for _, e := range d.Entities {
		entity(b, e, res.Nodes[e.Name])
	}
	for i, r := range d.Relations {
		id := graph.Edges[i].ID
		way := res.Edges[id]
		l := b.Line(lineKind(r.FromMany, r.ToMany, d.identifying(r)), id, r.From, r.To, way.Points)
		l.Gaps = []drawing.Rect{way.Label}
		b.Write([]string{r.Says}, way.Label.Y+2, drawing.Text{Kind: "label", X: way.Label.Center().X, Anchor: drawing.AtMiddle, Size: rowSize, Ink: drawing.Black})
	}
	legend(b, d)
	b.Dress()
	return b.Page, nil
}

func entity(b drawing.Builder, e Entity, r drawing.Rect) {
	b.Shape("entity", e.Name, r, "")
	b.Shape(nameKind, e.Name+" name", drawing.Rect{X: r.X, Y: r.Y, W: r.W, H: headRoom}, e.Name)
	b.Write([]string{e.Name}, r.Y+7, drawing.Text{Kind: nameKind, X: r.Center().X, Anchor: drawing.AtMiddle, Size: nameSize, Bold: true, Ink: drawing.Black, In: e.Name + " name"})
	keys, names, _ := widths(e)
	b.Shape("key column", e.Name+" keys", drawing.Rect{X: r.X + keys, Y: r.Y + headRoom, H: r.H - headRoom}, e.Name)
	y := r.Y + headRoom + 4
	for i, a := range e.Attributes {
		if i > 0 && e.Attributes[i-1].Primary && !a.Primary {
			b.Shape("keys end", e.Name+" keys end", drawing.Rect{X: r.X, Y: y, W: r.W}, e.Name)
		}
		put := func(x int, s string, bold bool) {
			if s != "" {
				b.Write([]string{s}, y+3, drawing.Text{Kind: "column", X: x, Anchor: drawing.AtStart, Size: rowSize, Bold: bold, Ink: drawing.Black, In: e.Name})
			}
		}
		put(r.X+gap, a.marks(), true)
		put(r.X+keys+gap, a.Name, a.Primary)
		put(r.X+keys+names+2*gap, typed(a), false)
		y += rowRoom
	}
}

// legend explains the ends one by one and not each pair of them, and then
// names the pairs that the drawing has.
func legend(b drawing.Builder, d Diagram) {
	b.Notes = append(b.Notes, "PK: primary key. FK: foreign key. UK: unique. Optional: it may be empty.")
	ends, solid, dashed := map[Many]bool{}, false, false
	for _, r := range d.Relations {
		ends[r.FromMany], ends[r.ToMany] = true, true
		if d.identifying(r) {
			solid = true
		} else {
			dashed = true
		}
	}
	line := func(end drawing.Head, dash drawing.Dash, says string) {
		b.Legend = append(b.Legend, drawing.Key{Says: says, Line: true,
			Look: drawing.Look{Stroke: drawing.Black, Width: 13, Dash: dash, End: end}})
	}
	for _, m := range []Many{One, ZeroOrOne, OneOrMany, ZeroOrMany} {
		if ends[m] {
			line(heads[m], drawing.Solid, string(m))
		}
	}
	if solid {
		line(drawing.NoHead, drawing.Solid, "identifying: its key is part of the key")
	}
	if dashed {
		line(drawing.NoHead, drawing.Dashed, "non-identifying")
	}
}
