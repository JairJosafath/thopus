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

// layerDef is one of the questions an ontology answers. A box belongs to
// exactly one; a link stays in one or joins two.
type layerDef struct {
	ID     string
	Name   string
	Fields []fieldDef
	Checks []checkDef
}

// linkDef says what one kind of link means.
type linkDef struct {
	Name string
	// Ends are the layers it may go from and to.
	Ends [][2]string
	// Hits is the end a change travels to: with hitsTo, changing the box the
	// link starts from may break the box it points at.
	Hits string
	// Again also sends word the other way: the box on the other end won't
	// break, but has to be looked at again.
	Again again
	// Own marks what belongs to the box the link starts from, such as the
	// work a part performs. A slice never drops it.
	Own    bool
	Fields []fieldDef
}

// pinDef is something stuck on the boxes and links it is about: a rule, a
// question, or where a thing comes from.
type pinDef struct {
	Name   string
	Fields []fieldDef
	Checks []checkDef
	// OnPins are the kinds of pin it may be about, besides boxes and links.
	OnPins []string
	// Closes is what a gap becomes when this kind of pin names it.
	Closes State
}

// again says when a link asks for a second look at the box it starts from.
type again int

// The zero again is a link that only passes on what may break.
const (
	// againWhenChanged asks when the box itself is changed.
	againWhenChanged again = iota + 1
	// againWhenHit asks also when the box may break by a change elsewhere.
	againWhenHit
)

// The ends a change travels to.
const (
	hitsTo   = "to"
	hitsFrom = "from"
	hitsBoth = "both"
	hitsNone = "none"
)

// fieldType is what a field holds.
type fieldType int

// The zero fieldType is a piece of text.
const (
	// listType is a list of texts; one text is a list of one.
	listType fieldType = iota + 1
	// flagType is true or false.
	flagType
)

// fieldDef is something an item may say about itself.
type fieldDef struct {
	Name string
	Type fieldType
	// Must is a field an item can't do without.
	Must bool
	// OneOf, when given, are the only values allowed.
	OneOf []string
}

// checkDef finds one kind of gap. Exactly one of Any, One, Reach and Cross says
// how.
type checkDef struct {
	// Key names the check. A pin that closes a gap says it.
	Key string
	// Say is the gap in words.
	Say string
	// Sort is SortGap unless given.
	Sort Sort
	// Unless leaves out the items for which one of these holds.
	Unless []is
	// Any are the ways to have it; one is enough.
	Any []proof
	// One is a link kind of which at most one may point at the box.
	One string
	// Reach wants every state but the first to be the outcome of a link.
	Reach *reach
	// Cross wants a link between two parts when one writes what the other keeps.
	Cross *cross
}

// is holds for an item whose field has the value; a flag's is "true".
type is struct{ Field, Value string }

// proof is one way to satisfy a check: the item has all of Fields, or a link
// of kind In points at it, or one of kind Out leaves it, or any link touches it.
type proof struct {
	Fields []string
	In     string
	Out    string
	Linked bool
	// Not leaves out the links for which it holds.
	Not is
	// Through also accepts it from any box reached over links of this kind.
	Through string
}

// reach names the field with the states, the links that bring a thing to
// one, and the field in which such a link says so, as "from > to".
type reach struct{ States, By, Effect string }

// cross names the links of a part that writes data another part keeps.
type cross struct{ Does, Writes, Keeps, Knows string }

// Fields every box, link and pin of a sort may have.
var (
	standing  = fieldDef{Name: "standing", OneOf: []string{assumed, "stated", "checked"}}
	boxFields = []fieldDef{{Name: nameField, Must: true}, {Name: scopeField}, standing}
	// when is the condition a link holds under, breaks what goes wrong without it.
	linkFields = []fieldDef{{Name: "when"}, {Name: "breaks"}, standing}
	pinFields  = []fieldDef{{Name: "text", Must: true}, {Name: "source"}, standing}
)

// assumed is the standing of an item that doesn't say: nobody stated or
// checked it.
const assumed = "assumed"

