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
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The proposal (#962; docs/plans/done/plan-with-your-own-ai.md, "What the person
// sees"): what a checked plan would do, for the person who approves it, worked
// out from the plan and the current model and never from what the planner says of
// it. What it takes away comes first. That and its effects are all there or
// the plan is refused; of the rest, what doesn't fit is counted.

// Limits on a proposal, which are Problem.status.proposal's.
const (
	// MaxProposalBytes is the most a proposal holds, as JSON.
	MaxProposalBytes = 64 << 10
	// MaxProposalEffects is how many effects, choices and questions it lists each.
	MaxProposalEffects = 50

	maxProposalParts   = 40
	maxProposalIssues  = 100
	maxProposalText    = 1000
	maxProposalLine    = 500
	maxProposalDiffers = 300
	maxProposalTitle   = 255
	maxProposalURL     = 2048
	// proposalSlack is kept for the keys of the lists and for leftOut.
	proposalSlack = 256
)

// The changes of a proposal's part.
const (
	ProposalPartNew     = "New"
	ProposalPartChanged = "Changed"
)

// PlanProposal is a checked plan that waits for a person. Its JSON is
// Problem.status.proposal's, so its size is too.
type PlanProposal struct {
	Round     int                `json:"round"`
	Task      string             `json:"task"`
	Commit    string             `json:"commit"`
	URL       string             `json:"url,omitempty"`
	Agent     string             `json:"agent"`
	Account   string             `json:"account,omitempty"`
	Since     time.Time          `json:"since,omitzero"`
	Summary   string             `json:"summary,omitempty"`
	Removes   []ProposalRemoval  `json:"removes,omitempty"`
	Parts     []ProposalPart     `json:"parts,omitempty"`
	Issues    []ProposalIssue    `json:"issues,omitempty"`
	Effects   []string           `json:"effects,omitempty"`
	Choices   []string           `json:"choices,omitempty"`
	Questions []ProposalQuestion `json:"questions,omitempty"`
	Context   []ContextItem      `json:"context,omitempty"`
	Waits     string             `json:"waits,omitempty"`
	LeftOut   *ProposalLeftOut   `json:"leftOut,omitempty"`
}

// ProposalRemoval is a part the plan takes away, and the one it goes into.
type ProposalRemoval struct {
	Unit string `json:"unit"`
	Into string `json:"into"`
	Why  string `json:"why,omitempty"`
}

// ProposalPart is a part the plan makes or changes, and what of it.
type ProposalPart struct {
	Name        string   `json:"name"`
	Change      string   `json:"change"`
	Type        string   `json:"type"`
	BuiltOn     string   `json:"builtOn,omitempty"`
	Description string   `json:"description,omitempty"`
	Differs     []string `json:"differs,omitempty"`
}

// ProposalIssue is an issue the plan files.
type ProposalIssue struct {
	N        int      `json:"n"`
	Unit     string   `json:"unit"`
	Title    string   `json:"title"`
	Criteria []string `json:"criteria,omitempty"`
}

// ProposalQuestion is an open question the plan leaves, as NeedsYou has it.
type ProposalQuestion struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Question  string `json:"question"`
	Recommend string `json:"recommend,omitempty"`
	Why       string `json:"why,omitempty"`
}

// ProposalLeftOut counts what a proposal doesn't list. It has no count of
// removals or effects, as none is left out.
type ProposalLeftOut struct {
	Parts     int `json:"parts,omitempty"`
	Issues    int `json:"issues,omitempty"`
	Choices   int `json:"choices,omitempty"`
	Questions int `json:"questions,omitempty"`
	Context   int `json:"context,omitempty"`
}

// ProposalFacts is what a proposal says that isn't in the plan: the round, the
// Task that waits, the commit that was checked and where to read it, who wrote
// it, since when it waits, and what won't start after a yes, and why.
type ProposalFacts struct {
	Round          int
	Task           string
	Commit, URL    string
	Agent, Account string
	Since          time.Time
	Waits          string
}

// PlanURL is the page of plan/ at commit in the repository whose page is web, on
// a Git host of the kind a GitProvider names, or "" without a page.
func PlanURL(host, web, commit string) string {
	if web == "" {
		return ""
	}
	at := "/src/commit/"
	switch host {
	case "github":
		at = "/tree/"
	case "gitlab":
		at = "/-/tree/"
	}
	return strings.TrimRight(web, "/") + at + commit + "/" + PlanDir
}

