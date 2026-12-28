# Plan: a daily budget that stops an app's agents

Issue [#755](https://github.com/JairJosafath/thopus/issues/755).

## Goal

A person says once, on the app, what its agents may cost in a day. When that is spent nothing new starts, the
planner included, until the next day or until they raise it.

## What happened before

`taskBudgetUSD` limits one attempt. Many attempts, the planner, Benchmarks and Scorers had no limit together. The
chart could alert on a day's cost, and stopped nothing.

## Decisions

| # | Topic | Decision | Why |
| --- | --- | --- | --- |
| D1 | The field | `Problem.spec.dailyBudgetUSD`, whole dollars, at least 1. Not in `crewDefaults`. | It is the app's own, not a value Crews get. The schema's minimum is the only rule, so no CEL. |
| D2 | A day | UTC. | So are the Scorer's day, a TestEnvironment's `budgetUSDPerDay` and the usual provider's bill. With the release cadence's zone, changing when releases go out would move the budget too. |
| D3 | What counts | Every agent run of the Tasks of the app's Units, whoever made them, and of its planner. | A person means the app. Leaving a kind out would leave a hole. |
| D4 | What doesn't | Test environments and people's Sessions. | The first have a budget of their own; the second aren't the factory's runs. |
| D5 | When a run counts | On the day it ends. | Its cost is known only then. |
| D6 | The amount | Added up from `status.runs` of the Tasks. `Problem.status.dailySpend` keeps each Task's part by UID; a part never shrinks in the day, and a deleted Task's stays. | A restart loses nothing, as nothing is in memory. A stale read or a deleted Task gives nothing back. |
| D7 | The record's size | The costliest 500 Tasks. | A status must stay small. Past 500 Tasks in a day, only the smallest parts are lost, and only if those Tasks are deleted. |
| D8 | Runs without a price | Free, and counted apart: the message says how many. | As with `taskBudgetUSD`. A guessed price would stop work for a number nobody can check. |
| D9 | Where it stops | In `NextTaskStep`, before a run starts or resumes, after a pause and the Task's own cap. | One place for every kind of Task. The next day doesn't lift the Task's own cap, so that one speaks first. |
| D10 | A run under way | Goes on to its end. | Stopping it loses paid work. The docs say that the day can go over by it. |
| D11 | Going on | The Task looks again when the next day starts. A change of the budget wakes the app's Tasks. | No polling, and no wait after a raise. |
| D12 | "Needs you" | One entry for the app, only while a Task waits, whatever the autopilot. | Ten waiting Tasks are one question. |
| D13 | A Task reads its Problem | `taskTurn.dailyFacts` does, and is named in the guard that keeps work kinds from reading Problems, beside the pause. | The limit is the app's money, not what the Unit's work is. A copy on each Crew would come later than the run that spent it, and planner runs have no Crew. |
| D14 | The UI | Shows the amount, when it goes on, and the decision. With actions on, the app's *Settings* set, raise and remove it (a second pull request). | A decision a person is asked for should be theirs to make where they read it. It is one more number on the path that `parallel` takes, so no new permission. |
| D15 | Taking it off in the UI | A button of its own, *Remove budget*. An emptied field does nothing. | A money limit must not go by accident. |

An upgrade changes nothing: without `dailyBudgetUSD` nothing is read or recorded.

## Steps

1. The API: the field, `status.dailySpend`, the condition `WithinDailyBudget`, and the generated CRDs.
2. The rules: `model.TallySpend`, `model.DailyBudget` and the gate in `NextTaskStep`, with table tests.
3. The controllers: the Problem records the day, each Task reads it before a run, with envtest specs.
4. The UI: the setting, the app's cost line, the Problem's cost panel and the decision.
5. The docs: cost, design, conditions, crews, configuration and troubleshooting.

## Done when

The table tests and specs that name #755 pass. Their output:
[755-daily-budget.txt](../../screenshots/755-daily-budget.txt). The UI, from its demo data:

| | Before | After |
| --- | --- | --- |
| The app | ![The app's page with its cost so far](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-app-before.png) | ![The app's page, which also says what today cost and until when nothing starts](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-app-after.png) |
| Decisions | ![The decisions, without the budget](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-decisions-before.png) | ![The decision to raise today's budget or wait, with the amount and the time](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-decisions-after.png) |
| Settings | ![The app's settings: autopilot, parallel and releases](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-settings-before.png) | ![The app's settings, with a budget per day](https://github.com/JairJosafath/thopus/raw/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/755-daily-budget-settings-after.png) |
