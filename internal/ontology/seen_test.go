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
	"slices"
	"strings"
	"testing"
)

const (
	doneBy  = "reserve-stock/performed by/orders-api"
	reserve = "reserve-stock/changes/stock"
	worthIt = "reserve-stock/serves/no-overselling"
)

// withWeb is the shop with a second Unit that shows the stock.
var (
	withWeb = with(Files{
		"context/show-stock.md": "---\nkind: Step\ncore: action\nname: show-stock\nlinks:\n" +
			"  - {to: web, as: performed by}\n  - {to: stock, as: reads}\n---\n",
	})
	webUnits = []Unit{{Name: "orders-api"}, {Name: "web", Uses: []string{"orders-api"}}}
)

func readShop(t *testing.T, files Files, units []Unit) *Graph {
	t.Helper()
	g, errs := OpenFiles(files, units)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return g
}

func TestCovers(t *testing.T) {
	t.Parallel()
	g := readShop(t, withWeb, webUnits)
	for _, tc := range []struct {
		name, unit string
		about      []string
		want       []string
	}{
		{"a step, with what it does within the part", "orders-api", []string{"reserve-stock"}, []string{doneBy, reserve}},
		{"a link", "orders-api", []string{reserve}, []string{reserve}},
		{"what a goal is worth is nothing a check can see", "orders-api", []string{worthIt, "no-overselling"}, nil},
		{"another part's step", "orders-api", []string{"show-stock"}, nil},
		{"a link to another part has to be named", "web", []string{"show-stock"}, []string{"show-stock/performed by/web"}},
		{"and then counts", "web", []string{"show-stock/reads/stock"}, []string{"show-stock/reads/stock"}},
		{"a Unit says nothing of its links", "web", []string{"web"}, nil},
		{"nor does a rule or a note", "orders-api", []string{"fifteen-minutes", "checkout", "gone"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := g.Covers(Task{Unit: tc.unit, About: tc.about})
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("covers %q, want %q", got, tc.want)
			}
		})
	}
}

func saw(about, seen, where, at string) Sighting {
	return Sighting{About: about, Seen: seen, Where: where, At: at, Commit: "0123456789abcdef", Because: "#4 Reserve"}
}

func TestProved(t *testing.T) {
	t.Parallel()
	ci := func(seen, at string) Sighting { return saw(reserve, seen, "ci/orders-api", at) }
	for _, tc := range []struct {
		name          string
		seen          []Sighting
		want          Proof
		worked, fails string
	}{
		{"nobody looked", nil, NeverSeen, "", ""},
		{"it worked", []Sighting{ci(Confirmed, "2026-12-01")}, SeenWorking, "2026-12-01", ""},
		{"it worked, and fails now", []Sighting{ci(Confirmed, "2026-12-01"), ci(Missing, "2026-12-02")}, FailsNow, "2026-12-01", "2026-12-02"},
		{"and works again", []Sighting{ci(Confirmed, "2026-12-03"), ci(Missing, "2026-12-02")}, SeenWorking, "2026-12-03", ""},
		{"it never worked, so nothing is lost", []Sighting{ci(Missing, "2026-12-02")}, NeverSeen, "", ""},
		{"works in one place and fails in another", []Sighting{
			ci(Confirmed, "2026-12-01"), ci(Missing, "2026-12-02"), saw(reserve, Confirmed, "live/orders-api", "2026-12-05"),
		}, FailsNow, "2026-12-01", "2026-12-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := readShop(t, shopFiles, shopUnits).WithSeen(tc.seen)
			p, worked, fails := g.Proved(reserve)
			if p != tc.want || worked.At != tc.worked || fails.At != tc.fails {
				t.Errorf("got %q, worked %q, fails %q", p, worked.At, fails.At)
			}
		})
	}
	g := readShop(t, shopFiles, shopUnits).WithSeen([]Sighting{saw(worthIt, Confirmed, "ci/orders-api", "2026-12-01")})
	if p, _, _ := g.Proved(worthIt); p != "" {
		t.Errorf("a link no check can see is %q", p)
	}
}

