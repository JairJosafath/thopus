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
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// ideasJSON are the ideas and what a planner should understand of each,
// written before a planner saw them. A changed list makes earlier results
// of that idea incomparable, and compare says so.
//
//go:embed ideas.json
var ideasJSON []byte

type idea struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Idea  string `json:"idea"`
	// Tiny ideas are kept out of the averages: they are here to stay small.
	Tiny bool `json:"tiny,omitempty"`
	// Aside ideas are planned only when -ideas names them, and are in no average:
	// they ask one thing of their own, and the ten stay comparable.
	Aside  bool     `json:"aside,omitempty"`
	Expect []string `json:"expect"`
	// Second is a checklist for the same idea by someone who had not seen
	// Expect, to show how much a score hangs on who wrote the list.
	Second []string `json:"second,omitempty"`
}

// everyIdea names all ideas, those set aside too.
const everyIdea = "all"

// loadIdeas are the ideas that only names, or all but those set aside.
func loadIdeas(only string) ([]idea, error) {
	var all []idea
	if err := json.Unmarshal(ideasJSON, &all); err != nil {
		return nil, fmt.Errorf("ideas.json: %w", err)
	}
	if only == "" {
		return slices.DeleteFunc(all, func(i idea) bool { return i.Aside }), nil
	}
	if only == everyIdea {
		return all, nil
	}
	var out []idea
	for id := range strings.SplitSeq(only, ",") {
		i := slices.IndexFunc(all, func(x idea) bool { return x.ID == strings.TrimSpace(id) })
		if i < 0 {
			return nil, fmt.Errorf("-ideas: no idea %q in ideas.json", id)
		}
		out = append(out, all[i])
	}
	return out, nil
}

// checklists is a short sum of each idea with its lists, by id.
func checklists(ideas []idea) map[string]string {
	out := map[string]string{}
	for _, i := range ideas {
		data, _ := json.Marshal([]any{i.Idea, i.Expect, i.Second})
		out[i.ID] = sum(data)
	}
	return out
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:6])
}

// results is what a run leaves: every plan and every score, so a later
// change of the scoring can score old plans again (-plans).
type results struct {
	// Commit is the thopus whose planner made the plans.
	Commit  string `json:"commit"`
	Date    string `json:"date"`
	Planner string `json:"plannerModel"`
	Judge   string `json:"judgeModel"`
	// Scoring is a sum of what the judge is told.
	Scoring    string            `json:"scoring"`
	Checklists map[string]string `json:"checklists"`
	// Passes says a plan was made with its passes (#809), not in one planning call.
	Passes bool       `json:"passes,omitempty"`
	Runs   []*planned `json:"runs"`
}

// way says how the plans were made.
func (r *results) way() string {
	if r.Passes {
		return "with their passes"
	}
	return "in one planning call"
}

// planned is one plan of one idea, and what was made of it.
type planned struct {
	Idea string `json:"idea"`
	Run  int    `json:"run"`
	// Files are the plan's files by path, as the planner pushed them.
	Files   map[string]string `json:"files,omitempty"`
	USD     float64           `json:"usd"`
	Minutes float64           `json:"minutes"`
	// First are the plan's files before its passes, nil when it had none; Calls
	// what each step did, and Over why no other came.
	First map[string]string `json:"first,omitempty"`
	Calls []call            `json:"calls,omitempty"`
	Over  string            `json:"over,omitempty"`
	// Refused is why thopus would not apply the plan; Failed why there is none.
	Refused []string `json:"refused,omitempty"`
	Failed  string   `json:"failed,omitempty"`

	// Scores are the scorings against the checklist: one, or two for the sample.
	Scores []*score `json:"scores,omitempty"`
	// Second is the scoring against the second checklist.
	Second  *score   `json:"second,omitempty"`
	Reading *reading `json:"reading,omitempty"`
}

// beforePasses makes p what the round's first planning call left, at its price.
func (p *planned) beforePasses() {
	if p.First != nil {
		p.Files = p.First
	}
	if len(p.Calls) > 0 {
		first := p.Calls[0]
		p.USD, p.Minutes, p.Calls = first.USD, first.Minutes, []call{first}
	}
	p.First, p.Over = nil, ""
}

func readResults(path string) (*results, error) {
	data, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".json") //nolint:gosec // the caller's own file
	if err != nil {
		return nil, err
	}
	var r results
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

func (r *results) write(path string) error {
	slices.SortStableFunc(r.Runs, func(a, b *planned) int {
		if a.Idea == b.Idea {
			return a.Run - b.Run
		}
		return strings.Compare(a.Idea, b.Idea)
	})
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// By a rename, so a run that is stopped leaves the old file or the new one.
	tmp := path + ".json.tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil { //nolint:gosec // results to read and commit
		return err
	}
	return os.Rename(tmp, path+".json")
}

func (r *results) find(id string, n int) *planned {
	for _, p := range r.Runs {
		if p.Idea == id && p.Run == n {
			return p
		}
	}
	return nil
}

// differ says what makes two results incomparable: another judge, or
// another way of scoring. Empty when nothing does.
func differ(a, b *results) string {
	switch {
	case a.Judge != b.Judge:
		return fmt.Sprintf("judge %s, not %s", a.Judge, b.Judge)
	case a.Scoring != b.Scoring:
		return "another way of scoring"
	}
	for id, sum := range a.Checklists {
		if other := b.Checklists[id]; other != "" && other != sum {
			return "another checklist for " + id
		}
	}
	return ""
}

// size is what a plan makes a person look after and answer, counted from
// its files.
type size struct{ Parts, Issues, Notes, Files, Questions int }

func (p *planned) size() size {
	var s size
	for name, text := range withoutOwn(p.Files) {
		s.Files++
		switch {
		case isNote(name):
			s.Notes++
		case strings.HasPrefix(name, model.PlanDir+"/issues/"):
			s.Issues++
		case name == model.PlanModelFile:
			for line := range strings.Lines(text) {
				if strings.TrimSpace(line) == "kind: "+model.KindUnit {
					s.Parts++
				}
			}
		case name == model.PlanNeedsInputFile:
			s.Questions++
		}
	}
	if p.Reading != nil {
		s.Questions += len(p.Reading.Questions)
	}
	return s
}

// isNote reports whether a plan's file is one of its context notes, today's
// ontology.
func isNote(name string) bool { return strings.HasPrefix(name, model.PlanDir+"/context/") }
