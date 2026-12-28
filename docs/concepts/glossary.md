# Glossary

The glossary says what each word of thopus means.

## Kinds

### Agent

A program, model, image and limits that does one job in a [crew](crews.md).

### AlertSource

A monitoring tool whose [alerts](../guides/alerts.md) become issues.

### Benchmark

The same goals given to several Agents, [to compare](../guides/benchmarks.md#compare-two-agents); nothing is merged.

### Bundle

A [set of templates](../../config/crd/bases/factory.thopus.io_bundles.yaml) under one name.

### Chat

Rooms in [Matrix or Slack](../guides/matrix.md) for reports and approvals.

### Compute

How much processor and memory [a Unit gets](../../config/crd/bases/factory.thopus.io_computes.yaml).

### Connector

How a Unit [reaches something else](../../config/crd/bases/factory.thopus.io_connectors.yaml), such as PostgreSQL.

### Crew

The Agents that work on one Unit, and [their rules](crews.md).

### Deployment

How a Unit [is packaged to ship](../../config/crd/bases/factory.thopus.io_deployments.yaml), not Kubernetes' Deployment.

### DeployTarget

A place [releases go to](releases.md#where-it-goes).

### Domain

Text that tells agents [about a subject](../../config/crd/bases/factory.thopus.io_domains.yaml), such as webshops.

### Framework

The language and [skeleton](../../config/crd/bases/factory.thopus.io_frameworks.yaml) a Unit starts with.

### GitProvider

A [Git host](../guides/github.md), and the owner of the repositories there.

### Problem

What you want solved, the [parent of its Units](model.md).

### Project

One product or team, in a [namespace](../../config/crd/bases/factory.thopus.io_projects.yaml) of its own.

### Scorer

Criteria that a [judge](../guides/benchmarks.md#judge-finished-work) holds finished Tasks against.

### Session

A person or agent [at work](../../config/crd/bases/factory.thopus.io_sessions.yaml) in a devcontainer.

### Standard

How code is written and checked, and the [one layer updated later](scaffolding.md#standards-keep-following).

### Task

One piece of work, [from first run to merge](change.md) or failure.

### TestEnvironment

Tools or a place a run [borrows to test in](../guides/test-environments.md).

### Unit

One part of an app, which you [build, run and release](model.md) by itself.

## Words

| Word | What it is |
| --- | --- |
| Acceptance criteria | The checklist that says when an issue is done |
| Admission policy | A rule the API server checks on every change |
| Adopt | Work on an [existing repository](../guides/adopt.md) |
| App | The UI's word for a Problem |
| Approval rule | Which changes need a person |
| Attempt | One Task for an issue. An issue gets at most three |
| Autopilot | What a planned app decides alone when an issue fails: `Ask`, `On`, `Off` |
| `c4`, `c4admin` | The old name; `c4admin` is thopus' Gitea account |
| Catalog | The templates a Unit picks from |
| Choice | A rule that says how the app is built, such as [where a part runs](idea-to-plan.md#kubernetes-or-aws) |
| Checkpoint | A run's saved work, to go on after a stop |
| Condition | A status line: name, `True` or `False`, reason |
| Digest | An image's fingerprint; unlike a tag, it can't move |
| Explorer | The [picture in 3D](../guides/explorer.md) of the ontology |
| Fact | Something about the world, [with its source](idea-to-plan.md#facts-come-with-a-source) |
| Factory | thopus as installed |
| Fence | What [limits an agent](fence.md) |
| Gap | What the ontology doesn't say yet; it stops nothing |
| Git host | Gitea, GitHub or GitLab |
| Harness | The program that drives the model, such as Claude Code |
| Idea | The sentences a planned app starts from |
| Implementer | The Agent that writes the change |
| Layer | The files one template adds |
| Lease | A run's time with a test environment |
| Lesson | A note on what went wrong, added by the planner |
| Milestone | A group of issues; named `v0.2.0`, it is a release |
| Model proxy | Adds the model key outside the sandbox |
| Note | A file of the ontology in free words |
| Ontology | What thopus [knows about your app](how-thopus-understands.md): why, who, what happens, what exists, what we build |
| Operator | The program that acts on the objects; also a Unit type |
| Part | The UI's word for a Unit |
| Pass | One of at most three [looks at a new plan](idea-to-plan.md), within a round |
| Place | A Unit's repository and folder |
| Planner | The Agent that turns an idea into parts and issues |
| Preference | A taste of yours; a guessed one waits for your yes |
| Prompt | A wish you add to a planned app later |
| Protected path | A file an agent can't change with other work |
| Release | A version of a Unit |
| Question | What the planner assumed, for you to confirm or correct |
| Reviewer | The Agent that judges a change in a run of its own |
| Round | One pass of write, check and review in a Task, or one planning of an app |
| Rule | What always holds in your app, with a right and a wrong example |
| Run | One agent at work, once |
| Sandbox | The pod of one run; gVisor or Kata can harden it |
| Scaffold | Write a Unit's first files, once |
| Seed | The job that fills the built-in Gitea |
| Slice | The files of the ontology that an agent on one part gets |
| Spec | A design approved before a big issue; an object's `spec` is what you ask |
| Spec writer | The Agent that writes a spec |
| Stand-in | A script in place of a model |
| Template | A folder of files at a fixed version |
| Tier | `development` or `production` of a DeployTarget |
| Triage | Sorting new issues, done by the triager |
| Type | A Unit's shape, such as `service` or `cli` |
| Verifier | The Agent that tries the changed program |

## Easily mixed up

| This | That |
| --- | --- |
| A **Standard change**: an agent edits a protected file | A **Standard update**: a new version of the Standard |
| A **Task's round**: write, check, review | An **app's round**: the planner plans |
| A **Domain**: what any shop should know | The **ontology**: what is true of your shop |
