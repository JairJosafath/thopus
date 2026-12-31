# Your own AI

The AI you already use, such as Claude Code on your subscription, can plan your apps. thopus needs no model key for
that. It checks the plan, and you decide.

![Your own AI plans an app. You enter an idea. thopus offers the work on the Git host. Your AI, on your laptop, claims it and pushes a plan. thopus checks the plan; one that breaks a rule goes back with the reasons. One that passes waits for you: you ask for changes, or approve it, and then thopus makes the parts, the first issues and the context.](../drawings/your-ai-plans.svg)

> **Status:** [`after v0.34.1`](../reference/status.md), [tested against fakes](../reference/status.md)

It can [take issues in a crew](your-ai-in-a-crew.md) too, but never review. So building needs a reviewer inside thopus,
with [a model key](../getting-started/set-up.md#add-a-model-key) or [a model you host](models.md#a-model-you-host).

## 1. Connect it

In **Settings**, *Set up*, press *Connect your AI*. It is also under your account, in *Agents acting for you*. Keep the
name that stands there and press *Connect*. The page then shows what to do on the machine your AI runs on:

| Step | What you do |
| --- | --- |
| Get thopus on your machine | [Download](https://github.com/JairJosafath/thopus/releases/latest) one program, and install it as below |
| Open the Git host | After the quickstart, run `bash quickstart.sh --open git` where thopus runs. Keep it running |
| Connect | Copy the line, and paste the code when it asks |
| Tell your AI | Choose your tool, and run its line once |

For the webshop, on a Mac, that is:

```sh
mkdir -p ~/.local/bin && install -m 0755 ~/Downloads/thopus-darwin-arm64 ~/.local/bin/thopus
thopus connect http://localhost:3000 webshop-my-ai-7k2pq --operator THE-LOGIN-ON-THE-PAGE
claude mcp add --scope user thopus -- thopus mcp
```

On Linux the file is `thopus-linux-amd64` or `-arm64`. The code works once, for an hour, and only the page that made it
has it. Left the page? Press *New code*.

### On GitHub or GitLab

There you make the account for your AI yourself, one that administers nothing. `thopus connect` asks for its token
instead of a code:

| Git host | The token may |
| --- | --- |
| GitHub | `repo`, in a classic token |
| GitLab | `api` and `write_repository` |
| A Gitea of your own, without a code | `repository` and `issue` (read and write), `user` (read) |

The account can write only while a round of planning is its to do. So **on GitHub every round starts with an
invitation**: sign in as that account and accept it, or your AI finds nothing to plan.

## 2. Give it an idea

Press *New idea*, and choose your AI under *Planned by*. For an app you have, open its *Settings*, *Who plans it*.
thopus can't start your AI. Open it where you connected it, and say:

```text
Plan what thopus has for me
```

It takes the plan, reads your idea and the rules, and hands in what it wrote. The app's page says when it took it, and
when it last gave a sign.

## 3. Decide

The app's page shows its parts, its first issues, what it chose and what it asks.

| Press | What happens |
| --- | --- |
| *Approve plan* | thopus makes the parts, their repositories, the first issues and [the context](explorer.md) |
| *Ask for changes* | Your AI gets your words with the next offer. Its next plan needs a new approval |
| *Let another agent plan* | An agent inside thopus does the round. It needs a model key |

Nothing is made before you approve, whatever [the app may decide itself](steer.md#decide-what-happens-to-failed-issues). If the plan changes while you
read, the page asks you to read the new one. Decide this yourself: an AI that uses your browser counts as you.

## What this agent does not get

| An agent in the cluster has | Yours has |
| --- | --- |
| A [fence](../concepts/fence.md) around it | Whatever your machine can reach |
| A cost limit | None: thopus doesn't see its cost |
| A key it can't read, and a token for one run | Your model account, and a token until you stop it |
| Work that is saved at a pause | Only what it pushed |
| Sources it looked up, checked by a second session | What it looked up stays an open question |
| The [test environment](test-environments.md) that a label asks for | None |

## Take it away

Press *Stop* on the page. It gets no more work, and an account that thopus made is locked. Then, on your machine:

```sh
thopus disconnect webshop-my-ai-7k2pq
```

If you made the account yourself, end its token on the Git host too: thopus never had it. *New code* connects your AI
again.

## When it doesn't work

| You see | What to do |
| --- | --- |
| *Not connected*, *Code not taken* | Press *New code* and use it within the hour |
| *Account not taken* | Press *New code*: it comes with a new name |
| *Waiting for* your AI, for long | Start it, and say the words above. On GitHub, accept the invitation first |
| *Nobody can plan it* | The page says why. Connect the AI again, or let another agent plan |
| Your AI finds nothing to plan | Is the Git host open on that machine? Is your AI chosen under *Planned by*? |
| *Building waits* after you approved | Add a model key: the reviewer runs inside thopus |

[All states](../reference/conditions.md#a-plan-by-your-own-ai), with what to do about each.

## Next steps

- [Let it take issues too](your-ai-in-a-crew.md).
- [From idea to plan](../concepts/idea-to-plan.md): what a good plan has.
