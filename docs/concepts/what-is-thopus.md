# What is thopus

You file an issue, *Total an order*: `orders-cli total` must read an order from
standard input and print its total with two decimals. The issue lists five things
that are true when it is done. The first is that `printf "2 4.50\n1 10\n" |
orders-cli total` prints `19.00`.

thopus gives the issue to an AI agent. The agent writes 232 lines in 5 files on a
branch of its own and opens a pull request. CI runs the repository's checks. A
second agent, on another model, judges each of the five points and approves. Then
thopus merges, about four minutes after the issue was labelled ready. The reviewer
also had smaller remarks, such as amounts that are not exact to the cent. thopus
filed three of them as issues, which wait until you take them up.

![The merged pull request on Gitea](../images/real-pull-request.webp "The first agent says how it met each of the five points, most of them with the name of a test. c4admin is the account that thopus merges with. A real run, thopus 0.3.0.")

That is a real run, on thopus 0.3.0. It is the only one with real models that we
have published, so the version is older than the one you install. [How a change
gets built](change.md) follows it step by step.

**thopus is a software factory that runs on your own Kubernetes cluster:** you
say what your software must do, it makes the repositories, and AI agents build
the software in them, one issue at a time. You choose which decisions wait for a
person.

## From an idea to a release

The pages of these docs share one example, a webshop: a page in the browser,
services for the catalog and the orders, and tools such as `orders-cli`.

1. **You describe it,** as an idea in a few sentences or part by part. An idea
   goes to an agent that plans the parts.
2. **thopus makes the repositories.** Each part starts from templates: code that
   runs, tests, checks that run on every change, and instructions for the
   agents. By default the parts share a repository, each in its own folder.
3. **Issues become merged changes,** as above. A person writes them, or the
   planner does, or thopus files one when an alert fires.
4. **Changes ship.** An app planned from an idea is released once a day by
   default. For a part you describe yourself, you [turn releases
   on](releases.md). A deploy that fails becomes a new issue.

## What it is made of

| Part | What it is |
| --- | --- |
| [The model](model.md) | Your software, written down as objects in the cluster. An app or service is a **Unit**, and what the Units are for is a **Problem** |
| The operator | thopus's own program. It reads the model, makes the repositories, starts the agents, merges and releases |
| [A Crew](crews.md) | The agents that work on one Unit: at least one that writes and one that reviews. They run Claude Code by default |
| [The fence](fence.md) | The limits around each agent. It runs in a pod of its own, writes to one repository and can't merge |
| [A Git host](../guides/git-hosts.md) | Where the repositories, issues, pull requests and checks are: the Gitea that thopus installs, or yours |
| [The UI](../guides/ui.md) | A web page that shows the work and what waits for you |

`kubectl`, a GitOps tool, the UI and the planner all write the same objects. None
of them has rules of its own, so use whichever you like. As installed, the UI can
create an app, ask for a change and pause the work, until you [turn its other
actions on](../guides/ui.md#turn-on-more-actions).

## What stays with you

- **Saying what done means.** Agents build what the issue says, and the
  reviewer judges by it: [write one agents do well
  on](../guides/write-issues.md).
- **Deciding what needs a person.** By default no person approves a merge: the
  checks and the reviewer decide. [Approval
  rules](../getting-started/approvals.md) change that, for all changes or for
  some paths.
- **Limiting the money.** The model costs you per use, and no limit is set until
  you give a Crew a [`taskBudgetUSD`](crews.md#what-stops-a-crew).

## Who it is for

thopus fits when:

- you run a Kubernetes cluster ([what it needs](../install/requirements.md)),
  or someone on your team does;
- you want the repositories, the agents' sandboxes and the model keys on
  machines you control. The model provider still sees the code that agents work
  on;
- you start new software and want every repository to begin with the same
  checks and keep them, or you want agents on [a repository you already
  have](../adopt.md).

## What it is not

- **Not a hosted service.** You install it, run it and pay for the cluster and
  the model. There is no thopus account. [How it compares](../comparison.md)
  has the hosted alternatives.
- **Not a coding assistant.** It does not sit in your editor. You give it
  issues. You can also work in its repositories yourself, by pull request; only
  the operator merges.
- **Not a place to run your apps, nor a monitor for them.** It hands a release
  to the tool that owns the place, such as Argo CD or CloudFormation. It
  watches how that deploy went, and it listens to [the alerts your own tools
  send](../alerts.md).
- **Not for a cluster that runs production,** and not safe to share with
  strangers. One installation is for people who trust each other: [one install
  is one trust domain](fence.md#one-install-is-one-trust-domain).
- **Not a guarantee that the code is right.** What an agent writes merges after
  the repository's checks and another agent's review. How much that is worth
  depends on the tests and on the issue.
- **Not finished.** thopus has not reached version 1.0, and some of its
  connections, GitHub among them, are tested only against stand-ins for the real
  service. [Feature status](../reference/status.md) says what is proven, and how.

## Next steps

- [Quickstart](../getting-started/quickstart.md): watch the loop run on your own
  machine, with no account and no key.
- [How a change gets built](change.md): the real run above, from the issue to the
  merge.
- [Risks of agents that merge code](risks.md): read this before you give agents a
  repository that matters.
