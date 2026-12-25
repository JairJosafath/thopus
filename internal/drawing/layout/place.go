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
	"slices"
)

// A cell is a place in the table of boxes: a column, a band, and a row in the
// band.
type cell struct{ col, band, sub int }

// The costs of an arrangement: what a person would dislike in it.
const (
	costStep      = 10  // for each cell between two linked boxes
	costBend      = 7   // when they aren't in one row or column
	costBehind    = 22  // when a line goes against the reading direction
	costBeside    = 5   // when it doesn't go forward either
	costThrough   = 24  // for a box in the straight way between them
	costCrossing  = 20  // for two lines that cross
	costTogether  = 14  // for two lines in the same stretch
	costStranger  = 400 // a box within the frame of a group it isn't in
	costFrames    = 500 // two frames over each other
	costTable     = 3   // for each row and column
	costEmpty     = 1
	costLeftward  = 4 // when a line of a page that reads down goes left
	costLate      = 6 // for each row or column before what starts the story
	sweeps        = 60
	starts        = 12
	spareRows     = 1
	unreachable   = 1 << 30
	lcgMultiplier = 6364136223846793005
	lcgIncrement  = 1442695040888963407
)

// placer searches for a good arrangement.
type placer struct {
	g     *Graph
	edges [][2]int
	loose []bool
	group [][]int // for each group, its nodes
	apart [][2]int
	in    [][]bool // node in group
	bands int
	subs  int
	cols  int
	rank  []int
	// sources are the boxes that lines leave and none enters: with one, it is
	// where the reader starts.
	sources []int
	ends    [][2][2]int // room for cost to work in
}

// A placing is a cell for every box, and what is wrong with it.
type placing struct {
	cells []cell
	cost  int
}

// arrange gives the best arrangements it finds, best first.
func (g *Graph) arrange(want, starts int) []placing {
	p := g.placer()
	var all []placing
	random := uint64(811)
	next := func(n int) int {
		random = random*lcgMultiplier + lcgIncrement
		return int((random >> 33) % uint64(n)) //nolint:gosec // n is the size of a slice
	}
	for start := range starts {
		cells := p.first()
		if start > 0 {
			for range len(cells) * min(start, 6) / 3 {
				a, b := next(len(cells)), next(len(cells))
				if g.Nodes[a].Band == g.Nodes[b].Band && !g.Nodes[a].Wide && !g.Nodes[b].Wide {
					cells[a], cells[b] = cells[b], cells[a]
				}
			}
		}
		cost := p.improve(cells)
		if !slices.ContainsFunc(all, func(f placing) bool { return slices.Equal(f.cells, cells) }) {
			all = append(all, placing{cells, cost})
		}
	}
	slices.SortStableFunc(all, func(a, b placing) int { return cmp.Compare(a.cost, b.cost) })
	return all[:min(want, len(all))]
}

func (g *Graph) placer() *placer {
	p := &placer{g: g}
	for _, e := range g.Edges {
		p.edges = append(p.edges, [2]int{g.index(e.From), g.index(e.To)})
		p.loose = append(p.loose, e.Loose)
	}
	for i, gr := range g.Groups {
		var nodes []int
		in := make([]bool, len(g.Nodes))
		for j, n := range g.Nodes {
			if g.inside(n.In, gr.ID) {
				nodes = append(nodes, j)
				in[j] = true
			}
		}
		if gr.Lane {
			nodes = nil // its band keeps it together
		}
		p.group = append(p.group, nodes)
		p.in = append(p.in, in)
		for j := range i {
			o := g.Groups[j]
			if !gr.Lane && !o.Lane && !g.inside(gr.ID, o.ID) && !g.inside(o.ID, gr.ID) {
				p.apart = append(p.apart, [2]int{j, i})
			}
		}
	}
	size := make([]int, 1)
	for _, n := range g.Nodes {
		p.bands = max(p.bands, n.Band+1)
		for len(size) < p.bands {
			size = append(size, 0)
		}
		size[n.Band]++
	}
	p.ranks()
	for i := range g.Nodes {
		in := slices.ContainsFunc(p.edges, func(e [2]int) bool { return e[1] == i })
		out := slices.ContainsFunc(p.edges, func(e [2]int) bool { return e[0] == i })
		if out && !in {
			p.sources = append(p.sources, i)
		}
	}
	if len(p.sources) != 1 {
		p.sources = nil
	}
	widest := 0
	for _, r := range p.rank {
		widest = max(widest, r+1)
	}
	if g.Flow == Right {
		p.cols = widest + 1
		p.subs = 4
	} else {
		p.cols = min(max(4, len(g.Nodes)/2), 7)
		p.subs = widest + spareRows
	}
	for _, s := range size {
		for p.cols*p.subs < s+2 {
			p.cols++
		}
	}
	return p
}

