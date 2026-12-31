# Change a running app

You say what should be different, and thopus plans one more round on top of your
app: it files issues, or adds a part. An issue that fails comes
back to you, or to the planner.

This is for an app that thopus planned from your idea. An app you wrote by hand, or a
repository you brought, takes no prompts: [file an issue](write-issues.md).

> **Status:** the autopilot is tested against fakes. [What the levels mean](../reference/status.md)

![What happens to a failed issue, by the app's autopilot. Off: it waits for your prompt. Ask, the default: the planner proposes what to do, and you say yes. On: the planner does what it proposes.](../drawings/failed-issue.svg)

## Ask for a change

On the app's page, write one wish under *Ask for a change* and press *Ask*:

![The box Ask for a change, with room for your own words and the button Ask](images/crop-ask.webp "The box on the app's page. Demo data.")

A wish can't be edited, only added. An app holds fifty.

## Answer a question

When the planner can't go on, the app says *The planner asks*. Write below
and press *Answer*, or answer with a prompt.

![The planner asks which payment provider pays out redeemed points, with a box for the answer](images/app-asks.webp "The question, and the box that answers it. Demo data.")

### Questions that nothing waits for

[`after v0.33.2`](../reference/status.md)

The planner also lists [what it assumed](../concepts/idea-to-plan.md#your-questions-in-one-list), at most seven for a plan. The
work goes on. If an assumption is wrong, answer in a prompt: "About 20,000 people on a Saturday."

When it needs a template that you don't have, [read it and say yes or
no](shared-templates.md#when-nothing-installed-fits).

## Take or skip a suggestion

A reviewer may suggest more work. Nothing is built until you say so: "Take the
suggestions about input safety, skip the rest."

## Answer a failed issue

A task that used up its rounds, gave up or found the issue unclear leaves a failed
issue.

| You want | Do |
| --- | --- |
| To know why | Read the last comment on the issue, or the work's page: [what each reason means](../reference/conditions.md#a-task-that-ended) |
| It tried again | Say what to do: "Try it again, the checker is merged now." |

An issue with three failed tasks isn't tried again as it is.

## Decide what happens to failed issues

On the app's page, open *Settings* and choose under *Autopilot*:

![The app's settings: Autopilot with Off, Ask and On, how many issues at once, the budget per day, and the cost per attempt](images/crop-app-settings.webp "The settings of an app. Demo data.")

With `On` the planner does what it proposes. With `Ask` it waits for your yes.
Each look at a failed issue is a planner run, on Opus by default, at most once an
hour. With `On` you also pay for each new attempt, without a
yes. `Off` spends nothing by itself. A proposal reads like this (demo data):

```text
storefront #3
Its Task failed on a product out of stock; try it again, or wait for orders-api#14?
It recommends: Wait until orders-api#14 merges, then try it again.
```

It isn't "merge without me": [approval rules](approvals.md) decide that. With
`On`, you still hear about approvals, money limits, broken checks and reviewers'
suggestions. `On` never approves a change or a production deploy, raises a money
limit or takes a reviewer's suggestion.

| A prompt's round wants to split or move parts | Mode |
| --- | --- |
| Waits for your yes | `Ask` |
| Goes ahead | `On`, `Off` |

## See that it worked

The app's page shows the round, and *Decisions* what needs you.

## When it doesn't work

| What you see | Do |
| --- | --- |
| A prompt, but no round | The app is paused, or a round still runs |
| `NeedsInput` | Answer the question. If the page says that its setup needs a fix, whoever runs thopus makes what it names |
| The 51st wish is refused | [Take the oldest out](../advanced/day-to-day.md#make-room-for-more-wishes) |

## Remove an app

[`after v0.34.1`](../reference/status.md) Open the app, tab *Settings*, and press *Remove* with the app's name, at the bottom. The page says what stops,
what is lost and what stays. Type the name and press the button. **This can't be undone.**

| Stops at once | Stays |
| --- | --- |
| Its agents, and work under way | Every repository, with its issues and changes |
| Its plans and crews are gone | What was released keeps running, and costs what it costs |

Next: [take requests from your users](requests.md).
