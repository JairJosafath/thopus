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

// A Builder puts the kinds of a sheet on a page, with the looks they have
// there.
type Builder struct {
	*Page
	Sheet Sheet
}

// Shape adds a shape of a kind.
func (b Builder) Shape(kind, id string, r Rect, in string) *Shape {
	b.Page.Shapes = append(b.Page.Shapes, Shape{ID: id, Kind: kind, Look: b.Sheet.Shapes[kind], Rect: r, In: in})
	return &b.Page.Shapes[len(b.Page.Shapes)-1]
}

// Frame adds a shape that others stand in.
func (b Builder) Frame(kind, id string, r Rect, in string) {
	b.Shape(kind, id, r, in).Holds = true
}

// Picture adds an icon.
func (b Builder) Picture(kind, id string, r Rect, in string, icon *Icon) {
	b.Shape(kind, id, r, in).Icon = icon
}

// Line adds a line of a kind.
func (b Builder) Line(kind, id, from, to string, points []Point) *Line {
	b.Page.Lines = append(b.Page.Lines, Line{ID: id, Kind: kind, Look: b.Sheet.Lines[kind], From: from, To: to, Points: points})
	return &b.Page.Lines[len(b.Page.Lines)-1]
}

// Write adds lines of text under each other, the first with its top at y, and
// returns where the next may start. t has all but the words and the height.
func (b Builder) Write(lines []string, y int, t Text) int {
	for _, l := range lines {
		t.S, t.Y = l, y+t.Size
		b.Page.Texts = append(b.Page.Texts, t)
		y += LineHeight(t.Size)
	}
	return y
}

// A Meaning is a kind, and what the legend says of it.
type Meaning = [2]string

// Explain makes the legend: the meanings of the kinds that are in the drawing.
func (b Builder) Explain(all []Meaning) {
	used := map[string]*Icon{}
	for _, s := range b.Page.Shapes {
		used[s.Kind] = s.Icon
	}
	for _, l := range b.Page.Lines {
		used[l.Kind] = nil
	}
	for _, m := range all {
		icon, ok := used[m[0]]
		if !ok {
			continue
		}
		look, line := b.Sheet.Lines[m[0]]
		if !line {
			look = b.Sheet.Shapes[m[0]]
		}
		b.Page.Legend = append(b.Page.Legend, Key{Kind: m[0], Look: look, Says: m[1], Line: line, Icon: icon})
	}
}

// Finish checks a page and makes its file. With anything broken there is none.
func Finish(p *Page, sheet Sheet, theme Theme, text string) (*File, []Broken) {
	if broken := Check(p, sheet); len(broken) > 0 {
		return nil, broken
	}
	return &File{SVG: Render(p, theme), Text: text}, nil
}

// Sample draws a page that breaks rules, for the page in docs/notations that
// shows a wrong example. It says so in the picture, and has no seal: Verify
// refuses it.
func Sample(p *Page) []byte {
	p.Texts = append(p.Texts, Text{Kind: "wrong", S: "WRONG", X: p.W - margin, Y: margin + titleSize*8/10, Anchor: AtEnd, Size: titleSize, Bold: true, Ink: Warning})
	w := &writer{page: p}
	w.body()
	return w.file(Auto)
}
