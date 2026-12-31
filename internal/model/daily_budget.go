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
	"cmp"
	"fmt"
	"slices"
	"time"
)

// An app's daily budget (docs/plans/done/daily-budget.md, #755): once the agent
// runs of a Problem's Tasks cost spec.dailyBudgetUSD in a UTC day, no further
// one starts until the next day or a higher budget. A Project may have one for
// all its apps together (#943), which stops runs the same way.

// ReasonOverDailyBudget is the reason of a Task waiting because its app's runs
// cost the day's budget, and of its Problem's WithinDailyBudget condition.
const ReasonOverDailyBudget = "OverDailyBudget"

// ReasonOverProjectDailyBudget is the reason of a Task waiting because the runs
// of all apps of its project cost the project's budget for the day, and of the
// Project's WithinDailyBudget condition.
const ReasonOverProjectDailyBudget = "OverProjectDailyBudget"

// ReasonWithinBudget is that condition's reason while runs may start.
const ReasonWithinBudget = "WithinBudget"

// AttentionProblem is the status.needsYou kind of the Problem itself.
const AttentionProblem = "Problem"

// MaxTaskSpends is how many Tasks a day's record lists.
const MaxTaskSpends = 500

// budgetTime is how a budget's messages write when the next day starts.
const budgetTime = "2006-01-02 15:04 UTC"

// DailyBudget is an app's budget for the day, or a project's, and what the
// day's runs cost; the zero value is no budget.
type DailyBudget struct {
	// Project is the project's name as a person reads it when the budget is
	// the project's, for all its apps; empty when it is one app's.
	Project        string
	BudgetMilliUSD int64
	SpentMilliUSD  int64
	// RunsWithoutCost counts the day's runs whose cost isn't known: they
	// count as free.
	RunsWithoutCost int
	// ResetsAt is when the next day starts.
	ResetsAt time.Time
}

// Spent reports whether the day's runs cost the budget, so none may start.
func (b DailyBudget) Spent() bool {
	return b.BudgetMilliUSD > 0 && b.SpentMilliUSD >= b.BudgetMilliUSD
}

// Reason is the reason of what waits for the budget.
func (b DailyBudget) Reason() string {
	if b.Project != "" {
		return ReasonOverProjectDailyBudget
	}
	return ReasonOverDailyBudget
}

// WaitsForDay reports whether reason is that of a Task waiting for the next
// day's budget, its app's or its project's.
func WaitsForDay(reason string) bool {
	return reason == ReasonOverDailyBudget || reason == ReasonOverProjectDailyBudget
}

// HoldingBudget is the one of an app's and its project's budget that says
// whether a run of the app may start: the one that is spent. When both are, it
// is the project's, since raising the app's would start nothing. An app with no
// budget has its project's, spent or not.
func HoldingBudget(app, project DailyBudget) DailyBudget {
	if project.Spent() || app.BudgetMilliUSD == 0 {
		return project
	}
	return app
}

// Message says what the day's runs cost and, once that is the budget, until
// when nothing starts.
func (b DailyBudget) Message() string {
	runs, its, raise := "The app's agent runs", "its", "the Problem's dailyBudgetUSD"
	if b.Project != "" {
		runs, its, raise = "The agents of project "+b.Project, "the project's", "the project's budget"
	}
	msg := fmt.Sprintf("%s cost $%.2f of today's $%.2f", runs, dollars(b.SpentMilliUSD), dollars(b.BudgetMilliUSD))
	if b.Spent() {
		msg = fmt.Sprintf("%s cost $%.2f today, at %s daily budget of $%.2f; no run starts until %s, or until you raise %s",
			runs, dollars(b.SpentMilliUSD), its, dollars(b.BudgetMilliUSD), b.ResetsAt.UTC().Format(budgetTime), raise)
	}
	switch b.RunsWithoutCost {
	case 0:
		return msg
	case 1:
		return msg + " (1 more run has no known cost and isn't counted)"
	}
	return msg + fmt.Sprintf(" (%d more runs have no known cost and aren't counted)", b.RunsWithoutCost)
}

func dollars(milliUSD int64) float64 { return float64(milliUSD) / 1000 }

// DailyBudgetNeedsYou is the one item under Needs you for an app whose budget
// is spent while waiting of its Tasks wait for it, since since; none otherwise.
func DailyBudgetNeedsYou(problem string, b DailyBudget, waiting int, since time.Time) []NeedsYou {
	if !b.Spent() || waiting == 0 {
		return nil
	}
	tasks := "1 task waits"
	if waiting > 1 {
		tasks = fmt.Sprintf("%d tasks wait", waiting)
	}
	return []NeedsYou{{Kind: AttentionProblem, Name: problem,
		Question: fmt.Sprintf("Today's budget of $%.2f is spent: the agents cost $%.2f, and %s until %s.",
			dollars(b.BudgetMilliUSD), dollars(b.SpentMilliUSD), tasks, b.ResetsAt.UTC().Format(budgetTime)),
		Recommend: "Wait: the work goes on by itself then. To go on now, raise the app's dailyBudgetUSD.",
		Why:       "No agent run starts past the app's daily budget.", Since: since}}
}

