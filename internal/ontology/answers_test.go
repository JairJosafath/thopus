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

package ontology

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func steps(g *Graph, id string, d Direction, depth int) []string {
	trace := g.Trace(id, d, depth)
	out := make([]string, 0, len(trace))
	for _, s := range trace {
		one := fmt.Sprintf("%d %s %s", s.Far, s.How, s.ID)
		if len(s.When) > 0 {
			one += " when " + strings.Join(s.When, " and ")
		}
		out = append(out, one)
	}
	return out
}

func TestTrace(t *testing.T) {
	t.Parallel()
	g := parse(t, `
nodes:
  - {id: goal, plane: why, name: Goal}
  - {id: a, plane: happens, name: A}
  - {id: b, plane: happens, name: B}
  - {id: c, plane: happens, name: C}
  - {id: d, plane: happens, name: D}
  - {id: x, plane: exists, name: X}
  - {id: y, plane: exists, name: Y}
  - {id: part, plane: build, name: Part}
links:
  - {id: ab, kind: leads to, from: a, to: b, when: it rains}
  - {id: bc, kind: leads to, from: b, to: c, when: it is cold}
  - {id: ad, kind: leads to, from: a, to: d}
  - {id: dc, kind: leads to, from: d, to: c}
  - {id: ca, kind: leads to, from: c, to: a}
  - {id: pb, kind: performs, from: part, to: b}
  - {id: bg, kind: serves, from: b, to: goal}
  - {id: dg, kind: serves, from: d, to: goal, when: on Sundays}
  - {id: xy, kind: relates, from: x, to: y, verb: feeds, affects: to}
  - {id: rx, kind: reads, from: a, to: x}
pins:
  - {id: r, kind: rule, about: [bg], text: Always}
  - {id: q, kind: question, about: [r], text: 'Really?'}
`)
	for _, c := range []struct {
		name, id string
		dir      Direction
		depth    int
		want     []string
	}{
		{
			"a condition counts only when every way has one", "a", Breaks, 0,
			[]string{
				"1 may break d", "1 may break b when it rains", "2 may break c",
				"2 may break goal when on Sundays", "2 look at it again part when it rains",
			},
		},
		{"depth stops it", "a", Breaks, 1, []string{"1 may break d", "1 may break b when it rains"}},
		{
			"conditions add up", "part", Breaks, 2,
			[]string{"1 may break b", "2 may break goal", "2 may break c when it is cold"},
		},
		{
			"a goal sends its work back to look, and the part behind it", "goal", Breaks, 0,
			[]string{"1 look at it again b", "1 look at it again d when on Sundays", "2 look at it again part"},
		},
		{"a relation says its own direction", "x", Breaks, 1, []string{"1 may break y", "1 may break a"}},
		{"and not the other way", "y", Breaks, 0, []string{}},
		{"what it rests on", "b", Rests, 1, []string{"1 rests on part", "1 rests on a when it rains"}},
		{"a link", "ab", Breaks, 1, []string{"1 may break b when it rains", "1 look at it again a when it rains"}},
		{"a rule on a link", "r", Breaks, 0, []string{"1 look at it again b", "1 look at it again goal", "2 look at it again part", "2 look at it again d when on Sundays"}},
		{"a question about a rule", "q", Breaks, 1, []string{"1 look at it again b", "1 look at it again goal"}},
		{"nothing there", "nope", Breaks, 0, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			same(t, c.id, steps(g, c.id, c.dir, c.depth), c.want)
		})
	}
}

func TestTraceIsText(t *testing.T) {
	t.Parallel()
	g := example(t, "blood-bank")
	got := g.TraceText(g.Trace("h6", Breaks, 1))
	want := `1 may break: Flag low stock (h9), as Issue units leads to Flag low stock (l9); this way only when "issuing drops a type below its minimum"`
	if !strings.Contains(got, want) {
		t.Errorf("got:\n%s\nwant in it:\n%s", got, want)
	}
}

