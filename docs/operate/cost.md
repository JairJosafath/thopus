# Cost

You pay your model provider for each run of an agent, and your cloud for the cluster. thopus has no limit in money
until you set one.

![When the cost limit is checked. Before each run of an agent, thopus compares what the attempt has cost with the limit. Below the limit the next run starts and its cost is added. At the limit no run starts, and the attempt waits until you raise it.](../drawings/budget-gate.svg)

| Limit | Holds for | Where |
| --- | --- | --- |
| [A day of a project](#limit-the-day-of-a-whole-project) | All its apps together | **Settings**, **Projects & budgets** |
| [A day of an app](#limit-the-cost-of-a-day) | One app, also one in [a repository you brought](../guides/adopt.md) ([`after v0.34.1`](../reference/status.md)) | The same page, or the app's |
| [An attempt](#limit-the-cost-of-an-attempt) | One try at one issue | The app's *Settings*, or the crew's page |

## Limit the cost of a day

On the app's page, tab *Settings*, type an amount and press *Set budget*:

![An app's settings: autopilot, how many issues at once, and a budget of 20 dollars a day of which 13.73 are spent, and no limit for an attempt yet](../guides/images/crop-app-settings.webp "The settings of an app. Demo data.")

Everything counts: every crew, second attempts, the planner, comparisons and scorers. Once the budget is spent, no new
work starts, and *Decisions* asks you once. Work goes on by itself the next day, at 00:00 UTC, or as soon as you raise
the number.

The day can still cost more than the budget:

| Not stopped | Because |
| --- | --- |
| Runs under way | They finish, and count on the day they end |
| A model without [a price](../guides/models.md#give-a-model-a-price) | It counts as free; the message says how many such runs there were |
| A run whose `Task` someone deletes before it ends | Its cost is never reported |
| Test environments | They have [a budget of their own](../guides/test-environments.md) |

### Limit the day of a whole project

[`after v0.34.1`](../reference/status.md) Go to **Settings**, **Projects & budgets**, and press *Set a daily budget*:

![Projects and budgets. The apps of the project Webshop have cost 7.40 dollars today, and may cost 20 dollars a day](../guides/images/crop-budgets.webp "A project's budget and what it spent today. Demo data.")

An app can have its own budget as well: the lower one stops it first. *Decisions* asks once for the project, however many
apps wait.

Several apps can start a run at the same moment, and each sees only what the ended runs cost. So the day can pass the
budget by what is still running: with four agents at once, by less than four runs.

## Limit the cost of an attempt

This stops one try at an issue once its runs have cost, say, 20 dollars. An issue gets up to three tries, so it can cost
about 60. At the limit the work waits in *Decisions*, and only you raise it.

[`after v0.34.1`](../reference/status.md) On the app's page, tab *Settings*, type an amount under *Cost per attempt* and press *Set limit*. A crew can
have a limit of its own, on its page: *Use the app's again* takes that away.

The run that crosses the limit still finishes: thopus looks before a run, not during it. The planner, comparisons and
scorers work outside an issue. For those, use the limit of a day.

## What a plan costs

[`after v0.33.2`](../reference/status.md)

A plan is looked at [up to three times](../concepts/idea-to-plan.md) before anything is built. Measured on ten ideas with real models:

| | Average for one plan |
| --- | --- |
| One look, as in v0.33.2 | $0.35 |
| With the passes | $3.22, the dearest $4.70 |
| A tiny idea, which has no passes | about $0.35 |

The daily budget counts all of it. When it is spent, the passes stop and the last good plan is used.

## Change how much runs at once

Fewer agents at once spread the bill. They don't lower it. On the app's page, tab *Settings*, *Parallel* is how many
issues each of its crews works on at once: 3 unless you change it, and at most 5. A crew you wrote yourself has
*Issues at once* on its own page.

Whoever runs the cluster also limits [how many agents fit on
it](../advanced/crew.md#limits). *Health* shows how many work now, and how many wait for a place.

## Run the full checks only before a release

This saves CI time. Each change then gets linting and type checks, and the tests run on the commit to release. On the
part's page, under *Run the full check*, choose *Before a release* and press *Save*.

It starts once thopus's pull request with the new checks is merged. A failing test can then reach `main`, but not
a release that thopus makes. If you tag a release yourself, run the full check first: nothing else does. Put in
your commit and version, and tag when `check / full (push)` passes (on GitHub and GitLab it is `check (full)`):

```sh
git push origin COMMIT:refs/heads/release-check/vX.Y.Z
```

**What overrules it:** the part's quality standard, if it has no light check. In a shared repository only its first part
can set this.

## See what you spent

*Cost & performance* compares models on your own merged work: time, rounds and money.

![The Cost and performance page: merged work by model and by size, with how long it took and what it cost](../guides/images/ui-cost.webp "Merged work by model and size, in the UI. Demo data; these numbers are not measurements.")

Each piece of work has its cost on its own page too. [`thopus-session report`](../reference/commands/thopus-session.md)
adds nodes, volumes and CI hours for a period.

### Get an alert on daily spending

With Prometheus in the cluster, thopus can alert you at an amount: [Monitoring by
hand](monitoring.md#3-know-the-four-alerts). The alert stops nothing. A limit at your model provider
does, for all apps at once.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `OverDailyBudget` | Wait until 00:00 UTC, or raise the app's budget |
| `OverProjectDailyBudget` | The same, for the project's |
| `OverBudget` | One attempt is at its limit: [raise it](#limit-the-cost-of-an-attempt) |
| `ModelNotPriced` | Its model server [has no price](../guides/models.md#give-a-model-a-price): give it one, or take the budget away |
| An app costs nothing, though agents work | Their model has no price |

## Next steps

- [Models](../guides/models.md): a cheaper model for one role.
- [Write a good issue](../guides/write-issues.md): clear issues need fewer rounds.
