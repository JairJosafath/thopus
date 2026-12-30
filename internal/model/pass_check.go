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
	"maps"
	"slices"
	"strings"
)

// PassDone is a step whose plan was accepted, as the files say it: was is the
// plan it started from and is the one it left. What an agent says of its own
// work counts for nothing.
func PassDone(step PassStep, was, is PassState) PassStepDone {
	out := PassStepDone{Step: step, Changed: len(ChangedTyped(was.After, is.After)) > 0}
	gaps := is.Gaps()
	for _, g := range was.Gaps() {
		if !slices.Contains(gaps, g) {
			out.Closed++
		}
	}
	return out
}

// RefusePass says why a step's plan can't stand, though it is right as a plan;
// "" when it can. before and after are the files of its plan/ and main's
// context/, by path. The error is a before nobody can read, which is not the step's.
func RefusePass(step PassStep, before, after map[string]string) (string, error) {
	if _, asks := after[PlanNeedsInputFile]; asks {
		return PlanNeedsInputFile + ": a pass doesn't stop for the person; write a question file with an assume:", nil
	}
	state, err := ReadPassState(after)
	if err != nil {
		return err.Error(), nil
	}
	was, err := ReadPassState(before)
	if err != nil {
		return "", err
	}
	if dropped := droppedSoftware(was, state); dropped != "" {
		return dropped, nil
	}
	switch step {
	case StepRead, StepReadAgain:
		if _, _, err := state.Items(after); err != nil {
			return err.Error(), nil
		}
		if !samePlan(before, after, func(p string) bool { return p == PlanFindingsFile }) {
			return "a reader changes no file of the plan", nil
		}
	case StepLookUp:
		if !samePlan(before, after, func(p string) bool {
			return strings.HasPrefix(p, PlanContextDir+"/") || p == PlanChangesFile || p == PlanLookupsFile
		}) {
			return "looking something up changes only the context", nil
		}
	case StepCorrect:
		_, reading, err := was.Items(before)
		if err != nil {
			return "", err
		}
		answers, err := ParsePassAnswers(after[PlanAnswersFile])
		if err != nil {
			return err.Error(), nil
		}
		return RefusalText(refusalsOf(was.checkCorrections(reading, answers, before, after))), nil
	case StepAsk:
		items, _, err := was.Items(before)
		if err != nil {
			return "", err
		}
		answers, err := ParsePassAnswers(after[PlanAnswersFile])
		if err != nil {
			return err.Error(), nil
		}
		return RefusalText(CheckPassAnswers(items, answers, PassPlans{Before: before, After: after,
			Context: state.After, Units: state.Units, Brought: state.Changed()})), nil
	}
	return "", nil
}

// samePlan reports whether two plans have the same files, but for those a step may change.
func samePlan(before, after map[string]string, may func(path string) bool) bool {
	rest := func(files map[string]string) map[string]string {
		out := maps.Clone(files)
		maps.DeleteFunc(out, func(p, _ string) bool { return may(p) })
		return out
	}
	return maps.Equal(rest(before), rest(after))
}
