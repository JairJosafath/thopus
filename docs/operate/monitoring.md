# Monitoring

For people who know Kubernetes, at your own risk. The UI's *Cost & performance* shows the main numbers without any of
this. Connect Prometheus to get all ten, a dashboard and four alerts. No run with Prometheus is on record.

## 1. Turn it on

With prometheus-operator, add this to your settings file and
[apply it](../install/upgrade.md#change-a-setting):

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
this, with `INSTALLED` your release's version:

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
helm template thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${INSTALLED:?set it first}" \
  -n thopus-system -f values.yaml --set prometheus.rules.enabled=true \
  -s templates/prometheus/factory-rules.yaml
```

## 2. Look at the dashboard

| With Grafana's sidecar | Without it |
| --- | --- |
| it loads *thopus: how well the factory works* | import [the file](../../dist/chart/files/thopus-dashboard.json) |

![Cost and performance in the UI, with demo data.](../guides/images/ui-cost.webp "Cost & performance in the UI. Demo data.")

## 3. Know the four alerts

An alert only warns: none of them stops anything. No alert says the operator is down: alert on
the target with Prometheus's `up`.

| Alert | Fires when | Do |
| --- | --- | --- |
| `ThopusDailyCostOverBudget` | a project's cost in 24 hours is over `dailyBudgetUSD` | [control cost](cost.md) |
| `ThopusTasksFailing` | more Tasks failed than merged, for an hour | look for one cause |
| `ThopusApprovalWaitsForAPerson` | something waits `approvalWaits` | open *Decisions* |
| `ThopusRunsWithoutCost` | most runs report no cost for six hours | [price the model](../advanced/agents.md#give-a-model-a-price) |

## See that it worked

```bash
kubectl -n thopus-system get servicemonitor,prometheusrule
kubectl -n thopus-system get configmap -l grafana_dashboard=1
```

In Prometheus the target is up, and `thopus_tasks` has a result once there is a Task. To undo,
set the three values to `false` and delete the binding.

## The numbers

`namespace` is the project.

| Series | Labels | What it counts |
| --- | --- | --- |
| `thopus_tasks` | `namespace`, `unit`, `kind`, `phase` | Tasks by phase |
| `thopus_tasks_merged` | `namespace`, `unit`, `kind`, `code`, `approved` | merged, by who wrote the code (`factory`, `person`, `unknown`) and who approved (`person`, `reviewer`, `none`) |
| `thopus_tasks_cost_usd` | `namespace`, `unit`, `kind` | cost of Tasks |
| `thopus_task_seconds` | `namespace`, `kind`, `outcome` | time of finished Tasks |
| `thopus_task_phase_seconds` | `namespace`, `kind`, `phase` | time in a phase |
| `thopus_task_rounds` | `namespace`, `kind`, `outcome` | rounds |
| `thopus_agent_runs` | `namespace`, `agent`, `harness`, `model`, `role` | ended runs |
| `thopus_agent_runs_cost_usd` | the same | their cost |
| `thopus_agent_runs_without_cost` | the same | runs with no cost |
| `thopus_agent_runs_tokens` | the same, `type` | tokens |

> [!IMPORTANT]
> These are gauges of the Tasks that exist, so deleting Tasks lowers them. For a day's amount use `clamp_min(delta(…[1d]), 0)`, never `rate()`.

## When it doesn't work

| What you see | Do |
| --- | --- |
| No target | Prometheus doesn't look in `thopus-system`, or wants labels (`prometheus.labels`) |
| `403` | the binding above is missing |
| `no matches for kind "ServiceMonitor"` | set `prometheus.enabled` and `rules.enabled` to `false` |

## Next steps

- [Control cost](cost.md).
