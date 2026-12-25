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

package layout

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// outside is the room around the drawing for lines that go around it. What
// isn't used is cut off at the end.
const outside = 8 * Step

// sheet turns an arrangement into places on the page.
type sheet struct {
	g          *Graph
	at         [][2]int
	cols, rows int
	// more is what the gutters got besides the least they need.
	moreX, moreY []int

	nodes  []drawing.Rect
	groups []drawing.Rect
	names  []drawing.Rect
	w, h   int
}

// span is what a group covers of the table.
type span struct{ c0, r0, c1, r1 int }

// draw lays out one arrangement: places the boxes, routes the lines, and gives
// the gutters more room where a line had none.
func (g *Graph) draw(cells []cell) (*Result, error) {
	p := g.placer()
	at, cols, rows := p.flat(cells)
	s := &sheet{g: g, at: at, cols: max(cols, 1), rows: rows}
	s.moreX, s.moreY = make([]int, s.cols+1), make([]int, rows+1)
	for range widenings {
		s.place()
		r := newRouter(s)
		failed := r.all()
		if len(failed) == 0 {
			return s.result(r), nil
		}
		for _, end := range failed {
			c, r := at[end][0], at[end][1]
			if !g.Nodes[end].Wide {
				s.moreX[c] += 2 * Step
				s.moreX[c+1] += 2 * Step
			}
			s.moreY[r] += 2 * Step
			s.moreY[r+1] += 2 * Step
		}
	}
	return nil, fmt.Errorf("%w, however wide the drawing", ErrNoWay)
}

func (s *sheet) spans() []span {
	out := make([]span, len(s.g.Groups))
	for i, gr := range s.g.Groups {
		sp := span{unreachable, unreachable, -1, -1}
		for j, n := range s.g.Nodes {
			if n.Wide || !s.g.inside(n.In, gr.ID) {
				continue
			}
			sp.c0, sp.r0 = min(sp.c0, s.at[j][0]), min(sp.r0, s.at[j][1])
			sp.c1, sp.r1 = max(sp.c1, s.at[j][0]), max(sp.r1, s.at[j][1])
		}
		out[i] = sp
	}
	// A lane is as wide as its pool, and so is a pool with lanes the table.
	for i, gr := range s.g.Groups {
		if gr.Lane {
			out[i].c0, out[i].c1 = 0, s.cols-1
			if in := s.g.group(gr.In); in >= 0 {
				out[in].c0, out[in].c1 = 0, s.cols-1
			}
		}
	}
	return out
}

// insets is how far each frame lies outside its outermost boxes, on the left,
// the top, the right and the bottom.
func (s *sheet) insets(spans []span) [][4]int {
	out := make([][4]int, len(s.g.Groups))
	done := make([]bool, len(s.g.Groups))
	var fill func(int)
	fill = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		var in [4]int
		for j, child := range s.g.Groups {
			if child.In != s.g.Groups[i].ID {
				continue
			}
			fill(j)
			a, b := spans[i], spans[j]
			for side, same := range [4]bool{a.c0 == b.c0, a.r0 == b.r0, a.c1 == b.c1, a.r1 == b.r1} {
				if same {
					in[side] = max(in[side], out[j][side])
				}
			}
		}
		gr := s.g.Groups[i]
		for side := range in {
			in[side] += gr.Pad
		}
		switch gr.Name {
		case NameOnTop:
			in[1] += gr.NameH
		case NameBelow:
			in[3] += gr.NameH
		case NameAtLeft:
			in[0] += gr.NameW
		}
		out[i] = in
	}
	for i := range out {
		fill(i)
	}
	return out
}

// place gives every box and frame its rectangle.
func (s *sheet) place() {
	g := s.g
	spans := s.spans()
	insets := s.insets(spans)
	colW, rowH := make([]int, s.cols), make([]int, s.rows)
	for i, n := range g.Nodes {
		if !n.Wide {
			colW[s.at[i][0]] = max(colW[s.at[i][0]], n.W)
		}
		rowH[s.at[i][1]] = max(rowH[s.at[i][1]], n.H)
	}
	gapX, gapY := s.gaps(spans, insets)
	s.widen(spans, insets, colW, rowH, gapX, gapY)
	colX, rowY := make([]int, s.cols), make([]int, s.rows)
	x, y := 0, 0
	for c := range colX {
		x += gapX[c]
		colX[c] = x
		x += colW[c]
	}
	for r := range rowY {
		y += gapY[r]
		rowY[r] = y
		y += rowH[r]
	}
	s.w, s.h = x+gapX[s.cols], y+gapY[s.rows]
	s.frames(spans, insets, colX, colW, rowY, rowH)
	left, right := s.w, 0
	for _, r := range s.groups {
		left, right = min(left, r.X), max(right, r.Right())
	}
	for c := range colX {
		left, right = min(left, colX[c]), max(right, colX[c]+colW[c])
	}
	s.nodes = make([]drawing.Rect, len(g.Nodes))
	for i, n := range g.Nodes {
		c, r := s.at[i][0], s.at[i][1]
		if n.Wide {
			s.nodes[i] = drawing.Rect{X: left, Y: rowY[r], W: right - left, H: n.H}
			continue
		}
		up := (rowH[r] - n.H) / 2
		if n.Below > 0 {
			up = 0 // symbols of one row stand on one line, whatever their names
		}
		s.nodes[i] = drawing.Rect{X: colX[c] + (colW[c]-n.W)/2, Y: rowY[r] + up, W: n.W, H: n.H}
	}
}

