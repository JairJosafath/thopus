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

package drawing

import (
	"fmt"
	"slices"
	"strconv"
)

// The least contrast of a text on what is behind it, and of a line on the
// page, in hundredths: WCAG 2.2, 1.4.3 and 1.4.11. Contrast is a ratio of
// brightness, so what passes is read without colour too.
const (
	textContrast = 450
	lineContrast = 300
	// smallestText is the smallest letter, in pixels.
	smallestText = 10
)

// A Sheet is how a notation looks: every kind of shape and line it has. A
// drawing with another kind, or one that looks different, is refused.
type Sheet struct {
	Shapes map[string]Look
	Lines  map[string]Look
	// Legend says that the notation asks for one: every kind in the drawing
	// is explained in it, but those in Plain.
	Legend bool
	Plain  []string
	// Ends says that the legend explains the ends of the lines and how they
	// are broken, each by itself, and not each kind of line.
	Ends bool
}

// Check is every rule that holds for all drawings: the looks of the sheet, the
// legend, nothing over another, nothing cut off, no line through a box or a
// text, and every text readable in light, in dark and without colour.
func Check(p *Page, sheet Sheet) []Broken {
	c := &checker{page: p, shapes: map[string]Shape{}}
	c.head()
	c.looks(sheet)
	c.places()
	c.texts()
	c.lines()
	c.crossings()
	return c.broken
}

type checker struct {
	page   *Page
	shapes map[string]Shape
	broken []Broken
}

func (c *checker) add(rule, at, format string, args ...any) {
	c.broken = append(c.broken, Broken{rule, at, fmt.Sprintf(format, args...)})
}

func (c *checker) head() {
	if c.page.Title == "" {
		c.add("title", "", "the drawing has no title that says what it shows and of what")
	}
	if c.page.Summary == "" {
		c.add("title", "", "the drawing has no summary for who can't see it")
	}
	if c.page.Version == "" {
		c.add("version", "", "the drawing doesn't say which version of the ontology it is drawn from")
	}
}

func (c *checker) looks(sheet Sheet) {
	explained := map[string]Look{}
	for _, k := range c.page.Legend {
		explained[k.Kind] = k.Look
	}
	seen := map[string]bool{}
	one := func(kind, id string, look Look, sheet Sheet, known map[string]Look) {
		want, ok := known[kind]
		switch {
		case !ok:
			c.add("symbols", id, "%q is no symbol of this notation", kind)
			return
		case look != want:
			c.add("styling", id, "%s doesn't look like this: %s", An(kind), difference(look, want))
		}
		if !sheet.Legend || seen[kind] || slices.Contains(sheet.Plain, kind) {
			return
		}
		seen[kind] = true
		if in, ok := explained[kind]; !ok {
			c.add("legend", id, "the legend doesn't explain %s", An(kind))
		} else if in != want {
			c.add("legend", id, "the legend shows %s differently from the drawing", An(kind))
		}
	}
	for _, s := range c.page.Shapes {
		one(s.Kind, s.ID, s.Look, sheet, sheet.Shapes)
	}
	for _, l := range c.page.Lines {
		if sheet.Ends {
			c.ends(l)
			seen[l.Kind] = true
		}
		one(l.Kind, l.ID, l.Look, sheet, sheet.Lines)
	}
}

// ends asks that the legend has both ends of a line, and its dash.
func (c *checker) ends(l Line) {
	for _, h := range []Head{l.Look.Start, l.Look.End} {
		if !slices.ContainsFunc(c.page.Legend, func(k Key) bool { return k.Line && k.Look.End == h }) {
			c.add("legend", l.ID, "the legend doesn't explain the end %q", h)
		}
	}
	if !slices.ContainsFunc(c.page.Legend, func(k Key) bool { return k.Line && k.Look.End == NoHead && k.Look.Dash == l.Look.Dash }) {
		c.add("legend", l.ID, "the legend doesn't explain how the line is broken")
	}
}

