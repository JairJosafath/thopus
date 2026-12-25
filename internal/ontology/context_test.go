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
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// mdShop is the shop as a Problem's context: no gap in it is open.
const mdShop = `== sold.md
---
kind: Goal
core: goal
name: sold
measure: loaves a day
---
== baker.md
---
{kind: Role, core: actor, name: baker, links: [{to: sold, as: wants}]}
---
== sell.md
---
kind: Step
core: action
name: sell
standing: stated
trigger: someone pays
scope: selling
links:
  - {to: till, as: performed by}
  - {to: sold, as: serves, standing: checked}
  - {to: loaf, as: changes, effect: baked > paid, when: the till is open}
  - {to: ideas, as: serves}
---
Hands over a loaf.
== loaf.md
---
kind: Thing
core: thing
name: loaf
states: [baked, paid]
links: [{to: till, as: kept by}]
---
== no-credit.md
---
kind: Rule
core: rule
name: no-credit
about: [sell, sell/changes/loaf]
because: [debts]
ok: paid in cash
---
No bread on credit.
== tomorrow.md
---
{kind: Example, core: example, name: tomorrow, about: [no-credit], no: pays tomorrow}
---
Someone says they will pay tomorrow.
== debts.md
---
{kind: Fact, core: fact, name: debts, quote: "1 in 9", source: the baker's book, date: 2026-12-01, where: this village}
---
One in nine never pays.
== ideas.md
---
kind: Notes
name: ideas
mood: hopeful
links: [{to: sell, as: changes}, {to: no-credit}, {to: till, as: is about}, {to: till, as: is about}]
units: [till]
---
Cakes?
`

