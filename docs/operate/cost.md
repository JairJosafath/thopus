# Cost

You pay your model provider for each run of an agent, and your cloud for the cluster. thopus has no cost limit
until you set one.

![When the cost limit is checked. Before each run of an agent, thopus compares what the attempt has cost with the limit. Below the limit the next run starts and its cost is added. At the limit no run starts, and the attempt waits until you raise it.](../drawings/budget-gate.svg)

## Limit the cost of an attempt

Stop an attempt once its runs have cost 20 dollars. An issue gets up to three, so it can cost about 60:

```yaml {filename="budget.yaml"}
spec:
  crewDefaults:
    taskBudgetUSD: 20   # whole dollars; an example, not advice
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file budget.yaml
```

Later parts have it too. `spec.taskBudgetUSD` on a crew wins.
At the limit, the attempt (a `Task`) waits and says so:

```text
The Task's runs cost $20.41, at its Crew's cap of $20.00; raise the Crew's taskBudgetUSD to go on
```

Only you raise the limit. It doesn't stop everything:

| Not stopped | Because |
| --- | --- |
| The run that crosses the limit | The limit is checked before a run |
| A second or third attempt at the issue | Each has the whole budget |
| A model without [a price](../guides/models.md#give-a-model-a-price) | It counts as free |
| The planner, Benchmarks and Scorers | They run outside an issue; [a daily budget](#limit-the-cost-of-a-day) stops them too |

## Limit the cost of a day

Stop the app once all its agents together have cost 50 dollars today:

```yaml {filename="day.yaml"}
spec:
  dailyBudgetUSD: 50   # whole dollars; an example, not advice
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file day.yaml
```

Everything counts: every crew, second attempts, the planner, Benchmarks and Scorers. Deleting a `Task` gives
nothing back. Once the budget is spent, each `Task` waits and says so:

```text
The app's agent runs cost $51.30 today, at its daily budget of $50.00; no run starts until 2026-12-25 00:00 UTC, or until you raise the Problem's dailyBudgetUSD
```

The app's page shows the amount, and *Decisions* asks you once. The work goes on by itself the next day, which
starts at 00:00 UTC. To go on now, raise the number with the same command, or under *Settings* on the
app's page if the UI's [actions](access.md#let-people-act-in-the-ui) are on.

The day can still cost more than the budget:

| Not stopped | Because |
| --- | --- |
| Runs under way | They finish, and count on the day they end |
| A model without [a price](../guides/models.md#give-a-model-a-price) | It counts as free; the message says how many such runs there were |
| A run whose `Task` you delete before it ends | Its cost is never reported |
| Test environments | They have [a budget of their own](../guides/test-environments.md) |

### Limit the day of a whole project

[`after v0.34.1`](../reference/status.md)

A project can have a budget too, for all its apps together: the same `dailyBudgetUSD`, on the project. Set it in
the UI, *Settings*, *Projects & budgets*, or use the command above with `project` in place of `problem`, and the
project's name.

It counts the same costs as an app's budget and waits the same way. An app can have its own budget as well: the
lower one stops it first. *Decisions* asks once for the project, however many apps wait. Work goes on at 00:00 UTC, or
as soon as you raise the number.

Several apps can start a run at the same moment. Each sees what the ended runs cost, not what the others are spending
right now. So the day can pass the budget by what the runs under way still cost: with four agents at once, by less than
four runs.

## What a plan costs

[`after v0.33.2`](../reference/status.md)

A plan is looked at [up to three times](../concepts/idea-to-plan.md) before anything is built. Measured on ten ideas with real models:

| | Average for one plan |
| --- | --- |
| One look, as in v0.33.2 | $0.35 |
| With the passes | $3.22, the dearest $4.70 |
| A tiny idea, which has no passes | about $0.35 |

The daily budget counts all of it. When it is spent, the passes stop and the last good plan is used.

## Get an alert on daily spending

The chart can also alert you, if your cluster has Prometheus with
prometheus-operator. Add this to your settings file:

```yaml {filename="values.yaml"}
prometheus:
  enabled: true
  rules:
    enabled: true
    dailyBudgetUSD: 50
```

Then apply the file and let Prometheus read the numbers, as in section 1 of [Monitoring](monitoring.md). Until
then there is no alert.

The alert stops nothing. A limit at your model provider covers all apps at once. By hand, [pause the
app](../guides/approvals.md#pause-an-app).

## Change how much runs at once

Fewer agents at once spread the bill. They don't lower it.

```yaml {filename="parallel.yaml"}
spec:
  parallel: 1
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file parallel.yaml
```

| Setting | Where | Default |
| --- | --- | --- |
| `parallel`, issues at once for each crew | App | 3, at most 5. On a crew you wrote, set it on the crew: 1 by default |
| `agentSandboxes.perNode`, agents on one node | Chart | 2 |
| `agentSandboxes.max`, agents in the cluster | Chart | 0: no limit |

Each limit holds by itself. With `perNode` 2 and three nodes, at most six agents work at once.

## Run the full checks only before a release

This saves CI time. Each change gets linting and type checks. The tests run on the commit to release:

```yaml {filename="checks.yaml"}
spec:
  checks: BeforeRelease
```

```sh
kubectl patch unit storefront -n webshop --type merge --patch-file checks.yaml
```

It starts once thopus's pull request with the new checks is merged. A failing test can then reach `main`, but not
a release that thopus makes. If you tag a release yourself, run the full check first: nothing else does. Put in
your commit and version, and tag when `check / full (push)` passes (on GitHub and GitLab it is `check (full)`):

```sh
git push origin COMMIT:refs/heads/release-check/vX.Y.Z
```

**What overrules it:** the part's Standard, if it has no light check. In a shared repository only its first part
can set this.

## See what you spent

This lists each attempt, in thousandths of a dollar:

```sh
kubectl get tasks -n webshop --sort-by=.status.costMilliUSD \
  -o custom-columns='TASK:.metadata.name,ISSUE:.spec.issue,ROUND:.status.round,MILLIUSD:.status.costMilliUSD'
```

![The Cost and performance page: merged work by model and by size, with how long it took and what it cost](../guides/images/ui-cost.webp "Merged work by model and size, in the UI. Demo data; these numbers are not measurements.")

[`thopus-session report`](../reference/commands/thopus-session.md) adds nodes, volumes and CI hours for a
period.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `OverBudget` | Raise `taskBudgetUSD`, where you set it. Or delete the Task to stop: the issue then waits until you label it `status/ready`, and that attempt has a whole new budget |
| `OverDailyBudget` | Wait until 00:00 UTC, or raise the app's `dailyBudgetUSD` |
| `OverProjectDailyBudget` | The same, for [the project's](#limit-the-day-of-a-whole-project) `dailyBudgetUSD` |
| `MILLIUSD` is `<none>` | No run has ended, or its model has no price |

## Next steps

- [Models](../guides/models.md): a cheaper model for one role.
- [Write a good issue](../guides/write-issues.md): clear issues need fewer rounds.
