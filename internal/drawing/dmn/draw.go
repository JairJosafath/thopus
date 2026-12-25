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

package dmn

import (
	"fmt"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/table"
)

// The kinds of shapes and texts that are named more than once.
const (
	hitPolicy  = "hit policy"
	annotation = "annotation"
	entry      = "entry"
)

const (
	nameSize = 13
	column   = 150
	noteWide = 230
)

// The colours that DMN's own examples have.
var (
	inputs  = drawing.Ink{Name: "input", Light: "#cfe3f5", Dark: "#1f3b57"}
	outputs = drawing.Ink{Name: "output", Light: "#f6d9dc", Dark: "#56282f"}
)

// Sheet is how a decision table looks. DMN asks for no legend.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		table.Edge:      {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15},
		table.Rule:      {Form: drawing.Rule, Stroke: drawing.Black, Width: 10},
		"decision name": {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15},
		hitPolicy:       {Form: drawing.Box, Fill: drawing.Canvas},
		"input":         {Form: drawing.Box, Fill: inputs},
		"output":        {Form: drawing.Box, Fill: outputs},
		annotation:      {Form: drawing.Box, Fill: drawing.Canvas},
		"rule number":   {Form: drawing.Box, Fill: drawing.Canvas},
		entry:           {Form: drawing.Box, Fill: drawing.Canvas},
	},
}

// Draw checks the table and makes its file. With anything broken there is no
// file.
func Draw(t Table, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(t); len(broken) > 0 {
		return nil, broken, nil
	}
	file, broken := drawing.Finish(Lay(t, version), Sheet, theme, Text(t, version))
	return file, broken, nil
}

// Lay puts the table on a page, checked by nobody yet.
func Lay(t Table, version string) *drawing.Page {
	notes, values := false, false
	for _, r := range t.Rules {
		notes = notes || r.Note != ""
	}
	for _, c := range append(append([]Clause{}, t.Inputs...), t.Outputs...) {
		values = values || len(c.Values) > 0
	}
	grid := table.Table{Widths: []int{30}, DoubleAfterRow: []int{0}, DoubleAfterColumn: []int{len(t.Inputs)}}
	head := []table.Cell{{Kind: hitPolicy, Says: string(t.Hit), Bold: true, Middle: true}}
	allowed := []table.Cell{{Kind: hitPolicy}}
	clause := func(kind string, c Clause) {
		grid.Widths = append(grid.Widths, column)
		head = append(head, table.Cell{Kind: kind, Says: c.Name, Bold: true, Middle: true})
		allowed = append(allowed, table.Cell{Kind: kind, Says: strings.Join(c.Values, ", "), Italic: true, Middle: true})
	}
	for _, c := range t.Inputs {
		clause("input", c)
	}
	for _, c := range t.Outputs {
		clause("output", c)
	}
	if notes {
		grid.DoubleAfterColumn = append(grid.DoubleAfterColumn, len(t.Inputs)+len(t.Outputs))
		grid.Widths = append(grid.Widths, noteWide)
		head = append(head, table.Cell{Kind: annotation, Says: "Why", Bold: true, Middle: true})
		allowed = append(allowed, table.Cell{Kind: annotation})
	}
	grid.Rows = append(grid.Rows, head)
	if values {
		grid.Rows, grid.DoubleAfterRow = append(grid.Rows, allowed), []int{1}
	}
	for i, r := range t.Rules {
		row := []table.Cell{{Kind: "rule number", Says: fmt.Sprint(i + 1), Middle: true}}
		for _, e := range append(append([]string{}, r.In...), r.Out...) {
			// The examples of the standard have words in italics, and tests of numbers not.
			t, err := parse(e)
			row = append(row, table.Cell{Kind: entry, Says: e, Middle: true, Italic: err != nil || len(t.words) > 0})
		}
		if notes {
			row = append(row, table.Cell{Kind: entry, Says: r.Note})
		}
		grid.Rows = append(grid.Rows, row)
	}
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "dmn-table", Title: Title(t), Version: version,
		Summary: fmt.Sprintf("%d inputs, %d outputs and %d rules; the text form has each.", len(t.Inputs), len(t.Outputs), len(t.Rules)),
	}}
	// The decision's name stands in a box on the table's top left edge.
	name := drawing.Rect{W: drawing.TextWidth(t.Name, nameSize, true) + 24, H: 28}
	b.Shape("decision name", "decision", name, "")
	b.Write([]string{t.Name}, 6, drawing.Text{Kind: "name", X: 12, Anchor: drawing.AtStart, Size: nameSize, Bold: true, Ink: drawing.Black, In: "decision"})
	whole := grid.Draw(b, "decision table", 0, name.H)
	b.W, b.H = max(whole.W, name.W), whole.Bottom()
	b.Notes = []string{hits[t.Hit] + " A dash: any value."}
	b.Dress()
	return b.Page
}
