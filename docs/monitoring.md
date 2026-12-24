# Monitoring

The operator serves ten numbers about its work. Connect Prometheus to get a dashboard and four
alerts. The UI's *Cost & performance* shows the main ones without any of this. No run with
Prometheus is on record.

## 1. Turn it on

With prometheus-operator, add this to your settings file and
[apply it](install/upgrade.md#change-a-setting):

```yaml {filename="values.yaml"}
prometheus:
  enabled: true
  dashboard:
    enabled: true
  rules:
    enabled: true
    dailyBudgetUSD: 50
    approvalWaits: 1d
```

Let Prometheus read `/metrics` (its own example names are used here), and find Services and pods
in `thopus-system`:

```bash
kubectl create clusterrolebinding prometheus-reads-thopus \
  --clusterrole=thopus-metrics-reader --serviceaccount=monitoring:prometheus-k8s
```

Without prometheus-operator, scrape Service `thopus-controller-manager-metrics-service`, port
8443, HTTPS with that account's token and `insecure_skip_verify: true`, and print the rules with
`helm template ... --set prometheus.rules.enabled=true -s templates/prometheus/factory-rules.yaml`.

## 2. Look at the dashboard

| With Grafana's sidecar | Without it |
| --- | --- |
| it loads *thopus: how well the factory works* | import [the file](../dist/chart/files/thopus-dashboard.json) |

## 3. Know the four alerts

An alert only warns: none of them stops anything.

| Alert | Fires when | Do |
| --- | --- | --- |
| `ThopusDailyCostOverBudget` | a project's cost in 24 hours is over `dailyBudgetUSD` | [control cost](operate/cost.md) |
| `ThopusTasksFailing` | more Tasks failed than merged, for an hour | look for one cause |
| `ThopusApprovalWaitsForAPerson` | something waits `approvalWaits` | open *Decisions* |
| `ThopusRunsWithoutCost` | most runs report no cost for six hours | [price the model](guides/models.md#give-a-model-a-price) |

## See that it worked

```bash
kubectl -n thopus-system get servicemonitor,prometheusrule
kubectl -n thopus-system get configmap -l grafana_dashboard=1
```

In Prometheus the target is up, and `thopus_tasks` has a result once there is a Task. To undo,
set the three values to `false` and delete the binding.

## The numbers

| Series | What it counts |
| --- | --- |
| `thopus_tasks` | Tasks by phase |
| `thopus_tasks_merged` | merged, by `code` (`factory`, `person`, `unknown`) and `approved` (`person`, `reviewer`, `none`) |
| `thopus_tasks_cost_usd` | cost of Tasks |
| `thopus_task_seconds` | time of finished Tasks |
| `thopus_task_phase_seconds` | time in a phase |
| `thopus_task_rounds` | rounds |
| `thopus_agent_runs` | ended runs |
| `thopus_agent_runs_cost_usd` | their cost |
| `thopus_agent_runs_without_cost` | runs with no cost |
| `thopus_agent_runs_tokens` | tokens |

> [!IMPORTANT]
> These are gauges of the Tasks that exist, so deleting Tasks lowers them. For a day's amount use `clamp_min(delta(…[1d]), 0)`, never `rate()`.

## When it doesn't work

| What you see | Do |
| --- | --- |
| No target | Prometheus doesn't look in `thopus-system`, or wants labels (`prometheus.labels`) |
| `403` | the binding above is missing |
| `no matches for kind "ServiceMonitor"` | set `prometheus.enabled` and `rules.enabled` to `false` |

## Next steps

- [Control cost](operate/cost.md).
