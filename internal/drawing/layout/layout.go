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

// Package layout places boxes on a page and routes lines between them, with
// straight lines and right angles: no box over another, no line through a box
// or along another line, and room for every label. Where it can't, it says so
// and draws nothing.
//
// It works in whole numbers and tries things in a fixed order, so the same
// graph gives the same page on every machine.
package layout

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// Step is the grid that everything lies on. A box's sides are multiples of
// two steps, so that its middle is on the grid too.
const Step = 10

// LabelGap is the room between a line and the label beside it, in pixels.
const LabelGap = 6

// Flow is the way a drawing reads.
type Flow int

// The ways.
const (
	Down Flow = iota
	Right
)

// A Side of a box.
type Side int

// The sides, clockwise.
const (
	Top Side = iota
	RightSide
	Bottom
	LeftSide
)

// A Node is a box to place.
type Node struct {
	ID   string
	W, H int
	In   string // its group
	// Band keeps the node in one of the page's horizontal bands: all of band 0
	// is above all of band 1.
	Band int
	// Wide makes the box as wide as the page, alone in its band.
	Wide bool
	// Middles says that a line may only touch the middle of a side.
	Middles bool
	// Diamond says that the box is one, of four steps: a line may also touch
	// the middle of its slanted edges.
	Diamond bool
	// Head is how much of the height is a head on a body: a line touches the
	// top in the middle, and the sides below the head.
	Head int
	// Below is how much of the height is the node's name, below its symbol, and
	// Symbol how wide the symbol is, in the middle of the box: a line touches
	// the symbol, or the bottom of the name.
	Below, Symbol int
	// NameW and NameH are a name that stands beside the box, wherever the
	// lines leave room for it.
	NameW, NameH int
}

// An Edge is a line to route.
type Edge struct {
	ID, From, To   string
	LabelW, LabelH int
	// StartRoom and EndRoom are the straight stretch each end needs.
	StartRoom, EndRoom int
	// Loose says that the edge doesn't set the order of the boxes.
	Loose bool
	// Bus lets edges with the same word share their way at the end they share.
	Bus string
}

// Where a group has its name.
type Where int

// The places.
const (
	NameOnTop Where = iota
	NameBelow
	NameAtLeft
)

// A Group is a frame around boxes and other groups.
type Group struct {
	ID, In       string
	Name         Where
	NameW, NameH int // the room for the name
	Pad          int // between the frame and what is in it
	// Lane makes the frame as wide as the group it is in; its nodes have a
	// band of their own.
	Lane bool
	Band int // the lane's band
	// Closed keeps lines from crossing the frame.
	Closed bool
}

// A Graph is what to lay out.
type Graph struct {
	Flow   Flow
	Nodes  []Node
	Edges  []Edge
	Groups []Group
	// Beside puts labels next to their line; else the line stops for them.
	Beside bool
	// NearStart puts labels near where the line starts, else in its middle.
	NearStart bool
	// Gutter is the least room between boxes.
	Gutter int
}

// A Route is a line's way.
type Route struct {
	Points []drawing.Point
	Label  drawing.Rect // empty without a label
}

// A Result is the page.
type Result struct {
	W, H   int
	Nodes  map[string]drawing.Rect
	Groups map[string]drawing.Rect
	Names  map[string]drawing.Rect // of each group, and of each node with a name beside it
	Edges  map[string]Route
	// Score is what a person would dislike in it: long lines, bends,
	// crossings and a large page. Less is better.
	Score int
}

// ErrNoWay says that a line has no way that breaks no rule.
var ErrNoWay = errors.New("there is no way to draw this line")

// How hard Arrange tries.
const (
	arrangements = 5  // the best ones that are routed
	widenings    = 14 // of the gutters, for each
)

// Up is n rounded up to a multiple of the smallest side of a box.
func Up(n int) int { return (n + 2*Step - 1) / (2 * Step) * (2 * Step) }

// Arrange lays the graph out.
func Arrange(g Graph) (*Result, error) { return ArrangeBest([]Graph{g}) }

