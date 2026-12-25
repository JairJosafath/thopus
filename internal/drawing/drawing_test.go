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

package drawing_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
)

var sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		"box":   {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 10},
		"ring":  {Form: drawing.Circle, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 10},
		"gate":  {Form: drawing.Diamond, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 10},
		"frame": {Form: drawing.Box, Stroke: drawing.Black, Width: 10},
	},
	Lines: map[string]drawing.Look{"line": {Stroke: drawing.Black, Width: 10, End: drawing.Filled}},
}

// two is a page with two boxes and a line, which breaks no rule.
func two() *drawing.Page {
	b := drawing.Builder{Sheet: sheet, Page: &drawing.Page{Title: "Two", Summary: "Two boxes.", Version: "v1", W: 400, H: 200}}
	b.Shape("box", "a", drawing.Rect{X: 20, Y: 20, W: 100, H: 60}, "")
	b.Shape("box", "b", drawing.Rect{X: 240, Y: 20, W: 100, H: 60}, "")
	b.Write([]string{"A"}, 40, drawing.Text{X: 70, Anchor: drawing.AtMiddle, Size: 12, Ink: drawing.Black, In: "a"})
	b.Line("line", "l", "a", "b", []drawing.Point{{X: 120, Y: 50}, {X: 240, Y: 50}})
	return b.Page
}

func TestCheck(t *testing.T) {
	t.Parallel()
	add := func(p *drawing.Page, kind, id string, r drawing.Rect) {
		drawing.Builder{Sheet: sheet, Page: p}.Shape(kind, id, r, "")
	}
	for name, tc := range map[string]struct {
		change func(*drawing.Page)
		rule   string
	}{
		"nothing wrong":        {func(*drawing.Page) {}, ""},
		"no title":             {func(p *drawing.Page) { p.Title = "" }, "title"},
		"no version":           {func(p *drawing.Page) { p.Version = "" }, "version"},
		"a box over another":   {func(p *drawing.Page) { p.Shapes[1].Rect.X = 100 }, "overlap"},
		"a box off the page":   {func(p *drawing.Page) { p.Shapes[1].Rect.X = 350 }, "cut-off"},
		"two with one id":      {func(p *drawing.Page) { p.Shapes[1].ID = "a" }, "names"},
		"a text out of a box":  {func(p *drawing.Page) { p.Texts[0].S = "A name that is too long for its box" }, "cut-off"},
		"an empty text":        {func(p *drawing.Page) { p.Texts[0].S = "" }, "labels"},
		"a text over a box":    {func(p *drawing.Page) { p.Texts[0].X, p.Texts[0].In = 240, "" }, "overlap"},
		"a text on the line":   {func(p *drawing.Page) { p.Texts[0].X, p.Texts[0].Y, p.Texts[0].In = 180, 54, "" }, "line-through-text"},
		"letters too small":    {func(p *drawing.Page) { p.Texts[0].Size = 9 }, "readable"},
		"grey letters":         {func(p *drawing.Page) { p.Texts[0].Ink = drawing.Faint }, "readable"},
		"black on black, dark": {func(p *drawing.Page) { p.Texts[0].Ink = drawing.Ink{Name: "x", Light: "#000000", Dark: "#111111"} }, "readable"},
		"a loose line":         {func(p *drawing.Page) { p.Lines[0].Points[1].X = 230 }, "loose-end"},
		"a line to nothing":    {func(p *drawing.Page) { p.Lines[0].To = "c" }, "loose-end"},
		"an askew line":        {func(p *drawing.Page) { p.Lines[0].Points[1].Y = 60 }, "straight"},
		"a line through a box": {func(p *drawing.Page) { add(p, "box", "c", drawing.Rect{X: 160, Y: 30, W: 40, H: 40}) }, "line-through-box"},
		"a line past a diamond's corner": {func(p *drawing.Page) {
			add(p, "gate", "c", drawing.Rect{X: 160, Y: 50, W: 40, H: 40})
		}, ""},
		"a line through a diamond": {func(p *drawing.Page) { add(p, "gate", "c", drawing.Rect{X: 160, Y: 35, W: 40, H: 40}) }, "line-through-box"},
		"a line that ends beside a circle": {func(p *drawing.Page) {
			p.Shapes[1].Kind, p.Shapes[1].Look = "ring", sheet.Shapes["ring"]
			p.Shapes[1].Rect = drawing.Rect{X: 240, Y: 50, W: 40, H: 40}
		}, "loose-end"},
		"two lines on each other": {func(p *drawing.Page) {
			l := p.Lines[0]
			l.ID = "m"
			p.Lines = append(p.Lines, l)
		}, "line-on-line"},
		"a line along a frame": {func(p *drawing.Page) {
			drawing.Builder{Sheet: sheet, Page: p}.Frame("frame", "f", drawing.Rect{X: 10, Y: 50, W: 380, H: 100}, "")
		}, "line-on-line"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := two()
			tc.change(p)
			broken := drawing.Check(p, sheet)
			if tc.rule == "" {
				if len(broken) > 0 {
					t.Error(broken)
				}
				return
			}
			if !slices.ContainsFunc(broken, func(b drawing.Broken) bool { return b.Rule == tc.rule }) {
				t.Errorf("want the rule %q broken, got %v", tc.rule, broken)
			}
		})
	}
}

