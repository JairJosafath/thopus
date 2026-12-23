# Monitoring the factory

The operator serves the factory's own numbers on its `/metrics` endpoint. They
are the numbers the UI's *How well it works* shows, for the tools a cluster
already has: Prometheus collects them, Grafana draws them, Alertmanager wakes
someone.

You need Prometheus in the cluster, best with
[prometheus-operator](https://prometheus-operator.dev), and your thopus settings
in a file ([Change a setting](install/upgrade.md#change-a-setting)).

## Turn it on

The chart serves `/metrics` from the start (`metrics.enabled`). With
prometheus-operator, let the chart add the ServiceMonitor:

1. Add this to your settings file:

   ```yaml
   prometheus:
     enabled: true
   ```

2. Apply it, at the release you have:

   ```bash
   INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
     -n thopus-system -f values.yaml --wait --timeout 10m
   ```

3. Let Prometheus read the numbers. They are served over HTTPS to accounts that
   may read `/metrics`. Give that right to Prometheus's ServiceAccount; this is
   the name and namespace that prometheus-operator's own example uses:

   ```bash
   kubectl create clusterrolebinding prometheus-reads-thopus \
     --clusterrole=thopus-metrics-reader --serviceaccount=monitoring:prometheus-k8s
   ```

   Prometheus must also be allowed to find the target: to `get`, `list` and `watch`
   Services, Endpoints, EndpointSlices and pods in `thopus-system`. Many installs
   of prometheus-operator allow that in a few namespaces only. If no target shows
   up, give that ServiceAccount such a Role there.

If your Prometheus picks only ServiceMonitors with a certain label, add it in
`prometheus.labels`.

Without prometheus-operator, point a scrape job at Service
`thopus-controller-manager-metrics-service` in `thopus-system`, port 8443, over
HTTPS, with the token of such an account.

**See that it worked.** In Prometheus, the query `thopus_tasks` has a result as
soon as the factory has had a Task, and the operator's target is up. A target
that answers 403 lacks the right of step 3.

**To undo it,** set `prometheus.enabled` to `false`, apply, and delete the
binding.

## What is served

Every series is computed from the Tasks that exist, at the scrape. Nothing is
counted when something happens, so a restarted manager counts nothing twice
and needs no state. The other side of that: they are gauges, not counters. A
value falls when Tasks are deleted, and a Task's runs and steps beyond its
newest 64 are not in the run and phase series (`thopus_tasks_cost_usd` still
has their cost). Use `delta()` with `clamp_min(…, 0)` for "how much in a
day", as the chart's alerts do, never `rate()`.

| Series | Labels | What it is |
| --- | --- | --- |
| `thopus_tasks` | `namespace`, `unit`, `kind`, `phase` | Tasks, by where they are |
| `thopus_tasks_merged` | `namespace`, `unit`, `kind`, `code`, `approved` | merged Tasks (a Task whose own pull request merged, or that ended `DoneByStandardChange` with its Standard change's record; a Plan, a Triage or a Score Task has no pull request and is none, as is one that ended `NothingToDo`) by who wrote the code: `factory` (no commit by a person), `person` or `unknown` (the Git host wasn't read, or the Task ended `DoneByStandardChange`: its own pull request closed unmerged); and by who approved the change: `person` (a spec at its review point, or a change the Crew's `approval` rules held), `reviewer` (the reviewer Agent, and the verifier where there is one) or `none` (the rules asked for no review, or a kind that has none) |
| `thopus_tasks_cost_usd` | `namespace`, `unit`, `kind` | what the Tasks' agent runs cost, as the agents reported it |
| `thopus_task_seconds` (histogram) | `namespace`, `kind`, `outcome` | a finished Task's time from its first step to its last |
| `thopus_task_phase_seconds` (histogram) | `namespace`, `kind`, `phase` | each stay in a phase that ended |
| `thopus_task_rounds` (histogram) | `namespace`, `kind`, `outcome` | implement rounds a finished Task took |
| `thopus_agent_runs` | `namespace`, `agent`, `harness`, `model`, `role` | ended agent runs |
| `thopus_agent_runs_cost_usd` | the same | what those runs cost |
| `thopus_agent_runs_without_cost` | the same | runs whose agent reported no cost, left out of the cost |
| `thopus_agent_runs_tokens` | the same, and `type` | tokens: `input`, `output`, `cache_read`, `cache_write` |

`namespace` is the Project. `kind` is the Task's (`Implement`, `Triage`,
`Spec`, `Plan`, `Score`), or `Benchmark` for a Benchmark's Tasks, which never
merge and would bend every rate if they counted as work. A label a Task
doesn't have reads `none`. No Task name and no issue number is a label, so
the number of series grows with Units and Agents, not with work done.

The number most people ask for first, the share of merged changes with no
code by a person:

```promql
sum(thopus_tasks_merged{kind="Implement",code="factory"})
  / sum(thopus_tasks_merged{kind="Implement",code=~"factory|person"})
```

And for a Crew that [starts small](getting-started/first-app.md#start-small-let-the-factory-merge-only-what-you-are-sure-of),
the share of merged changes a person still approves, which is what its
`approval` rules could hand over next:

```promql
sum(thopus_tasks_merged{kind="Implement",approved="person"})
  / sum(thopus_tasks_merged{kind="Implement"})
```

## A dashboard and alerts

The chart installs both. Turn on what you want in your settings file:

```yaml
prometheus:
  dashboard:
    enabled: true
  rules:
    enabled: true
    dailyBudgetUSD: 50     # US dollars a project's agents may cost in a day
```

Then apply it with the `helm upgrade` line above.

- **`prometheus.dashboard.enabled`** makes a ConfigMap with the Grafana
  dashboard *thopus: how well the factory works*, labelled
  `grafana_dashboard: "1"` so Grafana's dashboard sidecar loads it
  (`prometheus.dashboard.labels` and `.namespace` say otherwise). It shows
  the share merged with no person's code, cost per merged Task, what waits
  for a person, Tasks in flight, time per phase, cost by Agent and model,
  tokens and rounds, for one Project or all. Without the sidecar, import
  [the file](../dist/chart/files/thopus-dashboard.json) in Grafana
  (*Dashboards → New → Import*).
- **`prometheus.rules.enabled`** makes a PrometheusRule (prometheus-operator)
  with four alerts: a project's agents cost over
  `prometheus.rules.dailyBudgetUSD` in a day (0 leaves it out), more Tasks
  failed than merged in a day, a spec or a change a Crew's approval rules
  hold waits `prometheus.rules.approvalWaits` for a person, and most runs of
  an Agent report no cost. Without the operator,
  `helm template … -s templates/prometheus/factory-rules.yaml` prints the
  rules to copy into your Prometheus's own.

**See that it worked.** Grafana lists the dashboard, and Prometheus lists the
four alerts, which begin with `Thopus`, on its *Alerts* page. This shows that the
objects are there:

```bash
kubectl -n thopus-system get configmap -l grafana_dashboard=1
kubectl -n thopus-system get prometheusrule
```

**To undo it,** set the value to `false` and apply again.

## Next

- [See what the install costs](operate/cost.md)
- [Alerts](alerts.md): turn the alerts of your own apps into issues that the
  factory works on
