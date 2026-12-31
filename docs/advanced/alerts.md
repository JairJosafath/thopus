# Connect an alert tool

For people who know Kubernetes, at your own risk. [Alerts](../guides/alerts.md) connects a tool in the UI, once the port is open: [that part](#open-the-port-to-the-sender)
is yours. A tool is an `AlertSource` object, and here it is from a file.

## File bugs from your alerts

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

## Approve every fix

Add this to the crew's approval rules. The patch replaces the whole list:

```yaml {filename="approval.yaml"}
spec:
  approval:
    - labels: ["source/monitor"]
      require: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file approval.yaml
```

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
