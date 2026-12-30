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
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// A Choice is a rule that says how something is built: what it decides, what
// it picks and over what, and what it rests on (#812).
type Choice struct {
	ID, Text string
	Decides  []Decided
	Picks    string
	// Over is what it was chosen over, each with why not.
	Over []string
	// Because are the files it follows from, Assumes the questions it goes on
	// an assumption for, and Said the person's own words.
	Because, Assumes []string
	Said             string
	// Needs is money or account when it costs the one or asks for the other.
	Needs string
	// OnAssumption are the open questions it rests on, also through the choices
	// and rules under it.
	OnAssumption []string
	// Looked is what somebody found who weighed it again, and Again what a
	// person changed under it since.
	Looked string
	Again  []string
	Place  Place
}

// Decided is one thing a choice decides, such as the route of Unit web.
type Decided struct{ What, Unit string }

func (d Decided) String() string { return d.What + " " + d.Unit }

func decidedBy(it *Item) []Decided {
	all := it.List(decidesField)
	out := make([]Decided, 0, len(all))
	for _, one := range all {
		what, unit, _ := strings.Cut(oneLine(one), " ")
		out = append(out, Decided{what, unit})
	}
	return out
}

// Choices are the choices, in file order.
func (g *Graph) Choices() []Choice {
	var out []Choice
	for i := range g.o.Items {
		it := &g.o.Items[i]
		if !choosing(it) {
			continue
		}
		c := Choice{ID: it.ID, Text: it.Text(textField), Decides: decidedBy(it), Picks: it.Text(picksField),
			Over: it.List(overField), Because: it.List(becauseField), Assumes: it.List(assumesField),
			Said: it.Text(saidField), Needs: it.Text(needsField), Looked: it.Text(lookedField), Again: it.List(againField), Place: it.Place}
		for _, id := range g.under(it.ID) {
			if q := g.byID[id]; q != nil && q.Kind == question && blank(q.Text(answerField)) {
				c.OnAssumption = append(c.OnAssumption, id)
			}
		}
		out = append(out, c)
	}
	return out
}

// Chosen is the choice that decides something, such as the route of Unit web.
func (g *Graph) Chosen(what, unit string) (Choice, bool) {
	for _, c := range g.Choices() {
		if slices.Contains(c.Decides, Decided{what, unit}) {
			return c, true
		}
	}
	return Choice{}, false
}

// Says is what a thing says to a choice that rests on it: what a choice picks,
// what a question's answer is or what is assumed, and the text of any other.
// A choice has to be weighed again only when that changes.
func (g *Graph) Says(id string) string {
	it := g.byID[id]
	switch {
	case it == nil:
		return ""
	case choosing(it):
		return oneLine(it.Text(picksField))
	case it.Class == Pin && it.Kind == question:
		return oneLine(cmp.Or(it.Text(answerField), it.Text(assumeField)))
	}
	return oneLine(it.Text(textField))
}

// takes reports whether a pick says what is done with software that exists,
// and which software that is.
func takes(picks string) bool {
	picks = oneLine(picks)
	for _, how := range []string{TakesUsed, TakesBase} {
		if name, ok := strings.CutPrefix(picks, how+" "); ok && strings.Trim(name, " .:,;-") != "" {
			return true
		}
	}
	rest, ok := strings.CutPrefix(picks, TakesNone)
	return ok && (rest == "" || strings.ContainsRune(" .:,;", rune(rest[0])))
}

// Modelled counts the goals, actors, actions and things: how much somebody
// wrote of what it is about, next to rules, choices, questions and notes.
func (g *Graph) Modelled() int {
	n := 0
	for i := range g.o.Items {
		if slices.Contains([]string{goal, actor, action, thing}, g.o.Items[i].Kind) {
			n++
		}
	}
	return n
}

func choosing(it *Item) bool { return it.Class == Pin && it.Kind == rule && it.is(isChoice) }

// restsOn is what a pin says it rests on itself.
func restsOn(it *Item) []string {
	if it.Kind != rule {
		return nil
	}
	return slices.Concat(it.List(becauseField), it.List(assumesField))
}

// under is all that a pin rests on, nearest first, without itself.
func (g *Graph) under(id string) []string {
	var out []string
	next := []string{id}
	for i := 0; i < len(next); i++ {
		it := g.byID[next[i]]
		if it == nil {
			continue
		}
		for _, to := range restsOn(it) {
			if !slices.Contains(next, to) {
				next, out = append(next, to), append(out, to)
			}
		}
	}
	return out
}

// Under is all that a rule or choice rests on, also through others, nearest first.
func (g *Graph) Under(id string) []string { return g.under(id) }

// RestOn are the choices that rest on any of these, in file order, also
// through other rules and choices: what may have to be chosen again when they
// change. Nothing else has to be.
func (g *Graph) RestOn(ids ...string) []string {
	var out []string
	for i := range g.o.Items {
		it := &g.o.Items[i]
		if choosing(it) && slices.ContainsFunc(g.under(it.ID), func(id string) bool { return slices.Contains(ids, id) }) {
			out = append(out, it.ID)
		}
	}
	return out
}