// A link that changes loses its "seen", and one that doesn't keeps it.
func TestCarryAfterAChange(t *testing.T) {
	t.Parallel()
	seen := []Sighting{saw(reserve, Confirmed, "ci/orders-api", "2026-12-01"), saw(doneBy, Confirmed, "ci/orders-api", "2026-12-01")}
	other := "context/other-stock.md"
	for _, tc := range []struct {
		name, text string
		files      Files
		want       []string
	}{
		{"its condition", "- set: " + reserve + "\n  key: when\n  value: always\n  why: simpler\n", nil, []string{doneBy}},
		{"its effect", "- set: " + reserve + "\n  key: effect\n  value: free > gone\n  why: simpler\n", nil, []string{doneBy}},
		{"its end", "- unlink: reserve-stock\n  to: stock\n  as: changes\n  why: another shelf\n- link: reserve-stock\n  to: other-stock\n  as: changes\n  effect: free > gone\n  why: another shelf\n",
			Files{"context/fifteen-minutes.md": "", other: "---\nkind: Concept\ncore: thing\nname: other-stock\norigin: given\n---\n"}, []string{doneBy}},
		{"only how sure it is", "- set: " + reserve + "\n  key: standing\n  value: stated\n  why: they said so\n", nil, []string{reserve, doneBy}},
		{"a box's name", "- rename: stock\n  to: shelf\n  why: their word\n", nil, []string{"reserve-stock/changes/shelf", doneBy}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := Plan(with(tc.files), shopUnits, Ask{Proposals: proposals(t, tc.text)})
			if len(o.Broken) > 0 {
				t.Fatal(o.Broken)
			}
			var got []string
			for _, s := range o.Carry(seen) {
				got = append(got, s.About)
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("kept %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSeenFile(t *testing.T) {
	t.Parallel()
	odd := NewUnplanned("web-31", "Issue #31 was merged", "orders-api")
	odd.Where, odd.At, odd.Commit = "ci/web", "2026-12-02T10:00:00Z", "abc"
	want := []Sighting{saw(reserve, Confirmed, "ci/orders-api", "2026-12-01T09:00:00Z"), odd}
	text, err := WriteSeen("# The operator writes this.\n", want)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := WriteSeen("# The operator writes this.\n", []Sighting{want[1], want[0]})
	if text != again {
		t.Error("the order of the list shows in the file")
	}
	got, errs := ReadSeen(Files{"seen/a.yaml": text, "seen/README.md": "no list"})
	if len(errs) > 0 || len(got) != 2 {
		t.Fatal(got, errs)
	}
	for _, s := range got {
		s.Place = Place{}
		if !slices.ContainsFunc(want, func(w Sighting) bool {
			return w.About == s.About && w.ID == s.ID && w.At == s.At && w.Commit == s.Commit && w.Seen == s.Seen &&
				w.Because == s.Because && slices.Equal(w.Near, s.Near)
		}) {
			t.Errorf("read back %+v", s)
		}
	}
	for name, bad := range map[string]string{
		"no list": "about: x\n", "a word nobody knows": "- {about: x, seen: surely, where: ci/web, at: \"2026-12-01\"}\n",
		"no time": "- {about: x, seen: confirmed, where: ci/web}\n",
	} {
		if got, errs := ReadSeen(Files{"seen/a.yaml": bad}); len(errs) == 0 || len(got) > 0 {
			t.Errorf("%s: read %v, %v", name, got, errs)
		}
	}
}

// What nobody planned stays open until a rule or question closes it, and a
// plan can close it though the files don't say it was seen.
func TestUnplanned(t *testing.T) {
	t.Parallel()
	odd := NewUnplanned("orders-api-31", "Issue #31 “Gift cards” was merged", "orders-api")
	odd.Where, odd.At = "ci/orders-api", "2026-12-02"
	g := readShop(t, shopFiles, shopUnits).WithSeen([]Sighting{odd})
	if got := g.Unplanned(); len(got) != 1 || got[0].ID != odd.ID {
		t.Fatalf("open: %v", got)
	}
	if text := g.SeenText(); !strings.Contains(text, "Seen, and in no plan:\n  orders-api-31, near orders-api") ||
		!strings.Contains(text, "[unplanned orders-api-31]") || !strings.Contains(text, "Planned, and never seen working:") {
		t.Error(text)
	}
	closed := readShop(t, with(Files{"context/gift-cards.md": "---\nkind: Rule\ncore: rule\nname: gift-cards\nabout: [orders-api]\n" +
		"closes: [unplanned orders-api-31]\n---\nGift cards stay out of the plan.\n"}), shopUnits)
	if got := closed.WithSeen([]Sighting{odd}).Unplanned(); len(got) != 0 {
		t.Errorf("still open: %v", got)
	}
	if got := closed.ClosesUnplanned(); got["orders-api-31"] != "gift-cards" {
		t.Errorf("closes %v", got)
	}
}

// Free notes have nothing that can be seen.
func TestSeenTextOfNotes(t *testing.T) {
	t.Parallel()
	g := readShop(t, Files{"context/idea.md": "---\nkind: Concept\nname: idea\n---\n"}, nil)
	if got := g.SeenText(); got != "It has no link that a check can see work.\n" {
		t.Error(got)
	}
}
