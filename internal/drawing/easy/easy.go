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

// Package easy draws the same data as a strict drawing for people who don't
// know its notation: every box says in plain words what it is, every arrow is
// a sentence, and a table becomes a list of sentences. It takes the model that
// the strict drawing takes, so the two can't say different things. See
// docs/notations/easy.md.
package easy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

// What a box stands for. Its colour goes with it, and the word is in the box.
type What string

// The sorts of box.
const (
	Person What = "person"
	Other  What = "outside"
	Doing  What = "doing"
	Asking What = "asking"
	Thing  What = "thing"
	Part   What = "part"
)

// A Box is one thing in the view.
type Box struct {
	ID   string
	What What
	Is   string // in plain words: "a person", "the tenant does"
	Name string
	Says string
}

// An Arrow is read as a sentence: from, what it says, to.
type Arrow struct {
	From, To, Says string
	Sent           bool // a message, and not the next step
}

// A View has boxes with arrows, or sentences.
type View struct {
	Title     string
	Boxes     []Box
	Arrows    []Arrow
	Sentences []string
}

const (
	nameSize = 14
	isSize   = 11
	saysSize = 12
	boxRoom  = 168
	padding  = 12
	sentence = 640 // the width of a sentence
)

func fill(name, light, dark string) drawing.Ink {
	return drawing.Ink{Name: name, Light: light, Dark: dark}
}

// Sheet is how the easy view looks.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		string(Person): {Form: drawing.Box, Fill: fill("person", "#e2f4d9", "#24401a"), Stroke: drawing.Soft, Width: 15, Radius: 14},
		string(Other):  {Form: drawing.Box, Fill: fill("outside", "#eceef1", "#343b46"), Stroke: drawing.Soft, Width: 15, Radius: 14, Dash: drawing.Dashed},
		string(Doing):  {Form: drawing.Box, Fill: fill("doing", "#dcebfb", "#1d3a5a"), Stroke: drawing.Soft, Width: 15, Radius: 14},
		string(Asking): {Form: drawing.Box, Fill: fill("asking", "#fdf0c8", "#4c3f12"), Stroke: drawing.Soft, Width: 15, Radius: 14},
		string(Thing):  {Form: drawing.Box, Fill: fill("thing", "#f0e4fa", "#3e2a52"), Stroke: drawing.Soft, Width: 15, Radius: 14},
		string(Part):   {Form: drawing.Box, Fill: fill("part", "#dcebfb", "#1d3a5a"), Stroke: drawing.Soft, Width: 15, Radius: 14},
		"sentence":     {Form: drawing.Box, Fill: fill("sentence", "#f4f5f7", "#262d38"), Radius: 8},
	},
	Lines: map[string]drawing.Look{
		"arrow":   {Stroke: drawing.Soft, Width: 18, End: drawing.Filled},
		"message": {Stroke: drawing.Soft, Width: 18, Dash: drawing.Dashed, End: drawing.Filled},
	},
}

type block struct {
	is, name, says []string
	w, h           int
}

func measure(b Box) block {
	out := block{is: drawing.Wrap(b.Is, isSize, false, boxRoom), name: drawing.Wrap(b.Name, nameSize, true, boxRoom), says: drawing.Wrap(b.Says, saysSize, false, boxRoom)}
	out.w = layout.Up(max(drawing.Widest(out.is, isSize, false), drawing.Widest(out.name, nameSize, true), drawing.Widest(out.says, saysSize, false), 80) + 2*padding)
	out.h = layout.Up(out.textHeight() + 2*padding)
	return out
}

func (b block) textHeight() int {
	return len(b.is)*drawing.LineHeight(isSize) + len(b.name)*drawing.LineHeight(nameSize) + len(b.says)*drawing.LineHeight(saysSize)
}

// Draw makes the view's file.
func Draw(v View, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	page, err := Lay(v, version)
	if err != nil {
		return nil, nil, err
	}
	file, broken := drawing.Finish(page, Sheet, theme, Text(v, version))
	return file, broken, nil
}