// ranks gives each box its distance from the start, along the lines that set
// the order. A line that closes a circle doesn't count.
func (p *placer) ranks() {
	n := len(p.g.Nodes)
	p.rank = make([]int, n)
	state := make([]int, n)
	var order []int
	back := make([]bool, len(p.edges))
	var visit func(int)
	visit = func(v int) {
		state[v] = 1
		for i, e := range p.edges {
			if e[0] != v || p.loose[i] {
				continue
			}
			switch state[e[1]] {
			case 0:
				visit(e[1])
			case 1:
				back[i] = true
			}
		}
		state[v] = 2
		order = append(order, v)
	}
	for v := range n {
		entered := slices.ContainsFunc(p.edges, func(e [2]int) bool { return e[1] == v })
		if !entered && state[v] == 0 {
			visit(v)
		}
	}
	for v := range n {
		if state[v] == 0 {
			visit(v)
		}
	}
	slices.Reverse(order)
	for _, v := range order {
		for i, e := range p.edges {
			if e[0] == v && !back[i] && !p.loose[i] {
				p.rank[e[1]] = max(p.rank[e[1]], p.rank[v]+1)
			}
		}
	}
}

// first puts every box at its rank, and beside the others there.
func (p *placer) first() []cell {
	cells := make([]cell, len(p.g.Nodes))
	taken := map[cell]bool{}
	for i, n := range p.g.Nodes {
		c := cell{band: n.Band}
		for {
			if p.g.Flow == Right {
				c.col = min(p.rank[i], p.cols-1)
			} else {
				c.sub = min(p.rank[i], p.subs-1)
			}
			if !p.slide(&c, taken) {
				// The rank is full: anywhere in the band.
				p.anywhere(&c, taken)
			}
			break
		}
		taken[c] = true
		cells[i] = c
	}
	return cells
}

func (p *placer) slide(c *cell, taken map[cell]bool) bool {
	if p.g.Flow == Right {
		for c.sub = 0; c.sub < p.subs; c.sub++ {
			if !taken[*c] {
				return true
			}
		}
		return false
	}
	for c.col = 0; c.col < p.cols; c.col++ {
		if !taken[*c] {
			return true
		}
	}
	return false
}

func (p *placer) anywhere(c *cell, taken map[cell]bool) {
	for c.sub = 0; c.sub < p.subs; c.sub++ {
		for c.col = 0; c.col < p.cols; c.col++ {
			if !taken[*c] {
				return
			}
		}
	}
}

// improve moves one box at a time to a better place, or swaps two, until
// nothing helps.
func (p *placer) improve(cells []cell) int {
	cost := p.cost(cells, unreachable)
	for range sweeps {
		before := cost
		for i := range cells {
			if p.g.Nodes[i].Wide {
				continue
			}
			cost = p.bestPlace(cells, i, cost)
		}
		if cost >= before {
			break
		}
	}
	return cost
}

func (p *placer) bestPlace(cells []cell, i, cost int) int {
	home := cells[i]
	best, swap := home, -1
	for sub := range p.subs {
		for col := range p.cols {
			c := cell{col, home.band, sub}
			if c == home {
				continue
			}
			other := slices.Index(cells, c)
			cells[i] = c
			if other >= 0 {
				cells[other] = home
			}
			if now := p.cost(cells, cost); now < cost {
				cost, best, swap = now, c, other
			}
			cells[i] = home
			if other >= 0 {
				cells[other] = c
			}
		}
	}
	if best != home {
		if swap >= 0 {
			cells[swap] = home
		}
		cells[i] = best
	}
	return cost
}

// flat gives every box its column and its row on the page, without the empty
// rows and columns.
func (p *placer) flat(cells []cell) (at [][2]int, cols, rows int) {
	usedCol := make([]int, p.cols+1)
	usedRow := make([]int, p.bands*p.subs+1)
	for i, c := range cells {
		if !p.g.Nodes[i].Wide {
			usedCol[c.col] = 1
		}
		usedRow[c.band*p.subs+c.sub] = 1
	}
	for i := range usedCol {
		cols, usedCol[i] = cols+usedCol[i], cols
	}
	for i := range usedRow {
		rows, usedRow[i] = rows+usedRow[i], rows
	}
	at = make([][2]int, len(cells))
	for i, c := range cells {
		at[i] = [2]int{usedCol[c.col], usedRow[c.band*p.subs+c.sub]}
	}
	return at, cols, rows
}