// ProposePlan is the proposal of a plan that CheckOutsidePlan accepts, or why the
// plan can't be shown whole enough to approve: the reasons then go back to the
// planner like any refusal, and nothing waits.
func ProposePlan(f ProposalFacts, plan Plan, current CurrentModel) (PlanProposal, []Refusal) {
	p := PlanProposal{Round: f.Round, Task: f.Task, Commit: f.Commit, URL: f.URL, Agent: f.Agent, Account: f.Account,
		Since: f.Since, Summary: RoundSummary(plan), Waits: clip(oneLine(f.Waits), maxProposalLine)}
	if len(p.URL) > maxProposalURL {
		p.URL = "" // half a link leads nowhere
	}
	goes, waits := current.gate().Gated(plan.Reshapes)
	for _, r := range goes {
		if r.Kind == ReshapeMerge {
			p.Removes = append(p.Removes, ProposalRemoval{r.Unit, r.Into, clip(oneParagraph(r.Why), maxProposalText)})
		}
	}
	effects := planEffects(plan, current, goes, waits)
	room := p.addEffects(effects)
	if room < 0 {
		return PlanProposal{}, []Refusal{{PlanDir + "/", fmt.Sprintf("does %d things beside its parts and issues, more than a person "+
			"can be shown before they approve them; do fewer, and leave the rest for a later round", len(effects))}}
	}
	s, refusals := outsideState(plan, current)
	if len(refusals) > 0 {
		return PlanProposal{}, refusals
	}
	context, refusals := ContextAfter(s.After, s.Leftovers(Reading{}, current.Round), nil)
	if len(refusals) > 0 {
		return PlanProposal{}, refusals
	}
	reading := ReadContext(context, s.Units)
	status := reading.Status()

	var left ProposalLeftOut
	p.Parts, left.Parts = takeFitting(&room, proposalParts(plan, current), maxProposalParts)
	p.Issues, left.Issues = takeFitting(&room, proposalIssues(plan), maxProposalIssues)
	p.Questions, left.Questions = takeFitting(&room, reading.proposalQuestions(), MaxProposalEffects)
	choices := make([]string, len(plan.Choices))
	for i, c := range plan.Choices {
		choices[i] = clip(c, maxProposalLine)
	}
	p.Choices, left.Choices = takeFitting(&room, choices, MaxProposalEffects)
	p.Context, _ = takeFitting(&room, status.Items, MaxStatusContextFiles)
	left.Context = status.Files - len(p.Context)
	if left != (ProposalLeftOut{}) {
		p.LeftOut = &left
	}
	return p, nil
}

// takeFitting are the first of all that fit in room bytes of JSON and in most,
// and how many it leaves out. It takes what they need from room.
func takeFitting[T any](room *int, all []T, most int) (kept []T, left int) {
	for i, one := range all {
		size := jsonSize(one) + 1
		if i == most || size > *room {
			return all[:i:i], len(all) - i
		}
		*room -= size
	}
	return all, 0
}

// jsonSize is how many bytes v has as JSON, more than fit when it has none.
func jsonSize(v any) int {
	raw, err := json.Marshal(v)
	if err != nil {
		return MaxProposalBytes + 1
	}
	return len(raw)
}

// proposalParts are the parts the plan makes or changes, in its order.
func proposalParts(plan Plan, current CurrentModel) []ProposalPart {
	created, changed := PlanDiff(plan, current)
	out := make([]ProposalPart, 0, len(created)+len(changed))
	for _, o := range plan.Objects {
		is := func(one PlanObject) bool { return one.Ref() == o.Ref() }
		part := ProposalPart{Name: o.Name, Type: o.Type, BuiltOn: cmp.Or(o.Bundle, o.Framework),
			Description: clip(strings.TrimSpace(o.Description), maxProposalText)}
		switch {
		case slices.ContainsFunc(created, is):
			part.Change = ProposalPartNew
		case slices.ContainsFunc(changed, is):
			before, _ := findObject(current.Objects, o.Ref())
			part.Change, part.Differs = ProposalPartChanged, partDiffers(before, o)
		default:
			continue
		}
		out = append(out, part)
	}
	return out
}

