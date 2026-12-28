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

package logo

import (
	"fmt"
	"math"
	"strings"
)

// The pictures of the guidelines. Their letters are the reader's own font: a
// picture of a page can't load one, and nothing depends on their width.

// theme is the page that a picture stands on.
type theme struct{ suffix, text, line, good, bad string }

var themes = []theme{
	{"", "#4a5361", "#d5dbe4", "#1f7a36", "#c0282d"},
	{"-dark", "#b4bcc8", "#39404b", "#62d284", "#ff7b72"},
}

const blue = "#1459a6"

// sheet is a picture that grows tile by tile, from left to right.
type sheet struct {
	theme
	columns       int
	tile          point // the size of a tile
	b             strings.Builder
	count         int
	width, height float64
}

const (
	gap   = 16
	under = 38 // the room for the words below a tile
)

func newSheet(t theme, columns int, tile point) *sheet {
	return &sheet{theme: t, columns: columns, tile: tile, width: float64(columns)*(tile.x+gap) - gap}
}

// add draws a tile with words below it. content draws around the middle of the tile.
func (s *sheet) add(background, sign, words string, content string) {
	x := float64(s.count%s.columns) * (s.tile.x + gap)
	y := float64(s.count/s.columns) * (s.tile.y + under + gap)
	s.count++
	s.height = y + s.tile.y + under
	fmt.Fprintf(&s.b, `<g transform="translate(%s %s)"><rect x=".5" y=".5" width="%s" height="%s" rx="10" fill="%s" stroke="%s"/>`,
		number(x), number(y), number(s.tile.x-1), number(s.tile.y-1), background, s.line)
	fmt.Fprintf(&s.b, `<g transform="translate(%s %s)">%s</g>`, number(s.tile.x/2), number(s.tile.y/2), content)
	left := 2.0
	stroke := `<path fill="none" stroke="%s" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round" d="%s"/>`
	switch sign {
	case "good":
		fmt.Fprintf(&s.b, stroke, s.good, path{{'M', []point{{4, s.tile.y + 21}}}, {'L', []point{{9, s.tile.y + 26}}}, {'L', []point{{19, s.tile.y + 14}}}})
		left = 28
	case "bad":
		y := s.tile.y
		fmt.Fprintf(&s.b, stroke, s.bad, path{{'M', []point{{5, y + 14}}}, {'L', []point{{17, y + 26}}}, {'M', []point{{17, y + 14}}}, {'L', []point{{5, y + 26}}}})
		left = 28
	}
	fmt.Fprintf(&s.b, `<text x="%s" y="%s" fill="%s" font-family="Inter, system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="19">%s</text></g>`,
		number(left), number(s.tile.y+27), s.text, words)
}

// The margin keeps the tiles off the frame that the docs site draws around a picture.
func (s *sheet) svg(title string) []byte {
	const margin = 14
	return fmt.Appendf(nil, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"%[5]d %[5]d %[1]s %[2]s\" width=\"%[1]s\" height=\"%[2]s\" role=\"img\"><title>%[3]s</title>%[4]s</svg>\n",
		number(s.width+2*margin), number(s.height+2*margin), title, &s.b, -margin)
}

// middle is the drawing around the point 0, wide units wide.
func (l *logo) middle(d drawing, set string, wide float64) string {
	scale := wide / d.width
	return l.group(place(d.shapes, scale, -wide/2, -d.height*scale/2), set)
}

func (l *logo) examples() map[string][]byte {
	all := map[string][]byte{}
	put := func(name string, t theme, svg []byte) {
		all[Dir+"/examples/"+name+t.suffix+".svg"] = svg
	}
	ground := map[string]string{
		onLight: l.Colours[onLight]["background"], onDark: l.Colours[onDark]["background"], black: "#ffffff", white: blue,
	}
	variations := []struct {
		of    func(string) drawing
		wide  float64
		words string
	}{{l.horizontal, 172, "Horizontal"}, {l.stacked, 118, "Stacked"}, {l.alone, 150, "Name"}, {l.square, 92, "Mark"}}
	sets := []struct{ set, words string }{{onLight, "on light"}, {onDark, "on dark"}, {black, "black"}, {white, "white"}}
	for _, t := range themes {
		// A phone has two columns of the same tiles.
		for name, columns := range map[string]int{"overview": 4, "overview-phone": 2} {
			s := newSheet(t, columns, point{204, 150})
			for _, v := range variations {
				for _, c := range sets {
					s.add(ground[c.set], "", v.words+", "+c.words, l.middle(v.of(c.set), c.set, v.wide))
				}
			}
			put(name, t, s.svg("Every variation of the logo"))
		}
		put("clear-space", t, l.clearSpace(t))
		put("good", t, l.good(t))
		put("bad", t, l.bad(t))
	}
	return all
}

