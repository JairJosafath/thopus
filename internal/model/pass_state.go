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

	"github.com/JairJosafath/thopus/internal/ontology"
)

// PassState is a plan of a round as its passes see it: read the same way by the
// operator, which decides, and by the run that does the step.
type PassState struct {
	Plan Plan
	// Main is the context before the round, and After as the plan leaves it.
	Main, After []ContextFile
	Units       []ontology.Unit
}

// ReadPassState reads a plan that was accepted, from the files of its plan/
// and main's context/, by path.
func ReadPassState(files map[string]string) (PassState, error) {
	plan, err := ParsePlan(files)
	if err != nil {
		return PassState{}, err
	}
	main := ReadContextDir(files, ContextDir)
	s := PassState{Plan: plan, Main: main}
	var refusals []Refusal
	if s.After, refusals = ContextAfter(main, plan.Context, plan.ContextChanges); len(refusals) > 0 {
		return PassState{}, fmt.Errorf("the plan's context can't be made: %s", RefusalText(refusals))
	}
	// A Unit that was merged away may still be named; the plan doesn't list it.
	s.Units = contextUnits(plan.Objects, nil)
	for _, u := range ontology.UnitsNamedIn(contextTexts(s.After)) {
		if !slices.ContainsFunc(s.Units, func(have ontology.Unit) bool { return have.Name == u.Name }) {
			s.Units = append(s.Units, u)
		}
	}
	// What main had wrong before is not the round's, as in CheckPlan.
	brought := mistakesOf(ReadContext(main, s.Units), ReadContext(s.After, s.Units), plan.Context, plan.ContextChanges)
	if len(brought) > 0 {
		return PassState{}, fmt.Errorf("the plan's typed files have mistakes: %s", RefusalText(brought))
	}
	return s, nil
}

// Changed are the typed files the round writes or changes. Choices alone are
// nothing to read: the operator checked them, and a small plan stays small (#820).
func (s PassState) Changed() []string {
	changed := ChangedTyped(s.Main, s.After)
	choices := contextGraph(s.After, s.Units).Choices()
	if !slices.ContainsFunc(changed, func(name string) bool {
		return !slices.ContainsFunc(choices, func(c ontology.Choice) bool { return c.ID == name })
	}) {
		return nil
	}
	return changed
}

// Gaps are the gaps the round brings.
func (s PassState) Gaps() []PassGap { return RoundGaps(s.Main, s.After, s.Units) }

// Lookups are the questions the round brings that are looked up: of those for
// the world, the ones whose answer would change the build. The others stay open
// on their assumption, and so does one that hangs on a country nobody named.
func (s PassState) Lookups() []Lookup {
	worth := slices.DeleteFunc(s.Changed(), func(name string) bool {
		_, err := s.ExpertQuestion(name)
		i := slices.IndexFunc(s.After, func(f ContextFile) bool { return f.Name == name })
		return err != nil || waitsForCountry(s.After[i].Text)
	})
	return PlanLookups(s.After, s.Units, worth)
}

// ExpertQuestion is a question of the plan as an expert gets it, or why it isn't
// worth one.
func (s PassState) ExpertQuestion(name string) (ExpertQuestion, error) {
	units := make([]string, len(s.Units))
	for i, u := range s.Units {
		units[i] = u.Name
	}
	return ExpertQuestionOf(name, s.After, units)
}

// Items are what the last pass has to work in, from the plan's files a reading
// was added to, and that reading.
func (s PassState) Items(files map[string]string) ([]PassItem, Reading, error) {
	reading, _, err := ParseFindings(files[PlanFindingsFile], s.After, s.Units)
	if err != nil {
		return nil, Reading{}, fmt.Errorf("%s: %w", PlanFindingsFile, err)
	}
	var refused []LookupRefusal
	if text := strings.TrimSpace(files[PlanLookupsFile]); text != "" {
		if err := json.Unmarshal([]byte(text), &refused); err != nil {
			return nil, Reading{}, fmt.Errorf("%s: %w", PlanLookupsFile, err)
		}
	}
	return append(PassItems(reading, refused), s.softwareItems()...), reading, nil
}
