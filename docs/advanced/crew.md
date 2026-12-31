# Crews from files

For people who know Kubernetes, at your own risk. The planner makes a crew for each part, and [the UI changes what most
people need](../concepts/crews.md#change-a-crew). These are the same settings as files, and a few for the cluster.

| To | Go to |
| --- | --- |
| Name more agents for a part | [A whole crew](#a-whole-crew), [a triager](#a-triager), [a verifier](#a-verifier) |
| Give hard issues to another agent | [Routes](#send-some-issues-to-another-agent) |
| Limit the work and its cost | [Limits](#limits) |
| Work on a timer | [Schedules](#schedules), [release schedule](#a-release-schedule) |
| Change how an app is built | [Fewer repositories](#use-fewer-repositories), [the cluster's size](#say-what-your-cluster-is-good-for) |

A patch keeps the rest of an object, but it replaces a whole list. On a crew that the planner made, the app writes
`parallel` and `releaseCadence` back: set those two on the app.

## A whole crew

Highlighted is what the planner leaves out:

```yaml {filename="crew.yaml",hl_lines=["10-17"]}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
  namespace: webshop
spec:
  unitRef: {name: orders-api}      # can't change later
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}        # sorts proposed issues
  specWriter: {name: planner}      # you approve what it writes
  verifier: {name: reviewer}       # starts the change and tries it
  taskBudgetUSD: 20                # per issue and attempt
  approval:
    - paths: ["orders-api/pyproject.toml"]
      require: Person              # you approve new dependencies
```

```sh
kubectl apply -f crew.yaml
```

**This replaces the crew's whole list of approval rules.** Put a `require: Person` you already set in this file too, or
changes merge without you. If the part has a repository of its own, write `pyproject.toml` without `orders-api/`. The
rules and the limit here overrule the app's `crewDefaults`.

### A triager

It reads `status/proposed` issues and makes one ready, asks for a spec, asks you, or closes it. The milestone `Later`
keeps an issue out of its sight.

```sh
kubectl patch crew orders-api -n webshop --type merge -p '{"spec":{"triager":{"name":"reviewer"}}}'
```

### A verifier

It starts the changed program and tries each acceptance criterion: one more paid run each time the reviewer approves. An
[approval rule](rules.md) with `require: None` skips it.

```sh
kubectl patch crew orders-api -n webshop --type merge -p '{"spec":{"verifier":{"name":"reviewer"}}}'
```

## Send some issues to another Agent

Make the agent `implementer-strong` first, [in the UI](../guides/models.md#add-an-agent) or
[from a file](agents.md#an-agent-from-a-file): a crew that names a missing Agent starts no issues. Then:

```yaml {filename="routes.yaml"}
spec:
  routes:
    - label: hard
      implementer: {name: implementer-strong}
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file routes.yaml
```

Make the label `hard` in the repository (*Issues*, *Labels*): thopus doesn't. Put it on an issue before `status/ready`: it
is read when the work starts. **What overrules it:** a route higher in the list that fits the same issue.

## Limits

This caps what one attempt may cost, for all crews of the app. An issue gets up to three attempts:

```yaml {filename="budget.yaml"}
spec:
  crewDefaults:
    taskBudgetUSD: 20   # whole dollars; an example, not advice
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file budget.yaml
```

`spec.taskBudgetUSD` on a crew wins. The other limits have a form in the UI, and these fields:

| Limit | Field | On |
| --- | --- | --- |
| Money a day | `dailyBudgetUSD` | `problem`, `project` |
| Issues at once | `parallel` | `problem`, or a crew you wrote |
| Rounds, minutes and tokens | `maxRounds`, `timeoutMinutes`, `sessionTokenLimit` | `agent` |
| Full checks only before a release | `checks: BeforeRelease` | `unit` |
| What happens to a failed issue | `autopilot: "On"`, quoted | `problem` |

Agents on one node and in the cluster are the chart's: `agentSandboxes.perNode`, 2, and `agentSandboxes.max`, without a
limit. Each limit holds by itself: with `perNode` 2 and three nodes, at most six agents work at once.

## Schedules

File an issue every Monday at six. The list holds at most 8, and the patch replaces it:

```yaml {filename="schedules.yaml"}
spec:
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"            # minute, hour, day, month, weekday
      timeZone: Europe/Amsterdam   # UTC when left out
      goal: >-
        Update the dependencies that have a new minor or patch version.
        Say what you updated, and what you left and why.
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file schedules.yaml
kubectl annotate crew orders-api -n webshop factory.thopus.io/run-schedule=dependencies   # or now
```

The crew says what it can't read. Names such as `MON` and `@daily` are refused:

```sh
kubectl get crew orders-api -n webshop \
  -o jsonpath='{.status.conditions[?(@.type=="Scheduled")].message}{"\n"}'
```

### A release schedule

Set it on the app, and all the crews that the planner made follow:

```yaml {filename="cadence.yaml"}
spec:
  releaseCadence:
    every: Week          # Day, Week or Release
    weekday: Friday
    at: "18:00"
    timeZone: Europe/Amsterdam
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file cadence.yaml
```

On a crew that you wrote yourself, set `releaseCadence` there, with `tagReleases: true` and `prepareReleases: true`, and
[make a milestone](../concepts/releases.md#a-release-is-a-milestone) `v0.1.0` with a due date and your issues in it.
Without one nothing goes out.

## Use fewer repositories

If your project gives every part a repository of its own (`multirepo`), one app can choose otherwise, before it is
planned:

```sh
kubectl patch problem webshop -n webshop --type merge -p '{"spec":{"layout":"monorepo"}}'
```

New parts with the same Git host, Standard and Deployment then share one. A part that exists stays where it is.

## Say what your cluster is good for

[`after v0.33.2`](../reference/status.md) The planner [chooses between your cluster and
AWS](../concepts/idea-to-plan.md#kubernetes-or-aws) for each part. It weighs how many people use the app at once against
this number of the chart. [Put it in your settings file](../install/upgrade.md#change-a-setting):

```yaml {filename="values.yaml"}
# 10000 is the default, an estimate for a cluster of one machine
clusterPeople: 500   # a mini PC at home
```

## See what each attempt cost

In thousandths of a dollar. `<none>` means that no run has ended, or that its model has no price:

```sh
kubectl get tasks -n webshop --sort-by=.status.costMilliUSD \
  -o custom-columns='TASK:.metadata.name,ISSUE:.spec.issue,ROUND:.status.round,MILLIUSD:.status.costMilliUSD'
```

## Next steps

- [Approval rules from files](rules.md), and [agents from files](agents.md).