// helps leaves out the links that say they harm a goal.
var harmful = is{"sign", "hurts"}

var sign = fieldDef{Name: "sign", OneOf: []string{"helps", "hurts"}}

// fromElsewhere marks a box whose gaps aren't ours to fill.
var fromElsewhere = is{originField, outside}

// The words the table below uses more than once.
const (
	why     = "why"
	who     = "who"
	happens = "happens"
	exists  = "exists"
	build   = "build"

	wants    = "wants"
	does     = "does"
	performs = "performs"
	serves   = "serves"
	reads    = "reads"
	changes  = "changes"
	owns     = "owns"
	tells    = "tells"
	leadsTo  = "leads to"
	uses     = "uses"

	rule = "rule"

	nameField    = "name"
	scopeField   = "scope"
	measureField = "measure"
	triggerField = "trigger"
	natureField  = "nature"
	originField  = "origin"
	statesField  = "states"
	effectField  = "effect"

	given   = "given"
	outside = string(StateOutside)
)

// layers, links, pins and sightings are the whole vocabulary. The rest of the
// package knows no kind by name: a new one is a new entry here.
var layers = []layerDef{
	{
		ID: why, Name: "Why",
		Fields: []fieldDef{{Name: measureField}},
		Checks: []checkDef{
			{Key: "served", Say: "Nothing we do serves this goal", Any: []proof{{In: serves, Not: harmful}}},
			{Key: "measure", Say: "No way to tell when this goal is reached", Any: []proof{{Fields: []string{measureField}}}},
			{Key: "wanted", Say: "Nobody wants this goal", Any: []proof{{In: wants}}},
		},
	},
	{
		ID: who, Name: "Who",
		Fields: []fieldDef{{Name: outside, Type: flagType}, {Name: originField, OneOf: []string{outside}}},
		Checks: []checkDef{
			{Key: "linked", Say: "Connected to nothing", Any: []proof{{Linked: true}}},
		},
	},
	{
		ID: happens, Name: "What happens",
		// nature is something nobody does: the sun heats, blood expires.
		Fields: []fieldDef{{Name: triggerField}, {Name: natureField, Type: flagType}},
		Checks: []checkDef{
			{
				Key: "doer", Say: "Nobody does this, and no part performs it", Unless: []is{{natureField, "true"}},
				Any: []proof{{In: does}, {In: performs}},
			},
			{Key: "trigger", Say: "Nothing starts this", Any: []proof{{Fields: []string{triggerField}}, {In: leadsTo}}},
			{Key: "effect", Say: "Changes nothing and tells nobody", Any: []proof{{Out: changes}, {Out: tells}}},
			{
				Key: "purpose", Say: "Serves no goal, and leads to nothing that does", Unless: []is{{natureField, "true"}},
				Any: []proof{{Out: serves, Not: harmful, Through: leadsTo}},
			},
		},
	},
	{
		ID: exists, Name: "What exists",
		// props are what it holds; keep is how long, personal whose it is.
		Fields: []fieldDef{
			{Name: "props", Type: listType}, {Name: statesField, Type: listType},
			{Name: originField, OneOf: []string{"made", given, outside}},
			{Name: "personal", Type: flagType}, {Name: "keep"},
		},
		Checks: []checkDef{
			{Key: "made", Say: "Nothing ever makes or changes this", Unless: []is{{originField, given}}, Any: []proof{{In: changes}}},
			{Key: "keeper", Say: "No part keeps this", Unless: []is{{originField, given}}, Any: []proof{{In: owns}}},
			{Key: "one-keeper", Say: "Kept by more than one part", One: owns},
			{Key: "state", Say: "Nothing brings it to %q", Reach: &reach{States: statesField, By: changes, Effect: effectField}},
		},
	},
	{
		ID: build, Name: "What we build",
		Checks: []checkDef{
			{Key: "work", Say: "This part performs nothing", Any: []proof{{Out: performs}}},
			{
				Key: "crossing", Say: "%s changes data kept by %s, with no link between them",
				Cross: &cross{Does: performs, Writes: changes, Keeps: owns, Knows: uses},
			},
		},
	},
}

