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

package explorer

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing/example"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// shop is a context as status.context has it: no text, and what is missing by
// name.
func shop() Request {
	return Request{
		Units: []Unit{{Name: "web", Uses: []string{"orders-api"}}, {Name: "orders-api"}},
		Items: []Item{
			{Kind: "Goal", Name: "sell-out", Core: "goal", Standing: "stated", Gaps: []Gap{{Key: "measure", Text: "No way to tell when this goal is reached"}}},
			{Kind: "Actor", Name: "customer", Core: "actor", Standing: "stated", Links: []ItemLink{{To: "reserve-stock", As: "does"}, {To: "sell-out", As: "wants"}}},
			{Kind: "Step", Name: "reserve-stock", Core: "action", Standing: "assumed", Links: []ItemLink{
				{To: "stock", As: "changes", Effect: "free > reserved", When: "the item is in stock"},
				{To: "sell-out", As: "serves"}, {To: "orders-api", As: "performed by"}}},
			{Kind: "Thing", Name: "stock", Core: "thing", Standing: "checked", Links: []ItemLink{
				{To: "orders-api", As: "kept by"},
				{To: "shelf", As: "relates", Verb: "lies on", Affects: "from", Standing: "assumed"}}},
			{Kind: "Thing", Name: "shelf", Core: "thing", Standing: "assumed", Origin: "outside"},
			{Kind: "Number", Name: "turnover", Core: "thing", Standing: "assumed", Origin: "computed", Links: []ItemLink{{To: "stock", As: "computed from"}}},
			{Kind: "Rule", Name: "no-overselling", Core: "rule", Standing: "stated", About: []string{"reserve-stock/changes/stock"}, Because: []string{"law-says"}},
			{Kind: "Fact", Name: "law-says", Core: "fact", Standing: "checked"},
			{Kind: "Question", Name: "how-long", Core: "question", About: []string{"reserve-stock"}, Gaps: []Gap{{Key: "answer", Text: "Nobody has answered this yet"}}},
			{Kind: "Lesson", Name: "cart-first", Links: []ItemLink{{To: "web", As: "about"}}},
		},
	}
}

