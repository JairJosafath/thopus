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

import "fmt"

// layerDef is one of the questions an ontology answers. A box belongs to
// exactly one; a link stays in one or joins two.
type layerDef struct {
	// ID is the word a file says in core.
	ID     string
	Name   string
	Fields []fieldDef
	Needs  []needDef
	Checks []checkDef
	// Given boxes come from the caller; no file may be one.
	Given bool
}

// linkDef says what one kind of link means.
type linkDef struct {
	Name string
	// Ends are the layers it may go from and to. An end that is a note is free.
	Ends [][2]string
	// Hits is the end a change travels to: with hitsTo, changing the box the
	// link starts from may break the box it points at.
	Hits string
	// Again also sends word the other way: the box on the other end won't
	// break, but has to be looked at again.
	Again again
	// Own marks what belongs to the box the link points at, such as the work a
	// Unit performs. A slice never drops it.
	Own    bool
	Fields []fieldDef
	// Tell is the field that tells two links of this kind between the same two
	// boxes apart, "" when there can't be two.
	Tell string
	// From is what the box it starts from has to be.
	From is
	// NoCircle refuses a box that comes back to itself through others.
	NoCircle bool
	// Runs says that a check can see it work: what a goal is worth, or who
	// agrees to what, it can't.
	Runs bool
}

// pinDef is something stuck on the boxes and links it is about: a rule, a
// fact, a question or an example.
type pinDef struct {
	Name   string
	Fields []fieldDef
	Needs  []needDef
	Checks []checkDef
	// OnPins are the kinds of pin it may be about, besides boxes and links.
	OnPins []string
	// Loose is a pin that may be about nothing.
	Loose bool
	// Closes is what a gap becomes when this kind of pin names it, and Only the
	// one check whose gaps it may name, "" for any.
	Closes State
	Only   string
	// AnyOf are fields of which it needs at least one.
	AnyOf []string
}

// needDef is what a box can't do without, or can't have, when If holds.
// Without it the box is wrong, not incomplete.
type needDef struct {
	If is
	// Field is a field it needs, Link a kind of link that has to leave it.
	Field, Link string
	// Never are kinds of link that may not touch it.
	Never []string
	Say   string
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
	// Refs, when given, are the kinds the values are ids of.
	Refs []string
	// ChoiceRefs, when given, are those kinds in a rule that is a choice.
	ChoiceRefs []string
	// Vouches, when given, tells which values say that somebody looked at it.
	Vouches *vouch
}

// vouch is a value that says somebody else looked: Is, or any but Not.
type vouch struct{ Is, Not string }

// checkDef finds one kind of gap. Exactly one of Any, One, Reach, Cross, Leak,
// Silent, Answered and Named says how.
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
	// One is a link kind of which at most one may leave the box.
	One string
	// Reach wants every state but the first to be the outcome of a link.
	Reach *reach
	// Cross wants a link between two Units when one writes what the other keeps.
	Cross *cross
	// Leak wants a rule or question about each way an actor gets at what they
	// must not see.
	Leak *leak
	// Silent wants a rule about each link of this kind that leaves the box.
	Silent string
	// Answered wants no question in this field to have an answer.
	Answered string
	// Named wants this field to name nothing.
	Named string
}

// is holds for an item whose field has the value; a flag's is "true", and
// anything is whatever it says.
type is struct{ Field, Value string }

// anything is the value of an is that holds as soon as the field says something.
const anything = "*"

