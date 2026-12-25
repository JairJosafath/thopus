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
	"maps"
	"slices"
	"strings"
	"testing"
)

// A shop, small enough to read: an action somebody stated, what it changes,
// a rule about it and about its link, and a note.
var shopFiles = Files{
	"context/reserve-stock.md": `---
kind: Step
core: action
name: reserve-stock
# how it starts
trigger: a customer opens the checkout
links:
  # the point of it all
  - {to: orders-api, as: performed by}
  - {to: stock, as: changes, effect: "free > reserved", when: "the item is in stock"}
  - {to: no-overselling, as: serves}
units: [orders-api]
---
Holds the items for 15 minutes, then lets them go.
`,
	"context/stock.md": `---
kind: Concept
core: thing
name: stock
origin: given
links:
  - {to: orders-api, as: kept by}
---
`,
	"context/no-overselling.md": `---
kind: Goal
core: goal
name: no-overselling
standing: stated
measure: nobody is refunded for an empty shelf
---
`,
	"context/fifteen-minutes.md": `---
kind: Rule
core: rule
name: fifteen-minutes
about: [reserve-stock, reserve-stock/changes/stock]
---
A reservation ends after 15 minutes.
`,
	"context/gift-wrap.md": "---\nkind: Concept\nname: gift-wrap\nmood: any key a note likes\n---\nPaper and a bow.\n",
	"context/checkout.md":  "---\nkind: Concept\nname: checkout\nlinks: [{to: gift-wrap, as: offers}]\n---\n",
}

var shopUnits = []Unit{{Name: "orders-api"}}

// with is the shop with some files put in its place; "" takes one away.
func with(files Files) Files {
	out := maps.Clone(shopFiles)
	for p, text := range files {
		if out[p] = text; text == "" {
			delete(out, p)
		}
	}
	return out
}

func proposals(t *testing.T, text string) []Proposal {
	t.Helper()
	out, err := ParseProposals("plan/changes.yaml", text)
	if err != nil {
		t.Fatalf("ParseProposals() = %v", err)
	}
	return out
}

func planned(t *testing.T, text string) Outcome {
	t.Helper()
	return Plan(shopFiles, shopUnits, Ask{Proposals: proposals(t, text)})
}

// diffs are the lines an outcome changes, by file.
func diffs(o Outcome) map[string]string {
	out := map[string]string{}
	for _, f := range o.Files {
		out[strings.TrimSuffix(strings.TrimPrefix(f.Path, "context/"), ".md")] = lineDiff(f.Before, f.After)
	}
	return out
}

func TestPlanChangesOnlyTheLinesItIsAbout(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ask string
		want      map[string]string
	}{
		{"a key", `- {set: reserve-stock, key: trigger, value: the customer pays, why: prompt 4}`, map[string]string{
			"reserve-stock": "- trigger: a customer opens the checkout\n+ trigger: the customer pays\n"}},
		{"a new key", `- {set: stock, key: scope, value: selling, why: w}`, map[string]string{"stock": "+ scope: selling\n"}},
		{"a key goes", `- {set: stock, key: origin, value: null, why: w}`, map[string]string{"stock": "- origin: given\n"}},
		{"the text", "- {set: gift-wrap, key: text, value: Only paper., why: w}", map[string]string{
			"gift-wrap": "- Paper and a bow.\n+ Only paper.\n"}},
		{"a value YAML would read as something else", `- {set: stock, key: scope, value: "no", why: w}`,
			map[string]string{"stock": "+ scope: \"no\"\n"}},
		{"what a link says", `- {set: reserve-stock/changes/stock, key: when, value: the shop is open, why: w}`, map[string]string{
			"reserve-stock": "-   - {to: stock, as: changes, effect: \"free > reserved\", when: \"the item is in stock\"}\n" +
				"+   - {to: stock, as: changes, effect: \"free > reserved\", when: the shop is open}\n"}},
		{"a new link", `- {link: gift-wrap, to: stock, as: uses-up, when: it is sold, why: w}`, map[string]string{
			"gift-wrap": "+ links:\n+   - {to: stock, as: uses-up, when: it is sold}\n"}},
		{"a link goes", `- {unlink: checkout, to: gift-wrap, as: offers, why: w}`, map[string]string{
			"checkout": "- links: [{to: gift-wrap, as: offers}]\n"}},
		{"a removal with its links", "- {unlink: checkout, to: gift-wrap, as: offers, why: w}\n- {remove: gift-wrap, why: w}",
			map[string]string{"checkout": "- links: [{to: gift-wrap, as: offers}]\n",
				"gift-wrap": "- ---\n- kind: Concept\n- name: gift-wrap\n- mood: any key a note likes\n- ---\n- Paper and a bow.\n"}},
		{"nothing", `[]`, map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := planned(t, tc.ask)
			if len(o.Broken) > 0 {
				t.Fatalf("Plan() breaks %v", o.Broken)
			}
			if got := diffs(o); !maps.Equal(got, tc.want) {
				t.Errorf("Plan() changes\n%v\nwant\n%v", got, tc.want)
			}
		})
	}
}