func explore(t *testing.T, req Request) Answer {
	t.Helper()
	a, err := Explore(req)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func find[T any](t *testing.T, all []T, is func(T) bool) T {
	t.Helper()
	i := slices.IndexFunc(all, is)
	if i < 0 {
		t.Fatalf("not in %+v", all)
	}
	return all[i]
}

func box(t *testing.T, a Answer, id string) Box {
	t.Helper()
	return find(t, a.Boxes, func(b Box) bool { return b.ID == id })
}

// TestReads: nothing the status leaves out is a mistake to the engine.
func TestReads(t *testing.T) {
	t.Parallel()
	files, units, err := asFiles(shop())
	if err != nil {
		t.Fatal(err)
	}
	if _, errs := ontology.OpenFiles(files, units); len(errs) > 0 {
		t.Error(errs)
	}
}

func TestDraws(t *testing.T) {
	t.Parallel()
	a := explore(t, shop())
	layers := make([]string, len(a.Layers))
	for i, l := range a.Layers {
		layers[i] = l.ID
	}
	if got := strings.Join(layers, " "); got != "goal actor action thing unit note" {
		t.Errorf("layers: %s", got)
	}
	if len(a.Boxes) != 9 || len(a.Pins) != 3 {
		t.Errorf("%d boxes and %d pins, want 9 and 3", len(a.Boxes), len(a.Pins))
	}
	if b := box(t, a, "sell-out"); b.Name != "Sell out" || b.Standing != "stated" || len(b.Gaps) != 1 || b.Gaps[0].Fill != "measure" {
		t.Errorf("sell-out: %+v", b)
	}
	if b := box(t, a, "orders-api"); b.Name != "orders-api" || b.Layer != "unit" || b.Standing != "" {
		t.Errorf("a Unit keeps its name, and nobody assumes it: %+v", b)
	}
	says := map[string]string{}
	for _, l := range a.Links {
		says[l.Say] = l.Standing
	}
	for say, standing := range map[string]string{
		"Reserve stock changes Stock (free > reserved), only when the item is in stock": "assumed",
		"Stock lies on Shelf":                      "assumed",
		"Stock is kept by orders-api":              "checked",
		"Turnover is computed from Stock":          "assumed",
		"web uses orders-api":                      "",
		"Reserve stock is performed by orders-api": "assumed",
		"Cart first about web":                     "",
	} {
		if got, ok := says[say]; !ok || got != standing {
			t.Errorf("no link says %q with standing %q: %v", say, standing, says)
		}
	}
}

func TestNotesAloneHaveNoLayerOfTheirOwn(t *testing.T) {
	t.Parallel()
	req := shop()
	req.Items = req.Items[:6]
	for _, l := range explore(t, req).Layers {
		if l.ID == noteLayer {
			t.Error("a context without notes has a plate for them")
		}
	}
}

func TestPicks(t *testing.T) {
	t.Parallel()
	steps := func(all []Step) string {
		out := make([]string, len(all))
		for i, s := range all {
			out[i] = s.ID
			if s.Again {
				out[i] += "?"
			}
			if len(s.When) > 0 {
				out[i] += " when " + strings.Join(s.When, " and ")
			}
		}
		return strings.Join(out, ", ")
	}
	for _, c := range []struct{ pick, breaks, rests, means string }{
		{pick: "shelf", breaks: "stock, orders-api, turnover, web, reserve-stock"},
		{pick: "stock", breaks: "orders-api, turnover, reserve-stock? when the item is in stock, web, reserve-stock, sell-out",
			rests: "shelf, reserve-stock when the item is in stock, customer when the item is in stock, orders-api when the item is in stock"},
		{pick: "no-overselling", breaks: "reserve-stock? when the item is in stock, stock? when the item is in stock, orders-api? when the item is in stock"},
		{pick: "law-says", breaks: "reserve-stock? when the item is in stock, stock? when the item is in stock, orders-api? when the item is in stock"},
		{pick: "stock/kept by/orders-api", means: "When “Stock” changes, “orders-api” may break."},
		{pick: "stock/relates/shelf", means: "When “Shelf” changes, “Stock” may break."},
		{pick: "cart-first/about/web", means: "A change of one doesn’t break the other, as far as anyone has said."},
	} {
		req := shop()
		req.Pick = c.pick
		p := explore(t, req).Pick
		if p == nil {
			t.Errorf("%s: not picked", c.pick)
			continue
		}
		if c.breaks != "" && steps(p.Breaks) != c.breaks {
			t.Errorf("%s breaks %s, want %s", c.pick, steps(p.Breaks), c.breaks)
		}
		if c.rests != "" && steps(p.Rests) != c.rests {
			t.Errorf("%s rests on %s, want %s", c.pick, steps(p.Rests), c.rests)
		}
		if got := strings.Join(p.Means, " "); got != c.means {
			t.Errorf("%s means %q, want %q", c.pick, got, c.means)
		}
	}
	req := shop()
	req.Pick = "nothing"
	if p := explore(t, req).Pick; p != nil {
		t.Errorf("picked what isn't there: %+v", p)
	}
}

func TestTries(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change                Change
		says, text            string
		broken, opens, closes string
		how, on               string
	}{
		"a gap filled": {
			change: Change{Verb: "set", On: "sell-out", Key: "measure", Value: "90% sold: in a week", Why: "asked"},
			says:   "Set the measure of “Sell out” to “90% sold: in a week”",
			text:   "- set: sell-out\n  key: measure\n  value: '90% sold: in a week'\n  why: asked\n",
			closes: "Sell out: No way to tell when this goal is reached", how: "changed", on: "sell-out",
		},
		"a link added": {
			change: Change{Verb: "link", On: "customer", To: "shelf", As: "must not see", Why: "privacy"},
			says:   "Add: Customer must not see Shelf",
			text:   "- link: customer\n  to: shelf\n  as: must not see\n  why: privacy\n",
			how:    "added", on: "customer/must not see/shelf",
		},
		"a link taken away": {
			change: Change{Verb: "unlink", On: "customer", To: "sell-out", As: "wants", Why: "no"},
			says:   "Take away: Customer wants Sell out",
			opens:  "Sell out: Nobody wants this goal", how: "removed", on: "customer/wants/sell-out",
		},
		"a word that can't be": {
			change: Change{Verb: "link", On: "reserve-stock", To: "stock", As: "serves", Why: "no"},
			broken: "reserve-stock: ",
		},
		"something in use removed": {
			change: Change{Verb: "remove", On: "stock", Why: "no"},
			broken: "stock",
		},
		"a rename": {
			change: Change{Verb: "rename", On: "shelf", To: "rack", Why: "their word"},
			says:   "Call “Shelf” “Rack”", how: "added", on: "rack",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := shop()
			req.Changes = []Change{c.change}
			a := explore(t, req)
			if c.broken != "" {
				if all := strings.Join(a.Plan.Broken, "\n"); !strings.Contains(all, c.broken) {
					t.Errorf("broken: %q, want %q", all, c.broken)
				}
				return
			}
			if len(a.Plan.Broken) > 0 {
				t.Fatalf("refused: %v", a.Plan.Broken)
			}
			if a.Plan.Says[0] != c.says {
				t.Errorf("says %q, want %q", a.Plan.Says[0], c.says)
			}
			if c.text != "" && a.Plan.Text != c.text {
				t.Errorf("text:\n%s\nwant:\n%s", a.Plan.Text, c.text)
			}
			if got := strings.Join(a.Plan.Opens, "; "); got != c.opens {
				t.Errorf("opens %q, want %q", got, c.opens)
			}
			if got := strings.Join(a.Plan.Closes, "; "); got != c.closes {
				t.Errorf("closes %q, want %q", got, c.closes)
			}
			how := map[string]string{}
			for _, b := range a.Boxes {
				how[b.ID] = b.How
			}
			for _, l := range a.Links {
				how[l.ID] = l.How
			}
			if how[c.on] != c.how {
				t.Errorf("%s is %q, want %q", c.on, how[c.on], c.how)
			}
		})
	}
}

