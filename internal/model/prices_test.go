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
	"strings"
	"testing"
)

func TestParsePrice(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		spec  string
		model string
		price Price
		err   string
	}{
		{spec: "gpt-5.1-codex=1.25,10,0.125,0", model: "gpt-5.1-codex", price: Price{1.25, 10, 0.125, 0}},
		{spec: "qwen3:32b=0,0", model: "qwen3:32b", price: Price{}},
		{spec: "claude-sonnet-5-5=3,15", model: "claude-sonnet-5-5", price: Price{Input: 3, Output: 15}},
		{spec: "gpt=1", err: "want 2 or 4 prices"},
		{spec: "gpt=1,2,3", err: "want 2 or 4 prices"},
		{spec: "gpt=1,-2", err: "is not a price"},
		{spec: "gpt=1,NaN", err: "is not a price"},
		{spec: "gpt=1,two", err: "is not a price"},
		{spec: "=1,2", err: "want <model>="},
		{spec: "gpt 5=1,2", err: "want <model>="},
		{spec: "gpt", err: "want <model>="},
	} {
		model, price, err := ParsePrice(tc.spec)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("ParsePrice(%q) = %v, want an error saying %q", tc.spec, err, tc.err)
			}
			continue
		}
		if err != nil || model != tc.model || price != tc.price {
			t.Errorf("ParsePrice(%q) = %q, %+v, %v, want %q, %+v", tc.spec, model, price, err, tc.model, tc.price)
		}
	}
}

func TestPricesEstimate(t *testing.T) {
	t.Parallel()
	prices := Prices{"gpt-5.1-codex": {Input: 1.25, Output: 10, CacheRead: 0.125, CacheWrite: 2}}
	tokens := TokenUsage{Input: 200_000, Output: 30_000, CacheRead: 1_000_000, CacheWrite: 10_000}
	// 0.25 + 0.30 + 0.125 + 0.02 dollars.
	if got, ok := prices.Estimate("gpt-5.1-codex", tokens); !ok || got != 695 {
		t.Errorf("Estimate = %d, %v, want 695, true", got, ok)
	}
	if got, ok := prices.Estimate("gpt-5.1-codex", TokenUsage{Input: 1}); !ok || got != 0 {
		t.Errorf("Estimate of one token = %d, %v, want 0, true: it rounds", got, ok)
	}
	for _, model := range []string{"", "o3"} {
		if got, ok := prices.Estimate(model, tokens); ok || got != 0 {
			t.Errorf("Estimate(%q) = %d, %v, want 0, false: no price", model, got, ok)
		}
	}
	if s := (Prices{"b": {1, 2, 0, 0}, "a": {0.5, 1, 0.1, 0}}).String(); s != "a=0.5,1,0.1,0 b=1,2,0,0" {
		t.Errorf("String = %q", s)
	}
}

