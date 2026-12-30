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
	"time"

	"github.com/JairJosafath/thopus/internal/ontology"
)

func proposalFacts() ProposalFacts {
	return ProposalFacts{Round: 2, Task: "webshop-r2", Commit: "0123456789abcdef", URL: "http://git/problem-webshop/src/commit/0123456789abcdef/plan",
		Agent: "webshop-my-ai", Account: "ada-ai", Since: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), Waits: "Building waits: no reviewer has a model."}
}

// propose is the proposal of a plan that can be shown, and its size.
func propose(t *testing.T, plan Plan, current CurrentModel) (PlanProposal, int) {
	t.Helper()
	p, refusals := ProposePlan(proposalFacts(), plan, current)
	if len(refusals) > 0 {
		t.Fatalf("#962 refused: %s", reasons(refusals))
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 64<<10 {
		t.Fatalf("#962 the proposal has %d bytes, over 64 KiB", len(raw))
	}
	return p, len(raw)
}

// mergePlan is a round that merges payments into shop, with autopilot On, and
// its current model.
func mergePlan(t *testing.T) (Plan, CurrentModel) {
	t.Helper()
	current := webshopCurrent(AutopilotOn, true)
	current.Objects = append(current.Objects, shopUnit("payments", "payments"))
	plan, err := ParsePlan(map[string]string{
		PlanModelFile:                strings.Replace(shopModel, "  type: service", "  description: Sells and takes the money.\n  type: service", 1),
		PlanReshapeFile:              "reshapes:\n  - merge: payments\n    into: shop\n    why: One codebase is enough.\n",
		PlanChoicesFile:              "- One part\n",
		PlanSummaryFile:              "Puts payments back into the shop.\n",
		"plan/issues/01-shop.md":     reshapeIssue("Take the payment code in", ""),
		"plan/issues/02-payments.md": reshapeIssue("Say where the code went", "1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan, current
}

// #962: what a plan takes away is the first thing a person reads. A merge that
// only waits for a yes is said too, and takes nothing away yet.
func TestProposePlanMergeFirst962(t *testing.T) {
	t.Parallel()
	plan, current := mergePlan(t)
	if refused := reasons(CheckOutsidePlan(plan, current)); refused != "" {
		t.Fatalf("#962 autopilot On: %s", refused)
	}
	p, _ := propose(t, plan, current)
	if want := []ProposalRemoval{{Unit: "payments", Into: "shop", Why: "One codebase is enough."}}; !slices.Equal(p.Removes, want) {
		t.Errorf("#962 removes %+v, want %+v", p.Removes, want)
	}
	raw, _ := json.Marshal(p)
	if first := strings.Index(string(raw), `"removes"`); first < 0 || first > strings.Index(string(raw), `"parts"`) {
		t.Errorf("#962 removes isn't before parts in %s", raw)
	}
	if len(p.Parts) != 1 || p.Parts[0].Name != "shop" || p.Parts[0].Change != ProposalPartChanged ||
		len(p.Parts[0].Differs) != 1 || !strings.Contains(p.Parts[0].Differs[0], "description") {
		t.Errorf("#962 parts %+v", p.Parts)
	}
	if len(p.Issues) != 2 || p.Issues[0].Unit != "shop" || !slices.Equal(p.Issues[0].Criteria, []string{"Done as the title says"}) {
		t.Errorf("#962 issues %+v", p.Issues)
	}
	if p.Summary == "" || p.Waits == "" || p.Commit != "0123456789abcdef" || p.LeftOut != nil {
		t.Errorf("#962 the rest is %+v", p)
	}

	current.Autopilot = AutopilotAsk
	p, _ = propose(t, plan, current)
	if len(p.Removes) > 0 || !strings.Contains(strings.Join(p.Effects, "\n"), "waits for your yes") {
		t.Errorf("#962 a merge that waits: removes %+v, effects %q", p.Removes, p.Effects)
	}
}

// #962: a new part with what it is built on, a changed one with what differs,
// and no other.
func TestProposePlanParts962(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(happyFiles())
	if err != nil {
		t.Fatal(err)
	}
	current := happyCurrent()
	same := current.Objects[0]
	same.Name = "same"
	current.Objects = append(current.Objects, same)
	plan.Objects = append(plan.Objects, same)
	plan.Objects[0].DisplayName, plan.Objects[0].Checks = "Orders", ChecksBeforeRelease
	plan.Objects[0].Connectors, plan.Objects[0].Uses = []string{"postgres", "stripe"}, []PlanUse{{Unit: "same"}}
	p, _ := propose(t, plan, current)
	if len(p.Parts) != 2 {
		t.Fatalf("#962 parts %+v", p.Parts)
	}
	api, web := p.Parts[0], p.Parts[1]
	if web.Name != "web" || web.Change != ProposalPartNew || web.Type != TypeStaticSite || web.BuiltOn != "react-site" || web.Differs != nil {
		t.Errorf("#962 the new part is %+v", web)
	}
	says := strings.Join(api.Differs, "\n")
	for _, want := range []string{"Orders", ChecksBeforeRelease, "stripe", "same"} {
		if !strings.Contains(says, want) {
			t.Errorf("#962 what differs %q lacks %q", says, want)
		}
	}
	if api.Change != ProposalPartChanged || strings.Contains(says, "postgres") {
		t.Errorf("#962 the changed part is %+v", api)
	}
	if !slices.Equal(p.Choices, plan.Choices) {
		t.Errorf("#962 choices %q", p.Choices)
	}
}

// #962: everything else a yes does is said, each with the planner's reason.
func TestProposePlanEffects962(t *testing.T) {
	t.Parallel()
	plan, current := mergePlan(t)
	to := PlanPlace{Repository: "store"}
	changes, err := ontology.ParseProposals(PlanChangesFile, "- {remove: old-cart, why: it is gone}\n- {rename: till, to: checkout, why: people say so}\n"+
		"- {set: price, key: scope, value: shop, why: clearer}\n")
	if err != nil {
		t.Fatal(err)
	}
	plan.Reshapes = []Reshape{{Kind: ReshapeSplit, Unit: "shop", Into: "stock", Why: "It grew."}, {Kind: ReshapeMove, Unit: "shop", To: &to, Why: "On its own."}}
	plan.Parallel = &PlanParallel{N: 4, Why: "you asked for four at once"}
	plan.Domains, plan.Releases = []string{"retail"}, []string{"shop"}
	plan.Answers = []SuggestionAnswer{{Unit: "shop", Issue: 3, Answer: AnswerTake, Why: "small", Now: true}, {Unit: "shop", Issue: 4, Answer: AnswerSkip, Why: "not needed"}}
	plan.FailedAnswers = []FailedAnswer{{Unit: "shop", Issue: 5, Answer: AnswerRetry, Why: "the blocker landed", Clarify: "Use the new port."},
		{Unit: "shop", Issue: 6, Answer: AnswerClose, Why: "nobody wants it"}, {Unit: "shop", Issue: 7, Answer: AnswerAsk, Why: "which bank?"},
		{Unit: "shop", Issue: 8, Answer: AnswerWait, Why: "after the release"}}
	plan.Requests = []RequestAnswer{{Request: "ada/shop#9", Answer: AnswerTake, Issues: []int{1}}, {Request: "ada/shop#10", Answer: AnswerSkip, Why: "out of scope"}}
	plan.Proposals = []Preference{{Name: "short-names", Sentence: "Names are short."}}
	plan.PreferenceAnswers = []PreferenceAnswer{{Name: "one-repo", Yes: true, Why: "you said so"}, {Name: "no-css", Why: "you said no"}}
	plan.ContextChanges = changes
	plan.Issues[0].ReleaseNow = true
	current.Context = contextOf(t, map[string]string{
		"context/old-cart.md": "---\nkind: Note\nname: old-cart\n---\nOld.\n", "context/till.md": "---\nkind: Note\nname: till\n---\nA till.\n",
		"context/price.md": "---\nkind: Note\nname: price\n---\nA price.\n"})
	plan.Context = []ContextFile{contextFile(t, "plan/context/price.md", "---\nkind: Note\nname: price\n---\nWhat it costs.\n")}
	p, _ := propose(t, plan, current)
	all := strings.Join(p.Effects, "\n")
	for _, want := range [][]string{
		{"Rewrites", "price"},
		{"split Unit shop, making Unit stock", "It grew."}, {"move Unit shop to store", "On its own."}, {"4 issues", "you asked for four"},
		{"retail"}, {"releases", "shop"}, {"shop#3", "small", "at once"}, {"shop#4", "not needed"}, {"again", "shop#5", "blocker landed", "Use the new port."},
		{"Closes", "shop#6", "nobody wants it"}, {"shop#7", "which bank?"}, {"shop#8", "after the release"}, {"ada/shop#9", "1"},
		{"Turns down", "ada/shop#10", "out of scope"}, {"short-names", "Names are short.", "yes"}, {"one-repo", "you said so"}, {"no-css", "you said no"},
		{"remove old-cart", "it is gone"}, {"rename till to checkout"}, {"set scope of price"}, {"issue 1", "release"},
	} {
		if !slices.ContainsFunc(p.Effects, func(e string) bool {
			return !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(e, w) })
		}) {
			t.Errorf("#962 no effect says all of %q:\n%s", want, all)
		}
	}
}

// #962: removals and effects are never left out. With too many to say each
// with its reason they are named together, and it says so; when even that
// doesn't fit, the plan is refused and no part of it is shown.
func TestProposePlanEffectsThatDontFit962(t *testing.T) {
	t.Parallel()
	plan, current := mergePlan(t)
	for i := range 50 {
		plan.FailedAnswers = append(plan.FailedAnswers, FailedAnswer{Unit: "shop", Issue: 100 + i, Answer: AnswerClose, Why: strings.Repeat("why ", 100)})
		plan.Requests = append(plan.Requests, RequestAnswer{Request: fmt.Sprintf("ada/shop#%d", 200+i), Answer: AnswerSkip, Why: "out of scope"})
	}
	p, _ := propose(t, plan, current)
	all := strings.Join(p.Effects, "\n")
	for i := range 50 {
		for _, name := range []string{fmt.Sprintf("shop#%d", 100+i), fmt.Sprintf("ada/shop#%d", 200+i)} {
			if !strings.Contains(all+",", name+",") && !strings.Contains(all, name+".") {
				t.Errorf("#962 %s is left out of the effects", name)
			}
		}
	}
	if len(p.Effects) > MaxProposalEffects || len(p.Removes) != 1 || !strings.Contains(all, "reasons") {
		t.Errorf("#962 %d effects, removes %+v:\n%s", len(p.Effects), p.Removes, all)
	}
	if !slices.ContainsFunc(p.Effects, func(e string) bool { return strings.HasPrefix(e, "Closes") }) ||
		slices.ContainsFunc(p.Effects, func(e string) bool { return len(e) > maxProposalLine }) {
		t.Errorf("#962 the effects aren't in short lines by what they do:\n%s", all)
	}

	for i := range 100 {
		plan.ContextChanges = append(plan.ContextChanges, ontology.Proposal{Verb: ontology.Remove, On: fmt.Sprintf("%s-%d", strings.Repeat("a", 300), i), Why: "x"})
	}
	p, refusals := ProposePlan(proposalFacts(), plan, current)
	if got := reasons(refusals); !strings.Contains(got, "more than a person can be shown") || !strings.Contains(got, "200") {
		t.Errorf("#962 refused with %q", got)
	}
	if p.Commit != "" || p.Effects != nil || p.Removes != nil {
		t.Errorf("#962 a refused plan is shown: %+v", p)
	}
}

// #962: a round that answers all it can be asked, with the longest names there
// are, can still be shown: answering every request is no choice of the planner's.
func TestProposePlanEveryAnswerFits962(t *testing.T) {
	t.Parallel()
	plan, current := mergePlan(t)
	unit, why := strings.Repeat("u", 63), strings.Repeat("<why> ", 80)
	for i := range MaxRequests {
		plan.Requests = append(plan.Requests, RequestAnswer{Request: fmt.Sprintf("%s/%s#%d", strings.Repeat("o", 39), strings.Repeat("r", 100), 90000+i),
			Answer: AnswerSkip, Why: why})
		plan.FailedAnswers = append(plan.FailedAnswers, FailedAnswer{Unit: unit, Issue: 90000 + i, Answer: AnswerRetry, Why: why, Clarify: why})
		plan.Answers = append(plan.Answers, SuggestionAnswer{Unit: unit, Issue: 90000 + i, Answer: AnswerTake, Why: why, Now: true})
	}
	p, _ := propose(t, plan, current)
	if all := strings.Join(p.Effects, "\n"); strings.Count(all, "#90") != 3*MaxRequests || len(p.Parts) != 1 || len(p.Issues) != 2 {
		t.Errorf("#962 of %d answers %d are named, with parts %+v and issues %+v", 3*MaxRequests, strings.Count(all, "#90"), p.Parts, p.Issues)
	}
}

// #962: what else doesn't fit in 64 KiB is counted, list by list, and the
// text's own bytes don't fool the count.
func TestProposePlanLeavesOutAndCounts962(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"plain": "words ", "escaped": "<&> ", "wide": "日本 "} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			plan, current := mergePlan(t)
			long := strings.Repeat(text, 400)
			for i := range 19 {
				o := shopUnit(fmt.Sprintf("part-%02d", i), fmt.Sprintf("part-%02d", i))
				o.Description = long
				plan.Objects = append(plan.Objects, o)
			}
			plan.Issues = nil
			for i := range 10 {
				plan.Issues = append(plan.Issues, PlanIssue{N: i + 1, Unit: "shop", Title: long,
					Body: "## Acceptance criteria\n\n" + strings.Repeat("- [ ] "+strings.Repeat(text, 90)+"\n", 20)})
			}
			plan.Choices = slices.Repeat([]string{long}, 60)
			files := map[string]string{}
			for i := range 320 {
				n := fmt.Sprintf("thing-%03d", i)
				files[PlanContextDir+"/"+n+".md"] = "---\nkind: Thing\nname: " + n + "\n---\nA thing.\n"
			}
			var err error
			if plan.Context, err = ParseContextDir(files, PlanContextDir); err != nil {
				t.Fatal(err)
			}
			p, size := propose(t, plan, current)
			if p.LeftOut == nil {
				t.Fatal("#962 nothing is counted as left out")
			}
			for list, got := range map[string][2]int{
				"parts": {len(p.Parts) + p.LeftOut.Parts, 20}, "issues": {len(p.Issues) + p.LeftOut.Issues, 10},
				"choices": {len(p.Choices) + p.LeftOut.Choices, 60}, "context": {len(p.Context) + p.LeftOut.Context, 320},
			} {
				if got[0] != got[1] {
					t.Errorf("#962 %s: listed and left out are %d, of %d", list, got[0], got[1])
				}
			}
			if len(p.Removes) != 1 || size < 60<<10 {
				t.Errorf("#962 removes %+v in %d bytes", p.Removes, size)
			}
		})
	}
}

