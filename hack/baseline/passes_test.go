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
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

const (
	envFakePlanner = "BASELINE_TEST_PLANNER"
	envPlannerLog  = "BASELINE_TEST_PLANNER_LOG"
	// envFindsWrong has the stand-in's last reading find something wrong.
	envFindsWrong = "BASELINE_TEST_FINDS_WRONG"
)

// fakePlanner stands in for Claude Code as the planner, the reader and the
// expert of a round. The round goes through every step, and the last pass first
// leaves the finding without an answer.
func fakePlanner() error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	prompt, args := string(data), strings.Join(os.Args[1:], " ")
	f, err := os.OpenFile(os.Getenv(envPlannerLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	step := "plan"
	write := map[string]string{}
	answer := "Done."
	switch {
	case strings.Contains(args, "--tools WebFetch,WebSearch"):
		step, answer = "look-up", `{"unknown": "nobody says"}`
	case strings.HasPrefix(prompt, model.ReaderGuide()):
		step = "read"
		write[model.FindingsFile] = `{"told": {"what": "w", "people": "p", "cost": "c", "place": "p", "address": "a"},
"findings": [{"places": ["water"], "kind": "missing",
"story": "Ann's plants drown.", "change": "Stop at ten litres."}]}`
		if os.Getenv(envFindsWrong) != "" && strings.Contains(prompt, "These files were just changed") {
			write[model.FindingsFile] = strings.Replace(write[model.FindingsFile], `"missing"`, `"wrong"`, 1)
		}
		if entries, err := os.ReadDir("."); err != nil || len(entries) > 0 {
			return fmt.Errorf("the reader has files to look at: %v, %w", entries, err)
		}
	case strings.Contains(prompt, "# Pass 1 of"):
		step = "close"
		_, gaps, _ := strings.Cut(prompt, "What is missing:\n\n- ")
		about, rest, _ := strings.Cut(gaps, ": ")
		_, rest, _ = strings.Cut(rest, "[")
		key, _, _ := strings.Cut(rest, "]")
		write["plan/context/dry.md"] = typed("dry",
			fmt.Sprintf("core: question\nabout: [%q]\ncloses: [%q]\nassume: Yes.", about, key), "Is that so?")
	case strings.Contains(prompt, "What was found wrong:"):
		step = "correct"
		write["plan/context/water.md"] = typed("water", "core: action", "Water the plants.")
		write[model.PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/water.md]}\n"
	case strings.Contains(prompt, "# Pass 3 of"):
		step = "ask"
		write["plan/context/water.md"] = typed("water", "core: action", "Water the plants, at most ten litres.")
		write[model.PlanAnswersFile] = "[]\n"
		if strings.Contains(prompt, "The Problem refused the plan") {
			step = "ask again"
			write[model.PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/water.md], " +
				"why: no issue is about it}\n- {to: lookup how-dry, did: no, why: we measure it}\n"
		}
	default:
		workspace := map[string]string{}
		for _, name := range model.WorkspaceFiles {
			text, err := os.ReadFile(filepath.FromSlash(name))
			if err != nil {
				return err
			}
			workspace[name] = string(text)
		}
		if write, err = model.StandInPlan(workspace); err != nil {
			return err
		}
		if strings.Contains(prompt, "greenhouse") {
			write["plan/context/water.md"] = typed("water", "core: action", "Water the plants.")
			write["plan/context/how-dry.md"] = typed("how-dry",
				"core: question\nask: world\nabout: [water]\nassume: 20 percent\n"+
					"decides: [unit greenhouse]\notherwise: another limit", "How dry may the soil get?")
		}
	}
	_, _ = fmt.Fprintf(f, "%s: %s\n", step, args)
	if err := f.Close(); err != nil {
		return err
	}
	for name, text := range write {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			return err
		}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"type": "result", "result": answer, "total_cost_usd": 0.1})
}

func typed(name, front, text string) string {
	return "---\nkind: Note\nname: " + name + "\nunits: [greenhouse]\n" + front + "\n---\n" + text + "\n"
}

// passWorker plans the greenhouse idea and the tiny one, returned in that
// order, with the stand-in planner on the real thopus-agent.
func passWorker(t *testing.T) (w *worker, big, tiny idea) {
	t.Helper()
	dir := t.TempDir()
	o := options{root: testRoot(), out: filepath.Join(dir, "results"), runs: 1, parallel: 2, maxUSD: 15,
		planner: "a-planner", judge: "a-judge", timeout: time.Minute, command: os.Args[0] + " --permission-mode auto"}
	ideas, err := loadIdeas("greenhouse,countdown")
	if err != nil {
		t.Fatal(err)
	}
	res, err := start(t.Context(), o, ideas)
	if err != nil {
		t.Fatal(err)
	}
	w = &worker{o: o, setup: testSetup(t), res: res, price: measured, log: io.Discard, judgeCommand: []string{"false"}}
	w.dir = dir
	if w.agent, err = buildAgent(t.Context(), o.root, dir); err != nil {
		t.Fatal(err)
	}
	return w, ideas[slices.IndexFunc(ideas, func(i idea) bool { return !i.Tiny })],
		ideas[slices.IndexFunc(ideas, func(i idea) bool { return i.Tiny })]
}

