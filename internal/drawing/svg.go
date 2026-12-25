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
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A Theme is the light a drawing is made for.
type Theme int

// The themes. Auto follows the reader's screen, and is light in print.
const (
	Auto Theme = iota
	Light
	Dark
)

// sealed is the attribute that holds the file's seal; empty while the seal is
// worked out.
const sealed = ` data-seal="`

// Render writes the page as SVG, and seals it. The file needs nothing else: no
// font, no script and no network.
func Render(p *Page, theme Theme) []byte {
	w := &writer{page: p}
	w.body()
	out := w.file(theme)
	sum := sha256.Sum256(out)
	return bytes.Replace(out, []byte(sealed), []byte(sealed+hex.EncodeToString(sum[:])), 1)
}

// ErrEdited says that a drawing isn't as it was made.
var ErrEdited = errors.New("the drawing was changed by hand, or never sealed: draw it again from the ontology")

// Verify refuses a file that isn't byte for byte as Render made it.
func Verify(svg []byte) error {
	at := bytes.Index(svg, []byte(sealed))
	if at < 0 {
		return ErrEdited
	}
	at += len(sealed)
	end := at + 2*sha256.Size
	if end > len(svg) {
		return ErrEdited
	}
	seal := string(svg[at:end])
	sum := sha256.Sum256(slices.Concat(svg[:at], svg[end:]))
	if hex.EncodeToString(sum[:]) != seal {
		return ErrEdited
	}
	return nil
}

type writer struct {
	page  *Page
	out   strings.Builder
	inks  []Ink
	icons [][]byte
	// themed says that a picture has a version for each theme.
	themed bool
}

func (w *writer) printf(format string, args ...any) { fmt.Fprintf(&w.out, format, args...) }

func (w *writer) ink(i Ink, use string) string {
	if i == None {
		return ""
	}
	if !slices.Contains(w.inks, i) {
		w.inks = append(w.inks, i)
	}
	return use + "-" + i.Name
}

// class is the attribute for a fill and a stroke; without one of them the
// drawing says so.
func (w *writer) class(fill, stroke Ink) string {
	var names []string
	plain := ""
	if f := w.ink(fill, "f"); f != "" {
		names = append(names, f)
	} else {
		plain = ` fill="none"`
	}
	if s := w.ink(stroke, "s"); s != "" {
		names = append(names, s)
	}
	if len(names) == 0 {
		return plain
	}
	return fmt.Sprintf(` class="%s"%s`, strings.Join(names, " "), plain)
}

func (w *writer) body() {
	w.printf(`<rect width="%d" height="%d"%s/>`+"\n", w.page.W, w.page.H, w.class(Canvas, None))
	for _, holds := range []bool{true, false} {
		for _, s := range w.page.Shapes {
			if s.Holds == holds {
				w.shape(s)
			}
		}
		if holds {
			for _, l := range w.page.Lines {
				w.line(l)
			}
		}
	}
	for _, s := range w.page.keys {
		w.shape(s)
	}
	for _, l := range w.page.keyLines {
		w.line(l)
	}
	for _, t := range w.page.Texts {
		w.text(t)
	}
}

func (w *writer) file(theme Theme) []byte {
	var css, dark strings.Builder
	// The style of a drawing in a page would reach the page's other drawings
	// too, so its rules start with a name of its own.
	name := sha256.Sum256([]byte(w.out.String()))
	scope := ".d" + hex.EncodeToString(name[:4])
	fmt.Fprintf(&css, "%s text{font-family:Arial,Helvetica,'Liberation Sans',Arimo,sans-serif;white-space:pre}\n", scope)
	for _, i := range w.inks {
		first := i.Light
		if theme == Dark {
			first = i.Dark
		}
		fmt.Fprintf(&css, "%s .f-%s{fill:%s}%s .s-%s{stroke:%s}\n", scope, i.Name, first, scope, i.Name, first)
		fmt.Fprintf(&dark, "%s .f-%s{fill:%s}%s .s-%s{stroke:%s}\n", scope, i.Name, i.Dark, scope, i.Name, i.Dark)
	}
	if w.themed {
		shown, hidden := "on-light", "on-dark"
		if theme == Dark {
			shown, hidden = hidden, shown
		}
		fmt.Fprintf(&css, "%s .%s{display:inline}%s .%s{display:none}\n", scope, shown, scope, hidden)
		fmt.Fprintf(&dark, "%s .on-dark{display:inline}%s .on-light{display:none}\n", scope, scope)
	}
	if theme == Auto {
		fmt.Fprintf(&css, "@media screen and (prefers-color-scheme:dark){\n%s}\n", dark.String())
	}
	var out bytes.Buffer
	p := w.page
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" class="%s" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s" data-notation="%s" data-version="%s"%s">`+"\n",
		scope[1:], p.W, p.H, p.W, p.H, escape(p.Title+". "+p.Summary), escape(p.Notation), escape(p.Version), sealed)
	fmt.Fprintf(&out, "<!-- Made from the ontology by thopus. Don't edit: change the ontology and draw it again. -->\n")
	fmt.Fprintf(&out, "<title>%s</title>\n<desc>%s</desc>\n<style>\n%s</style>\n", escape(p.Title), escape(p.Summary), css.String())
	if len(w.icons) > 0 {
		out.WriteString("<defs>\n")
		for _, i := range w.icons {
			fmt.Fprintf(&out, `<image id="%s" width="100" height="100" href="data:image/svg+xml;base64,%s"/>`+"\n",
				iconID(i), base64.StdEncoding.EncodeToString(i))
		}
		out.WriteString("</defs>\n")
	}
	out.WriteString(w.out.String())
	out.WriteString("</svg>\n")
	return out.Bytes()
}

