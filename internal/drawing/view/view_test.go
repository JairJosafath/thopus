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

package view_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/example"
	"github.com/JairJosafath/thopus/internal/drawing/view"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// change opens the deposit example with something else in it.
func change(t *testing.T, do func(*ontology.Ontology)) *ontology.Graph {
	t.Helper()
	return changed(t, example.Graph(), do)
}

func changed(t *testing.T, g *ontology.Graph, do func(*ontology.Ontology)) *ontology.Graph {
	t.Helper()
	o := g.Ontology()
	do(&o)
	out, err := ontology.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func item(o *ontology.Ontology, id string) *ontology.Item {
	return &o.Items[slices.IndexFunc(o.Items, func(it ontology.Item) bool { return it.ID == id })]
}

// says replaces a part of a file's text.
func says(id, old, new string) func(*ontology.Ontology) {
	return func(o *ontology.Ontology) {
		it := item(o, id)
		if !strings.Contains(it.Text("text"), old) {
			panic(id + " doesn't say " + old)
		}
		it.Fields["text"] = strings.Replace(it.Text("text"), old, new, 1)
	}
}

func without(ids ...string) func(*ontology.Ontology) {
	return func(o *ontology.Ontology) {
		o.Items = slices.DeleteFunc(o.Items, func(it ontology.Item) bool { return slices.Contains(ids, it.ID) })
	}
}

func unsaid(id, name string) func(*ontology.Ontology) {
	return func(o *ontology.Ontology) { delete(item(o, id).Fields, name) }
}

func one(t *testing.T, g *ontology.Graph, id string) view.View {
	t.Helper()
	all := view.All(g, nil)
	i := slices.IndexFunc(all, func(v view.View) bool { return v.ID == id })
	if i < 0 {
		t.Fatalf("no diagram %s", id)
	}
	return all[i]
}

// What the ontology lacks is a gap that names what and where; the strict
// drawing isn't made, and the easy view is.
func TestGaps(t *testing.T) {
	t.Parallel()
	const process, choice = "process/describe-the-case", "decisions/what-the-tenant-can-do"
	for name, tc := range map[string]struct {
		change       func(*ontology.Ontology)
		diagram, gap string
	}{
		"no description of the whole":  {says("deposit-back", "| description | Helps a tenant in England get the deposit back. |", ""), "context", "description: the software"},
		"a person or a system":         {says("landlord", "| type | person |", ""), "context", "type: Landlord"},
		"no technology":                {says("about-daily-jobs", "| technology | Python |", ""), "containers", "technology: Daily jobs"},
		"no such shape":                {says("about-case-app", "| shape | web |", "| shape | round |"), "containers", "shape: Case app"},
		"what an arrow is for":         {says("about-case-app", "| case-records | Reads and writes cases in | SQL |", ""), "containers", "label: Case app -> Case records"},
		"how two containers talk":      {says("about-case-app", "Reads and writes cases in | SQL", "Reads and writes cases in |"), "containers", "protocol: Case app -> Case records"},
		"a row without a link":         {says("about-daily-jobs", "| tenant | Warns", "| landlord | Warns"), "containers", "relation: Daily jobs"},
		"no such detail":               {says("about-case-app", "| technology |", "| tecnology |"), "containers", "detail: Case app: \"tecnology\""},
		"a detail said twice":          {says("about-case-app", "| shape | web |", "| shape | web |\n| shape | app |"), "containers", "detail: Case app: \"shape\" is said twice"},
		"no type of a column":          {says("deposit", "| amount | money |", "| amount | |"), "data", "type: Deposit.amount"},
		"no primary key":               {says("letter", "| id | uuid | primary |", ""), "data", "primary-key: Letter"},
		"no such key":                  {says("letter", "primary", "main"), "data", "attribute: Letter.id"},
		"a key to nothing":             {says("letter", "to case", "to cases"), "data", "foreign-key: Letter.case_id"},
		"a relation without a key":     {says("letter", "| case_id | uuid | to case |", ""), "data", "foreign-key: Case - Letter"},
		"a key without a verb":         {without("case/relates/letter"), "data", "label: Case -> Letter"},
		"no question at a choice":      {says("choose-what-now", "| question | What is possible? |", ""), process, "name: choose-what-now (split)"},
		"no condition on one way":      {unsaid("choose-what-now/leads to/money-comes-back", "when"), process, "condition:"},
		"only what happens when it is": {without("check-what-is-owed/leads to/nothing-is-owed", "nothing-is-owed", "nothing-is-owed/changes/case", "nothing-is-owed/serves/know-your-rights", "nothing-is-owed/kept by/case-records"), process, "condition: Check what is owed"},
		"nothing starts it":            {unsaid("describe-the-case", "trigger"), process, "name: describe-the-case (start)"},
		"nobody does it":               {without("write-the-letter/performed by/case-app"), process, "lane: Write the letter"},
		"a message without a name":     {says("send-the-letter", "| message | letter |", ""), process, "label:"},
		"an event of no kind":          {unsaid("send-the-letter/leads to/no-reply-in-time", "time"), process, "symbols:"},
		"it leads nowhere":             {without("file-the-claim/leads to/decision-comes-in"), process, "end: File the claim"},
		"a state that nothing brings":  {without("open-a-scheme-dispute/changes/case"), "states/case", "reachable: disputed"},
		"a hole in a decision":         {says("what-the-tenant-can-do", "| 1 to 3 times the deposit |  | Housing Act 2004, sections 213 and 214. |", "| none |  | |\n| not | a | row |"), choice, "entries"},
		"a case that no rule covers":   {says("what-the-tenant-can-do", "(in time, late, never)", "(in time, late, never, unknown)"), choice, ""},
		"no contact":                   {says("deposit-back", "| contact |", "| officer |"), "register", "30(1)(a): controller"},
		"whose data":                   {says("evidence", "| whose data |", "| kept for |"), "register", "30(1)(c): Evidence"},
		"how long":                     {says("evidence", "| kept for | 6 years after the case closes |", ""), "register", "30(1)(f): Evidence"},
		"how it is guarded":            {says("about-case-records", "| security | encrypted at rest |", ""), "register", "30(1)(g): Case records"},
		"personal data without a use":  {without("prepare-a-court-claim/changes/claim-pack", "file-the-claim/reads/claim-pack"), "register", "30(1)(b): Claim pack"},
		"no basis for one activity":    {says("forget-in-time", "| lawful basis | (c) legal obligation |", ""), "register", "6(1)"},
		"a Unit that runs as nothing": {func(o *ontology.Ontology) {
			item(o, "in-the-cluster").Fields["units"] = []string{"case-app", "case-records"}
		}, "kubernetes", "symbols: Daily jobs"},
		"an arrow to nothing":            {says("in-the-cluster", "| Service/deposit-back-web | Deployment/deposit-back-app |", "| Service/deposit-back-web | Deployment/web |"), "kubernetes", "connected"},
		"a service where it can't stand": {says("on-aws", "| Amazon SES | mail | Letters and warnings | region |", "| Amazon SES | mail | Letters and warnings | vpc |"), "aws", "groups"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := one(t, change(t, tc.change), tc.diagram)
			if tc.gap == "" {
				// What a rule's not(...) covers holds for a new value too.
				if len(v.Gaps) > 0 {
					t.Error(v.Gaps)
				}
				return
			}
			if !slices.ContainsFunc(v.Gaps, func(g view.Gap) bool { return strings.HasPrefix(g.String(), tc.gap) }) {
				t.Errorf("want a gap %q, got %v", tc.gap, v.Gaps)
			}
			if _, err := v.Draw(drawing.Auto); !errors.Is(err, view.ErrGaps) {
				t.Errorf("a strict drawing with a gap: %v", err)
			}
			if !strings.Contains(v.Text(), tc.gap) {
				t.Error("the text doesn't say what is missing")
			}
			file, err := v.Easy(drawing.Auto)
			if err != nil {
				t.Fatalf("no easy view: %v", err)
			}
			if err := drawing.Verify(file.SVG); err != nil {
				t.Error(err)
			}
		})
	}
}

