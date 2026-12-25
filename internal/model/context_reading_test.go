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

package model

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

const reserveContext = `---
kind: Step
core: action
name: reserve
scope: checkout
standing: stated
trigger: a customer opens the checkout
links:
  - {to: orders-api, as: performed by}
  - {to: stock, as: changes, effect: "free > reserved", when: "the item is in stock"}
units: [orders-api]
---
Holds the items for 15 minutes.
`

const stockContext = `---
kind: Thing
core: thing
name: stock
links: [{to: orders-api, as: kept by}]
---
`

func typedContext() map[string]string {
	return map[string]string{"context/reserve.md": reserveContext, "context/stock.md": stockContext}
}

func shopObjects() []PlanObject {
	return []PlanObject{{Kind: KindUnit, Name: "orders-api"},
		{Kind: KindUnit, Name: "storefront", Uses: []PlanUse{{Unit: "orders-api"}, {Unit: "nowhere"}}}}
}

func planRefusals(plan Plan, current CurrentModel) []string {
	out := []string{}
	checkPlanContext(plan, current, func(subject, format string, args ...any) {
		out = append(out, subject+": "+fmt.Sprintf(format, args...))
	})
	return out
}

// The operator checks the meaning of a file with a core key, with the plan's
// Units, and says where and what is allowed (#807).
func TestCheckPlanRefusesWhatIsWrongInATypedFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		old  string
		new  string
		want string // "" for a plan that is taken
		says string
	}{
		{"nothing wrong", "", "", "", ""},
		{"an unknown core", "core: action", "core: acton", `plan/context/reserve.md:3: "acton" is no core`, "action"},
		{"an unknown key", "trigger:", "triger:", `plan/context/reserve.md:7: action "reserve" has an unknown key "triger"`, "trigger"},
		{"an unknown kind of link", "as: changes", "as: chnges", `plan/context/reserve.md:10: `, "changes"},
		{"a link to nothing", "to: stock", "to: stok", `plan/context/reserve.md:10: `, "stock"},
		{"a link that can't be", "to: orders-api, as: performed by", "to: stock, as: performed by", `plan/context/reserve.md:9: `, "unit"},
		{"a Unit that isn't there", "units: [orders-api]", "units: [order-api]", `plan/context/reserve.md:11: `, "orders-api"},
		{"a gap is no mistake", "trigger: a customer opens the checkout\n", "", "", ""},
		{"a note says what it likes", "core: action\n", "mood: any\n", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := typedContext()
			plan := Plan{Objects: shopObjects(), Context: []ContextFile{
				contextFile(t, "plan/context/reserve.md", strings.Replace(files["context/reserve.md"], tc.old, tc.new, 1)),
				contextFile(t, "plan/context/stock.md", files["context/stock.md"])}}
			got := planRefusals(plan, CurrentModel{})
			if tc.want == "" {
				if len(got) != 0 {
					t.Errorf("refused: %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.HasPrefix(got[0], tc.want) || !strings.Contains(got[0], tc.says) {
				t.Errorf("refusals = %q, want one that starts with %q and says %q", got, tc.want, tc.says)
			}
		})
	}
}