// clearSpace shows the room around the logo: half the mark's height.
func (l *logo) clearSpace(t theme) []byte {
	const wide, x, y = 380.0, 130.0, 96.0
	set := onLight
	if t.suffix != "" {
		set = onDark
	}
	d := l.horizontal(set)
	scale := wide / d.width
	high, room := d.height*scale, markHigh*scale/2
	var b strings.Builder
	box := func(x, y, w, h float64, more string) {
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" %s/>`, number(x), number(y), number(w), number(h), more)
	}
	box(x-room, y-room, wide+2*room, high+2*room, fmt.Sprintf(`rx="6" fill="%s" fill-opacity=".12" stroke="%[1]s" stroke-width="1.5" stroke-dasharray="6 5"`, l.colour("upper", set)))
	box(x, y, wide, high, fmt.Sprintf(`fill="%s"`, l.Colours[set]["background"]))
	b.WriteString(l.group(place(d.shapes, scale, x, y), set))
	for _, at := range []point{{x + wide/2, y - room/2}, {x + wide/2, y + high + room/2}, {x - room/2, y + high/2}, {x + wide + room/2, y + high/2}} {
		fmt.Fprintf(&b, `<text x="%s" y="%s" text-anchor="middle" fill="%s" font-family="Inter, system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="22" font-weight="600">½</text>`,
			number(at.x), number(at.y+8), t.text)
	}
	// How high the mark is, which the halves are of.
	top, end := y, y+markHigh*scale
	fmt.Fprintf(&b, `<path fill="none" stroke="%s" stroke-width="2" d="%s"/>`, t.text, path{
		{'M', []point{{56, top}}}, {'L', []point{{68, top}}}, {'M', []point{{62, top}}}, {'L', []point{{62, end}}}, {'M', []point{{56, end}}}, {'L', []point{{68, end}}}})
	fmt.Fprintf(&b, `<text x="40" y="%s" text-anchor="middle" fill="%s" font-family="Inter, system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="22" font-weight="600">1</text>`,
		number((top+end)/2+8), t.text)
	return fmt.Appendf(nil, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 640 %s\" width=\"640\" height=\"%[1]s\" role=\"img\"><title>The clear space around the logo</title>%s</svg>\n",
		number(math.Ceil(2*y+high)), &b)
}

const label = `<text text-anchor="middle" x="%s" y="%s" fill="%s" font-family="Inter, system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="%s" font-weight="600">%s</text>`

func (l *logo) good(t theme) []byte {
	s := newSheet(t, 2, point{292, 150})
	s.add("#ffffff", "good", "The dark letters on light", l.middle(l.horizontal(onLight), onLight, 220))
	s.add(l.Colours[onDark]["background"], "good", "The light letters on dark", l.middle(l.horizontal(onDark), onDark, 220))
	s.add(blue, "good", "White on a strong colour", l.middle(l.horizontal(white), white, 220))
	s.add("#ffffff", "good", "Your name first, ours smaller",
		fmt.Sprintf(label, "0", "-14", "#15181d", "32", "Shop Tools")+
			fmt.Sprintf(label, "-46", "36", "#4a5361", "17", "Works with")+
			fmt.Sprintf(`<g transform="translate(58 31)">%s</g>`, l.middle(l.horizontal(onLight), onLight, 100)))
	return s.svg("The logo, used well")
}

func (l *logo) bad(t theme) []byte {
	s := newSheet(t, 2, point{292, 150})
	logo := l.middle(l.horizontal(onLight), onLight, 220)
	turned := func(how, what string) string { return fmt.Sprintf(`<g transform="%s">%s</g>`, how, what) }
	s.add("#ffffff", "bad", "Stretched", turned("scale(1.15 .55)", logo))
	s.add("#ffffff", "bad", "Turned", turned("rotate(-14)", logo))
	other := &logoColours{l, map[string]string{"top": "#f3a6c8", "left": "#d63384", "right": "#8a1c54", "upper": "#20a39e", "lower": "#7fd1cd", name: "#d63384"}}
	s.add("#ffffff", "bad", "In other colours", other.middle(220))
	s.add("#4f7fb5", "bad", "Where it can't be seen well", logo)
	mark, _ := at(l.mark, 62, 60, -31)
	letters := l.alone(onLight)
	s.add("#ffffff", "bad", "Put together in another way",
		l.group(place(letters.shapes, .4, -122, -26), onLight)+l.group(mark, onLight))
	own, _ := at(l.mark, 62, -124, -31)
	s.add("#ffffff", "bad", "As your product's logo",
		l.group(own, onLight)+fmt.Sprintf(label, "40", "11", "#15181d", "31", "Shop Tools"))
	return s.svg("The logo, used badly")
}

// logoColours is the logo in colours that it doesn't have.
type logoColours struct {
	*logo
	colours map[string]string
}

func (l *logoColours) middle(wide float64) string {
	d := l.horizontal(onLight)
	scale := wide / d.width
	var b strings.Builder
	for _, s := range place(d.shapes, scale, -wide/2, -d.height*scale/2) {
		fmt.Fprintf(&b, `<path fill="%s" d="%s"/>`, l.colours[s.part], s.path)
	}
	return b.String()
}
