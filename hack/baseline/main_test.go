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

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestMain lets the test binary stand in for the judge: Claude Code's
// answer, without a model.
func TestMain(m *testing.M) {
	if os.Getenv(envFakePlanner) != "" && !slices.Contains(os.Args, "--json-schema") {
		if err := fakePlanner(); err != nil {
			_, _ = os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		return
	}
	if os.Getenv(envFakeJudge) != "" {
		fakeJudge()
		return
	}
	os.Exit(m.Run())
}

const (
	envFakeJudge = "BASELINE_TEST_JUDGE"
	envJudgeLog  = "BASELINE_TEST_JUDGE_LOG"
)

// fakeJudge says yes to every point, quoting the plan's first choice, and
// finds one wrong fact the plan has and one it hasn't.
func fakeJudge() {
	data, _ := io.ReadAll(os.Stdin)
	prompt := string(data)
	f, err := os.OpenFile(os.Getenv(envJudgeLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = f.WriteString(strings.Join(os.Args[1:], " ") + "\n" + prompt + "\n")
		_ = f.Close()
	}
	_, choices, _ := strings.Cut(prompt, "--- plan/choices.md\n")
	line, _, _ := strings.Cut(choices, "\n")
	var answer any = map[string]any{"questions": []fact{},
		"wrong": []fact{{line, "it is not"}, {"a line nobody wrote", "made up"}}}
	if _, list, ok := strings.Cut(prompt, "# POINTS\n\n"); ok {
		count := strings.Count(strings.TrimSpace(list), "\n") + 1
		points := make([]point, 0, count)
		for n := range count {
			points = append(points, point{N: n + 1, Notes: no, Plan: yes, PlanQuote: line})
		}
		answer = map[string]any{"points": points}
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"total_cost_usd": 0.01, "structured_output": answer})
}

func testRoot() string { return filepath.Join("..", "..") }

func testSetup(t *testing.T) setup {
	t.Helper()
	s, err := readSetup(testRoot())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestNothingRunsWithoutSpend: the cost is said, and nothing is written or called.
func TestNothingRunsWithoutSpend(t *testing.T) {
	t.Setenv("PATH", "") // neither claude nor go can be found, so a call would fail
	out := filepath.Join(t.TempDir(), "r")
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"-root", testRoot(), "-out", out}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"This run makes 22 plans", "Together about $", "Nothing ran and nothing was spent"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, stdout.String())
		}
	}
	if _, err := os.Stat(out + ".json"); !os.IsNotExist(err) {
		t.Errorf("it wrote results: %v", err)
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"more than six at a time": {"-parallel", "7"},
		"spending to nowhere":     {"-spend"},
		"no runs":                 {"-runs", "0"},
		"an argument":             {"now"},
	} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("%s: %v was accepted", name, args)
		}
	}
}

// TestPlannerKeepsItsChecks: a run on a person's machine never skips Claude
// Code's permission checks.
func TestPlannerKeepsItsChecks(t *testing.T) {
	t.Parallel()
	if strings.Contains(plannerCommand, "dangerously") || !strings.Contains(plannerCommand, "--permission-mode auto") {
		t.Errorf("the planner runs as %q", plannerCommand)
	}
}

// TestIdeas holds the ideas to what the scores rest on, and each one's
// workspace to what the planner reads.
func TestIdeas(t *testing.T) {
	t.Parallel()
	ideas, err := loadIdeas(everyIdea)
	if err != nil {
		t.Fatal(err)
	}
	s := testSetup(t)
	seen, tiny, aside, second := map[string]bool{}, 0, 0, 0
	for _, i := range ideas {
		if seen[i.ID] || model.CheckDNSLabel(i.ID) != "" || i.Title == "" || i.Idea == "" || len(i.Expect) < 3 {
			t.Errorf("idea %+v: want an id of its own that is a DNS label, a title, an idea and a checklist", i)
		}
		seen[i.ID] = true
		if i.Tiny {
			tiny++
		}
		if i.Aside {
			aside++
		}
		if len(i.Second) > 0 {
			second++
		}
		files, err := s.workspace(i)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(files[model.ProblemFile], i.Idea) ||
			!strings.Contains(files[model.WorkspaceCatalogFile], "react-vite") {
			t.Errorf("%s: the workspace lacks the idea or the chart's catalog", i.ID)
		}
		for name, text := range files {
			if strings.Contains(text, i.Expect[0]) {
				t.Errorf("%s: %s shows the planner the checklist", i.ID, name)
			}
		}
	}
	if tiny != 1 || len(ideas)-tiny-aside != 10 || second < 3 {
		t.Errorf("%d ideas, %d tiny, %d with a second checklist; want 10 and one tiny, 3 with a second",
			len(ideas), tiny, second)
	}
	if usual, err := loadIdeas(""); err != nil || len(usual) != len(ideas)-aside || aside != 1 {
		t.Errorf("a run takes %d of %d ideas, %d set aside, %v", len(usual), len(ideas), aside, err)
	}
	rows := []row{{planned: 1, plan: 1}, {planned: 1, aside: true}, {planned: 1, tiny: true}}
	if got := average(rows, func(w row) float64 { return w.plan }); got != 1 {
		t.Errorf("the average is %.2f; an idea set aside counts in none", got)
	}
	if _, err := loadIdeas("nothing"); err == nil {
		t.Error("an unknown idea was accepted")
	}
}