// cost is what a person would dislike in an arrangement. Every part of it only
// adds, so it stops where the whole is no better than enough.
func (p *placer) cost(cells []cell, enough int) int {
	at, cols, rows := p.flat(cells)
	total := costTable*(cols+rows) + p.frames(at)
	total += costEmpty * max(cols*rows-len(cells), 0)
	for _, i := range p.sources {
		if !p.g.Nodes[i].Wide {
			total += costLate * (at[i][0] + at[i][1])
		}
	}
	ends := p.ends[:0]
	defer func() { p.ends = ends }()
	for i, e := range p.edges {
		if total >= enough {
			return total
		}
		a, b := at[e[0]], at[e[1]]
		ends = append(ends, [2][2]int{a, b})
		if p.g.Nodes[e[0]].Wide {
			a[0] = b[0]
		}
		if p.g.Nodes[e[1]].Wide {
			b[0] = a[0]
		}
		total += p.stretch(a, b, p.loose[i])
		total += p.between(at, e, a, b)
		for j := range i {
			total += together(a, b, ends[j][0], ends[j][1])
		}
	}
	return total
}

func (p *placer) stretch(a, b [2]int, loose bool) int {
	dc, dr := b[0]-a[0], b[1]-a[1]
	total := costStep * (abs(dc) + abs(dr))
	if dc != 0 && dr != 0 {
		total += costBend
	}
	if loose {
		return total
	}
	ahead := dr
	if p.g.Flow == Right {
		ahead = dc
	}
	if p.g.Flow == Down && dc < 0 {
		total += costLeftward
	}
	if ahead < 0 {
		total += costBehind
	} else if ahead == 0 {
		total += costBeside
	}
	return total
}

// between counts the boxes in the straight way from a to b.
func (p *placer) between(at [][2]int, e [2]int, a, b [2]int) int {
	if a[0] != b[0] && a[1] != b[1] {
		return 0
	}
	total := 0
	for k, c := range at {
		if k == e[0] || k == e[1] {
			continue
		}
		wide := p.g.Nodes[k].Wide
		if a[0] == b[0] && (c[0] == a[0] || wide) && strictly(c[1], a[1], b[1]) ||
			a[1] == b[1] && c[1] == a[1] && strictly(c[0], a[0], b[0]) {
			total += costThrough
		}
	}
	return total
}

func strictly(x, a, b int) bool { return x > min(a, b) && x < max(a, b) }

// together is the cost of two lines that cross, or lie in one stretch.
func together(a, b, c, d [2]int) int {
	if max(a[0], b[0]) < min(c[0], d[0]) || max(c[0], d[0]) < min(a[0], b[0]) ||
		max(a[1], b[1]) < min(c[1], d[1]) || max(c[1], d[1]) < min(a[1], b[1]) {
		return 0
	}
	side := func(p, q, r [2]int) int {
		return sign((q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0]))
	}
	s1, s2, s3, s4 := side(a, b, c), side(a, b, d), side(c, d, a), side(c, d, b)
	if s1*s2 < 0 && s3*s4 < 0 {
		return costCrossing
	}
	if s1 == 0 && s2 == 0 {
		axis := 0
		if a[0] == b[0] {
			axis = 1
		}
		if min(a[axis], b[axis]) < max(c[axis], d[axis]) && min(c[axis], d[axis]) < max(a[axis], b[axis]) {
			return costTogether
		}
	}
	return 0
}

func (p *placer) frames(at [][2]int) int {
	total := 0
	boxes := make([][4]int, len(p.group))
	for i, nodes := range p.group {
		if len(nodes) == 0 {
			continue
		}
		b := [4]int{unreachable, unreachable, -1, -1}
		for _, n := range nodes {
			b[0], b[1] = min(b[0], at[n][0]), min(b[1], at[n][1])
			b[2], b[3] = max(b[2], at[n][0]), max(b[3], at[n][1])
		}
		boxes[i] = b
		for n, c := range at {
			if !p.in[i][n] && !p.g.Nodes[n].Wide && c[0] >= b[0] && c[0] <= b[2] && c[1] >= b[1] && c[1] <= b[3] {
				total += costStranger
			}
		}
	}
	for _, pair := range p.apart {
		a, b := boxes[pair[0]], boxes[pair[1]]
		if len(p.group[pair[0]]) == 0 || len(p.group[pair[1]]) == 0 {
			continue
		}
		if a[0] <= b[2] && b[0] <= a[2] && a[1] <= b[3] && b[1] <= a[3] {
			total += costFrames
		}
	}
	return total
}

func abs(n int) int { return max(n, -n) }

func sign(n int) int { return cmp.Compare(n, 0) }
