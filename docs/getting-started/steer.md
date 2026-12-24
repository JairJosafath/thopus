# Change a running app

A planned app is never finished with its first plan. You say in plain words what
should be different, and thopus plans one more round on top of what exists: it
files issues in the repositories you have, or adds a part. The same words answer
the planner's questions, the reviewer's suggestions and the issues that failed.

## What you need

- An app that a planner made. In Kubernetes it is a Problem (what you want
  built, and why). The commands name `meal-planner` of [Build your first
  app](problems.md), in project `webshop`.
- The [web UI](../guides/ui.md), or `kubectl` on the cluster.
- 10 to 30 minutes for the planner to plan a round. Each round, and the work it
  files, spends from your model account.

## Ask for a change

On the app's page, under *Story*, write in *Ask for a change* and press *Ask*.
One wish in one or two sentences is enough, such as "Show the delivery cost
before checkout."

![The page of the app Webshop, with a box that says what waits on you and a box to ask for a change](../guides/images/ui-app.webp "Ask for a change here. What waits for you stands above it. Demo data.")

With `kubectl`, a prompt is an entry in the Problem's
[`prompts`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-prompts).
The first one makes the list:

```bash
kubectl -n webshop patch problem meal-planner --type merge \
  -p '{"spec":{"prompts":["Let us mark a dinner as cooked."]}}'
```

Each later one goes at the end:

```bash
kubectl -n webshop patch problem meal-planner --type json \
  -p '[{"op":"add","path":"/spec/prompts/-","value":"Show the list by aisle."}]'
```

A round adds at most 10 issues. It never makes a repository again, so your code
stays as it is until an issue's pull request merges.

> [!NOTE]
> A prompt can't be edited or taken back. If you change your mind, add another
> that says so: "Forget the aisles, sort by name."

## Answer a question

When the planner can't go on without you, it stops and asks. The app shows *The
planner asks* with the question; write your answer below it and press *Answer*.
The questions of all your apps are also under *Decisions*.

![The planner of the app loyalty-points asks which payment provider pays out redeemed points, with a box for the answer](../guides/images/app-asks.webp "The question, and the box that answers it. Demo data.")

With `kubectl`, the phase is `NeedsInput`. This prints the question; answer it
with a prompt, as above:

```bash
kubectl -n webshop get problem meal-planner \
  -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

## Take or skip a suggestion

A reviewer may suggest more work while it judges a change. Nothing is built from
a suggestion until you say so. Answer in a prompt, all at once or by number:

- "Take the suggestions about input safety, skip the rest."
- "Yes to orders-api #17, no to the others."

The ones you take go to the Crew that builds that part. The others are closed
with your words.

## Answer a failed issue

An issue fails when its Task (the work on one issue) used up its rounds, when the
agent gave up, or when the issue was too unclear to start. The app says why in a
sentence. Say what to do: "Try the CLI
issue again, the checker it needs is merged now." Your words are added to the
issue, so say what the agent should do differently.

An issue with three failed Tasks isn't tried again as it is. It is closed and
filed anew, reworded or split.

By default the planner looks at failed issues itself and brings you a proposal.
[Let an app fix itself](../guides/autopilot.md) says how to change that.

## See that it worked

```bash
kubectl -n webshop get problems
```

This is demo data, not a real run, with some rows left out:

```console
NAME               DISPLAY NAME    PHASE         ROUND   SUGGESTIONS   FAILED   NEEDS YOU   RELEASES   AGE
loyalty-points                     NeedsInput    1                                                     50m
returns                            Planning      1                                                     5m29s
webshop            Webshop         Planned       3       2                      1           v0.2.0     3h
```

`ROUND` goes up by one when the planner starts on your prompt, and the phase goes
from `Planning` through `Applying` to `Planned`. `SUGGESTIONS`, `FAILED` and
`NEEDS YOU` count what waits for an answer.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| The prompt is there and no round starts | The app is paused, or a round still runs. A paused app takes the prompt when you resume it. |
| `NeedsInput` | The planner asks something, or something it needs is missing, such as an Agent or the model's credential. The message says which. A missing thing needs no prompt: the round goes on once it is there. |
| `Failed` | Read the message on the app's page and fix what it names. A new prompt starts another round. |
| `kubectl` refuses the 51st prompt | A Problem holds 50. The UI makes room by itself. With `kubectl`, take the oldest planned ones out and raise `spec.promptsRetired` by as many, in one change. |

## Next steps

- [Let an app fix itself](../guides/autopilot.md): how much happens without
  you.
- [Write a good issue](../guides/write-issues.md): for a change so small that it
  needs no plan.
- [Take requests from your users](requests.md): let users ask too.
- [Release an app](releases.md): ship what the rounds built.
