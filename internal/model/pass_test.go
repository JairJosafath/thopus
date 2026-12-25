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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// TestNextPassStepStopsAfterThree809 has agents that always find something: every
// step leaves gaps, questions and findings and changes files.
func TestNextPassStepStopsAfterThree809(t *testing.T) {
	t.Parallel()
	f := PassFacts{Typed: true, Gaps: 9, Lookups: 9, Items: 9, Wrong: 9}
	var steps []PassStep
	for range 100 {
		step, over := NextPassStep(f)
		if step == "" {
			if over != "three passes are the most" {
				t.Errorf("the passes end because %q", over)
			}
			break
		}
		steps = append(steps, step)
		f.Done = append(f.Done, PassStepDone{Step: step, Closed: 1, Changed: true})
	}
	if want := []PassStep{StepClose, StepLookUp, StepRead, StepAsk, StepReadAgain, StepCorrect}; !slices.Equal(steps, want) {
		t.Errorf("the steps are %v, want %v and then nothing", steps, want)
	}
	if last := PassOf(steps[len(steps)-1]); last != MaxPasses || MaxPasses != 3 {
		t.Errorf("the last step is of pass %d of %d", last, MaxPasses)
	}
}

func TestNextPassStep809(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		f    PassFacts
		want PassStep
		over string
	}{
		{"a tiny idea without a typed file", PassFacts{}, "", "the plan writes no typed file"},
		{"gaps come first", PassFacts{Typed: true, Gaps: 1}, StepClose, ""},
		{"no gaps, so it is read", PassFacts{Typed: true}, StepRead, ""},
		{"a question for the world, before the reading", PassFacts{Typed: true, Lookups: 1}, StepLookUp, ""},
		{"the first pass closed nothing", PassFacts{Typed: true, Gaps: 4, Done: []PassStepDone{{Step: StepClose}}}, "", "the first pass closed nothing"},
		{"it closed some, and what is left isn't asked again", PassFacts{Typed: true, Gaps: 3, Done: []PassStepDone{{Step: StepClose, Closed: 1}}}, StepRead, ""},
		{"found something", PassFacts{Typed: true, Items: 1, Done: []PassStepDone{{Step: StepRead}}}, StepAsk, ""},
		{"found nothing", PassFacts{Typed: true, Done: []PassStepDone{{Step: StepRead}}}, "", "the reader found nothing a builder would trip over"},
		{"the last pass changed files, so they are read", PassFacts{Typed: true, Done: []PassStepDone{{Step: StepAsk, Changed: true}}}, StepReadAgain, ""},
		{"it changed none", PassFacts{Typed: true, Items: 5, Done: []PassStepDone{{Step: StepAsk}}}, "", "three passes are the most"},
		{"a pass that failed", PassFacts{Typed: true, Items: 5, Done: []PassStepDone{{Step: StepRead, Failed: true}}}, "", "pass 2 failed, so the plan stays as it was before it"},
		{"no money left today", PassFacts{Typed: true, NoMoney: true}, "", "the day's budget is spent"},
	} {
		if step, over := NextPassStep(tc.f); step != tc.want || over != tc.over {
			t.Errorf("%s: NextPassStep() = %q, %q, want %q, %q", tc.name, step, over, tc.want, tc.over)
		}
	}
}

// Every gap can be answered with "ask" or "from outside" instead of a link.
func TestEveryGapHasAWayOutWithoutALink809(t *testing.T) {
	t.Parallel()
	context := contextFiles(t, map[string]string{
		"win":    "kind: Goal\ncore: goal",
		"player": "kind: Actor\ncore: actor",
		"play":   "kind: Step\ncore: action",
		"score":  "kind: Record\ncore: thing\nstates: [new, shown, gone]",
		"round":  "kind: Record\ncore: thing\nlinks: [{to: board, as: kept by}]",
		"save":   "kind: Step\ncore: action\nlinks: [{to: round, as: changes}, {to: game, as: performed by}]",
	})
	units := []ontology.Unit{{Name: "game"}, {Name: "board"}}
	gaps := RoundGaps(nil, context, units)
	if len(gaps) < 6 {
		t.Fatalf("only %d gaps to try: %v", len(gaps), gaps)
	}
	if got := RoundGaps(context, context, units); len(got) != 0 {
		t.Errorf("a round answers for gaps it didn't bring: %v", got)
	}
	prompt := PassPrompt(StepClose, gaps, nil)
	for _, end := range []string{"assume: we guess", "origin: outside\nwhy: not ours"} {
		all := slices.Clone(context)
		for i, g := range gaps {
			if !strings.Contains(prompt, g.About+": ") || !strings.Contains(prompt, "["+g.Key+"]") {
				t.Errorf("the prompt lacks the gap %v", g)
			}
			all = append(all, contextFiles(t, map[string]string{fmt.Sprintf("way-%d", i): fmt.Sprintf(
				"kind: Question\ncore: question\nabout: [%q]\ncloses: [%q]\n%s", g.About, g.Key, end)})...)
		}
		if _, errs := ontology.OpenFiles(contextTexts(all), units); len(errs) > 0 {
			t.Fatalf("with %q: %v", end, errs)
		}
		if left := RoundGaps(nil, all, units); len(left) != 0 {
			t.Errorf("with %q these stay open: %v", end, left)
		}
	}
}

