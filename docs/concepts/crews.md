# Crews, Agents and Tasks

A repository gets better by issues: someone says what should change, and
someone changes it. In thopus a Crew takes the issues of one Unit and turns
each into a merged change. This page follows one issue of the webshop from the
moment it is filed.

## Three words

- An **Agent**, with a capital, is a worker you can name: an agent program such
  as Claude Code, a model, a sandbox image, and limits on its time and its
  tries. thopus comes with a few, `implementer` and `reviewer` among them.
- A **Crew** belongs to one Unit. It says which Agent does which job there.
- A **Task** is one piece of work under way, usually one issue. The Crew makes
  it, and its status shows how far it is.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
  namespace: webshop
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}        # one Agent may do several jobs
  parallel: 2                      # work on two issues at once
  approval:
    - paths: [orders-api/migrations/]
      require: Person              # you approve changes to the database
```

## The jobs

A Crew always has an implementer and a reviewer. The other jobs are off until
you name an Agent for them.

| Job | What it does | Without it |
| --- | --- | --- |
| Triager | Reads a new issue and decides: ready to build, needs a spec, needs a person, or a duplicate | A person decides |
| Spec writer | Writes down the problem, the approach and what done means, for you to approve | A person writes it |
| Implementer | Writes the change and its tests on a branch | Always there |
| Reviewer | Reads the change against the issue, and approves it or asks for changes | Always named; a [rule](#who-approves) can skip it |
| Verifier | Starts the changed program and tries each point of the issue | The reviewer's approval is enough |

Give the reviewer a stronger model than the implementer, or at least another
one. A Crew that a planner made has an implementer and a reviewer only.

## An issue's life

An issue carries a label that says where it is. The labels are the same on
every Git host.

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

A Crew builds only issues labelled `status/ready`. The issue must have a
section *Acceptance criteria* with a checklist, because that is what the
reviewer judges:

```markdown
Customers can get a receipt for an order.

## Acceptance criteria

- [ ] `GET /orders/{id}/receipt` returns the order's lines, total and payment.
- [ ] An order that does not exist gives 404.
- [ ] A test covers both.
```

An issue without that list goes back to a person before an implementer starts.

Without a triager, an issue stays at `status/proposed` until a person labels
it. The issues that a planner files start at `status/ready`.

Issues come from more places than you: the planner, a reviewer that saw
something for later, a failed deploy, an [alert](../alerts.md), or a
[schedule](../getting-started/schedules.md) on the Crew.

The receipt issue is clear, so the triager labels it `status/ready`.

## A Task's rounds

The Crew picks up the receipt issue and makes a Task. The Task then goes
through one or more **rounds**:

```mermaid
flowchart TD
  accTitle: A Task's round. The implementer pushes a branch, CI checks it, the reviewer and then the verifier judge it, and a person approves if a rule asks for one. The operator merges. A failed check or a request for changes starts the next round.
  implement["Implementer writes the change"] --> ci["CI runs the repository's checks"]
  ci -->|"pass"| review["Reviewer judges it"]
  ci -->|"fail"| next["Next round, with what went wrong"]
  review -->|"approve"| verify["Verifier tries it, if there is one"]
  review -->|"changes"| next
  verify -->|"changes"| next
  verify -->|"approve"| person["A person approves, if a rule asks"]
  person -->|"approve"| merge["The operator merges"]
  person -->|"changes"| next
  next -->|"rounds left"| implement
  next -->|"none left"| human["A person is asked"]
```

1. **Implement.** The implementer starts in a new sandbox with a copy of the
   repository, the issue and the repository's guides. It runs the checks itself
   and pushes a branch. The operator opens the pull request.
2. **Check.** The Git host's CI runs the same checks, outside the agent's
   reach.
3. **Review,** by another Agent run in a sandbox of its own, which did not see
   the work being done.
4. **Verify,** if the Crew has a verifier.
5. **Merge.** The operator merges the exact commit that was judged and closes
   the issue. When `main` moved in the meantime, it first brings `main` into
   the branch and waits for the checks again.

An implementer gets three rounds unless its Agent says otherwise (`maxRounds`).
When they are used up, the Task fails and the issue goes to
`status/needs-human`, with the reason in a comment. Label it `status/ready` to
try again. A Crew starts at most three Tasks for one issue.

Some trouble is nobody's mistake, such as a node that shut down or a model
service that is overloaded. The Task then waits or picks up where it stopped,
and loses no round.

## Who approves

**By default no person approves a merge.** A Crew merges what passes the checks
and the reviewer, and the verifier if it has one. You change that with
[`approval` rules](../getting-started/approvals.md). A rule says which changes
it is for, by path, by label or by size, and what they need:

| `require` | The change merges when |
| --- | --- |
| `None` | the checks pass; no agent reviews it |
| `Reviewer` | the checks, the reviewer and any verifier pass; this is the default |
| `Person` | they pass, and then a person approves |

Each changed file takes the first rule that matches it, and the strictest
answer counts for the whole change. Paths start at the root of the repository;
`orders-api` shares one, so its folder comes first. The receipt touches no file
in `orders-api/migrations/`, so it merges without you. A change to the database
would wait. In a Crew with rules, a reviewer can also call a change high-risk,
and then it waits for you as well.

You approve on the pull request, or in the UI or chat once you have set those
up. An approval from one of the factory's own accounts does not count.

Some things have a rule of their own:

- **A spec** waits for a person, unless the Crew says `specApproval: Reviewer`.
- **A Standard change**, a change to a protected file such as a CI workflow,
  gets an issue and a review of its own, and no person's approval. [The
  fence](fence.md#what-an-agent-can-change) has the details.
- **A deploy to production** waits for a person, unless you change that: see
  [Releases](releases.md#where-it-goes).

## Limits

- `parallel` is how many issues a Crew works on at once: 1 unless you set it, 5
  at most. A Crew that a planner made starts with 3.
- `taskBudgetUSD` stops a Task from starting another agent run once its runs
  have cost that much. There is no cap until you set one.
- `paused: true` stops the Crew from taking new issues. Work under way goes on,
  unless you also set `pauseRuns: true`.

## Next

- [The fence](fence.md): what an agent can reach, change and spend.
- [Releases and deploys](releases.md): what happens to merged changes.
- [Your first app](../getting-started/first-app.md): do this yourself.
- [Choose models and providers](../guides/models.md): other agents and models.
- [Agents and Tasks](../design.md#agents-and-tasks) and [Crews and
  releases](../design.md#crews-and-releases) in the design: every rule.
- Every field: [Crew](../../config/crd/bases/factory.thopus.io_crews.yaml),
  [Agent](../../config/crd/bases/factory.thopus.io_agents.yaml) and
  [Task](../../config/crd/bases/factory.thopus.io_tasks.yaml).
