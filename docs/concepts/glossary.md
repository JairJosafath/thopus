# Glossary

`orders-api` is a **Unit**, the UI calls it a *part*, a **Crew** works on it, and
its first files came from a **Framework** and a **Standard**. This page says what
such words mean: first the 21 kinds of object that thopus adds to your cluster,
then the other words you meet in these pages. *Fields* at a kind goes to its
reference.

## Kinds

### Agent

A worker you can name: an agent program (the harness), a model, an image and
limits. See [Crews](crews.md).
[Fields](../../config/crd/bases/factory.thopus.io_agents.yaml).

### AlertSource

A monitoring tool whose alerts become issues, such as Alertmanager or Sentry.
See [Alerts](../alerts.md).
[Fields](../../config/crd/bases/factory.thopus.io_alertsources.yaml).

### Benchmark

The same goals given to two or more Agent setups, to compare how often they
succeed and what they cost. Its changes are never merged. See
[Compare two Agents](../guides/benchmarks.md#compare-two-agents).
[Fields](../../config/crd/bases/factory.thopus.io_benchmarks.yaml).

### Bundle

A Framework, and if you like a Standard, Compute and Deployment, under one
name.
[Fields](../../config/crd/bases/factory.thopus.io_bundles.yaml).

### Chat

The rooms where a Project reports and takes approvals, in
[Matrix](../guides/matrix.md) or [Slack](../chat-slack.md).
[Fields](../../config/crd/bases/factory.thopus.io_chats.yaml).

### Compute

How much processor and memory a Unit gets, such as `small`.
[Fields](../../config/crd/bases/factory.thopus.io_computes.yaml).

### Connector

How a Unit reaches something else, such as `postgres`: the settings to connect,
and for some a small instance that is deployed with the app.
[Fields](../../config/crd/bases/factory.thopus.io_connectors.yaml).

### Crew

The Agents that work on one Unit, and the rules for their work: who reviews,
how many issues at once, what a person must approve. See [Crews](crews.md).
[Fields](../../config/crd/bases/factory.thopus.io_crews.yaml).

### Deployment

How a Unit is packaged to ship, such as `k8s-manifests`. Not the Kubernetes
object of the same name, which runs pods.
[Fields](../../config/crd/bases/factory.thopus.io_deployments.yaml).

### DeployTarget

A place that releases go to: Argo CD, CloudFormation, GitHub or GitLab. See
[Releases](releases.md#where-it-goes).
[Fields](../../config/crd/bases/factory.thopus.io_deploytargets.yaml).

### Domain

What an agent must know about a subject, as text: the words, the rules and the
facts of a webshop.
[Fields](../../config/crd/bases/factory.thopus.io_domains.yaml).

### Framework

The language and the skeleton a Unit starts with, such as `python-fastapi`.
[Fields](../../config/crd/bases/factory.thopus.io_frameworks.yaml).

### GitProvider

A Git host, and the owner there under whom the repositories are made.
See [GitHub](../github.md) and [GitLab](../guides/gitlab.md).
[Fields](../../config/crd/bases/factory.thopus.io_gitproviders.yaml).

### Problem

What you want solved, and the parent of the Units that solve it. Written by
hand or planned from an idea. See [The model](model.md).
[Fields](../../config/crd/bases/factory.thopus.io_problems.yaml).

### Project

One product or team, with a namespace to itself.
[Fields](../../config/crd/bases/factory.thopus.io_projects.yaml).

### Scorer

Criteria in plain words that a judge, itself an Agent, holds finished Tasks
against. It advises, and stops nothing. See
[Judge finished work](../guides/benchmarks.md#judge-finished-work).
[Fields](../../config/crd/bases/factory.thopus.io_scorers.yaml).

### Session

A person or an agent at work in a Unit's repository through its development
container, shown while they are there.
[Fields](../../config/crd/bases/factory.thopus.io_sessions.yaml).

### Standard

How code is written and checked: linter settings, checks, and guides for
agents. The one layer whose files keep following updates. See
[Scaffolding](scaffolding.md#standards-keep-following).
[Fields](../../config/crd/bases/factory.thopus.io_standards.yaml).

### Task

One piece of work under way, usually one issue, from the first run until it is
merged or has failed. See [How a change gets built](change.md).
[Fields](../../config/crd/bases/factory.thopus.io_tasks.yaml).

### TestEnvironment

Tools or a place that a run borrows to test in, such as a browser, an AWS
account or a set of phones. See
[Test environments](../guides/test-environments.md).
[Fields](../../config/crd/bases/factory.thopus.io_testenvironments.yaml).

### Unit

One application: something you build, run and release by itself, such as
`orders-api`. See [A Unit](model.md#a-unit).
[Fields](../../config/crd/bases/factory.thopus.io_units.yaml).

## Words

### Acceptance criteria

The checklist in an issue that says when it is done. A Crew does not build an
issue without one.

### Admission policy

A rule that the Kubernetes API server checks when somebody creates or changes an
object. Some rules of thopus are such policies; others are in the kinds
themselves, written in CEL, a small language for such checks.

### Adopt

Let thopus work on a repository that already exists, without scaffolding it.
See [Adopt a repository](../adopt.md).

### App

The UI's word for a Problem and what it makes.

### Approval rule

A Crew's rule that says which changes need a person, a reviewer or neither.
See [Who approves](../getting-started/approvals.md).

### Autopilot

How much a planned Problem decides alone when an issue fails: `Ask`, `On` or
`Off`.

### `c4`, `c4admin`

`c4` is the project's earlier name, and still part of some names in a cluster.
`c4admin` is the operator's own account on the Gitea that thopus installs: it
posts the reviews and merges.

### Catalog

The choices a Unit picks from: Frameworks, Standards, Computes, Deployments,
Connectors, Domains and Bundles.

### Checkpoint

What an agent run saves of its work, on a small volume of its own, so that it
can go on after its pod was stopped.

### Condition

A line in an object's status, a Kubernetes habit: a name, `True` or `False`,
and a reason. For example `Scaffolded` is `False`, reason `UnpinnedRef`.

### Digest

A fingerprint of a container image's content. An image named by its digest is
always the same one; a tag can move.

### Factory

thopus itself, as installed: the operator and what it runs.

### Fence

Everything that limits what an agent can reach, change and spend. See [The
fence](fence.md).

### Git host

The server that holds the repositories, issues, pull requests and checks:
Gitea, GitHub or GitLab. A GitProvider tells thopus how to reach it.

### Harness

The program that drives the model, such as Claude Code or Codex.

### Idea

The few sentences that a planned Problem starts from.

### Implementer

The Agent that writes the change.

### Layer

The files that one template adds to a repository. Each file belongs to one
layer.

### Lease

One run's use of a [test environment](#testenvironment), for a limited time.

### Milestone

A group of issues on the Git host. One whose title is a version, such as
`v0.2.0`, is a [release](releases.md#a-release-is-a-milestone).

### Model proxy

The server that adds the model key to agents' requests, so that the key stays
out of the sandbox.

### Operator

The program in your cluster that acts on the objects: it makes repositories,
starts agents, merges and releases. Confusingly, `operator` is also a type of
Unit, for those who build such a program.

### Part

The UI's word for a Unit.

### Place

The repository, and the folder in it, where a Unit lives: its `spec.place`.

### Planner

The Agent that turns a Problem's idea into Units and first issues.

### Prompt

A wish you add to a planned Problem later. The planner then plans again.

### Protected path

A file or folder that an agent cannot change along with its other work, and
some of them not at all. See [The fence](fence.md#what-an-agent-can-change).

### Release

A version of a Unit: a milestone while it is planned, a tag once it is made.

### Reviewer

The Agent that judges a change before it merges. It is not the run that wrote
it.

### Round

For a Task, one try: write, check, review. For a Problem, one time the planner
plans.

### Run

One agent at work once, in one sandbox: writing a change, or reviewing it.

### Sandbox

The pod that one agent run gets for itself.

### Sandbox runtime

The program that runs a sandbox's container. gVisor and Kata Containers put more
between the agent and the node than the usual one. See [The fence](fence.md).

### Scaffold

Write a Unit's first files. This happens once.

### Seed

The job of the install that fills the built-in Gitea with what thopus needs
there, such as the templates.

### Spec

A short design for an issue that is too big or too vague to build at once,
approved before the work starts. Kubernetes also uses the word: an object's
`spec` is what you ask for, its `status` what thopus reports.

### Spec writer

The Agent that writes a spec.

### Standard change

A change by an agent to a protected file, as an issue and a pull request of its
own. Not a new version of the Standard.

### Stand-in

An Agent that follows a script in place of a model, so you can see the loop
without a key.

### Template

A folder of files with gaps for names, in a Git repository at a fixed version.

### Tier

Whether a DeployTarget is for `development` or `production`.

### Triage

Decide what to do with a new issue: build it, write a spec first, ask a person,
or close it as a duplicate. The triager is the Agent that does this.

### Type

The shape of a Unit, such as `service` or `cli`.

### Verifier

The Agent that starts the changed program and tries each point of the issue.