// The fresh reader knows neither the idea nor what earlier passes said.
func TestReaderSeesOnlyTheFiles809(t *testing.T) {
	t.Parallel()
	context := append(gameContext(t), contextFiles(t, map[string]string{"why-we-do-this": "kind: Decision"})...)
	context[len(context)-1].Text += "The person wrote: A SMALL GAME WITH SCORES.\n"
	units := []ontology.Unit{{Name: "game", Uses: []string{"board"}}, {Name: "board"}}
	text := ReaderPrompt(ReaderText(context, units, nil))
	for _, f := range gameContext(t) {
		if !strings.Contains(text, strings.TrimSpace(f.Text)) {
			t.Errorf("the reader doesn't get %s", f.Name)
		}
	}
	if !strings.Contains(text, "- game, which uses board\n") {
		t.Error("the reader doesn't get the Units")
	}
	for _, not := range []string{"SMALL GAME", "why-we-do-this", "were just changed", ProblemFile, PlanDir + "/", "gaps"} {
		if strings.Contains(text, not) {
			t.Errorf("the reader gets %q", not)
		}
	}
	again := ReaderText(context, units, []string{"erase", "score"})
	if !strings.Contains(again, "These files were just changed: erase, score.") {
		t.Errorf("the second reading isn't told where to look:\n%s", again)
	}
}

func TestReaderGuideExample809(t *testing.T) {
	t.Parallel()
	_, rest, ok := strings.Cut(ReaderGuide(), "```json "+FindingsFile+"\n")
	example, _, closed := strings.Cut(rest, "\n```")
	if !ok || !closed {
		t.Fatal("the reader's guide shows no " + FindingsFile)
	}
	units := []ontology.Unit{{Name: "shop"}}
	context := contextFiles(t, map[string]string{
		"loaf":               "kind: Record\ncore: thing",
		"reserve-bread":      "kind: Step\ncore: action\nlinks: [{to: loaf, as: changes}]",
		"only-what-is-baked": "kind: Rule\ncore: rule\nabout: [loaf]",
	})
	r, dropped, err := ParseFindings(example, context, units)
	if err != nil || len(dropped) > 0 || len(r.Findings) != 1 || len(r.Findings[0].Places) != 3 {
		t.Fatalf("ParseFindings(the example) = %+v, %v, %v", r, dropped, err)
	}
	unsaid := make([]string, 0, len(tellKeys))
	for _, k := range r.Unsaid() {
		unsaid = append(unsaid, k.Key)
		if !strings.Contains(ReaderGuide(), "- `"+k.Key+"`: ") {
			t.Errorf("the guide doesn't say what %s is", k.Key)
		}
	}
	if !slices.Equal(unsaid, []string{"cost", "place", "address"}) {
		t.Errorf("unsaid are %v", unsaid)
	}
	text, err := WriteFindings(r)
	if err != nil {
		t.Fatal(err)
	}
	if again, _, err := ParseFindings(text, context, units); err != nil || again.Findings[0].Story != r.Findings[0].Story {
		t.Errorf("what WriteFindings writes reads as %+v, %v", again, err)
	}
}