func iconID(svg []byte) string {
	sum := sha256.Sum256(svg)
	return "i" + hex.EncodeToString(sum[:6])
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "--", "- -").Replace(s)
}

func (w *writer) text(t Text) {
	extra := ""
	if t.Bold {
		extra += ` font-weight="bold"`
	}
	if t.Italic {
		extra += ` font-style="italic"`
	}
	if t.Anchor != AtStart && t.Anchor != "" {
		extra += fmt.Sprintf(` text-anchor="%s"`, t.Anchor)
	}
	if t.Up {
		extra = strings.ReplaceAll(extra, ` text-anchor="start"`, "")
		if !strings.Contains(extra, "text-anchor") {
			extra += ` text-anchor="middle"`
		}
		extra += fmt.Sprintf(` transform="rotate(-90 %d %d)"`, t.X, t.Y)
	}
	w.printf(`<text x="%d" y="%d" font-size="%d"%s%s>%s</text>`+"\n", t.X, t.Y, t.Size, extra, w.class(t.Ink, None), escape(t.S))
}

func tenths(n int) string {
	if n%10 == 0 {
		return fmt.Sprint(n / 10)
	}
	return fmt.Sprintf("%d.%d", n/10, n%10)
}

func (w *writer) stroke(l Look) string {
	if l.Stroke == None {
		return ""
	}
	s := fmt.Sprintf(` stroke-width="%s"`, tenths(l.Width))
	if l.Dash != Solid {
		s += fmt.Sprintf(` stroke-dasharray="%s"`, l.Dash)
	}
	return s
}

func (w *writer) shape(s Shape) {
	r, l := s.Rect, s.Look
	if s.Icon != nil {
		w.picture(s.Icon, r)
		return
	}
	attr := w.class(l.Fill, l.Stroke) + w.stroke(l)
	w.outline(r, l, attr)
	if l.Double {
		inner := l
		inner.Radius = max(l.Radius-3, 0)
		w.outline(r.Grow(-3), inner, attr)
	}
}

// picture shows an icon, and for a dark page the owner's own dark version.
func (w *writer) picture(i *Icon, r Rect) {
	show := func(svg []byte, class string) {
		if !slices.ContainsFunc(w.icons, func(have []byte) bool { return bytes.Equal(have, svg) }) {
			w.icons = append(w.icons, svg)
		}
		// The picture is 100 by 100 in the file; scale it in whole hundredths.
		w.printf(`<use href="#%s" transform="translate(%d %d) scale(%s)"%s/>`+"\n", iconID(svg), r.X, r.Y, hundredths(r.W), class)
	}
	if i.Dark == nil {
		show(i.SVG, "")
		return
	}
	show(i.SVG, ` class="on-light"`)
	show(i.Dark, ` class="on-dark"`)
	w.themed = true
}

func hundredths(n int) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }

func (w *writer) path(attr, format string, args ...any) {
	w.printf(`<path d="%s"%s/>`+"\n", fmt.Sprintf(format, args...), attr)
}

