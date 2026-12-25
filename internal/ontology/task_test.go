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
	"maps"
	"slices"
	"strings"
	"testing"
)

// orders is a shop in two parts: web asks, api takes and keeps.
func orders() Files {
	files := Files{}
	add := func(name, front, text string) {
		files["context/"+name+".md"] = "---\nkind: X\nname: " + name + "\n" + front + "---\n" + text + "\n"
	}
	add("trust", "core: goal\nmeasure: no complaints\n", "People trust the shop.")
	add("choose", "core: action\ntrigger: a visit\nlinks:\n  - {to: web, as: performed by}\n  - {to: take-order, as: leads to}\n", "Picks a product.")
	add("take-order", "core: action\nlinks:\n  - {to: api, as: performed by}\n  - {to: order, as: changes, effect: placed}\n  - {to: trust, as: serves}\n", "Keeps the order.")
	add("list-orders", "core: action\ntrigger: the owner looks\nlinks:\n  - {to: api, as: performed by}\n  - {to: order, as: reads}\n  - {to: trust, as: serves}\n", "Shows them.")
	add("order", "core: thing\nstates: [placed]\nlinks:\n  - {to: api, as: kept by}\n", "One order.")
	add("paid-first", "core: rule\nabout: [take-order]\nbecause: [the-law]\nok: Paid, then kept.\nno: Kept unpaid.\n", "An order is kept only once\nit is paid.")
	add("late-pay", "core: example\nabout: [paid-first]\nno: Paid a day later.\n", "The bank is slow.")
	add("the-law", "core: fact\nquote: q\nsource: s\ndate: 2026-12-01\n", "The law says so.")
	add("web-only", "core: rule\nabout: [take-order]\nunits: [web]\nok: a\nno: b\n", "The button is green.")
	add("runs-on", "core: rule\nabout: [api]\nok: a\nno: b\n", "The api runs in the cluster.")
	add("no-one-builds", "core: rule\nabout: [trust]\nok: a\nno: b\n", "Nobody is told off.")
	add("how-long", "core: question\nabout: [order]\nassume: a year\n", "How long do we keep an order?")
	add("refund", "core: question\nabout: [take-order]\nanswer: within two weeks\n", "When does money go back?")
	add("looked-up", "core: question\nask: world\nabout: [take-order]\nanswer: 21 percent\n", "What is the tax?")
	return files
}

var shopParts = []Unit{{Name: "web", Uses: []string{"api"}}, {Name: "api"}}

func opened(t *testing.T, files Files) *Graph {
	t.Helper()
	g, errs := OpenFiles(files, shopParts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return g
}

func TestCut813(t *testing.T) {
	t.Parallel()
	g := opened(t, orders())
	for _, c := range []struct {
		name   string
		task   Task
		rules  []string
		asked  []string
		unsaid []string
	}{
		{"an action with its rule, and both parts' talk unsaid", Task{Unit: "api", About: []string{"take-order"}},
			[]string{"paid-first: An order is kept only once it is paid. ok [Paid, then kept.] no [Kept unpaid. Paid a day later.]"},
			[]string{"refund: , within two weeks"}, []string{"web"}},
		{"its data brings its question", Task{Unit: "api", About: []string{"order"}}, nil, []string{"how-long: a year, "}, nil},
		{"another part's rule only there", Task{Unit: "web", About: []string{"take-order"}},
			[]string{"paid-first: An order is kept only once it is paid. ok [Paid, then kept.] no [Kept unpaid. Paid a day later.]",
				"web-only: The button is green. ok [a] no [b]"}, []string{"refund: , within two weeks"}, []string{"api"}},
		{"the part itself", Task{Unit: "api", About: []string{"api"}},
			[]string{"runs-on: The api runs in the cluster. ok [a] no [b]"}, nil, nil},
		{"a rule by name", Task{Unit: "web", About: []string{"runs-on"}},
			[]string{"runs-on: The api runs in the cluster. ok [a] no [b]"}, nil, nil},
	} {
		cut, err := g.Cut(c.task)
		if err != nil {
			t.Fatal(c.name, err)
		}
		var rules, asked []string
		for _, r := range cut.Rules {
			rules = append(rules, fmt.Sprintf("%s: %s ok %s no %s", r.ID, r.Text, r.OK, r.No))
		}
		for _, q := range cut.Asked {
			asked = append(asked, fmt.Sprintf("%s: %s, %s", q.ID, q.Assume, q.Answer))
		}
		same(t, c.name+": rules", rules, c.rules)
		same(t, c.name+": asked", asked, c.asked)
		same(t, c.name+": unsaid", cut.Unsaid, c.unsaid)
	}
	for _, c := range []struct {
		task Task
		says string
	}{
		{Task{Unit: "shop", About: []string{"order"}}, `"shop" is no Unit`},
		{Task{Unit: "api"}, "about something"},
		{Task{Unit: "api", About: []string{"take-ordr"}}, `did you mean "take-order"`},
		{Task{Unit: "api", About: []string{"the-law"}}, "is a fact"},
	} {
		if _, err := g.Cut(c.task); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%v: %v, want %q", c.task, err, c.says)
		}
	}
}

