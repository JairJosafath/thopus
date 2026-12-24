# Monitor the factory

The operator serves ten numbers about its own work, such as how many Tasks merged
and what each Agent cost. Connect your Prometheus to get them as graphs and as four
alerts: for example, when a project's agents cost more than 50 US dollars in a day.
The UI's page *Cost & performance* shows the main ones without any of this.

This page is about thopus. For the alerts of the apps that it builds, see
[Turn alerts into issues](alerts.md).

## What you need

- **Prometheus in the cluster,** best with
  [prometheus-operator](https://prometheus-operator.dev), which reads the
  ServiceMonitor and the rules that the chart makes.
- **Your thopus settings in a file,** here `values.yaml`
  ([Change a setting](install/upgrade.md#change-a-setting)), with `helm` and `jq`.
- For the dashboard: Grafana.

## 1. Let Prometheus read the numbers

1. Add this to your settings file. The dashboard and the alerts are off until you
   say so:

   ```yaml {filename="values.yaml"}
   prometheus:
     enabled: true
     dashboard:
       enabled: true
     rules:
       enabled: true
       dailyBudgetUSD: 50     # US dollars that a project's agents may cost in a day
       approvalWaits: 1d      # how long a change may wait for a person
   ```

2. Apply it, at the release you have:

   ```bash
   INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
     -n thopus-system -f values.yaml --wait --timeout 10m
   ```

3. Give Prometheus's ServiceAccount the right to read `/metrics`. This is the name
   and namespace that prometheus-operator's own example uses:

   ```bash
   kubectl create clusterrolebinding prometheus-reads-thopus \
     --clusterrole=thopus-metrics-reader --serviceaccount=monitoring:prometheus-k8s
   ```

Prometheus must also be allowed to find the target: to `get`, `list` and `watch`
Services, Endpoints, EndpointSlices and pods in `thopus-system`. Many installs of
prometheus-operator allow that in a few namespaces only.

**Without prometheus-operator,** leave `prometheus.enabled` off, and point a scrape
job at Service `thopus-controller-manager-metrics-service` in `thopus-system`, port
8443, over HTTPS, with the token of an account that has the right of step 3. The
operator makes its certificate itself, unless `certManager.enabled` is on, so the job
needs `insecure_skip_verify: true`. For the alerts, this prints the rules to copy into
your Prometheus's own:

```bash
helm template thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
  -n thopus-system -f values.yaml --set prometheus.rules.enabled=true \
  -s templates/prometheus/factory-rules.yaml
```

## 2. Look at the dashboard

*thopus: how well the factory works* has these for one project or all of them: the
share merged with no code by a person, the cost per merged Task, what waits for a
person, Tasks under way, time in each phase, cost by Agent and model, tokens and
rounds.

The chart puts it in a ConfigMap labelled `grafana_dashboard: "1"`, which Grafana's
dashboard sidecar loads. `prometheus.dashboard.labels` and `.namespace` change that.
Without the sidecar, import
[the file](../dist/chart/files/thopus-dashboard.json) in Grafana
(*Dashboards → New → Import*).

## 3. Know the four alerts

| Alert | Fires when | What to do |
| --- | --- | --- |
| `ThopusDailyCostOverBudget` | a project's agents cost more than `dailyBudgetUSD` in 24 hours. `0` leaves this alert out | [Control cost](operate/cost.md): pause the Crew or lower its `parallel`. The alert stops nothing by itself |
| `ThopusTasksFailing` | for an hour, more Tasks failed than merged in the last day | Look for one cause: a red `main`, a broken check or a missing credential fails every Task. See [Troubleshooting](getting-started/troubleshooting.md) |
| `ThopusApprovalWaitsForAPerson` | for all of `approvalWaits`, a project had at least one spec or change waiting for a person | Approve it or ask for changes. *Decisions* in the UI lists it |
| `ThopusRunsWithoutCost` | for six hours, most runs of an Agent reported no cost | The cost you see is too low. [Give the model a price](guides/models.md#give-a-model-a-price) |

They count with a budget and with waits. None says that the operator is down: alert on
the target itself for that, with your Prometheus's `up`.

## See that it worked

```bash
kubectl -n thopus-system get servicemonitor,prometheusrule
kubectl -n thopus-system get configmap -l grafana_dashboard=1
```

This shows that the objects are there. Then look at Prometheus: the operator's target
is up, its *Alerts* page lists the four that begin with `Thopus`, and the query
`thopus_tasks` has a result as soon as the factory has had a Task.

**To undo it,** set the three `enabled` values to `false`, apply, and run
`kubectl delete clusterrolebinding prometheus-reads-thopus`.

## The numbers

| Series | Labels | What it is |
| --- | --- | --- |
| `thopus_tasks` | `namespace`, `unit`, `kind`, `phase` | Tasks, by where they are |
| `thopus_tasks_merged` | `namespace`, `unit`, `kind`, `code`, `approved` | Tasks whose pull request merged, by who wrote the code and who approved it. [More below](#who-wrote-it-and-who-approved-it) |
| `thopus_tasks_cost_usd` | `namespace`, `unit`, `kind` | what the Tasks' agent runs cost, as the agents reported it |
| `thopus_task_seconds` (histogram) | `namespace`, `kind`, `outcome` | a finished Task's time from its first step to its last |
| `thopus_task_phase_seconds` (histogram) | `namespace`, `kind`, `phase` | each stay in a phase that ended |
| `thopus_task_rounds` (histogram) | `namespace`, `kind`, `outcome` | how many rounds of writing a finished Task took |
| `thopus_agent_runs` | `namespace`, `agent`, `harness`, `model`, `role` | ended agent runs |
| `thopus_agent_runs_cost_usd` | the same | what those runs cost |
| `thopus_agent_runs_without_cost` | the same | runs whose agent reported no cost, which the cost leaves out |
| `thopus_agent_runs_tokens` | the same, and `type` | tokens: `input`, `output`, `cache_read`, `cache_write` |

- `namespace` is the project.
- `kind` is the Task's: `Implement`, `Triage`, `Spec`, `Plan` or `Score`. A
  Benchmark's Tasks are `Benchmark`, because they never merge.
- A label that a Task doesn't have reads `none`. No label holds a Task's name or an
  issue's number, so the number of series grows with Units and Agents, not with work.

> [!IMPORTANT]
> These are gauges, computed from the Tasks that exist when Prometheus asks. A value
> falls when Tasks are deleted. For "how much in a day", use
> `clamp_min(delta(…[1d]), 0)` as the alerts do, and never `rate()`.

A Task's runs and steps beyond its newest 64 are missing from the run and phase
series. `thopus_tasks_cost_usd` still has what they cost.

### Who wrote it, and who approved it

In `thopus_tasks_merged`:

| Label | Value | It means |
| --- | --- | --- |
| `code` | `factory` | no commit by a person |
| `code` | `person` | a person added a commit |
| `code` | `unknown` | the Git host wasn't read, or a change to protected files did the whole issue |
| `approved` | `person` | a person approved: a spec, or a change that an `approval` rule held |
| `approved` | `reviewer` | the reviewer Agent, and the verifier where there is one |
| `approved` | `none` | the rules asked for no review |

Plans, triages and judgements have no pull request and aren't counted. Neither is a
Task that ended with `NothingToDo`.

The share of merged changes with no code by a person:

```promql
sum(thopus_tasks_merged{kind="Implement",code="factory"})
  / sum(thopus_tasks_merged{kind="Implement",code=~"factory|person"})
```

The share that a person still approves, which is what your
[approval rules](getting-started/approvals.md#loosen-it-as-you-gain-trust) could hand
over next:

```promql
sum(thopus_tasks_merged{kind="Implement",approved="person"})
  / sum(thopus_tasks_merged{kind="Implement"})
```

## When it doesn't work

| What you see | What to do |
| --- | --- |
| No target in Prometheus | It may not look in `thopus-system`, as step 1 says. Or it picks only ServiceMonitors with a certain label: add that in `prometheus.labels`. |
| The target answers 403 | Its account lacks the right of step 3. |
| `helm upgrade` says `no matches for kind "ServiceMonitor"` | The cluster has no prometheus-operator. Set `prometheus.enabled` and `prometheus.rules.enabled` to `false`, and use a scrape job. |
| The target is up, and `thopus_tasks` has no result | There is no Task yet. |
| Grafana doesn't show the dashboard | The sidecar isn't there, or watches one namespace. Set `prometheus.dashboard.namespace` to that one, or import the file. |

## Next steps

- [Control cost](operate/cost.md): what to do when the first alert fires.
- [Day-to-day checks](getting-started/operations.md): what to look at without
  Prometheus.
- [Every value of `prometheus`](../dist/chart/values.yaml#prometheus) in the chart.
