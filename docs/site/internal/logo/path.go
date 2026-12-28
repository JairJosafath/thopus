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
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

// path is an SVG path with absolute commands: M, L, C, Q and Z.
type path []step

type step struct {
	command byte
	points  []point
}

type point struct{ x, y float64 }

var word = regexp.MustCompile(`[A-Za-z]|-?\d*\.?\d+`)

// arguments is how many numbers each command takes.
var arguments = map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'Q': 4, 'C': 6, 'Z': 0}

func parse(d string) (path, error) {
	var p path
	var at point
	words := word.FindAllString(d, -1)
	for i := 0; i < len(words); {
		command := words[i][0]
		n, known := arguments[command]
		if !known {
			return nil, fmt.Errorf("path: %q is no command that the logo can have", words[i])
		}
		i++
		if n == 0 {
			p = append(p, step{command: command})
			continue
		}
		for first := true; first || i < len(words) && arguments[words[i][0]] == 0 && words[i][0] != 'Z'; first = false {
			if i+n > len(words) {
				return nil, errors.New("path: it ends within a command")
			}
			numbers := make([]float64, n)
			for j := range numbers {
				var err error
				if numbers[j], err = strconv.ParseFloat(words[i+j], 64); err != nil {
					return nil, fmt.Errorf("path: %w", err)
				}
			}
			i += n
			s := step{command: command}
			switch command {
			case 'H':
				s = step{command: 'L', points: []point{{numbers[0], at.y}}}
			case 'V':
				s = step{command: 'L', points: []point{{at.x, numbers[0]}}}
			default:
				for j := 0; j < n; j += 2 {
					s.points = append(s.points, point{numbers[j], numbers[j+1]})
				}
			}
			p, at = append(p, s), s.points[len(s.points)-1]
		}
	}
	return p, nil
}

// place is the path made larger by scale, then moved by x and y.
func (p path) place(scale, x, y float64) path {
	placed := make(path, len(p))
	for i, s := range p {
		placed[i] = step{command: s.command, points: make([]point, len(s.points))}
		for j, at := range s.points {
			placed[i].points[j] = point{at.x*scale + x, at.y*scale + y}
		}
	}
	return placed
}

// box is the corners of the path's points. The logo's curves have a point at
// each of their outermost places, so these are its edges.
func (p path) box() (low, high point) {
	low, high = point{math.Inf(1), math.Inf(1)}, point{math.Inf(-1), math.Inf(-1)}
	for _, s := range p {
		for _, at := range s.points {
			low = point{min(low.x, at.x), min(low.y, at.y)}
			high = point{max(high.x, at.x), max(high.y, at.y)}
		}
	}
	return low, high
}

func (p path) String() string {
	var b strings.Builder
	for _, s := range p {
		b.WriteByte(s.command)
		for i, at := range s.points {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(number(at.x) + " " + number(at.y))
		}
	}
	return b.String()
}

// number has two decimals at most, and no minus before a zero.
func number(n float64) string {
	return strconv.FormatFloat(math.Round(n*100)/100+0, 'f', -1, 64)
}

// paint fills the path on img, scale pixels to a unit.
func (p path) paint(img draw.Image, scale float64, c color.Color) {
	size := img.Bounds().Size()
	r := vector.NewRasterizer(size.X, size.Y)
	at := func(p point) (float32, float32) { return float32(p.x * scale), float32(p.y * scale) }
	for _, s := range p {
		switch s.command {
		case 'M':
			r.MoveTo(at(s.points[0]))
		case 'L':
			r.LineTo(at(s.points[0]))
		case 'Q':
			ax, ay := at(s.points[0])
			bx, by := at(s.points[1])
			r.QuadTo(ax, ay, bx, by)
		case 'C':
			ax, ay := at(s.points[0])
			bx, by := at(s.points[1])
			cx, cy := at(s.points[2])
			r.CubeTo(ax, ay, bx, by, cx, cy)
		case 'Z':
			r.ClosePath()
		}
	}
	r.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{})
}

// smaller is img at a part of its size. A picture painted larger first has no
// light line where two faces of the cube meet.
func smaller(img *image.RGBA, by int) *image.NRGBA {
	size := img.Bounds().Size()
	out := image.NewNRGBA(image.Rect(0, 0, size.X/by, size.Y/by))
	for y := range size.Y / by {
		for x := range size.X / by {
			var sum [4]int
			for dy := range by {
				row := img.Pix[img.PixOffset(x*by, y*by+dy):]
				for i := range 4 * by {
					sum[i%4] += int(row[i])
				}
			}
			n := by * by
			mean := func(i int) uint8 { return uint8((sum[i] + n/2) / n) } //nolint:gosec // a mean of bytes
			out.Set(x, y, color.RGBA{R: mean(0), G: mean(1), B: mean(2), A: mean(3)})
		}
	}
	return out
}