// TestAnOldStatus: a status from before it said a link's verb still shows the
// link, and says nothing of what it breaks.
func TestAnOldStatus(t *testing.T) {
	t.Parallel()
	req := shop()
	req.Items[3].Links[1] = ItemLink{To: "shelf", As: "relates"}
	req.Pick = "stock/relates/shelf"
	a := explore(t, req)
	l := find(t, a.Links, func(l Link) bool { return l.ID == "stock/relates/shelf" })
	if l.Say != "Stock relates Shelf" || a.Pick != nil {
		t.Errorf("%+v, %+v", l, a.Pick)
	}
}

// TestSeen: a link nobody has seen working looks different from one that was,
// one that worked and fails now says both, and what nobody planned is told (#819).
func TestSeen(t *testing.T) {
	t.Parallel()
	g, _, err := asFiles(shop())
	if err != nil {
		t.Fatal(err)
	}
	now, _ := ontology.OpenFiles(g, []ontology.Unit{{Name: "web"}, {Name: "orders-api"}})
	var links []string
	for _, l := range explore(t, shop()).Links {
		if is, _, _ := now.Proved(l.ID); is != "" {
			links = append(links, l.ID)
		}
	}
	if len(links) < 3 {
		t.Fatalf("only %v can be seen", links)
	}
	req := shop()
	at, later := "2026-06-01T10:00:00Z", "2026-06-02T10:00:00Z"
	req.Seen = []Sighting{
		{About: links[0], Seen: "confirmed", Where: "ci/api", At: at, Commit: "a1", Run: "https://git.example.com/1"},
		{About: links[0], Seen: "missing", Where: "ci/api", At: later, Commit: "b2"},
		{Seen: "unplanned", Where: "ci/api", At: at, Commit: "a1", ID: "api-7", Say: "A post stamp", Near: []string{"stock"}},
		{About: links[1], Seen: "confirmed", Where: "ci/api", At: at, Commit: "a1"},
	}
	req.SeenTotal = len(req.Seen)
	of := func(a Answer, id string) *Proof {
		return find(t, a.Links, func(l Link) bool { return l.ID == id }).Proof
	}
	a := explore(t, req)
	fails := of(a, links[0])
	if fails == nil || fails.Is != "fails now" || fails.Worked == nil || fails.Worked.Commit != "a1" ||
		fails.Worked.Run == "" || fails.Fails == nil || fails.Fails.Commit != "b2" || fails.Fails.At != later {
		t.Errorf("one that fails now: %+v", fails)
	}
	if p := of(a, links[1]); p == nil || p.Is != "seen" || p.Worked.Where != "ci/api" || p.Worked.At != at {
		t.Errorf("a seen one: %+v", p)
	}
	if p := of(a, links[2]); p == nil || p.Is != "never seen" || p.Worked != nil {
		t.Errorf("one nobody saw: %+v", p)
	}
	if len(a.Unplanned) != 1 || a.Unplanned[0].ID != "api-7" {
		t.Errorf("unplanned: %+v", a.Unplanned)
	}
	// Of a list that was cut nobody can say that a link was never seen.
	req.SeenTotal = 400
	if p := of(explore(t, req), links[2]); p != nil {
		t.Errorf("one nobody saw, of a list that was cut: %+v", p)
	}
}