func TestParseFindings809(t *testing.T) {
	t.Parallel()
	const told = `{"told": {"what": "a game"}, "findings": [`
	finding := func(places, kind, story, change string) string {
		return fmt.Sprintf(`{"places": [%s], "kind": %q, "story": %q, "change": %q}`, places, kind, story, change)
	}
	good := finding(`"context/score.md", "erase/changes/score", "nowhere"`, "wrong", "Ann: gone", "Keep it")
	for _, tc := range []struct{ name, text, dropped, err string }{
		{name: "good", text: told + good + "]}"},
		{name: "none", text: told + "]}"},
		{name: "no place there is", text: told + good + "," + finding(`"nowhere"`, "wrong", "s", "c") + "]}", dropped: "finding 2: it names no file, link or part there is: nowhere"},
		{name: "no story", text: told + good + "," + finding(`"score"`, "wrong", " ", "c") + "]}", dropped: "it has no story"},
		{name: "no change", text: told + good + "," + finding(`"score"`, "missing", "s", "") + "]}", dropped: "it has no change"},
		{name: "a kind of its own", text: told + good + "," + finding(`"score"`, "ugly", "s", "c") + "]}", dropped: `kind "ugly" is none of`},
		{name: "one too many", text: told + strings.Repeat(good+",", MaxFindings) + good + "]}", dropped: "only the first 25 count"},
		{name: "none of any use", text: told + finding(`"nowhere"`, "wrong", "s", "c") + "]}", err: "none of its findings can be used"},
		{name: "no list", text: `{"told": {"what": "a game"}}`, err: "no findings list"},
		{name: "not told", text: `{"findings": []}`, err: "no told"},
		{name: "not JSON", text: "Looks good to me", err: "invalid character"},
	} {
		r, dropped, err := ParseFindings(tc.text, gameContext(t), gameUnits)
		switch {
		case tc.err != "":
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: error %v, want %q", tc.name, err, tc.err)
			}
		case err != nil || tc.dropped == "" && len(dropped) > 0 || !strings.Contains(RefusalText(dropped), tc.dropped):
			t.Errorf("%s: dropped %v, %v, want %q", tc.name, dropped, err, tc.dropped)
		case tc.name != "none" && !slices.Equal(r.Findings[0].Places, []string{"score", "erase/changes/score"}):
			t.Errorf("%s: places %v", tc.name, r.Findings[0].Places)
		}
	}
}

func TestCheckPassAnswers809(t *testing.T) {
	t.Parallel()
	items := PassItems(Reading{Told: map[string]string{"what": "a game", "people": "ten friends", "place": "unsaid.", "address": "a page"},
		Findings: []Finding{{Places: []string{"score"}, Kind: "wrong", Story: "s", Change: "c"}}},
		[]LookupRefusal{{"law", "no good source"}})
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	if !slices.Equal(ids, []string{"1", "cost", "place", "lookup law"}) {
		t.Fatalf("PassItems() are %v", ids)
	}
	const rest = `
- {to: cost, did: asked, question: name}
- {to: place, did: outside, why: the host decides}
- {to: lookup law, did: no, why: we ask nobody}`
	plans := PassPlans{Units: gameUnits, Context: gameContext(t), Brought: []string{"law", "limits", "name"},
		Before: map[string]string{"plan/context/score.md": "a", "plan/issues/01-game.md": "a", "plan/choices.md": "a"},
		After:  map[string]string{"plan/context/score.md": "b", "plan/issues/01-game.md": "b", "plan/choices.md": "a"}}
	for _, tc := range []struct{ name, answers, want string }{
		{"fixed in the issue too", `- {to: "1", did: fixed, in: [plan/context/score.md, plan/issues/01-game.md]}` + rest, ""},
		{"fixed, and why no issue", `- {to: "1", did: fixed, in: [plan/context/score.md], why: a later round builds it}` + rest, ""},
		{"no issue and no why", `- {to: "1", did: fixed, in: [plan/context/score.md]}` + rest, "changes no issue, and a builder follows the issue"},
		{"nothing changed", `- {to: "1", did: fixed, in: [plan/choices.md]}` + rest, "which is as it was before"},
		{"outside the plan", `- {to: "1", did: fixed, in: [README.md]}` + rest, "name files of plan/"},
		{"no files", `- {to: "1", did: fixed}` + rest, "with no in:"},
		{"left out", strings.TrimSpace(rest), "1: has no answer"},
		{"twice", `- {to: cost, did: no, why: w}` + rest, "cost: is answered twice"},
		{"made up", `- {to: "9", did: no, why: w}` + rest, "9: nothing was found by that name"},
		{"no why", `- {to: "1", did: no}` + rest, "says no without a why"},
		{"asked nowhere", `- {to: "1", did: asked, question: score}` + rest, "is no open question"},
		{"another word", `- {to: "1", did: later}` + rest, `did: "later" is none of`},
	} {
		answers, err := ParsePassAnswers(tc.answers)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := RefusalText(CheckPassAnswers(items, answers, plans))
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: refused %q, want %q", tc.name, got, tc.want)
		}
	}
	for i := range MaxQuestions {
		name := fmt.Sprintf("more-%d", i)
		plans.Context = append(plans.Context, contextFiles(t, map[string]string{name: "kind: Q\ncore: question\nassume: a\nabout: [score]"})...)
		plans.Brought = append(plans.Brought, name)
	}
	if got := RefusalText(CheckPassAnswers(nil, nil, plans)); !strings.Contains(got, "leaves 8 questions for the person") {
		t.Errorf("a long list of questions is refused with %q", got)
	}
	prompt := PassPrompt(StepAsk, nil, items)
	for _, want := range []string{"# Pass 3 of at most 3", "- **1**: wrong, in score. s Proposed: c", "- **cost**: ", "at most 7 for the person", "- **lookup law**: "} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}