// difference names the first thing in which two looks differ.
func difference(got, want Look) string {
	switch {
	case got.Form != want.Form:
		return fmt.Sprintf("its form is %s, not %s", got.Form, want.Form)
	case got.Fill != want.Fill:
		return fmt.Sprintf("its fill is %s, not %s", inkName(got.Fill), inkName(want.Fill))
	case got.Stroke != want.Stroke:
		return fmt.Sprintf("its line is %s, not %s", inkName(got.Stroke), inkName(want.Stroke))
	case got.Dash != want.Dash:
		return "its line is broken differently"
	case got.Width != want.Width || got.Double != want.Double:
		return "its line is of another weight"
	case got.Start != want.Start || got.End != want.End:
		return fmt.Sprintf("its ends are %q and %q, not %q and %q", got.Start, got.End, want.Start, want.End)
	}
	return "its corners differ"
}

func inkName(i Ink) string {
	if i == None {
		return "none"
	}
	return i.Name + " " + i.Light
}

// within says whether shape id stands in shape outer, however deep.
func (c *checker) within(id, outer string) bool {
	for range len(c.page.Shapes) + 1 {
		if id == outer {
			return true
		}
		s, ok := c.shapes[id]
		if !ok || s.In == "" {
			return false
		}
		id = s.In
	}
	return false
}

func (c *checker) places() {
	page := Rect{0, 0, c.page.W, c.page.H}
	for _, s := range c.page.Shapes {
		if _, twice := c.shapes[s.ID]; twice || s.ID == "" {
			c.add("names", s.ID, "two shapes have this id, or it is empty")
		}
		c.shapes[s.ID] = s
		if !page.Contains(s.Rect) {
			c.add("cut-off", s.ID, "it runs off the page")
		}
	}
	for i, a := range c.page.Shapes {
		for _, b := range c.page.Shapes[i+1:] {
			if !a.Rect.Overlaps(b.Rect) || c.within(a.ID, b.ID) || c.within(b.ID, a.ID) {
				continue
			}
			if a.Look.Form == Rule && b.Look.Form == Rule {
				continue // the lines of a table meet
			}
			if a.Holds && a.Rect.Contains(b.Rect) || b.Holds && b.Rect.Contains(a.Rect) {
				continue
			}
			c.add("overlap", a.ID, "it overlaps %s", b.ID)
		}
	}
}

func (c *checker) texts() {
	page := Rect{0, 0, c.page.W, c.page.H}
	for i, t := range c.page.Texts {
		r := t.Rect()
		if t.S == "" {
			c.add("labels", t.In, "a text is empty")
			continue
		}
		if t.Size < smallestText {
			c.add("readable", t.S, "its letters are %d pixels high; %d is the least", t.Size, smallestText)
		}
		if !page.Contains(r) {
			c.add("cut-off", t.S, "the text runs off the page")
		}
		if in, ok := c.shapes[t.In]; ok && !in.Rect.Contains(r) {
			c.add("cut-off", t.S, "the text runs out of %s", t.In)
		} else if !ok && t.In != "" {
			c.add("names", t.S, "there is no shape %q for this text to stand in", t.In)
		}
		for _, s := range c.page.Shapes {
			if s.Rect.Overlaps(r) && !c.within(t.In, s.ID) && (!s.Holds || !s.Rect.Contains(r)) {
				c.add("overlap", t.S, "the text overlaps %s", s.ID)
			}
		}
		for _, o := range c.page.Texts[i+1:] {
			if o.Rect().Overlaps(r) {
				c.add("overlap", t.S, "the text overlaps the text %q", o.S)
			}
		}
		c.contrast(t.S, t.Ink, c.behind(r, t.In), textContrast)
	}
}

// behind is the colour under a text: the fill of the smallest shape around it
// that has one, else the page.
func (c *checker) behind(r Rect, _ string) Ink {
	ink, size := Canvas, 0
	for _, s := range c.page.Shapes {
		area := s.Rect.W * s.Rect.H
		if s.Look.Fill != None && s.Rect.Contains(r) && (size == 0 || area <= size) {
			ink, size = s.Look.Fill, area
		}
	}
	return ink
}

func (c *checker) contrast(at string, ink, on Ink, least int) {
	for _, theme := range []struct{ name, ink, on string }{{"light", ink.Light, on.Light}, {"dark", ink.Dark, on.Dark}} {
		got, err := Contrast(theme.ink, theme.on)
		if err != nil {
			c.add("readable", at, "%v", err)
			continue
		}
		if got < least {
			c.add("readable", at, "%s on %s has a contrast of %d.%02d in %s; %d.%02d is the least",
				theme.ink, theme.on, got/100, got%100, theme.name, least/100, least%100)
		}
	}
}