// A run reported tokens and no cost: priced, it costs what its tokens do on
// its model and says it was estimated; a reported cost, a run without
// tokens and a model with no price are left alone (#58).
func TestRunStatePriced(t *testing.T) {
	t.Parallel()
	prices := Prices{"gpt-5.1-codex": {Input: 1, Output: 10}, "qwen3-coder": {}}
	tokens := &TokenUsage{Input: 1_000_000, Output: 100_000}
	run := func(model string, res *RunResult) RunState {
		return RunState{Started: true, Done: true, Config: RunConfig{Harness: "codex", Model: model}, Result: res}
	}
	for _, tc := range []struct {
		name      string
		run       RunState
		server    *Price
		milli     int64
		without   int32
		estimated bool
	}{
		{name: "tokens and a price: estimated", run: run("gpt-5.1-codex", &RunResult{Tokens: tokens}),
			milli: 2000, estimated: true},
		{name: "a reported cost stands on a model with no price", run: run("o3", &RunResult{Tokens: tokens,
			CostReported: true, CostMilliUSD: 1234}), milli: 1234},
		{name: "a reported cost with no tokens stands", run: run("gpt-5.1-codex", &RunResult{CostReported: true,
			CostMilliUSD: 1234}), milli: 1234},
		{name: "the price wins over a reported cost (#601)", run: run("gpt-5.1-codex", &RunResult{Tokens: tokens,
			CostReported: true, CostMilliUSD: 1234}), milli: 2000, estimated: true},
		{name: "a free model costs nothing, whatever its agent reports (#601)", run: run("qwen3-coder",
			&RunResult{Tokens: tokens, CostReported: true, CostMilliUSD: 1234}), estimated: true},
		{name: "no price: without a cost", run: run("o3", &RunResult{Tokens: tokens}), without: 1},
		{name: "its server's price counts when its model has none (#994)", run: run("o3", &RunResult{Tokens: tokens}),
			server: &Price{Input: 2, Output: 20}, milli: 4000, estimated: true},
		{name: "and when the Agent names no model (#994)", run: run("", &RunResult{Tokens: tokens}),
			server: &Price{Input: 2, Output: 20}, milli: 4000, estimated: true},
		{name: "a server that costs nothing has a price: no run without a cost (#994)", run: run("o3",
			&RunResult{Tokens: tokens}), server: &Price{}, estimated: true},
		{name: "the model's price wins over its server's (#994)", run: run("gpt-5.1-codex", &RunResult{Tokens: tokens}),
			server: &Price{Input: 2, Output: 20}, milli: 2000, estimated: true},
		{name: "a server's price needs tokens too (#994)", run: run("o3", &RunResult{}), server: &Price{Input: 2},
			without: 1},
		{name: "no model: without a cost", run: run("", &RunResult{Tokens: tokens}), without: 1},
		{name: "no tokens: without a cost", run: run("gpt-5.1-codex", &RunResult{}), without: 1},
		{name: "no result: without a cost", run: run("gpt-5.1-codex", nil), without: 1},
		{name: "not started: nothing", run: RunState{Config: RunConfig{Model: "gpt-5.1-codex"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before := tc.run.Result
			var was RunResult
			if before != nil {
				was = *before
			}
			got := tc.run.Priced(prices, tc.server)
			milli, without := got.Cost()
			if milli != tc.milli || without != tc.without {
				t.Errorf("Cost = %d, %d, want %d, %d", milli, without, tc.milli, tc.without)
			}
			estimated := got.Result != nil && got.Result.CostEstimated
			if estimated != tc.estimated {
				t.Errorf("CostEstimated = %v, want %v", estimated, tc.estimated)
			}
			if before != nil && (before.CostEstimated != was.CostEstimated || before.CostMilliUSD != was.CostMilliUSD) {
				t.Errorf("Priced changed the run it was given")
			}
			if rec, ok := got.Record(1, "", got.SuspendedAt); ok && (rec.CostEstimated != tc.estimated ||
				rec.CostMilliUSD != tc.milli) {
				t.Errorf("Record = cost %d estimated %v, want %d, %v", rec.CostMilliUSD, rec.CostEstimated,
					tc.milli, tc.estimated)
			}
		})
	}
}

// A run a budget limits waits for the price of its model server, a resumed
// one too; one without such a run, and a step that starts none, goes on
// (#994).
func TestNextTaskStepWaitsForAPrice994(t *testing.T) {
	t.Parallel()
	pending := TaskFacts{Phase: TaskPending, Protected: true, UnitReady: true, Round: 1, MaxRounds: 3, NoPrice: "local"}
	with := func(change func(*TaskFacts)) TaskFacts {
		f := pending
		change(&f)
		return f
	}
	for _, tt := range []struct {
		name   string
		facts  TaskFacts
		want   TaskAction
		reason string
	}{
		{"no price: starts no run", pending, ActionWait, ReasonModelNotPriced},
		{"a price: starts", with(func(f *TaskFacts) { f.NoPrice = "" }), ActionStartImplement, ""},
		{"starts no review", TaskFacts{Phase: TaskChecking, Round: 1, MaxRounds: 3, Checks: "success", NoPrice: "local"},
			ActionWait, ReasonModelNotPriced},
		{"resumes no run", TaskFacts{Phase: TaskImplementing, Round: 1, MaxRounds: 3, NoPrice: "local",
			Run: RunState{Started: true, Done: true, Interrupted: true, Suspended: true, Checkpoint: true}},
			ActionWait, ReasonModelNotPriced},
		{"a run underway goes on", TaskFacts{Phase: TaskImplementing, Round: 1, MaxRounds: 3, NoPrice: "local",
			Run: RunState{Started: true}}, ActionWait, ""},
		{"a spent budget says less: raising it starts nothing", with(func(f *TaskFacts) {
			f.CostMilliUSD, f.BudgetMilliUSD = 1000, 1000
		}), ActionWait, ReasonModelNotPriced},
		{"a pause comes first", with(func(f *TaskFacts) { f.Pause = "maintenance" }), ActionWait, ReasonPaused},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.facts.Unit = "photo-editor"
			got := NextTaskStep(tt.facts)
			if got.Action != tt.want || got.Reason != tt.reason {
				t.Fatalf("NextTaskStep() = %+v, want %s, reason %q", got, tt.want, tt.reason)
			}
			if tt.reason != ReasonModelNotPriced {
				return
			}
			if !got.Recheck || !strings.Contains(got.Message, "The model server local has no price") {
				t.Errorf("NextTaskStep() = %+v, want a message that names the server, and another look", got)
			}
			task := WatchedTask{Name: "add-crop", Reason: got.Reason, Message: got.Message}
			if healing, needs := taskAttention(task, budgetToday()); healing != nil || needs == nil ||
				!strings.Contains(needs.Recommend, "0 when it costs nothing") {
				t.Errorf("taskAttention() = %+v, %+v, want one item for a person", healing, needs)
			}
		})
	}
}

// An app without a budget of its own is limited by its project's before that
// is spent too, so its runs need a price (#994).
func TestHoldingBudgetIsTheProjectsWithoutTheApps994(t *testing.T) {
	t.Parallel()
	project := DailyBudget{Project: "Webshop", BudgetMilliUSD: 5000, SpentMilliUSD: 1000}
	if got := HoldingBudget(DailyBudget{}, project); got != project {
		t.Errorf("HoldingBudget() = %+v, want the project's, %+v", got, project)
	}
	app := DailyBudget{BudgetMilliUSD: 1000}
	if got := HoldingBudget(app, project); got != app {
		t.Errorf("HoldingBudget() = %+v, want the app's, %+v", got, app)
	}
}
