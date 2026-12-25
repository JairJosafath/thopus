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

// Package drawing is what the drawings of every notation share: the page and
// what stands on it, the checks that nothing overlaps, is cut off or can't be
// read, and the SVG file with its seal. It is pure: no I/O, no clock, no
// random numbers and no floating point, so the same page is the same file on
// every machine, byte for byte.
//
// A notation is a package below this one. It has a model of its drawing, the
// rules that refuse one, its looks (a Sheet), and the text form for agents.
// Its rules, with their source, are in docs/notations.
package drawing

import (
	"fmt"
	"strings"
)

// A Point is a place on the page, in pixels from the top left.
type Point struct{ X, Y int }

// A Rect is a rectangle on the page.
type Rect struct{ X, Y, W, H int }

// Right and Bottom are the far edges.
func (r Rect) Right() int { return r.X + r.W }

// Bottom is the lower edge.
func (r Rect) Bottom() int { return r.Y + r.H }

// Center is the middle.
func (r Rect) Center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

// Overlaps says whether two rectangles share more than an edge.
func (r Rect) Overlaps(o Rect) bool {
	return r.X < o.Right() && o.X < r.Right() && r.Y < o.Bottom() && o.Y < r.Bottom()
}

// Contains says whether o lies wholly within r.
func (r Rect) Contains(o Rect) bool {
	return o.X >= r.X && o.Y >= r.Y && o.Right() <= r.Right() && o.Bottom() <= r.Bottom()
}

// Grow makes the rectangle larger by n on every side.
func (r Rect) Grow(n int) Rect { return Rect{r.X - n, r.Y - n, r.W + 2*n, r.H + 2*n} }

// PersonHead is how much of a person's height the head and the round shoulders
// take.
const PersonHead = 60

// An Ink is one colour, for light and for dark. Name is its word in the file.
type Ink struct{ Name, Light, Dark string }

// None is no colour: what is behind shows through.
var None = Ink{}

// The inks that every notation shares.
var (
	Canvas  = Ink{"canvas", "#ffffff", "#14181f"}
	Black   = Ink{"ink", "#000000", "#f2f4f7"}
	Soft    = Ink{"soft", "#4a5260", "#b4bdca"}
	Warning = Ink{"warning", "#b3261e", "#ff8a80"}
	Faint   = Ink{"faint", "#c4cad3", "#414a58"}
)

// A Form is the outline of a shape.
type Form string

// The forms the notations use.
const (
	Box       Form = "box"      // a rectangle, with Radius for its corners
	Circle    Form = "circle"   // a circle
	Diamond   Form = "diamond"  // a rectangle on its point
	Cylinder  Form = "cylinder" // a data store
	Pipe      Form = "pipe"     // a queue: a cylinder on its side
	Person    Form = "person"   // a head on a body, straight at the sides below PersonHead
	Folder    Form = "folder"   // a folder with its tab
	Browser   Form = "browser"  // a window with a bar
	Tab       Form = "tab"      // a frame's name: a rectangle with one corner cut
	Rule      Form = "rule"     // a straight line, as in a table
	Picture   Form = "picture"  // an icon, which Icon names
	Cross     Form = "cross"    // an X
	Plus      Form = "plus"     // a +
	Clock     Form = "clock"    // a clock's face
	Envelope  Form = "envelope" // a letter
	Figure    Form = "figure"   // a person's bust
	Gears     Form = "gear"     // a machine's gear
	Pentagon  Form = "pentagon" // five sides, on its base
	NoOutline Form = "none"     // nothing is drawn: room for a text
)

// A Dash is how a line is broken.
type Dash string

// The dashes.
const (
	Solid  Dash = ""
	Dashed Dash = "8 5"
	Dotted Dash = "2 4"
)

// A Head is the end of a line.
type Head string

