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
	"slices"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// What a way costs: a line is short, straight, crosses few others, and keeps
// its distance.
const (
	priceStep     = 10
	priceBend     = 45
	priceCrossing = 90
	priceNear     = 30 // for each step close beside another line
	priceFrame    = 12 // for each step close beside a frame
	priceAskew    = 2  // for each step that a line starts from the middle
	rerouted      = 2  // how often every line is routed again
	fromCorner    = 2  // steps between a line's end and the box's corner
	apart         = 2  // steps between the ends of two lines on a side

)

var ways = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} // by Side

// router finds the ways of the lines on a grid of steps.
type router struct {
	s    *sheet
	w, h int
	// hard counts what stands on a point: a box with its edge around it, a
	// name, a label. A line can't be there.
	hard []int
	// frame says that a frame's edge runs through a point, level or upright.
	frame [2][]bool
	// line is the edge, plus one, whose line runs through a point, level or
	// upright; both where it turns.
	line [2][]int
	// ends is the edge, plus one, whose end needs the point for itself.
	ends   []int
	routes []Route
	ports  [][2]port
	names  []drawing.Rect // of the nodes, beside them

	best  []int
	from  []int32
	stamp []int32
	goals drawing.Rect // around where the line may end, in steps
	now   int32
	heap  []item
}

// port is where a line touches a box.
type port struct {
	at   int // the point on the box's edge
	side Side
	out  int // the point where the straight stretch ends
	cost int
}

type item struct{ sum, cost, state int }

func newRouter(s *sheet) *router {
	r := &router{s: s, w: s.w/Step + 1, h: s.h/Step + 1}
	n := r.w * r.h
	r.hard, r.ends = make([]int, n), make([]int, n)
	for i := range r.line {
		r.line[i], r.frame[i] = make([]int, n), make([]bool, n)
	}
	r.best, r.from, r.stamp = make([]int, 4*n), make([]int32, 4*n), make([]int32, 4*n)
	r.routes, r.ports = make([]Route, len(s.g.Edges)), make([][2]port, len(s.g.Edges))
	for i, b := range s.nodes {
		if n := s.g.Nodes[i]; n.Below > 0 {
			r.block(n.symbol(b).Grow(Step), 1)
			r.block(drawing.Rect{X: b.X, Y: b.Bottom() - n.Below, W: b.W, H: n.Below}.Grow(Step), 1)
			continue
		}
		r.block(b.Grow(Step), 1)
	}
	for i, g := range s.groups {
		if g.W == 0 {
			continue
		}
		if name := s.names[i]; name.W > 0 {
			r.block(name, 1)
		}
		if s.g.Groups[i].Closed {
			for _, edge := range []drawing.Rect{{X: g.X, Y: g.Y, W: g.W}, {X: g.X, Y: g.Bottom(), W: g.W}, {X: g.X, Y: g.Y, H: g.H}, {X: g.Right(), Y: g.Y, H: g.H}} {
				r.block(edge, 1)
			}
		}
		for x := g.X; x <= g.Right(); x += Step {
			r.frame[0][r.point(x, g.Y)], r.frame[0][r.point(x, g.Bottom())] = true, true
		}
		for y := g.Y; y <= g.Bottom(); y += Step {
			r.frame[1][r.point(g.X, y)], r.frame[1][r.point(g.Right(), y)] = true, true
		}
	}
	return r
}

// symbol is the part of a node's box that is its symbol.
func (n Node) symbol(b drawing.Rect) drawing.Rect {
	if n.Below == 0 {
		return b
	}
	return drawing.Rect{X: b.X + (b.W-n.Symbol)/2, Y: b.Y, W: n.Symbol, H: b.H - n.Below}
}

func (r *router) point(x, y int) int { return y/Step*r.w + x/Step }

func (r *router) place(p int) drawing.Point {
	return drawing.Point{X: p % r.w * Step, Y: p / r.w * Step}
}

// block counts every point in or on a rectangle.
func (r *router) block(b drawing.Rect, n int) {
	for y := max(b.Y, 0) / Step * Step; y <= b.Bottom() && y/Step < r.h; y += Step {
		for x := max(b.X, 0) / Step * Step; x <= b.Right() && x/Step < r.w; x += Step {
			if x >= b.X && y >= b.Y {
				r.hard[r.point(x, y)] += n
			}
		}
	}
}

