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
	"fmt"
	"strings"
)

// HeadRoom is the straight stretch that the end of a line needs.
func HeadRoom(h Head) int {
	switch h {
	case NoHead:
		return 10
	case OneOnly, ZeroOrOne, OneOrMany, ZeroOrMany:
		return 30
	}
	return 20
}

// covered is how much of the line lies under its head and isn't drawn.
func covered(h Head) int {
	switch h {
	case Filled:
		return 9
	case Hollow:
		return 11
	case RingHead:
		return 8
	}
	return 0
}

// toward is the direction from a to b: one of the four, for a straight line.
func toward(a, b Point) Point { return Point{sign(b.X - a.X), sign(b.Y - a.Y)} }

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

func (w *writer) line(l Line) {
	n := len(l.Points)
	if n < 2 {
		return
	}
	drawn := l
	drawn.Points = append([]Point(nil), l.Points...)
	shorten := func(end, next, by int) {
		d := toward(drawn.Points[end], drawn.Points[next])
		drawn.Points[end].X += d.X * by
		drawn.Points[end].Y += d.Y * by
	}
	shorten(0, 1, covered(l.Look.Start))
	shorten(n-1, n-2, covered(l.Look.End))
	w.path(w.class(None, l.Look.Stroke)+w.stroke(l.Look), "%s", route(drawn.Pieces()))
	w.head(l.Look.Start, l.Look, l.Points[0], toward(l.Points[0], l.Points[1]))
	w.head(l.Look.End, l.Look, l.Points[n-1], toward(l.Points[n-1], l.Points[n-2]))
}

// route is a path's data: pieces that meet are one stroke, so that a dash runs
// on around a corner.
func route(pieces [][2]Point) string {
	var b strings.Builder
	var at Point
	for i, s := range pieces {
		if i == 0 || s[0] != at {
			fmt.Fprintf(&b, "M%d %d", s[0].X, s[0].Y)
		}
		fmt.Fprintf(&b, "L%d %d", s[1].X, s[1].Y)
		at = s[1]
	}
	return b.String()
}

// head draws the end of a line at tip; back points along the line, away from
// what it touches.
func (w *writer) head(h Head, l Look, tip, back Point) {
	// at is the place a along the line and b beside it.
	at := func(a, b int) string {
		return fmt.Sprintf("%d %d", tip.X+back.X*a-back.Y*b, tip.Y+back.Y*a+back.X*b)
	}
	thin := l
	thin.Dash = Solid
	line := w.class(None, l.Stroke) + w.stroke(thin)
	ring := func(a, r int) {
		w.printf(`<circle cx="%d" cy="%d" r="%d"%s/>`+"\n", tip.X+back.X*a, tip.Y+back.Y*a, r, w.class(Canvas, l.Stroke)+w.stroke(thin))
	}
	bar := func(a int) string { return "M" + at(a, -7) + "L" + at(a, 7) }
	foot := "M" + at(0, -8) + "L" + at(12, 0) + "L" + at(0, 8)
	switch h {
	case Filled:
		w.path(w.class(l.Stroke, None), "M%sL%sL%sZ", at(0, 0), at(11, -5), at(11, 5))
	case Hollow:
		w.path(w.class(Canvas, l.Stroke)+w.stroke(thin), "M%sL%sL%sZ", at(1, 0), at(12, -5), at(12, 5))
	case Open:
		w.path(line, "M%sL%sL%s", at(10, -5), at(0, 0), at(10, 5))
	case RingHead:
		ring(4, 4)
	case Slash:
		w.path(line, "M%sL%s", at(7, -6), at(13, 6))
	case OneOnly:
		w.path(line, "%s%s", bar(6), bar(11))
	case ZeroOrOne:
		w.path(line, "%s", bar(6))
		ring(15, 5)
	case OneOrMany:
		w.path(line, "%s%s", foot, bar(16))
	case ZeroOrMany:
		w.path(line, "%s", foot)
		ring(17, 5)
	}
}