// Whatever place a finding names in the real example, it becomes a question that
// is right in form, on an assumption, in the slice of the Units it concerns.
func TestLeftoverQuestions809(t *testing.T) {
	t.Parallel()
	context, units := depositExample(t)
	graph := contextGraph(context, units)
	all, err := graph.Find(ontology.Query{})
	if err != nil {
		t.Fatal(err)
	}
	findings := make([]Finding, 0, len(all))
	for _, it := range all {
		findings = append(findings, Finding{Places: []string{it.ID}, Kind: "wrong", Story: "It goes: wrong # here", Change: "- do: [it"})
	}
	left := LeftoverQuestions(context, units, findings, 4)
	if len(left) != len(findings) || left[0].Name != "read-4-1" {
		t.Fatalf("%d findings left %d questions", len(findings), len(left))
	}
	outcome := ontology.Plan(contextTexts(context), units, contextAsk(left, nil))
	if len(outcome.Broken) > 0 || len(outcome.NewGaps) > 0 && slices.ContainsFunc(outcome.NewGaps, func(g ontology.Gap) bool { return g.Sort == ontology.SortGap }) {
		t.Errorf("the questions break the context: %v, %v", outcome.Broken, outcome.NewGaps)
	}
	for _, q := range left {
		if len(q.Units) == 0 {
			t.Errorf("%s reaches no Unit", q.Name)
		}
	}
	one := LeftoverQuestions(context, units, []Finding{{Places: []string{"write-the-letter"}, Kind: "missing", Story: "s", Change: "c"}}, 1)
	if !slices.Contains(one[0].Units, "letter-writer") || len(one[0].Units) == len(units) {
		t.Errorf("a finding on the letter concerns %v", one[0].Units)
	}
	asked, waiting := QuestionsForPerson(append(slices.Clone(left), context...), units)
	if len(asked) != MaxQuestions || waiting <= MaxQuestions || strings.HasPrefix(asked[0].Name, leftoverPrefix) ||
		!strings.HasPrefix(asked[0].Recommend, "We go on with: ") || asked[0].Kind != AttentionQuestion {
		t.Errorf("the person is asked %d of %d, first %+v", len(asked), waiting, asked[0])
	}
}

// depositExample is the example the fresh reader is measured on.
func depositExample(t *testing.T) ([]ContextFile, []ontology.Unit) {
	t.Helper()
	paths, err := filepath.Glob("../../hack/reader/deposit/context/*.md")
	if err != nil || len(paths) == 0 {
		t.Fatal("no example", err)
	}
	files := map[string]string{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[ContextDir+"/"+filepath.Base(p)] = string(raw)
	}
	context, err := ParseContextDir(files, ContextDir)
	if err != nil {
		t.Fatal(err)
	}
	return context, []ontology.Unit{{Name: "case-app", Uses: []string{"rules-checker", "letter-writer"}}, {Name: "rules-checker"},
		{Name: "letter-writer", Uses: []string{"case-app"}}}
}