// partDiffers says what a plan changes of a part, in plain words.
func partDiffers(before, o PlanObject) []string {
	var out []string
	add := func(format string, args ...any) {
		out = append(out, clip(oneLine(fmt.Sprintf(format, args...)), maxProposalDiffers))
	}
	if o.DisplayName != before.DisplayName {
		add("It is shown as %q, before as %q.", cmp.Or(o.DisplayName, o.Name), cmp.Or(before.DisplayName, before.Name))
	}
	if o.Description != before.Description {
		add("Its description was: %s", cmp.Or(before.Description, "none"))
	}
	if checksChange(before, o) {
		add("Its checks run %s, before %s.", o.Checks, checksOrDefault(before.Checks))
	}
	if placeChange(before, o) {
		add("Its code goes from %s to %s.", PlaceString(UnitPlaceOf(before)), PlaceString(UnitPlaceOf(o)))
	}
	if more := addedNames(o.Connectors, before.Connectors); len(more) > 0 {
		add("It gets %s.", joinAnd(more))
	}
	if more := addedNames(useNames(o.Uses), useNames(before.Uses)); len(more) > 0 {
		add("It uses %s too.", joinAnd(more))
	}
	return out
}

// addedNames are the names of all that are not in some.
func addedNames(all, some []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return slices.Contains(some, s) })
}

// proposalIssues are the plan's issues, each with its criteria.
func proposalIssues(plan Plan) []ProposalIssue {
	out := make([]ProposalIssue, len(plan.Issues))
	for i, issue := range plan.Issues {
		criteria := SpecCriteria(issue.Body)
		section, _ := criteriaSection(issue.Body)
		if more := len(specCheckbox.FindAllString(section, -1)) - len(criteria); more > 0 {
			criteria[len(criteria)-1] = fmt.Sprintf("And %d more, in the plan's text", more+1)
		}
		out[i] = ProposalIssue{N: issue.N, Unit: issue.Unit, Title: clip(oneLine(issue.Title), maxProposalTitle), Criteria: criteria}
	}
	return out
}

// proposalQuestions are all open questions of the context, the person's first and
// then those about the world. Questions has only the person's, and the first few.
func (r ContextReading) proposalQuestions() []ProposalQuestion {
	var out, world []ProposalQuestion
	for _, q := range r.graph.Questions() {
		one := ProposalQuestion{Kind: AttentionQuestion, Name: q.ID, Question: clip(oneParagraph(q.Text), maxProposalText)}
		if q.Assume != "" {
			one.Recommend = clip("We go on with: "+oneParagraph(q.Assume), maxProposalText)
		}
		if q.World {
			one.Why = notLookedUp
			world = append(world, one)
			continue
		}
		out = append(out, one)
	}
	return append(out, world...)
}

// An effect is one thing applying a plan does beside its parts and issues.
type effect struct {
	// does and on read as one sentence, such as "Closes failed issue" and
	// "shop#6"; more goes on with it.
	does, on, more string
	why            string
}

// addEffects lists the effects in p and returns how many bytes are left for the
// rest, or -1 when they don't all fit. Each has its reason when that fits; else
// they are named together by what they do, and the last one says so.
func (p *PlanProposal) addEffects(all []effect) int {
	for _, lines := range []func([]effect) ([]string, bool){effectLines, effectNames} {
		says, whole := lines(all)
		if !whole || len(says) > MaxProposalEffects {
			continue
		}
		p.Effects = says
		if room := MaxProposalBytes - proposalSlack - jsonSize(p); room >= 0 {
			return room
		}
	}
	return -1
}

// effectLines are the effects a line each, with the reason, which may be cut and
// then ends in "…". It is false when one can't even be named in a line.
func effectLines(all []effect) ([]string, bool) {
	out := make([]string, len(all))
	for i, e := range all {
		line := e.does + " " + e.on + e.more
		if len(line) >= maxProposalLine {
			return nil, false
		}
		if e.why != "" {
			line += ": " + oneParagraph(e.why)
		}
		out[i] = clip(line, maxProposalLine)
	}
	return out, true
}