func TestPlanRenamesEverywhere(t *testing.T) {
	t.Parallel()
	o := planned(t, `- {rename: stock, to: shelf, why: the word the customers use}`)
	if len(o.Broken) > 0 {
		t.Fatalf("Plan() breaks %v", o.Broken)
	}
	want := map[string]string{
		"stock": lineDiff(shopFiles["context/stock.md"], ""),
		"shelf": lineDiff("", strings.Replace(shopFiles["context/stock.md"], "name: stock", "name: shelf", 1)),
		"reserve-stock": "-   - {to: stock, as: changes, effect: \"free > reserved\", when: \"the item is in stock\"}\n" +
			"+   - {to: shelf, as: changes, effect: \"free > reserved\", when: \"the item is in stock\"}\n",
		"fifteen-minutes": "- about: [reserve-stock, reserve-stock/changes/stock]\n+ about: [reserve-stock, reserve-stock/changes/shelf]\n",
	}
	if got := diffs(o); !maps.Equal(got, want) {
		t.Errorf("Plan() changes\n%v\nwant\n%v", got, want)
	}
}

func TestPlanRefuses(t *testing.T) {
	t.Parallel()
	typed := shopFiles["context/reserve-stock.md"]
	for _, tc := range []struct {
		name, ask string
		files     Files
		want      []string
	}{
		{name: "a removal something links to, with the list", ask: `- {remove: gift-wrap, why: w}`,
			want: []string{"plan/changes.yaml:1: remove gift-wrap: gift-wrap is still named by checkout ({to: gift-wrap, as: offers})"}},
		{name: "a removal a rule is about", ask: `- {remove: reserve-stock, why: w}`,
			want: []string{"still named by fifteen-minutes (about: reserve-stock), fifteen-minutes (about: reserve-stock/changes/stock)"}},
		{name: "unlinking a link a rule is about", ask: `- {unlink: reserve-stock, to: stock, as: changes, why: w}`,
			want: []string{"reserve-stock/changes/stock is still named by fifteen-minutes"}},
		{name: "a file that isn't there", ask: `- {remove: gift-wrp, why: w}`, want: []string{`there is no file "gift-wrp" (did you mean "gift-wrap"?)`}},
		{name: "a link that isn't there", ask: `- {unlink: checkout, to: stock, as: offers, why: w}`,
			want: []string{"the file has no such link; it has: {to: gift-wrap, as: offers}"}},
		{name: "a link that is there", ask: `- {link: checkout, to: gift-wrap, as: offers, why: w}`, want: []string{"the link is there already"}},
		{name: "a key that isn't there", ask: `- {set: stock, key: keep, value: null, why: w}`, want: []string{"it has no keep"}},
		{name: "a name by set", ask: `- {set: stock, key: name, value: shelf, why: w}`, want: []string{"{rename: stock"}},
		{name: "links by set", ask: `- {set: stock, key: links, value: [], why: w}`, want: []string{"with link and unlink"}},
		{name: "a link rewired by set", ask: `- {set: reserve-stock/changes/stock, key: to, value: gift-wrap, why: w}`,
			want: []string{"is another link: unlink this one and link the new one"}},
		{name: "a rename onto another file", ask: `- {rename: stock, to: checkout, why: w}`, want: []string{`there is a file "checkout" already`}},
		{name: "a rename out of the folder", ask: `- {rename: stock, to: ../../plan/model, why: w}`, want: []string{"is no name for a file"}},
		{name: "a file used after it went", ask: "- {rename: stock, to: shelf, why: w}\n- {set: stock, key: scope, value: x, why: w}",
			want: []string{"an earlier change already says rename stock to shelf"}},
		{name: "every mistake at once", ask: "- {remove: a, why: w}\n- {remove: b, why: w}",
			want: []string{"plan/changes.yaml:1", "plan/changes.yaml:2"}},
		{name: "a file removed and written", ask: `- {remove: gift-wrap, why: w}`,
			files: Files{"context/gift-wrap.md": "---\nkind: Concept\nname: gift-wrap\n---\n"}, want: []string{"do one of the two"}},
		{name: "a rewrite that drops a key", files: Files{"context/reserve-stock.md": strings.Replace(typed,
			"trigger: a customer opens the checkout\n", "", 1)},
			want: []string{"context/reserve-stock.md: is written without its trigger; keep it, or say so with - {set: reserve-stock, key: trigger, value: null"}},
		{name: "a rewrite that drops a link", files: Files{"context/reserve-stock.md": strings.Replace(typed,
			"  - {to: no-overselling, as: serves}\n", "", 1)},
			want: []string{"- {unlink: reserve-stock, to: no-overselling, as: serves, why: ...}"}},
		{name: "a rewrite that drops a condition", files: Files{"context/reserve-stock.md": strings.Replace(typed,
			`, when: "the item is in stock"`, "", 1)},
			want: []string{"- {set: reserve-stock/changes/stock, key: when, value: null, why: ...}"}},
		{name: "a rewrite that drops what a rule is about", files: Files{"context/fifteen-minutes.md": strings.Replace(
			shopFiles["context/fifteen-minutes.md"], "reserve-stock, ", "", 1)},
			want: []string{"without its about: reserve-stock;"}},
		{name: "a typed file made a note", files: Files{"context/stock.md": "---\nkind: Concept\nname: stock\norigin: given\n" +
			"links: [{to: orders-api, as: kept by}]\n---\n"}, want: []string{"without its core"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := Plan(shopFiles, shopUnits, Ask{Proposals: proposals(t, tc.ask), Files: tc.files})
			if len(o.Broken) != len(tc.want) && len(tc.want) > 1 || len(o.Broken) == 0 {
				t.Fatalf("Plan() breaks %d rules, want %d:\n%v", len(o.Broken), len(tc.want), o.Broken)
			}
			for _, want := range tc.want {
				if !strings.Contains(o.Broken.Error(), want) {
					t.Errorf("Plan() breaks\n%v\nwant %q", o.Broken, want)
				}
			}
		})
	}
}

