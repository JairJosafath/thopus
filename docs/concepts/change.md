# How a change gets built

A change gets built in rounds: an implementer writes it, the repository's checks run,
a reviewer judges it, and thopus merges it. An issue with a checklist and the label
`status/ready` starts the first round. In a shared repository, the default, it also needs
the part's label, such as `unit/orders-api`: without it nothing happens, and nothing tells
you.

![One change, from the issue to the merge. The implementer writes it, the checks run, the reviewer judges it, you approve it if a rule asks for you, and thopus merges it. Red checks, or a reviewer or a person who asks for changes, start the next round, three by default. When none is left, the issue waits for you.](../drawings/change-rounds.svg)

**By default no merge waits for you.** An [approval rule](../getting-started/approvals.md)
puts you in the round. With `require: None`, a rule lets a change merge on the checks
alone, without a reviewer. The implementer and the reviewer always run apart, even if one
Agent does both jobs.

## When a round isn't accepted

Issue 14 asks `orders-api` to *Reject orders for products out of stock*. The checks pass,
but the reviewer finds that two orders can still take the last one:

![The timeline of issue 14 in the app. Round 1 was written and its checks passed. The reviewer did not accept it: "Stock is read before the lock; criterion 2 is not met." Round 2 started, and waits, as the agent's usage limit is reached.](../guides/images/crop-timeline.webp "The timeline of one issue. Demo data.")

After the last round the issue comes back to you with the label `status/needs-human` and
the reason. Make it clearer or smaller and label it `status/ready` again.

**One exception:** if all that the reviewer still objects to is a gap that `main` has too,
thopus merges the change. It files each gap, at most three, as a `status/ready` issue, and
the crew builds those without asking you. If you [require your
approval](configure-it.md#require-your-approval) for every change, that merge waits for you,
and so do the changes for those issues.

## How a change can end

| End | What happens |
| --- | --- |
| Merged | The round was accepted. thopus closes the issue |
| `Blocked` | The agent can't do it yet, or not in its sandbox. The issue comes back to you, with its reason |
| `NothingToDo` | What you ask for is already so. thopus closes the issue with the agent's explanation, and no reviewer reads it |
| Open point | One point needs your device, your account or a purchase. The rest merges, and a new issue, `kind/by-hand`, has that point for you |
| `Failed` | No round is left. The issue comes back to you, with the last reason |

## Made-up evidence is refused

An early version of thopus had no *open point*. An agent was asked for pictures of an
editor that its sandbox didn't have:

![What happened to a request for screenshots, before and now. Before, the implementer had no editor to run and drew three pictures, and the reviewer approved them. Now the implementer leaves that point open and says why, the reviewer approves the rest, and a new issue with the open point waits for you.](../drawings/made-up-shots.svg)

Both agents are now told to refuse made-up evidence, and the reviewer is told to open
every picture. That makes it less likely, not impossible.

## Several changes at once

A crew can work on several issues, each on a branch of its own. When one merges, the
others take the new `main` in before they are judged, and again before they merge:

![Three changes and one main. Change 14 merges first, so main moves. Change 15 takes the new main in, its checks run again, and thopus merges it. Change 16 conflicts with the new main. Its implementer solves that, the checks run again, and the reviewer judges it again before thopus merges it.](../drawings/one-main.svg)

Neither costs a round. While the checks of `main` itself are red, no new change starts.

## What costs no round

| What went wrong | What thopus does |
| --- | --- |
| The model is overloaded, or its usage limit is reached | Waits, then goes on where the agent stopped |
| A node shuts down | Goes on from the last checkpoint, or runs that step again |
| A CI job runs out of memory | Runs it again, at most twice in a round. After that the `Task` fails |

This way from issue to merge was *run for real* once, on the built-in Gitea with thopus
0.3.0. Approval rules are *tested against fakes*: [Feature status](../reference/status.md).

## Next steps

- [Who does the work](crews.md): the agents of a crew, and where issues come from.
- [Write a good issue](../guides/write-issues.md): the checklist decides what you get.
- [From merge to production](releases.md): merged is not yet released.
