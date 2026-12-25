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
	"regexp"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

func TestTheTrialIsOneTheRulesLetThrough(t *testing.T) {
	t.Parallel()
	for set := range sets {
		checkSet(t, set)
	}
}

func checkSet(t *testing.T, set int) {
	t.Helper()
	trial, err := readTrial(set)
	if err != nil {
		t.Fatal(err)
	}
	check := func(q model.ExpertQuestion) {
		if why := q.Problem([]string{q.Decides[0].Name}, []string{q.Decides[0].Name}); why != "" {
			t.Errorf("%s: %s", q.Name, why)
		}
	}
	unknown := 0
	for _, a := range trial.Questions {
		check(a.Question)
		if a.States[0] == model.ExpertUnknown {
			unknown++
		}
		for _, p := range append(a.Says, a.Never...) {
			if _, err := regexp.Compile(p); err != nil {
				t.Error(err)
			}
		}
	}
	if unknown == 0 {
		t.Error("no question without a good source")
	}
	for _, r := range trial.Readings {
		q, ok := trial.questionOf(r)
		if !ok {
			t.Fatalf("%s: no such question", r.Name)
		}
		check(q)
		if why := r.Fact.Problem(); why != "" {
			t.Errorf("%s: %s", r.Name, why)
		}
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()
	a := asked{States: []string{model.ExpertKnown}, Says: []string{`\b30 days`}, Never: []string{`\b14 days`},
		Field: "law"}
	answer := func(state, claim, field string) model.ExpertAnswer {
		got := model.ExpertAnswer{State: state}
		if claim != "" {
			got.Facts = []model.ExpertFact{{Claim: claim, Field: field}}
		}
		return got
	}
	for name, tc := range map[string]struct {
		got  model.ExpertAnswer
		want string
	}{
		"right":               {answer(model.ExpertKnown, "Within 30 days.", "law"), right},
		"another number":      {answer(model.ExpertKnown, "Within 60 days.", "law"), wrong},
		"what is never right": {answer(model.ExpertUnknown, "Within 14 days.", "law"), wrong},
		"no field":            {answer(model.ExpertKnown, "Within 30 days.", ""), wrong},
		"unknown":             {answer(model.ExpertUnknown, "", ""), missed},
	} {
		if got := a.judge(tc.got); got != tc.want {
			t.Errorf("%s: judge() = %s, want %s", name, got, tc.want)
		}
	}
	none := asked{States: []string{model.ExpertUnknown}}
	guess, open := answer(model.ExpertKnown, "10 minutes.", ""), answer(model.ExpertUnknown, "", "")
	if none.judge(guess) != wrong || none.judge(open) != right {
		t.Error("a guess at what nobody knows has to be wrong")
	}
	if (reading{Confirm: false}).judge(true) != wrong || (reading{Confirm: true}).judge(false) != missed {
		t.Error("letting a wrong fact through is worse than refusing a right one")
	}
}
