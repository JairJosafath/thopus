# Your first month on your own code

`invoices` is a service on GitHub with a CI of its own. At the end of the month agents
take its small issues. Documentation merges once CI passes, ordinary changes merge after
an agent's review, and what is costly to get wrong still waits for you.

| Question | Answer |
| --- | --- |
| What starts it? | Issues that you label `status/ready`, and later a schedule |
| Who works? | An implementer and a reviewer, one issue at a time |
| Which settings? | `adopt` on the Unit; `approval`, `parallel`, `taskBudgetUSD` and `schedules` on the Crew |
| What waits for you? | The pull request of each issue at first, then only the risky ones |

One kind of change never waits: an agent's [separate change to protected
files](../concepts/fence.md#what-an-agent-can-change), such as the CI workflow. Another agent
reviews it.

> **Status:** adopting a repository, GitHub and approval rules are each tested against fakes.
> Nobody has recorded a month like this one. [What the levels mean](../reference/status.md)

## What you need

- thopus, installed, with a project (`webshop` here) and
  [a model credential](../install/credentials.md).
- Your organization [connected as the GitProvider `github`](../github.md), with the agents'
  GitHub App installed on this repository.
- A GitHub account to approve with. Use another one than the account whose token the
  operator uses.
- A repository that you can afford to repair by hand, whose default branch is `main` and whose
  CI checks each pull request and each push to `main`.
- Ten issues, small ones and one large one, that
  [say when they are done](write-issues.md).

## Set it up

1. Commit a `.thopus.yaml` to `main`. It says that this project may work there, and
   [`thopus-session adopt`](../adopt.md#1-ask-what-thopus-sees) writes it for you:

   ```yaml
   project: webshop
   problem: invoices
   unit: invoices
   type: service
   scaffoldedFrom: []
   ```

2. Save this file, and correct `checkCommand` and `checkContexts`: what an agent runs, and
   the CI jobs that a change must pass.

   ```yaml {filename="invoices.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Problem
   metadata:
     name: invoices
     namespace: webshop
   spec:
     displayName: Invoices
     description: Makes and sends invoices.
   ---
   apiVersion: factory.thopus.io/v1beta1
   kind: Unit
   metadata:
     name: invoices                 # the repository's name
     namespace: webshop
   spec:
     problemRef: {name: invoices}
     displayName: Invoices
     type: service
     gitProviderRef: {name: github}
     adopt: true                    # nothing is scaffolded or rewritten
     checkCommand: cargo test
     checkContexts: ["test*"]       # GitHub names a check after its job
   ---
   apiVersion: factory.thopus.io/v1beta1
   kind: Crew
   metadata:
     name: invoices
     namespace: webshop
   spec:
     unitRef: {name: invoices}
     implementer: {name: implementer}
     reviewer: {name: reviewer}
     parallel: 1
     taskBudgetUSD: 10              # an example: no further run past this cost
     approval:
       - require: Person            # changes wait for you
   ```

3. Apply it:

   ```bash
   kubectl apply -f invoices.yaml
   ```

## Try it safely

- **From now on `main` has a rule.** Only the operator or an administrator merges, through
  pull requests that pass your checks. Tell the people who push to `main` first.
- **To stop new work,** set `paused: true` on the Crew. With `pauseRuns: true` too, the
  agents at work stop and save what they have.
- **Without `taskBudgetUSD` there is no limit on the cost.** Set
  [a limit at your model provider](../operate/cost.md#the-switches) too, if it has one.

## The month

The weeks are a suggestion. Go on when you are content.

1. **Day 1: the repository is protected.** `kubectl -n webshop get unit,crew` shows the
   Unit `Ready`. [Its condition `Protected`](../adopt.md#3-apply-the-model) says, as in this
   example output:

   ```text
   main requires the checks matching test*, which its head reports (test)
   ```

2. **Day 1: the first pull request is a guide.** The Crew files an issue of its own, *Write
   AGENTS.md for this repository, and say what you found*. Its Task stops at
   `AwaitingApproval`, and the UI lists it under *Decisions*. Every later agent
   reads that file, so correct it before you approve it on GitHub.
3. **Week 1: ten issues.** Label them `status/ready`. Each gives a Task, such as
   `invoices-12`, and a pull request that waits for you. Then
   [compare their cost and rounds](../operate/cost.md#2-try-it-with-ten-issues).
4. **Week 2: correct the cause.** What you ask for twice goes
   [into `AGENTS.md`](better-results.md#tell-the-agents-how-you-work). When a change missed
   the point, look at the issue first.
5. **Week 3: documentation merges alone.** The first rule that matches a file counts, so put
   two rules before the one that you have, and apply the file:

   ```yaml
   approval:
     - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
               "docs/agents/", ".claude/", ".mcp.json"]
       require: Person              # what agents are told stays yours
     - paths: ["docs/", "*.md"]
       require: None                # CI alone
     - require: Person
   ```

   Without the first rule, `*.md` would include those files, in any folder.
6. **Week 4: you see only the risky changes.** Replace the list, with the paths that matter in
   your repository, and add a schedule:

   ```yaml
   approval:
     - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
               "docs/agents/", ".claude/", ".mcp.json"]
       require: Person
     - paths: ["Cargo.toml", "Cargo.lock", "migrations/"]
       require: Person
     - labels: ["risk/high"]        # you put it on an issue
       require: Person
     - changedLinesOver: 400
       require: Person
     - paths: ["docs/", "*.md"]
       require: None
   schedules:
     - name: dependencies
       cron: "0 6 * * 1"            # Mondays at 06:00, in UTC
       goal: Update the dependencies that have a new minor or patch version.
   ```

   Everything else now merges after CI and the reviewer. The schedule's pull requests still
   wait for you, because they change `Cargo.lock`.

## Go back

To hold changes as in the first week, make `- require: Person` the only rule. To stop,
[delete the Crew and take the rule off `main`](../adopt.md#undo-it).

## When it doesn't work

- **No agent starts.** `Protected` names the checks that `main` does report. Put one of
  those into `checkContexts`.
- **The Unit is `Failed`.** [Each reason](../adopt.md#when-it-doesnt-work) has its repair.

## Next steps

- [Adopt a repository](../adopt.md), for each step in full and for the built-in Gitea.
- [Get better results](better-results.md), when a change needs many rounds.
- [From an alert to a fix](recipe-alert-to-fix.md), when alerts should become issues too.
