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
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

// budgetNow is noon on a day for the daily-budget tables.
var budgetNow = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func budgetToday() time.Time { return budgetNow.Truncate(24 * time.Hour) }

// The words of a budget: what is spent, when work goes on, and the runs that
// have no price (#755).
func TestDailyBudget755(t *testing.T) {
	t.Parallel()
	reset := budgetToday().AddDate(0, 0, 1)
	tests := []struct {
		name    string
		budget  DailyBudget
		spent   bool
		message string
	}{
		{"no budget is never spent", DailyBudget{SpentMilliUSD: 90_000}, false, ""},
		{"below it", DailyBudget{BudgetMilliUSD: 20_000, SpentMilliUSD: 19_999, ResetsAt: reset}, false,
			"The app's agent runs cost $20.00 of today's $20.00"},
		{"at it", DailyBudget{BudgetMilliUSD: 20_000, SpentMilliUSD: 20_000, ResetsAt: reset}, true,
			"The app's agent runs cost $20.00 today, at its daily budget of $20.00; no run starts until " +
				"2026-12-25 00:00 UTC, or until you raise the Problem's dailyBudgetUSD"},
		{"over it, with runs without a price", DailyBudget{BudgetMilliUSD: 20_000, SpentMilliUSD: 21_340,
			RunsWithoutCost: 2, ResetsAt: reset}, true,
			"The app's agent runs cost $21.34 today, at its daily budget of $20.00; no run starts until " +
				"2026-12-25 00:00 UTC, or until you raise the Problem's dailyBudgetUSD " +
				"(2 more runs have no known cost and aren't counted)"},
		{"only runs without a price", DailyBudget{BudgetMilliUSD: 20_000, RunsWithoutCost: 1, ResetsAt: reset}, false,
			"The app's agent runs cost $0.00 of today's $20.00 (1 more run has no known cost and isn't counted)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.budget.Spent(); got != tt.spent {
				t.Errorf("Spent() = %v, want %v", got, tt.spent)
			}
			if got := tt.budget.Message(); tt.message != "" && got != tt.message {
				t.Errorf("Message() = %q, want %q", got, tt.message)
			}
		})
	}
}

// A day is UTC, wherever the clock is.
func TestSpendDay755(t *testing.T) {
	t.Parallel()
	west := time.FixedZone("UTC-8", -8*60*60)
	tests := []struct {
		at   time.Time
		day  string
		next time.Time
	}{
		{budgetNow, "2026-12-24", time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
		{budgetToday(), "2026-12-24", time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 31, 17, 0, 0, 0, west), "2027-01-01", time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		if day, next := SpendDay(tt.at); day != tt.day || !next.Equal(tt.next) {
			t.Errorf("SpendDay(%v) = %s, %v, want %s, %v", tt.at, day, next, tt.day, tt.next)
		}
	}
}

func TestTallySpend755(t *testing.T) {
	t.Parallel()
	run := func(at time.Time, milliUSD int64) SpendRun { return SpendRun{EndedAt: at, CostMilliUSD: &milliUSD} }
	yesterday := budgetToday().Add(-time.Second)
	task := func(uid string, runs ...SpendRun) SpendTask {
		out := SpendTask{UID: uid, Runs: runs}
		for _, r := range runs {
			if r.CostMilliUSD == nil {
				out.RunsWithoutCost++
			} else {
				out.CostMilliUSD += *r.CostMilliUSD
			}
		}
		return out
	}
	full := make([]SpendRun, MaxRunRecords)
	for i := range full {
		full[i] = run(budgetNow, 10)
	}
	busy := task("busy", full...)
	busy.CostMilliUSD += 500 // of runs it no longer lists
	since := busy
	since.Runs = append([]SpendRun{run(yesterday, 10)}, full[1:]...)
	tests := []struct {
		name    string
		earlier DaySpend
		tasks   []SpendTask
		want    DaySpend
	}{
		{"nothing ran", DaySpend{}, []SpendTask{task("a")}, DaySpend{Day: "2026-12-24"}},
		{"every Task's runs that ended today, the costliest first", DaySpend{},
			[]SpendTask{task("a", run(yesterday, 9000), run(budgetToday(), 1000)), task("b", run(budgetNow, 2000), run(budgetNow, 500))},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "b", CostMilliUSD: 2500}, {UID: "a", CostMilliUSD: 1000}}}},
		{"a run without a price is free, and counted", DaySpend{}, []SpendTask{task("a", SpendRun{EndedAt: budgetNow})},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "a", RunsWithoutCost: 1}}}},
		{"a deleted Task stays counted",
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "gone", CostMilliUSD: 3000, RunsWithoutCost: 1}},
				Deleted: TaskSpend{CostMilliUSD: 100}},
			[]SpendTask{task("a", run(budgetNow, 1000))},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "a", CostMilliUSD: 1000}},
				Deleted: TaskSpend{CostMilliUSD: 3100, RunsWithoutCost: 1}}},
		{"a stale read of a Task gives nothing back",
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "a", CostMilliUSD: 3000}}},
			[]SpendTask{task("a", run(budgetNow, 1000))},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "a", CostMilliUSD: 3000}}}},
		{"the next day starts at nothing",
			DaySpend{Day: "2026-12-23", Tasks: []TaskSpend{{UID: "a", CostMilliUSD: 3000}}, Deleted: TaskSpend{CostMilliUSD: 100}},
			[]SpendTask{task("a", run(yesterday, 3000))}, DaySpend{Day: "2026-12-24"}},
		{"runs a Task no longer lists count when they may be today's", DaySpend{}, []SpendTask{busy},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "busy", CostMilliUSD: 10*MaxRunRecords + 500}}}},
		{"and not when one it lists is older", DaySpend{}, []SpendTask{since},
			DaySpend{Day: "2026-12-24", Tasks: []TaskSpend{{UID: "busy", CostMilliUSD: 10 * (MaxRunRecords - 1)}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := TallySpend(tt.earlier, tt.tasks, budgetNow)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("TallySpend() = %+v, want %+v", got, tt.want)
			}
			if again := TallySpend(got, tt.tasks, budgetNow); !reflect.DeepEqual(again, got) {
				t.Errorf("a second tally = %+v, want the first, %+v", again, got)
			}
		})
	}
}