// What two parts send each other is a rule on the link between them, and both
// are told of it (#805: two tasks could each guess it).
func TestCutTellsBothPartsWhatGoesBetween813(t *testing.T) {
	t.Parallel()
	files := orders()
	files["context/order-message.md"] = "---\nkind: Message\ncore: rule\nname: order-message\nabout: [web/uses/api]\n" +
		"ok: '{\"product\": 3}'\nno: product=3\n---\nThe order is JSON.\n"
	g := opened(t, files)
	for _, task := range []Task{{Unit: "web", About: []string{"choose"}}, {Unit: "api", About: []string{"take-order"}}} {
		cut, err := g.Cut(task)
		if err != nil {
			t.Fatal(err)
		}
		if len(cut.Unsaid) > 0 || !slices.ContainsFunc(cut.Rules, func(r Rule) bool { return r.ID == "order-message" }) {
			t.Errorf("%s isn't told of the message: %+v", task.Unit, cut)
		}
	}
	// Work that stays within the part isn't.
	if cut, _ := g.Cut(Task{Unit: "api", About: []string{"list-orders"}}); len(cut.Rules) > 0 {
		t.Errorf("list-orders is told of %v", cut.Rules)
	}
}

func tasksText(tasks []Task) []string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = fmt.Sprint(i, " ", t.Unit, " ", t.About, " after ", t.After)
	}
	return out
}

func TestTasks813(t *testing.T) {
	t.Parallel()
	g := opened(t, orders())
	tasks := g.Tasks()
	same(t, "tasks", tasksText(tasks), []string{
		"0 web [choose] after []",
		"1 api [take-order order] after [0]",
		"2 api [list-orders api] after [1]",
	})
	// web-only is web's rule on what the api does: whoever plans says in which task it goes.
	same(t, "what no task is about", g.Uncut(tasks), []string{"no-one-builds", "web-only"})
	same(t, "what one task leaves", g.Uncut(tasks[1:2]), []string{"choose", "list-orders", "no-one-builds", "runs-on", "web-only"})
	// #820: a small idea has only free notes, and nothing is cut from those.
	if got := opened(t, Files{"context/a.md": "---\nkind: Note\nname: a\nlinks: []\nunits: [web]\n---\nText.\n"}).Tasks(); len(got) > 0 {
		t.Errorf("a note makes %v", got)
	}
}

// Two actions that each need the other still come out, each once.
func TestTasksInACircle813(t *testing.T) {
	t.Parallel()
	files := orders()
	files["context/list-orders.md"] = strings.Replace(files["context/list-orders.md"], "links:\n",
		"links:\n  - {to: choose, as: leads to}\n", 1)
	files["context/take-order.md"] = strings.Replace(files["context/take-order.md"], "links:\n",
		"links:\n  - {to: list-orders, as: leads to}\n", 1)
	tasks := opened(t, files).Tasks()
	if len(tasks) != 3 {
		t.Fatalf("got %v", tasksText(tasks))
	}
	for i, task := range tasks {
		for _, a := range task.After {
			if a >= i {
				t.Errorf("task %d comes after %d", i, a)
			}
		}
	}
}

