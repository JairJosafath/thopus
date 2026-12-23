# What is thopus

thopus is a software factory that runs on your own Kubernetes cluster. You say
what your software must do. thopus makes the repositories, and AI agents build
the software in them, one issue at a time. You choose which decisions wait for
a person.

A **software factory** is the path from a wish to running software, as a system
that does the routine steps itself: sort the wish, write the change, test it,
review it, merge it, release it, and turn what breaks into the next wish.

## An example

These pages follow one example, the webshop: an online shop with a page in the
browser, a service for the catalog, a service for the orders and a program that
confirms payments.

1. **You describe it.** You write down that the shop exists and that it has
   four parts. Or you write the idea in a few sentences, and an agent proposes
   the parts.
2. **thopus makes the repositories.** Each part gets code that starts, tests,
   checks that run on every change, and instructions for the agents.
3. **Someone files an issue:** *Customers can get a receipt for an order*, with
   a list of what must be true when it is done.
4. **Agents work it.** One writes the change on a branch. The repository's
   checks run. Another agent reviews the change, and sends it back when
   something is wrong.
5. **thopus merges it,** once the checks and the reviewer pass. If you asked to
   approve such changes yourself, it waits for you.
6. **It ships.** An app planned from an idea is released once a day by default; for
   a Crew that you write yourself, you turn releases on. The change goes out with the next
   release, to the places you named. A deploy that fails there becomes a new
   issue.

```mermaid
flowchart TD
  accTitle: The loop. You describe the software, thopus makes the repositories, issues become changes, changes become releases, and what breaks becomes a new issue.
  describe["You describe the software"] --> make["thopus makes the repositories, once"]
  make --> issue["Someone files an issue"]
  issue --> change["An agent writes the change"]
  change --> check["Checks run, an agent reviews"]
  check -->|"not good yet"| change
  check -->|"good, and you agree if you asked to"| merge["thopus merges it"]
  merge --> ship["Release and deploy"]
  ship -->|"something broke"| issue
```

## What it is made of

- **The model.** Your software, written down as objects in the cluster, the way
  Kubernetes keeps everything else. A part of the software is called a *Unit*,
  and what the Units are for is a *Problem*. [The model](model.md) explains
  both.
- **The operator.** The program that reads the model and acts: it makes the
  repositories, starts the agents, merges and releases.
- **Agents.** Claude Code by default. Each run works in a sandbox, a pod of its
  own that has no access to the cluster's API. A group of agents that works on
  one Unit is a [Crew](crews.md).
- **A Git host.** It holds the repositories, the issues, the pull requests and
  the checks. It is the Gitea that thopus installs, or one of yours: Gitea,
  [GitHub](../github.md) or [GitLab](../guides/gitlab.md) ([how far it
  is](#how-far-it-is) says what is proven).
- **[The UI](../guides/ui.md).** A web page that shows the model, the work and
  what waits for you. In it you can describe an app, ask for a change and pause
  the work. Every other change is off until you [turn its actions
  on](../guides/ui.md#turn-on-more-actions).

`kubectl`, a GitOps tool, the UI and a planner agent all write the same
objects. None of them has rules of its own, so it makes no difference which one
you use.

## What an agent may do

The agents are not trusted to behave. The cluster and the Git host limit what a
sandbox can reach and which branches it can write, and only the operator
merges. These limits are called [the fence](fence.md). That page also says
where they end, which you should read before you give agents a repository that
matters.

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
  the model. There is no thopus account.
- **Not a coding assistant.** It does not sit in your editor. You give it
  issues. You can also work in its repositories yourself, by pull request; only
  the operator merges.
- **Not without Kubernetes.** To try it, one command starts a small cluster on
  your own machine: the [quickstart](../getting-started/quickstart.md).
- **Not a place to run your apps, nor a monitor for them.** It hands a release
  to the tool that owns the place, such as Argo CD or CloudFormation. It
  watches how that deploy went, and it listens to [the alerts your own tools
  send](../alerts.md).
- **Not for a cluster that runs production,** and not safe to share with
  strangers. One installation is for people who trust each other: [one install
  is one trust domain](fence.md#one-install-is-one-trust-domain).
- **Not a guarantee that the code is right.** What an agent writes merges, by
  default, after the repository's checks and another agent's review. How much
  that is worth depends on the tests and on how clearly the issue says what
  done means.

## How far it is

thopus has not reached version 1.0. The whole loop runs on Gitea, and each
minor release is tested by running it on a cluster, with a stand-in for the AI
model. Its support for GitHub, GitLab, Slack, Linear, Jira and OpenAI's Codex
is built, and tested against stand-ins for those services. Nobody has recorded
a full run against the real ones yet.

## Next

- [Quickstart](../getting-started/quickstart.md): see it run on your machine,
  with no token. Or [let your own AI agent set it
  up](../getting-started/ai-agent.md).
- [The model](model.md): the words for your software, and who owns what.
- [How thopus compares](../comparison.md) with a hosted factory.
- [Glossary](glossary.md): every word of ours in a sentence or two.
- [Questions people ask](../help/faq.md).