// TestPasses820 takes an idea whose plan has typed files through every step of
// a round, and the tiny one through none.
func TestPasses820(t *testing.T) {
	log := filepath.Join(t.TempDir(), "planner.log")
	t.Setenv(envFakePlanner, "true")
	t.Setenv(envPlannerLog, log)
	w, big, small := passWorker(t)
	tiny := w.plan(t.Context(), small, 1, &hold{})
	if tiny.Failed != "" || len(tiny.Calls) != 1 || tiny.First != nil || tiny.Over != "the plan writes no typed file" {
		t.Errorf("the tiny idea took a pass: %+v", tiny)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	p := w.plan(t.Context(), big, 1, &hold{})
	if p.Failed != "" || len(p.Refused) > 0 {
		t.Fatalf("failed %q, refused %q", p.Failed, p.Refused)
	}
	ranEveryStep(t, log)
	checkPasses(t, p)
	w.res.Runs = []*planned{tiny, p}
	checkScoring(t, w, []idea{big, small})

	// One planning call stays what it was: no pass, and nothing sent back.
	w.o.oneCall = true
	if one := w.plan(t.Context(), big, 1, &hold{}); one.Failed != "" || len(one.Calls) != 1 || one.Over != "" {
		t.Errorf("one call: %+v", one)
	}
}

// TestPassesCorrectWhatIsWrong820 has the last reading find something wrong:
// one more run, which corrects it, and no question about it. TestPasses820's
// reading finds something missing only, and has no such run.
func TestPassesCorrectWhatIsWrong820(t *testing.T) {
	log := filepath.Join(t.TempDir(), "planner.log")
	t.Setenv(envFakePlanner, "true")
	t.Setenv(envPlannerLog, log)
	t.Setenv(envFindsWrong, "true")
	w, big, _ := passWorker(t)
	p := w.plan(t.Context(), big, 1, &hold{})
	if p.Failed != "" || len(p.Calls) != 7 {
		t.Fatalf("failed %q after %d calls: %+v", p.Failed, len(p.Calls), p.Calls)
	}
	last := p.Calls[6]
	if last.Step != model.StepCorrect || last.Items != 1 || last.Failed != "" || len(last.Refused) > 0 {
		t.Errorf("the last run: %+v", last)
	}
	if text := p.Files["plan/context/water.md"]; strings.Contains(text, "ten litres") {
		t.Errorf("the wrong sentence is still there: %q", text)
	}
	if text, there := p.Files["plan/context/read-1-1.md"]; there {
		t.Errorf("what was corrected is still a question: %q", text)
	}
}

// TestPassesStopAtTheLimit820 gives a plan too little for all its steps: it
// stops before the one that may go over, keeps what was made and says where.
func TestPassesStopAtTheLimit820(t *testing.T) {
	t.Setenv(envFakePlanner, "true")
	t.Setenv(envPlannerLog, filepath.Join(t.TempDir(), "planner.log"))
	w, big, _ := passWorker(t)
	// The stand-in's tries cost $0.10 each. The plan, the gaps, the look-up and
	// the reading fit, and so does the last pass's first try, not its second.
	w.o.maxUSD, w.used = 15, 15-0.4-1.10
	h := &hold{}
	p := w.plan(t.Context(), big, 1, h)
	if p.Failed != "" || p.Files == nil || len(p.Refused) > 0 {
		t.Fatalf("failed %q, refused %q", p.Failed, p.Refused)
	}
	if p.Over != "-max-usd was reached before try 2 of ask" || p.Calls[len(p.Calls)-1].Step != model.StepAsk {
		t.Errorf("over: %q after %d calls", p.Over, len(p.Calls))
	}
	if w.used > w.o.maxUSD {
		t.Errorf("$%.2f spent of $%.2f", w.used, w.o.maxUSD)
	}
	if _, there := p.Files["plan/context/read-1-1.md"]; !there {
		t.Error("what the reading found is lost")
	}
}

// TestLookUpSharesItsLimit820 runs a look-up's sessions one after the other on
// a stand-in named claude, which spends all it may up to $0.40.
func TestLookUpSharesItsLimit820(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cost  string // awk, of the limit l
		calls string // the limit each call was given
	}{
		"each gets what is left":       {"l < 0.4 ? l : 0.4", "1.00 0.60 0.20 "},
		"a small cost counts as well":  {"0.3333", "1.00 0.66 0.32 "},
		"one that says no cost is all": {"", "1.00 "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			log := filepath.Join(dir, "calls")
			say := "echo '{}'"
			if tc.cost != "" {
				say = `awk -v l="$l" 'BEGIN { printf "{\"type\":\"result\",\"total_cost_usd\":%.4f}\n", ` + tc.cost + ` }'`
			}
			script := "#!/bin/sh\nfor a do l=$a; done\nprintf '%s ' \"$l\" >> '" + log + "'\n" + say + "\n"
			claude := filepath.Join(dir, "claude")
			if err := os.WriteFile(claude, []byte(script), 0o700); err != nil { //nolint:gosec // a program to run
				t.Fatal(err)
			}
			bin, err := heldClaude(dir, claude+" -p", 1.009)
			if err != nil {
				t.Fatal(err)
			}
			last := ""
			for range 6 {
				cmd := exec.CommandContext(t.Context(), filepath.Join(bin, "claude"),
					"--dangerously-skip-permissions", "--x", "a b")
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				last = string(out)
			}
			if calls, err := os.ReadFile(log); err != nil || string(calls) != tc.calls { //nolint:gosec // our own file
				t.Errorf("the calls got %q, %v; want %q", calls, err, tc.calls)
			}
			var said struct{ Result string }
			if err := json.Unmarshal([]byte(last), &said); err != nil {
				t.Fatalf("%v: %s", err, last)
			}
			found, err := model.ParseExpert(said.Result)
			if err != nil || len(found.Facts) > 0 || !strings.Contains(found.Unknown, "-max-usd") {
				t.Errorf("with nothing left it says %+v, %v", found, err)
			}
		})
	}
}

