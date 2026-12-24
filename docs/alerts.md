# Alerts

An AlertSource turns an alert from Alertmanager, Sentry or your own tool into a bug in
the app's repository. thopus watches nothing itself.

![What happens when something breaks. An alert from Alertmanager or Sentry becomes a proposed issue. It waits until you or a triager accept it. Then agents build the fix and thopus releases it.](drawings/alert-ring.svg)

Alerts are [Tested against fakes](reference/status.md). The issue starts as
`status/proposed` and waits.

## File bugs from your alerts

**You need** an installed factory, project `webshop` with `orders-api`, and a sender.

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

## Where alerts are delivered

`http://thopus-git-events.thopus-system.svc:8082/alerts/webshop/alertmanager`

## Open the port to the sender

In your chart settings, name the sender's pods. For a sender outside the cluster, add
`alerts.ingress` and your Ingress controller:

```yaml
alerts:
  from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: monitoring
```

## Alertmanager

Send it the token as a file, and name the part on your rule:

```yaml
receivers:
  - name: thopus
    webhook_configs:
      - url: http://thopus-git-events.thopus-system.svc:8082/alerts/webshop/alertmanager
        http_config:
          authorization:
            type: Bearer
            credentials_file: /etc/alertmanager/secrets/alertmanager-webhook/token
```

The label `thopus_unit: orders-api` picks the part.

| Sender | `type` | Secret key | Signature |
| --- | --- | --- | --- |
| Sentry | `sentry` | `secret` | the integration's client secret |
| Your tool | `generic` | `secret` | `X-Thopus-Signature: sha256=<HMAC of the body>` |

A `generic` alert is JSON; only `title` is required.

## Approve every fix

A Crew with a `triager` sorts new bugs; without one, you set `status/ready`. To read
each fix before it merges, add this to the Crew's approval rules:

```yaml {filename="approval.yaml"}
spec:
  approval:
    - labels: ["source/monitor"]
      require: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file approval.yaml
```

The patch replaces the whole list.

## How many issues you get

The same alert is counted in a comment on its issue. A part gets at most `dailyLimit`
new issues a day, 5 by default. A resolved alert closes nothing.

## When it doesn't work

`curl` with a bad token gets `401`. A `202` with no issue means the alert named no app:
read `status.unmatched`. No answer means the network keeps the sender out.