// links are the kinds of link.
var links = []linkDef{
	{Name: wants, Ends: [][2]string{{who, why}}, Hits: hitsTo},
	{Name: does, Ends: [][2]string{{who, happens}}, Hits: hitsTo},
	{Name: performs, Ends: [][2]string{{build, happens}}, Hits: hitsTo, Again: againWhenHit, Own: true},
	{Name: serves, Ends: [][2]string{{happens, why}}, Hits: hitsTo, Again: againWhenChanged, Fields: []fieldDef{sign}},
	{Name: reads, Ends: [][2]string{{happens, exists}}, Hits: hitsFrom},
	{Name: changes, Ends: [][2]string{{happens, exists}}, Hits: hitsTo, Again: againWhenChanged, Fields: []fieldDef{{Name: effectField}}},
	{Name: owns, Ends: [][2]string{{build, exists}}, Hits: hitsFrom, Own: true},
	{Name: tells, Ends: [][2]string{{happens, who}}, Hits: hitsTo},
	{Name: "influences", Ends: [][2]string{{why, why}}, Hits: hitsTo, Fields: []fieldDef{sign}},
	{Name: leadsTo, Ends: [][2]string{{happens, happens}}, Hits: hitsTo},
	{
		// verb is the domain's own word. No one direction suits every verb, so
		// a link may say in hits which end a change travels to.
		Name: "relates", Ends: [][2]string{{exists, exists}}, Hits: hitsFrom,
		Fields: []fieldDef{
			{Name: verbField}, {Name: "many", OneOf: []string{"1-1", "1-n", "n-1", "n-n"}},
			{Name: hitsField, OneOf: []string{hitsTo, hitsFrom, hitsBoth, hitsNone}},
		},
	},
	{Name: uses, Ends: [][2]string{{build, build}}, Hits: hitsFrom, Fields: []fieldDef{{Name: "carries"}}},
}

// The fields of a link the engine itself reads, whatever its kind.
const (
	whenField = "when"
	verbField = "verb"
	hitsField = "hits"
)

// closesField lists the gaps a pin closes in what it is about.
const closesField = "closes"

// pins are the kinds of pin.
var pins = []pinDef{
	{
		// ok is an example that passes, no one that fails.
		Name: rule, Fields: []fieldDef{{Name: "ok"}, {Name: "no"}},
		Checks: []checkDef{{
			Key: "example", Say: "Rule without an example that passes and one that fails",
			Any: []proof{{Fields: []string{"ok", "no"}}},
		}},
	},
	{
		// assume is what we go on until there is an answer.
		Name:   "question",
		Fields: []fieldDef{{Name: answerField}, {Name: "assume"}, {Name: "blocks", Type: listType}, {Name: closesField, Type: listType}},
		Checks: []checkDef{{Key: answerField, Sort: SortQuestion, Any: []proof{{Fields: []string{answerField}}}}},
		OnPins: []string{rule}, Closes: StateAsked,
	},
	{
		// Its text says where the missing piece comes from.
		Name: outside, Fields: []fieldDef{{Name: closesField, Type: listType, Must: true}},
		OnPins: []string{rule}, Closes: StateOutside,
	},
}

const answerField = "answer"

// sightings are what was seen of a planned link, and what that means.
var sightings = []sighting{
	{Seen: "confirmed"},
	{Seen: "missing", Say: "Planned, but not seen running"},
	{Seen: "unexpected", Say: "Behaves differently from the plan"},
}

// sighting is a word for what was seen; one with a Say is a gap.
type sighting struct{ Seen, Say string }

func layer(id string) *layerDef {
	for i := range layers {
		if layers[i].ID == id {
			return &layers[i]
		}
	}
	return nil
}

func linkKind(name string) *linkDef {
	for i := range links {
		if links[i].Name == name {
			return &links[i]
		}
	}
	return nil
}

func pinKind(name string) *pinDef {
	for i := range pins {
		if pins[i].Name == name {
			return &pins[i]
		}
	}
	return nil
}