// TestRun goes through a whole run with the real thopus-agent on its
// stand-in planner and a stand-in judge: no model.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "judge.log")
	t.Setenv(envFakeJudge, "true")
	t.Setenv(envJudgeLog, log)
	t.Setenv("CLAUDE_EFFORT", "max")
	o := options{root: testRoot(), out: filepath.Join(dir, "results"), runs: 2, twice: 1, parallel: 2, maxUSD: 15,
		planner: "a-planner", judge: "a-judge", timeout: time.Minute, standIn: true}
	ideas, err := loadIdeas("greenhouse,countdown")
	if err != nil {
		t.Fatal(err)
	}
	res, err := start(t.Context(), o, ideas)
	if err != nil {
		t.Fatal(err)
	}
	w := &worker{o: o, setup: testSetup(t), res: res, price: measured, log: io.Discard, judgeCommand: []string{os.Args[0]}}
	if err := w.do(t.Context(), ideas, res.todo(ideas, o)); err != nil {
		t.Fatal(err)
	}
	if p := res.find("greenhouse", 1); p == nil || p.size().Parts != 1 || len(p.Refused) > 0 {
		t.Fatalf("the stand-in's plan of greenhouse: %+v", p)
	}

	// The plans are there; now the judge, in a run of its own.
	o.standIn = false
	res, err = start(t.Context(), options{out: o.out, planner: "stand-in", judge: o.judge}, ideas)
	if err != nil {
		t.Fatal(err)
	}
	todo := res.todo(ideas, o)
	if todo != (work{scores: 4, again: 2, second: 2, readings: 4}) {
		t.Fatalf("to do: %+v", todo)
	}
	w = &worker{o: o, setup: w.setup, res: res, price: measured, log: io.Discard, judgeCommand: []string{os.Args[0]}}
	if err := w.do(t.Context(), ideas, todo); err != nil {
		t.Fatal(err)
	}
	saved, err := readResults(o.out)
	if err != nil {
		t.Fatal(err)
	}
	if left := saved.todo(ideas, o); left != (work{}) {
		t.Errorf("still to do: %+v", left)
	}
	p := saved.find("countdown", 1)
	if _, plan := p.cover(); plan != 1 || len(p.Scores) != 2 || p.wrong() != 1 || p.Reading.Unfound != 1 {
		t.Errorf("countdown: %+v, reading %+v", p.Scores, p.Reading)
	}
	asked, err := os.ReadFile(log) //nolint:gosec // our own log
	if err != nil {
		t.Fatal(err)
	}
	// The judge learns nothing of which version made the plan, and has no tools.
	for _, told := range []string{res.Commit, res.Date, "stand-in", "results"} {
		if strings.Contains(strings.ToLower(string(asked)), told) && !strings.Contains(planOf(res), told) {
			t.Errorf("the judge is told %q", told)
		}
	}
	table := saved.markdown()
	for _, want := range []string{"| Greenhouse control | 0 / 0 | 100 / 100 | 1 / 1 | 1 / 1 |",
		"2 plans were scored twice", "over 2 ideas",
		"against the second checklist"} {
		if !strings.Contains(table, want) {
			t.Errorf("the table lacks %q:\n%s", want, table)
		}
	}
}