// SpendDay is the UTC day t is in, YYYY-MM-DD, and when the next one starts.
func SpendDay(t time.Time) (day string, next time.Time) {
	y, m, d := t.UTC().Date()
	return t.UTC().Format(time.DateOnly), time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// SpendRun is an agent run a Task recorded.
type SpendRun struct {
	EndedAt time.Time
	// CostMilliUSD is nil when its cost isn't known.
	CostMilliUSD *int64
}

// SpendTask is a Task as TallySpend reads it: the runs it recorded, the
// newest MaxRunRecords, and what all of them cost, those it dropped too.
type SpendTask struct {
	UID             string
	CostMilliUSD    int64
	RunsWithoutCost int
	Runs            []SpendRun
}

// TaskSpend is what one Task's runs cost in a day.
type TaskSpend struct {
	UID             string
	CostMilliUSD    int64
	RunsWithoutCost int
}

// DaySpend is what the agent runs of an app, or of a project's apps, cost in one UTC day: each Task's part,
// and in Deleted the parts of the Tasks that are gone.
type DaySpend struct {
	Day     string
	Tasks   []TaskSpend
	Deleted TaskSpend
}

// Total is what the day's runs cost, and how many have no known cost.
func (s DaySpend) Total() (milliUSD int64, withoutCost int) {
	milliUSD, withoutCost = s.Deleted.CostMilliUSD, s.Deleted.RunsWithoutCost
	for _, t := range s.Tasks {
		milliUSD += t.CostMilliUSD
		withoutCost += t.RunsWithoutCost
	}
	return milliUSD, withoutCost
}

// TallySpend is what the runs of tasks, an app's or a project's, cost on now's UTC day: what those Tasks
// recorded, and what earlier, the record of the last tally, has of Tasks
// deleted since. A Task's part never shrinks within the day, so neither a
// deleted Task, a restarted operator nor a stale read gives budget back.
// The costliest Task comes first.
func TallySpend(earlier DaySpend, tasks []SpendTask, now time.Time) DaySpend {
	day, next := SpendDay(now)
	out := DaySpend{Day: day}
	before := map[string]TaskSpend{}
	if earlier.Day == day {
		out.Deleted = earlier.Deleted
		for _, t := range earlier.Tasks {
			before[t.UID] = t
		}
	}
	for _, t := range tasks {
		part, was := spendOn(t, next.AddDate(0, 0, -1), next), before[t.UID]
		delete(before, t.UID)
		part.CostMilliUSD = max(part.CostMilliUSD, was.CostMilliUSD)
		part.RunsWithoutCost = max(part.RunsWithoutCost, was.RunsWithoutCost)
		if part.CostMilliUSD > 0 || part.RunsWithoutCost > 0 {
			out.Tasks = append(out.Tasks, part)
		}
	}
	for _, gone := range before {
		out.Deleted.CostMilliUSD += gone.CostMilliUSD
		out.Deleted.RunsWithoutCost += gone.RunsWithoutCost
	}
	slices.SortFunc(out.Tasks, func(a, b TaskSpend) int {
		return cmp.Or(cmp.Compare(b.CostMilliUSD, a.CostMilliUSD), cmp.Compare(a.UID, b.UID))
	})
	return out
}

// spendOn is what t's runs that ended from from until until cost. A Task keeps
// its newest runs only: when even the oldest kept one ended in that time, the
// ones it dropped count too, as they may have.
func spendOn(t SpendTask, from, until time.Time) TaskSpend {
	out := TaskSpend{UID: t.UID}
	droppedMilliUSD, droppedWithout, allIn := t.CostMilliUSD, t.RunsWithoutCost, true
	for _, r := range t.Runs {
		in := !r.EndedAt.Before(from) && r.EndedAt.Before(until)
		allIn = allIn && in
		if r.CostMilliUSD == nil {
			droppedWithout--
			if in {
				out.RunsWithoutCost++
			}
			continue
		}
		droppedMilliUSD -= *r.CostMilliUSD
		if in {
			out.CostMilliUSD += *r.CostMilliUSD
		}
	}
	if allIn && len(t.Runs) >= MaxRunRecords {
		out.CostMilliUSD += max(droppedMilliUSD, 0)
		out.RunsWithoutCost += max(droppedWithout, 0)
	}
	return out
}
