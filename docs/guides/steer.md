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

With `kubectl`, a wish is a prompt on the app. The first one makes the list, later
ones go at the end. A prompt can't be edited, only added:

```bash
kubectl -n webshop patch problem webshop --type merge \
  -p '{"spec":{"prompts":["Let customers save a cart."]}}'
kubectl -n webshop patch problem webshop --type json \
  -p '[{"op":"add","path":"/spec/prompts/-","value":"Show delivery cost before paying."}]'
```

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
| To know why | Read the last comment on the issue, or run `kubectl -n webshop describe task NAME`: [what each reason means](../reference/conditions.md#a-task-that-ended) |
| It tried again | Say what to do: "Try it again, the checker is merged now." |

An issue with three failed tasks isn't tried again as it is.

## Decide what happens to failed issues

```yaml {filename="autopilot.yaml"}
spec:
  autopilot: "On"   # Ask is the default. Quote "On" and "Off"
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file autopilot.yaml
```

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

`kubectl -n webshop get problems` shows the round, the phase and what needs you.

## When it doesn't work

| What you see | Do |
| --- | --- |
| A prompt, but no round | The app is paused, or a round still runs |
| `NeedsInput` | Answer the question. If the page says that its setup needs a fix, whoever runs thopus makes what it names |
| `kubectl` refuses the 51st prompt | An app holds 50. In one change, take the oldest planned ones out and raise `spec.promptsRetired` by as many |

Next: [take requests from your users](requests.md).