func TestSliceOfEveryBox(t *testing.T) {
	t.Parallel()
	for _, name := range exampleNames(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := example(t, name)
			boxes, _ := g.Find(Query{Class: Box})
			for _, box := range boxes {
				var all []string
				for _, budget := range []int{1, 1000, 3000, 6000, 1 << 20} {
					s, err := g.Slice(box.ID, budget)
					if err != nil {
						t.Fatal(err)
					}
					what := fmt.Sprintf("slice %s in %d", box.ID, budget)
					if !s.Over && len(s.Text) > budget {
						t.Errorf("%s takes %d and doesn't say so", what, len(s.Text))
					}
					if s.Over != strings.HasPrefix(s.Text, "OVER BUDGET") {
						t.Errorf("%s: Over is %v, and the text says otherwise", what, s.Over)
					}
					for _, id := range own(g, box.ID) {
						if !slices.Contains(s.Items, id) {
							t.Errorf("%s dropped its own %s", what, id)
						}
					}
					for _, id := range s.Items {
						if !strings.Contains(s.Text, g.Line(id)+"\n") {
							t.Errorf("%s: %s isn't in the text", what, id)
						}
					}
					if !strings.Contains(s.Text, "Left out") {
						t.Errorf("%s doesn't say what it left out", what)
					}
					// Every box is in it, left out by name, or counted as apart.
					near := 0
					for _, id := range slices.Concat(s.Items, s.LeftOut) {
						if it, _ := g.Get(id); it.Class == Box {
							near++
						}
					}
					if near+s.Apart != len(boxes) {
						t.Errorf("%s accounts for %d of %d boxes", what, near+s.Apart, len(boxes))
					}
					all = s.LeftOut
				}
				if len(all) != 0 {
					t.Errorf("slice %s left out %v with room for all", box.ID, all)
				}
			}
		})
	}
}

// own is what the issue says a slice never drops: a Unit's work and data, and
// the rules on them and on their links.
func own(g *Graph, id string) []string {
	mine := []string{id}
	for _, l := range g.Links(id) {
		if l.To == id && (l.Kind == performedBy || l.Kind == keptBy) {
			mine = append(mine, l.From, l.ID)
		}
	}
	for _, m := range slices.Clone(mine) {
		for _, p := range g.Pins(m) {
			mine = append(mine, p.ID)
		}
		for _, l := range g.Links(m) {
			for _, p := range g.Pins(l.ID) {
				mine = append(mine, p.ID)
			}
		}
	}
	return mine
}

func TestSliceSaysWhatItLeftOut(t *testing.T) {
	t.Parallel()
	g := example(t, "blood-bank")
	s, err := g.Slice("p3", 2500)
	if err != nil || s.Over || len(s.LeftOut) == 0 {
		t.Fatalf("got %v, %v", s, err)
	}
	want := fmt.Sprintf("\nLeft out for size, nearest first (%d): ", len(s.LeftOut))
	if at := strings.Index(s.Text, want+s.LeftOut[0]+" "); at < 0 || at > strings.Index(s.Text, "\nBoxes:") {
		t.Errorf("got:\n%s\nwant before the boxes:\n%s", s.Text, want)
	}
	if !strings.Contains(s.Text, "Not connected to it: 2 boxes") {
		t.Errorf("it says nothing of the boxes apart:\n%s", s.Text)
	}
	for _, bad := range []struct {
		id     string
		budget int
	}{{"l1", 100}, {"r1", 100}, {"nope", 100}, {"p3", 0}} {
		if _, err := g.Slice(bad.id, bad.budget); err == nil {
			t.Errorf("a slice of %s in %d is fine", bad.id, bad.budget)
		}
	}
}