// proof is one way to satisfy a check: the item has all of Fields, or a link
// of kind In points at it, or one of kind Out leaves it, or a pin of kind Pin is
// about it, or any link touches it.
type proof struct {
	Fields []string
	// With also takes Fields from the pins of this kind that are about it.
	With   string
	Pin    string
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

// cross names the links of a Unit that writes data another Unit keeps.
type cross struct{ Does, Writes, Keeps, Knows string }

// leak names the link that hides a thing from an actor, and those by which an
// action shows it: it reads the thing, and the actor does it or is told.
type leak struct{ Hides, Reads, Does, Tells string }

// Fields every file and every link may have.
var (
	standing   = fieldDef{Name: "standing", OneOf: []string{assumed, "stated", checked}, Vouches: &vouch{Is: checked}}
	fileFields = []fieldDef{
		// kind is the planner's own word; units are the Units it concerns.
		{Name: kindField}, {Name: nameField}, {Name: scopeField}, standing, {Name: unitsField, Type: listType},
		// Its text is what is below the front matter. why says why it is outside.
		{Name: textField}, {Name: whyField},
	}
	// when is the condition a link holds under.
	linkFields = []fieldDef{{Name: whenField}, standing}
)

// assumed is the standing of an item that doesn't say: nobody stated or
// checked it.
const assumed = "assumed"

// checked is the standing of what somebody other than its writer held against
// its source.
const checked = "checked"

// nobodyYet is what a fact of a profession says until one of its people has
// looked at it.
const nobodyYet = "nobody yet"

// professionNeeds has a fact about law, medicine or money say who of that
// profession looked at it.
var professionNeeds = func() []needDef {
	out := make([]needDef, 0, len(professions))
	for _, one := range professions {
		out = append(out, needDef{If: is{fieldField, one}, Field: professionalField,
			Say: fmt.Sprintf("is about %s, so it says who of that profession checked it: professional: %s, until a person names one",
				one, nobodyYet)})
	}
	return out
}()

// professions are the fields in which a source alone isn't enough.
var professions = []string{"law", "medicine", "money"}

// harmful leaves out the links that say they harm a goal.
var harmful = is{"sign", "hurts"}

var (
	sign = fieldDef{Name: "sign", OneOf: []string{"helps", "hurts"}}
	how  = fieldDef{Name: howField}
	// ours is the origin of what is somebody else's or nobody's: only outside.
	ours   = fieldDef{Name: originField, OneOf: []string{outside}}
	origin = fieldDef{Name: originField, OneOf: []string{"made", computed, world, given, outside}}
)

// fromElsewhere marks what isn't ours to fill.
var fromElsewhere = is{originField, outside}

var (
	isComputed = is{originField, computed}
	isWorld    = is{originField, world}
	isGiven    = is{originField, given}
	isNature   = is{"nature", "true"}
)

// computedNeeds holds for a thing and an actor alike.
var computedNeeds = []needDef{
	{If: isComputed, Field: howField, Say: "is computed, so it needs a how: one sentence that says how it is worked out"},
	{If: isComputed, Link: computedFrom, Say: `is computed, so it needs a link "computed from" to what it is worked out of`},
	{If: isComputed, Never: []string{changes, keptBy}, Say: "is computed, so nothing changes or keeps it"},
}

// cutting names what a task is cut by: the work a part does and the data it
// keeps, what has to be there first, and what doesn't change what is built.
var cutting = struct {
	Does, Keeps, Knows string
	// Makes and Needs say that one action's work rests on another's: it reads
	// what the other changes. Next says that the other leads to it.
	Makes, Needs, Next string
	// Rule, Asks and Example are the pins a builder is told of. A fact isn't
	// (#804), though a fact that changes touches the tasks of its rules.
	Rule, Asks, Example string
	// Untold are the fields whose change touches no task.
	Untold []string
}{
	Does: performedBy, Keeps: keptBy, Knows: uses, Makes: changes, Needs: reads, Next: leadsTo,
	Rule: rule, Asks: question, Example: exampled,
	Untold: []string{kindField, nameField, scopeField, standing.Name, professionalField, lookedField, sourceField, dateField, closesField,
		becauseField, assumesField, overField, saidField, needsField, againField},
}

// The kinds a caller tells apart: a note is a file without a core, and a
// question one nobody else's question may be about.
const (
	NoteKind     = "note"
	QuestionKind = "question"
	UnitKind     = "unit"
)

// The words the tables below use more than once.
const (
	goal   = "goal"
	actor  = "actor"
	action = "action"
	thing  = "thing"
	unit   = UnitKind
	// note is a file without core: a box on no layer. Its links are free
	// words, which prove nothing and carry no change.
	note = NoteKind

	wants        = "wants"
	does         = "does"
	mustNotSee   = "must not see"
	performedBy  = "performed by"
	serves       = "serves"
	reads        = "reads"
	changes      = "changes"
	keptBy       = "kept by"
	tells        = "tells"
	leadsTo      = "leads to"
	relates      = "relates"
	computedFrom = "computed from"
	uses         = "uses"

	rule     = "rule"
	fact     = "fact"
	question = QuestionKind
	exampled = "example"

	kindField    = "kind"
	nameField    = "name"
	scopeField   = "scope"
	unitsField   = "units"
	textField    = "text"
	whyField     = "why"
	howField     = "how"
	measureField = "measure"
	triggerField = "trigger"
	originField  = "origin"
	statesField  = "states"
	effectField  = "effect"
	becauseField = "because"

	fieldField        = "field"
	professionalField = "professional"
	againstField      = "against"

	computed = "computed"
	world    = "world"
	given    = "given"
	outside  = string(StateOutside)
)

// layers, links, pins and sightings are the whole vocabulary
// (docs/design.md, "A typed file"). The rest of the package knows no kind by
// name but note: a new one is a new entry here.
var layers = []layerDef{
	{
		ID: goal, Name: "Why",
		Fields: []fieldDef{{Name: measureField}, ours},
		Checks: []checkDef{
			{Key: "served", Say: "Nothing we do serves this goal", Any: []proof{{In: serves, Not: harmful}, {Pin: rule}}},
			{Key: "measure", Say: "No way to tell when this goal is reached", Any: []proof{{Fields: []string{measureField}}}},
			{Key: "wanted", Say: "Nobody wants this goal", Any: []proof{{In: wants}}},
		},
	},
	{
		ID: actor, Name: "Who",
		Fields: []fieldDef{origin, how}, Needs: computedNeeds,
		Checks: []checkDef{
			{Key: "linked", Say: "Connected to nothing", Any: []proof{{Linked: true}}},
			{Key: "leak", Say: "%s must not see %s, but %q can show it: no rule or question is about both",
				Leak: &leak{Hides: mustNotSee, Reads: reads, Does: does, Tells: tells}},
		},
	},
	{
		ID: action, Name: "What happens",
		// nature is something nobody does: the sun heats, blood expires.
		Fields: []fieldDef{{Name: triggerField}, {Name: isNature.Field, Type: flagType}, ours},
		Checks: []checkDef{
			{
				Key: "doer", Say: "Nobody does this, and no part performs it", Unless: []is{isNature},
				Any: []proof{{In: does}, {Out: performedBy}},
			},
			{Key: "trigger", Say: "Nothing starts this", Any: []proof{{Fields: []string{triggerField}}, {In: leadsTo}}},
			{Key: "effect", Say: "Changes nothing and tells nobody", Any: []proof{{Out: changes}, {Out: tells}}},
			{
				Key: "purpose", Say: "Serves no goal, and leads to nothing that does", Unless: []is{isNature},
				Any: []proof{{Out: serves, Not: harmful, Through: leadsTo}},
			},
		},
	},
	{
		ID: thing, Name: "What exists",
		Fields: []fieldDef{{Name: statesField, Type: listType}, origin, how}, Needs: computedNeeds,
		Checks: []checkDef{
			{Key: "made", Say: "Nothing ever makes or changes this", Unless: []is{isGiven, isComputed}, Any: []proof{{In: changes}}},
			{Key: "keeper", Say: "No part keeps this", Unless: []is{isGiven, isComputed, isWorld}, Any: []proof{{Out: keptBy}}},
			{Key: "one-keeper", Say: "Kept by more than one part", One: keptBy},
			{Key: "state", Say: "Nothing brings it to %q", Reach: &reach{States: statesField, By: changes, Effect: effectField}},
		},
	},
	{
		ID: unit, Name: "What we build", Given: true,
		Checks: []checkDef{
			{Key: "work", Say: "This part performs nothing", Any: []proof{{In: performedBy}}},
			{Key: "messages", Say: "%s uses %s, and no rule says what they send each other", Silent: uses},
			{
				Key: "crossing", Say: "%s changes data kept by %s, with no link between them",
				Cross: &cross{Does: performedBy, Writes: changes, Keeps: keptBy, Knows: uses},
			},
		},
	},
}

// links are the kinds of link.
var links = []linkDef{
	{Name: "influences", Ends: [][2]string{{goal, goal}}, Hits: hitsTo, Fields: []fieldDef{sign}},
	{Name: wants, Ends: [][2]string{{actor, goal}}, Hits: hitsTo},
	{Name: does, Ends: [][2]string{{actor, action}}, Hits: hitsTo, Fields: []fieldDef{{Name: "must", Type: flagType}}},
	{Name: "agrees to", Ends: [][2]string{{actor, action}}, Hits: hitsTo},
	{Name: mustNotSee, Ends: [][2]string{{actor, thing}}, Hits: hitsFrom, Runs: true},
	{Name: "acts for", Ends: [][2]string{{actor, actor}}, Hits: hitsTo},
	{Name: changes, Ends: [][2]string{{action, thing}}, Hits: hitsTo, Runs: true, Again: againWhenChanged, Fields: []fieldDef{{Name: effectField}}, Tell: effectField},
	{Name: reads, Ends: [][2]string{{action, thing}}, Hits: hitsFrom, Runs: true},
	{Name: tells, Ends: [][2]string{{action, actor}}, Hits: hitsTo, Runs: true},
	{Name: leadsTo, Ends: [][2]string{{action, action}}, Hits: hitsTo, Runs: true, Fields: []fieldDef{{Name: "time"}}},
	{Name: serves, Ends: [][2]string{{action, goal}}, Hits: hitsTo, Again: againWhenChanged, Fields: []fieldDef{sign}},
	{Name: performedBy, Ends: [][2]string{{action, unit}}, Hits: hitsFrom, Runs: true, Again: againWhenHit, Own: true},
	{
		// verb is the domain's own word, and affects the end that a change of the
		// other touches: no one direction suits every verb.
		Name: relates, Ends: [][2]string{{thing, thing}, {actor, actor}, {actor, thing}},
		Fields: []fieldDef{{Name: verbField, Must: true}, {Name: affectsField, Must: true, OneOf: []string{hitsFrom, hitsTo}}},
		Tell:   verbField,
	},
	{
		Name: computedFrom, Ends: [][2]string{{thing, thing}, {thing, actor}, {actor, thing}, {actor, actor}}, Hits: hitsFrom,
		From: isComputed, NoCircle: true, Runs: true,
	},
	{Name: keptBy, Ends: [][2]string{{thing, unit}}, Hits: hitsTo, Runs: true, Own: true},
	{Name: uses, Ends: [][2]string{{unit, unit}}, Hits: hitsFrom, Runs: true},
}

// free is what the engine knows of a link that touches a note: that it is there.
var free = linkDef{}

// The fields of a link the engine itself reads, whatever its kind.
const (
	whenField    = "when"
	verbField    = "verb"
	affectsField = "affects"
)

// closesField lists the gaps a pin closes in what it is about.
const closesField = "closes"

// pins are the kinds of pin.
var pins = []pinDef{
	{
		// ok is an example that passes, no one that fails; because are the facts it
		// rests on. One that decides something is a choice, which may rest on more.
		Name: rule,
		Fields: []fieldDef{{Name: okField}, {Name: noField}, {Name: becauseField, Type: listType, Refs: []string{fact}, ChoiceRefs: reasons},
			{Name: decidesField, Type: listType}, {Name: picksField}, {Name: overField, Type: listType},
			{Name: assumesField, Type: listType, Refs: []string{question}}, {Name: saidField},
			{Name: needsField, OneOf: []string{NeedsMoney, NeedsAccount}}, {Name: lookedField}, {Name: againField, Type: listType},
			{Name: closesField, Type: listType}, ours},
		Needs: []needDef{
			{If: isChoice, Field: picksField, Say: "decides something, so it says what it picks"},
			{If: isChoice, Field: overField, Say: `decides something, so it names what it was chosen over, each with why not, such as "aws: nobody has an account"`},
		},
		Checks: []checkDef{{
			Key: "example", Say: "Rule without an example that passes and one that fails", Unless: []is{isChoice},
			Any: []proof{{Fields: []string{okField, noField}, With: exampled}},
		}, {
			Key: "look-again", Say: "It went on an assumption, and %s now has an answer: %q. Look at it again", Answered: assumesField,
		}, {
			Key: "look-again", Say: "Somebody changed %s, which it rests on. Look at it again", Named: againField,
		}},
		Closes: StateRuled, Only: unplanned,
	},
	{
		// Something true of the world, with where it holds. against are the facts
		// of other authorities that say otherwise.
		Name: fact, Fields: []fieldDef{{Name: "quote"}, {Name: sourceField}, {Name: dateField}, {Name: "where"},
			{Name: againstField, Type: listType, Refs: []string{fact}}, {Name: fieldField, OneOf: professions},
			{Name: professionalField, Vouches: &vouch{Not: nobodyYet}}, ours},
		Needs: professionNeeds,
		Checks: []checkDef{{
			Key: sourceField, Say: "Fact without a quote, its source and the date it was read",
			Any: []proof{{Fields: []string{"quote", sourceField, dateField}}},
		}},
		OnPins: []string{rule, question}, Loose: true,
	},
	{
		// assume is what we go on until there is an answer, and ask who can give
		// it: the person, or the world, where it can be looked up. One whose origin is
		// outside says that the gaps it names aren't ours to fill. looked says when
		// it was looked up and what came of it. One worth looking up says where the
		// answer has to hold, what of the build it decides, such as unit web, route
		// web or rule late-claim, and what is built when assume is wrong. tells says
		// which of the things a route rests on its answer is, and whole that it
		// is on software that may do most of what the person wants.
		Name: question, Fields: []fieldDef{{Name: answerField}, {Name: assumeField},
			{Name: askWorld.Field, OneOf: []string{"person", askWorld.Value}}, {Name: lookedField},
			{Name: "where"}, {Name: fieldField, OneOf: professions}, {Name: decidesField, Type: listType}, {Name: "otherwise"},
			{Name: tellsField, OneOf: RouteFacts}, {Name: onWhole.Field, Type: flagType},
			{Name: closesField, Type: listType}, ours},
		Checks: []checkDef{{Key: answerField, Sort: SortQuestion, Any: []proof{{Fields: []string{answerField}}}}},
		OnPins: []string{rule, fact, exampled}, Closes: StateAsked,
	},
	{
		Name: exampled, Fields: []fieldDef{{Name: okField}, {Name: noField}}, AnyOf: []string{okField, noField},
		OnPins: []string{rule},
	},
}

const (
	okField     = "ok"
	noField     = "no"
	sourceField = "source"
	answerField = "answer"
	assumeField = "assume"
	dateField   = "date"
	lookedField = "looked"
)

// What a choice says: what it decides, such as route web, what it picks and
// over what, and what it rests on. because are files, assumes questions
// nobody answered yet, and said the person's own words. needs says that it costs
// money or asks for an account, and looked that somebody weighed it again.
const (
	decidesField = "decides"
	picksField   = "picks"
	overField    = "over"
	assumesField = "assumes"
	saidField    = "said"
	needsField   = "needs"
	tellsField   = "tells"
	// againField names what a person changed under a choice that nobody has
	// weighed again since. The operator writes it.
	againField = "again"
)

// What a choice may need of the person: only they can say yes to it.
const (
	NeedsMoney   = "money"
	NeedsAccount = "account"
)

// isChoice marks the rule that is a choice.
var isChoice = is{decidesField, anything}

// reasons are the kinds a rule may rest on.
var reasons = []string{fact, rule, question, goal, actor, action, thing, note}

// What a choice may decide of a Unit.
const (
	// DecidesUnit is that the Unit is there at all, and what for.
	DecidesUnit = "unit"
	// DecidesRoute is where it runs, one of Routes.
	DecidesRoute = "route"
	// DecidesData is where it keeps its data, and DecidesLanguage what it is
	// written in.
	DecidesData     = "data"
	DecidesLanguage = "language"
	// DecidesSoftware is whether software that exists does its work, one of Takes (#925).
	DecidesSoftware = "software"
)

// Decidable is all that a choice may decide.
var Decidable = []string{DecidesUnit, DecidesRoute, DecidesData, DecidesLanguage, DecidesSoftware}

// How a choice about software starts what it picks.
const (
	// TakesUsed is software that runs as it is, next to the Unit, and TakesBase
	// software in the Unit's own code or below it. Both go on with its name.
	TakesUsed = "used"
	TakesBase = "built on"
	// TakesNone is that all of it is written here.
	TakesNone = "built anew"
)

// Takes are all of them.
var Takes = []string{TakesUsed, TakesBase, TakesNone}

// Where a Unit runs.
const (
	RouteKubernetes = "kubernetes"
	RouteAWS        = "aws"
	// RouteDevice is with whoever uses it: a command, an extension, an app.
	RouteDevice = "device"
)

// Routes is what a choice about a route may pick.
var Routes = []string{RouteKubernetes, RouteAWS, RouteDevice}

// What a route rests on, as a question's tells says it.
const (
	// TellsPeople is how many use it at the same moment: a number.
	TellsPeople = "people"
	// TellsCluster and TellsAccount are whether there is a cluster, and an AWS
	// account, to run it on; TellsInside is whether something may never leave the
	// person's own cluster. Each is yes or no.
	TellsCluster = "cluster"
	TellsAccount = "account"
	TellsInside  = "inside"
	// TellsCost is what it may cost, and TellsAddress how people get to it.
	TellsCost    = "cost"
	TellsAddress = "address"
)

// RouteFacts are all of them.
var RouteFacts = []string{TellsPeople, TellsCluster, TellsAccount, TellsInside, TellsCost, TellsAddress}

// askWorld marks a question that can be looked up.
var askWorld = is{"ask", world}

// onWhole marks a question on software that may do most of what the person wants.
var onWhole = is{"whole", "true"}

// unplanned is something seen that has no box or link of its own.
const unplanned = "unplanned"

// What was seen of something planned: it worked, or it did and doesn't now.
const (
	Confirmed = "confirmed"
	Missing   = "missing"
)

// sightings are what was seen of a planned link, and what that means.
var sightings = []sightingDef{
	{Seen: Confirmed},
	{Seen: Missing, Say: "Planned, but not seen running"},
	{Seen: "unexpected", Say: "Behaves differently from the plan"},
	{Seen: unplanned},
}

// sightingDef is a word for what was seen; one with a Say is a gap in the plan.
type sightingDef struct{ Seen, Say string }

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
