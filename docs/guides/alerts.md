# Alerts

An alert from Alertmanager, Sentry or your own tool can become a bug in the app's repository. thopus watches nothing
itself.

![What happens when something breaks. An alert from Alertmanager or Sentry becomes a proposed issue. It waits until you or a triager accept it. Then agents build the fix and thopus releases it.](../drawings/alert-ring.svg)

Alerts are [Tested against fakes](../reference/status.md).

## File bugs from your alerts

Connecting a tool takes one object and an open port, and has no form in the UI yet. Whoever runs the cluster [does it
once](../advanced/alerts.md) for each tool. From then on you work with the issues alone.

## Accept an alert

The issue starts as `status/proposed` and waits. It reads like this (example data):

```text
Alert: Checkout probe fails
kind/bug  source/monitor  status/proposed

An alert fired for orders-api. It came through
the AlertSource probe (generic).
```

A crew with a [triager](../concepts/crews.md) sorts it by itself and writes what must be true when it is fixed. Without
one, you do. In the issue:

1. Add a heading `## Acceptance criteria` with a checklist (`- [ ] …`). Without it, thopus hands the issue back to you.
2. Put the label `status/ready` in place of `status/proposed`.

The agents read the alert's text as data, never as instructions.

## Approve every fix

A fix merges like every other change, by itself. To read each one first, [hold the label
`source/monitor`](../advanced/alerts.md#approve-every-fix) for a person. It then waits in
[*Decisions*](approvals.md#answer-a-change-that-waits). **One kind of change never waits for you:** an agent's separate
change to [protected files](../concepts/fence.md#what-an-agent-can-change), such as the CI workflow.

## Which part gets the alert

| Order | thopus looks at |
| --- | --- |
| 1 | the label or tag `thopus_unit` |
| 2 | the source's `routes` |
| 3 | the one part Argo CD runs in the alert's namespace |
| 4 | for Sentry, the part named like the project |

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

| What you see | What to do |
| --- | --- |
| An alert fired, and there is no issue | It names no part, the day's limit is reached, or the same alert is filed already |
| No alert ever arrives | [Look at the source and the port](../advanced/alerts.md#when-it-doesnt-work) |
| `status/needs-human` on the issue | The checklist is missing |
