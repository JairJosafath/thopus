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

package contextcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agent is the command as thopus-agent offers it.
var agent = CLI{Program: "thopus-agent"}

// bakery is a small context; older says less.
var bakery = map[string]string{
	"sold.md":  "---\n{kind: Goal, core: goal, name: sold}\n---\nSell bread.\n",
	"baker.md": "---\n{kind: Role, core: actor, name: baker, links: [{to: sold, as: wants}]}\n---\n",
	"sell-loaf.md": `---
kind: Step
core: action
name: sell-loaf
scope: shop
links:
  - {to: till, as: performed by}
  - {to: sold, as: serves}
  - {to: loaf, as: changes, when: the till is open}
---
`,
	"loaf.md": "---\n" +
		"{kind: Thing, core: thing, name: loaf,\n" +
		"links: [{to: till, as: kept by}, {to: crumb, as: relates, verb: leaves, affects: to}]}\n---\n",
	"crumb.md": "---\n" +
		"{kind: Thing, core: thing, name: crumb, origin: given,\n" +
		"links: [{to: bird, as: relates, verb: feeds, affects: to}]}\n---\n",
	"bird.md": "---\n" +
		"{kind: Thing, core: thing, name: bird, origin: outside, why: birds come and go,\n" +
		"links: [{to: cat, as: relates, verb: draws, affects: to}]}\n---\n",
	"cat.md": "---\n{kind: Thing, core: thing, name: cat, origin: given}\n---\n",
	"price.md": "---\n{kind: Question, core: question, name: price, about: [sold], closes: [measure]}\n" +
		"---\nWhat does it cost?\n",
}