// TestTheStatusLosesNothing: what the page is told of the deposit example, by way
// of the Problem's status, is what the engine says of its files.
func TestTheStatusLosesNothing(t *testing.T) {
	t.Parallel()
	full := example.Graph()
	var units []ontology.Unit
	req := Request{}
	for _, it := range full.Ontology().Items {
		if it.Class != ontology.Box || it.Kind != "unit" {
			continue
		}
		u := ontology.Unit{Name: it.ID}
		for _, l := range full.Links(it.ID) {
			if l.Kind == "uses" && l.From == it.ID {
				u.Uses = append(u.Uses, l.To)
			}
		}
		units, req.Units = append(units, u), append(req.Units, Unit(u))
	}
	status := model.ReadContext(model.ReadContextDir(example.Files(), "context"), units).Status()
	raw, err := json.Marshal(status.Items)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &req.Items); err != nil {
		t.Fatal(err)
	}
	files, _, err := asFiles(req)
	if err != nil {
		t.Fatal(err)
	}
	seen, errs := ontology.OpenFiles(files, units)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	picked := 0
	for _, it := range full.Ontology().Items {
		picked++
		for _, d := range []ontology.Direction{ontology.Breaks, ontology.Rests} {
			got, want := seen.TraceText(seen.Trace(it.ID, d, 3)), full.TraceText(full.Trace(it.ID, d, 3))
			if ids(got) != ids(want) {
				t.Errorf("%s %s:\n%s\nwant:\n%s", it.ID, d, got, want)
			}
		}
	}
	if picked < 100 {
		t.Errorf("compared only %d items", picked)
	}
}

// ids is a trace without the names, which the status doesn't have.
func ids(trace string) string {
	lines := strings.Split(trace, "\n")
	slices.Sort(lines)
	for i, l := range lines {
		how, rest, _ := strings.Cut(l, ": ")
		id := rest
		if _, inside, ok := strings.Cut(rest, " ("); ok {
			id, _, _ = strings.Cut(inside, ")")
		}
		id, _, _ = strings.Cut(id, ",")
		_, when, _ := strings.Cut(l, "; this way only when ")
		lines[i] = how + " " + id + " " + when
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// TestImports keeps what the page gets the engine's own, without Kubernetes or
// a network.
func TestImports(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/JairJosafath/thopus/"
	for dep := range strings.FieldsSeq(string(out)) {
		first, _, _ := strings.Cut(dep, "/")
		if dep == module+"internal/ontology" || dep == module+"internal/explorer" || dep == "go.yaml.in/yaml/v3" {
			continue
		}
		if strings.Contains(first, ".") || dep == "net" || dep == "os/exec" {
			t.Errorf("the explorer links %s; it may use internal/ontology, the standard library and YAML", dep)
		}
	}
}
