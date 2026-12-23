# Glossary

Every kind of object that thopus adds to your cluster, and the words of ours
that you meet in these pages. The examples are from the webshop.

## Kinds

### Agent

A worker you can name: an agent program (the harness), a model, an image and
limits. See [Crews](crews.md).

### AlertSource

A monitoring tool whose alerts become issues, such as Alertmanager or Sentry.

### Benchmark

The same goals given to two or more Agent setups, to compare how often they
succeed and what they cost. Its changes are never merged.

### Bundle

A Framework, and if you like a Standard, Compute and Deployment, under one
name.

### Chat

The rooms where a Project reports and takes approvals, in Matrix or Slack.

### Compute

How much processor and memory a Unit gets, such as `small`.

### Connector

How a Unit reaches something else, such as `postgres`: the settings to connect,
and for some a small instance that is deployed with the app.

### Crew

The Agents that work on one Unit, and the rules for their work: who reviews,
how many issues at once, what a person must approve. See [Crews](crews.md).

### Deployment

How a Unit is packaged to ship, such as `k8s-manifests`. Not the Kubernetes
object of the same name, which runs pods.

### DeployTarget

A place that releases go to: Argo CD, CloudFormation, GitHub or GitLab. See
[Releases](releases.md#where-it-goes).

### Domain

What an agent must know about a subject, as text: the words, the rules and the
facts of a webshop.

### Framework

The language and the skeleton a Unit starts with, such as `python-fastapi`.

### GitProvider

A Git host, and the owner there under whom the repositories are made.

### Problem

What you want solved, and the parent of the Units that solve it. Written by
hand or planned from an idea. See [The model](model.md).

### Project

One product or team, with a namespace to itself.

### Scorer

Criteria in plain words that a judge, itself an Agent, holds finished Tasks
against. It advises, and stops nothing.

### Session

A person or an agent at work in a Unit's repository through its development
container, shown while they are there.

### Standard

How code is written and checked: linter settings, checks, and guides for
agents. The one layer whose files keep following updates. See
[Scaffolding](scaffolding.md#standards-keep-following).

### Task

One piece of work under way, usually one issue, from the first run until it is
merged or has failed.

### TestEnvironment

Tools or a place that a run borrows to test in, such as a browser, an AWS
account or a set of phones.

### Unit

One application: something you build, run and release by itself, such as
`orders-api`.

## Words

### Acceptance criteria

The checklist in an issue that says when it is done. A Crew does not build an
issue without one.

### Adopt

Let thopus work on a repository that already exists, without scaffolding it.

### Approval rule

A Crew's rule that says which changes need a person, a reviewer or neither.

### Catalog

The choices a Unit picks from: Frameworks, Standards, Computes, Deployments,
Connectors, Domains and Bundles.

### Condition

A line in an object's status, a Kubernetes habit: a name, `True` or `False`,
and a reason. For example `Scaffolded` is `False`, reason `UnpinnedRef`.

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

### Model proxy

The server that adds the model key to agents' requests, so that the key stays
out of the sandbox.

### Operator

The program in your cluster that acts on the objects: it makes repositories,
starts agents, merges and releases. Confusingly, `operator` is also a type of
Unit, for those who build such a program.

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

### Scaffold

Write a Unit's first files. This happens once.

### Spec

A short design for an issue that is too big or too vague to build at once,
approved before the work starts. Kubernetes also uses the word: an object's
`spec` is what you ask for, its `status` what thopus reports.

### Spec writer

The Agent that writes a spec.

### Standard change

A change by an agent to a protected file, as an issue and a pull request of its
own. Not a new version of the Standard.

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