func (c *checker) lines() {
	for _, l := range c.page.Lines {
		from, okFrom := c.shapes[l.From]
		to, okTo := c.shapes[l.To]
		if !okFrom || !okTo {
			c.add("loose-end", l.ID, "it goes from %q to %q, and one of them isn't in the drawing", l.From, l.To)
			continue
		}
		if len(l.Points) < 2 {
			c.add("loose-end", l.ID, "it has no way to go")
			continue
		}
		if !from.touchedAt(l.Points[0]) || !to.touchedAt(l.Points[len(l.Points)-1]) {
			c.add("loose-end", l.ID, "it doesn't touch the edges of %s and %s", l.From, l.To)
		}
		for _, seg := range l.segments() {
			c.segment(l, seg)
		}
		for _, t := range c.page.Texts {
			for _, piece := range l.Pieces() {
				if touches(piece, t.Rect()) {
					c.add("line-through-text", l.ID, "it runs through the text %q", t.S)
				}
			}
		}
		c.contrast(l.ID, l.Look.Stroke, Canvas, lineContrast)
	}
}

func (c *checker) segment(l Line, seg [2]Point) {
	if seg[0].X != seg[1].X && seg[0].Y != seg[1].Y {
		c.add("straight", l.ID, "it goes askew from %v to %v", seg[0], seg[1])
	}
	for _, s := range c.page.Shapes {
		if s.Holds {
			if alongEdge(s.Rect, seg) {
				c.add("line-on-line", l.ID, "it runs along the edge of %s", s.ID)
			}
			continue
		}
		// Touching from outside is how a line ends; within is through it.
		if s.Look.Form == Diamond {
			if s.fromMiddle(s.Rect.Center().nearest(seg)) < s.Rect.W*s.Rect.H/2 {
				c.add("line-through-box", l.ID, "it runs through %s", s.ID)
			}
			continue
		}
		if touches(seg, Rect{s.Rect.X + 1, s.Rect.Y + 1, s.Rect.W - 2, s.Rect.H - 2}) {
			c.add("line-through-box", l.ID, "it runs through %s", s.ID)
		}
	}
}

func (c *checker) crossings() {
	for i, a := range c.page.Lines {
		for _, b := range c.page.Lines[i+1:] {
			if a.Bus != "" && a.Bus == b.Bus {
				continue
			}
			if runTogether(a, b) {
				c.add("line-on-line", a.ID, "it runs on top of %s, so nobody can tell them apart", b.ID)
			}
		}
	}
}

// runTogether says whether two lines share a stretch, or turn on each other:
// both read as one line.
func runTogether(a, b Line) bool {
	for _, s := range a.segments() {
		for _, t := range b.segments() {
			if shared(s, t) {
				return true
			}
		}
	}
	for _, pair := range [][2]Line{{a, b}, {b, a}} {
		for _, p := range pair[0].Points {
			for _, s := range pair[1].segments() {
				if span(s).Grow(0).holds(p) {
					return true
				}
			}
		}
	}
	return false
}

// shared says whether two segments lie on the same line and have more than a
// point in common.
func shared(s, t [2]Point) bool {
	a, b := span(s), span(t)
	if a.W == 0 && b.W == 0 && a.X == b.X {
		return a.Y < b.Bottom() && b.Y < a.Bottom()
	}
	if a.H == 0 && b.H == 0 && a.Y == b.Y {
		return a.X < b.Right() && b.X < a.Right()
	}
	return false
}

func (r Rect) holds(p Point) bool {
	return p.X >= r.X && p.X <= r.Right() && p.Y >= r.Y && p.Y <= r.Bottom()
}

func onEdge(r Rect, p Point) bool {
	return r.holds(p) && (p.X == r.X || p.X == r.Right() || p.Y == r.Y || p.Y == r.Bottom())
}

// touchedAt says whether a line that ends at p touches the outline that is
// drawn, and not only the rectangle around it.
func (s Shape) touchedAt(p Point) bool {
	switch s.Look.Form {
	case Diamond:
		return s.fromMiddle(p) == s.Rect.W*s.Rect.H/2
	case Circle:
		mid := s.Rect.Center()
		return onEdge(s.Rect, p) && (p.X == mid.X || p.Y == mid.Y)
	case Person:
		// The top of the head, the bottom, or the sides where they are straight.
		return onEdge(s.Rect, p) && (p.Y >= s.Rect.Y+PersonHead || p.Y == s.Rect.Y && p.X == s.Rect.Center().X)
	}
	return onEdge(s.Rect, p)
}