// ArrangeBest puts on a page whichever of some graphs reads best, such as the
// same boxes in other bands. They are worked on side by side, and the answer
// doesn't depend on which is ready first.
func ArrangeBest(graphs []Graph) (*Result, error) {
	placed := make([][]placing, len(graphs))
	// Some graphs of the same boxes are starts of their own.
	each := max(starts*2/max(len(graphs), 1), 3)
	if len(graphs) == 1 {
		each = starts
	}
	for i := range graphs {
		if err := graphs[i].valid(); err != nil {
			return nil, err
		}
	}
	var all sync.WaitGroup
	for i := range graphs {
		g := &graphs[i]
		if g.Gutter == 0 {
			g.Gutter = 6 * Step
		}
		all.Go(func() { placed[i] = g.arrange(arrangements, each) })
	}
	all.Wait()
	type try struct {
		g *Graph
		placing
		res *Result
		err error
	}
	var tries []try
	for i := range graphs {
		g := &graphs[i]
		for _, one := range placed[i] {
			tries = append(tries, try{g: g, placing: one})
		}
	}
	// To route lines costs far more than to place boxes, so only what is placed best is drawn.
	slices.SortStableFunc(tries, func(a, b try) int { return cmp.Compare(a.cost, b.cost) })
	for len(tries) > 0 {
		now := tries[:min(arrangements, len(tries))]
		tries = tries[len(now):]
		for i := range now {
			t := &now[i]
			all.Go(func() { t.res, t.err = t.g.draw(t.cells) })
		}
		all.Wait()
		var best *Result
		for _, t := range now {
			if t.err == nil && (best == nil || t.res.Score < best.Score) {
				best = t.res
			}
		}
		if best != nil {
			return best, nil
		}
		if len(tries) == 0 {
			return nil, now[0].err
		}
	}
	return nil, ErrNoWay
}

func (g *Graph) valid() error {
	nodes, groups := map[string]bool{}, map[string]bool{"": true}
	for _, gr := range g.Groups {
		if groups[gr.ID] {
			return fmt.Errorf("two groups are called %q", gr.ID)
		}
		groups[gr.ID] = true
	}
	for _, gr := range g.Groups {
		if !groups[gr.In] {
			return fmt.Errorf("group %q is in %q, which isn't there", gr.ID, gr.In)
		}
	}
	for _, n := range g.Nodes {
		if nodes[n.ID] || n.ID == "" {
			return fmt.Errorf("two boxes are called %q, or one has no name", n.ID)
		}
		nodes[n.ID] = true
		if n.W%(2*Step) != 0 || n.H%(2*Step) != 0 || n.W <= 0 || n.H <= 0 {
			return fmt.Errorf("box %q is %d by %d; both must be multiples of %d", n.ID, n.W, n.H, 2*Step)
		}
		if !groups[n.In] {
			return fmt.Errorf("box %q is in %q, which isn't there", n.ID, n.In)
		}
	}
	for _, e := range g.Edges {
		if !nodes[e.From] || !nodes[e.To] {
			return fmt.Errorf("line %q goes from %q to %q, and one of them isn't there", e.ID, e.From, e.To)
		}
	}
	return nil
}

func (g *Graph) index(id string) int {
	return slices.IndexFunc(g.Nodes, func(n Node) bool { return n.ID == id })
}

func (g *Graph) group(id string) int {
	return slices.IndexFunc(g.Groups, func(n Group) bool { return n.ID == id })
}

// inside says whether a node or group whose group is `in` lies in group g.
func (g *Graph) inside(in, group string) bool {
	for in != "" {
		if in == group {
			return true
		}
		in = g.Groups[g.group(in)].In
	}
	return false
}

// Side sets a label's text against its line: to its right it starts there, to
// its left it ends there, and above or below it stands in the middle.
func (way Route) Side(t drawing.Text) drawing.Text {
	l := way.Label
	t.X, t.Anchor = l.Center().X, drawing.AtMiddle
	for i := 1; i < len(way.Points); i++ {
		p, q := way.Points[i-1], way.Points[i]
		if p.X != q.X || l.Center().Y < min(p.Y, q.Y) || l.Center().Y > max(p.Y, q.Y) {
			continue
		}
		switch p.X {
		case l.X - LabelGap:
			t.X, t.Anchor = l.X, drawing.AtStart
		case l.Right() + LabelGap:
			t.X, t.Anchor = l.Right(), drawing.AtEnd
		}
	}
	return t
}