// What a rewrite drops may be said beside it, and a note's text is its
// writer's, as before.
func TestPlanTakesARewriteThatSaysWhatItDrops(t *testing.T) {
	t.Parallel()
	short := strings.Replace(strings.Replace(shopFiles["context/reserve-stock.md"], "trigger: a customer opens the checkout\n", "", 1),
		"  - {to: no-overselling, as: serves}\n", "", 1)
	o := Plan(shopFiles, shopUnits, Ask{Files: Files{"context/reserve-stock.md": short, "context/gift-wrap.md": "---\nkind: Idea\nname: gift-wrap\n---\n"},
		Proposals: proposals(t, "- {set: reserve-stock, key: trigger, value: null, why: w}\n"+
			"- {unlink: reserve-stock, to: no-overselling, as: serves, why: w}")})
	if len(o.Broken) > 0 {
		t.Errorf("Plan() breaks %v", o.Broken)
	}
}

func TestParseProposalsIsStrict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"not a list", `remove: x`, "must be a list of changes"},
		{"no verb", `- {delete: x, why: w}`, "a change says one of: set, link, unlink, remove, rename"},
		{"two verbs", `- {remove: x, rename: y, to: z, why: w}`, "does one thing"},
		{"a removal without a why", `- {remove: x}`, "remove needs a why"},
		{"a removal by an empty name", `- {remove: "", why: w}`, "must be a text"},
		{"an empty why", `- {remove: x, why: " "}`, "why must be a text"},
		{"an unknown key", `- {remove: x, whi: w}`, `unknown key "whi" (did you mean "why"?)`},
		{"a set without a value", `- {set: x, key: k, why: w}`, "value: null takes the key away"},
		{"twice the same key", "- remove: x\n  why: w\n  why: v", `says "why" twice`},
		{"two documents", "- {remove: x, why: w}\n---\n- {remove: y, why: w}", "more than one document"},
		{"no YAML", "- {", "plan/changes.yaml"},
		{"a list of words", "- x", "a change says one of"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseProposals("plan/changes.yaml", tc.text); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ParseProposals() = %v, want %q", err, tc.want)
			}
		})
	}
	if got, err := ParseProposals("plan/changes.yaml", ""); err != nil || got != nil {
		t.Errorf("ParseProposals() of nothing = %v, %v", got, err)
	}
}

