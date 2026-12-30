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
	"fmt"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Choices about how it is built (#812; docs/design.md, "How it is built"). The
// engine says what a choice is and what it rests on; here is what a plan may
// choose: that the choices and the Units say the same, that a part more has a
// reason, that nobody spends the person's money for them, and that a choice
// stands until something under it changes.

// choiceCheck checks a plan's choices against its Units.
type choiceCheck struct {
	plan    Plan
	current CurrentModel
	// was and is are main's context and the one the plan leaves.
	was, is *ontology.Graph
	// texts are the files of both, by name.
	before, after map[string]string
	refuse        func(string, string, ...any)
}

// checkChoices refuses a plan whose choices don't hold. What main had wrong
// already refuses nothing.
func checkChoices(plan Plan, current CurrentModel, after []ContextFile, refuse func(string, string, ...any)) {
	units := PlanContextUnits(plan, current)
	c := choiceCheck{plan: plan, current: current, was: contextGraph(current.Context, units), is: contextGraph(after, units),
		before: textsByName(current.Context), after: textsByName(after), refuse: refuse}
	c.parts()
	for _, choice := range c.is.Choices() {
		if c.before[choice.ID] != c.after[choice.ID] {
			c.written(choice)
		}
		c.lookedAgain(choice)
	}
	created, _ := PlanDiff(plan, current)
	for _, o := range created {
		c.route(o)
	}
	c.software(created)
	c.standing()
	c.answers()
}

func textsByName(context []ContextFile) map[string]string {
	out := map[string]string{}
	for _, f := range context {
		out[f.Name] = f.Text
	}
	return out
}

// choiceFile is where a refusal about a choice points.
func choiceFile(name string) string { return PlanContextDir + "/" + name + ".md" }

// parts wants a reason for each part but one: the fewest parts first. A
// split says why in its reshape.
func (c choiceCheck) parts() {
	reasoned := func(o PlanObject) bool {
		_, ok := c.is.Chosen(ontology.DecidesUnit, o.Name)
		return ok || slices.ContainsFunc(c.plan.Reshapes, func(r Reshape) bool { return r.Kind == ReshapeSplit && r.Into == o.Name })
	}
	created, _ := PlanDiff(c.plan, c.current)
	free := !slices.ContainsFunc(c.current.Objects, func(o PlanObject) bool { return !reasoned(o) })
	for _, o := range created {
		switch {
		case o.Kind != KindUnit || reasoned(o):
		case free:
			free = false
		default:
			c.refuse(o.Ref().String(), "is a part more, and nothing says why it can't be the code of another: leave it out, or "+
				"write a file with core: rule and decides: [unit %s] that says what for", o.Name)
		}
	}
}

// written checks a choice the plan writes or changes.
func (c choiceCheck) written(one ontology.Choice) {
	file := choiceFile(one.ID)
	if one.Said != "" && !c.quoted(one.Said) {
		c.refuse(file, "said: %q is not in the idea or a prompt; quote the person's own words, or leave it out", one.Said)
	}
	if one.Needs != "" && !c.agreed(one, one.Needs) {
		c.refuse(file, "needs %s, and only the person can say yes to that: quote their yes in said, or choose what needs none and ask "+
			"in a core: question that says what you assume until then", needsWhat(one.Needs))
	}
	for _, d := range one.Decides {
		o, ok := findObject(c.plan.Objects, Ref{KindUnit, d.Unit})
		if !ok {
			continue
		}
		switch d.What {
		case ontology.DecidesRoute:
			if runs := unitRoute(o, c.current); runs != "" && runs != one.Picks {
				c.refuse(file, "says %s runs on %s, and its Framework in %s runs on %s: make them say the same. A Unit that is built "+
					"keeps its Framework, so another route is a new Unit that the old one is merged into", d.Unit, one.Picks, PlanModelFile, runs)
			}
		case ontology.DecidesData:
			name := strings.TrimSpace(one.Picks)
			if slices.ContainsFunc(c.current.Catalog, func(e CatalogEntry) bool { return e.Side == SideConnector && e.Name == name }) &&
				!slices.Contains(o.Connectors, name) {
				c.refuse(file, "says %s keeps its data in %s, and its connectorRefs in %s don't name that", d.Unit, name, PlanModelFile)
			}
		}
	}
}

func needsWhat(needs string) string {
	if needs == ontology.NeedsAccount {
		return "an account"
	}
	return needs
}

// quoted reports whether the person wrote this, whatever the case, the line
// breaks and the marks around it.
func (c choiceCheck) quoted(said string) bool {
	quote := plainWords(said)
	return quote != "" && slices.ContainsFunc(c.current.Said, func(text string) bool {
		return strings.Contains(" "+plainWords(text)+" ", " "+quote+" ")
	})
}

// plainWords is a text as its words only.
func plainWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// agreed reports whether the person said yes to what a choice needs: in words
// it quotes, or in the answer to a question it rests on. The answer has to be
// on main, as a plan could write one itself.
func (c choiceCheck) agreed(one ontology.Choice, needs string) bool {
	if one.Said != "" && c.quoted(one.Said) {
		return true
	}
	return slices.ContainsFunc(c.is.Under(one.ID), func(id string) bool {
		q, ok := c.was.Get(id)
		if !ok || q.Kind != "question" {
			return false
		}
		answer := q.Text("answer")
		switch q.Text("tells") {
		case ontology.TellsAccount:
			return needs == ontology.NeedsAccount && yesNo(answer) == answerYes
		case ontology.TellsCost:
			return needs == ontology.NeedsMoney && strings.TrimSpace(answer) != "" && yesNo(answer) != answerNo
		}
		return false
	})
}

// route checks where a new Unit runs against what the person told.
func (c choiceCheck) route(o PlanObject) {
	runs := unitRoute(o, c.current)
	if o.Kind != KindUnit || runs == "" || runs == ontology.RouteDevice {
		return
	}
	subject := o.Ref().String()
	one, chosen := c.is.Chosen(ontology.DecidesRoute, o.Name)
	if chosen && one.Picks != runs {
		if c.before[one.ID] == c.after[one.ID] {
			c.refuse(subject, "runs on %s, and %s on main chose %s; follow it, or choose again with what changed", runs, one.ID, one.Picks)
		}
		return // written says it of a choice of this round
	}
	if runs == ontology.RouteAWS && !c.current.AWSAccount && (!chosen || !c.agreed(one, ontology.NeedsAccount)) {
		c.refuse(subject, "runs on AWS, which takes an account and can cost money, and the project has no DeployTarget there: write a "+
			"file with core: rule and decides: [route %s] that quotes the person's yes in said, or run it in the cluster and ask in a "+
			"core: question with tells: account", o.Name)
		return
	}
	advice := AdviseRoute(o.Type, c.is.Told(), c.current.AWSAccount, c.current.ClusterPeople)
	if advice.Never == runs {
		c.refuse(subject, "runs on %s, and the person's answer rules that out: %s", runs, advice.Not)
		return
	}
	if len(advice.On) == 0 {
		return
	}
	if !chosen {
		if advice.Picks != runs {
			c.refuse(subject, "runs on %s, and the answers point at %s: %s. Follow them, or write a file with core: rule and decides: "+
				"[route %s] that says in over why not", runs, advice.Picks, advice.Why, o.Name)
		}
		return
	}
	file := choiceFile(one.ID)
	if advice.Picks != runs && !slices.ContainsFunc(one.Over, func(s string) bool { return strings.HasPrefix(plainWords(s), advice.Picks) }) {
		c.refuse(file, "picks %s, and the answers point at %s: %s. Follow them, or say in over why not, as \"%s: ...\"",
			runs, advice.Picks, advice.Why, advice.Picks)
	}
	under := c.is.Under(one.ID)
	for _, q := range advice.On {
		if !slices.Contains(under, q) {
			c.refuse(file, "doesn't say that it rests on %s, and another answer there would change it: name it in assumes while it is "+
				"open, and in because once it has an answer", q)
		}
	}
}

// lookedAgain wants a choice that stays as it was looked at again when the round
// changes what it rests on itself: no further, as what it picks stays.
func (c choiceCheck) lookedAgain(one ontology.Choice) {
	if c.before[one.ID] == "" || c.before[one.ID] != c.after[one.ID] {
		return
	}
	for _, id := range slices.Concat(one.Because, one.Assumes) {
		if was, is := c.was.Says(id), c.is.Says(id); was != "" && was != is {
			c.refuse(choiceFile(one.ID), "rests on %s, which this round changes from %q to %q: choose again, or say in looked why it still holds",
				id, clipped(was), clipped(is))
		}
	}
}

func clipped(s string) string { return ClipSentences(oneLine(s), 120) }

// standing keeps what main chose until something under it changes, or the
// person says otherwise.
func (c choiceCheck) standing() {
	for _, was := range c.was.Choices() {
		for _, d := range was.Decides {
			if _, ok := findObject(c.plan.Objects, Ref{KindUnit, d.Unit}); !ok {
				continue
			}
			is, ok := c.is.Chosen(d.What, d.Unit)
			if ok && oneLine(is.Picks) == oneLine(was.Picks) || c.moved(was, is) {
				continue
			}
			now := "to " + is.Picks
			if !ok {
				now = "to nothing"
			}
			c.refuse(choiceFile(was.ID), "decides the %s, and the round changes it from %s %s, while nothing it rests on changed: leave it, or "+
				"name what is new in because, or quote the person in said", d, was.Picks, now)
		}
	}
}

// moved reports whether there is a reason to choose again.
func (c choiceCheck) moved(was, is ontology.Choice) bool {
	if len(was.Again) > 0 || is.Said != "" && plainWords(is.Said) != plainWords(was.Said) && c.quoted(is.Said) {
		return true
	}
	if slices.ContainsFunc(was.Assumes, func(id string) bool { return !slices.Contains(was.OnAssumption, id) }) {
		return true // It has an answer since.
	}
	return slices.ContainsFunc(slices.Concat(c.is.Under(is.ID), c.was.Under(was.ID)), func(id string) bool {
		return c.was.Says(id) != c.is.Says(id)
	})
}

// answers keeps a round without the person's word from answering for them
// what costs money or takes an account.
func (c choiceCheck) answers() {
	if c.current.NewPrompt {
		return
	}
	for _, it := range c.is.Ontology().Items {
		if tells := it.Text("tells"); tells != ontology.TellsAccount && tells != ontology.TellsCost {
			continue
		}
		before, _ := c.was.Get(it.ID)
		if answer := it.Text("answer"); answer != "" && answer != before.Text("answer") {
			c.refuse(choiceFile(it.ID), "answers for the person, in a round without a new prompt; leave the question open")
		}
	}
}

// markAgain are the changes that ask for another look at the choices that
// rest on what a person changed: only those that say so themselves, as what
// rests on them stands while they do.
func markAgain(main, after []ContextFile, units []ontology.Unit) []ontology.Proposal {
	was, is := contextGraph(main, units), contextGraph(after, units)
	before, now := textsByName(main), textsByName(after)
	var out []ontology.Proposal
	for _, one := range is.Choices() {
		if before[one.ID] != now[one.ID] {
			continue
		}
		again := slices.Clone(one.Again)
		for _, id := range slices.Concat(one.Because, one.Assumes) {
			// The gap of a question that has an answer now is there already.
			answered := slices.Contains(one.Assumes, id) && !slices.Contains(one.OnAssumption, id)
			if said := was.Says(id); said != "" && said != is.Says(id) && !answered && !slices.Contains(again, id) {
				again = append(again, id)
			}
		}
		if len(again) == len(one.Again) {
			continue
		}
		value := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, id := range again {
			value.Content = append(value.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: id})
		}
		out = append(out, ontology.Proposal{Verb: ontology.Set, On: one.ID, Key: "again", Value: value,
			Why: fmt.Sprintf("it rests on %s", joinAnd(again))})
	}
	return out
}
