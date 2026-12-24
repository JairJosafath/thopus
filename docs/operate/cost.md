# Control cost

A Crew has **no cost limit until you set one**: `taskBudgetUSD` is unset by default.
Set it before you hand over a lot of issues, run ten of them, and read what those cost.
There is no published figure for what one change costs: it depends on your code, your
issues and your models. This page helps you measure your own.

## What drives the bill

You get two bills: your model provider's, and one for the machines of the cluster.
The model's grows with each run of an agent:

| What | How it adds up |
| --- | --- |
| **Rounds** | Each round is a run of the implementer, and one of the reviewer once CI is green. A Task may take three rounds (the implementer's `maxRounds`), and the Crew may start three Tasks for one issue |
| **The model of each role** | The chart gives the planner, the designer and the reviewer Opus, and the implementer Sonnet |
| **Extra agents in a Crew** | A triager, a spec writer and a verifier each add runs. A Crew has none of them until you name them |
| **Size and clearness of the issue** | An issue that asks for one thing, with a checklist, needs fewer rounds ([Write issues](../guides/write-issues.md)) |
| **Planning** | Each request to an app is a round of its planner |
| **Benchmarks and Scorers** | They run agents too, within limits of their own |

The cluster's bill grows with its nodes. You pay for those when nobody works,
too: the chart's defaults ask for about 2.1 CPU and 3.4 GiB with no agent running.

## What you need

- A Crew, and `kubectl` for its project. The examples use Crew `orders-cli` in
  `webshop`.
- For the settings of the chart: your settings in a file
  ([Change a setting](../install/upgrade.md#change-a-setting)).
- If your agents use another model than Claude's: [a price for
  it](../guides/models.md#give-a-model-a-price). Without one its runs count as free,
  and no limit here stops them.

## The switches

| Switch | Where | Default | What it does |
| --- | --- | --- | --- |
| `taskBudgetUSD` | Crew | none | A Task that has cost this much starts no further run, and waits with reason `OverBudget` |
| `parallel` | Crew | 1; 3 in a Crew that a planner made | How many issues it works on at once, 1 to 5 |
| `paused`, and `pauseRuns` with it | Crew | `false` | Takes no new issue; `pauseRuns` also stops the running agents, which save their work |
| `agents.<role>.model` | chart | Opus or Sonnet, as above | The model of the project's Agent for that role |
| `agentSandboxes.perNode` | chart | 2 | How many agents work on one node at once |
| `agentSandboxes.max` | chart | 0, no limit | How many work at once in the whole cluster |
| `prometheus.rules.dailyBudgetUSD` | chart | 50, with the rules off | [An alert](../monitoring.md#3-know-the-four-alerts) when a project costs more in a day. It stops nothing |
| `limits.budgetUSDPerDay` | TestEnvironment | none: you must set it for rented machines | What those machines may cost in a day. At the limit no new one starts |
| A spending limit | at your model provider, if it has one | | The only limit that doesn't depend on thopus |

**Fewer agents at once spread the bill, and don't lower it.** The work costs the same,
later. Only a budget, a cheaper model, fewer rounds or a pause make it smaller.

### What `taskBudgetUSD` doesn't stop

- **The run that crosses it.** It is checked before a run starts, so a Task can end
  above it.
- **A second Task for the same issue.** Each Task has the whole budget.
- **A run that reports no cost**, and work that no Crew started: the planner's rounds,
  Benchmarks and Scorers. A Benchmark must have a `budgetUSD` of its own. A Scorer starts
  at most 50 runs a day (`maxPerDay`), and has a `budgetUSD` for each day if you set one.

## 1. Set a limit

Choose what you are ready to lose on one Task. The 10 here is an example, not advice:

```bash
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"taskBudgetUSD":10,"parallel":1}}'
```

**To undo it,** patch it with `"taskBudgetUSD":null`.

## 2. Try it with ten issues

1. Write ten issues of the kind that you mean to hand over, small ones and a large
   one, and note the time. Label them `status/ready`.
2. When they are done, list what each Task cost, in thousandths of a US dollar:

   ```bash
   kubectl -n webshop get tasks --sort-by=.status.costMilliUSD \
     -o custom-columns='TASK:.metadata.name,ISSUE:.spec.issue,PHASE:.status.phase,ROUND:.status.round,MILLIUSD:.status.costMilliUSD'
   ```

3. Look at the most expensive ones. Three rounds point at an issue that was unclear, or
   at a check that fails for another reason. [Get better
   results](../guides/better-results.md) says what to change.
4. Set `taskBudgetUSD` a little above the most expensive one that was worth it.

*Cost & performance* in the UI shows the same for the merged Tasks, by model and by
size.

![The Cost and performance page: merged work by model and by size, with how long it took and what it cost](../guides/images/ui-cost.webp "Compare your models on work of the same size. Demo data; these numbers are not measurements.")

Ten issues say something about your next ten, and little about a year. Read the
numbers again after you change a model.

## 3. Make a report

`thopus-session report` counts what the factory did in a period, and what the install
used. It reads the cluster and changes nothing there. You need:

- a `kubectl` login that may list the nodes, pods, volumes, Services, Tasks and
  Units of the whole cluster;
- the command [`thopus-session`](../reference/commands/thopus-session.md). For Linux,
  `thopus-session-linux-amd64` and `-arm64` are files of the
  [release](https://github.com/JairJosafath/thopus/releases/latest). Elsewhere, run
  `go run ./cmd/thopus-session` in a clone, in its place.

1. For an estimate in money, copy
   [prices.example.yaml](../../deploy/dedicated/prices.example.yaml), in a clone, and
   write what you pay. The numbers in the example are made up.

   ```bash
   cp deploy/dedicated/prices.example.yaml prices.yaml
   ```

2. Run it for a period that is over, such as the last month:

   ```bash
   thopus-session report --name 2026-11 --dir usage \
     --from 2026-11-01T00:00:00Z --to 2026-12-01T00:00:00Z \
     --usage --prices prices.yaml
   ```

   Leave `--prices` out to see only what was used. `--usage` needs `--from`, and
   covers the whole install: it refuses `--namespace`.

## See that it worked

`usage/2026-11.md` has a section *What a merged Task cost*, with the median for each
size of change, and *What the install used*. `usage/2026-11.json` has the same numbers
for a program.

| Part of *What the install used* | What it says | What it misses |
| --- | --- | --- |
| Nodes, by type and hours | How long each node has been there, by its `node.kubernetes.io/instance-type` label. | A node that came and went before you ran the report. |
| Baseline | What the factory's own pods ask for when there is no work, in namespaces `thopus-system` and `gitea` (`--baseline-namespaces`). | |
| Agent sandbox hours | From each Task's record of its runs. | Runs on old releases that recorded no start. They are counted apart. |
| CI runner hours, volumes, load balancers | What is there now, since it was made. | Those that are gone already, so the real number is higher. |
| Model spend | What the agents' runs reported. This is your model provider's bill, not the cluster's. | Runs that reported no cost. They are counted apart. |

With prices, the report adds *A month at the prices given*: the period's use at
your prices, as if it had gone on for 730 hours. Anything that has no price is
named and left out of the sum. It is never counted as free.

Set it beside the real bills. The difference is what the report can't see, such as
network traffic, snapshots, gateways and support.

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| A Task waits with `OverBudget` | It reached the limit. Raise the Crew's `taskBudgetUSD` and it goes on, or delete the Task. |
| `MILLIUSD` is `<none>` | No run of that Task has ended yet, or none reported a cost. For a model other than Claude's, [give it a price](../guides/models.md#give-a-model-a-price). |
| The report's model spend is far below the provider's bill | Look at the runs that it counts apart, and at who else uses the same key. |
| The bill rises, and you need to stop now | [Stop everything at once](../help/faq.md#how-do-i-stop-everything-at-once). |

## Next steps

- [Monitor the factory](../monitoring.md): hear of an expensive day while it goes on.
- [Choose models and providers](../guides/models.md): a cheaper model for one role.
- [Compare setups with a Benchmark](../guides/benchmarks.md): the same issues, two
  models, and a limit on what it may cost.