// A Unit in a cluster calls one on AWS: what the call or the login lacks is a
// gap, on the side that lacks it (#817).
func TestGapsAcross(t *testing.T) {
	t.Parallel()
	const cluster, cloud = "in-the-cluster", "on-aws"
	noUse := without("price-watcher/uses/price-function")
	for name, tc := range map[string]struct {
		change       func(*ontology.Ontology)
		diagram, gap string
	}{
		"no call in the cluster":  {says(cluster, "\n| CronJob/price-watcher | price-function | signed HTTPS |", ""), "kubernetes", "connected: Price watcher -> Price function"},
		"no login in the cluster": {says(cluster, "\n| CronJob/price-watcher | ServiceAccount/price-watcher | logs in to AWS as |", ""), "kubernetes", "login: CronJob/price-watcher"},
		"no use in the cluster":   {noUse, "kubernetes", "relation: CronJob/price-watcher -> price-function"},
		"no call on AWS":          {says(cloud, "\n| price-watcher | api | signed HTTPS |", ""), "aws", "connected: Price watcher -> Price function"},
		"no login on AWS":         {says(cloud, "\n| price-watcher | iam | cluster token for a role |", ""), "aws", "login: Price watcher"},
		"no use on AWS":           {noUse, "aws", "relation: price-watcher -> api"},
		"a Unit on neither side": {func(o *ontology.Ontology) {
			o.Items = append(o.Items, ontology.Item{Class: ontology.Box, ID: "lost", Kind: "unit", Fields: map[string]any{}})
		}, "kubernetes", "symbols: Lost"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := one(t, changed(t, example.Prices(), tc.change), tc.diagram)
			if !slices.ContainsFunc(v.Gaps, func(g view.Gap) bool { return strings.HasPrefix(g.String(), tc.gap) }) {
				t.Errorf("want a gap %q, got %v", tc.gap, v.Gaps)
			}
			if _, err := v.Draw(drawing.Auto); !errors.Is(err, view.ErrGaps) {
				t.Errorf("a strict drawing with a gap: %v", err)
			}
		})
	}
}