// Every example of the research is cut without leaving an action out.
func TestTasksOfTheExamples813(t *testing.T) {
	t.Parallel()
	for _, name := range exampleNames(t) {
		g := example(t, name)
		tasks := g.Tasks()
		for _, id := range g.Uncut(tasks) {
			if it, _ := g.Get(id); it.Class == Box {
				t.Errorf("%s: no task is about %s", name, id)
			}
		}
		for _, task := range tasks {
			if _, err := g.Cut(task); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestTouched813(t *testing.T) {
	t.Parallel()
	tasks := []Task{
		{Unit: "api", About: []string{"take-order"}},
		{Unit: "api", About: []string{"list-orders"}},
		{Unit: "web", About: []string{"choose"}},
	}
	edit := func(file, from, to string) func(Files) {
		return func(f Files) {
			p := "context/" + file + ".md"
			if !strings.Contains(f[p], from) {
				t.Fatalf("%s has no %q", p, from)
			}
			f[p] = strings.Replace(f[p], from, to, 1)
		}
	}
	for _, c := range []struct {
		name   string
		change func(Files)
		want   []string
	}{
		{"nothing", func(Files) {}, nil},
		{"a rule", edit("paid-first", "Paid, then kept.", "Paid within a day."),
			[]string{`0: rule paid-first: ok was "Paid, then kept.", now "Paid within a day."`}},
		{"a fact the rule rests on", edit("the-law", "The law says so.", "The law says no."),
			[]string{`0: fact the-law: text was "The law says so.", now "The law says no."`}},
		{"the data it changes and the other reads", edit("order", "[placed]", "[placed, sent]"),
			[]string{`0: thing order: states was "placed", now "placed, sent"`, `1: thing order: states was "placed", now "placed, sent"`}},
		{"a rule that is gone", func(f Files) { delete(f, "context/late-pay.md") }, []string{"0: gone: example late-pay"}},
		{"a new rule", func(f Files) {
			f["context/new.md"] = "---\nkind: X\ncore: rule\nname: new\nabout: [choose]\nok: a\nno: b\n---\nOne at a time.\n"
		}, []string{"2: new rule new: One at a time."}},
		{"a rule that now is for another part too", edit("web-only", "units: [web]", "units: [web, api]"),
			[]string{`0: rule web-only: units was "web", now "web, api"`}},
		{"the action before it", edit("choose", "Picks a product.", "Picks two."),
			[]string{`0: action choose: text was "Picks a product.", now "Picks two."`, `2: action choose: text was "Picks a product.", now "Picks two."`}},
		{"how sure we are", edit("paid-first", "core: rule", "standing: stated\ncore: rule"), nil},
		{"what no task rests on", edit("no-one-builds", "told off", "blamed"), nil},
	} {
		files := orders()
		c.change(files)
		touched, now := opened(t, files).Touched(opened(t, orders()), tasks)
		var got []string
		for _, one := range touched {
			for _, s := range one.Says {
				got = append(got, fmt.Sprintf("%d: %s", one.At, s))
			}
		}
		same(t, c.name, got, c.want)
		same(t, c.name+": names", tasksText(now), tasksText(tasks))
	}
}

// A rename alone touches nothing, and the task goes by the new name from then on.
func TestTouchedFollowsARename813(t *testing.T) {
	t.Parallel()
	first := orders()
	p, err := ParseProposals("x", "- {rename: take-order, to: place-order, why: w}\n- {rename: the-law, to: civil-code, why: w}\n")
	if err != nil {
		t.Fatal(err)
	}
	second, errs := Rewrite(first, Ask{Proposals: p})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	tasks := []Task{{Unit: "api", About: []string{"take-order", "take-order/changes/order"}}}
	touched, now := opened(t, second).Touched(opened(t, first), tasks)
	if len(touched) > 0 {
		t.Errorf("a rename touches: %v", touched)
	}
	same(t, "about", now[0].About, []string{"place-order", "place-order/changes/order"})
	third := maps.Clone(second)
	delete(third, "context/paid-first.md")
	delete(third, "context/late-pay.md")
	if touched, _ = opened(t, third).Touched(opened(t, second), now); len(touched) != 1 {
		t.Errorf("a later change is missed: %v", touched)
	}
	// The action itself gone.
	for _, gone := range []string{"place-order", "refund", "looked-up", "web-only"} {
		delete(third, "context/"+gone+".md")
	}
	third["context/choose.md"] = strings.Replace(third["context/choose.md"], "  - {to: place-order, as: leads to}\n", "", 1)
	touched, _ = opened(t, third).Touched(opened(t, second), now)
	if len(touched) != 1 || !slices.Contains(touched[0].Says, "gone: action place-order") {
		t.Errorf("an action that is gone: %v", touched)
	}
}

// A choice reaches the builder of its Unit with what it picked, and touches the
// work only when that or what it assumes changes (#812, #813).
func TestCutHoldsAChoice813(t *testing.T) {
	t.Parallel()
	at := func(picks, over, rests, assume string) *Graph {
		return opened(t, Files{
			"context/route.md": "---\nkind: Choice\ncore: rule\nname: route\ndecides: [route api]\npicks: " + picks +
				"\nover: [\"" + over + "\"]\nbecause: [apart]\nassumes: [people]\nunits: [api]\n---\nIt runs beside the page.\n",
			"context/apart.md": "---\nkind: Choice\ncore: rule\nname: apart\ndecides: [unit api]\npicks: a part\n" +
				"over: [\"web: no\"]\nsaid: two parts\nunits: [api]\n---\n" + rests + "\n",
			"context/people.md": "---\nkind: Question\ncore: question\nname: people\nabout: [api]\nassume: " + assume +
				"\n---\nHow many people at once?\n",
		})
	}
	old := at("kubernetes", "aws: no account", "Apart.", "100")
	cut, err := old.Cut(Task{Unit: "api", About: []string{"api"}})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(cut.Rules, func(r Rule) bool { return r.ID == "route" })
	if i < 0 || cut.Rules[i].Picks != "kubernetes" || !slices.Equal(cut.Rules[i].Over, []string{"aws: no account"}) {
		t.Fatalf("rules %+v", cut.Rules)
	}
	if len(cut.Asked) != 1 || cut.Asked[0].Assume != "100" {
		t.Errorf("asked %+v", cut.Asked)
	}
	// An issue about the choice alone, so that the Unit's other choices are apart from it.
	task := []Task{{Unit: "api", About: []string{"route"}}}
	for name, c := range map[string]struct {
		now     *Graph
		touched bool
	}{
		"another pick":        {at("aws", "aws: no account", "Apart.", "100"), true},
		"another assumption":  {at("kubernetes", "aws: no account", "Apart.", "900"), true},
		"another alternative": {at("kubernetes", "device: no screen", "Apart.", "100"), false},
		"a choice under it":   {at("kubernetes", "aws: no account", "Still apart.", "100"), false},
	} {
		if touches, _ := c.now.Touched(old, task); (len(touches) > 0) != c.touched {
			t.Errorf("%s: %+v", name, touches)
		}
	}
}