// TestEveryGapClosesInThreeWays runs over a file with one gap of each key.
func TestEveryGapClosesInThreeWays(t *testing.T) {
	t.Parallel()
	const holes = `
nodes:
  - {id: g, plane: why, name: Goal}
  - {id: w, plane: who, name: Someone}
  - {id: v, plane: who, name: Visitor}
  - {id: h, plane: happens, name: Work}
  - {id: h2, plane: happens, name: Other work, trigger: a bell}
  - {id: x, plane: exists, name: Thing, states: [new, old]}
  - {id: y, plane: exists, name: Shared}
  - {id: p, plane: build, name: Part}
  - {id: p1, plane: build, name: First}
  - {id: p2, plane: build, name: Second}
links:
  - {id: o1, kind: owns, from: p1, to: y}
  - {id: o2, kind: owns, from: p2, to: y}
  - {id: d1, kind: performs, from: p1, to: h2}
  - {id: d2, kind: performs, from: p2, to: h2}
  - {id: e1, kind: changes, from: h2, to: y}
  - {id: q1, kind: performs, from: p3, to: h2}
  - {id: s1, kind: must not see, from: v, to: y}
  - {id: s2, kind: reads, from: h2, to: y}
  - {id: s3, kind: tells, from: h2, to: v}
facts: [{where: live, at: 1, seen: unplanned, say: A stranger looks, near: [y, h2]}, {about: d1, where: live, at: 1, seen: missing}, {about: d2, where: live, at: 1, seen: unexpected}]
`
	text := strings.Replace(holes, "links:", "  - {id: p3, plane: build, name: Third}\nlinks:", 1)
	pin := "pins:\n  - {id: r, kind: rule, about: [h2], text: Be nice}\n  - {id: k, kind: fact, about: [h2], text: People are nice}\n"
	// How to fill each: more nodes, links or fields.
	fill := map[string]func(string) string{
		"g: served":     add("links", "{id: f, kind: serves, from: h2, to: g}"),
		"g: measure":    set("name: Goal", "name: Goal, measure: a number"),
		"g: wanted":     add("links", "{id: f, kind: wants, from: w, to: g}"),
		"w: linked":     add("links", "{id: f, kind: does, from: w, to: h}"),
		"h: doer":       add("links", "{id: f, kind: does, from: w, to: h}"),
		"h: trigger":    set("name: Work", "name: Work, trigger: a bell"),
		"h: effect":     add("links", "{id: f, kind: tells, from: h, to: w}"),
		"h: purpose":    add("links", "{id: f, kind: serves, from: h, to: g}"),
		"h2: purpose":   add("links", "{id: f, kind: serves, from: h2, to: g}"),
		"x: made":       add("links", "{id: f, kind: changes, from: h, to: x}"),
		"x: keeper":     add("links", "{id: f, kind: owns, from: p, to: x}"),
		"x: state old":  add("links", "{id: f, kind: changes, from: h, to: x, effect: new > old}"),
		"y: one-keeper": set("  - {id: o2, kind: owns, from: p2, to: y}\n", ""),
		"p: work":       add("links", "{id: f, kind: performs, from: p, to: h}"),
		"y: crossing p3": func(s string) string {
			return add("links", "{id: f, kind: uses, from: p3, to: p1}")(s)
		},
		"k: source":       set("text: People are nice", "text: People are nice, quote: '\"Nice\"', source: a book, date: 2026-12-25"),
		"s1: leak h2":     add("pins", "{id: f, kind: rule, about: [s1, h2], text: Show no names, ok: a, no: b}"),
		"y: unplanned u1": set("{where: live, at: 1, seen: unplanned, say: A stranger looks, near: [y, h2]}, ", ""),
		"r: example":      set("text: Be nice", "text: Be nice, ok: please, no: now"),
		"d1: missing":     add("facts", "{about: d1, where: live, at: 2, seen: confirmed}"),
		"d2: unexpected":  add("facts", "{about: d2, where: live, at: 2, seen: confirmed}"),
	}
	live := func(g *Graph) View {
		v, err := g.View("live", "")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	start := parse(t, text+pin)
	all := start.OpenGaps(live(start))
	got, want := keys(all), sortedKeys(fill)
	slices.Sort(got)
	same(t, "the gaps", got, want)

	for _, one := range all {
		name := one.About + ": " + one.Key
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := parse(t, fill[name](text+pin))
			if slices.Contains(keys(g.Gaps(live(g))), name) {
				t.Error("it is filled and still there")
			}
			for kind, state := range map[string]State{"asked": StateAsked, "origin: outside, why: the bank does": StateOutside} {
				closer := fmt.Sprintf("  - {id: c, kind: question, about: [%s], text: Who knows, closes: [%q]", one.About, one.Key)
				if state == StateOutside {
					closer += ", " + kind
				}
				g := parse(t, text+pin+closer+"}\n")
				i := slices.Index(keys(g.Gaps(live(g))), name)
				if i < 0 {
					t.Fatalf("%s: it is gone instead of closed", kind)
				}
				if c := g.Gaps(live(g))[i]; c.State != state || c.By != "c" {
					t.Errorf("%s: it is %q by %q", kind, c.State, c.By)
				}
				if n := len(slices.DeleteFunc(g.OpenGaps(live(g)), func(o Gap) bool { return o.Sort == SortQuestion })); n != len(all)-1 {
					t.Errorf("%s: it left %d gaps open, want %d", kind, n, len(all)-1)
				}
			}
			g = parse(t, text+pin+fmt.Sprintf("  - {id: c, kind: question, about: [%s], text: Who knows, closes: [%q], answer: Me}\n", one.About, one.Key))
			if !slices.Contains(keys(g.OpenGaps(live(g))), name) {
				t.Error("an answer nobody filled in closed it")
			}
		})
	}
}

