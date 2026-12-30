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
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The scores of #812's game as an idea with rules, people and things of its
// own, whose part says what is done with software that exists (#925).
const noScoresAnswer = "Name in assumes a question with ask: world"

func modelledScores() map[string]string {
	box := func(name, core, more string) string {
		return "---\nkind: Note\ncore: " + core + "\nname: " + name + "\nunits: [scores]\n" + more + "---\nThe " + name + ".\n"
	}
	return map[string]string{
		"be-best": box("be-best", "goal", ""), "player": box("player", "actor", ""), "score": box("score", "thing", ""),
		"send": box("send", "action", "links: [{to: score, as: changes}]\n"),
		"which-software": "---\nkind: Question\ncore: question\nname: which-software\nask: world\nabout: [scores]\ndecides: [unit scores]\n" +
			"assume: Leaderkeep does it\notherwise: we write it\nwhole: true\nunits: [scores]\n---\nWhich free software keeps the best scores of a game?\n",
		"scores-software": choiceText("scores-software", "software scores", "built on Leaderkeep", "a table of our own: more to keep",
			"assumes: [which-software]"),
	}
}

// found is what the look-up brings on which-software.
func found(name, claim, quote string) string {
	return "---\nkind: Fact\ncore: fact\nname: " + name + "\nstanding: checked\nabout: [which-software]\nquote: \"" + quote +
		"\"\nsource: https://leaderkeep.example/" + name + "\ndate: \"2026-12-30\"\nwhere: anywhere\n---\n" + claim + "\n"
}

func lookedUp(files map[string]string) map[string]string {
	out := maps.Clone(files)
	out["which-software"] = strings.Replace(out["which-software"], "whole: true", "whole: true\nanswer: Leaderkeep keeps the best scores.", 1)
	out["which-software-fact"] = found("which-software-fact", "Leaderkeep is under the MIT licence.", "Released under the MIT License")
	out["which-software-fact-2"] = found("which-software-fact-2", "Its latest release is 4.2, of 1 December 2026.", "4.2 - released 2026-12-01")
	return out
}

func checkScores(t *testing.T, files map[string]string, change func(*Plan, *CurrentModel)) string {
	t.Helper()
	plan, current := scoresPlan(t, "go-service", files), scoresCurrent(nil)
	current.Confirmed = plan.Context
	if change != nil {
		change(&plan, &current)
	}
	return reasons(CheckPlan(plan, current))
}

func TestSoftwareThatExists925(t *testing.T) {
	t.Parallel()
	choose := func(files map[string]string, picks string, more ...string) map[string]string {
		out := maps.Clone(files)
		out["scores-software"] = choiceText("scores-software", "software scores", picks, "a table of our own: more to keep", more...)
		return out
	}
	without := func(files map[string]string, name string) map[string]string {
		out := maps.Clone(files)
		delete(out, name)
		return out
	}
	open, looked := modelledScores(), lookedUp(modelledScores())
	onIt, because := "assumes: [which-software]", "because: [which-software]"
	issue := func(about ...string) func(*Plan, *CurrentModel) {
		return func(p *Plan, _ *CurrentModel) {
			p.Issues = []PlanIssue{{File: "plan/issues/01-scores.md", N: 1, Unit: "scores", Title: "Keep the scores", About: about,
				Check: map[bool]string{true: "make check passes"}[len(about) > 0],
				Body:  "Keep them.\n\n## Acceptance criteria\n\n- [ ] The ten best are kept", Labels: []string{"kind/feature"}}}
		}
	}
	const licence, told = "names that licence", "tells of a release or its upkeep"
	for name, tc := range map[string]struct {
		files  map[string]string
		change func(*Plan, *CurrentModel)
		want   string
	}{
		"it will be looked up": {files: open},
		"it was looked up":     {files: choose(looked, "built on Leaderkeep", because)},
		"no choice":            {files: without(open, "scores-software"), want: "nothing says whether software that exists does its work"},
		"a pass is asked for no more": {files: without(open, "scores-software"),
			change: func(_ *Plan, c *CurrentModel) { c.InPasses = true }},
		"nobody is asked to look":     {files: choose(open, "built anew", "because: [score]"), want: noScoresAnswer},
		"the question is no use":      {files: choose(map[string]string{"which-software": strings.Replace(open["which-software"], "otherwise: we write it\n", "", 1)}, "built anew", onIt), want: "otherwise has to say"},
		"the idea quoted for nothing": {files: choose(open, "built anew", "said: see the ten best"), want: noScoresAnswer},
		"the person names it": {files: choose(open, "used Leaderkeep", "said: use Leaderkeep for the scores"),
			change: func(_ *Plan, c *CurrentModel) { c.Said = []string{scoresIdea + " Use Leaderkeep for the scores."} }},
		"the person answers in a prompt": {files: choose(open, "built anew", "said: build it anew"),
			change: func(_ *Plan, c *CurrentModel) { c.Said = append(c.Said, "Build it anew.") }},
		"a licence from memory":        {files: choose(open, "built on Leaderkeep, which is MIT", onIt), want: licence},
		"a kind of licence, too":       {files: choose(open, "built on Leaderkeep, permissively licensed", onIt), want: licence},
		"the licence that was read":    {files: choose(looked, "built on Leaderkeep, under MIT", because)},
		"another licence than read":    {files: choose(looked, "built on Leaderkeep, under Apache-2.0", because), want: licence},
		"upkeep from memory":           {files: choose(open, "built on Leaderkeep, which is actively maintained", onIt), want: told},
		"upkeep that was read":         {files: choose(looked, "built on Leaderkeep, latest release 1 December 2026", because)},
		"a licence in choices.md":      {files: open, change: func(p *Plan, _ *CurrentModel) { p.Choices = []string{"Leaderkeep (BSD-3-Clause)"} }, want: PlanChoicesFile + `: says "BSD"`},
		"a licence in summary.md":      {files: open, change: func(p *Plan, _ *CurrentModel) { p.Summary = "On Leaderkeep, GPLv3." }, want: PlanSummaryFile + `: says "GPL"`},
		"a licence the person asked":   {files: open, change: func(p *Plan, c *CurrentModel) { p.Summary, c.Said = "All of it is MIT.", []string{"Only MIT code."} }},
		"its issue doesn't hear of it": {files: open, change: issue(), want: "reaches no issue of scores"},
		"its issue is about the Unit":  {files: open, change: issue("scores")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkScores(t, tc.files, tc.change)
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("refused with %q, want %q", got, tc.want)
			}
		})
	}
}

