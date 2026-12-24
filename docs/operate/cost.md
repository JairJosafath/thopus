# See what the install costs

An install has two bills: the cluster's, from whoever you rent it from, and the
model's, from your model provider. This page makes a report of what the factory
used in a period, and turns it into an estimate with your own prices.

## What you need

- A `kubectl` login that may list the nodes, pods, volumes, Services, Tasks and
  Units of the whole cluster. The report changes nothing there.
- The command [`thopus-session`](../reference/commands/thopus-session.md). On
  Linux, it is a file of the
  [release](https://github.com/JairJosafath/thopus/releases/latest),
  `thopus-session-linux-amd64` or `-arm64`. Elsewhere, run
  `go run ./cmd/thopus-session` in a clone, in its place.

## Make the report

1. For an estimate in money, copy
   [prices.example.yaml](../../deploy/dedicated/prices.example.yaml) and write
   what you pay. The numbers in the example are made up.

   ```bash
   cp deploy/dedicated/prices.example.yaml prices.yaml
   ```

2. Run it for a period that is over, such as the last month:

   ```bash
   thopus-session report --name 2026-11 --dir usage \
     --from 2026-11-01T00:00:00Z --to 2026-12-01T00:00:00Z \
     --usage --prices prices.yaml
   ```

   Leave `--prices` out to see only what was used. `--usage` always needs
   `--from`, and covers the whole install: it refuses `--namespace`.

**See that it worked.** `usage/2026-11.md` has a section *What the install used*.
`usage/2026-11.json` has the same numbers for a program, under `usage`.

## Read it

| Part | What it says | What it misses |
| --- | --- | --- |
| Nodes, by type and hours | How long each node has been there, by its `node.kubernetes.io/instance-type` label. | A node that came and went before you ran the report. |
| Baseline | What the factory's own pods ask for when there is no work, in namespaces `thopus-system` and `gitea` (`--baseline-namespaces`). The chart's defaults ask for about 2.1 CPU and 3.4 GiB. | |
| Agent sandbox hours | From each Task's record of its runs. | Runs on old releases that recorded no start. They are counted apart. |
| CI runner hours, volumes, load balancers | What is there now, since it was made. | Those that are gone already, so the real number is higher. |
| Model spend | What the agents' runs reported. This is your model provider's bill, not the cluster's. | Runs that reported no cost, until you [give the model a price](../guides/models.md#give-a-model-a-price). They are counted apart. |

With prices, the report adds *A month at the prices given*: the period's use at
your prices, as if it had gone on for 730 hours. Anything that has no price is
named and left out of the sum. It is never counted as free.

Set it beside the real bill. The difference is what the report can't see, such as
network traffic, snapshots, gateways and support.

## Spend less

- **On the model:** give a Crew a limit for each Task with `taskBudgetUSD`, lower
  its `parallel`, or [pause](../install/upgrade.md#pause-the-work-first) it. The
  planner, designer and reviewer run on Opus and the implementer on Sonnet;
  `agents.<role>.model` [changes one](../guides/models.md#set-the-charts-models).
  [Monitoring](../monitoring.md) can warn you when a day costs too much.
- **On the cluster:** lower `agentSandboxes.perNode` or set
  `agentSandboxes.max`, so that fewer agents work at once.

## Next

- [Monitoring](../monitoring.md): the same numbers as they happen