// A spent day starts no run and resumes none, whatever kind of Task asks; a
// run under way goes on, and what needs no agent does too.
func TestNextTaskStepOverDailyBudget755(t *testing.T) {
	t.Parallel()
	reset := budgetToday().AddDate(0, 0, 1)
	spent := DailyBudget{BudgetMilliUSD: 20_000, SpentMilliUSD: 20_000, ResetsAt: reset}
	raised := DailyBudget{BudgetMilliUSD: 30_000, SpentMilliUSD: 20_000, ResetsAt: reset}
	pending := TaskFacts{Phase: TaskPending, Protected: true, UnitReady: true, Round: 1, MaxRounds: 3}
	with := func(f TaskFacts, change func(*TaskFacts)) TaskFacts {
		change(&f)
		return f
	}
	implementing := func(run RunState) TaskFacts {
		return TaskFacts{Phase: TaskImplementing, Round: 1, MaxRounds: 3, Run: run}
	}
	reviewing := TaskFacts{Phase: TaskChecking, Round: 1, MaxRounds: 3, Checks: "success"}
	tests := []struct {
		name   string
		facts  TaskFacts
		daily  DailyBudget
		want   TaskAction
		reason string
	}{
		{"round 1", pending, spent, ActionWait, ReasonOverDailyBudget},
		{"a review", reviewing, spent, ActionWait, ReasonOverDailyBudget},
		{"a planner", TaskFacts{Plan: true, Phase: TaskPending, Round: 1, MaxRounds: 3}, spent, ActionWait, ReasonOverDailyBudget},
		{"before a full house and an unavailable agent", with(pending, func(f *TaskFacts) {
			f.NoFreeSlot, f.AgentBackIn = true, time.Minute
		}), spent, ActionWait, ReasonOverDailyBudget},
		{"after the Task's own cap, which the next day doesn't lift", with(pending, func(f *TaskFacts) {
			f.CostMilliUSD, f.BudgetMilliUSD = 1000, 1000
		}), spent, ActionWait, ReasonOverBudget},
		{"after a pause", with(pending, func(f *TaskFacts) { f.Pause = "Crew x paused its runs" }), spent, ActionWait, ReasonPaused},
		{"not a run under way", implementing(RunState{Started: true}), spent, ActionWait, ""},
		{"not a pushed round's pull request", implementing(RunState{Started: true, Done: true,
			Result: &RunResult{Commit: "abc"}}), spent, ActionOpenPR, ""},
		{"a raised budget starts it", pending, raised, ActionStartImplement, ""},
		{"no budget changes nothing", pending, DailyBudget{}, ActionStartImplement, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.facts.Unit, tt.facts.Daily = "photo-editor", tt.daily
			got := NextTaskStep(tt.facts)
			if got.Action != tt.want || got.Reason != tt.reason {
				t.Fatalf("NextTaskStep() = %+v, want %s, reason %q", got, tt.want, tt.reason)
			}
			if tt.reason == ReasonOverDailyBudget && (!got.RetryAt.Equal(reset) || got.SlotWait || got.Message != spent.Message()) {
				t.Errorf("NextTaskStep() = %+v, want it to go on at %v, hold no slot place and say what is spent", got, reset)
			}
		})
	}
}

