# The model: Projects, Problems and Units

The model is your software, written down as Kubernetes objects. thopus reads it
and makes the world match: it creates the repositories the model names, and
reports on each object how that went. This page explains the three objects you
start with, and the catalog they choose from.

## Three words

- A **Project** is one product or team. It has a Kubernetes namespace to
  itself, and it is named after that namespace. It keeps things in order; it is
  [not a wall](fence.md#one-install-is-one-trust-domain) between teams.
- A **Problem** says what you want solved.
- A **Unit** is one application that helps solve it: something you build, run
  and release by itself, such as a service or a command-line program.

The webshop is one Project, `webshop`. Its Problem `webshop-core` has four
Units:

```mermaid
flowchart TD
  accTitle: Project webshop holds Problem webshop-core and its four Units. The storefront has a repository of its own, the other three share one.
  subgraph project["Project webshop"]
    problem["Problem webshop-core"]
    problem --> storefront["Unit storefront"]
    problem --> three["Units catalog-api, orders-api and payments-worker"]
  end
  storefront --> r1[("Repository storefront")]
  three --> r2[("Repository webshop-core, a folder for each")]
```

## A Problem: written by hand, or planned

You can write a Problem in two ways. You choose when you create it, and it
stays that way.

**By hand.** You write the Problem and its Units yourself. The Problem only
groups them. A Unit then gets its repository, and no agent works on it until
you also write a Crew, the group of agents that builds it. `webshop-core` is
one of these.

**From an idea.** You write a few plain sentences in `spec.idea`. An agent, the
**planner**, reads them and proposes the Units, and the first issues for each.
The operator checks the plan before it creates anything, and gives each new
Unit a [Crew](crews.md) to build it. Later you add a **prompt**, such as *Show
the delivery cost before checkout*, and the planner plans again. Each time is
called a **round**.

A round never rewrites a Unit's code. It adds Units and files issues. It can
also propose to split, merge or move Units, and by default it waits for your
yes before it does.

## A Unit

This is the webshop's order service, a little shortened:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: orders-api
  namespace: webshop
spec:
  problemRef: {name: webshop-core}      # what it helps solve
  description: Takes and tracks orders, and starts their payments.
  type: service                         # the shape of the application
  gitProviderRef: {name: gitea}         # where its repository goes
  place:                                # which repository, and which folder
    repository: webshop-core
    path: orders-api
  frameworkRef: {name: python-fastapi}  # four choices from the catalog
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  connectorRefs: [postgres]             # what it connects to
  uses:                                 # the Units it works with
    - unit: catalog-api
```

**Its type** is one of nine shapes: `static-site`, `service`, `job`, `worker`,
`mobile-app`, `cli`, `extension`, `operator` or `function`. The catalog that
comes with thopus has no template for a `mobile-app` yet.

**Its place** is a repository and a folder in it. Without a `place`, a Unit
gets a repository of its own, named after it. Units of one Problem can share a
repository, each in its own folder, when they have the same Git provider,
Standard and Deployment. All but the storefront do so here. The planner puts
Units together this way unless you ask for a repository each
(`layout: multirepo`).

**What it uses** tells the agents which other Units matter to this one. An
agent on `orders-api` can read the code of `catalog-api`, and is not to change
it. How hard that limit is depends on whether they share a repository: see [the
fence](fence.md#what-an-agent-can-change).

## The catalog

A Unit does not describe its tools. It picks them from the Project's
**catalog**, a list of ready-made choices. Most entries point to a
**template**, files in a Git repository at a fixed version.

| Entry | The question it answers | For `orders-api` |
| --- | --- | --- |
| Framework | What language and skeleton does it start with? | `python-fastapi` |
| Standard | How is code written and checked here? | `python-standard` |
| Compute | How much processor and memory does it get? | `small` |
| Deployment (not the Kubernetes object of that name) | How is it packaged to ship? | `k8s-manifests` |
| Connector | How does it reach something, such as a database? | `postgres` |
| Domain | What must an agent know about the subject? | `webshop`, which its Problem names |

A **Bundle** names a Framework and, if you like, a Standard, a Compute and a
Deployment together, so that a team can say `python-service` in place of all
four. It has no template.

Each entry but a Domain lists the types it supports. A Unit that picks an entry
which does not support its type fails, and says so. How the choices become
files is in [Scaffolding and Standards](scaffolding.md).

## Who owns what

When an object goes, Kubernetes deletes what it owns. A Task is one piece of
work by agents, and a Session is someone at work in a Unit's repository.

```mermaid
flowchart TD
  accTitle: Ownership. A Project owns its Problems, its catalog entries, its GitProviders and its Agents. A Problem owns its Units. A Unit owns its Crew, Tasks and Sessions.
  project["Project"] --> problem["Problems"]
  project --> rest["Catalog entries, GitProviders and Agents"]
  problem --> unit["Units"]
  unit --> work["Crew, Tasks and Sessions"]
```

- Deleting a Problem deletes its Units, and with them their Crews and Tasks.
- Deleting the Project deletes all of these. A few other objects, such as the
  places you deploy to, have no owner, and go when you delete the namespace.
- **Deleting an object never removes code.** The repositories stay on the Git
  host.
- Nothing refers to an object in another namespace. To use a catalog entry in a
  second Project, you copy it.

## The objects are the truth

Whoever writes an object, the same rules hold, because the rules sit with the
objects and not with the tool that writes them. The API server refuses some
mistakes at once, such as a changed `problemRef`. The operator finds the others
after the object exists, such as a Framework that does not fit the type.

It reports what it found in the object's `status`. A Unit goes from `Pending`
through `Scaffolding` to `Ready`, or to `Failed` with the reason. So the first
question to ask when something does not happen is always the same:

```bash
kubectl -n webshop describe unit orders-api
```

## Next

- [Your first Problem](../getting-started/problems.md): try it.
- [Scaffolding and Standards](scaffolding.md): from a Unit to a repository.
- [Crews, Agents and Tasks](crews.md): from an issue to a merge.
- The [webshop's model](../../config/samples/webshop/story.yaml) in full, and
  [the part of the design](../design.md#the-model) that specifies it.
- Every field: [Project](../../config/crd/bases/factory.thopus.io_projects.yaml),
  [Problem](../../config/crd/bases/factory.thopus.io_problems.yaml) and
  [Unit](../../config/crd/bases/factory.thopus.io_units.yaml).