func TestApplyPlansAgain(t *testing.T) {
	t.Parallel()
	ask := Ask{Proposals: proposals(t, `- {set: reserve-stock, key: trigger, value: the customer pays, why: prompt 4}`)}
	first := Plan(shopFiles, shopUnits, ask)
	elsewhere := with(Files{"context/gift-wrap.md": "---\nkind: Concept\nname: gift-wrap\n---\nOnly paper now.\n"})
	out, err := Apply(elsewhere, shopUnits, ask, first)
	if err != nil || len(out.Files) != 1 || !strings.Contains(out.Files[0].After, "trigger: the customer pays") {
		t.Errorf("Apply() after a change elsewhere = %v, %v", out, err)
	}
	outdated := with(Files{"context/reserve-stock.md": strings.Replace(shopFiles["context/reserve-stock.md"], "opens the checkout", "fills a cart", 1)})
	_, err = Apply(outdated, shopUnits, ask, first)
	if err == nil || !strings.Contains(err.Error(), "context/reserve-stock.md has changed since it was read:\n"+
		"- trigger: a customer opens the checkout\n+ trigger: a customer fills a cart\n") {
		t.Errorf("Apply() on a file that changed = %v", err)
	}
	if _, err = Apply(with(Files{"context/reserve-stock.md": ""}), shopUnits, ask, first); err == nil {
		t.Error("Apply() on a file that went passes")
	}
	if len(shopFiles) != 6 || !strings.Contains(shopFiles["context/reserve-stock.md"], "opens the checkout") {
		t.Error("Plan or Apply wrote to the files it was given")
	}
}