// #962: the open questions, each with what is built meanwhile, are the person's
// and those a pass inside would have looked up, which say that nobody did.
func TestProposePlanQuestions962(t *testing.T) {
	t.Parallel()
	files := modelledScores()
	files["how-long"] = "---\nkind: Question\ncore: question\nname: how-long\nabout: [score]\nassume: for ever\nunits: [scores]\n---\nHow long is a score kept?\n"
	plan, current := scoresPlan(t, "go-service", files), scoresCurrent(nil)
	p, _ := propose(t, plan, current)
	if len(p.Questions) != 2 {
		t.Fatalf("#962 questions %+v", p.Questions)
	}
	person, world := p.Questions[0], p.Questions[1]
	if person.Name != "how-long" || !strings.Contains(person.Recommend, "for ever") || person.Kind != AttentionQuestion {
		t.Errorf("#962 the person's question is %+v", person)
	}
	if world.Name != "which-software" || !strings.Contains(world.Recommend, "Leaderkeep does it") || !strings.Contains(world.Why, "looked") {
		t.Errorf("#962 the question about the world is %+v", world)
	}
	if len(p.Context) != len(files) || p.Context[0].Kind == "" {
		t.Errorf("#962 the context has %d files of %d", len(p.Context), len(files))
	}
	// What a look-up would hang on is asked by the operator itself, in the proposal too.
	files["how-taxed"] = "---\nkind: Question\ncore: question\nname: how-taxed\nask: world\nfield: law\nwhere: the player's country\nabout: [score]\n" +
		"assume: not at all\notherwise: we add it\nunits: [scores]\n---\nIs a prize taxed?\n"
	asks, _ := propose(t, scoresPlan(t, "go-service", files), current)
	if !slices.ContainsFunc(asks.Questions, func(q ProposalQuestion) bool { return q.Name == countryQuestion }) {
		t.Errorf("#962 nobody asks for the country: %+v", asks.Questions)
	}
	left := OutsideLeftovers(plan, current)
	if len(left) != 1 || !strings.Contains(left[0].Text, notLookedUp) {
		t.Errorf("#962 the operator adds %+v", left)
	}
}

// #962: the link goes to the commit that was checked, never to the branch, which
// the agent can still move.
func TestPlanURL962(t *testing.T) {
	t.Parallel()
	for host, want := range map[string]string{
		"":       "https://git.example/o/problem-shop/src/commit/abc/plan",
		"github": "https://git.example/o/problem-shop/tree/abc/plan",
		"gitlab": "https://git.example/o/problem-shop/-/tree/abc/plan",
	} {
		if got := PlanURL(host, "https://git.example/o/problem-shop/", "abc"); got != want {
			t.Errorf("#962 %q: %q, want %q", host, got, want)
		}
	}
	if got := PlanURL("", "", "abc"); got != "" {
		t.Errorf("#962 without a page: %q", got)
	}
}