// What an expert answered is in the plan the round applies, wherever the file is.
func TestFoldLookups809(t *testing.T) {
	t.Parallel()
	all := gameContext(t)
	var main, round []ContextFile
	files := map[string]string{"plan/choices.md": "- a\n", PlanChangesFile: "- {set: score, key: text, value: What a player gets., why: clearer}\n"}
	for _, f := range all {
		if f.Name == "law" || f.Name == "erase" {
			f.Path = PlanContextDir + "/" + f.Name + ".md"
			files[f.Path] = f.Text
			round = append(round, f)
			continue
		}
		main = append(main, f)
	}
	before, refusals := ContextAfter(main, round, proposals(t, files[PlanChangesFile]))
	if len(refusals) > 0 {
		t.Fatal(refusals)
	}
	month := contextFiles(t, map[string]string{"a-month": "kind: Rule\ncore: rule\nabout: [score]"})
	after, applied, refused := ApplyLookups(before, gameUnits, []Lookup{{Question: "law"}}, []LookupAnswer{{Question: "law", Files: month,
		Changes: proposals(t, "- {set: law, key: answer, value: a month, why: w}\n- {set: score, key: states, value: [shown, gone, old], why: w}\n- {link: erase, to: score, as: reads, why: w}")}})
	if len(refused) > 0 {
		t.Fatal(refused)
	}
	folded, err := FoldLookups(files, after, applied, []LookupRefusal{{"limits", "no source"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(folded[PlanLookupsFile], "no source") {
		t.Errorf("the last pass isn't told what was left out: %v", folded[PlanLookupsFile])
	}
	plan := Plan{}
	if err := parsePlanContextAndPreferences(folded, &plan); err != nil {
		t.Fatal(err)
	}
	got, refusals := ContextAfter(main, plan.Context, plan.ContextChanges)
	if len(refusals) > 0 {
		t.Fatal(refusals)
	}
	for _, f := range after {
		if text := contextFileNamed(got, f.Name).Text; text != f.Text {
			t.Errorf("%s comes out as\n%s\nwant\n%s", f.Name, text, f.Text)
		}
	}
	if len(got) != len(after) || folded["plan/choices.md"] != "- a\n" || files[PlanContextDir+"/a-month.md"] != "" {
		t.Errorf("%d files come out, want %d, with the rest of the plan as it was", len(got), len(after))
	}
}

func TestChangedTyped809(t *testing.T) {
	t.Parallel()
	before := gameContext(t)
	after := append(slices.Clone(before[1:]), contextFiles(t, map[string]string{"a-note": "kind: Note", "win": "kind: Goal\ncore: goal"})...)
	after[0].Text += "More.\n"
	if got := ChangedTyped(before, after); !slices.Equal(got, []string{after[0].Name, "win"}) && !slices.Equal(got, []string{"win", after[0].Name}) {
		t.Errorf("ChangedTyped() = %v, want %s and win", got, after[0].Name)
	}
}

// TestReadPassStateLeavesMainsMistakes809: what main had wrong already stops no
// pass, and what the round brings wrong does.
func TestReadPassStateLeavesMainsMistakes809(t *testing.T) {
	t.Parallel()
	const old = "---\nname: old\nkind: Record\ncore: thing\nlinks: [{to: nowhere, as: part-of}]\n---\nOld.\n"
	files := map[string]string{
		PlanModelFile:              "",
		PlanChoicesFile:            "- Keep it\n",
		"context/old.md":           old,
		"plan/context/a-record.md": "---\nname: a-record\nkind: Record\ncore: thing\n---\nNew.\n",
	}
	state, err := ReadPassState(files)
	if err != nil {
		t.Fatalf("main's own mistake stops the pass: %v", err)
	}
	if got := state.Changed(); !slices.Equal(got, []string{"a-record"}) {
		t.Errorf("the round changes %v", got)
	}
	files["plan/context/a-record.md"] = strings.Replace(old, "name: old", "name: a-record", 1)
	if _, err := ReadPassState(files); err == nil || !strings.Contains(err.Error(), "a-record.md") || strings.Contains(err.Error(), "old.md") {
		t.Errorf("a mistake the round brings: %v", err)
	}
}

// In the first plans with passes (#820) the last pass "fixed" all 54 findings
// and refused none, the typed files grew three to six times, and three of the
// four wrong facts were sentences it wrote.
func TestLastPassAddsLittleAndPlaysItThrough820(t *testing.T) {
	t.Parallel()
	prompt := strings.Join(strings.Fields(PassPrompt(StepAsk, nil, nil)), " ")
	for _, want := range []string{
		"Fix it with the least that settles it",
		"Play what you added through",
		"each `ok:` and `no:` example against every rule and state it touches",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the last pass isn't told %q", want)
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(ReaderGuide()), " "), "No weekday next to a date") {
		t.Error("the reader may still make up a weekday for a date")
	}
}

// A sentence the last reading finds wrong stays in its file, next to the
// question that says otherwise (#820), so the question says which one holds.
func TestLeftoverQuestionWinsOverTheFile820(t *testing.T) {
	t.Parallel()
	context, units := depositExample(t)
	find := func(kind string) string {
		left := LeftoverQuestions(context, units, []Finding{{Places: []string{"write-the-letter"}, Kind: kind, Story: "s", Change: "c"}}, 1)
		return left[0].Text
	}
	const holds = "Where a file it is about says otherwise, that file is wrong and `assume` holds."
	if text := find("wrong"); !strings.Contains(text, holds) {
		t.Errorf("the question doesn't say what holds:\n%s", text)
	}
	if text := find("missing"); strings.Contains(text, holds) {
		t.Errorf("nothing is wrong, and the question says so:\n%s", text)
	}
}
