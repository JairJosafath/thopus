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

## Write a crew

This file adds a triager, a spec writer and a verifier to the crew of `orders-api`.
Highlighted is what the planner leaves out:

```yaml {filename="crew.yaml",hl_lines=["10-17"]}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
  namespace: webshop
spec:
  unitRef: {name: orders-api}      # can't change later
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}        # sorts proposed issues
  specWriter: {name: planner}      # you approve what it writes
  verifier: {name: reviewer}       # starts the change and tries it
  taskBudgetUSD: 20                # per issue and attempt
  approval:
    - paths: ["orders-api/pyproject.toml"]
      require: Person              # you approve new dependencies
```

```sh
kubectl apply -f crew.yaml
```

**This replaces the crew's whole list of approval rules.** Put a
`require: Person` you already set in this file too, or changes merge without you. What you
take out of the file later, `kubectl apply` removes. If the part has a repository of its
own, write `pyproject.toml` without `orders-api/`.

The crew takes the next ready issue with these agents. The triager, the spec writer and
the verifier are *tested against fakes*: [Feature status](../reference/status.md).

**What overrules it:** on a crew that the planner made, the app writes `parallel` and
`releaseCadence` back. [Set those two on the app](configure-it.md#main-settings). The rules and the
limit in this file overrule the app's `crewDefaults`.

## What stops a crew

| Limit | Default | Then |
| --- | --- | --- |
| Issues at once, `parallel` | 1, or 3 if the planner made the crew | The next issue waits |
| Rounds, `maxRounds` on the Agent | 3 | The issue comes back to you |
| Attempts for one issue | 3, fixed | The crew leaves it alone |
| Time of one run, `timeoutMinutes` on the Agent | 45 minutes; 90 for `implementer` | The run ends, and the round is lost |
| Money, `taskBudgetUSD` | **None** | No further run starts. The one under way can [pass the limit](../operate/cost.md) |
| [Daily budget](../operate/cost.md#limit-the-cost-of-a-day) | **None** | Nothing starts until tomorrow |
| `paused: true` | Off | No new issue starts |

Change the Agents that came with thopus [in the chart](../guides/models.md#set-the-charts-models):
an upgrade sets them back.

## Work beside them

You can push to a crew's pull request while its checks run or while it waits for you:
thopus then checks and reviews your commit as well. Don't push while the implementer works:
its own push is then refused, and the round and its cost are lost.

[Your own Claude Code](../guides/external-agents.md) can take an issue too. It can write, but not
review or merge.

## Next steps

- [Send hard issues to a stronger model](configure-it.md#send-hard-issues-to-a-stronger-model):
  this fills `implementer-strong`.
- [Approvals](../guides/approvals.md): choose what waits for you.
- [What an agent can't do](fence.md): the limits around the agents in your cluster.