// #925: the builder and the reviewer get the choice with the issue.
func TestSoftwareReachesTheIssue925(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name, text := range modelledScores() {
		files[ContextDir+"/"+name+".md"] = text
	}
	reading := ReadContext(ReadContextDir(files, ContextDir), []ontology.Unit{{Name: "scores"}})
	issue, err := reading.CutIssue(PlanIssue{Unit: "scores", About: []string{"scores"}, Check: "make check passes",
		Body: "Keep them.\n\n## Acceptance criteria\n\n- [ ] The ten best are kept"}, "game", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- [ ] Built as `scores-software` below chose", "Chosen: built on Leaderkeep", "Not: a table of our own"} {
		if !strings.Contains(issue.Body, want) {
			t.Errorf("the issue doesn't say %q:\n%s", want, issue.Body)
		}
	}
}

func scoresState(t *testing.T, files map[string]string) PassState {
	t.Helper()
	all := map[string]string{PlanModelFile: strings.TrimPrefix(unitDoc("scores", ""), "---\n"), PlanChoicesFile: "- One service\n",
		PlanSummaryFile: "One service.\n"}
	for name, text := range files {
		all[choiceFile(name)] = text
	}
	state, err := ReadPassState(all)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// #925: the operator asks for the licence and the latest release itself, looks
// up first whether there is anything to build, and has what came back worked in.
func TestSoftwareIsLookedUp925(t *testing.T) {
	t.Parallel()
	files := modelledScores()
	for _, name := range []string{"a", "b", "c"} {
		files[name] = "---\nkind: Question\ncore: question\nname: " + name + "\nask: world\nabout: [score, send]\ndecides: [unit scores]\n" +
			"assume: one\notherwise: two\nunits: [scores]\n---\nHow is " + name + "?\n"
	}
	state := scoresState(t, files)
	lookups := state.Lookups()
	if len(lookups) != MaxLookups || lookups[0].Question != "which-software" {
		t.Errorf("looked up are %+v", lookups)
	}
	for name, want := range map[string]bool{"which-software": true, "a": false} {
		q, err := state.ExpertQuestion(name)
		if err != nil || strings.HasSuffix(q.Ask, softwareAsk) != want || len(q.Ask) > maxExpertAsk {
			t.Errorf("%s is asked as %q, %v", name, q.Ask, err)
		}
		if strings.Contains(q.Ask, "Leaderkeep") {
			t.Errorf("the expert is told what we assume: %q", q.Ask)
		}
	}
	files["which-software"] = strings.Replace(files["which-software"], "Which free", strings.Repeat("Which very ", 40)+"free", 1)
	if _, err := scoresState(t, files).ExpertQuestion("which-software"); err == nil || !strings.Contains(err.Error(), "when a choice about software rests on it") {
		t.Errorf("a question with no room for the rest gives %v", err)
	}

	if items := scoresState(t, modelledScores()).softwareItems(); len(items) > 0 {
		t.Errorf("nothing came back, and there is %v to work in", items)
	}
	looked := lookedUp(modelledScores())
	items := scoresState(t, looked).softwareItems()
	if len(items) != 1 || items[0].ID != "choice scores-software" || !strings.Contains(items[0].Text, "`which-software-fact-2` and `which-software-fact`") ||
		!strings.Contains(items[0].Text, "from `assumes` to `because`") {
		t.Errorf("to work in is %+v", items)
	}
	looked["scores-software"] = strings.Replace(looked["scores-software"], "assumes:", "because:", 1)
	if items := scoresState(t, looked).softwareItems(); len(items) > 0 {
		t.Errorf("it was worked in, and there is still %v", items)
	}
}

// #925: a pass is asked for no choice, so it may not take one away either.
func TestAPassKeepsTheSoftware925(t *testing.T) {
	t.Parallel()
	plan := func(files map[string]string) map[string]string {
		all := map[string]string{PlanModelFile: strings.TrimPrefix(unitDoc("scores", ""), "---\n"), PlanChoicesFile: "- One service\n"}
		for name, text := range files {
			all[choiceFile(name)] = text
		}
		return all
	}
	before, without, again := modelledScores(), modelledScores(), modelledScores()
	delete(without, "scores-software")
	again["scores-software"] = strings.Replace(again["scores-software"], "built on Leaderkeep", "built anew", 1)
	for name, tc := range map[string]struct {
		after map[string]string
		want  string
	}{"it drops it": {without, "not take away what decides the software scores"}, "it chooses again": {again, ""}} {
		got, err := RefusePass(StepClose, plan(before), plan(tc.after))
		if err != nil || tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: refused with %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

// #925: when software that exists does most of it, the person hears that before
// anything is built, once, with only what was read as read.
func TestWholeIsAskedFirst925(t *testing.T) {
	t.Parallel()
	open, looked := scoresState(t, modelledScores()), scoresState(t, lookedUp(modelledScores()))
	small := modelledScores()
	small["which-software"] = strings.Replace(small["which-software"], "whole: true\n", "", 1)
	for _, tc := range []struct {
		name    string
		state   PassState
		next    PassStep
		planned bool
		before  string
		want    bool
	}{
		{"before the reader", looked, StepRead, false, "", true},
		{"when the passes are over", open, "", false, "", true},
		{"after the look-up only", open, StepLookUp, false, "", false},
		{"after the gaps only", open, StepClose, false, "", false},
		{"when it is built already", looked, StepRead, true, "", false},
		{"when it was asked", looked, StepRead, false, looked.WholeAsk(), false},
		{"when a part is all there is", scoresState(t, small), StepRead, false, "", false},
	} {
		if got := tc.state.AsksWhole(tc.next, tc.planned, tc.before); got != tc.want {
			t.Errorf("%s: AsksWhole() = %v", tc.name, got)
		}
	}
	read := looked.NeedsWhole()
	for _, want := range []string{"Leaderkeep is under the MIT licence.", "https://leaderkeep.example/which-software-fact, read on 2026-12-30",
		"scores: built on Leaderkeep", "Add a prompt that says to use it"} {
		if !strings.Contains(read, want) {
			t.Errorf("the person doesn't hear %q: %s", want, read)
		}
	}
	if guess := open.NeedsWhole(); !strings.Contains(guess, "Nobody could check it. The planner believes: Leaderkeep does it. The plan so far") {
		t.Errorf("a guess is told as %q", guess)
	}
	if WholeAskedBefore([]string{"", "Which cluster?"}) != "" || WholeAskedBefore([]string{"Which cluster?", read}) != read {
		t.Error("the round that asked it isn't known by its words")
	}
	for planned, want := range map[bool]bool{false: true, true: false} {
		text := renderProblem(ProblemWorkspace{Problem: "shop", IdeaPlanned: planned, WholeAsked: read})
		if strings.Contains(text, "## What the person was asked") != want {
			t.Errorf("with the idea planned %v, problem.md is:\n%s", planned, text)
		}
	}
}

// #925: the plans recorded before this named no software, and would now have
// to; the tiny idea's stay as they are. The file has three of the plans of
// hack/baseline/results/2026-12-25-1b64ab47f.json, word for word.
func TestRecordedPlansSayNoSoftware925(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "plans-925.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Runs []struct {
			Idea  string
			Files map[string]string
		}
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`Unit/(\S+): is new, and nothing says whether software`)
	want := map[string]int{"countdown": 0, "dig-recorder": 1, "vuln-response": 2}
	seen := map[string]bool{}
	for _, run := range record.Runs {
		plan, err := ParsePlan(run.Files)
		if err != nil {
			t.Fatalf("%s: %v", run.Idea, err)
		}
		all := reasons(CheckPlan(plan, CurrentModel{NewPrompt: true, Confirmed: plan.Context}))
		if got := len(named.FindAllString(all, -1)); got != want[run.Idea] {
			t.Errorf("%s: %d parts have to say it, want %d", run.Idea, got, want[run.Idea])
		}
		if strings.Contains(all, "no checked fact") {
			t.Errorf("%s names a licence or upkeep, which it doesn't:\n%s", run.Idea, all)
		}
		seen[run.Idea] = true
	}
	if len(seen) != len(want) {
		t.Errorf("the record holds %v", slices.Sorted(maps.Keys(seen)))
	}
}