// What somebody stated is told, so that the caller can keep a round without a
// new prompt off it.
func TestPlanTellsWhatWasStated(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ask string
		files     Files
		want      []string
	}{
		{name: "changed", ask: `- {set: no-overselling, key: measure, value: x, why: w}`, want: []string{"no-overselling"}},
		{name: "rewritten", files: Files{"context/no-overselling.md": shopFiles["context/no-overselling.md"] + "More.\n"}, want: []string{"no-overselling"}},
		{name: "written as it is", files: Files{"context/no-overselling.md": shopFiles["context/no-overselling.md"]}},
		{name: "another file", ask: `- {set: stock, key: scope, value: x, why: w}`},
		{name: "linked to by its new name only", ask: `- {rename: stock, to: shelf, why: w}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Plan(shopFiles, shopUnits, Ask{Proposals: proposals(t, tc.ask), Files: tc.files}).Stated; !slices.Equal(got, tc.want) {
				t.Errorf("Stated = %v, want %v", got, tc.want)
			}
		})
	}
}

func changed(o Outcome) (changes, opened, closed, affected []string) {
	for _, c := range o.Changes {
		changes = append(changes, c.How+" "+c.ID)
	}
	for _, g := range o.NewGaps {
		opened = append(opened, g.About+" "+g.Key)
	}
	for _, g := range o.ClosedGaps {
		closed = append(closed, g.About+" "+g.Key)
	}
	for _, s := range o.Affected {
		affected = append(affected, s.ID)
	}
	slices.Sort(affected)
	return changes, opened, closed, affected
}

// #808: a plan says what it means, what becomes missing or stops being so, and
// what else it reaches.
func TestPlanTellsWhatItMeans(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ask                         string
		changes, opened, closed, affected []string
	}{
		{name: "a link goes", ask: `- {unlink: reserve-stock, to: no-overselling, as: serves, why: w}`,
			changes:  []string{"removed reserve-stock/serves/no-overselling"},
			opened:   []string{"no-overselling served", "reserve-stock purpose"},
			affected: []string{"no-overselling", "orders-api", "reserve-stock"}},
		{name: "a key goes", ask: `- {set: reserve-stock, key: trigger, value: null, why: w}`,
			changes: []string{"changed reserve-stock"}, opened: []string{"reserve-stock trigger"},
			affected: []string{"no-overselling", "orders-api", "stock"}},
		{name: "a note's text", ask: `- {set: gift-wrap, key: text, value: Only paper., why: w}`, changes: []string{"changed gift-wrap"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := planned(t, tc.ask)
			changes, opened, closed, affected := changed(o)
			if len(o.Broken) > 0 || !slices.Equal(changes, tc.changes) || !slices.Equal(opened, tc.opened) ||
				!slices.Equal(closed, tc.closed) || !slices.Equal(affected, tc.affected) {
				t.Errorf("Plan() = changes %v, new gaps %v, closed gaps %v, affected %v, want %v; broken %v",
					changes, opened, closed, affected, tc, o.Broken)
			}
		})
	}
	without := planned(t, `- {set: reserve-stock, key: trigger, value: null, why: w}`).Files[0].After
	o := Plan(with(Files{"context/reserve-stock.md": without}), shopUnits,
		Ask{Proposals: proposals(t, `- {set: reserve-stock, key: trigger, value: a customer pays, why: w}`)})
	if _, _, closed, _ := changed(o); !slices.Equal(closed, []string{"reserve-stock trigger"}) {
		t.Errorf("filling it in closes %v", closed)
	}
}

// What was wrong before never refuses a change, and doesn't hide what the
// change breaks itself.
func TestPlanRefusesOnlyWhatTheAskBrings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ask      string
		main           Files
		broken, before string
	}{
		{name: "a bad file elsewhere", ask: `- {set: stock, key: scope, value: selling, why: w}`,
			main: Files{"context/old.md": "---\nkind: Step\ncore: verb\nname: old\n---\n"}, before: `context/old.md:3: "verb" is no core`},
		{name: "a bad file it changes", ask: `- {set: old, key: trigger, value: noon, why: w}`,
			main: Files{"context/old.md": "---\nkind: Step\ncore: action\nname: old\ntriger: x\n---\n"}, before: `unknown key "triger"`},
		{name: "advice that reads differently now", ask: `- {rename: gift-wrap, to: stocks, why: w}`,
			main: Files{"context/old.md": "---\nkind: Step\nname: old\nlinks: [{to: stokc, as: x}]\n---\n"}, before: `goes to "stokc"`},
		{name: "its own mistake beside an old one", ask: `- {link: stock, to: nowhere, as: relates, verb: is near, affects: to, why: w}`,
			main:   Files{"context/old.md": "no front matter"},
			before: "context/old.md:1", broken: `goes to "nowhere", which doesn't exist`},
		{name: "a file named like a Unit", ask: `- {rename: stock, to: orders-api, why: w}`,
			broken: `context/orders-api.md: is named like Unit orders-api`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := Plan(with(tc.main), shopUnits, Ask{Proposals: proposals(t, tc.ask)})
			if got := o.Broken.Error(); (tc.broken == "") != (got == "") || !strings.Contains(got, tc.broken) {
				t.Errorf("Plan() breaks %q, want %q", got, tc.broken)
			}
			if got := o.Already.Error(); (tc.before == "") != (got == "") || !strings.Contains(got, tc.before) {
				t.Errorf("Plan() says %q was wrong already, want %q", got, tc.before)
			}
		})
	}
}