// The ends the notations use.
const (
	NoHead     Head = ""
	Filled     Head = "filled"      // a filled triangle
	Open       Head = "open"        // two strokes
	Hollow     Head = "hollow"      // a triangle that isn't filled
	RingHead   Head = "ring"        // a small open circle
	Slash      Head = "slash"       // a stroke across, BPMN's default flow
	OneOnly    Head = "one"         // crow's foot: exactly one
	ZeroOrOne  Head = "zero-or-one" // crow's foot: none or one
	OneOrMany  Head = "one-or-many" // crow's foot: at least one
	ZeroOrMany Head = "zero-or-many"
)

// A Look is how a kind of shape or line looks.
type Look struct {
	Form   Form
	Fill   Ink
	Stroke Ink
	Width  int // of the stroke, in tenths of a pixel
	Dash   Dash
	Radius int
	Double bool // a second outline inside the first
	Start  Head
	End    Head
}

// A Shape is anything on the page but a line and a text.
type Shape struct {
	ID   string // unique on the page
	Kind string // a word of the notation's sheet
	Look Look
	Rect Rect
	In   string // the shape it stands in, or on, which it may overlap
	Icon *Icon  // for Picture
	// Holds says that other shapes may stand in it: a group, a lane, a frame.
	Holds bool
}

// A Text is one line of text. X is its start, its middle or its end by
// Anchor, and Y its baseline.
type Text struct {
	Kind   string
	S      string
	X, Y   int
	Anchor Anchor
	Size   int
	Bold   bool
	Italic bool
	Ink    Ink
	In     string // the shape it stands in; none: on the page itself
	// Up says that the text reads from below to above, as a lane's name does.
	Up bool
}

// An Anchor is what a text's X is.
type Anchor string

// The anchors.
const (
	AtStart  Anchor = "start"
	AtMiddle Anchor = "middle"
	AtEnd    Anchor = "end"
)

// Rect is the room the text takes.
func (t Text) Rect() Rect {
	w := TextWidth(t.S, t.Size, t.Bold)
	up, down := t.Size*8/10, t.Size*25/100
	if t.Up {
		return Rect{t.X - up, t.Y - w/2, up + down, w}
	}
	x := t.X
	switch t.Anchor {
	case AtMiddle:
		x -= w / 2
	case AtEnd:
		x -= w
	}
	return Rect{x, t.Y - up, w, up + down}
}

// A Line goes from one shape to another, along points.
type Line struct {
	ID       string
	Kind     string
	Look     Look
	From, To string // shapes
	Points   []Point
	Gaps     []Rect // where the line stops for its own label
	// Bus says that lines that share an end may share the way to it.
	Bus string
}

// An Icon is a picture that somebody else drew, kept byte for byte.
type Icon struct {
	Name string // what it stands for
	SVG  []byte
	Dark []byte // the owner's own version for a dark page, if there is one
}

// A Key is one line of the legend.
type Key struct {
	Kind string
	Look Look
	Says string
	Icon *Icon
	Line bool
}

// A Page is a drawing before it is a file.
type Page struct {
	Notation string // the word for its kind: "c4-container"
	Title    string // what it shows, and of what
	Summary  string // the same for who can't see it
	Version  string // the version of the ontology it is drawn from
	W, H     int
	Shapes   []Shape
	Texts    []Text
	Lines    []Line
	Legend   []Key
	Notes    []string // printed under the drawing

	// The legend's own signs: they explain the drawing and aren't in it.
	keys     []Shape
	keyLines []Line
}

// A Broken is a rule that a drawing breaks. It is the whole answer of a check:
// a drawing with one is refused.
type Broken struct {
	Rule string // the rule's name, as its page in docs/notations has it
	At   string // the thing in the drawing
	Says string // what is wrong, and what is asked
}

func (b Broken) String() string {
	if b.At == "" {
		return fmt.Sprintf("%s: %s", b.Rule, b.Says)
	}
	return fmt.Sprintf("%s: %s: %s", b.Rule, b.At, b.Says)
}

// A File is a finished drawing.
type File struct {
	SVG  []byte
	Text string // the same, for who reads text
}

// An is a word with its article: "a Service", "an Ingress".
func An(word string) string {
	if word != "" && strings.ContainsRune("AEIOUaeiou", rune(word[0])) {
		return "an " + word
	}
	return "a " + word
}
