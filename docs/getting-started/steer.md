# Steer what gets built

Once a Problem is planned, you steer it in plain words. You add a **prompt**,
and the planner runs another round with it. This page says what you can ask,
what comes back to you, and how much the Problem does alone.

You need a Problem that is `Planned`. The commands name `meal-planner` of [Your
first Problem](problems.md), in project `webshop`.

## Ask for a change

Write a prompt on the app's page in the UI, such as "Show the delivery cost
before checkout.". With `kubectl`, add it to
[`spec.prompts`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-prompts).
The first one makes the list:

```bash
kubectl -n webshop patch problem meal-planner --type merge \
  -p '{"spec":{"prompts":["Let us mark a dinner as cooked."]}}'
```

Each later one goes at the end of the list:

```bash
kubectl -n webshop patch problem meal-planner --type json \
  -p '[{"op":"add","path":"/spec/prompts/-","value":"Show the list by aisle."}]'
```

A Problem holds 50 prompts. The UI makes room for the next one. With `kubectl`,
take the oldest planned ones out and raise `spec.promptsRetired` by as many, in
the same change.

A round never makes a Unit's repository again. It adds new Units, and turns a
change to a Unit you have into an issue in its repository.

When the planner can't go on without you, for example because an Agent it needs
is missing, the phase is `NeedsInput`, and the page says what it needs in one
sentence.

## Take up the reviewer's suggestions

While a Crew builds, its reviewer may suggest more work. Nothing is built from
a suggestion until you say so. Answer in a prompt, such as:

- "Take the reviewer's suggestions about input safety, skip the rest."
- "Yes to linter #5, no to the others."

The factory hands the ones you take to the Crew and closes the others with your
words.

## Answer a failed issue

An issue fails when its agents gave up on it or the Crew refused it. The page
says why in a sentence. Say in a prompt whether to try again, such as "Try the
CLI issue again now that the engine's checker is merged.". The factory adds
what you said to the issue and hands it to the Crew.

An issue that the agents already tried three times is filed again, reworded or
split.

`kubectl -n webshop get problems` counts the failed issues, the suggestions and
what waits for you.

## Decide how much it does alone

You don't have to answer each failure yourself. The Problem's **autopilot**
looks after them. What may heal by itself, such as a usage limit or a missing
agent slot, it leaves alone for a while. For a failed issue it decides whether
to try again, close it, split it or wait. Set it when you make the app, or
with:

```bash
kubectl -n webshop patch problem meal-planner --type merge -p '{"spec":{"autopilot":"On"}}'
```

| Autopilot | What it does |
| --- | --- |
| `Ask`, the default | Decides, and waits for you. You see what it would do and why under *Decisions*. A prompt answers it, such as "Do what you suggest." or "Close the CLI issue instead." |
| `On` | Decides, and does it. |
| `Off` | Does nothing without a prompt. |

What only you can decide, such as a Crew whose Agent is missing, always comes to
you. A Crew never tries an issue more than three times, whatever the mode, and
each of these rounds is in the Problem's history.

## What next

- [Release an app](releases.md)
- [Take requests from GitHub issues](requests.md)
- [Choose what merges without you](approvals.md)