func planOf(r *results) string {
	var b strings.Builder
	for _, p := range r.Runs {
		notes, rest := planText(p.Files)
		b.WriteString(strings.ToLower(notes + rest))
	}
	return b.String()
}

// TestBudget: a call that may pass -max-usd is not made, those under way counted.
func TestBudget(t *testing.T) {
	t.Parallel()
	w := &worker{o: options{maxUSD: 1}}
	calls := 0
	call := func() float64 { calls++; return 0.6 }
	if err := w.spend(t.Context(), 0.5, call); err != nil {
		t.Fatal(err)
	}
	if err := w.spend(t.Context(), 0.5, call); err == nil || calls != 1 {
		t.Errorf("$0.60 spent of $1, and a call of about $0.50 was made (%d calls)", calls)
	}
}

// The greenhouse trial (#820) went to $4.70 with a limit of $4, as only a whole
// plan was held to it: each try is now, by what the ones before it cost.
func TestBudgetOfAPlan820(t *testing.T) {
	t.Parallel()
	w := &worker{o: options{maxUSD: 4}}
	if err := w.hold(t.Context(), 5); err == nil {
		t.Error("a plan of about $5 starts with $4")
	}
	if err := w.hold(t.Context(), 2.80); err != nil {
		t.Fatal(err)
	}
	h := &hold{left: 2.80}
	if most, err := w.room(h, 1); err != nil || most != 4 {
		t.Errorf("the first try may cost $%.2f, %v; want all $4", most, err)
	}
	w.paid(h, 3.73)
	if _, err := w.room(h, 0.50); !errors.Is(err, errBudget) {
		t.Errorf("$3.73 of $4 is spent, and a try of about $0.50 starts: %v", err)
	}
	w.release(h)
	if w.used != 3.73 || w.held > 0.001 || w.held < -0.001 {
		t.Errorf("spent $%.2f and held $%.2f after the plan", w.used, w.held)
	}
	// What another plan under way holds is not this one's.
	w = &worker{o: options{maxUSD: 4}, held: 3}
	if _, err := w.room(&hold{left: 1}, 2.50); !errors.Is(err, errBudget) {
		t.Errorf("a try takes what another plan holds: %v", err)
	}
}

func TestClaudeCode820(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]bool{
		"claude -p": true, "/usr/bin/claude": true, "./stand-in -p": false, "": false,
	} {
		if claudeCode(command) != want {
			t.Errorf("claudeCode(%q) = %v", command, !want)
		}
	}
}