// The same ontology gives the same file, whatever the order of its files, and
// each says which version it was drawn from.
func TestSameOntologySameFile(t *testing.T) {
	t.Parallel()
	first, again := view.All(example.Graph(), nil), view.All(change(t, func(*ontology.Ontology) {}), nil)
	for i, v := range first {
		// The process takes longest, and example's golden file holds it already.
		if strings.HasPrefix(v.ID, "process/") {
			continue
		}
		a, err := v.Draw(drawing.Auto)
		if err != nil {
			t.Fatal(err)
		}
		b, err := again[i].Draw(drawing.Auto)
		if err != nil || !bytes.Equal(a.SVG, b.SVG) {
			t.Errorf("%s: two files from one ontology: %v", v.ID, err)
		}
		if !bytes.Contains(a.SVG, []byte(`data-version="`+example.Version+`"`)) {
			t.Errorf("%s doesn't say its version", v.ID)
		}
	}
	other := change(t, says("tenant", "Rents a home", "Rents a flat"))
	if other.Version() == example.Version {
		t.Error("another ontology has the same version")
	}
}

// An ontology that says nothing has gaps, and stops nothing.
func TestEmpty(t *testing.T) {
	t.Parallel()
	g, err := ontology.New(ontology.Ontology{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range view.All(g, nil) {
		if len(v.Gaps) == 0 {
			t.Errorf("%s has no gap", v.ID)
		}
		if _, err := v.Easy(drawing.Auto); err != nil {
			t.Errorf("%s: %v", v.ID, err)
		}
	}
}

// Parallel ways that meet again: the ontology can't say whether the action
// waits for both.
func TestBothAtOnce(t *testing.T) {
	t.Parallel()
	link := func(from, to string) ontology.Item {
		return ontology.Item{Class: ontology.Link, ID: ontology.LinkID(from, "leads to", to), Kind: "leads to", From: from, To: to, Fields: map[string]any{}}
	}
	var o ontology.Ontology
	for _, id := range []string{"bake", "slice", "wrap", "sell"} {
		o.Items = append(o.Items, ontology.Item{Class: ontology.Box, ID: id, Kind: "action", Fields: map[string]any{"name": id, "trigger": "morning"}})
	}
	o.Items = append(o.Items, link("bake", "slice"), link("bake", "wrap"), link("slice", "sell"), link("wrap", "sell"))
	g, err := ontology.New(o)
	if err != nil {
		t.Fatal(err)
	}
	p := view.Processes(g)
	if len(p) != 1 || !slices.ContainsFunc(p[0].Gaps, func(g view.Gap) bool { return g.Rule == "gateway" && g.At == "Sell" }) {
		t.Errorf("%+v", p)
	}
}

// #812: the drawings follow the choices. #805 found one that stayed as it was
// when the choice of where a part runs was another.
func TestAnotherRouteAnotherDrawing(t *testing.T) {
	t.Parallel()
	const cluster = "\n\n| Kind | Name | Namespace |\n| --- | --- | --- |\n| Deployment | scores | game |\n"
	const cloud = "\n\n| AWS service | ID | Name | In |\n| --- | --- | --- | --- |\n| AWS Lambda | scores | Scores | region |\n"
	open := func(picks, table string) []view.View {
		g, errs := ontology.OpenTexts(map[string]string{"scores-route.md": "---\nkind: Choice\ncore: rule\nname: scores-route\n" +
			"decides: [route scores]\npicks: " + picks + "\nover: [\"the other: it fits less\"]\nsaid: they said so\nunits: [scores]\n---\n" +
			"The scores run there." + table}, ontology.Unit{Name: "scores"})
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		return view.All(g, nil)
	}
	drawn := func(all []view.View, id string) (view.View, bool) {
		i := slices.IndexFunc(all, func(v view.View) bool { return v.ID == id })
		if i < 0 {
			return view.View{}, false
		}
		return all[i], true
	}
	for _, tc := range []struct{ picks, table, there, away string }{
		{ontology.RouteKubernetes, cluster, "kubernetes", "aws"},
		{ontology.RouteAWS, cloud, "aws", "kubernetes"},
	} {
		all := open(tc.picks, tc.table)
		if _, ok := drawn(all, tc.away); ok {
			t.Errorf("a part chosen for %s is drawn as %s too", tc.picks, tc.away)
		}
		v, ok := drawn(all, tc.there)
		if !ok || !strings.Contains(v.Text(), "scores") {
			t.Errorf("a part chosen for %s isn't in the drawing %s", tc.picks, tc.there)
		}
		if slices.ContainsFunc(v.Gaps, func(g view.Gap) bool { return g.Rule == "route" || g.Rule == "symbols" }) {
			t.Errorf("%s: %v", tc.there, v.Gaps)
		}
	}
	// The choice changed and the table didn't: the drawing says so.
	v, _ := drawn(open(ontology.RouteAWS, cluster), "kubernetes")
	if !strings.Contains(v.Text(), "route: Scores") {
		t.Errorf("a table that differs from the choice is no gap: %v", v.Gaps)
	}
	if v, ok := drawn(open(ontology.RouteAWS, cluster), "aws"); !ok || !strings.Contains(v.Text(), "symbols: Scores") {
		t.Errorf("the drawing of where it was chosen to run doesn't ask for a table: %v", v.Gaps)
	}
}
