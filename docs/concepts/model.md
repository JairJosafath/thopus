# The model: Projects, Problems and Units

Someone wants a web shop, writes this and applies it:

```yaml {filename="webshop.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: webshop
  namespace: webshop
spec:
  idea: >-
    An online shop for home goods. Customers browse and search the products,
    fill a cart and pay by card. An order counts as placed once the payment
    provider says so.
```

An agent, the **planner**, reads those sentences and proposes the applications
the shop needs, and the first issues for each. thopus checks the plan, makes the
repositories and puts agents to work. What it knows about your software stays in
objects like this one, which you read with `kubectl` or in the UI. This page
explains the three you start with, and the catalog they choose from.

## Three words

- A [**Project**](../../config/crd/bases/factory.thopus.io_projects.yaml) is one
  product or team. It has a Kubernetes namespace to itself, and the namespace's
  name. It keeps things in order; it is [not a
  wall](fence.md#one-install-is-one-trust-domain) between teams.
- A [**Problem**](../../config/crd/bases/factory.thopus.io_problems.yaml) says
  what you want solved.
- A [**Unit**](../../config/crd/bases/factory.thopus.io_units.yaml) is one
  application that helps solve it: something you build, run and release by
  itself, such as a service or a command-line program.

The sample webshop is one Project, `webshop`. Its Problem `webshop-core` has four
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

You choose one of two ways when you create a Problem, and it stays that way.

**From an idea**, as above. The text in `spec.idea` never changes. Later you add
a **prompt**, such as *Show the delivery cost before checkout*, and the planner
plans again. Each time is called a **round**. A round never rewrites a Unit's
code: it adds Units and files issues. It can also propose to split, merge or
move Units, and by default it waits for your yes before it does.

The operator, thopus' own program in the cluster, checks each plan before it
creates anything. A plan may touch only this Problem's Units, may choose only
from the catalog, and only what fits a Unit's type. If it breaks a rule, the
planner gets the reasons and tries again. Each new Unit gets a
[Crew](crews.md), the group of agents that builds it.

**By hand.** You leave `idea` out and write the Units yourself; the Problem only
groups them. A Unit then gets its repository, and no agent works on it until you
also write a Crew. `webshop-core` is one of these.

## A Unit

This is the webshop's order service, a little shortened:

```yaml {filename="orders-api.yaml"}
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
comes with thopus has a Framework for each of them but `mobile-app`.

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

A Unit picks its tools from the Project's **catalog**, a list of ready-made
choices. Most entries point to a **template**, files in a Git repository at a
fixed version.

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

Each entry but a Domain lists the types it supports. How the choices become
files is in [Scaffolding and Standards](scaffolding.md).

## The status says what happened

You write an object's `spec`, what you want. thopus writes its `status`, what
is true. The Units below are demo data, cut. They belong to the made-up shop of
the UI's demo, not to the sample above: its Problem is called `webshop`, and it
has an `order-worker` and no `payments-worker`.

```console
$ kubectl -n webshop get units
NAME           PROBLEM   TYPE          PHASE         AGE
catalog-api    webshop   service       Pending       3h
order-worker   webshop   worker        Scaffolding   3h
orders-api     webshop   service       Ready         3h
storefront     webshop   static-site   Failed        3h
```

`kubectl -n webshop describe unit storefront` says why this one failed. It is a
page in the browser, and somebody chose a Framework that makes services: the
condition `ChoicesValid` is `False`, with the reason `UnsupportedType` and the
message `python-fastapi does not support static-site`. Correct the Unit, and
thopus tries again. [Conditions and reasons](../reference/conditions.md) lists
the others.

The same rules hold for whoever writes an object, you, the UI or a planner. The
API server refuses some mistakes at once, such as a changed `problemRef`. The
operator finds the others after the object exists, as here.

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

- **Deleting an object never removes code.** The repositories stay on the Git
  host.
- Deleting a Problem deletes its Units, and with them their Crews and Tasks.
- Deleting the Project deletes all of these. A few other objects, such as the
  places you deploy to, have no owner, and go when you delete the namespace.
- An object names only others in its own namespace. To use a catalog entry in a
  second Project, you copy it.

## Next steps

- [Build your first app](../getting-started/problems.md): write an idea and see
  what is planned.
- [Scaffolding and Standards](scaffolding.md): how a Unit becomes a repository.
- [How a change gets built](change.md): what the agents do with an issue.
- [The webshop's model](../../config/samples/webshop/story.yaml): all four Units
  in full.