// What was wrong on main refuses no plan; what the plan makes wrong there does,
// and so does what it leaves wrong in a file it writes (#807).
func TestCheckPlanAnswersForWhatItBrings(t *testing.T) {
	t.Parallel()
	bad := strings.Replace(reserveContext, "as: changes", "as: chnges", 1)
	note := "---\nkind: Concept\nname: %s\nunits: [gone]\n---\n"
	main := map[string]string{"context/reserve.md": bad, "context/broken.md": "nothing",
		"context/old.md": fmt.Sprintf(note, "old"), "context/Up.md": "x", "context/list.txt": "x"}
	for _, tc := range []struct {
		name  string
		round map[string]string
		units []PlanObject
		want  []string
		say   string // plan/changes.yaml
	}{
		{"a round that writes nothing", nil, shopObjects(), nil, ""},
		{"a round that adds a name near the unknown one", map[string]string{"plan/context/stock.md": stockContext}, shopObjects(), nil, ""},
		{"a link to a file that can't be read", map[string]string{"plan/context/new.md": "---\nkind: Concept\nname: new\nlinks: [{to: broken}]\n---\n"},
			shopObjects(), nil, ""},
		{"the mistake written anew", map[string]string{"plan/context/reserve.md": bad}, shopObjects(), []string{"plan/context/reserve.md:10: "}, ""},
		{"the same mistake in another file", map[string]string{"plan/context/newer.md": fmt.Sprintf(note, "newer")}, shopObjects(),
			[]string{"plan/context/newer.md: units: "}, ""},
		{"a file put right", map[string]string{"plan/context/reserve.md": reserveContext, "plan/context/stock.md": stockContext}, shopObjects(), nil,
			"- {unlink: reserve, to: stock, as: chnges, why: no such word}\n"},
		{"a file put right in place (#808)", map[string]string{"plan/context/stock.md": stockContext}, shopObjects(), nil,
			"- {unlink: reserve, to: stock, as: chnges, why: no such word}\n- {link: reserve, to: stock, as: changes, why: w}\n"},
		{"another change to a file that was wrong (#808)", nil, shopObjects(), nil, "- {set: reserve, key: trigger, value: x, why: w}\n"},
		{"a file that was wrong gets another name (#808)", nil, shopObjects(), nil, "- {rename: reserve, to: hold, why: w}\n"},
		{"a change that is a mistake itself (#808)", nil, shopObjects(), []string{"context/reserve.md:"},
			"- {set: reserve, key: triger, value: x, why: w}\n"},
		{"a Unit named like a file of main", nil, append(shopObjects(), PlanObject{Kind: KindUnit, Name: "old"}),
			[]string{"context/old.md: is named like Unit old"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			round, err := ParseContextDir(tc.round, PlanContextDir)
			if err != nil {
				t.Fatal(err)
			}
			changes, err := ontology.ParseProposals(PlanChangesFile, tc.say)
			if err != nil {
				t.Fatal(err)
			}
			got := planRefusals(Plan{Objects: tc.units, Context: round, ContextChanges: changes},
				// reserve.md says standing: stated, so only a new prompt may change it.
				CurrentModel{Objects: shopObjects(), Context: ReadContextDir(main, ContextDir), NewPrompt: true})
			if len(got) != len(tc.want) {
				t.Fatalf("refusals = %q, want %q", got, tc.want)
			}
			for i := range got {
				if !strings.HasPrefix(got[i], tc.want[i]) {
					t.Errorf("refusals[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// A changed file of the round that makes one of main wrong names main's file.
func TestCheckPlanRefusesWhatItBreaksInAnotherFile(t *testing.T) {
	t.Parallel()
	round := contextFile(t, "plan/context/stock.md", strings.Replace(strings.Replace(stockContext, "core: thing", "core: goal", 1),
		"links: [{to: orders-api, as: kept by}]\n", "", 1))
	changes, err := ontology.ParseProposals(PlanChangesFile, "- {unlink: stock, to: orders-api, as: kept by, why: w}\n")
	if err != nil {
		t.Fatal(err)
	}
	got := planRefusals(Plan{Objects: shopObjects(), Context: []ContextFile{round}, ContextChanges: changes},
		CurrentModel{Objects: shopObjects(), Context: ReadContextDir(typedContext(), ContextDir)})
	if len(got) != 1 || !strings.HasPrefix(got[0], "context/reserve.md:10: ") {
		t.Errorf("refusals = %q", got)
	}
}

func TestReadContextDirKeepsWhatItCantRead(t *testing.T) {
	t.Parallel()
	got := ReadContextDir(map[string]string{"context/cart.md": cartContext, "context/a.md": "x", "context/B.md": "x",
		"context/c.txt": "x", "context/d": "x", "context/.keep": "", "slices/e.md": "x"}, ContextDir)
	names := make([]string, 0, len(got))
	for _, f := range got {
		names = append(names, f.Name)
		if (f.Wrong == "") != (f.Name == "cart") {
			t.Errorf("%s: wrong = %q", f.Name, f.Wrong)
		}
	}
	if want := []string{"B.md", "a", "c.txt", "cart", "d (no .md)"}; !slices.Equal(slices.Sorted(slices.Values(names)), want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func reading(files map[string]string) ContextReading {
	return ReadContext(ReadContextDir(files, ContextDir), CurrentContextUnits(shopObjects(), nil))
}

func TestGapsFile(t *testing.T) {
	t.Parallel()
	if got := reading(noteContexts()["small"]).GapsFile("webshop"); got != "" {
		t.Errorf("free notes have gaps:\n%s", got)
	}
	files := typedContext()
	files["context/how-long.md"] = "---\nkind: Question\ncore: question\nname: how-long\nabout: [stock]\n---\nHow long is it held?\n"
	files["context/why.md"] = "---\nkind: Question\ncore: question\nname: why\nabout: [reserve]\ncloses: [purpose]\n---\nWhy hold it?\n"
	files["context/broken.md"] = "nothing"
	got := reading(files).GapsFile("webshop")
	at := 0
	for _, want := range []string{"# What Problem webshop's context lacks\n", "\n## Wrong\n", "- context/broken.md: ",
		"\n## Missing\n", "- gap: storefront: ", "[work]", "\n## Not answered\n", "- question: how-long: How long is it held?",
		"\n## Asked, or not ours\n", "asked by why"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("gaps.md lacks %q after byte %d:\n%s", want, at, got)
		}
		at += i
	}
	many := map[string]string{}
	for i := range MaxStatusContextFiles {
		name := fmt.Sprintf("t%d", i)
		many["context/"+name+".md"] = fmt.Sprintf("---\nkind: Thing\ncore: thing\nname: %s\n---\n", name)
	}
	if got := reading(many).GapsFile("webshop"); !strings.Contains(got, " more\n") || strings.Count(got, "\n- ") != maxGapLines+1 {
		t.Errorf("gaps.md has %d lines", strings.Count(got, "\n- "))
	}
}

// The Problem page draws the context from its status (#505, #807): the form of
// each file and what is missing or wrong in it, and no text.
func TestContextStatus(t *testing.T) {
	t.Parallel()
	files := typedContext()
	files["context/hold.md"] = "---\nkind: Rule\ncore: rule\nname: hold\nabout: [reserve/changes/stock]\nok: 15 minutes\n---\nTEXT\n"
	files["context/how-long.md"] = "---\nkind: Question\ncore: question\nname: how-long\nabout: [stock]\n---\nTEXT?\n"
	files["context/note.md"] = "---\nkind: Flibbertigibbet\nname: note\nlinks: [{to: stock, as: held-by}, {to: stock, as: held-by}]\n" +
		"units: [storefront, storefront, gone]\n---\nTEXT\n"
	files["context/broken.md"] = "TEXT"
	got := reading(files).Status()
	if got.Files != 6 || got.Wrong != 2 || got.Gaps == 0 {
		t.Errorf("Status() counts %d files, %d wrong, %d gaps", got.Files, got.Wrong, got.Gaps)
	}
	data, err := json.Marshal(got.Items)
	if err != nil || strings.Contains(string(data), "TEXT") {
		t.Errorf("the status holds a file's text (%v): %s", err, data)
	}
	items := map[string]ContextItem{}
	for _, item := range got.Items {
		items[item.Name] = item
	}
	if it := items["reserve"]; it.Kind != "Step" || it.Core != "action" || it.Scope != "checkout" || it.Standing != "stated" ||
		!slices.Equal(it.Links, []ContextItemLink{{To: "orders-api", As: "performed by"},
			{To: "stock", As: "changes", When: "the item is in stock", Effect: "free > reserved"}}) ||
		len(it.Gaps) != 1 || it.Gaps[0].Key != "purpose" {
		t.Errorf("reserve = %+v", it)
	}
	if it := items["hold"]; !slices.Equal(it.About, []string{"reserve/changes/stock"}) || len(it.Gaps) != 1 || it.Gaps[0].Key != "example" {
		t.Errorf("hold = %+v", it)
	}
	if it := items["note"]; it.Core != "" || it.Standing != "" || !slices.Equal(it.Links, []ContextItemLink{{To: "stock", As: "held-by"}}) ||
		!slices.Equal(it.Units, []string{"storefront", "gone"}) || !strings.Contains(it.Wrong, `"gone"`) {
		t.Errorf("note = %+v", it)
	}
	if it := items["broken"]; it.Kind != "Unreadable" || !strings.Contains(it.Wrong, "front matter") {
		t.Errorf("broken = %+v", it)
	}
}

// What a trace needs is in the status, or the UI's explorer would say another
// thing breaks than the engine does (#818).
func TestContextStatusHasWhatATraceNeeds(t *testing.T) {
	t.Parallel()
	files := typedContext()
	files["context/total.md"] = "---\nkind: Number\ncore: thing\nname: total\norigin: computed\nhow: a count\n" +
		"links: [{to: stock, as: computed from}, {to: stock, as: relates, verb: counts, affects: from, standing: checked}]\n---\nTEXT\n"
	files["context/law.md"] = "---\nkind: Fact\ncore: fact\nname: law\nabout: [total]\n---\nTEXT\n"
	files["context/hold.md"] = "---\nkind: Rule\ncore: rule\nname: hold\nabout: [total]\nbecause: [law]\n---\nTEXT\n"
	items := map[string]ContextItem{}
	for _, item := range reading(files).Status().Items {
		items[item.Name] = item
	}
	if it := items["total"]; it.Origin != "computed" || !slices.Equal(it.Links, []ContextItemLink{{To: "stock", As: "computed from"},
		{To: "stock", As: "relates", Verb: "counts", Affects: "from", Standing: "checked"}}) {
		t.Errorf("total = %+v", it)
	}
	if it := items["hold"]; !slices.Equal(it.Because, []string{"law"}) {
		t.Errorf("hold = %+v", it)
	}
}

func TestContextStatusKeepsWithinItsLimits(t *testing.T) {
	t.Parallel()
	many := func(n, links int) []ContextFile {
		out := append(make([]ContextFile, 0, n+1), ContextFile{Path: "context/big.md", Kind: strings.Repeat("K", 80), Name: "big"})
		for i := range 30 {
			out[0].Units = append(out[0].Units, fmt.Sprintf("u%d", i))
		}
		for i := range n {
			f := ContextFile{Path: fmt.Sprintf("context/c%03d.md", i), Kind: "Concept", Name: fmt.Sprintf("c%03d", i)}
			for j := range links {
				f.Links = append(f.Links, ContextLink{To: "big", As: fmt.Sprintf("%02d%s", j, strings.Repeat("w", 60))})
			}
			out = append(out, f)
		}
		return out
	}
	for _, tc := range []struct {
		name     string
		n, links int
		all      bool
	}{{"many files", MaxStatusContextFiles + 5, 0, true}, {"files with much in them", MaxStatusContextFiles, 30, false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ReadContext(many(tc.n, tc.links), nil).Status()
			data, err := json.Marshal(got.Items)
			if err != nil || len(data) > maxStatusContextBytes {
				t.Errorf("the status holds %d bytes, %v", len(data), err)
			}
			if got.Files != tc.n+1 || (len(got.Items) == MaxStatusContextFiles) != tc.all || len(got.Items) < 100 {
				t.Errorf("Status() lists %d of %d", len(got.Items), got.Files)
			}
			big := got.Items[0]
			if big.Name != "big" || len(big.Kind) > 63 || len(big.Units) != MaxStatusContextRefs {
				t.Errorf("big = kind %d bytes, %d units", len(big.Kind), len(big.Units))
			}
			if tc.links > 0 && len(got.Items[1].Links) != MaxStatusContextRefs {
				t.Errorf("%d links", len(got.Items[1].Links))
			}
		})
	}
}

// The engine gets the Problem's Units with what they use of each other, and
// those a merge took away.
func TestContextUnits(t *testing.T) {
	t.Parallel()
	got := CurrentContextUnits(shopObjects(), []ReshapeRecord{
		{Reshape: Reshape{Kind: ReshapeMerge, Unit: "payments", Into: "orders-api"}, Phase: ReshapeDone},
		{Reshape: Reshape{Kind: ReshapeMerge, Unit: "storefront", Into: "orders-api"}, Phase: ReshapeCarrying}})
	want := []ontology.Unit{{Name: "orders-api"}, {Name: "storefront", Uses: []string{"orders-api"}}, {Name: "payments"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("CurrentContextUnits() = %v, want %v", got, want)
	}
}
