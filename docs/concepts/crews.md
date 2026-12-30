# Who does the work

A crew is the group of agents that works on one part of your app. It always has an
implementer and a reviewer, and you can name agents for more jobs.

![The crew of orders-api. The planner files issues for it. The implementer and the reviewer are always there. Grey are the jobs that are empty until you name an agent for them: the triager and the spec writer before the implementer, the verifier after the reviewer, and implementer-strong, which writes the issues labelled hard for the same reviewer.](../drawings/crew-roles.svg)

The crew is a `Crew` object, and each job names an `Agent`: a program such as Claude Code,
a model, and limits. One Agent may do several jobs, each in a run of its own. A crew that
the planner made has only an implementer and a reviewer.

## Where issues come from

Everything a crew builds is an issue in the part's repository:

![Where a crew's issues come from. An issue from the planner, from a schedule, or from a new release of a part is ready at once. So is your own, once you give it the label status/ready and a checklist. An issue from the repository's form, an alert or a failed deploy, and a reviewer's remark start as proposed, and wait until someone accepts them. The crew builds only what is ready.](../drawings/into-one-list.svg)

| Issue from | The crew builds it |
| --- | --- |
| The planner | Yes: it sets the labels |
| You | With the label `status/ready` and a checklist. In a shared repository also the part's label, such as `unit/orders-api`. One from the repository's form starts as `status/proposed` |
| An alert | Once you or a triager accept it |
| A reviewer's remark | Once you accept it: a triager doesn't. One kind is ready at once, a gap that `main` has too, found in the [last round](change.md#when-a-round-isnt-accepted) |
| A part's release | It files an issue only in the parts that bundle it |

Without a `status/` label, or in a shared repository without the part's label, nothing happens,
and nothing tells you.

## Change a crew

The crew's page shows who does what, which rules hold a change, and what it does on a timer. There you pause it, set how
many issues it builds at once, and turn releases on. To give its agents another model, [change the
agents](../guides/models.md#change-an-agents-model).

Naming an agent for one of the grey jobs has no form yet: [set it from a file](../advanced/crew.md#a-whole-crew). The
triager, the spec writer and the verifier are *tested against fakes*: [Feature status](../reference/status.md).

## What stops a crew

| Limit | Default | Then |
| --- | --- | --- |
| Issues at once | 1, or 3 if the planner made the crew | The next issue waits |
| Rounds, set on the agent | 3 | The issue comes back to you |
| Attempts for one issue | 3, fixed | The crew leaves it alone |
| Time of one run, set on the agent | 45 minutes; 90 for `implementer` | The run ends, and the round is lost |
| [Money for one attempt](../advanced/crew.md#limits) | **None** | No further run starts. The one under way can [pass the limit](../operate/cost.md) |
| [Daily budget](../operate/cost.md#limit-the-cost-of-a-day) | **None** | Nothing starts until tomorrow |
| *Pause crew* | Off | No new issue starts |

What you change on an agent in the UI stays when you upgrade.

## Work beside them

You can push to a crew's pull request while its checks run or while it waits for you:
thopus then checks and reviews your commit as well. Don't push while the implementer works:
its own push is then refused, and the round and its cost are lost.

[Your own Claude Code](../guides/external-agents.md) can take an issue too. It can write, but not
review or merge.

## Next steps

- [Send some issues to another agent](../guides/models.md#send-some-issues-to-another-agent):
  this fills `implementer-strong`.
- [Approvals](../guides/approvals.md): choose what waits for you.
- [What an agent can't do](fence.md): the limits around the agents in your cluster.