// #808: a rewired link is another link, so nothing seen of the old one is
// kept for it; a rename is the same thing under another name.
func TestCarryDropsWhatWasSeenOfARewiredLink(t *testing.T) {
	t.Parallel()
	const link = "reserve-stock/changes/stock"
	seen := []Sighting{
		{About: link, Where: "test", At: "1", Seen: "confirmed"},
		{About: "stock", Where: "test", At: "1", Seen: "confirmed"},
		{ID: "double", Where: "live", At: "2", Seen: unplanned, Say: "sold twice", Near: []string{link}},
	}
	look := func(o Outcome, id string) string {
		t.Helper()
		if len(o.Broken) > 0 {
			t.Fatalf("Plan() breaks %v", o.Broken)
		}
		content := o.after.Ontology()
		content.Seen = o.Carry(seen)
		g, err := New(content)
		if err != nil {
			t.Fatal(err)
		}
		v, err := g.View("test", "")
		if err != nil {
			t.Fatal(err)
		}
		return g.Look(id, v).Seen
	}
	free := with(Files{"context/fifteen-minutes.md": "", "context/shelf.md": strings.Replace(shopFiles["context/stock.md"], "name: stock", "name: shelf", 1)})
	rewired := Plan(free, shopUnits, Ask{Proposals: proposals(t, "- {unlink: reserve-stock, to: stock, as: changes, why: w}\n"+
		"- {link: reserve-stock, to: shelf, as: changes, effect: free > reserved, why: w}")})
	if got := look(rewired, "reserve-stock/changes/shelf"); got != Planned {
		t.Errorf("the rewired link is %s, want it as new", got)
	}
	if got := rewired.Carry(seen); len(got) != 2 || got[0].About != "stock" || got[1].ID != "double" {
		t.Errorf("Carry() over the rewired link = %v", got)
	}
	renamed := planned(t, `- {rename: stock, to: shelf, why: w}`)
	if got := look(renamed, "reserve-stock/changes/shelf"); got != "confirmed" {
		t.Errorf("the link to a renamed file is %s, want what was seen kept", got)
	}
	if got := renamed.Carry(seen); len(got) != 3 || got[2].Near[0] != "reserve-stock/changes/shelf" || seen[2].Near[0] != link {
		t.Errorf("Carry() over a rename = %v", got)
	}
}

// Two links between the same files are known by what tells them apart.
func TestPlanTellsTwoLinksApart(t *testing.T) {
	t.Parallel()
	first := planned(t, `- {link: reserve-stock, to: stock, as: changes, effect: reserved > free, why: w}`)
	// The rule is about the link by the name it had alone.
	if !strings.Contains(first.Broken.Error(), `is about "reserve-stock/changes/stock", which doesn't exist`) {
		t.Fatalf("a second link breaks %v", first.Broken)
	}
	two := with(Files{"context/reserve-stock.md": first.Files[0].After, "context/fifteen-minutes.md": strings.Replace(
		shopFiles["context/fifteen-minutes.md"], "reserve-stock/changes/stock", `"reserve-stock/changes/stock: free > reserved"`, 1)})
	for _, tc := range []struct{ name, ask, broken, line string }{
		{name: "neither named", ask: `- {unlink: reserve-stock, to: stock, as: changes, why: w}`,
			broken: "the file has 2 such links: reserve-stock/changes/stock: free > reserved, reserve-stock/changes/stock: reserved > free"},
		{name: "neither named by set", ask: `- {set: reserve-stock/changes/stock, key: when, value: x, why: w}`, broken: "name one of"},
		{name: "one set", ask: `- {set: "reserve-stock/changes/stock: reserved > free", key: when, value: time is up, why: w}`,
			line: "+   - {to: stock, as: changes, effect: reserved > free, when: time is up}\n"},
		{name: "the same once more", ask: `- {link: reserve-stock, to: stock, as: changes, effect: reserved > free, why: w}`,
			broken: "the link is there already"},
		{name: "renamed", ask: `- {rename: stock, to: shelf, why: w}`, line: "+   - {to: shelf, as: changes, effect: reserved > free}\n"},
		{name: "one gone that a rule is about", ask: `- {unlink: reserve-stock, to: stock, as: changes, effect: free > reserved, why: w}`,
			broken: "is still named by fifteen-minutes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := Plan(two, shopUnits, Ask{Proposals: proposals(t, tc.ask)})
			if got := o.Broken.Error(); (tc.broken == "") != (got == "") || !strings.Contains(got, tc.broken) {
				t.Errorf("Plan() breaks %q, want %q", got, tc.broken)
			}
			if !strings.Contains(diffs(o)["reserve-stock"], tc.line) {
				t.Errorf("Plan() changes %v, want %q", diffs(o), tc.line)
			}
		})
	}
}