// fromMiddle is how far a point is from the middle of a diamond, by a measure
// that is the same all along its edge: half its width times its height.
func (s Shape) fromMiddle(p Point) int {
	mid := s.Rect.Center()
	return max(p.X-mid.X, mid.X-p.X)*s.Rect.H + max(p.Y-mid.Y, mid.Y-p.Y)*s.Rect.W
}

// nearest is the point of a straight segment that is nearest to p.
func (p Point) nearest(seg [2]Point) Point {
	r := span(seg)
	return Point{min(max(p.X, r.X), r.Right()), min(max(p.Y, r.Y), r.Bottom())}
}

func alongEdge(r Rect, seg [2]Point) bool {
	corners := []Point{{r.X, r.Y}, {r.Right(), r.Y}, {r.Right(), r.Bottom()}, {r.X, r.Bottom()}}
	for i, a := range corners {
		if shared(seg, [2]Point{a, corners[(i+1)%len(corners)]}) {
			return true
		}
	}
	return false
}

// span is the rectangle around a segment, with no width or no height when the
// segment is straight.
func span(s [2]Point) Rect {
	x, y := min(s[0].X, s[1].X), min(s[0].Y, s[1].Y)
	return Rect{x, y, max(s[0].X, s[1].X) - x, max(s[0].Y, s[1].Y) - y}
}

func touches(s [2]Point, r Rect) bool {
	a := span(s)
	return a.X <= r.Right() && r.X <= a.Right() && a.Y <= r.Bottom() && r.Y <= a.Bottom()
}

func (l Line) segments() [][2]Point {
	var out [][2]Point
	for i := 1; i < len(l.Points); i++ {
		out = append(out, [2]Point{l.Points[i-1], l.Points[i]})
	}
	return out
}

// Pieces is what is drawn of the line: its segments without the gaps.
func (l Line) Pieces() [][2]Point {
	pieces := l.segments()
	for _, gap := range l.Gaps {
		next := make([][2]Point, 0, len(pieces)+1)
		for _, s := range pieces {
			next = append(next, cut(s, gap)...)
		}
		pieces = next
	}
	return pieces
}

// cut is a straight segment without the part that lies in the rectangle.
func cut(s [2]Point, r Rect) [][2]Point {
	if !touches(s, r) {
		return [][2]Point{s}
	}
	var out [][2]Point
	keep := func(a, b Point, forward bool) {
		if forward && a != b {
			out = append(out, [2]Point{a, b})
		}
	}
	a, b := s[0], s[1]
	switch {
	case a.Y == b.Y && a.X <= b.X:
		keep(a, Point{r.X, a.Y}, a.X < r.X)
		keep(Point{r.Right(), a.Y}, b, r.Right() < b.X)
	case a.Y == b.Y:
		keep(a, Point{r.Right(), a.Y}, a.X > r.Right())
		keep(Point{r.X, a.Y}, b, r.X > b.X)
	case a.Y <= b.Y:
		keep(a, Point{a.X, r.Y}, a.Y < r.Y)
		keep(Point{a.X, r.Bottom()}, b, r.Bottom() < b.Y)
	default:
		keep(a, Point{a.X, r.Bottom()}, a.Y > r.Bottom())
		keep(Point{a.X, r.Y}, b, r.Y > b.Y)
	}
	return out
}

// Contrast is the ratio between two colours in hundredths, from 100 to 2100,
// as WCAG 2.2 defines it. It is worked out in whole numbers.
func Contrast(a, b string) (int, error) {
	la, err := brightness(a)
	if err != nil {
		return 0, err
	}
	lb, err := brightness(b)
	if err != nil {
		return 0, err
	}
	if la < lb {
		la, lb = lb, la
	}
	// WCAG adds 0.05 to both.
	return int((la + brightnessOne/20) * 100 / (lb + brightnessOne/20)), nil
}

const brightnessOne = 1_000_000

func brightness(hex string) (int64, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, fmt.Errorf("%q is no colour of the form #rrggbb", hex)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, fmt.Errorf("%q is no colour of the form #rrggbb", hex)
	}
	return (2126*linear[v>>16&0xff] + 7152*linear[v>>8&0xff] + 722*linear[v&0xff]) / 10000, nil
}