// gaps is the room before each column and row, and after the last.
func (s *sheet) gaps(spans []span, insets [][4]int) (gapX, gapY []int) {
	g := s.g
	gapX, gapY = make([]int, s.cols+1), make([]int, s.rows+1)
	for c := range gapX {
		gapX[c] = g.Gutter
	}
	for r := range gapY {
		gapY[r] = g.Gutter
	}
	for i, e := range g.Edges {
		s.labelRoom(i, e, gapX, gapY)
	}
	gapX[0], gapX[s.cols], gapY[0], gapY[s.rows] = outside, outside, outside, outside
	starts, ends := make([][2]int, max(s.cols, s.rows)+1), make([][2]int, max(s.cols, s.rows)+1)
	laneStarts, laneEnds := make([]bool, s.rows+1), make([]bool, s.rows+1)
	for i, sp := range spans {
		if sp.c1 < 0 {
			continue
		}
		starts[sp.c0][0] = max(starts[sp.c0][0], insets[i][0])
		starts[sp.r0][1] = max(starts[sp.r0][1], insets[i][1])
		ends[sp.c1+1][0] = max(ends[sp.c1+1][0], insets[i][2])
		ends[sp.r1+1][1] = max(ends[sp.r1+1][1], insets[i][3])
		if g.Groups[i].Lane {
			laneStarts[sp.r0], laneEnds[sp.r1+1] = true, true
		}
	}
	for c := range gapX {
		gapX[c] += starts[c][0] + ends[c][0] + s.moreX[c]
	}
	for r := range gapY {
		if laneStarts[r] && laneEnds[r] {
			gapY[r] = 0 // two lanes share their line
		}
		gapY[r] += starts[r][1] + ends[r][1]
		if !laneStarts[r] || !laneEnds[r] {
			gapY[r] += s.moreY[r]
		}
	}
	return gapX, gapY
}

// labelRoom makes the gutter between two neighbours wide enough for the label
// of the line between them.
func (s *sheet) labelRoom(_ int, e Edge, gapX, gapY []int) {
	a, b := s.g.index(e.From), s.g.index(e.To)
	ca, cb, ra, rb := s.at[a][0], s.at[b][0], s.at[a][1], s.at[b][1]
	ends := e.StartRoom + e.EndRoom
	if ra == rb && abs(ca-cb) == 1 && !s.g.Nodes[a].Wide && !s.g.Nodes[b].Wide {
		gapX[max(ca, cb)] = max(gapX[max(ca, cb)], roundUp(e.LabelW+ends))
	}
	if abs(ra-rb) == 1 {
		gapY[max(ra, rb)] = max(gapY[max(ra, rb)], roundUp(e.LabelH+ends))
	}
}

func roundUp(n int) int { return (n + Step - 1) / Step * Step }

// widen makes a frame large enough for its name.
func (s *sheet) widen(spans []span, insets [][4]int, colW, rowH, gapX, gapY []int) {
	for i, sp := range spans {
		gr := s.g.Groups[i]
		if sp.c1 < 0 {
			continue
		}
		inner, high := insets[i][0]+insets[i][2], insets[i][1]+insets[i][3]
		for c := sp.c0; c <= sp.c1; c++ {
			inner += colW[c]
			if c > sp.c0 {
				inner += gapX[c]
			}
		}
		for r := sp.r0; r <= sp.r1; r++ {
			high += rowH[r]
			if r > sp.r0 {
				high += gapY[r]
			}
		}
		if gr.Name == NameAtLeft {
			if short := gr.NameH + 2*Step - high; short > 0 {
				rowH[sp.r1] += Up(short)
			}
		} else if short := gr.NameW + 2*Step - inner; short > 0 {
			colW[sp.c1] += Up(short)
		}
	}
}