func mdFiles(text string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, one := range strings.Split("\n"+text, "\n== ")[1:] {
		name, body, _ := strings.Cut(one, "\n")
		files[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return files
}

func context(t *testing.T, text string, units ...Unit) *Graph {
	t.Helper()
	g, err := Open(mdFiles(text), units...)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestOpenAContext(t *testing.T) {
	t.Parallel()
	g := context(t, mdShop, Unit{Name: "till", Uses: []string{"bank"}}, Unit{Name: "bank"})
	same(t, "gaps", keys(g.OpenGaps(View{})), []string{"till/uses/bank: messages", "bank: work"})
	for id, want := range map[string]string{
		"sell":              "sell [action, selling, stated]; kind: Step; text: Hands over a loaf.; trigger: someone pays",
		"sell/changes/loaf": "sell/changes/loaf sell changes loaf [stated]; only when: the till is open; effect: baked > paid",
		"sell/serves/sold":  "sell/serves/sold sell serves sold [checked]",
		"no-credit":         "no-credit rule about sell, sell changes loaf (sell/changes/loaf): No bread on credit.; kind: Rule; ok: paid in cash; because: debts",
		"ideas":             "ideas [note]; kind: Notes; units: till; text: Cakes?",
		"till/uses/bank":    "till/uses/bank till uses bank [assumed]",
		// A free note's word is its own, even one the engine knows.
		"ideas/changes/sell":       "ideas/changes/sell ideas changes sell [assumed]",
		"ideas/links to/no-credit": "ideas/links to/no-credit ideas links to No bread on credit. (no-credit) [assumed]",
		"till":                     "till [unit]",
	} {
		if got := g.Line(id); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	same(t, "scopes", g.Scopes(), []string{"selling"})
	if it, _ := g.Get("sell/serves/sold"); it.Place != (Place{"sell.md", 10}) {
		t.Errorf("the link is at %v", it.Place)
	}
	if n := len(g.Links("till")); n != 4 {
		t.Errorf("till has %d links, want 4: the note's double one counts once", n)
	}
}

func TestNotesProveAndCarryNothing(t *testing.T) {
	t.Parallel()
	g := context(t, mdShop, Unit{Name: "till"})
	same(t, "from the note", steps(g, "ideas", Breaks, 0), []string{})
	same(t, "to the note", steps(g, "sell", Breaks, 0), []string{"1 may break sold", "1 may break loaf when the till is open", "1 look at it again till", "2 may break till when the till is open"})
	// sell serves only a note now: that serves no goal.
	g = context(t, strings.Replace(mdShop, "  - {to: sold, as: serves, standing: checked}\n", "", 1), Unit{Name: "till"})
	same(t, "gaps", keys(g.OpenGaps(View{})), []string{"sell: purpose", "sold: served"})
	// Free notes alone, as every context today, ask for nothing.
	g = context(t, "== a.md\n---\n{kind: Idea, name: a}\n---\n", Unit{Name: "till"})
	same(t, "gaps of notes", keys(g.Gaps(View{})), []string{})
}

func TestAFactReachesWhatRestsOnIt(t *testing.T) {
	t.Parallel()
	g := context(t, mdShop, Unit{Name: "till"})
	same(t, "debts", steps(g, "debts", Breaks, 1), []string{"1 look at it again sell", "1 look at it again loaf when the till is open"})
	s, err := g.Slice("till", 4000)
	if err != nil || !strings.Contains(s.Text, "debts fact: One in nine never pays.") || !strings.Contains(s.Text, "tomorrow example about rule no-credit") {
		t.Errorf("the slice lacks what its rule rests on, or its example: %v\n%s", err, s.Text)
	}
	// A rule and a fact may name each other.
	round := strings.Replace(mdShop, "name: debts,", "name: debts, about: [no-credit],", 1)
	same(t, "in a circle", steps(context(t, round, Unit{Name: "till"}), "debts", Breaks, 1), steps(g, "debts", Breaks, 1))
}

// TestTwoLinksBetweenTheSame is what 5 of the 15 research files need: one
// action that changes one thing in two ways.
func TestTwoLinksBetweenTheSame(t *testing.T) {
	t.Parallel()
	const fire = "== fire.md\n---\nkind: Step\ncore: action\nname: fire\nlinks:\n" +
		"  - {to: pot, as: changes, effect: dry > bisque}\n  - {to: pot, as: changes, effect: glazed > finished}\n" +
		"---\n== pot.md\n---\n{kind: Thing, core: thing, name: pot}\n---\n"
	ids := func(text string) []string {
		ls := context(t, text).Links("pot")
		out := make([]string, 0, len(ls))
		for _, l := range ls {
			out = append(out, l.ID)
		}
		return out
	}
	same(t, "two", ids(fire), []string{"fire/changes/pot: dry > bisque", "fire/changes/pot: glazed > finished"})
	same(t, "one", ids(strings.Replace(fire, "  - {to: pot, as: changes, effect: glazed > finished}\n", "", 1)), []string{"fire/changes/pot"})
	_, err := Open(mdFiles(strings.Replace(fire, "dry > bisque", "glazed > finished", 1)))
	if err == nil || !strings.Contains(err.Error(), `"fire/changes/pot: glazed > finished" is already a link at fire.md:6`) {
		t.Errorf("the same link twice: %v", err)
	}
}

func TestUnitsNamed(t *testing.T) {
	t.Parallel()
	units, err := UnitsNamed(mdFiles(mdShop))
	if err != nil || len(units) != 1 || units[0].Name != "till" {
		t.Errorf("got %v, %v", units, err)
	}
}

func TestTextStaysAsWritten(t *testing.T) {
	t.Parallel()
	g := context(t, "== a.md\n---\r\n{kind: A, core: thing, name: a, scope: s, states: [on, off, 1.10], origin: given}\r\n---\r\nOne\r\ntwo\r\n")
	a, _ := g.Get("a")
	same(t, "texts", append([]string{a.Text(textField)}, a.List("states")...), []string{"One\ntwo", "on", "off", "1.10"})
}

func TestWrongFiles(t *testing.T) {
	t.Parallel()
	swap := func(old, new string) string {
		if !strings.Contains(mdShop, old) {
			t.Fatalf("the shop doesn't say %q", old)
		}
		return strings.Replace(mdShop, old, new, 1)
	}
	more := func(name, front string) string { return mdShop + "== " + name + ".md\n---\n" + front + "\n---\ntext\n" }
	for name, c := range map[string]struct {
		text string
		want []string // each in one line of the error
	}{
		"unknown key":              {swap("trigger: someone", "triger: someone"), []string{`sell.md:6: action "sell" has an unknown key "triger" (did you mean "trigger"?); a file with core action may have: kind, name, scope, standing, units, text, why, trigger, nature, origin`}},
		"key of another":           {swap("measure: loaves", "trigger: loaves"), []string{`sold.md:5: goal "sold" has an unknown key "trigger"`}},
		"key of a link":            {swap("effect: baked", "efect: baked"), []string{`sell.md:11: link "sell/changes/loaf" has an unknown key "efect" (did you mean "effect"?); a link "changes" may have: when, standing, effect`}},
		"unknown core":             {swap("core: goal", "core: goel"), []string{`sold.md:3: "goel" is no core (did you mean "goal"?); use one of: goal, actor, action, thing, rule, fact, question, example, or leave core out for a free note`}},
		"a unit as a file":         {swap("core: goal", "core: unit"), []string{`"unit" is no core`}},
		"unknown word":             {swap("as: serves, standing", "as: servs, standing"), []string{`sell.md:10: link "sell/servs/sold": "servs" is no word for a link (did you mean "serves"?); use one of: changes, reads, tells, leads to, serves, performed by`}},
		"wrong layers":             {swap("{to: till, as: kept by}", "{to: sold, as: serves}"), []string{`loaf.md:6: link "loaf/serves/sold": "serves" goes from action to goal, but "loaf" is a thing and "sold" a goal; a thing may start: relates, computed from, kept by`}},
		"wrong word to a note":     {swap("{to: till, as: kept by}", "{to: ideas, as: serves}"), []string{`link "loaf/serves/ideas": "serves" goes from action to goal`}},
		"link to nothing":          {swap("to: loaf, as", "to: loav, as"), []string{`sell.md:11: link "sell/changes/loav" goes to "loav", which doesn't exist (did you mean "loaf"?); "changes" goes to thing: loaf`}},
		"link to a rule":           {swap("to: loaf, as", "to: no-credit, as"), []string{`goes to "no-credit", a rule; "changes" goes to thing: loaf`}},
		"note to nothing":          {swap("{to: no-credit}", "{to: no-credt}"), []string{`ideas.md:1: link "ideas/links to/no-credt" goes to "no-credt", which is no file and no Unit (did you mean "no-credit"?)`}},
		"no such Unit":             {swap("units: [till]", "units: [tills]"), []string{`note "ideas": units names "tills", which is no Unit (did you mean "till"?); Units: till`}},
		"unknown about":            {swap("[sell, sell/changes", "[sel, sell/changes"), []string{`no-credit.md:5: rule "no-credit" is about "sel", which doesn't exist (did you mean "sell"?); it may be about files on a layer, Units and links`}},
		"about nothing":            {swap("about: [sell, sell/changes/loaf]\n", ""), []string{`rule "no-credit" needs an about`}},
		"because of a rule":        {swap("because: [debts]", "because: [tomorrow]"), []string{`no-credit.md:6: rule "no-credit": because names "tomorrow", which is no fact; there are: debts`}},
		"a rule with links":        {swap("ok: paid in cash", "links: [{to: sell, as: reads}]"), []string{`no-credit.md:7: a file with core rule starts no links; name what it is on in about`}},
		"a goal about":             {swap("measure: loaves", "about: loaves"), []string{`a file with core goal is about nothing else; it has links`}},
		"a rule that says nothing": {swap("No bread on credit.\n", ""), []string{`rule "no-credit" says nothing: write it below the front matter`}},
		"an example of nothing":    {swap(", no: pays tomorrow", ""), []string{`example "tomorrow" needs at least one of the keys ok, no`}},
		"scope of two words":       {swap("scope: selling", "scope: the shop"), []string{`sell.md:7: action "sell": scope "the shop" is not one word`}},
		"unknown value":            {swap("states: [baked", "origin: bought\nstates: [baked"), []string{`loaf.md:5: thing "loaf": origin is "bought"; use one of: made, computed, world, given, outside`}},
		"outside without why":      {swap("states: [baked", "origin: outside\nstates: [baked"), []string{`loaf.md:5: thing "loaf" has its origin outside, so it needs a why`}},
		"not a flag":               {swap("trigger: someone pays", "nature: maybe"), []string{`sell.md:6: action "sell": nature must be true or false`}},
		"empty":                    {swap("trigger: someone pays", "trigger: "), []string{`sell.md:6: the file: "trigger" is empty; fill it in or leave it out`}},
		"blank":                    {swap("trigger: someone pays", "trigger: ' '"), []string{`trigger must be a text, and not an empty one`}},
		"list for a text":          {swap("measure: loaves a day", "measure: [a, b]"), []string{`measure must be a text`}},
		"key twice":                {swap("scope: selling", "trigger: a bell"), []string{`sell.md:7: the file says "trigger" twice`}},
		"alias":                    {swap("ok: paid in cash", "ok: &a paid\nno: *a"), []string{`"no" points at another place in the file; write it out`}},
		"text in a key":            {swap("scope: selling", "text: x"), []string{`sell.md:7: the text goes below the front matter, not in a key`}},
		"no yaml":                  {swap("measure: loaves a day", "measure: ["), []string{`sold.md:1: yaml: line `}},
		"no front matter":          {mdShop + "== a.md\nhello\n", []string{`a.md:1: a context file starts with front matter`}},
		"never closed":             {mdShop + "== a.md\n---\nkind: A\n", []string{`a.md:1: the front matter has no closing --- line`}},
		"not a file of ours":       {mdShop + "== a.yaml\nkind: A\n", []string{`a.yaml:1: a context file is named <name>.md`}},
		"another name":             {swap("name: sold", "name: solt"), []string{`sold.md:4: the file needs its own name, "sold", as its name, and says "solt"`}},
		"kind of two words":        {swap("kind: Goal", "kind: My goal"), []string{`sold.md:2: the file needs a kind of one word, such as Concept, and says "My goal"`}},
		"named as a Unit":          {more("till", "{kind: A, name: till}"), []string{`till.md:1: "till" is already a unit`}},
		"links as a word":          {swap("links: [{to: till, as: kept by}]", "links: till"), []string{`loaf.md:6: links must be a list`}},
		"link without as":          {swap("{to: till, as: kept by}", "{to: till}"), []string{`loaf.md:6: a link needs a to and an as`}},
		"relates in no direction": {
			swap("{to: till, as: kept by}", "{to: loaf, as: relates}"),
			[]string{`link "loaf/relates/loaf" needs a key "verb"`, `link "loaf/relates/loaf" needs a key "affects": one of from, to`},
		},
		"computed from nothing": {
			more("price", "{kind: A, core: thing, name: price, origin: computed}"),
			[]string{`price.md:2: thing "price" is computed, so it needs a how`, `price.md:2: thing "price" is computed, so it needs a link "computed from"`},
		},
		"computed and kept": {
			more("price", "{kind: A, core: thing, name: price, origin: computed, how: x, links: [{to: loaf, as: computed from}, {to: till, as: kept by}]}"),
			[]string{`price.md:2: link "price/kept by/till": thing "price" is computed, so nothing changes or keeps it`},
		},
		"computed from, but made": {
			more("price", "{kind: A, core: thing, name: price, links: [{to: loaf, as: computed from}]}"),
			[]string{`link "price/computed from/loaf": only what has origin: computed may start "computed from", and "price" doesn't`},
		},
		"computed in a circle": {
			more("a", "{kind: A, core: thing, name: a, origin: computed, how: x, links: [{to: b, as: computed from}, {to: a, as: computed from}]}") +
				"== b.md\n---\n{kind: A, core: actor, name: b, origin: computed, how: x, links: [{to: a, as: computed from}]}\n---\n",
			[]string{`a.md:1: thing "a" is computed from itself through others: a > b > a`},
		},
		"unknown closes": {
			more("q", "{kind: Q, core: question, name: q, about: [sold], closes: [mesure]}"),
			[]string{`q.md:2: question "q" closes "mesure", which is no gap it can close in what it is about (did you mean "measure"?); use one of: served, measure, wanted`},
		},
		"a state without its name": {
			more("q", "{kind: Q, core: question, name: q, about: [loaf], closes: [state]}"),
			[]string{`question "q" closes "state", which is no gap`, "state paid"},
		},
		"a rule can't fill": {
			more("q", "{kind: Q, core: rule, name: q, about: [sold], closes: [measure]}"),
			[]string{`rule "q" closes "measure", which is no gap it can close in what it is about; use one of: none`},
		},
		"all at once": {
			strings.NewReplacer("triger", "trigger", "as: serves, standing", "as: servs, standing", "to: loaf, as", "to: loav, as").Replace(mdShop),
			[]string{`"servs" is no word`, `goes to "loav"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Open(mdFiles(c.text), Unit{Name: "till"})
			if errs := (Errors{}); !errors.As(err, &errs) {
				t.Fatalf("got %v, want Errors", err)
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("got:\n%v\nwant in it:\n%s", err, want)
				}
			}
		})
	}
}

func TestSelfMayFeedItself(t *testing.T) {
	t.Parallel()
	context(t, "== a.md\n---\n{kind: A, core: thing, name: a, origin: computed, how: x, links: [{to: a, as: computed from}]}\n---\n")
}

func TestWrongSightings(t *testing.T) {
	t.Parallel()
	for want, seen := range map[string][]Sighting{
		`what was seen of "l2": seen is "gone"; use one of: confirmed, missing, unexpected, unplanned`: {{About: "l2", Where: "live", At: "1", Seen: "gone"}},
		`"soon" is no moment; use a step (3) or a date`:                                                {{About: "l2", Where: "live", At: "soon", Seen: "missing"}},
		`use steps or dates, not both`:                                                                 {{About: "l2", Where: "live", At: "1", Seen: "missing"}, {About: "l2", Where: "live", At: "2026-12-25", Seen: "missing"}},
		`needs a where`:                                                                                {{About: "l2", At: "1", Seen: "missing"}},
		`needs an about`:                                                                               {{Where: "live", At: "1", Seen: "missing"}},
		`the unplanned "u" needs an id of its own, a say (what was seen) and a near`:                   {{ID: "u", Where: "live", At: "1", Seen: unplanned, Say: "x"}},
	} {
		if _, err := New(Ontology{Seen: seen}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v\nwant in it: %s", err, want)
		}
	}
}

// TestARuleAnswersTheUnplanned: what nobody planned stays listed until a rule
// forbids it, a question asks, or it is marked as from outside.
func TestARuleAnswersTheUnplanned(t *testing.T) {
	t.Parallel()
	const strange = "facts: [{where: live, at: 1, seen: unplanned, say: A dog eats a loaf, near: [loaf, sell]}]\n"
	state := func(text string) string {
		g := parse(t, text)
		v, err := g.View("live", "")
		if err != nil {
			t.Fatal(err)
		}
		all := g.Gaps(v)
		return g.GapText(all[len(all)-1])
	}
	same(t, "states", []string{state(shop + strange), state(shop + "  - {id: dogs, kind: rule, about: [sell], text: No dogs, ok: a, no: b, closes: [unplanned u1]}\n" + strange)},
		[]string{"reality: Loaf (loaf): A dog eats a loaf [unplanned u1]", "reality: Loaf (loaf): A dog eats a loaf [unplanned u1] ruled by dogs: No dogs"})
}

func TestBeyond(t *testing.T) {
	t.Parallel()
	g := openResearch(t, domainsDir, "custody-calendar")
	all := map[string]bool{}
	for _, s := range g.Trace("swap", Breaks, DefaultDepth) {
		all[s.ID] = true
	}
	if near, beyond := len(all), g.Beyond("swap", Breaks, DefaultDepth); beyond == 0 || near+beyond != 27 {
		t.Errorf("a changed swap reaches %d boxes and %d beyond; #802 found all 27 others", near, beyond)
	}
	if n := g.Beyond("swap", Breaks, 0); n != 0 {
		t.Errorf("%d beyond any distance", n)
	}
}

// TestWrongFilesDontStopTheRest: what is wrong is told, and everything else
// still answers, for a Problem whose context was already wrong.
func TestWrongFilesDontStopTheRest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		old, new string
		errs     []string // all of them: what follows from one isn't told again
		gaps     []string
	}{
		"nothing wrong": {"", "", nil, nil},
		"a wrong link is left out": {
			"as: serves, standing", "as: servs, standing", []string{`"servs" is no word for a link`}, []string{"sell: purpose", "sold: served"},
		},
		"a file with a wrong key is a note": {
			"measure: loaves", "mesure: loaves", []string{`unknown key "mesure"`}, []string{"sell: purpose"},
		},
		"so is one that can't be read": {
			"measure: loaves a day", "measure: [", []string{"sold.md:1: yaml"}, []string{"sell: purpose"},
		},
		"and one without front matter": {
			"---\nkind: Goal\n", "kind: Goal\n", []string{"sold.md:1: a context file starts with front matter"}, []string{"sell: purpose"},
		},
		"a fact that a rule rests on": {
			"quote: \"1 in 9\"", "qoute: \"1 in 9\"", []string{`unknown key "qoute"`}, nil,
		},
		"a fact that can't be read": {"name: debts, quote", "name: debts, name: x, quote", []string{`"name" twice`}, nil},
		"a link to nowhere":         {"{to: till, as: kept by}", "{as: kept by}", []string{"loaf.md:6: a link needs a to and an as"}, []string{"sell: effect"}},
		"a note names no Unit":      {"units: [till]", "units: [tills]", []string{`units names "tills"`}, nil},
		"a file that isn't ours":    {"== ideas.md", "== ideas.txt", []string{"ideas.txt:1: a context file is named", `goes to "ideas", which doesn't exist`}, nil},
		"a file named as a Unit":    {"== sold.md", "== till.md\n---\n{kind: A, name: till}\n---\n== sold.md", []string{`"till" is already a unit`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, errs, err := OpenPartly(mdFiles(strings.Replace(mdShop, c.old, c.new, 1)), Unit{Name: "till"})
			if err != nil {
				t.Fatal(err)
			}
			if len(errs) != len(c.errs) {
				t.Fatalf("got %d errors, want %d:\n%v", len(errs), len(c.errs), errs)
			}
			for _, want := range c.errs {
				if !strings.Contains(errs.Error(), want) {
					t.Errorf("got:\n%v\nwant in it:\n%s", errs, want)
				}
			}
			same(t, "gaps", keys(g.OpenGaps(View{})), c.gaps)
			if _, err := g.Slice("till", 4000); err != nil {
				t.Error(err)
			}
		})
	}
}