// effectNames are the effects named together by what they do, in as many lines
// as they need. It is false when a name doesn't fit in a line.
func effectNames(all []effect) ([]string, bool) {
	var kinds, out []string
	names := map[string][]string{}
	for _, e := range all {
		if _, ok := names[e.does]; !ok {
			kinds = append(kinds, e.does)
		}
		names[e.does] = append(names[e.does], e.on+e.more)
	}
	for _, does := range kinds {
		line := ""
		for _, name := range names[does] {
			if line != "" && len(line)+len(", .")+len(name) > maxProposalLine {
				out = append(out, line+".")
				line = ""
			}
			if line == "" {
				line = does + ": " + name
			} else {
				line += ", " + name
			}
			if len(line)+len(".") > maxProposalLine {
				return nil, false
			}
		}
		out = append(out, line+".")
	}
	return append(out, "The reasons for these are in the plan's text: there are too many to show here."), true
}

// planEffects are all things that applying the plan does and its parts, issues
// and removals don't show, in the order it does them.
func planEffects(plan Plan, current CurrentModel, goes, waits []Reshape) []effect {
	var out []effect
	add := func(does, on, more, why string) { out = append(out, effect{does, on, more, why}) }
	for _, r := range goes {
		if r.Kind != ReshapeMerge {
			add("Will", r.String(), "", r.Why)
		}
	}
	for _, r := range waits {
		add("Proposes, which waits for your yes in a later round, to", r.String(), "", r.Why)
	}
	if plan.Parallel != nil {
		add("Lets each crew build", count(int(plan.Parallel.N), "issue"), " at once", plan.Parallel.Why)
	}
	for _, d := range plan.Domains {
		add("Says the app is about", d, "", "")
	}
	for _, unit := range plan.Releases {
		add("Turns on releases of", unit, "", "")
	}
	for _, issue := range plan.Issues {
		if issue.ReleaseNow {
			add("Makes a release as soon as it is merged, of issue", fmt.Sprint(issue.N), "", "")
		}
	}
	out = append(out, answerEffects(plan)...)
	for _, c := range plan.ContextChanges {
		more := ""
		if c.Verb == ontology.Set && c.Value != nil {
			more = " to " + clip(c.ValueText(), maxProposalLine/4)
		}
		add("In the context, will", c.String(), more, c.Why)
	}
	for _, f := range plan.Context {
		if i := slices.IndexFunc(current.Context, func(c ContextFile) bool { return c.Name == f.Name }); i >= 0 && current.Context[i].Text != f.Text {
			add("Rewrites in the context", f.Name, "", "")
		}
	}
	return out
}

// answerEffects are what the plan's answers do: to suggestions, failed issues,
// requests and preferences.
func answerEffects(plan Plan) []effect {
	var out []effect
	add := func(does, on, more, why string) { out = append(out, effect{does, on, more, why}) }
	for _, a := range plan.Answers {
		on := fmt.Sprintf("%s#%d", a.Unit, a.Issue)
		switch {
		case a.Answer == AnswerTake && a.Now:
			add("Has built the suggestion", on, " and released at once", a.Why)
		case a.Answer == AnswerTake:
			add("Has built the suggestion", on, "", a.Why)
		case a.Answer == AnswerSkip:
			add("Turns down and closes the suggestion", on, "", a.Why)
		default:
			add("Finds no suggestion", on, "", a.Why)
		}
	}
	for _, a := range plan.FailedAnswers {
		on, why := fmt.Sprintf("%s#%d", a.Unit, a.Issue), a.Why
		switch a.Answer {
		case AnswerRetry:
			if a.Clarify != "" {
				why += " Adds to it: " + a.Clarify
			}
			add("Tries again the failed issue", on, "", why)
		case AnswerClose:
			add("Closes the failed issue", on, "", why)
		case AnswerWait:
			add("Leaves waiting the failed issue", on, "", why)
		default:
			add("Asks you about the failed issue", on, "", why)
		}
	}
	for _, a := range plan.Requests {
		if a.Answer != AnswerTake {
			add("Turns down the request", a.Request, "", a.Why)
			continue
		}
		numbers := make([]string, len(a.Issues))
		for i, n := range a.Issues {
			numbers[i] = fmt.Sprint(n)
		}
		add("Takes the request", a.Request, " as issue "+joinAnd(numbers), a.Why)
	}
	for _, one := range plan.Proposals {
		add("Asks for your yes to a preference,", one.Name, "", one.Sentence)
	}
	for _, a := range plan.PreferenceAnswers {
		if a.Yes {
			add("Keeps from now on the preference", a.Name, "", a.Why)
		} else {
			add("Drops the preference", a.Name, "", a.Why)
		}
	}
	return out
}
