# How a change gets built

Someone files this issue for `orders-cli`, a command-line tool of the webshop,
and labels it `status/ready`:

```markdown
Total an order

`orders-cli total` reads an order from standard input, one line per item as
`QUANTITY PRICE`, and prints the order's total with two decimals.

## Acceptance criteria

- [ ] `printf "2 4.50\n1 10\n" | orders-cli total` prints `19.00` and exits 0.
- [ ] Empty input prints `0.00`.
- [ ] A line that is not two numbers prints an error naming its line number
      to standard error and exits 1.
- [ ] `orders-cli` without a command prints its usage, which lists `total`,
      and exits 2.
- [ ] Table tests cover each case, and `make check` passes.
```

From there no person has to act. In a real run, with thopus 0.3.0, one agent
wrote the change (232 lines added and 19 removed, in 5 files), CI passed, a
second agent approved, and thopus merged the pull request. Three remarks of the
reviewer became new issues.

From the label to the merge that took about four minutes: about two for the agent
that wrote it, with the start of its pod, and less than one each for CI and the
review. It was a small change in a new repository. It is also the only run with
real models that we have published: there is none of a later version yet.

You stay in charge in three places: what you ask for, which changes wait for
you, and what goes to production. This page follows the issue from label to
merge. The pull request and the review it quotes are from that real run.

## The steps

A **Crew** is the group of agents that works on one application. For each issue
it takes, it makes a **Task**, and the Task's phase says how far the work is.