// ranEveryStep reads the stand-in's log: each step once, in order, the refused
// one again.
func ranEveryStep(t *testing.T, log string) {
	t.Helper()
	ran, err := os.ReadFile(log) //nolint:gosec // our own log
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]string, 0, 7)
	for line := range strings.Lines(string(ran)) {
		step, args, _ := strings.Cut(line, ":")
		steps = append(steps, step)
		// Nothing here skips the permission checks, the expert's sessions included.
		if strings.Contains(args, "dangerously") || !strings.Contains(args, "--permission-mode auto") {
			t.Errorf("%s ran with%s", step, args)
		}
	}
	if want := []string{"plan", "close", "look-up", "read", "ask", "ask again", "read"}; !slices.Equal(steps, want) {
		t.Fatalf("the runs are %q, want %q", steps, want)
	}
}

// checkPasses is what the passes leave in the greenhouse plan.
func checkPasses(t *testing.T, p *planned) {
	t.Helper()
	if p.Over != "three passes are the most" || len(p.Calls) != 6 || p.USD < 0.69 || p.USD > 0.71 {
		t.Errorf("over because %q after %d steps for $%.2f", p.Over, len(p.Calls), p.USD)
	}
	if ask := p.Calls[4]; ask.Step != model.StepAsk || ask.Items != 2 || len(ask.Refused) != 1 ||
		!strings.Contains(ask.Refused[0], "has no answer") {
		t.Errorf("the last pass: %+v", ask)
	}
	if first := p.Calls[3]; first.Step != model.StepRead || len(first.Findings) != 1 {
		t.Errorf("the first reading isn't kept (#820): %+v", first)
	}
	if text := p.Files["plan/context/read-1-1.md"]; !strings.Contains(text, "assume: Stop at ten litres.") {
		t.Errorf("the last reading's finding is no question: %q", text)
	}
	if p.First["plan/context/dry.md"] != "" || p.Files["plan/context/dry.md"] == "" {
		t.Error("the plan before the passes isn't kept as it was")
	}

	// The passes' own files count for nothing, and are shown to no judge.
	if p.Files[model.PlanAnswersFile] == "" || p.size().Files != len(p.Files)-len(ownFiles) {
		t.Errorf("%d files count of %d", p.size().Files, len(p.Files))
	}
}

// checkScoring writes the runs and scores them again.
func checkScoring(t *testing.T, w *worker, ideas []idea) {
	t.Helper()
	table := w.res.markdown()
	if want := "| Greenhouse control, 1 | 1 of "; !strings.Contains(table, want) ||
		!strings.Contains(table, "| 1 | 1, 1 | 1 | $0.10 | $0.60 | three passes are the most |") {
		t.Errorf("the table lacks what the passes did:\n%s", table)
	}

	// With -one-call the same plans are scored as they were before the passes.
	if err := w.res.write(w.o.out); err != nil {
		t.Fatal(err)
	}
	before, err := start(t.Context(), options{root: w.o.root, plans: w.o.out, oneCall: true}, ideas)
	if err != nil {
		t.Fatal(err)
	}
	b := before.find("greenhouse", 1)
	if before.Passes || b.USD != 0.1 || b.Files["plan/context/dry.md"] != "" || len(b.Files) == 0 || b.First != nil {
		t.Errorf("before the passes: %+v", b)
	}
}