// Told is what is known of one thing a route rests on.
type Told struct {
	// By is the question that tells it, and Value its answer, or what is assumed.
	By, Value string
	Assumed   bool
}

// Told is what the questions tell of the things a route rests on (RouteFacts).
// One with an answer goes before one that only assumes.
func (g *Graph) Told() map[string]Told {
	out := map[string]Told{}
	for _, it := range g.o.Items {
		key := it.Text(tellsField)
		if it.Class != Pin || it.Kind != question || key == "" {
			continue
		}
		one := Told{By: it.ID, Value: oneLine(it.Text(answerField))}
		if one.Value == "" {
			one.Value, one.Assumed = oneLine(it.Text(assumeField)), true
		}
		if had, ok := out[key]; one.Value != "" && (!ok || had.Assumed && !one.Assumed) {
			out[key] = one
		}
	}
	return out
}

// checkChoices finds what is wrong with the choices: one that decides nothing
// there is, rests on nothing or on itself, or two that decide the same.
func checkChoices(errs *Errors, all []Item, bad map[int]bool, byID map[string]*Item) {
	taken := map[Decided]string{}
	next := func(id string) []string {
		if it := byID[id]; it != nil {
			return restsOn(it)
		}
		return nil
	}
	for i := range all {
		it := &all[i]
		if it.Class != Pin || it.Kind != rule {
			continue
		}
		fail := func(field, format string, args ...any) {
			errs.add(it.at(field), "%s "+format, append([]any{it.label()}, args...)...)
			bad[i] = true
		}
		if !it.is(isChoice) {
			for _, field := range []string{picksField, overField, assumesField, saidField, needsField, againField} {
				if it.Text(field) != "" {
					fail(field, "says %s, which only a choice does: a rule with decides, such as decides: [route web]", field)
				}
			}
			continue
		}
		units := unitNames(byID)
		for _, d := range decidedBy(it) {
			switch {
			case !slices.Contains(Decidable, d.What):
				fail(decidesField, "decides %q%s; it takes one of %s, and the name of a Unit", d, didYouMean(d.What, Decidable), strings.Join(Decidable, ", "))
				continue
			case !slices.Contains(units, d.Unit):
				fail(decidesField, "decides %q, and %q is no Unit%s; Units: %s", d, d.Unit, didYouMean(d.Unit, units), some(units))
				continue
			case taken[d] != "":
				fail(decidesField, "decides %q, which %s decides already: one choice for each", d, taken[d])
				continue
			case !slices.Contains(it.List(unitsField), d.Unit):
				fail(decidesField, "decides %q, so units has to name %s: its builders have to know", d, d.Unit)
			}
			taken[d] = it.ID
			if picks := it.Text(picksField); d.What == DecidesRoute && picks != "" && !slices.Contains(Routes, picks) {
				fail(picksField, "decides a route, and picks %q%s; use one of: %s", picks, didYouMean(picks, Routes), strings.Join(Routes, ", "))
			} else if d.What == DecidesSoftware && picks != "" && !takes(picks) {
				fail(picksField, "decides whether software that exists is used, and picks %q; start with one of: %s <its name>, %s <its name>, %s",
					picks, TakesUsed, TakesBase, TakesNone)
			}
		}
		if len(restsOn(it)) == 0 && it.Text(saidField) == "" {
			fail(decidesField, "rests on nothing: name the files it follows from in because, the open questions it goes on "+
				"in assumes, or quote the person in said")
		}
		for _, id := range it.List(becauseField) {
			if q := byID[id]; q != nil && q.Class == Pin && q.Kind == question && blank(q.Text(answerField)) {
				fail(becauseField, "has %s in because, and nobody has answered it: name it in assumes", id)
			}
		}
		if s := it.Text(standing.Name); len(it.List(assumesField)) > 0 && s != "" && s != assumed {
			fail(standing.Name, "rests on an assumption, so its standing isn't %s", s)
		}
		if circles(it.ID, next) {
			fail(decidesField, "rests on itself through others")
		}
	}
}

// circles reports whether something rests on itself, also through others.
func circles(id string, next func(string) []string) bool {
	seen := next(id)
	for i := 0; i < len(seen); i++ {
		if seen[i] == id {
			return true
		}
		for _, to := range next(seen[i]) {
			if !slices.Contains(seen, to) {
				seen = append(seen, to)
			}
		}
	}
	return false
}

// String is a choice in a few lines, for an agent.
func (c Choice) String() string {
	decides := make([]string, len(c.Decides))
	for i, d := range c.Decides {
		decides[i] = d.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s is %s. %s\n", c.ID, strings.Join(decides, ", "), oneLine(c.Picks), oneLine(c.Text))
	line := func(what string, all []string) {
		if len(all) > 0 {
			fmt.Fprintf(&b, "  %s: %s\n", what, oneLine(strings.Join(all, "; ")))
		}
	}
	line("over", c.Over)
	line("because", c.Because)
	if c.Said != "" {
		line("the person said", []string{fmt.Sprintf("%q", oneLine(c.Said))})
	}
	line("on an assumption, so look at it again when these have an answer", c.OnAssumption)
	if c.Needs != "" {
		line("needs", []string{c.Needs})
	}
	return b.String()
}
