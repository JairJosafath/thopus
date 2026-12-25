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

package bpmn

import (
	"fmt"
	"sync"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

const (
	nameSize  = 12
	labelSize = 11
	laneSize  = 13
	event     = 40
	taskWide  = 120
	taskHigh  = 80
	strip     = 30 // the room for the name of a pool or a lane
	outsideH  = 60
	splits    = 8 // the ways to put who is outside above or below
)

var (
	thin  = 15 // tenths of a pixel
	thick = 40
)

// Sheet is how BPMN looks: black lines on white, with the weights and marks
// that the specification asks for. It asks for no legend.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		"pool":                    {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		"pool name":               {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		"lane":                    {Form: drawing.Box, Stroke: drawing.Black, Width: thin},
		"closed pool":             {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		string(Start):             {Form: drawing.Circle, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		string(Catch):             {Form: drawing.Circle, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin, Double: true},
		string(End):               {Form: drawing.Circle, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thick},
		string(Task):              {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin, Radius: 10},
		string(UserTask):          {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin, Radius: 10},
		string(ServiceTask):       {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin, Radius: 10},
		string(Exclusive):         {Form: drawing.Diamond, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		string(Parallel):          {Form: drawing.Diamond, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		string(EventBased):        {Form: drawing.Diamond, Fill: drawing.Canvas, Stroke: drawing.Black, Width: thin},
		"user mark":               {Form: drawing.Figure, Stroke: drawing.Black, Width: 12},
		"service mark":            {Form: drawing.Gears, Stroke: drawing.Black, Width: 14},
		"message mark":            {Form: drawing.Envelope, Stroke: drawing.Black, Width: 12},
		"timer mark":              {Form: drawing.Clock, Stroke: drawing.Black, Width: 12},
		"exclusive mark":          {Form: drawing.Cross, Stroke: drawing.Black, Width: 30},
		"parallel mark":           {Form: drawing.Plus, Stroke: drawing.Black, Width: 30},
		"event-based mark":        {Form: drawing.Circle, Stroke: drawing.Black, Width: 10, Double: true},
		"event-based mark within": {Form: drawing.Pentagon, Stroke: drawing.Black, Width: 10},
	},
	Lines: map[string]drawing.Look{
		"sequence flow": {Stroke: drawing.Black, Width: thin, End: drawing.Filled},
		"default flow":  {Stroke: drawing.Black, Width: thin, Start: drawing.Slash, End: drawing.Filled},
		"message flow":  {Stroke: drawing.Black, Width: 13, Dash: drawing.Dashed, Start: drawing.RingHead, End: drawing.Hollow},
	},
}

// Draw checks the process and makes its file. With anything broken there is no
// file.
func Draw(p Process, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(p); len(broken) > 0 {
		return nil, broken, nil
	}
	page, err := Lay(p, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(p, version))
	return file, broken, nil
}

// Lay puts the process on a page, checked by nobody yet. It tries who is
// outside above and below, and keeps what reads best.
func Lay(p Process, version string) (*drawing.Page, error) {
	type try struct {
		res *layout.Result
		err error
	}
	tries := make([]try, min(1<<len(p.Outside), splits))
	var all sync.WaitGroup
	for split := range tries {
		all.Go(func() { tries[split].res, tries[split].err = layout.Arrange(p.graph(split)) })
	}
	all.Wait()
	var best *layout.Result
	for _, t := range tries {
		if t.err == nil && (best == nil || t.res.Score < best.Score) {
			best = t.res
		}
	}
	if best == nil {
		return nil, fmt.Errorf("the %s: %w", Title(p), tries[0].err)
	}
	return p.page(best, version), nil
}

func (n Node) wrapped() []string {
	if isTask(n.Kind) {
		return drawing.Wrap(n.Name, nameSize, false, taskWide-16)
	}
	return drawing.Wrap(n.Name, labelSize, false, 100)
}

// graph is the process as boxes and lines. The bits of split say who of those
// outside stands below.
func (p Process) graph(split int) layout.Graph {
	g := layout.Graph{Flow: layout.Right, Beside: true, NearStart: true, Gutter: 50}
	g.Groups = []layout.Group{{ID: "pool", Name: layout.NameAtLeft, NameW: strip, NameH: drawing.TextWidth(p.Name, laneSize, true)}}
	above := 0
	for i := range p.Outside {
		if split>>i&1 == 0 {
			above++
		}
	}
	up, down := 0, above+len(p.Lanes)
	for i, o := range p.Outside {
		n := layout.Node{ID: "outside " + o, W: 200, H: outsideH, Wide: true, Band: up}
		if split>>i&1 == 1 {
			n.Band = down
			down++
		} else {
			up++
		}
		g.Nodes = append(g.Nodes, n)
	}
	band := map[string]int{}
	for i, l := range p.Lanes {
		band[l] = above + i
		g.Groups = append(g.Groups, layout.Group{ID: "lane " + l, In: "pool", Name: layout.NameAtLeft, NameW: strip,
			NameH: drawing.TextWidth(l, laneSize, false), Pad: 40, Lane: true, Band: above + i})
	}
	for _, n := range p.Nodes {
		node := layout.Node{ID: n.ID, W: event, H: event, In: "lane " + n.Lane, Band: band[n.Lane], Middles: true, Diamond: isGateway(n.Kind)}
		if lines := n.wrapped(); isTask(n.Kind) {
			node.W, node.H, node.Middles = taskWide, taskHigh, false
			node.W = max(node.W, layout.Up(drawing.Widest(lines, nameSize, false)+16))
		} else if len(lines) > 0 {
			node.NameW, node.NameH = drawing.Widest(lines, labelSize, false), len(lines)*drawing.LineHeight(labelSize)
		}
		g.Nodes = append(g.Nodes, node)
	}
	for i, f := range p.Flows {
		g.Edges = append(g.Edges, labelled(layout.Edge{ID: fmt.Sprintf("flow %d", i+1), From: f.From, To: f.To, StartRoom: 20, EndRoom: 20}, f.Says))
	}
	for i, m := range p.Messages {
		g.Edges = append(g.Edges, labelled(layout.Edge{ID: fmt.Sprintf("message %d", i+1), From: p.end(m.From), To: p.end(m.To),
			StartRoom: 20, EndRoom: 20, Loose: true}, m.Says))
	}
	return g
}

func labelled(e layout.Edge, says string) layout.Edge {
	if says != "" {
		lines := drawing.Wrap(says, labelSize, false, 100)
		e.LabelW, e.LabelH = drawing.Widest(lines, labelSize, false)+2, len(lines)*drawing.LineHeight(labelSize)
	}
	return e
}

// end is the box a message goes to: who is outside has a name that no node may
// have by accident.
func (p Process) end(id string) string {
	for _, n := range p.Nodes {
		if n.ID == id {
			return id
		}
	}
	return "outside " + id
}

func (p Process) page(res *layout.Result, version string) *drawing.Page {
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "bpmn", Title: Title(p), Version: version, W: res.W, H: res.H,
		Summary: fmt.Sprintf("%d lanes, %d symbols and %d messages; the text form names each.", len(p.Lanes), len(p.Nodes), len(p.Messages)),
	}}
	pool := res.Groups["pool"]
	b.Frame("pool", "pool", pool, "")
	upright := func(s string, bold bool, r drawing.Rect, in string) {
		b.Page.Texts = append(b.Page.Texts, drawing.Text{Kind: "name", S: s, X: r.X + strip/2 + 4, Y: r.Center().Y,
			Anchor: drawing.AtMiddle, Size: laneSize, Bold: bold, Ink: drawing.Black, In: in, Up: true})
	}
	b.Shape("pool name", "pool name", res.Names["pool"], "pool")
	upright(p.Name, true, res.Names["pool"], "pool name")
	for _, l := range p.Lanes {
		b.Frame("lane", "lane "+l, res.Groups["lane "+l], "pool")
		upright(l, false, res.Names["lane "+l], "lane "+l)
	}
	for _, o := range p.Outside {
		r := res.Nodes["outside "+o]
		b.Shape("closed pool", "outside "+o, r, "")
		b.Write([]string{o}, r.Center().Y-laneSize*6/10, drawing.Text{Kind: "name", X: r.Center().X, Anchor: drawing.AtMiddle, Size: laneSize, Bold: true, Ink: drawing.Black, In: "outside " + o})
	}
	for _, n := range p.Nodes {
		symbol(b, n, res.Nodes[n.ID], res.Names[n.ID])
	}
	line := func(kind, id, from, to, says string) {
		way := res.Edges[id]
		b.Line(kind, id, from, to, way.Points)
		if says != "" {
			t := way.Side(drawing.Text{Kind: "label", Size: labelSize, Ink: drawing.Black})
			b.Write(drawing.Wrap(says, labelSize, false, 100), way.Label.Y, t)
		}
	}
	for i, f := range p.Flows {
		kind := "sequence flow"
		if f.Default {
			kind = "default flow"
		}
		line(kind, fmt.Sprintf("flow %d", i+1), f.From, f.To, f.Says)
	}
	for i, m := range p.Messages {
		line("message flow", fmt.Sprintf("message %d", i+1), p.end(m.From), p.end(m.To), m.Says)
	}
	b.Dress()
	return b.Page
}

func symbol(b drawing.Builder, n Node, r, name drawing.Rect) {
	b.Shape(string(n.Kind), n.ID, r, "")
	if isTask(n.Kind) {
		corner := drawing.Rect{X: r.X + 8, Y: r.Y + 7, W: 16, H: 16}
		switch n.Kind {
		case UserTask:
			b.Shape("user mark", n.ID+" mark", corner, n.ID)
		case ServiceTask:
			b.Shape("service mark", n.ID+" mark", corner, n.ID)
		}
		lines := n.wrapped()
		y := r.Center().Y - len(lines)*drawing.LineHeight(nameSize)/2
		if n.Kind != Task {
			y += 6
		}
		b.Write(lines, y, drawing.Text{Kind: "name", X: r.Center().X, Anchor: drawing.AtMiddle, Size: nameSize, Ink: drawing.Black, In: n.ID})
		return
	}
	if n.Name != "" {
		b.Write(n.wrapped(), name.Y, drawing.Text{Kind: "name", X: name.Center().X, Anchor: drawing.AtMiddle, Size: labelSize, Ink: drawing.Black})
	}
	mark := func(kind string, in int) { b.Shape(kind, n.ID+" "+kind, r.Grow(-in), n.ID) }
	switch {
	case n.Trigger == Message:
		b.Shape("message mark", n.ID+" mark", drawing.Rect{X: r.X + 10, Y: r.Y + 13, W: 20, H: 14}, n.ID)
	case n.Trigger == Timer:
		mark("timer mark", 9)
	case n.Kind == Exclusive:
		mark("exclusive mark", 14)
	case n.Kind == Parallel:
		mark("parallel mark", 11)
	case n.Kind == EventBased:
		mark("event-based mark", 10)
		b.Shape("event-based mark within", n.ID+" pentagon", r.Grow(-15), n.ID+" event-based mark")
	}
}