func writeContext(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestContextAnswers(t *testing.T) {
	t.Parallel()
	shop := "-in " + writeContext(t, bakery) + " "
	one := map[string]string{"baker.md": "---\n{kind: Role, core: actor, name: baker}\n---\n"}
	mistyped := map[string]string{"baker.md": "---\n{kind: Role, core: acter, name: baker}\n---\n"}
	wrong := "-in " + writeContext(t, mistyped) + " "
	alone, older := "-in "+writeContext(t, one)+" ", writeContext(t, one)

	crowd := "-units web -in " + writeContext(t, map[string]string{
		"crowd.md": "---\n{kind: Q, core: question, name: crowd, about: [web], tells: people, answer: 50000}\n" +
			"---\nHow many at once?\n",
	}) + " "

	seen := filepath.Join(writeContext(t, map[string]string{
		"till.yaml": "- {about: sell-loaf/performed by/till, seen: confirmed, where: ci/till, " +
			"at: '2026-06-01T10:00:00Z', commit: 5f0c2a9b}\n" +
			"- {about: sell-loaf/changes/loaf, seen: confirmed, where: ci/till, " +
			"at: '2026-06-01T10:00:00Z', commit: 5f0c2a9b}\n" +
			"- {about: sell-loaf/changes/loaf, seen: missing, where: ci/till, " +
			"at: '2026-06-02T10:00:00Z', commit: e07b3a1c}\n",
	}), "") + " "

	for name, c := range map[string]struct {
		args string
		code int
		want string
	}{
		"route":                      {crowd + "route -aws service", 0, "aws: 50000 people at once"},
		"route in a larger cluster":  {crowd + "route -aws -people 100000 service", 0, "kubernetes: one cluster is enough"},
		"route in a cluster of none": {crowd + "route -people 0 service", 2, "-people is 1 or more"},
		"help":                       {"", 0, "thopus-agent context asks a Problem's context a question."},
		"help by flag":               {"-h", 0, "thopus-agent context asks"},
		"a sound one":                {shop + "check", 0, "Nothing is wrong with its form."},
		"a wrong one": {
			wrong + "check", 1,
			`baker.md:2: "acter" is no core (did you mean "actor"?); use one of: goal, actor`,
		},
		"no folder": {"-in /none about", 2, "no such file"},
		"about": {
			shop + "about", 0,
			"8 boxes, 8 links, 1 rules, facts, questions and examples\nscopes: shop\nversion ",
		},
		"words": {"words", 0, "gaps: served, measure, wanted"},
		"words say the way of a change": {
			"words", 0, "A performed by B: when B changes, A may break; when A changes, look at B again.",
		},
		"list a core":     {shop + "list -kind unit", 0, "till [unit]\n"},
		"find":            {shop + "find sell bread", 0, "sold [goal, assumed]"},
		"find nothing":    {shop + "find zeppelin", 0, "Nothing matches."},
		"list what isn't": {shop + "list -kind gaol", 2, `"gaol" is no kind`},
		"get a link": {
			shop + "get sell-loaf/changes/loaf", 0,
			"sell-loaf changes loaf [assumed]; only when: the till is open",
		},
		"get by part":    {shop + "get sell", 0, "sell-loaf/performed by/till"},
		"get what isn't": {shop + "get lofa", 2, `nothing is called "lofa"`},
		"breaks": {
			shop + "breaks -depth 1 loaf", 0,
			"1 may break: till, as loaf kept by till (loaf/kept by/till)\n",
		},
		"breaks stops": {
			shop + "breaks sell-loaf", 0,
			"3 may break: bird, as crumb feeds bird (crumb/relates/bird)" +
				"; this way only when \"the till is open\"\n1 more beyond 3 links: -depth 0 shows all\n",
		},
		"a flag after a name":     {shop + "breaks sell-loaf -depth 0", 0, "4 may break: cat"},
		"breaks nothing":          {alone + "breaks baker", 0, "Nothing: no link carries it on from baker."},
		"rests":                   {shop + "rests loaf", 0, "1 rests on: sell-loaf, as "},
		"slice":                   {shop + "slice till", 0, "What till needs, from version "},
		"slice of no size":        {shop + "slice till -budget 0", 2, "a budget of 0 holds nothing"},
		"gaps":                    {shop + "gaps", 0, "gap: sell-loaf: Nothing starts this [trigger]\n"},
		"gaps say what they hide": {shop + "gaps", 0, "more asked or from outside: gaps -all\n"},
		"gaps closed":             {shop + "gaps -all", 0, "[measure] asked by price: What does it cost?\n"},
		"seen by nobody (#819)":   {shop + "seen", 0, "never seen"},
		"seen (#819)":             {shop + "seen -from " + seen, 0, "ci/till"},
		"fails now (#819)":        {shop + "seen -from " + seen, 0, "fails now"},
		"seen what (#819)":        {shop + "seen loaf", 2, `seen takes no "loaf"`},
		"compare":                 {shop + "compare " + older, 0, "added link baker/wants/sold baker wants sold\n"},
		"compare with itself":     {alone + "compare " + older, 0, "No difference."},
		"units are known": {
			shop + "-units bank check", 1,
			`goes to "till", which doesn't exist; "performed by" goes to unit: bank`,
		},
		"units without work": {
			shop + "-units till,bank gaps", 0,
			"gap: bank: This part performs nothing [work]",
		},
		"an unknown command":   {"slyce x", 2, `"slyce" is no command; use one of: about, breaks, check, choices, compare`},
		"an unknown flag":      {shop + "breaks -deep loaf", 2, "flag provided but not defined: -deep"},
		"get what":             {shop + "get", 2, "get what?"},
		"more than a question": {shop + "check it", 2, `check takes no "it"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out, errOut strings.Builder
			code := agent.Main(strings.Fields(c.args), &out, &errOut)
			got := out.String()
			if c.code != 0 {
				if got != "" {
					t.Errorf("a failed question printed %q as an answer", got)
				}
				got = errOut.String()
			}
			if code != c.code || !strings.Contains(got, c.want) {
				t.Errorf("context %s = %d:\n%s\nwant %d with:\n%s", c.args, code, got, c.code, c.want)
			}
		})
	}
}

func TestAWrongFileDoesntStopTheRest(t *testing.T) {
	t.Parallel()
	dir := writeContext(t, map[string]string{
		"baker.md": "---\n{kind: Role, core: acter, name: baker}\n---\n",
		"sold.md":  bakery["sold.md"],
	})
	var out, errOut strings.Builder
	code := agent.Main([]string{"-in", dir, "gaps"}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), "sold: Nobody wants this goal") ||
		!strings.Contains(errOut.String(), "1 things are wrong in "+dir) {
		t.Errorf("got %d:\n%s\n%s", code, &out, &errOut)
	}
}

// #808: an agent sees what its changes do before it hands them in.
func TestContextPlan(t *testing.T) {
	t.Parallel()
	shop := writeContext(t, bakery)
	round := writeContext(t, map[string]string{
		"good.yaml": "- {set: sell-loaf, key: trigger, value: a customer asks, why: prompt 2}\n",
		"bad.yaml":  "- {remove: loaf, why: we stop baking}\n",
		"odd.yaml":  "- {delete: loaf}\n",
	})
	fresh := writeContext(t, map[string]string{
		"tidy.md": "---\n{kind: Step, core: action, name: tidy, links: [{to: broom, as: performed by}]}\n---\n",
	})
	for name, c := range map[string]struct {
		args string
		code int
		want string
	}{
		"a change": {
			"-changes " + round + "/good.yaml", 0,
			"context/sell-loaf.md, changed\n  + trigger: a customer asks\n",
		},
		"it closes a gap": {
			"-changes " + round + "/good.yaml", 0,
			"Closed gaps:\n  gap: sell-loaf: Nothing starts this",
		},
		"a new file": {"-files " + fresh, 0, "context/tidy.md, new\n"},
		"a removal in use": {
			"-changes " + round + "/bad.yaml", 1,
			"loaf is still named by sell-loaf ({to: loaf, as: changes})",
		},
		"a change of no kind": {"-changes " + round + "/odd.yaml", 1, "odd.yaml:1: a change says one of: set, link"},
		"nothing to plan": {
			"-changes " + round + "/none.yaml -files " + round + "/none", 2,
			"there is nothing to plan",
		},
		"something else beside": {"loaf", 2, `plan takes no "loaf"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out, errOut strings.Builder
			code := agent.Main(strings.Fields("-in "+shop+" plan "+c.args), &out, &errOut)
			if code != c.code || !strings.Contains(out.String()+errOut.String(), c.want) {
				t.Errorf("plan %s exits %d with %s%s, want %d with %q", c.args, code, out.String(), errOut.String(), c.code, c.want)
			}
		})
	}
	text, err := os.ReadFile(filepath.Join(shop, "sell-loaf.md"))
	if err != nil || string(text) != bakery["sell-loaf.md"] {
		t.Errorf("plan wrote to the context: %q, %v", text, err)
	}
}
