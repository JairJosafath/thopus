# Alerts

An alert from Alertmanager, Sentry or your own tool can become a bug in the app's repository. thopus watches nothing
itself.

![What happens when something breaks. An alert from Alertmanager or Sentry becomes a proposed issue. It waits until you or a triager accept it. Then agents build the fix and thopus releases it.](../drawings/alert-ring.svg)

Alerts are [Tested against fakes](../reference/status.md).

## Connect a tool

[`after v0.34.1`](../reference/status.md) Go to **Settings**, **Alerts**, and press *Connect a tool*:

| Your tool | What you do there |
| --- | --- |
| Alertmanager | Put the word that thopus shows in a file that Alertmanager can read, and copy the settings under it into its own |
| Sentry | Make an internal integration with the address that the form shows, and paste its client secret into the form |
| *Anything else that posts JSON* | Send each alert to the address, with the word in the `Authorization` header, as the example on the page does |

Give each alert the label `thopus_unit`, in Sentry a tag, with the name of the part it is about. Then send a test from your tool:
the list says when something came in, and how many alerts named no part that thopus knows.

**The word is shown once.** If it gets lost, press *Make a new word*: the old one stops at once. *How to set it up* shows the
address and the settings again, and *Disconnect* ends it all.

If the section says that thopus has no address for alerts, whoever runs the cluster [gives it
one](../advanced/alerts.md#open-the-port-to-the-sender).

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

A fix merges like every other change, by itself. To read each one first, [add a
rule](approvals.md#choose-what-waits-for-you) for the label `source/monitor`. It then waits in
[*Decisions*](approvals.md#answer-a-change-that-waits). **One kind of change never waits for you:** an agent's separate
change to [protected files](../concepts/fence.md#what-an-agent-can-change), such as the CI workflow.

## Which part gets the alert

| Order | thopus looks at |
| --- | --- |
| 1 | the label or tag `thopus_unit` |
| 2 | [the routes](../advanced/alerts.md) that somebody set in a file, if any |
| 3 | the one part Argo CD runs in the alert's namespace |
| 4 | for Sentry, the part named like the project |

## How many issues you get

| What happens | What thopus does |
| --- | --- |
| The same alert again | counts it in a comment; at most one new issue a day |
| More than 5 a day for one part, UTC | files no more for it that day |
| Resolved | comments, and closes nothing |
| You close the issue | silences nothing: silence it in the tool |

**Alerts can get lost at a restart.** Those still in memory when thopus stops are gone
after `alerts.drainTimeout`, 5 seconds. Of a delivery with over 100 alerts, the first 100
are read.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| An alert fired, and there is no issue | It names no part, the day's limit is reached, or the same alert is filed already |
| *Nothing has come in yet*, after a test | Your tool was refused: the word is wrong, so make a new one. It got no answer: [look at the port](../advanced/alerts.md#when-it-doesnt-work) |
| `status/needs-human` on the issue | The checklist is missing |
