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

package uml

import (
	"fmt"
	"slices"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

// The kinds of shapes and texts that are named more than once.
const (
	frameKind   = "frame"
	headingKind = "heading"
)

const (
	stateSize = 13
	labelSize = 12
	labelRoom = 130
	tabHeight = 26
)

// Sheet is how a state machine diagram looks. UML asks for no legend.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		frameKind:   {Form: drawing.Box, Stroke: drawing.Black, Width: 12},
		headingKind: {Form: drawing.Tab, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 12},
		"state":     {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15, Radius: 12},
		"start":     {Form: drawing.Circle, Fill: drawing.Black},
		"end":       {Form: drawing.Circle, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15},
		"end dot":   {Form: drawing.Circle, Fill: drawing.Black},
	},
	Lines: map[string]drawing.Look{
		"transition": {Stroke: drawing.Black, Width: 13, End: drawing.Open},
	},
}

// Draw checks the machine and makes its file. With anything broken there is no
// file.
func Draw(m Machine, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(m); len(broken) > 0 {
		return nil, broken, nil
	}
	page, err := Lay(m, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(m, version))
	return file, broken, nil
}

// Lay puts the machine on a page, checked by nobody yet.
func Lay(m Machine, version string) (*drawing.Page, error) {
	graph := layout.Graph{Flow: layout.Down, Beside: true}
	heading := "stm " + m.Of
	graph.Groups = []layout.Group{{ID: frameKind, Pad: 40, Closed: true, Name: layout.NameOnTop, NameH: 30, NameW: drawing.TextWidth(heading, stateSize, true) + 30}}
	uses := func(name string) bool {
		return slices.ContainsFunc(m.Transitions, func(t Transition) bool { return t.From == name || t.To == name })
	}
	if uses(Start) {
		graph.Nodes = append(graph.Nodes, layout.Node{ID: Start, W: 20, H: 20, In: frameKind, Middles: true})
	}
	for _, s := range m.States {
		graph.Nodes = append(graph.Nodes, layout.Node{ID: s, W: layout.Up(max(drawing.TextWidth(s, stateSize, true)+32, 100)), H: 40, In: frameKind})
	}
	if uses(End) {
		graph.Nodes = append(graph.Nodes, layout.Node{ID: End, W: 20, H: 20, In: frameKind, Middles: true})
	}
	labels := make([][]string, len(m.Transitions))
	for i, t := range m.Transitions {
		labels[i] = drawing.Wrap(t.Label(), labelSize, false, labelRoom)
		e := layout.Edge{ID: fmt.Sprintf("transition %d", i+1), From: t.From, To: t.To, StartRoom: 20, EndRoom: 20}
		if len(labels[i]) > 0 {
			e.LabelW, e.LabelH = drawing.Widest(labels[i], labelSize, false)+4, len(labels[i])*drawing.LineHeight(labelSize)+2
		}
		graph.Edges = append(graph.Edges, e)
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return nil, fmt.Errorf("the %s: %w", Title(m), err)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "uml-states", Title: Title(m), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d states and %d transitions; the text form names each.", len(m.States), len(m.Transitions)),
	}}
	frame := res.Groups[frameKind]
	b.Frame(frameKind, frameKind, frame, "")
	b.Shape(headingKind, headingKind, drawing.Rect{X: frame.X, Y: frame.Y, W: drawing.TextWidth(heading, stateSize, true) + 24, H: tabHeight}, frameKind)
	b.Write([]string{heading}, frame.Y+5, drawing.Text{Kind: headingKind, X: frame.X + 8, Anchor: drawing.AtStart, Size: stateSize, Bold: true, Ink: drawing.Black, In: headingKind})
	for _, n := range graph.Nodes {
		r := res.Nodes[n.ID]
		switch n.ID {
		case Start:
			b.Shape("start", Start, r, "")
		case End:
			b.Shape("end", End, r, "")
			b.Shape("end dot", "end dot", r.Grow(-4), End)
		default:
			b.Shape("state", n.ID, r, "")
			b.Write([]string{n.ID}, r.Center().Y-stateSize*6/10, drawing.Text{Kind: "state", X: r.Center().X, Anchor: drawing.AtMiddle, Size: stateSize, Bold: true, Ink: drawing.Black, In: n.ID})
		}
	}
	for i, t := range m.Transitions {
		id := graph.Edges[i].ID
		way := res.Edges[id]
		b.Line("transition", id, t.From, t.To, way.Points)
		if len(labels[i]) > 0 {
			b.Write(labels[i], way.Label.Y, way.Side(drawing.Text{Kind: "label", Size: labelSize, Ink: drawing.Black}))
		}
	}
	b.Dress()
	return b.Page, nil
}