// The app asks once, however many Tasks wait, and only while one does.
func TestDailyBudgetNeedsYou755(t *testing.T) {
	t.Parallel()
	b := DailyBudget{BudgetMilliUSD: 20_000, SpentMilliUSD: 21_340, ResetsAt: budgetToday().AddDate(0, 0, 1)}
	if got := DailyBudgetNeedsYou("shop", b, 0, budgetNow); got != nil {
		t.Errorf("with nothing waiting: %+v, want none", got)
	}
	if got := DailyBudgetNeedsYou("shop", DailyBudget{BudgetMilliUSD: 30_000, SpentMilliUSD: 21_340}, 3, budgetNow); got != nil {
		t.Errorf("below the budget: %+v, want none", got)
	}
	got := DailyBudgetNeedsYou("shop", b, 3, budgetNow)
	if len(got) != 1 || got[0].Kind != AttentionProblem || got[0].Name != "shop" || !got[0].Since.Equal(budgetNow) ||
		got[0].Question != "Today's budget of $20.00 is spent: the agents cost $21.34, and 3 tasks wait until 2026-12-25 00:00 UTC." ||
		!strings.Contains(got[0].Recommend, "raise the app's dailyBudgetUSD") {
		t.Errorf("DailyBudgetNeedsYou() = %+v", got)
	}
	if one := DailyBudgetNeedsYou("shop", b, 1, budgetNow); !strings.Contains(one[0].Question, "and 1 task waits until") {
		t.Errorf("with one waiting: %q", one[0].Question)
	}
}

// A project's budget says whose it is, what it is and when work goes on, and
// names no field (#943).
func TestProjectBudgetWords943(t *testing.T) {
	t.Parallel()
	b := DailyBudget{Project: "Webshop", BudgetMilliUSD: 50_000, SpentMilliUSD: 3_000, ResetsAt: budgetToday().AddDate(0, 0, 1)}
	if got, want := b.Message(), "The agents of project Webshop cost $3.00 of today's $50.00"; got != want {
		t.Errorf("below it: %q, want %q", got, want)
	}
	b.SpentMilliUSD, b.RunsWithoutCost = 51_300, 1
	if got, want := b.Message(), "The agents of project Webshop cost $51.30 today, at the project's daily budget of $50.00; "+
		"no run starts until 2026-12-25 00:00 UTC, or until you raise the project's budget "+
		"(1 more run has no known cost and isn't counted)"; got != want {
		t.Errorf("over it: %q, want %q", got, want)
	}
}

// An app stops at its own budget or its project's, whichever is spent first
// (#943): each lower than the other, and each unset.
func TestHoldingBudget943(t *testing.T) {
	t.Parallel()
	reset := budgetToday().AddDate(0, 0, 1)
	budget := func(project string, usd, milliUSD int64) DailyBudget {
		return DailyBudget{Project: project, BudgetMilliUSD: usd * 1000, SpentMilliUSD: milliUSD, ResetsAt: reset}
	}
	tests := []struct {
		name string
		// The budgets in dollars, 0 for none, and what the app and all of the
		// project's apps cost, in thousandths.
		app, project           int64
		appSpent, projectSpent int64
		reason                 string
	}{
		{"neither is set", 0, 0, 900_000, 900_000, ""},
		{"neither is spent", 5, 20, 4_999, 19_999, ""},
		{"the app's is lower, and spent", 5, 20, 5_000, 5_000, ReasonOverDailyBudget},
		{"the project's is lower, and spent", 20, 5, 5_000, 5_000, ReasonOverProjectDailyBudget},
		{"the app's is lower, and other apps spent the project's", 5, 20, 1_000, 20_000, ReasonOverProjectDailyBudget},
		{"other apps spent it, and this one nothing", 5, 20, 0, 20_000, ReasonOverProjectDailyBudget},
		{"only the app's is set", 5, 0, 5_000, 90_000, ReasonOverDailyBudget},
		{"only the project's is set", 0, 5, 1_000, 5_000, ReasonOverProjectDailyBudget},
		{"both are spent: raising the app's alone would start nothing", 5, 20, 5_000, 20_000, ReasonOverProjectDailyBudget},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			daily := HoldingBudget(budget("", tt.app, tt.appSpent), budget("Webshop", tt.project, tt.projectSpent))
			got := NextTaskStep(TaskFacts{Unit: "photo-editor", Phase: TaskPending, Protected: true, UnitReady: true,
				Round: 1, MaxRounds: 3, Daily: daily})
			if got.Reason != tt.reason {
				t.Fatalf("NextTaskStep() = %+v, want reason %q", got, tt.reason)
			}
			if tt.reason == "" {
				if got.Action != ActionStartImplement {
					t.Errorf("NextTaskStep() = %+v, want a run to start", got)
				}
				return
			}
			if got.Action != ActionWait || !got.RetryAt.Equal(reset) || got.Message != daily.Message() {
				t.Errorf("NextTaskStep() = %+v, want a wait until %v that says what is spent", got, reset)
			}
		})
	}
}

