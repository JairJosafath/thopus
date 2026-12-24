# Crews, Agents and Tasks

This Crew builds the webshop's order service, two issues at a time, and asks
you before it changes the database:

```yaml {filename="crew.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
  namespace: webshop
spec:
  unitRef: {name: orders-api}      # the one application it works on
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}        # one Agent may do several jobs
  parallel: 2                      # work on two issues at once
  approval:
    - paths: [orders-api/migrations/]
      require: Person              # you approve changes to the database
```

**Without the last three lines, nobody is asked:** a Crew merges what its checks
and its reviewer pass. This page says who does the work, what decides a merge
and what stops a Crew. [How a change gets built](change.md) follows one issue
through it.

## Three words

- An [**Agent**](../../config/crd/bases/factory.thopus.io_agents.yaml), with a
  capital, is a worker you can name: an agent program such as Claude Code, a
  model, a sandbox image, and limits on its time and its rounds.
- A [**Crew**](../../config/crd/bases/factory.thopus.io_crews.yaml) belongs to
  one Unit, one application. It says which Agent does which job there. A Unit has
  no agents at work until it has a Crew.
- A [**Task**](../../config/crd/bases/factory.thopus.io_tasks.yaml) is one piece
  of work under way, usually one issue. The Crew makes it, and its status shows
  how far it is.

These are the Crews of the webshop (demo data, cut):

```console
$ kubectl -n webshop get crews
NAME          UNIT          PHASE     PARALLEL   TASKS                               AGE
catalog-api   catalog-api   Waiting   1                                              3h
orders-api    orders-api    Working   2          ["orders-api-14","orders-api-15"]   3h
storefront    storefront    Paused    1                                              3h
```

A Crew is `Working`, `Idle` when no issue is ready, `Paused` by you, or
`Waiting` because its Unit isn't ready or its `main` isn't protected yet.
[The steps of a change](change.md#the-steps) say what each phase of a Task
means.

## The jobs

A Crew always names an implementer and a reviewer. The other jobs are off until
you name an Agent for them.

| Job | What it does | Without it |
| --- | --- | --- |
| Triager (`triager`) | Reads a new issue and decides: ready to build, needs a spec, needs a person, or a duplicate | A person decides |
| Spec writer (`specWriter`) | Writes down the problem, the approach and what done means | A person writes it |
| Implementer (`implementer`) | Writes the change and its tests on a branch | Always there |
| Reviewer (`reviewer`) | Reads the change against the issue, and approves it or asks for changes | Always named; a [rule](#who-approves) can skip it |
| Verifier (`verifier`) | Starts the changed program and tries each point of the issue | The reviewer's approval is enough |

The planner, which turns an idea into applications and their first issues, is
no part of a Crew: it belongs to the [Problem](model.md#a-problem-written-by-hand-or-planned).
A Crew that a planner made has an implementer and a reviewer only.

thopus comes with these Agents:

| Agent | Model | Longest run |
| --- | --- | --- |
| `planner` | claude-opus-5-5 | 60 minutes |
| `designer` | claude-opus-5-5 | 60 minutes |
| `implementer` | claude-sonnet-5-5 | 90 minutes |
| `reviewer` | claude-opus-5-5 | 45 minutes |
| `stand-in` | none: it follows a script, to try the loop without a key | 15 minutes |

If you choose your own, give the reviewer a stronger model than the implementer,
or at least another one. `routes` on the Crew send issues with a label to
another Agent, such as `kind/docs` to a cheaper model.

## Who approves

**By default no person approves a merge.** You change that with
[`approval` rules](../getting-started/approvals.md). A rule says which changes
it is for, by path, by label or by size, and what they need:

| `require` | The change merges when |
| --- | --- |
| `None` | the checks pass; no agent reviews it |
| `Reviewer` | the checks, the reviewer and any verifier pass; this is the default |
| `Person` | they pass, and then a person approves |

Each changed file takes the first rule that matches it, and the strictest
answer counts for the whole change. Paths start at the root of the repository;
`orders-api` shares one, so its folder comes first. With the Crew above, a
change to `orders-api/app/main.py` merges without you, and one that also touches
`orders-api/migrations/` waits. In a Crew with rules, a reviewer can also call
a change high-risk, and then it waits for you as well.

You approve on the pull request, or in the UI or chat once you have set those
up. An approval from one of the factory's own accounts does not count.

Some things have a rule of their own:

- **A spec** waits for a person, unless the Crew says `specApproval: Reviewer`.
- **A Standard change**, a change to a protected file such as a CI workflow,
  gets an issue and a review of its own, and no person's approval. [The
  fence](fence.md#what-an-agent-can-change) has the details.
- **A deploy to production** waits for a person, unless you change that: see
  [Releases](releases.md#where-it-goes).

## An issue's life

An issue carries one label that says where it is, on every Git host the same:

```mermaid
flowchart TD
  accTitle: An issue's life. A proposed issue is triaged to ready, to needs-spec or to needs-human. A spec that is approved makes it ready. A ready issue goes in progress, and ends merged and closed, or goes to a person.
  proposed["status/proposed"] -->|"clear"| ready["status/ready"]
  proposed -->|"too big or vague"| spec["status/needs-spec"]
  proposed -->|"a question for you"| human["status/needs-human"]
  spec --> review["status/spec-review"]
  review -->|"spec approved"| ready
  ready --> progress["status/in-progress"]
  progress -->|"merged"| closed["Closed"]
  progress -->|"failed"| human
  human -->|"you relabel it"| ready
```

You file issues, and so does thopus. What a planner or a
[schedule](../getting-started/schedules.md) files starts as `status/ready`. What
a reviewer suggests for later, a failed deploy or an [alert](../alerts.md) starts
as `status/proposed`.

Without a triager, a person labels what is proposed. A triager leaves a
reviewer's suggestions alone: they stay in the milestone *Later* until you take
them up. [Issue labels](../reference/labels.md) lists every label.

## What stops a Crew

| Limit | Default | What happens there |
| --- | --- | --- |
| `parallel` on the Crew: issues at once | 1, or 3 in a Crew that a planner made; 5 at most | The next issue waits |
| `maxRounds` on the Agent: rounds in one Task | 3 | The Task fails, and the issue goes to a person as `status/needs-human` |
| Failed Tasks for one issue | 3, fixed; one that failed through its CI runner doesn't count | The Crew stops trying it |
| `timeoutMinutes` on the Agent: one run | 45, or as in the table above | The run is ended, and the round is lost |
| `taskBudgetUSD` on the Crew: money for one Task | **None** until you set it | No further run starts until you raise it |

Rounds are counted by the implementer's Agent. In the last round, a gap that
`main` has as well does not hold a change that is otherwise good: it becomes an
issue of its own, labelled `status/ready`.

`paused: true` stops the Crew from taking new issues, and work under way goes
on. With `pauseRuns: true` as well, the agents at work stop after the tool they
are using, and go on from there when you take it away.

## Next steps

- [Configure a Crew](../guides/crew.md): each field, and what to set it to.
- [Require your approval](../getting-started/approvals.md): the rules,
  with examples.
- [Models and providers](../guides/models.md): other agents, models and keys.
- [The fence](fence.md): what an agent can reach, change and spend.