| Step | Who acts | Issue label | Task phase |
| --- | --- | --- | --- |
| [1. The issue is made ready](#1-the-issue-is-made-ready) | A person, a planner or a triager | `status/ready` | no Task yet |
| [2. The Crew takes it](#2-the-crew-takes-it) | The operator, thopus' own program | `status/in-progress` | `Pending` |
| [3. An agent writes the change](#3-an-agent-writes-the-change) | The implementer | `status/in-progress` | `Implementing` |
| [4. CI checks it](#4-ci-checks-it) | The Git host's CI | `status/in-progress` | `Checking` |
| [5. Another agent judges it](#5-another-agent-judges-it) | The reviewer, then a verifier if you have one | `status/in-progress` | `Reviewing`, `Verifying` |
| [6. A person approves, if you asked for that](#6-a-person-approves-if-you-asked-for-that) | You | `status/in-progress` | `AwaitingApproval` |
| [7. The operator merges it](#7-the-operator-merges-it) | The operator | closed | `Merged` |

`kubectl` shows the phase of each Task. Here two other applications have Tasks at
each of steps 3 to 6 (demo data, cut). `orders-api-21-spec` is the design of a
change, which waits for a person. `api-reference` was started by hand, so it has
no issue, and its `REVIEW` is still the verdict on round 1:

```console
$ kubectl -n webshop get tasks
NAME                 UNIT            ISSUE   PHASE              ROUND   CHECKS    REVIEW    AGE
api-reference        inventory-api           Reviewing          2       success   changes   75m
orders-api-15        orders-api      15      Checking           1       pending             25m
orders-api-21-spec   orders-api      21      AwaitingApproval   1       success   approve   70m
orders-api-23        orders-api      23      Verifying          1       success   approve   45m
orders-api-24        orders-api      24      Implementing       1                           12m
```

Steps 3 to 6 are one **round**. A round that isn't accepted starts the next
one, up to three:

```mermaid
flowchart TD
  accTitle: A Task's rounds. The implementer writes the change, CI checks it, the reviewer and then the verifier judge it, and a person approves if a rule asks for one. Then the operator merges. A failed check or a request for changes starts the next round. When no round is left, a person is asked.
  implement["Implementer writes the change"] --> ci["CI runs the checks"]
  ci -->|"pass"| review["Reviewer judges it, then a verifier if there is one"]
  ci -->|"fail"| next["Next round, with what went wrong"]
  review -->|"approve"| person["A person approves, if a rule asks"]
  review -->|"changes"| next
  person -->|"approve"| merge["The operator merges"]
  person -->|"changes"| next
  next -->|"rounds left"| implement
  next -->|"none left"| human["Issue goes to status/needs-human"]
```

## 1. The issue is made ready

A Crew builds only an open issue labelled `status/ready` whose text has a
heading *Acceptance criteria* with at least one checkbox. You can write it so
yourself, and an issue that a planner files starts that way. In a repository
that several Units (applications) share, the issue also needs the Unit's own
label, such as `unit/orders-api`.

An issue that starts as `status/proposed` waits for somebody to sort it. That
is you, or a **triager**, an agent that reads new issues, if the Crew has one.
The triager:

- adds the checklist to a clear issue if it is missing, and labels it
  `status/ready`;
- labels one that is too big or too vague `status/needs-spec`. Then a spec, a
  short design, comes first, from the Crew's spec writer or from you;
- asks you, with the label `status/needs-human`, what only you can answer;
- closes one that was asked before as a duplicate.

**When it goes wrong.** An issue labelled ready without the checklist comes back
as `status/needs-human`, before a model is called. The comment says why, with
an example to copy.

## 2. The Crew takes it

The Crew makes the Task `orders-cli-1`, named after the Unit and the issue. The
operator relabels the issue, assigns it to the agents' account and says who
will work on it. With the Agents that come with thopus:

> Task `orders-cli-1` picked this up: Agent `implementer` (claude-sonnet-5-5)
> implements, Agent `reviewer` (claude-opus-5-5) reviews, in up to 3 rounds.

A Crew works on one issue at a time unless its `parallel` says more. An issue
with `priority/urgent` goes first, and one that depends on an open issue waits
for it.

**When it goes wrong.** The first round waits while the checks of `main` still
run. If they are red, it waits with the reason `BaseRed` until they are green
again. It waits as `WaitingForSlot` when the cluster runs as many agents as it
may.

## 3. An agent writes the change

The implementer starts in a sandbox, a pod for this one run, with a copy of
the repository, the issue and the repository's guides for agents. It writes the
code and the tests, and `make check` runs in the sandbox too. The work goes to
the branch `task/orders-cli-1`, and the operator opens the pull request with the
agent's own account of it. In the real run that account had a line for each
criterion, such as:

> Empty input prints `0.00`: met. Tests: `TestTotal/empty`,
> `TestRun/total_of_empty_input`.

It also named what the agent chose where the issue was open (blank lines are
skipped) and what it had not verified (rounding beyond ordinary cases).

**When it goes wrong.**

- The agent can't do it: it changes nothing and says so. The Task fails with
  the reason `Blocked`, and the issue comes back to you with its words.
- There is nothing to do: the Task ends as `Merged` with the reason
  `NothingToDo`, no pull request, and the agent's explanation on the closed
  issue.
- It needs a protected file changed, such as a CI workflow: the operator files
  an issue for that file alone, and the Task waits as `Blocked` until that is
  merged. [The fence](fence.md#what-an-agent-can-change) has the rules.

## 4. CI checks it

CI on the Git host runs the repository's check again, outside the agent's
sandbox. For `orders-cli` that is `make check`, with the linters and the tests.
You see its result on the pull request, as for any other change.

**When it goes wrong.** Red checks start the next round, and the implementer
gets the failure. When it was the machine, such as a runner that ran out of
memory, the jobs run again, at most twice in a round, and no round is lost.

## 5. Another agent judges it

The reviewer runs in a sandbox of its own and did not see the work being done.
It answers `approve` or `changes`:

![The reviewer's approval of pull request 2: it finds each of the five acceptance criteria met, names the tests, and lists remarks that don't block](../images/real-review.webp "Each criterion is judged by itself; the remarks at the end don't hold the merge. A real run, thopus 0.3.0.")

`c4admin` is the operator's own account on the Gitea that thopus installs. It
posts the review for the agent.

If the Crew has a **verifier**, that agent then starts the changed program and
tries each criterion. Without one, the reviewer's word is enough.

**When it goes wrong.** A request for changes goes on the pull request and
starts the next round, and the implementer is given its words.

## 6. A person approves, if you asked for that

**By default nobody is asked, and the change merges.** You decide otherwise with
`approval` rules on the Crew, by path, label or size, such as every change under
`migrations/`. In a Crew with rules, the reviewer can also call a change
high-risk, and then it waits for you too.

You find a change that waits under *Decisions* in the UI. Approve the pull
request on the Git host, with an account that isn't one of the factory's own. Or
approve in the UI or in chat, once you have set those up. The Crew goes on with
other issues meanwhile.

**When it goes wrong.** Request changes, and your words start the next round.
Close the pull request, and the Task ends.

## 7. The operator merges it

Only the operator can write to `main`. It merges the commit that was judged,
closes the issue, and says there after how many rounds.

If `main` moved in the meantime, the operator first merges `main` into the
branch and waits for the checks again. A conflict goes back to the implementer
and costs no round.

The reviewer's remarks for later become issues labelled `status/proposed`, at
most three, in the milestone *Later*. In the real run these were *Total orders
in exact decimal cents*, *Report the line number for overlong order lines* and
*Accept only plain decimal prices*. Nobody builds them until you take them up.
A criterion that no sandbox can meet, such as one that needs a real account,
becomes an issue labelled `kind/by-hand` for you.

Merged is not yet released: see [Releases and deploys](releases.md).

## When a round isn't accepted

The real run needed one round. This Task of `orders-api` needs more: it has to
refuse orders for products that are out of stock. The checks passed, but the
reviewer found one criterion not met, so round 2 started with that remark:

![The timeline of a Task: implementing, checking, an implement run, reviewing, round 1 not accepted, a review run, and round 2 waiting for the agent because its usage limit is reached](../guides/images/crop-timeline.webp "Round 2 waits for the model's usage limit. The wait costs no round. Demo data.")

A node that shuts down or a model service that is overloaded costs no round
either. The Task waits, and goes on from where it stopped when it can.

When the third round isn't accepted, the Task fails. Issue 13 needed a second
Task (demo data, cut):

```console
$ kubectl -n webshop get tasks
NAME              UNIT         ISSUE   PHASE    ROUND   CHECKS    REVIEW    AGE
orders-api-13     orders-api   13      Failed   3       failure   changes   84m
orders-api-13-2   orders-api   13      Merged   1       success   approve   45m
```

The issue then gets the label `status/needs-human` and a comment with the
reason. Read it, make the issue clearer or smaller, and label it `status/ready`
again. The new Task, `orders-api-13-2` here, goes on with the same pull request
if that is still open. After three failed Tasks the Crew stops trying that issue.

## Where you step in

| Where | By default | You can change it with |
| --- | --- | --- |
| What gets built | The issues you label ready, and those a planner files for your idea | A `triager` on the Crew, which labels them for you |
| The design of a big change | You approve the spec, if the Crew has a `specWriter` | `specApproval: Reviewer` |
| What merges | **No person is asked** | [`approval` rules](../getting-started/approvals.md) |
| An issue that failed | You decide; for an app planned from an idea, the planner proposes an answer | [Autopilot](../guides/autopilot.md) |
| What goes to production | You approve each version | `approval` on the [target](releases.md#where-it-goes) |

You can stop at any time: `paused: true` on the Crew keeps it from taking
issues, and with `pauseRuns: true` the agents at work stop too.

## Next steps

- [Write an issue agents do well on](../guides/write-issues.md): the criteria
  decide what you get.
- [Require your approval](../getting-started/approvals.md): do this
  before a Crew works on a repository that matters.
- [Crews, Agents and Tasks](crews.md): who does each job, and their limits.
- [Build an app by hand](../getting-started/first-app.md): file this same issue
  on your own cluster.