// Lay puts the view on a page.
func Lay(v View, version string) (*drawing.Page, error) {
	// An arrow to something that isn't there is a gap, which the strict drawing says.
	v.Arrows = slices.DeleteFunc(slices.Clone(v.Arrows), func(a Arrow) bool {
		is := func(id string) bool { return slices.ContainsFunc(v.Boxes, func(b Box) bool { return b.ID == id }) }
		return !is(a.From) || !is(a.To)
	})
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "easy", Title: v.Title, Version: version,
		Summary: fmt.Sprintf("%d boxes, %d arrows and %d sentences; the text form has each.", len(v.Boxes), len(v.Arrows), len(v.Sentences)),
	}}
	if len(v.Boxes) > 0 {
		if err := v.boxes(b); err != nil {
			return nil, err
		}
	}
	y := b.H
	for i, s := range v.Sentences {
		if y > 0 {
			y += 10
		}
		lines := drawing.Wrap(s, nameSize, false, sentence-2*padding)
		r := drawing.Rect{Y: y, W: sentence, H: len(lines)*drawing.LineHeight(nameSize) + 2*padding}
		id := fmt.Sprintf("sentence %d", i+1)
		b.Shape("sentence", id, r, "")
		b.Write(lines, y+padding, drawing.Text{Kind: "sentence", X: padding, Anchor: drawing.AtStart, Size: nameSize, Ink: drawing.Black, In: id})
		y = r.Bottom()
		b.W, b.H = max(b.W, sentence), y
	}
	b.Dress()
	return b.Page, nil
}

func (v View) boxes(b drawing.Builder) error {
	graph := layout.Graph{Flow: layout.Down}
	blocks := make([]block, len(v.Boxes))
	for i, x := range v.Boxes {
		blocks[i] = measure(x)
		graph.Nodes = append(graph.Nodes, layout.Node{ID: x.ID, W: blocks[i].w, H: blocks[i].h})
	}
	labels := make([][]string, len(v.Arrows))
	for i, a := range v.Arrows {
		labels[i] = drawing.Wrap(a.Says, saysSize, false, 130)
		e := layout.Edge{ID: fmt.Sprintf("arrow %d", i+1), From: a.From, To: a.To, StartRoom: 10, EndRoom: 20}
		if len(labels[i]) > 0 {
			e.LabelW, e.LabelH = drawing.Widest(labels[i], saysSize, false)+8, len(labels[i])*drawing.LineHeight(saysSize)+4
		}
		graph.Edges = append(graph.Edges, e)
	}
	res, err := layout.Arrange(graph)
	if err != nil {
		return fmt.Errorf("%s: %w", v.Title, err)
	}
	b.W, b.H = res.W, res.H
	for i, x := range v.Boxes {
		r, bl := res.Nodes[x.ID], blocks[i]
		b.Shape(string(x.What), x.ID, r, "")
		t := drawing.Text{Kind: "text", X: r.Center().X, Anchor: drawing.AtMiddle, Size: isSize, Italic: true, Ink: drawing.Black, In: x.ID}
		y := b.Write(bl.is, r.Y+(r.H-bl.textHeight())/2, t)
		t.Size, t.Bold, t.Italic = nameSize, true, false
		y = b.Write(bl.name, y, t)
		t.Size, t.Bold = saysSize, false
		b.Write(bl.says, y, t)
	}
	for i, a := range v.Arrows {
		way := res.Edges[graph.Edges[i].ID]
		kind := "arrow"
		if a.Sent {
			kind = "message"
		}
		l := b.Line(kind, graph.Edges[i].ID, a.From, a.To, way.Points)
		if len(labels[i]) > 0 {
			l.Gaps = []drawing.Rect{way.Label}
			b.Write(labels[i], way.Label.Y+2, drawing.Text{Kind: "label", X: way.Label.Center().X, Anchor: drawing.AtMiddle, Size: saysSize, Ink: drawing.Black})
		}
	}
	return nil
}

// Text is the view for who reads text.
func Text(v View, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDrawn from the ontology at %s.\n\n", v.Title, version)
	names := map[string]string{}
	for _, x := range v.Boxes {
		names[x.ID] = x.Name
		fmt.Fprintf(&b, "- %s: %s", x.Name, x.Is)
		if x.Says != "" {
			fmt.Fprintf(&b, "; %s", x.Says)
		}
		b.WriteString("\n")
	}
	for _, a := range v.Arrows {
		says := a.Says
		if says == "" {
			says = "then"
		}
		fmt.Fprintf(&b, "- %s: %s: %s\n", names[a.From], says, names[a.To])
	}
	for i, s := range v.Sentences {
		fmt.Fprintf(&b, "%d. %s\n", i+1, s)
	}
	return b.String()
}

// list writes words as people do: "a, b and c".
func list(words []string) string {
	words = slices.DeleteFunc(slices.Clone(words), func(s string) bool { return s == "" })
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func small(s string) string {
	if len(s) > 1 && s[1] >= 'A' && s[1] <= 'Z' {
		return s // an abbreviation
	}
	return strings.ToLower(s[:min(1, len(s))]) + s[min(1, len(s)):]
}