// How far a day can go over a project's budget (#943). Each Task that wants a
// run sees the runs that ended, of every app, and none that is under way. So
// all that look at the same moment start, and the day ends below the budget
// plus what the runs under way at the last start cost: with n agents at once,
// n runs at most.
func TestProjectBudgetOvershoot943(t *testing.T) {
	t.Parallel()
	const budgetMilliUSD = 10_000
	type agent struct {
		app  string
		cost int64 // of its run under way, 0 while it has none
	}
	// day runs agents until none may start and none works, and returns what the
	// day cost and what the runs under way at the last start did. pick chooses
	// whose turn it is, cost what a run costs.
	day := func(t *testing.T, agents []agent, pick func(n int) int, cost func() int64) (total, underWay int64) {
		t.Helper()
		ended := map[string]SpendTask{}
		for range 10_000 {
			tasks := make([]SpendTask, 0, len(ended))
			for _, done := range ended {
				tasks = append(tasks, done)
			}
			b := DailyBudget{Project: "Webshop", BudgetMilliUSD: budgetMilliUSD}
			b.SpentMilliUSD, _ = TallySpend(DaySpend{}, tasks, budgetNow).Total()
			step := NextTaskStep(TaskFacts{Unit: "photo-editor", Phase: TaskPending, Protected: true, UnitReady: true,
				Round: 1, MaxRounds: 3, Daily: HoldingBudget(DailyBudget{}, b)})
			var working int64
			for _, a := range agents {
				working += a.cost
			}
			if step.Action != ActionStartImplement && working == 0 {
				return b.SpentMilliUSD, underWay
			}
			a := &agents[pick(len(agents))]
			switch {
			case a.cost > 0:
				run := a.cost
				done := ended[a.app]
				done.UID, done.CostMilliUSD = a.app, done.CostMilliUSD+run
				done.Runs = append(done.Runs, SpendRun{EndedAt: budgetNow, CostMilliUSD: &run})
				ended[a.app], a.cost = done, 0
			case step.Action == ActionStartImplement:
				a.cost = cost()
				underWay = working + a.cost
			}
		}
		t.Fatal("the day never ended")
		return 0, 0
	}

	t.Run("six agents of three apps start at the same moment", func(t *testing.T) {
		t.Parallel()
		// One run brings the day to a tenth of a cent below the budget; then
		// all six look, start, and end.
		agents := []agent{{app: "a"}, {app: "a"}, {app: "b"}, {app: "b"}, {app: "c"}, {app: "c"}}
		turn, costs := -1, []int64{budgetMilliUSD - 1, 4_000}
		order := []int{0, 0, 0, 1, 2, 3, 4, 5}
		pick := func(n int) int {
			turn++
			if turn < len(order) {
				return order[turn]
			}
			return turn % n
		}
		cost := func() int64 {
			c := costs[0]
			costs = costs[min(1, len(costs)-1):]
			return c
		}
		total, underWay := day(t, agents, pick, cost)
		if underWay != 6*4_000 || total != budgetMilliUSD-1+6*4_000 {
			t.Errorf("the day cost %d with %d under way at the last start, want all six runs over the budget and no seventh", total, underWay)
		}
	})

	t.Run("any order of starts and ends", func(t *testing.T) {
		t.Parallel()
		for seed := range uint64(200) {
			r := rand.New(rand.NewPCG(seed, 943))
			agents := make([]agent, 1+r.IntN(8))
			for i := range agents {
				agents[i].app = string(rune('a' + r.IntN(3)))
			}
			total, underWay := day(t, agents, r.IntN, func() int64 { return 1 + r.Int64N(3_000) })
			if total < budgetMilliUSD || total >= budgetMilliUSD+underWay {
				t.Errorf("seed %d: the day cost %d, want at least %d and less than %d more", seed, total, budgetMilliUSD, underWay)
			}
		}
	})
}
