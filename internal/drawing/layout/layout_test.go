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

package layout_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/layout"
)

func box(id string) layout.Node { return layout.Node{ID: id, W: 80, H: 40} }

func edge(from, to string) layout.Edge {
	return layout.Edge{ID: from + to, From: from, To: to, LabelW: 40, LabelH: 16, StartRoom: 20, EndRoom: 20}
}

// ring is n boxes in a circle, with a line across from each third.
func ring(n int) layout.Graph {
	var g layout.Graph
	for i := range n {
		g.Nodes = append(g.Nodes, box(fmt.Sprint(i)))
		g.Edges = append(g.Edges, edge(fmt.Sprint(i), fmt.Sprint((i+1)%n)))
		if i%3 == 0 && n > 4 {
			e := edge(fmt.Sprint(i), fmt.Sprint((i+n/2)%n))
			e.ID += " across"
			g.Edges = append(g.Edges, e)
		}
	}
	return g
}

func TestArrange(t *testing.T) {
	t.Parallel()
	for _, n := range []int{2, 3, 5, 9, 14} {
		for _, flow := range []layout.Flow{layout.Down, layout.Right} {
			for _, beside := range []bool{false, true} {
				t.Run(fmt.Sprintf("%d boxes, flow %d, beside %v", n, flow, beside), func(t *testing.T) {
					t.Parallel()
					g := ring(n)
					g.Flow, g.Beside = flow, beside
					res, err := layout.Arrange(g)
					if err != nil {
						t.Fatal(err)
					}
					again, _ := layout.Arrange(g)
					if !reflect.DeepEqual(res, again) {
						t.Error("the same graph gave two pages")
					}
					sound(t, g, res)
				})
			}
		}
	}
}

// sound asks that nothing is on something else, in a way of its own.
func sound(t *testing.T, g layout.Graph, res *layout.Result) {
	t.Helper()
	page := drawing.Rect{W: res.W, H: res.H}
	for i, a := range g.Nodes {
		if !page.Contains(res.Nodes[a.ID]) {
			t.Errorf("box %s is off the page", a.ID)
		}
		for _, b := range g.Nodes[i+1:] {
			if res.Nodes[a.ID].Overlaps(res.Nodes[b.ID]) {
				t.Errorf("boxes %s and %s overlap", a.ID, b.ID)
			}
		}
	}
	for _, e := range g.Edges {
		way := res.Edges[e.ID]
		if len(way.Points) < 2 || !page.Contains(way.Label) {
			t.Fatalf("line %s: %v", e.ID, way)
		}
		for _, n := range g.Nodes {
			if way.Label.Overlaps(res.Nodes[n.ID]) {
				t.Errorf("the label of %s is on box %s", e.ID, n.ID)
			}
		}
		for k := 1; k < len(way.Points); k++ {
			if a, b := way.Points[k-1], way.Points[k]; (a.X == b.X) == (a.Y == b.Y) {
				t.Errorf("line %s goes askew from %v to %v", e.ID, a, b)
			}
		}
	}
}

func TestGroups(t *testing.T) {
	t.Parallel()
	g := ring(6)
	g.Groups = []layout.Group{{ID: "all", Pad: 20, NameW: 60, NameH: 20}, {ID: "some", In: "all", Pad: 20, NameW: 60, NameH: 20}}
	for i := range g.Nodes {
		g.Nodes[i].In = []string{"all", "some"}[i%2]
	}
	res, err := layout.Arrange(g)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Groups["all"].Contains(res.Groups["some"]) {
		t.Error("a group isn't in the one it stands in")
	}
	for _, n := range g.Nodes {
		if in := res.Groups["some"].Contains(res.Nodes[n.ID]); in != (n.In == "some") {
			t.Errorf("box %s is in the frame of %q: %v", n.ID, "some", in)
		}
	}
}

func TestArrangeRefuses(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*layout.Graph){
		"two boxes with one name": func(g *layout.Graph) { g.Nodes[1].ID = g.Nodes[0].ID },
		"a line to nothing":       func(g *layout.Graph) { g.Edges[0].To = "nothing" },
		"a box in no group":       func(g *layout.Graph) { g.Nodes[0].In = "nothing" },
		"a box off the grid":      func(g *layout.Graph) { g.Nodes[0].W = 85 },
	} {
		g := ring(3)
		change(&g)
		if _, err := layout.Arrange(g); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// A dozen lines don't fit on the four corners of one symbol.
	g := layout.Graph{Nodes: []layout.Node{{ID: "hub", W: 40, H: 40, Middles: true}}}
	for i := range 6 {
		g.Nodes = append(g.Nodes, box(fmt.Sprint(i)))
		g.Edges = append(g.Edges, edge("hub", fmt.Sprint(i)))
	}
	if _, err := layout.Arrange(g); !errors.Is(err, layout.ErrNoWay) {
		t.Errorf("got %v", err)
	}
	g.Nodes[0].Diamond = true
	if _, err := layout.Arrange(g); err != nil {
		t.Errorf("a diamond has room for six lines: %v", err)
	}
}
