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

import "fmt"

// The page around a drawing.
const (
	margin     = 24
	titleSize  = 20
	noteSize   = 12
	keyWidth   = 44 // the room for a sign in the legend
	keyHeight  = 30
	narrowest  = 560 // so that the title and the foot have room
	signHeight = 22
)

// Foot is what every drawing says under it.
func Foot(version string) string {
	return "Drawn from the ontology at " + version + ". Don't edit it: change the ontology and draw it again."
}

// Move shifts everything on the page.
func (p *Page) Move(dx, dy int) {
	for i := range p.Shapes {
		p.Shapes[i].Rect.X += dx
		p.Shapes[i].Rect.Y += dy
	}
	for i := range p.Texts {
		p.Texts[i].X += dx
		p.Texts[i].Y += dy
	}
	for i := range p.Lines {
		l := &p.Lines[i]
		for j := range l.Points {
			l.Points[j].X += dx
			l.Points[j].Y += dy
		}
		for j := range l.Gaps {
			l.Gaps[j].X += dx
			l.Gaps[j].Y += dy
		}
	}
}

// Dress puts the title above what is drawn, and the legend, the notes and the
// version under it, and sets the page's size. The drawing itself starts at 0,0
// and is W by H.
func (p *Page) Dress() {
	width := max(p.W, narrowest, TextWidth(p.Title, titleSize, true))
	title := Wrap(p.Title, titleSize, true, width)
	head := len(title)*LineHeight(titleSize) + 12
	// The drawing stands in the middle of a page that the title made wider.
	p.Move(margin+(width-p.W)/2, margin+head)
	y := margin + titleSize*8/10
	for _, l := range title {
		p.Texts = append(p.Texts, Text{Kind: "title", S: l, X: margin, Y: y, Anchor: AtStart, Size: titleSize, Bold: true, Ink: Black})
		y += LineHeight(titleSize)
	}
	y = margin + head + p.H + 20
	y = p.legend(y, width)
	for _, n := range p.Notes {
		y = p.note(n, y, width)
	}
	y = p.note(Foot(p.Version), y, width)
	p.W, p.H = width+2*margin, y+margin-8
}

func (p *Page) note(s string, y, width int) int {
	for _, l := range Wrap(s, noteSize, false, width) {
		p.Texts = append(p.Texts, Text{Kind: "note", S: l, X: margin, Y: y + noteSize, Anchor: AtStart, Size: noteSize, Ink: Soft})
		y += LineHeight(noteSize)
	}
	return y + 4
}

// legend draws the keys in rows, and returns where the next thing starts.
func (p *Page) legend(y, width int) int {
	if len(p.Legend) == 0 {
		return y
	}
	p.Texts = append(p.Texts, Text{Kind: "legend", S: "Legend", X: margin, Y: y + noteSize, Anchor: AtStart, Size: noteSize, Bold: true, Ink: Black})
	y += LineHeight(noteSize) + 8
	x := margin
	for i, k := range p.Legend {
		need := keyWidth + 8 + TextWidth(k.Says, noteSize, false) + 24
		if x > margin && x+need > margin+width {
			x, y = margin, y+keyHeight
		}
		p.sign(k, fmt.Sprintf("legend %d", i+1), Rect{x, y, keyWidth, signHeight})
		p.Texts = append(p.Texts, Text{Kind: "legend", S: k.Says, X: x + keyWidth + 8, Y: y + signHeight/2 + 4, Anchor: AtStart, Size: noteSize, Ink: Black})
		x += need
	}
	return y + keyHeight + 8
}

// sign draws one symbol of the legend, small.
func (p *Page) sign(k Key, id string, r Rect) {
	if k.Line {
		a, b := id+" a", id+" b"
		blank := Look{Form: NoOutline}
		mid := r.Y + r.H/2
		p.keys = append(p.keys,
			Shape{ID: a, Look: blank, Rect: Rect{r.X, r.Y, 0, r.H}},
			Shape{ID: b, Look: blank, Rect: Rect{r.Right(), r.Y, 0, r.H}})
		p.keyLines = append(p.keyLines, Line{ID: id, Look: k.Look, From: a, To: b, Points: []Point{{r.X, mid}, {r.Right(), mid}}})
		return
	}
	switch k.Look.Form {
	case Circle, Diamond, Picture, Cross, Plus, Clock, Envelope, Figure, Gears:
		r = Rect{r.X + (r.W-r.H)/2, r.Y, r.H, r.H}
	case Person:
		// The person's head is of one size, so its sign is the body's outline.
		r = Rect{r.X + (r.W-r.H)/2, r.Y, r.H, r.H}
		k.Look.Form = Figure
	case Cylinder:
		r = Rect{r.X + 6, r.Y - 4, r.W - 12, r.H + 6}
	case Folder, Browser:
		r.H += 4
	}
	k.Look.Radius = min(k.Look.Radius, 6)
	p.keys = append(p.keys, Shape{ID: id, Look: k.Look, Rect: r, Icon: k.Icon})
}