func TestQuoted(t *testing.T) {
	t.Parallel()
	const text = "- **Money** is whole cents,\n  never floating point. A dish is shared."
	for quote, want := range map[string]bool{
		"money is whole cents, never floating point": true,
		"Money is whole cents ... a dish is shared":  true,
		"a dish is":       true,
		"a dish is share": false, // half a word
		"money is euros":  false,
		"...":             false,
		"":                false,
	} {
		if got := quoted(text, quote); got != want {
			t.Errorf("quoted(%q) = %v, want %v", quote, got, want)
		}
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()
	const inNotes, inRest = "notes say", "rest says"
	const notes, rest = "the notes say this", "the rest says that"
	for name, tc := range map[string]struct {
		in          point
		notes, plan grade
		unfound     bool
	}{
		"both found":              {point{Notes: yes, NotesQuote: inNotes, Plan: yes, PlanQuote: inRest}, yes, yes, false},
		"notes made up":           {point{Notes: yes, NotesQuote: inRest, Plan: partly, PlanQuote: inRest}, no, partly, true},
		"plan at least the notes": {point{Notes: yes, NotesQuote: inNotes, Plan: partly, PlanQuote: inRest}, yes, yes, false},
		"no needs no quote":       {point{Notes: no, Plan: no}, no, no, false},
	} {
		p := tc.in
		p.verify(notes, rest)
		if p.Notes != tc.notes || p.Plan != tc.plan || p.Unfound != tc.unfound {
			t.Errorf("%s: got %+v", name, p)
		}
	}
}

// saved is a results file's content with one plan of the tiny idea.
func saved(files map[string]string) *results {
	return &results{Judge: "j", Scoring: "s", Checklists: map[string]string{"countdown": "c"},
		Runs: []*planned{{Idea: "countdown", Run: 1, Files: files}}}
}

func TestCompare(t *testing.T) {
	t.Parallel()
	small := map[string]string{model.PlanModelFile: "kind: Unit\n", "plan/issues/01-a.md": "a"}
	big := map[string]string{model.PlanModelFile: "kind: Unit\n---\nkind: Unit\n", "plan/issues/01-a.md": "a",
		"plan/context/day.md": "a day", model.PlanNeedsInputFile: "Which date?"}
	if g := grown(saved(small), saved(small)); len(g) > 0 {
		t.Errorf("the same size grew: %v", g)
	}
	if g := grown(saved(big), saved(small)); len(g) > 0 {
		t.Errorf("a smaller plan grew: %v", g)
	}
	want := "countdown went from 1 parts to 2; countdown went from 0 notes to 1; " +
		"countdown went from 2 files to 4; countdown went from 0 questions to 1"
	if g := strings.Join(grown(saved(small), saved(big)), "; "); g != want {
		t.Errorf("grown: %s\nwant   %s", g, want)
	}
	table, err := compare(saved(small), saved(big))
	if err != nil || !strings.Contains(table, "| 1.0 → 2.0 | 2.0 → 4.0 | 0.0 → 1.0 |") {
		t.Errorf("compare: %v\n%s", err, table)
	}
	for name, change := range map[string]func(*results){
		"another judge":     func(r *results) { r.Judge = "k" },
		"other words":       func(r *results) { r.Scoring = "t" },
		"another checklist": func(r *results) { r.Checklists["countdown"] = "d" },
	} {
		other := saved(small)
		change(other)
		if _, err := compare(other, saved(small)); err == nil {
			t.Errorf("%s: compared all the same", name)
		}
	}
}

// TestMixes: plans of another commit or model never join a results file;
// scoring what is there may go on.
func TestMixes(t *testing.T) {
	t.Parallel()
	r := saved(nil)
	r.Commit, r.Planner, r.Passes = "abc", "m", true
	for name, tc := range map[string]struct {
		todo    work
		model   string
		head    string
		refused bool
	}{
		"the same planner": {work{plans: 1}, "m", "abc", false},
		"another commit":   {work{plans: 1}, "m", "def", true},
		"another model":    {work{plans: 1}, "n", "abc", true},
		"only scores left": {work{scores: 1}, "m", "def", false},
	} {
		if err := r.mixes(tc.todo, options{planner: tc.model}, tc.head); (err != nil) != tc.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := r.mixes(work{plans: 1}, options{planner: "m", oneCall: true}, "abc"); err == nil {
		t.Error("a plan made in one call joined plans with their passes")
	}
}

// TestGrowthFails: -before exits with an error when the tiny idea grew.
func TestGrowthFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	before, after := filepath.Join(dir, "before"), filepath.Join(dir, "after")
	small := map[string]string{model.PlanModelFile: "kind: Unit\n"}
	big := map[string]string{model.PlanModelFile: "kind: Unit\n---\nkind: Unit\n"}
	for path, files := range map[string]map[string]string{before: small, after: big} {
		if err := saved(files).write(path); err != nil {
			t.Fatal(err)
		}
	}
	err := run(t.Context(), []string{"-table", after, "-before", before}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "the tiny idea grew") {
		t.Errorf("err = %v", err)
	}
	if err := run(t.Context(), []string{"-table", before, "-before", after}, io.Discard, io.Discard); err != nil {
		t.Errorf("a smaller one: %v", err)
	}
}

// TestEnviron: a run gets the login the shell has, not what else would
// change how it works, nor the person's Git name.
func TestEnviron(t *testing.T) {
	t.Setenv("CLAUDE_EFFORT", "max")
	t.Setenv("THOPUS_GOAL", "x")
	t.Setenv("GIT_AUTHOR_NAME", "x")
	t.Setenv("SOME_LOGIN", "kept")
	got := strings.Join(environ("A=b"), "\n") + "\n"
	for _, not := range []string{"CLAUDE_EFFORT=", "THOPUS_GOAL=", "GIT_AUTHOR_NAME="} {
		if strings.Contains(got, not) {
			t.Errorf("a run gets %s", not)
		}
	}
	if !strings.Contains(got, "SOME_LOGIN=kept\n") || !strings.Contains(got, "\nA=b\n") {
		t.Error("a run lacks what the shell has")
	}
}