func add(list, item string) func(string) string {
	if list == "facts" {
		return set("facts: [", "facts: ["+item+", ")
	}
	return set(list+":\n", list+":\n  - "+item+"\n")
}

func set(old, new string) func(string) string {
	return func(s string) string {
		if !strings.Contains(s, old) {
			panic("the test's file doesn't say " + old)
		}
		return strings.Replace(s, old, new, 1)
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()
	seen := "facts: [{about: l2, where: live, at: 1, seen: confirmed}, {about: l3, where: live, at: 1, seen: confirmed}]\n"
	older := parse(t, shop+seen)
	newer := parse(t, strings.NewReplacer(
		"name: Baker}", "name: Baker, scope: s}",
		"  - {id: l1, kind: wants, from: baker, to: sold}\n", "  - {id: l6, kind: does, from: baker, to: sell}\n",
		"at: 1, seen: confirmed}]", "at: 2, seen: missing, because: \"closed\"}]",
	).Replace(shop+seen))
	diff := newer.Compare(older)
	got := make([]string, 0, len(diff))
	for _, c := range diff {
		got = append(got, c.String())
	}
	same(t, "changes", got, []string{
		`changed box baker Baker: scope "" > "s"`,
		`added link l6 Baker does Sell a loaf`,
		`removed link l1 Baker wants Sell bread`,
		`added sighting of l3: missing in live at 2, closed`,
		`removed sighting of l3: confirmed in live at 1`,
	})
	if c := older.Compare(older); len(c) != 0 {
		t.Errorf("it differs from itself: %v", c)
	}
}

func TestGraphNeverChanges(t *testing.T) {
	t.Parallel()
	o := parse(t, shop).Ontology()
	g, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	before := g.Line("loaf")
	loaf := slices.IndexFunc(o.Items, func(i Item) bool { return i.ID == "loaf" })
	o.Items[loaf].Fields["name"] = "Brick"
	o.Items[loaf].List("states")[0] = "fired"
	mine := g.Ontology()
	mine.Items[loaf].Fields["name"] = "Brick"
	if after := g.Line("loaf"); after != before {
		t.Errorf("it said %q, and now %q", before, after)
	}
}

// TestCasesThatFooledThePrototype plants what the design note lists under
// "What the attack changed" and, where the engine settles it, "Still open".
func TestCasesThatFooledThePrototype(t *testing.T) {
	t.Parallel()
	reached := func(g *Graph, id string) map[string]How {
		out := map[string]How{}
		for _, s := range g.Trace(id, Breaks, 0) {
			if _, twice := out[s.ID]; !twice {
				out[s.ID] = s.How
			}
		}
		return out
	}

	t.Run("a changed rule, goal or action reaches those who act", func(t *testing.T) {
		t.Parallel()
		for _, name := range exampleNames(t) {
			g := example(t, name)
			for _, it := range g.Ontology().Items {
				hit := reached(g, it.ID)
				switch {
				case it.Class == Pin && len(hit) == 0:
					t.Errorf("%s: changing %s reaches nothing", name, it.ID)
				case it.Kind == performedBy && reached(g, it.From)[it.To] == "":
					t.Errorf("%s: changing %s misses %s, which performs it", name, it.From, it.To)
				case it.Kind == "serves" && reached(g, it.To)[it.From] == "":
					t.Errorf("%s: changing the goal %s misses %s", name, it.To, it.From)
				}
			}
		}
	})
	t.Run("what may break is not what to look at again", func(t *testing.T) {
		t.Parallel()
		hit := reached(parse(t, shop), "sell")
		if hit["sold"] != MayBreak || hit["till"] != LookAgain {
			t.Errorf("got %v", hit)
		}
	})
	t.Run("a condition on the way is told", func(t *testing.T) {
		t.Parallel()
		g := parse(t, strings.Replace(shop, "to: sold}\n  - {id: l4", "to: sold, when: it is fresh}\n  - {id: l4", 1))
		same(t, "steps", steps(g, "sell", Breaks, 1), []string{"1 may break loaf", "1 may break sold when it is fresh", "1 look at it again till"})
	})
	t.Run("seen running doesn't survive rewiring", func(t *testing.T) {
		t.Parallel()
		seen := func(files string) string {
			g := context(t, files, Unit{Name: "till"})
			o := g.Ontology()
			o.Seen = []Sighting{{About: "sell/serves/sold", Where: "live", At: "1", Seen: "confirmed"}}
			g, err := New(o)
			if err != nil {
				t.Fatal(err)
			}
			v, err := g.View("live", "")
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range g.Links("sell") {
				if l.Kind == serves {
					return l.ID + " " + g.Look(l.ID, v).Seen
				}
			}
			return ""
		}
		fun := mdShop + "== fun.md\n---\n{kind: Goal, core: goal, name: fun}\n---\n"
		same(t, "seen", []string{seen(fun), seen(strings.Replace(fun, "to: sold, as: serves", "to: fun, as: serves", 1))},
			[]string{"sell/serves/sold confirmed", "sell/serves/fun planned"})
	})
	t.Run("a mistyped id is refused, and so is another ontology's", func(t *testing.T) {
		t.Parallel()
		if _, err := New(Ontology{Items: []Item{{Class: Pin, ID: "r", Kind: "rule", About: []string{"h6"}, Fields: map[string]any{"text": "x"}}}}); err == nil {
			t.Error("a rule about a box that isn't there is fine")
		}
		if example(t, "blood-bank").Version() == example(t, "fact-checker").Version() {
			t.Error("two ontologies have one version")
		}
	})
	t.Run("a slice too small for a part's own says so", func(t *testing.T) {
		t.Parallel()
		// The rule is on a link of the part's own work, to a box that doesn't fit.
		text := strings.Replace(shop, "about: [sell]", "about: [l3]", 1)
		text = strings.Replace(text, "loaves a day", strings.Repeat("loaves a day ", 100), 1)
		s, err := parse(t, text).Slice("till", 1000)
		if err != nil || s.Over || !slices.Contains(s.LeftOut, "sold") || !slices.Contains(s.Items, "r") {
			t.Errorf("got %+v, %v", s, err)
		}
		s, _ = parse(t, text).Slice("till", 200)
		if !s.Over || !strings.Contains(s.Text, "OVER BUDGET") || !slices.Contains(s.Items, "loaf") {
			t.Errorf("got %+v", s)
		}
	})
	gapsOf := func(old, new string) []string {
		g := parse(t, strings.Replace(shop, old, new, 1))
		return keys(g.OpenGaps(View{}))
	}
	t.Run("words that only look alike", func(t *testing.T) {
		t.Parallel()
		same(t, "a whole shop", gapsOf("", ""), []string{})
		same(t, "unpaid is not paid", gapsOf("baked > paid", "baked > unpaid"), []string{"loaf: state paid"})
		same(t, "one of several", gapsOf("baked > paid", "'baked > eaten, paid or lost'"), []string{})
		same(t, "a state with and in its name", gapsOf("states: [baked, paid]", "states: [baked, paid and packed]"), []string{"loaf: state paid and packed"})
		packed := strings.NewReplacer("states: [baked, paid]", "states: [baked, paid and packed]", "baked > paid", "baked > paid and packed").Replace(shop)
		same(t, "and reaching it", keys(parse(t, packed).OpenGaps(View{})), []string{})
		same(t, "harming a goal is not serving it", gapsOf("from: sell, to: sold}", "from: sell, to: sold, sign: hurts}"), []string{"sold: served", "sell: purpose"})
		same(t, "telling someone is an effect", gapsOf("links:", "  - {id: show, plane: happens, name: Show, nature: true, trigger: x}\nlinks:\n  - {id: l9, kind: tells, from: show, to: baker}"), []string{})
	})
	t.Run("a question about something else closes nothing", func(t *testing.T) {
		t.Parallel()
		g := parse(t, strings.Replace(shop, ", measure: loaves a day", "", 1)+"  - {id: q, kind: question, about: [sold], text: 'White or brown?'}\n")
		same(t, "gaps", keys(g.OpenGaps(View{})), []string{"sold: measure", "q: answer"})
	})
}
