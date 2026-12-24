# Cost

You pay your model provider for each run of an agent, and your cloud for the cluster. thopus has no cost limit
until you set one.

![When the cost limit is checked. Before each run of an agent, thopus compares what the attempt has cost with the limit. Below the limit the next run starts and its cost is added. At the limit no run starts, and the attempt waits until you raise it.](../drawings/budget-gate.svg)

## Limit the cost of an issue

```yaml {filename="budget.yaml"}
spec:
  taskBudgetUSD: 20   # whole dollars; an example, not advice
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file budget.yaml
```

At the limit, the attempt (a `Task`) waits and says so:

```text
The Task's runs cost $20.41, at its Crew's cap of $20.00; raise the Crew's taskBudgetUSD to go on
```

**What overrules it:** nothing raises it but you. It doesn't stop everything:

| Not stopped | Because |
| --- | --- |
| The run that crosses the limit | The limit is checked before a run |
| A second or third attempt at the issue | Each has the whole budget |
| A model without [a price](../guides/models.md#give-a-model-a-price) | It counts as free |
| The planner, Benchmarks and Scorers | They run outside an issue |

## Get an alert on daily spending

No setting stops at a daily amount. The chart can alert you, with
[Prometheus](../monitoring.md):

```yaml {filename="values.yaml"}
prometheus:
  enabled: true
  rules:
    enabled: true
    dailyBudgetUSD: 50
```

A limit at your model provider is what really stops a day. By hand, [pause the
app](../getting-started/approvals.md#pause-an-app).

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
| `parallel`, issues at once for each crew | App | 3, at most 5 |
| `agentSandboxes.perNode`, agents on one node | Chart | 2 |
| `agentSandboxes.max`, agents in the cluster | Chart | 0: no limit |

**What overrules it:** the smallest of them.

## Run the full checks only before a release

This saves CI time. Each change gets linting and type checks. The tests run on the commit to release:

```yaml {filename="checks.yaml"}
spec:
  checks: BeforeRelease
```

```sh
kubectl patch unit storefront -n webshop --type merge --patch-file checks.yaml
```

A failing test can then reach `main`, but not a release that thopus makes. **What overrules it:** the part's Standard, if it has no light check. In a shared repository only its first
part can set this.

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
| `OverBudget` | Raise `taskBudgetUSD`, or delete the Task |
| `MILLIUSD` is `<none>` | No run has ended, or its model has no price |

## Next steps

- [Models](../guides/models.md): a cheaper model for one role.
- [Write a good issue](../guides/write-issues.md): clear issues need fewer rounds.