func TestFinishGivesNoFileForABrokenPage(t *testing.T) {
	t.Parallel()
	p := two()
	p.Title = ""
	if file, broken := drawing.Finish(p, sheet, drawing.Auto, ""); file != nil || len(broken) != 1 {
		t.Errorf("got %v, %v", file, broken)
	}
}

func TestSeal(t *testing.T) {
	t.Parallel()
	svg := drawing.Render(two(), drawing.Auto)
	if err := drawing.Verify(svg); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(svg, drawing.Render(two(), drawing.Auto)) {
		t.Error("the same page gave two files")
	}
	for i := range svg {
		edited := slices.Clone(svg)
		edited[i] ^= 1
		if !errors.Is(drawing.Verify(edited), drawing.ErrEdited) {
			t.Fatalf("a change of byte %d isn't seen", i)
		}
	}
	for _, bad := range [][]byte{nil, []byte("<svg/>"), svg[:200], append(slices.Clone(svg), '\n')} {
		if drawing.Verify(bad) == nil {
			t.Errorf("%.40q passes", bad)
		}
	}
}

func TestThemes(t *testing.T) {
	t.Parallel()
	light, dark, auto := string(drawing.Render(two(), drawing.Light)), string(drawing.Render(two(), drawing.Dark)), string(drawing.Render(two(), drawing.Auto))
	if strings.Contains(light, "@media") || strings.Contains(dark, "@media") {
		t.Error("a drawing for one theme follows the screen")
	}
	if !strings.Contains(auto, "@media screen and (prefers-color-scheme:dark)") {
		t.Error("print must stay light: the dark colours are for a screen only")
	}
	if !strings.Contains(dark, drawing.Black.Dark) || strings.Contains(dark, drawing.Black.Light) {
		t.Error("the dark drawing has the light ink")
	}
}

func TestEscape(t *testing.T) {
	t.Parallel()
	p := two()
	p.Texts[0].S, p.Title = "<b>&", `"--><script>`
	svg := string(drawing.Render(p, drawing.Auto))
	if strings.Contains(svg, "<script>") || strings.Contains(svg, "<b>") || !strings.Contains(svg, "&lt;b&gt;&amp;") {
		t.Error("text from the ontology becomes markup")
	}
}

func TestContrast(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want int
	}{{"#000000", "#ffffff", 2100}, {"#ffffff", "#000000", 2100}, {"#777777", "#ffffff", 447}, {"#123456", "#123456", 100}} {
		if got, err := drawing.Contrast(tc.a, tc.b); err != nil || got != tc.want {
			t.Errorf("%s on %s: %d %v, want %d", tc.a, tc.b, got, err, tc.want)
		}
	}
	if _, err := drawing.Contrast("red", "#ffffff"); err == nil {
		t.Error("a word passes as a colour")
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "word", "Rents a home in England and wants the deposit back.", "Averyveryverylongwordthatfitsnowhere here"} {
		lines := drawing.Wrap(s, 12, false, 100)
		if strings.Join(lines, " ") != s {
			t.Errorf("%q lost words: %q", s, lines)
		}
		for _, l := range lines {
			if strings.Contains(l, " ") && drawing.TextWidth(l, 12, false) > 100 {
				t.Errorf("%q is wider than it may be", l)
			}
		}
	}
	if drawing.TextWidth("iii", 12, false) >= drawing.TextWidth("WWW", 12, false) || drawing.TextWidth("A", 12, true) < drawing.TextWidth("A", 12, false) {
		t.Error("the widths aren't those of Arial")
	}
}