// all routes every line and places every name. When something has no room it
// gives the boxes that need more around them.
func (r *router) all() []int {
	order := r.s.order()
	for _, i := range order {
		if !r.route(i) {
			e := r.s.g.Edges[i]
			return []int{r.s.g.index(e.From), r.s.g.index(e.To)}
		}
	}
	for range rerouted {
		for _, i := range order {
			old, ports := r.routes[i], r.ports[i]
			r.mark(i, -1)
			if !r.route(i) {
				r.routes[i], r.ports[i] = old, ports
				r.mark(i, 1)
			}
		}
	}
	return r.nameAll()
}

// nameAll puts the names beside their boxes: below, above, or at a corner.
func (r *router) nameAll() []int {
	r.names = make([]drawing.Rect, len(r.s.g.Nodes))
	for i, n := range r.s.g.Nodes {
		if n.NameW == 0 {
			continue
		}
		b, m := r.s.nodes[i], r.s.nodes[i].Center().X
		spots := []drawing.Point{
			{X: m - n.NameW/2, Y: b.Bottom() + LabelGap}, {X: m - n.NameW/2, Y: b.Y - LabelGap - n.NameH},
			{X: m - Step - n.NameW, Y: b.Y - LabelGap - n.NameH}, {X: m + Step, Y: b.Y - LabelGap - n.NameH},
			{X: m - Step - n.NameW, Y: b.Bottom() + LabelGap}, {X: m + Step, Y: b.Bottom() + LabelGap},
		}
		at := slices.IndexFunc(spots, func(p drawing.Point) bool {
			return r.free(-1, drawing.Rect{X: p.X, Y: p.Y, W: n.NameW, H: n.NameH}, i)
		})
		if at < 0 {
			return []int{i}
		}
		r.names[i] = drawing.Rect{X: spots[at].X, Y: spots[at].Y, W: n.NameW, H: n.NameH}
	}
	return nil
}

func (r *router) sameBus(i, other int) bool {
	b := r.s.g.Edges[i].Bus
	return b != "" && other > 0 && r.s.g.Edges[other-1].Bus == b
}

// mark puts a routed line on the grid, or with -1 takes it off.
func (r *router) mark(i, n int) {
	way := r.routes[i]
	for j := 1; j < len(way.Points); j++ {
		a, b := way.Points[j-1], way.Points[j]
		level := 1
		if a.Y == b.Y {
			level = 0
		}
		dx, dy := sign(b.X-a.X)*Step, sign(b.Y-a.Y)*Step
		for p := a; ; p.X, p.Y = p.X+dx, p.Y+dy {
			r.own(r.line[level], r.point(p.X, p.Y), i, n)
			if p == b {
				break
			}
		}
	}
	for _, e := range r.ports[i] {
		step := ways[e.side][1]*r.w + ways[e.side][0]
		for p := e.at; ; p += step {
			r.own(r.ends, p, i, n)
			if p == e.out {
				break
			}
		}
	}
	if r.s.g.Edges[i].LabelW > 0 {
		r.block(way.Label.Grow(Step/2), n)
	}
}

// own gives a point to a line, or takes it back. Lines of one bus share
// points: the last one there keeps it, and all are put back in turn.
func (r *router) own(grid []int, p, i, n int) {
	if n > 0 {
		grid[p] = i + 1
		return
	}
	if grid[p] != i+1 {
		return
	}
	grid[p] = 0
	for j := range r.routes {
		if j != i && r.sameBus(i, j+1) && len(r.routes[j].Points) > 0 && r.uses(j, p, grid) {
			grid[p] = j + 1
		}
	}
}

func (r *router) uses(j, p int, grid []int) bool {
	at := r.place(p)
	for k := 1; k < len(r.routes[j].Points); k++ {
		a, b := r.routes[j].Points[k-1], r.routes[j].Points[k]
		upright := a.X == b.X
		if &grid[0] == &r.line[0][0] && upright || &grid[0] == &r.line[1][0] && !upright {
			continue
		}
		if at.X >= min(a.X, b.X) && at.X <= max(a.X, b.X) && at.Y >= min(a.Y, b.Y) && at.Y <= max(a.Y, b.Y) {
			return true
		}
	}
	return false
}

