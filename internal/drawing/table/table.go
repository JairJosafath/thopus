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

// Package table draws the tables of the notations that are one: it wraps what
// stands in the cells, makes every column and row as large as that needs, and
// puts a line, or two, between them.
package table

import (
	"fmt"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// TextSize is the size of the letters in a cell.
const TextSize = 12

const (
	padX  = 10
	padY  = 7
	twice = 4 // between the two lines of a double line
)

// A Cell is one field of a table.
type Cell struct {
	Kind   string // of the notation's sheet
	Says   string
	Bold   bool
	Italic bool
	Middle bool // its text stands in the middle, not at the left
	Span   int  // the columns it covers; 0 is one
}

// A Table is what to draw. Every row covers all columns.
type Table struct {
	Widths []int // the widest that the text of each column may be
	Rows   [][]Cell
	// DoubleAfterRow and DoubleAfterColumn have two lines after them.
	DoubleAfterRow, DoubleAfterColumn []int
}

// The kinds of a table's lines, which a sheet with a table has.
const (
	Edge = "table"
	Rule = "rule"
)

// A placed cell.
type placed struct {
	Cell
	first, last int
	lines       []string
}

// Draw puts the table on the page with its top left at x, y, and gives its
// rectangle.
func (t Table) Draw(b drawing.Builder, id string, x, y int) drawing.Rect {
	widths := make([]int, len(t.Widths))
	rows := make([][]placed, len(t.Rows))
	heights := make([]int, len(t.Rows))
	for r, row := range t.Rows {
		c := 0
		for _, cell := range row {
			p := placed{Cell: cell, first: c, last: c + max(cell.Span, 1) - 1}
			c = p.last + 1
			if p.first == p.last {
				p.lines = drawing.Wrap(cell.Says, TextSize, cell.Bold, t.Widths[p.first])
				widths[p.first] = max(widths[p.first], drawing.Widest(p.lines, TextSize, cell.Bold)+2*padX)
			}
			rows[r] = append(rows[r], p)
		}
	}
	gap := func(after int, doubles []int) int {
		for _, d := range doubles {
			if d == after {
				return twice
			}
		}
		return 0
	}
	between := func(first, last int) int {
		w := 0
		for c := first; c <= last; c++ {
			w += widths[c]
			if c < last {
				w += gap(c, t.DoubleAfterColumn)
			}
		}
		return w
	}
	for r, row := range rows {
		for i := range row {
			p := &row[i]
			if p.first != p.last {
				if short := drawing.TextWidth(p.Says, TextSize, p.Bold) + 2*padX - between(p.first, p.last); short > 0 {
					widths[p.last] += short
				}
				p.lines = drawing.Wrap(p.Says, TextSize, p.Bold, between(p.first, p.last)-2*padX)
			}
			heights[r] = max(heights[r], max(len(p.lines), 1)*drawing.LineHeight(TextSize)+2*padY)
		}
	}
	whole := drawing.Rect{X: x, Y: y, W: between(0, len(widths)-1)}
	for r := range heights {
		whole.H += heights[r] + gap(r, t.DoubleAfterRow)
	}
	b.Frame(Edge, id, whole, "")
	rule := func(name string, r drawing.Rect) { b.Shape(Rule, id+" "+name, r, id) }
	top := y
	for r, row := range rows {
		for _, p := range row {
			cell := drawing.Rect{X: x, Y: top, W: between(p.first, p.last), H: heights[r]}
			if p.first > 0 {
				cell.X = x + between(0, p.first-1) + gap(p.first-1, t.DoubleAfterColumn)
			}
			t.cell(b, fmt.Sprintf("%s row %d column %d", id, r+1, p.first+1), id, cell, p)
			if p.last == len(widths)-1 {
				continue
			}
			rule(fmt.Sprintf("right of %d,%d", r+1, p.last+1), drawing.Rect{X: cell.Right(), Y: top, H: heights[r]})
			if gap(p.last, t.DoubleAfterColumn) > 0 {
				rule(fmt.Sprintf("right again of %d,%d", r+1, p.last+1), drawing.Rect{X: cell.Right() + twice, Y: top, H: heights[r]})
			}
		}
		top += heights[r]
		if r == len(rows)-1 {
			break
		}
		rule(fmt.Sprintf("below %d", r+1), drawing.Rect{X: x, Y: top, W: whole.W})
		if gap(r, t.DoubleAfterRow) > 0 {
			top += twice
			rule(fmt.Sprintf("again below %d", r+1), drawing.Rect{X: x, Y: top, W: whole.W})
		}
	}
	return whole
}

func (t Table) cell(b drawing.Builder, name, in string, r drawing.Rect, p placed) {
	b.Shape(p.Kind, name, r, in)
	text := drawing.Text{Kind: "cell", X: r.X + padX, Anchor: drawing.AtStart, Size: TextSize, Bold: p.Bold, Italic: p.Italic, Ink: drawing.Black, In: name}
	if p.Middle {
		text.X, text.Anchor = r.Center().X, drawing.AtMiddle
	}
	b.Write(p.lines, r.Y+padY, text)
}
