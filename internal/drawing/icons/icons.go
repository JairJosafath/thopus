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

// Package icons draws what the notations of the clouds share: an icon with its
// name under it, and frames with an icon in their corner.
package icons

import (
	"strings"
	"unicode"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

const (
	size     = 12
	nameGap  = 4
	edgeRoom = 5 // under the name, so that a line that ends there touches no letter
)

// An Item is an icon with its name.
type Item struct {
	ID    string
	In    string
	Icon  *drawing.Icon // nil: a box with Short in it
	Short string
	Size  int      // of the icon
	Room  int      // of the square around it, that the lines touch
	Name  []string // the first line is bold, unless Plain
	Plain bool
	// Person draws a figure where there is no icon; the sheet has the kind person.
	Person bool
	More   int // how many lines after the first are bold too
}

func (i Item) widest() int {
	w := 0
	for n, l := range i.Name {
		w = max(w, drawing.TextWidth(l, size, n <= i.More && !i.Plain))
	}
	return w
}

// Node is the item for the layout.
func (i Item) Node() layout.Node {
	below := layout.Up(nameGap + len(i.Name)*drawing.LineHeight(size) + edgeRoom)
	return layout.Node{ID: i.ID, In: i.In, Symbol: i.Room, Below: below, W: max(i.Room, layout.Up(i.widest()+4)), H: i.Room + below}
}

// Draw puts the item where the layout has it. The sheet has the kinds symbol,
// icon, no icon and name.
func (i Item) Draw(b drawing.Builder, r drawing.Rect) {
	at := drawing.Rect{X: r.Center().X - i.Room/2, Y: r.Y, W: i.Room, H: i.Room}
	inner := at.Grow((i.Size - i.Room) / 2)
	b.Shape("symbol", i.ID, at, "")
	if i.Icon != nil {
		b.Picture("icon", i.ID+" icon", inner, i.ID, i.Icon)
	} else if i.Person {
		b.Shape("person", i.ID+" icon", inner, i.ID)
	} else {
		b.Shape("no icon", i.ID+" icon", inner, i.ID)
		lines := i.short()
		b.Write(lines, inner.Center().Y-len(lines)*drawing.LineHeight(size)/2, drawing.Text{Kind: "short", X: inner.Center().X, Anchor: drawing.AtMiddle, Size: size, Bold: true, Ink: drawing.Black, In: i.ID + " icon"})
	}
	b.Shape("name", under(i.ID), drawing.Rect{X: r.X, Y: at.Bottom(), W: r.W, H: r.Bottom() - at.Bottom()}, "")
	y := at.Bottom() + nameGap
	for n, l := range i.Name {
		y = b.Write([]string{l}, y, drawing.Text{Kind: "name", X: r.Center().X, Anchor: drawing.AtMiddle, Size: size, Bold: n <= i.More && !i.Plain, Ink: drawing.Black, In: under(i.ID)})
	}
}

// short is what stands in a box without an icon: the words when they fit, else
// their capitals.
func (i Item) short() []string {
	lines := drawing.Wrap(i.Short, size, true, i.Size-6)
	if len(lines) <= 2 && drawing.Widest(lines, size, true) <= i.Size-6 {
		return lines
	}
	// One long word such as EventBridge breaks where a capital stands in it.
	if n := strings.LastIndexFunc(i.Short, unicode.IsUpper); len(lines) == 1 && n > 1 && unicode.IsLower(rune(i.Short[n-1])) {
		if lines = []string{i.Short[:n], i.Short[n:]}; drawing.Widest(lines, size, true) <= i.Size-6 {
			return lines
		}
	}
	return []string{strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, i.Short)}
}

func under(id string) string { return id + " name" }

// A Link is an arrow between two items.
type Link struct {
	Kind, ID, From, To string
	Says               []string
}

// Edge is the link for the layout.
func (l Link) Edge() layout.Edge {
	e := layout.Edge{ID: l.ID, From: l.From, To: l.To, StartRoom: 20, EndRoom: 20}
	if len(l.Says) > 0 {
		e.LabelW, e.LabelH = drawing.Widest(l.Says, size, false)+2, len(l.Says)*drawing.LineHeight(size)
	}
	return e
}

// Draw puts the link on its way.
func (l Link) Draw(b drawing.Builder, res *layout.Result) {
	way := res.Edges[l.ID]
	end := func(id string, p drawing.Point) string {
		if p.Y == res.Nodes[id].Bottom() {
			return under(id)
		}
		return id
	}
	b.Line(l.Kind, l.ID, end(l.From, way.Points[0]), end(l.To, way.Points[len(way.Points)-1]), way.Points)
	if len(l.Says) > 0 {
		b.Write(l.Says, way.Label.Y, way.Side(drawing.Text{Kind: "label", Size: size, Ink: drawing.Black}))
	}
}

// A Group is a frame with its icon in the corner.
type Group struct {
	ID, In, Kind, Name string
	Icon               *drawing.Icon
	Size               int // of the icon
	Inset              int // from the corner to the icon
}

// Layout is the group for the layout.
func (g Group) Layout() layout.Group {
	return layout.Group{ID: g.ID, In: g.In, Pad: 20, Name: layout.NameOnTop, NameW: g.textAt() + drawing.TextWidth(g.Name, size, true) + 10, NameH: 40}
}

func (g Group) textAt() int {
	if g.Icon == nil {
		return 10
	}
	return g.Inset + g.Size + 8
}

// Draw puts the group where the layout has it.
func (g Group) Draw(b drawing.Builder, res *layout.Result) {
	r := res.Groups[g.ID]
	b.Frame(g.Kind, g.ID, r, g.In)
	if g.Icon != nil {
		b.Picture("corner", g.ID+" corner", drawing.Rect{X: r.X + g.Inset, Y: r.Y + g.Inset, W: g.Size, H: g.Size}, g.ID, g.Icon)
	}
	b.Write([]string{g.Name}, r.Y+g.Inset+max(g.Size-size-2, 10)/2, drawing.Text{Kind: "group", X: r.X + g.textAt(), Anchor: drawing.AtStart, Size: size, Bold: true, Ink: drawing.Black, In: g.ID})
}
