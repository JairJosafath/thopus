# Let an app fix itself

Some issues fail: the agents used up their rounds, gave up, or found the issue too
unclear to start. Such an issue waits until someone decides about it. An app's
**autopilot** says who that is. With `Ask`, the default, its
planner proposes what to do and you say yes. With `On` it acts on its own
proposal. With `Off` nothing happens until you write a prompt.

## What you need

- An app that a planner made (a Problem with an `idea`), such as `meal-planner`
  of [Build your first app](../getting-started/problems.md).
- `kubectl` on the cluster, or the web UI with [its actions turned
  on](ui.md#turn-on-more-actions).

## Choose

| Question | `Ask` (default) | `On` | `Off` |
| --- | --- | --- | --- |
| **What does it decide?** | For each failed issue: try again, close, wait or split. It proposes, and does none of it yet. | The same, and does it. | Nothing. |
| **What still reaches you?** | Every try or close, as a question with what it would do. | What only you can decide, listed below. | All of it. Failed issues wait on the app's page for a prompt. |
| **What does it cost?** | One planner run for each look, then the work you say yes to. | One planner run for each look, and each new attempt. | Nothing by itself. |

A look is a round without a prompt. thopus starts one only when a failed issue is
due, and at most once an hour. The planner that comes with
thopus runs on Opus and may take up to 60 minutes. What may heal by itself, such
as a model's usage limit, it leaves alone for a while first.

The mode counts in one more place. In the round that plans a prompt of yours, the
planner may find that a part of the app should be split, merged or moved. With
`Ask` it proposes that, and does it only after your yes in a new prompt. With `On`
or `Off` it goes ahead.

Start with `Ask`. Go to `On` when you notice that you answer "Do what you
suggest." most of the time.

## Set it

In the UI, when you describe an app, choose it under *Autopilot*. Later it is on
the app's page, under *Settings*. With `kubectl`:

```bash
kubectl -n webshop patch problem meal-planner --type merge -p '{"spec":{"autopilot":"On"}}'
```

[The field](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-autopilot)
belongs to one Problem. Each app has its own, and you can change it at any time.

## Answer what it asks

With `Ask`, the proposals are on the app's page and under *Decisions*. Each has
what happened, what the planner recommends and why. This one is demo data:

```text
storefront #3
Its Task failed on a product out of stock; try it again, or wait for orders-api#14?
It recommends: Wait until orders-api#14 merges, then try it again.
Why: The button orders what is sold out until orders-api#14 rejects it.
```

Answer with [a prompt](../getting-started/steer.md#ask-for-a-change): "Do what
you suggest." or "Close the storefront issue instead."

## What reaches you even when it is On

- **A change or a spec that waits for approval**, and a production deploy.
- **Money:** a Task that reached the Crew's `taskBudgetUSD`.
- **Something broken outside the issue:** an Agent that is missing, a Unit that
  failed, checks that fail on `main`, a test environment that isn't there.
- **Work for a person:** issues that no agent can do.
- **Suggestions from reviewers.** Autopilot never takes one for you.
- **What it learned about your taste:** a preference that the planner wants to
  follow from now on, for a yes or a no.
- **Something that stays stuck:** a usage limit or a run that lasts far longer
  than it should, and an issue that comes back without a new attempt.

The limit of three Tasks for one issue holds in every mode. Autopilot can close
such an issue and file it again, reworded or split.

## See that it worked

```bash
kubectl -n webshop get problem meal-planner \
  -o jsonpath='{.status.autopilot}{"\n"}{range .status.history[*]}{.round} {.outcome}: {.summary}{"\n"}{end}'
```

The first line is the mode, then comes one line for each round. `Tended` is a
round that autopilot started. For the demo app `webshop` (demo data) it prints:

```console
Ask
1 Applied: Planned the shop: storefront, orders and catalog
2 Applied: Added one-click reorder
3 Tended: Decided the failed reorder button
```

With `On`, thopus also writes a comment on each issue that it tries again or
closes. It says that this happened without a prompt, because the autopilot is On.

To go back, set `Ask` or `Off` in the same way. What it did already stays done.

## When it doesn't work

**A failed issue stays, and no round starts.** The app may be paused, a prompt
may wait to be planned, or its last round needs an answer from you. A look also
comes at most once an hour.

**It tries, and the same issue fails again.** More attempts rarely help. See
[Get better results](better-results.md).

## Next steps

- [Change a running app](../getting-started/steer.md): prompts, questions and
  suggestions.
- [Require your approval](../getting-started/approvals.md): decide which changes
  merge without you. Autopilot doesn't change those rules.
- [Control cost](../operate/cost.md): what the rounds spent.