// Apply refuses when the same change would now leave other gaps than those
// that were planned.
func TestApplyRefusesOtherGaps(t *testing.T) {
	t.Parallel()
	ask := Ask{Proposals: proposals(t, `- {unlink: reserve-stock, to: no-overselling, as: serves, why: w}`)}
	first := Plan(shopFiles, shopUnits, ask)
	newer := with(Files{"context/count-stock.md": "---\nkind: Step\ncore: action\nname: count-stock\ntrigger: midnight\n" +
		"links:\n  - {to: no-overselling, as: serves}\n---\n"})
	if _, err := Apply(newer, shopUnits, ask, first); err == nil || !strings.Contains(err.Error(),
		"it opens other gaps: reserve-stock purpose; it was no-overselling served, reserve-stock purpose") {
		t.Errorf("Apply() = %v", err)
	}
}

// #808: a file that is wrong on main can be made right, one change or all of
// it, and taken away.
func TestApplyRepairsWhatWasWrong(t *testing.T) {
	t.Parallel()
	wrong := with(Files{"context/old.md": "---\nkind: Step\ncore: verb\nname: old\ntriger: noon\n---\n"})
	for name, ask := range map[string]string{
		"by its lines": `- {set: old, key: core, value: action, why: w}
- {set: old, key: triger, value: null, why: w}
- {set: old, key: trigger, value: noon, why: w}`,
		"by taking it away": `- {remove: old, why: w}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			do := Ask{Proposals: proposals(t, ask)}
			if len(Plan(wrong, shopUnits, Ask{}).Already) == 0 {
				t.Fatal("nothing was wrong before")
			}
			o, err := Apply(wrong, shopUnits, do, Plan(wrong, shopUnits, do))
			if err != nil {
				t.Fatalf("Apply() = %v", err)
			}
			after := maps.Clone(wrong)
			for _, f := range o.Files {
				if after[f.Path] = f.After; f.After == "" {
					delete(after, f.Path)
				}
			}
			if left := Plan(after, shopUnits, Ask{}).Already; len(left) > 0 {
				t.Errorf("still wrong: %v", left)
			}
		})
	}
}

// #808: a file written whole answers for all that is wrong in it, as the
// operator has it; a change of one line only for what it breaks.
func TestPlanKeepsNoOldMistakeInAFileWrittenWhole(t *testing.T) {
	t.Parallel()
	const old = "context/old.md"
	text := "---\nkind: Step\ncore: action\nname: old\ntriger: noon\n---\n"
	o := Plan(with(Files{old: text}), shopUnits, Ask{Files: Files{old: text + "More.\n"}})
	if !strings.Contains(o.Broken.Error(), `unknown key "triger"`) || len(o.Already) > 0 {
		t.Errorf("Plan() breaks %v and says %v was wrong already", o.Broken, o.Already)
	}
}