func (w *writer) outline(r Rect, l Look, attr string) {
	x, y, right, bottom := r.X, r.Y, r.Right(), r.Bottom()
	mid := r.Center()
	switch l.Form {
	case Box, Tab, Browser, Folder:
		w.panel(r, l, attr)
	case Circle:
		w.printf(`<circle cx="%d" cy="%d" r="%s"%s/>`+"\n", mid.X, mid.Y, tenths(r.W*5), attr)
	case Diamond:
		w.path(attr, "M%d %dL%d %dL%d %dL%d %dZ", mid.X, y, right, mid.Y, mid.X, bottom, x, mid.Y)
	case Cylinder:
		// The lid is an ellipse of 20 high.
		w.path(attr, "M%d %dA%d 10 0 0 1 %d %dV%dA%d 10 0 0 1 %d %dZM%d %dA%d 10 0 0 0 %d %d",
			x, y+10, r.W/2, right, y+10, bottom-10, r.W/2, x, bottom-10, x, y+10, r.W/2, right, y+10)
	case Pipe:
		w.path(attr, "M%d %dH%dA10 %d 0 0 1 %d %dH%dA10 %d 0 0 1 %d %dZM%d %dA10 %d 0 0 0 %d %d",
			x+10, y, right-10, r.H/2, right-10, bottom, x+10, r.H/2, x+10, y, right-10, y, r.H/2, right-10, bottom)
	case Person:
		// A head of 40 across that rests on the body.
		w.printf(`<rect x="%d" y="%d" width="%d" height="%d" rx="%d"%s/>`+"\n", x, y+36, r.W, r.H-36, l.Radius, attr)
		w.printf(`<circle cx="%d" cy="%d" r="19"%s/>`+"\n", mid.X, y+20, attr)
	case Rule:
		w.path(attr, "M%d %dL%d %d", x, y, right, bottom)
	default:
		w.marker(r, l, attr)
	}
}

// panel draws the rectangles, and those with something on them.
func (w *writer) panel(r Rect, l Look, attr string) {
	x, y, right, bottom := r.X, r.Y, r.Right(), r.Bottom()
	switch l.Form {
	case Tab:
		w.path(attr, "M%d %dH%dV%dL%d %dH%dZ", x, y, right, bottom-8, right-8, bottom, x)
	case Folder:
		w.path(attr, "M%d %dV%dH%dV%dH%dV%dZM%d %dH%d", x, bottom, y, x+r.W/3, y+14, right, bottom, x, y+14, x+r.W/3)
	default:
		w.printf(`<rect x="%d" y="%d" width="%d" height="%d"`, x, y, r.W, r.H)
		if l.Radius > 0 {
			w.printf(` rx="%d"`, l.Radius)
		}
		w.printf("%s/>\n", attr)
	}
	if l.Form == Browser {
		w.path(attr, "M%d %dH%dM%d %dH%d", x, y+16, right, x+36, y+8, right-10)
		for i := range 3 {
			w.printf(`<circle cx="%d" cy="%d" r="2"%s/>`+"\n", x+9+8*i, y+8, attr)
		}
	}
}

// marker draws the small signs that stand in a symbol.
func (w *writer) marker(r Rect, l Look, attr string) {
	x, y, right, bottom := r.X, r.Y, r.Right(), r.Bottom()
	mid := r.Center()
	switch l.Form {
	case Cross:
		w.path(attr, "M%d %dL%d %dM%d %dL%d %d", x, y, right, bottom, right, y, x, bottom)
	case Plus:
		w.path(attr, "M%d %dV%dM%d %dH%d", mid.X, y, bottom, x, mid.Y, right)
	case Pentagon:
		w.path(attr, "M%d %dL%d %dL%d %dH%dL%d %dZ", mid.X, y, right, y+r.H*2/5, right-r.W/5, bottom, x+r.W/5, x, y+r.H*2/5)
	case Clock:
		w.printf(`<circle cx="%d" cy="%d" r="%s"%s/>`+"\n", mid.X, mid.Y, tenths(r.W*5), attr)
		w.path(attr, "M%d %dV%dL%d %d", mid.X, y+3, mid.Y, mid.X+r.W/4, mid.Y+r.H/8)
	case Envelope:
		w.path(attr, "M%d %dH%dV%dH%dZL%d %dL%d %d", x, y, right, bottom, x, mid.X, mid.Y+1, right, y)
	case Figure:
		w.printf(`<circle cx="%d" cy="%d" r="%s"%s/>`+"\n", mid.X, y+r.H/4, tenths(r.W*5/2), attr)
		w.path(attr, "M%d %dV%dQ%d %d %d %dQ%d %d %d %dV%dZ", x, bottom, bottom-r.H/4, x, y+r.H/2, mid.X, y+r.H/2, right, y+r.H/2, right, bottom-r.H/4, bottom)
	case Gears:
		// Eight teeth: a ring that is drawn dashed around a circle.
		w.printf(`<circle cx="%d" cy="%d" r="%s"%s stroke-dasharray="3 2.5"/>`+"\n", mid.X, mid.Y, tenths(r.W*5-10), attr)
		w.printf(`<circle cx="%d" cy="%d" r="%s"%s/>`+"\n", mid.X, mid.Y, tenths(r.W*5-30), attr)
	}
}
