# Get better results

When the agents of a Crew build the wrong thing, or fail three times on the same
issue, the cause is usually in one of four places: the issue, what the
repository tells them, the checks, or the model. This page goes from what you see
to the one setting that changes it.

## What you need

- A Crew (the agents that work on one Unit) that has built a few issues, such as
  `orders-cli` of [Build an app by hand](../getting-started/first-app.md).
- `kubectl` on the cluster, and an account on the Git host.
- Money to try things: every attempt spends from your model account.

## Read what happened first

Open the pull request of the issue that went wrong. The implementer's summary
says how it read each acceptance criterion, and the review says what was missing.
Then ask the Task (the work on one issue), here the one for issue 7, how it went:

```bash
kubectl -n webshop get task orders-cli-7 \
  -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
```

A reason that isn't about the change, such as a runner without disk space, is in
[Troubleshooting](../getting-started/troubleshooting.md). Nothing on this page
helps there.

## Find what to change

| What you see | Most likely | Change this |
| --- | --- | --- |
| It built the wrong thing, and the review passed it | The criteria allow it | [The issue](write-issues.md#2-write-criteria-that-a-test-can-check): name the input and the result. For a design choice, [ask for a spec first](write-issues.md#3-ask-for-a-spec-when-the-shape-is-open). |
| Three rounds, then the Task failed | The issue is too big, or two criteria conflict | Split it. If the remarks differ each round, try [a stronger implementer](models.md#send-some-issues-to-another-agent) for that label. |
| Each round ends at the time limit | The work or its checks take too long | Split the issue, or raise the Agent's `timeoutMinutes` (5 to 240, 45 by default). |
| It ignores how you do things | Nobody told it | [Write it down](#tell-the-agents-how-you-work) in the repository. |
| The reviewer lets mistakes pass | It checks other things than you do | Its guide `docs/agents/reviewer.md`, or a stronger model for the reviewer. |
| CI is green, and the program doesn't work | The tests don't cover it | A test in `make check`, and [a verifier](#have-the-change-tried). |
| A page looks wrong | The agents never saw it | [A browser](test-environments.md#use-the-browser), with the label `env/browser` on the issue. |
| You can't say which model is better | You have seen too few cases | [A Benchmark](benchmarks.md) on goals like your own. |

## Tell the agents how you work

What you write reaches different agents, so choose the place by who has to know:

| Where | Who reads it | When it counts |
| --- | --- | --- |
| `AGENTS.md` in the repository | Every agent that works there | From the next run |
| `docs/agents/implementer.md`, `docs/agents/reviewer.md` | The agent with that job | From the next run |
| The Problem's [`preferences`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-preferences) | The planner, when it chooses parts and tools | From the next round. At most 20 sentences of 300 characters. Without them, the Project's count. |
| The Problem's [`domainRefs`](../../config/crd/bases/factory.thopus.io_problems.yaml#spec-domainrefs) | Every agent, as `docs/agents/domain/` in the repository | Only for repositories made after you set it. At most 5 Domains, guides to a subject such as a webshop. |

In a repository that Units share, these files are in each Unit's folder.

**With a Standard,** as in every repository that thopus made from its own catalog,
`AGENTS.md` and `docs/agents/` come from it, and agents can't change them. You do
that, with a pull request of your own. Merging it takes the operator's account or an
administrator of the repository. The Standard's updates
[keep your change](../concepts/scaffolding.md#standards-keep-following) where the
two don't touch the same lines. For a rule that holds in every repository, use a
Standard of your own.

**In a repository that you [adopted](../adopt.md) without a Standard,** an agent writes
`AGENTS.md` first, and a later change can touch it too. Hold it for yourself with an
[approval rule](../getting-started/approvals.md#what-a-rule-says) on that path.

Write rules that can be checked: "Money is in whole cents, never a float" does
more than "write clean code". A rule that a linter can check belongs in the
linter.

## Have the change tried

A **verifier** is one more agent. After the review it starts the changed program
and tries each criterion. It uses `make verify` if the repository has one, else
what the README says. This gives the job to the Agent `reviewer`:

```bash
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"verifier":{"name":"reviewer"}}}'
```

It costs one more run for each round that the reviewer approves. To take it away,
set `"verifier":null`.

## Change one thing at a time

1. Pick two or three small issues whose right answer you know, such as changes
   that you made yourself before.
2. Write their criteria first, and don't touch them after.
3. Change one thing: a rule, a model or a setting.
4. File issues of the same kind and size, and compare the rounds, the time and
   the reviewer's remarks. An issue that merged isn't built again.

One good run proves little: the same agent can fail the same issue tomorrow. A
Benchmark does these steps for Agents, with repetitions, a budget and nothing
merged.

![A Benchmark's result: two variants with the share approved, rounds, time and cost, and the sentence "No clear difference at 12 finished runs"](images/benchmark.webp "Twelve runs, and still no clear winner: the ranges overlap. Demo data.")

## See that it worked

The issues you try now merge in fewer rounds. `ROUND` counts them:

```bash
kubectl -n webshop get tasks
```

This is demo data. Issue 13 failed in its third round, and merged in the first
round of its second Task:

```console
NAME                          UNIT         ISSUE   PHASE              ROUND   CHECKS    REVIEW    AGE
orders-api-13                 orders-api   13      Failed             3       failure   changes   84m
orders-api-13-2               orders-api   13      Merged             1       success   approve   45m
```

To watch quality all the time, have a [Scorer](benchmarks.md#judge-finished-work)
judge merged changes by criteria of yours.

## When it doesn't work

If an issue fails whatever you change, it may be work for a person. [Keep some
work for people](write-issues.md#4-keep-some-work-for-people) says which. After
three failed Tasks the Crew stops trying it anyway.

## Next steps

- [Write a good issue](write-issues.md): weak and strong criteria side by side.
- [Compare Agents and judge their work](benchmarks.md): numbers instead of an
  impression.
- [Configure a Crew](crew.md): every setting of a Crew, and when to use it.