// route finds the way of one line and the place of its label, and marks them.
func (r *router) route(i int) bool {
	e := r.s.g.Edges[i]
	starts := r.portsOf(i, r.s.g.index(e.From), max(e.StartRoom, 2*Step))
	goals := r.portsOf(i, r.s.g.index(e.To), max(e.EndRoom, 2*Step))
	// The cheapest way may have no room for the label. The next try starts or
	// ends elsewhere.
	for range 12 {
		points, a, b, ok := r.search(i, starts, goals)
		if !ok {
			return false
		}
		r.routes[i], r.ports[i] = Route{Points: points}, [2]port{starts[a], goals[b]}
		if e.LabelW == 0 {
			r.mark(i, 1)
			return true
		}
		if label, ok := r.label(i); ok {
			r.routes[i].Label = label
			r.mark(i, 1)
			return true
		}
		r.routes[i] = Route{}
		if len(starts) >= len(goals) {
			starts = slices.Delete(starts, a, a+1)
		} else {
			goals = slices.Delete(goals, b, b+1)
		}
	}
	return false
}

// portsOf is where line i may touch a box, with a free stretch before it.
func (r *router) portsOf(i, node, room int) []port {
	n, b := r.s.g.Nodes[node], r.s.nodes[node]
	symbol := n.symbol(b)
	var out []port
	deep := 0 // steps from where the line touches to the edge of the box
	add := func(x, y int, side Side, askew int) {
		at := r.point(x, y)
		step := ways[side][1]*r.w + ways[side][0]
		out1 := at + step*(room/Step+deep)
		for k := -apart + 1; k < apart; k++ {
			beside := at + k*ways[side][0]*r.w + k*ways[side][1]
			if o := r.ends[beside]; o != 0 && (!r.sameBus(i, o) || k != 0) {
				return
			}
		}
		for k := 1; k <= room/Step+deep; k++ {
			p := at + k*step
			// The first step lies on the box's own edge room, and beside a
			// symbol on that of its name too.
			own := btoi(k <= deep+1)
			if n.Below > 0 {
				own *= 2
			}
			if r.hard[p] > own || r.taken(r.ends, i, p) ||
				r.taken(r.line[0], i, p) || r.taken(r.line[1], i, p) {
				return
			}
		}
		out = append(out, port{at, side, out1, priceAskew * askew / Step})
	}
	along := func(length int, one func(offset, askew int)) {
		if n.Middles || length < 2*fromCorner*Step {
			one(length/2, 0)
			return
		}
		for o := fromCorner * Step; o <= length-fromCorner*Step; o += Step {
			one(o, abs(o-length/2))
		}
	}
	along(symbol.W, func(o, askew int) {
		if n.Head == 0 || o == symbol.W/2 {
			add(symbol.X+o, b.Y, Top, askew)
		}
		add(symbol.X+o, b.Bottom(), Bottom, askew)
	})
	along(symbol.H, func(o, askew int) {
		if o < n.Head {
			return
		}
		add(symbol.X, b.Y+o, LeftSide, askew)
		add(symbol.Right(), b.Y+o, RightSide, askew)
	})
	if n.Diamond {
		deep = 1
		for _, x := range []int{b.X + Step, b.Right() - Step} {
			add(x, b.Y+Step, Top, Step)
			add(x, b.Bottom()-Step, Bottom, Step)
		}
		for _, y := range []int{b.Y + Step, b.Bottom() - Step} {
			add(b.X+Step, y, LeftSide, Step)
			add(b.Right()-Step, y, RightSide, Step)
		}
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *router) taken(grid []int, i, p int) bool {
	return grid[p] != 0 && grid[p] != i+1 && !r.sameBus(i, grid[p])
}

// search is A* over points and directions, from any start to any goal.
func (r *router) search(i int, starts, goals []port) (points []drawing.Point, a, b int, ok bool) {
	if len(starts) == 0 || len(goals) == 0 {
		return nil, 0, 0, false
	}
	r.now++
	r.heap = r.heap[:0]
	goal := map[int]int{}
	from, to := drawing.Point{X: r.w, Y: r.h}, drawing.Point{}
	for _, g := range goals {
		x, y := g.out%r.w, g.out/r.w
		from, to = drawing.Point{X: min(from.X, x), Y: min(from.Y, y)}, drawing.Point{X: max(to.X, x), Y: max(to.Y, y)}
	}
	r.goals = drawing.Rect{X: from.X, Y: from.Y, W: to.X - from.X, H: to.Y - from.Y}
	for k, g := range goals {
		s := g.out*4 + int(g.side+2)%4
		if _, twice := goal[s]; !twice {
			goal[s] = k
		}
	}
	for _, s := range starts {
		r.offer(s.out*4+int(s.side), s.cost, -1)
	}
	for len(r.heap) > 0 {
		it := r.pop()
		if it.cost > r.best[it.state] {
			continue
		}
		if k, ok := goal[it.state]; ok {
			points, a = r.trace(it.state, starts)
			g := goals[k]
			points = append(points, r.place(g.at))
			return tidy(points), a, k, true
		}
		r.expand(i, it)
	}
	return nil, 0, 0, false
}

func (r *router) expand(i int, it item) {
	p, dir := it.state/4, it.state%4
	for turn := range 4 {
		if turn == (dir+2)%4 {
			continue
		}
		if turn != dir {
			// A line may only cross another, or a frame, straight on.
			if r.taken(r.line[0], i, p) || r.taken(r.line[1], i, p) || r.frame[0][p] || r.frame[1][p] {
				continue
			}
			r.offer(p*4+turn, it.cost+priceBend, it.state)
			continue
		}
		x, y := p%r.w+ways[turn][0], p/r.w+ways[turn][1]
		if x < 1 || y < 1 || x >= r.w-1 || y >= r.h-1 {
			continue
		}
		next := y*r.w + x
		level := btoi(ways[turn][0] == 0)
		if r.hard[next] > 0 || r.taken(r.ends, i, next) || r.taken(r.line[level], i, next) || r.frame[level][next] {
			continue
		}
		cost := it.cost + priceStep
		if r.taken(r.line[1-level], i, next) {
			cost += priceCrossing
		}
		for _, beside := range [2]int{next + ways[(turn+1)%4][1]*r.w + ways[(turn+1)%4][0], next - ways[(turn+1)%4][1]*r.w - ways[(turn+1)%4][0]} {
			if r.taken(r.line[level], i, beside) {
				cost += priceNear
			}
			if r.frame[level][beside] {
				cost += priceFrame
			}
		}
		r.offer(next*4+turn, cost, it.state)
	}
}

func (r *router) offer(state, cost, from int) {
	if r.stamp[state] == r.now && r.best[state] <= cost {
		return
	}
	r.stamp[state], r.best[state], r.from[state] = r.now, cost, int32(from) //nolint:gosec // a page is far smaller
	r.push(item{cost + r.still(state/4), cost, state})
}

// still is the least that the way from a point to the nearest goal can cost: a
// straight line to the rectangle around the goals.
func (r *router) still(p int) int {
	x, y := p%r.w, p/r.w
	return priceStep * (max(r.goals.X-x, x-r.goals.Right(), 0) + max(r.goals.Y-y, y-r.goals.Bottom(), 0))
}

func before(a, b item) bool { return a.sum < b.sum || a.sum == b.sum && a.state < b.state }

func (r *router) push(it item) {
	r.heap = append(r.heap, it)
	for i := len(r.heap) - 1; i > 0; {
		up := (i - 1) / 2
		if !before(r.heap[i], r.heap[up]) {
			break
		}
		r.heap[i], r.heap[up] = r.heap[up], r.heap[i]
		i = up
	}
}

func (r *router) pop() item {
	top, last := r.heap[0], len(r.heap)-1
	r.heap[0] = r.heap[last]
	r.heap = r.heap[:last]
	for i := 0; ; {
		c := 2*i + 1
		if c >= last {
			break
		}
		if c+1 < last && before(r.heap[c+1], r.heap[c]) {
			c++
		}
		if !before(r.heap[c], r.heap[i]) {
			break
		}
		r.heap[i], r.heap[c] = r.heap[c], r.heap[i]
		i = c
	}
	return top
}

func (r *router) trace(state int, starts []port) ([]drawing.Point, int) {
	var points []drawing.Point
	for {
		points = append(points, r.place(state/4))
		if r.from[state] < 0 {
			break
		}
		state = int(r.from[state])
	}
	k := slices.IndexFunc(starts, func(s port) bool { return s.out*4+int(s.side) == state })
	points = append(points, r.place(starts[k].at))
	slices.Reverse(points)
	return points, k
}

// tidy keeps only the points where a line turns.
func tidy(points []drawing.Point) []drawing.Point {
	var out []drawing.Point
	for _, p := range points {
		if n := len(out); n > 0 && out[n-1] == p {
			continue
		}
		if n := len(out); n > 1 && (out[n-2].X == out[n-1].X && out[n-1].X == p.X || out[n-2].Y == out[n-1].Y && out[n-1].Y == p.Y) {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

// label finds the place for a line's label.
func (r *router) label(i int) (drawing.Rect, bool) {
	e, points := r.s.g.Edges[i], r.routes[i].Points
	total := 0
	for k := 1; k < len(points); k++ {
		total += abs(points[k].X-points[k-1].X) + abs(points[k].Y-points[k-1].Y)
	}
	want := total / 2
	if r.s.g.NearStart {
		want = e.StartRoom + e.LabelW/2
	}
	var best drawing.Rect
	least, gone := unreachable, 0
	for k := 1; k < len(points); k++ {
		a, b := points[k-1], points[k]
		length := abs(b.X-a.X) + abs(b.Y-a.Y)
		for t := 0; t <= length; t += Step / 2 {
			at := drawing.Point{X: a.X + sign(b.X-a.X)*t, Y: a.Y + sign(b.Y-a.Y)*t}
			for n, l := range r.spots(e, at, a.Y == b.Y, gone+t, total-gone-t, min(t, length-t)) {
				if off := abs(gone+t-want) + n; off < least && r.free(i, l, -1) {
					best, least = l, off
				}
			}
		}
		gone += length
	}
	return best, least < unreachable
}

// spots is where the label of a line can stand at one point of it. sofar and
// left are the ways to the line's two ends, and toBend that to the nearest
// bend.
func (r *router) spots(e Edge, at drawing.Point, level bool, sofar, left, toBend int) []drawing.Rect {
	w, h := e.LabelW, e.LabelH
	on := drawing.Rect{X: at.X - w/2, Y: at.Y - h/2, W: w, H: h}
	half := h / 2
	if level {
		half = w / 2
	}
	if !r.s.g.Beside {
		// The line must be seen on both sides, up to its ends.
		if sofar-half < max(e.StartRoom, Step) || left-half < max(e.EndRoom, Step) || toBend < half {
			return nil
		}
		return []drawing.Rect{on}
	}
	if sofar-half < e.StartRoom/2 || left-half < e.EndRoom/2 {
		return nil
	}
	if level {
		return []drawing.Rect{{X: on.X, Y: at.Y - LabelGap - h, W: w, H: h}, {X: on.X, Y: at.Y + LabelGap, W: w, H: h}}
	}
	return []drawing.Rect{{X: at.X + LabelGap, Y: on.Y, W: w, H: h}, {X: at.X - LabelGap - w, Y: on.Y, W: w, H: h}}
}

// free says whether a label can stand somewhere: on no box, name, frame, other
// label or line, but its own line where it lies on it.
// i is the line it belongs to and own the box, or -1.
func (r *router) free(i int, l drawing.Rect, own int) bool {
	if l.X < 0 || l.Y < 0 || l.Right() > r.s.w || l.Bottom() > r.s.h {
		return false
	}
	around := l.Grow(4)
	for k, n := range r.s.nodes {
		if k != own && n.Overlaps(around) || r.names != nil && r.names[k].Overlaps(around) {
			return false
		}
	}
	for k, g := range r.s.groups {
		if g.W > 0 && (r.s.names[k].Overlaps(around) || g.Overlaps(around) && !g.Contains(around)) {
			return false
		}
	}
	for j, way := range r.routes {
		if j == i || len(way.Points) == 0 {
			continue
		}
		if r.s.g.Edges[j].LabelW > 0 && way.Label.Overlaps(around) {
			return false
		}
		if crosses(way.Points, l.Grow(3)) > 0 {
			return false
		}
	}
	if i < 0 {
		return true
	}
	itself := crosses(r.routes[i].Points, l.Grow(2))
	return itself == 0 || !r.s.g.Beside && itself == 1
}

// crosses counts the segments that touch a rectangle.
func crosses(points []drawing.Point, b drawing.Rect) int {
	n := 0
	for k := 1; k < len(points); k++ {
		p, q := points[k-1], points[k]
		if min(p.X, q.X) <= b.Right() && max(p.X, q.X) >= b.X && min(p.Y, q.Y) <= b.Bottom() && max(p.Y, q.Y) >= b.Y {
			n++
		}
	}
	return n
}

// crossed counts the points where two lines cross.
func (r *router) crossed() int {
	n := 0
	for p := range r.hard {
		if a, b := r.line[0][p], r.line[1][p]; a != 0 && b != 0 && a != b {
			n++
		}
	}
	return n
}
