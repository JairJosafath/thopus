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
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// allEleven is the run of all ideas with the passes (#820).
func allEleven(t *testing.T) *results {
	t.Helper()
	r, err := readResults(filepath.Join(testRoot(), "hack/baseline/results/2026-12-25-1b64ab47f"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The seven times a plan of that run contradicted itself (#820), and what
// thopus finds between its first plan and its last: the files that still say
// the old thing. It compares words, so it sees two of them, and why says what is
// done about the others.
func TestReplayContradictions820(t *testing.T) {
	t.Parallel()
	r := allEleven(t)
	stale := map[string][]string{}
	for _, p := range r.Runs {
		if p.First == nil {
			continue
		}
		files := withoutOwn(p.Files)
		state, err := model.ReadPassState(files)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range state.AddContradictions(model.Reading{}, p.First, files).Findings {
			stale[p.Idea] = f.Files
			t.Logf("%s: %s", p.Idea, strings.Join(f.Files, ", "))
		}
	}
	for _, tc := range []struct {
		idea, file string
		seen       bool
		why        string
	}{
		{"greenhouse", "plan/choices.md", true, "the heater is kept as it is, and the rule says off"},
		{"live-sports", "plan/choices.md", true, "two questions are left, and there are six"},
		{"greenhouse", "plan/context/actuator-command.md", false,
			"the blind rule reads the reported state; the correction itself said it left that"},
		{"fact-checker", "plan/context/read-1-4.md", false,
			"an hour and a day; the open point now gives way to the corrected file"},
		{"fact-checker", "plan/context/read-1-6.md", false, "two texts for no source; no pass changed either"},
		{"vuln-response", "plan/context/unknown-not-low.md", false,
			"in the first plan already; the reader found it, and the correction was refused"},
		{"clean-batch", "plan/context/clean-job.md", false,
			"JobSpec or JobTemplateSpec, in the first plan already; nobody found it"},
	} {
		if got := slices.Contains(stale[tc.idea], tc.file); got != tc.seen {
			t.Errorf("%s, %s (%s): seen %t, want %t", tc.idea, tc.file, tc.why, got, tc.seen)
		}
	}
	if stale["countdown"] != nil {
		t.Errorf("the tiny idea has %v", stale["countdown"])
	}
}

// Look-ups of that run which no source could answer, as nobody had named the
// country, are no longer paid for; the fact checker's still is (#820).
func TestReplayCountry820(t *testing.T) {
	t.Parallel()
	asks := map[string]int{}
	for _, p := range allEleven(t).Runs {
		if p.First == nil {
			continue
		}
		state, err := model.ReadPassState(withoutOwn(p.Files))
		if err != nil {
			t.Fatal(err)
		}
		if n := len(state.Lookups()); n != 0 {
			t.Errorf("%s: %d questions are still looked up at the end", p.Idea, n)
		}
		for _, f := range state.Leftovers(model.Reading{}, 1) {
			if f.Name == "which-country" {
				asks[p.Idea]++
			}
		}
	}
	if !maps.Equal(asks, map[string]int{"blood-bank": 1}) {
		t.Errorf("asked for the country: %v; payroll's plan asks it itself", asks)
	}
}

// The refused corrections of the small paid check (#820): both of the blood bank's stand now, and
// of the game's only the finding that corrected a file it isn't about falls.
func TestReplayRefusedCorrections820(t *testing.T) {
	t.Parallel()
	r, err := readResults(filepath.Join(testRoot(), "hack/baseline/results/2026-12-26-adaf49f49"))
	if err != nil {
		t.Fatal(err)
	}
	tries := map[string]int{}
	for _, p := range r.Runs {
		for _, c := range p.Calls {
			if c.Step != model.StepCorrect {
				continue
			}
			for _, wrote := range c.RefusedFiles {
				tries[p.Idea]++
				// Where a later try stood, the plan before is gone, and the one after it
				// is near enough to see what falls.
				before := p.Files
				after := maps.Clone(before)
				maps.Copy(after, wrote)
				settled, fell, err := model.SettleCorrection(before, after)
				if err != nil {
					t.Fatal(err)
				}
				switch p.Idea {
				case "blood-bank":
					if why, err := model.RefusePass(model.StepCorrect, before, after); why != "" || err != nil {
						t.Errorf("blood-bank is still refused: %s, %v", why, err)
					}
				case "online-scores":
					const message = "plan/context/score-message.md"
					if !slices.Contains(fell, "4") || slices.Contains(fell, "1") {
						t.Errorf("of the game %v fell, want 4 and not 1", fell)
					}
					if strings.Contains(settled[message], "VITE_SCORES_URL") || strings.Contains(settled[message], "round_id") {
						t.Errorf("the game's address isn't corrected alone:\n%s", settled[message])
					}
				case "vuln-response":
					if why, _ := model.RefusePass(model.StepCorrect, before, after); strings.Contains(why, "with no in:") {
						t.Errorf("an answer that every file is fine is refused: %s", why)
					}
				}
			}
		}
	}
	if !maps.Equal(tries, map[string]int{"blood-bank": 2, "online-scores": 1, "vuln-response": 1}) {
		t.Errorf("replayed %v", tries)
	}
}

// What tomatoes need is looked up, and not where; the blood bank's four questions still wait for the
// country (#820).
func TestReplayCountryOnlyWhereItMatters820(t *testing.T) {
	t.Parallel()
	r, err := readResults(filepath.Join(testRoot(), "hack/baseline/results/2026-12-26-adaf49f49"))
	if err != nil {
		t.Fatal(err)
	}
	looked := map[string][]string{}
	for _, p := range r.Runs {
		if p.First == nil {
			continue
		}
		state, err := model.ReadPassState(withoutOwn(p.First))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range state.Lookups() {
			looked[p.Idea] = append(looked[p.Idea], l.Question)
			if q, err := state.ExpertQuestion(l.Question); err != nil || q.Where != "" {
				t.Errorf("%s asks for %q, %v", l.Question, q.Where, err)
			}
		}
	}
	if len(looked) != 1 || !slices.Equal(looked["greenhouse"], []string{"tomato-limits"}) {
		t.Errorf("looked up: %v, want the greenhouse's tomato-limits alone", looked)
	}
}

// After the tiny idea alone, the command said $1.14 for a step that cost $6.89 (#820).
func TestPriceBySize820(t *testing.T) {
	t.Parallel()
	ideas, err := loadIdeas("countdown,greenhouse,restaurant-payroll,bill-splitter")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]idea{}
	for _, i := range ideas {
		by[i.ID] = i
	}
	all := allEleven(t)
	only := func(names ...string) *results {
		out := *all
		out.Runs = slices.DeleteFunc(slices.Clone(all.Runs), func(p *planned) bool { return !slices.Contains(names, p.Idea) })
		return &out
	}
	for _, tc := range []struct {
		name string
		from *results
		idea string
		want float64
	}{
		{"nothing measured", only(), "greenhouse", 4.70},
		{"nothing measured, tiny", only(), "countdown", 0.40},
		{"the tiny one says nothing of a large one", only("countdown"), "greenhouse", 4.70},
		{"nor does one without passes", only("bill-splitter"), "greenhouse", 4.70},
		{"an idea costs what it did", only("greenhouse", "countdown"), "greenhouse", 3.89},
		{"another costs what those with passes did", only("greenhouse", "countdown", "bill-splitter"),
			"restaurant-payroll", 3.89},
	} {
		p := measuredPasses
		p.learn(tc.from)
		if got := p.of(by[tc.idea]); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("%s: %s costs $%.2f, want $%.2f", tc.name, tc.idea, got, tc.want)
		}
	}
}
