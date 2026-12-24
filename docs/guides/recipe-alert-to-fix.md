# From an alert to a fix

Alertmanager says that `orders-api` answers with errors. Its repository gets an issue
about it, one agent writes the acceptance criteria, and another opens a pull request.
You read the change and approve it. Until then the fix doesn't reach `main`.

| Question | Answer |
| --- | --- |
| What starts it? | An alert with the label `thopus_unit: orders-api`, a Unit (one app or service) |
| Who works? | A triager, which sorts new issues; an implementer; a reviewer |
| Which settings? | An AlertSource, and `triager`, `approval` and `tagReleases` on the Crew |
| What waits for you? | The fix of each alert, and some triage questions |

One kind of change never waits: an agent's [separate change to protected
files](../concepts/fence.md#what-an-agent-can-change), such as the CI workflow. Another agent
reviews it.

> **Status:** alerts, triage and approval rules are each tested against fakes. No run of this
> whole path is on record. [What the levels mean](../reference/status.md)

## What you need

- A project, `webshop` here, with a Unit `orders-api` that is `Ready`, and
  [a model credential](../install/credentials.md).
- Alertmanager in the cluster, here in the namespace `monitoring`.
- An account on the Git host that [counts as a
  person's](../getting-started/approvals.md#what-you-need).

## Set it up

1. Make the token that Alertmanager and thopus share. It is in no file and no history:

   ```bash
   kubectl -n webshop create secret generic alertmanager-webhook \
     --from-literal=token="$(head -c 24 /dev/urandom | base64)"
   ```

2. Save this file and apply it with `kubectl apply -f alert-to-fix.yaml`. If
   `orders-api` has a Crew already, take the Crew out of the file. [Change
   yours](crew.md) instead: `triager`, `tagReleases` and the approval rule, and `paused` until
   you have tried it.

   ```yaml {filename="alert-to-fix.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: AlertSource
   metadata:
     name: alertmanager
     namespace: webshop
   spec:
     type: alertmanager
     secretRef: {name: alertmanager-webhook}
     dailyLimit: 3                  # at most three new issues a day for one app
   ---
   apiVersion: factory.thopus.io/v1beta1
   kind: Crew
   metadata:
     name: orders-api
     namespace: webshop
   spec:
     unitRef: {name: orders-api}
     implementer: {name: implementer}
     reviewer: {name: reviewer}
     triager: {name: reviewer}      # sorts the issues that alerts file
     tagReleases: true              # a version goes out when its milestone is done
     parallel: 1
     taskBudgetUSD: 10              # an example: no further run past this cost
     paused: true                   # until you have tried it, below
     approval:
       - labels: ["source/monitor"] # every issue from an alert or a broken deploy
         require: Person
   ```

3. [Open the port to Alertmanager](../alerts.md#open-the-port-to-the-sender). Then [give it
   the receiver, and your alert rule the label](../alerts.md#alertmanager)
   `thopus_unit: orders-api`.

## Try it safely

The Crew is paused, so an alert becomes an issue and no agent starts. Send one
yourself, in the form that Alertmanager uses. In one terminal:

```bash
kubectl -n thopus-system port-forward svc/thopus-git-events 8082
```

In another:

```bash
TOKEN=$(kubectl -n webshop get secret alertmanager-webhook \
  -o jsonpath='{.data.token}' | base64 -d)
curl -sS -i http://localhost:8082/alerts/webshop/alertmanager \
  -H "Authorization: Bearer $TOKEN" \
  --data-binary '{"alerts": [{"status": "firing",
    "labels": {"alertname": "ThopusTest", "thopus_unit": "orders-api"},
    "annotations": {"summary": "A test: nothing is wrong"}}]}'
```

The answer is `202`, and the repository gets the issue *Alert: ThopusTest*. Close it, since
there is nothing to repair. Keep to a name that none of your real alerts has: an alert with the
same labels files at most one issue a day (UTC), also after you close that one.

Then let the Crew work:

```bash
kubectl -n webshop patch crew orders-api --type merge -p '{"spec":{"paused":false}}'
```

Set `paused: false` in your file too, or the next `kubectl apply` pauses the Crew again.

## What happens at an alert

The names and numbers are examples.

1. **The alert arrives.** `orders-api` gets issue 19, *Alert: OrdersAPIErrors*, with the
   labels `kind/bug`, `source/monitor` and `status/proposed`. The same alert again adds a
   comment, at most once an hour.
2. **The triager reads it,** in the Task `orders-api-19-triage`. When it can say what to
   build, it writes the acceptance criteria into the issue and comments *Triaged by Task
   orders-api-19-triage: ready to build.* When it can't, it asks you there, and the issue
   gets `status/needs-human`.
3. **The implementer works** in the Task `orders-api-19` and opens a pull request. It sees
   the alert's text and the code. It has no access to your monitoring, so put what helps,
   such as the failing path, into the alert's `description`.
4. **CI and the reviewer check it.** A change that fails goes back to the implementer.
5. **It waits for you.** The Task is at `AwaitingApproval`, and the UI has it under
   *Decisions*. This prints why:

   ```console
   $ kubectl -n webshop get task orders-api-19 -o jsonpath='{.status.approval.reason}{"\n"}'
   approval rule 1 (labels source/monitor) asks for a person
   ```

   Check that the change repairs the cause and doesn't hide the error. Approve the pull
   request, and the operator merges it.
6. **You release it.** With `tagReleases: true`, the Crew tags a version when
   [its milestone](../concepts/releases.md#a-release-is-a-milestone) is done. The alert's issue
   is in no milestone, so put it into the next version's before that one's last issue closes.
   If the Unit [ships to a target](../getting-started/deploys.md#what-you-need), a deploy to
   production then [waits for your approval](../getting-started/deploys.md#approve-a-version).

When the alert ends, the issue gets a comment. It isn't closed by that, and a merge
says nothing about whether the errors stopped: look at your monitoring.

## Undo it

```bash
kubectl -n webshop delete alertsource alertmanager
```

Remove the receiver from Alertmanager too. Issues that were filed stay, and the Crew
still takes those that are `status/ready`.

## When it doesn't work

- **`curl` can't connect.** An install with two operators listens on one of them only.
  Stop the port-forward and start it with the other pod's name in place of the Service:
  `kubectl -n thopus-system get pods` lists both.
- **No issue appears.** [The answers to a delivery](../alerts.md#when-it-doesnt-work) say
  why, and `status.unmatched` of the AlertSource counts alerts that named no app.
- **The issue stays `status/proposed`.** The Crew is paused, has no `triager`, or is not
  `Ready`: `kubectl -n webshop get crew orders-api`.

## Next steps

- [Turn alerts into issues](../alerts.md): Sentry, other tools, and how an alert finds its app.
- [Require your approval](../getting-started/approvals.md), to change what waits for you.
- [Control cost](../operate/cost.md): what a budget for one Task doesn't stop.