func (s *sheet) frames(spans []span, insets [][4]int, colX, colW, rowY, rowH []int) {
	s.groups = make([]drawing.Rect, len(spans))
	s.names = make([]drawing.Rect, len(spans))
	for i, sp := range spans {
		if sp.c1 < 0 {
			continue
		}
		x, y := colX[sp.c0]-insets[i][0], rowY[sp.r0]-insets[i][1]
		s.groups[i] = drawing.Rect{
			X: x, Y: y,
			W: colX[sp.c1] + colW[sp.c1] + insets[i][2] - x,
			H: rowY[sp.r1] + rowH[sp.r1] + insets[i][3] - y,
		}
	}
	for i, gr := range s.g.Groups {
		if in := s.g.group(gr.In); gr.Lane && in >= 0 {
			pool := s.groups[in]
			s.groups[i].X = pool.X + s.g.Groups[in].NameW
			s.groups[i].W = pool.Right() - s.groups[i].X
		}
	}
	for i, gr := range s.g.Groups {
		r := s.groups[i]
		switch gr.Name {
		case NameOnTop:
			s.names[i] = drawing.Rect{X: r.X, Y: r.Y, W: gr.NameW, H: gr.NameH}
		case NameBelow:
			s.names[i] = drawing.Rect{X: r.X, Y: r.Bottom() - gr.NameH, W: gr.NameW, H: gr.NameH}
		case NameAtLeft:
			s.names[i] = drawing.Rect{X: r.X, Y: r.Y, W: gr.NameW, H: r.H}
		}
	}
}

// result cuts the page to what is on it.
func (s *sheet) result(r *router) *Result {
	left, top, right, bottom := s.w, s.h, 0, 0
	take := func(x drawing.Rect) {
		left, top = min(left, x.X), min(top, x.Y)
		right, bottom = max(right, x.Right()), max(bottom, x.Bottom())
	}
	for _, n := range s.nodes {
		take(n)
	}
	for i := range s.groups {
		if s.groups[i].W > 0 {
			take(s.groups[i])
		}
	}
	for i, n := range s.g.Nodes {
		if n.NameW > 0 {
			take(r.names[i])
		}
	}
	score := 0
	for i, e := range s.g.Edges {
		way := r.routes[i]
		for j, p := range way.Points {
			take(drawing.Rect{X: p.X, Y: p.Y})
			if j > 0 {
				score += abs(p.X-way.Points[j-1].X) + abs(p.Y-way.Points[j-1].Y)
			}
		}
		score += priceBend * (len(way.Points) - 2)
		if e.LabelW > 0 {
			take(way.Label)
		}
	}
	score += r.crossed()*priceCrossing + 2*(right-left) + 2*(bottom-top)
	// Two pixels more, for the weight of a line on the edge.
	left, top, right, bottom = left-2, top-2, right+2, bottom+2
	move := func(x drawing.Rect) drawing.Rect {
		return drawing.Rect{X: x.X - left, Y: x.Y - top, W: x.W, H: x.H}
	}
	res := &Result{
		W: right - left, H: bottom - top, Score: score,
		Nodes: map[string]drawing.Rect{}, Groups: map[string]drawing.Rect{},
		Names: map[string]drawing.Rect{}, Edges: map[string]Route{},
	}
	for i, n := range s.g.Nodes {
		res.Nodes[n.ID] = move(s.nodes[i])
		if n.NameW > 0 {
			res.Names[n.ID] = move(r.names[i])
		}
	}
	for i, gr := range s.g.Groups {
		res.Groups[gr.ID], res.Names[gr.ID] = move(s.groups[i]), move(s.names[i])
	}
	for i, e := range s.g.Edges {
		way := r.routes[i]
		moved := Route{}
		for _, p := range way.Points {
			moved.Points = append(moved.Points, drawing.Point{X: p.X - left, Y: p.Y - top})
		}
		if e.LabelW > 0 {
			moved.Label = move(way.Label)
		}
		res.Edges[e.ID] = moved
	}
	return res
}

// order is the edges, nearest boxes first: they have the fewest ways.
func (s *sheet) order() []int {
	out := make([]int, len(s.g.Edges))
	far := make([]int, len(s.g.Edges))
	for i, e := range s.g.Edges {
		out[i] = i
		a, b := s.nodes[s.g.index(e.From)].Center(), s.nodes[s.g.index(e.To)].Center()
		far[i] = abs(a.X-b.X) + abs(a.Y-b.Y)
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(far[a], far[b]) })
	return out
}
