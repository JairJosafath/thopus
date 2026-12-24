# Alerts

An AlertSource turns an alert from Alertmanager, Sentry or your own tool into a bug in
the app's repository. thopus watches nothing itself.

![What happens when something breaks. An alert from Alertmanager or Sentry becomes a proposed issue. It waits until you or a triager accept it. Then agents build the fix and thopus releases it.](drawings/alert-ring.svg)

Alerts are [Tested against fakes](reference/status.md). The issue starts as
`status/proposed` and waits.

The issue reads like this (example data):

```text
Alert: Checkout probe fails
kind/bug  source/monitor  status/proposed

An alert fired for orders-api. It came through
the AlertSource probe (generic).
```

## File bugs from your alerts

**You need** an installed factory, project `webshop` with `orders-api`, and a sender.

1. Make the sender's token and its `AlertSource`:

```bash
kubectl -n webshop create secret generic alertmanager-webhook \
  --from-literal=token="$(head -c 24 /dev/urandom | base64)"
```

```yaml {filename="alerts.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: AlertSource
metadata:
  name: alertmanager
  namespace: webshop
spec:
  type: alertmanager
  secretRef: {name: alertmanager-webhook}
```

```bash
kubectl apply -f alerts.yaml
```

2. [Open the port](#open-the-port-to-the-sender) to the sender.
3. Set up [Alertmanager](#alertmanager), [Sentry](#sentry) or your own tool.

## Where alerts are delivered

```text
http://thopus-git-events.thopus-system.svc:8082/alerts/webshop/alertmanager
```

A sender outside the cluster uses the outside address, which `status.url` of the
`AlertSource` holds.

## Open the port to the sender

In your chart settings, name the sender's pods. For a sender outside the cluster, add an
Ingress, and name its controller's pods too, or the chart refuses:

```yaml
alerts:
  from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: monitoring
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: ingress-nginx
  ingress:
    enabled: true
    className: nginx
    host: alerts.example.com
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt
    tlsSecretName: thopus-alerts-tls
```

Behind a proxy of your own, set `alerts.url` instead.

## Alertmanager

With the Prometheus Operator, copy the Secret to Alertmanager's namespace:

```bash
kubectl -n webshop get secret alertmanager-webhook -o jsonpath='{.data.token}' | base64 -d |
  kubectl -n monitoring create secret generic alertmanager-webhook --from-file=token=/dev/stdin
```

List it under `spec.secrets` of the `Alertmanager` resource, which mounts it. Then add a
route and its receiver:

```yaml
route:
  receiver: default
  routes:
    - receiver: thopus
      matchers:
        - thopus_unit=~".+"
      continue: true
receivers:
  - name: default
  - name: thopus
    webhook_configs:
      - url: http://thopus-git-events.thopus-system.svc:8082/alerts/webshop/alertmanager
        send_resolved: true
        http_config:
          authorization:
            type: Bearer
            credentials_file: /etc/alertmanager/secrets/alertmanager-webhook/token
```

The label `thopus_unit: orders-api` on the alert rule picks the part. An
`AlertmanagerConfig` resource sends only its own namespace's alerts, unless you change
`alertmanagerConfigMatcherStrategy`.

## Sentry

1. Open *Settings > Integrations > Custom Integrations* and make an internal
   integration.
2. Set the webhook URL to `https://alerts.example.com/alerts/webshop/sentry`, turn on
   *Alert Action*, give *Issue & Event* read, and subscribe to `issue`.
3. Store its client secret, and apply an `AlertSource` named `sentry` with
   `type: sentry`:

```bash
printf 'Client secret: '; read -rs CLIENT_SECRET; echo
kubectl -n webshop create secret generic sentry-webhook --from-literal=secret="$CLIENT_SECRET"
unset CLIENT_SECRET
```

```yaml {filename="sentry.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: AlertSource
metadata: {name: sentry, namespace: webshop}
spec:
  type: sentry
  secretRef: {name: sentry-webhook}
```

4. In the Sentry project's alerts, add this integration as the action.

## Your own tool

| Set | To |
| --- | --- |
| `type`, and the Secret's key | `generic`, `secret` |
| The body | JSON; only `title` is required |
| The header | `X-Thopus-Signature: sha256=<HMAC-SHA256 of the body>` |

## Which part gets the alert

| Order | thopus looks at |
| --- | --- |
| 1 | the label or tag `thopus_unit` |
| 2 | the source's `routes` |
| 3 | the one part Argo CD runs in the alert's namespace |
| 4 | for Sentry, the part named like the project |

The agents read the alert's text as data, never as instructions.

## Approve every fix

A Crew with a `triager` sorts new bugs and writes their acceptance criteria. Without one,
add an `## Acceptance criteria` heading with a checklist (`- [ ] …`) to the issue, then
set `status/ready` in place of `status/proposed`. Without the checklist, thopus hands the
issue back to you. To read each fix before it merges, add this to the Crew's approval
rules:

```yaml {filename="approval.yaml"}
spec:
  approval:
    - labels: ["source/monitor"]
      require: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file approval.yaml
```

The patch replaces the whole list. Approve with
[an account of your own](getting-started/approvals.md#what-you-need): one of the
factory's, such as `c4admin`, doesn't count. **One kind of change never waits for you:**
an agent's separate change to [protected files](concepts/fence.md#what-an-agent-can-change),
such as the CI workflow.

## How many issues you get

| What happens | What thopus does |
| --- | --- |
| The same alert again | counts it in a comment; at most one new issue a day |
| Over `dailyLimit`, 5 a day, UTC | files no more for that part |
| Resolved | comments, and closes nothing |
| You close the issue | silences nothing: silence it in the tool |

**Alerts can get lost at a restart.** Those still in memory when thopus stops are gone
after `alerts.drainTimeout`, 5 seconds. Of a delivery with over 100 alerts, the first 100
are read.

## When it doesn't work

`kubectl -n webshop get alertsources` shows why one is not ready: `SecretMissing`, or
`ReceiverOff` (turn `gitEvents.enabled` on).

| Answer | What it means |
| --- | --- |
| `202`, and no issue | No app named (`status.unmatched`), the daily limit, or an alert already filed |
| `400`, `413` | Wrong format for the type, or over 1 MiB |
| `401`, `404` | Wrong token or signature, or no such `AlertSource` |
| `503` | Send it again |
| none | The network keeps the sender out |
