# The webshop: a larger example

The webshop is the example that thopus is tried out on: a shop where customers
browse, order, pay through a payment provider and order again. It shows how a
Problem grows to several Units that use each other.

You need a factory with a model key, as for [Your first Problem](problems.md),
and a clone of thopus at the release you run ([Install with
Helm](../getting-started.md) makes one). This uses far more of your model
account than the first Problem.

## What it is made of

[story.yaml](../../config/samples/webshop/story.yaml) is the model, written by
hand: the Problem `webshop-core` and its four Units.

| Unit | What it is | Uses |
| --- | --- | --- |
| `storefront` | the shop in the browser (`react-vite`) | `catalog-api`, `orders-api` |
| `catalog-api` | a service (`python-fastapi`) with its data in Postgres | |
| `orders-api` | a service (`python-fastapi`) with its data in Postgres | |
| `payments-worker` | a background worker (`python-cli`) | `orders-api` |

Each Unit has the Deployment `k8s-manifests`, so its repository gets a
Dockerfile and Kubernetes manifests.

[problem.yaml](../../config/samples/webshop/problem.yaml) is the Problem
`webshop`. It says in a customer's words what the shop does. Its planner reads
the model above and never changes it. It adds Units of its own beside those
four, makes a Crew for each new one and files their first issues.

The four hand-written Units get a repository and no Crew: to have agents build
one, write a Crew for it, as in [Your first app](first-app.md).

A Problem without an idea, such as `webshop-core`, only groups its Units. Its
phase is `HandWritten`, and it has no planner and no repository.

## Run it

> [!IMPORTANT]
> On v0.33.2 or older, first delete the three `place:` blocks (three lines each)
> from `story.yaml`. Each Unit then gets a repository of its own. In a folder, a
> Python Unit fails its own first check on those releases. Then [set the
> project's layout](problems.md#on-v0332-or-older), or the Units that the planner
> adds fail in the same way.

From the clone, apply the model first, then the Problem:

```bash
kubectl apply -n webshop -f config/samples/webshop/story.yaml
kubectl apply -n webshop -f config/samples/webshop/problem.yaml
```

The Problem's phase goes from `Planning` to `Applying` to `Planned`, in 10 to 30
minutes. The planner works in a repository of the Problem's own in Gitea,
`webshop/problem-webshop`. Wait for it, then see what it chose and made:

```bash
kubectl -n webshop wait problem/webshop --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem webshop -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
kubectl -n webshop get thopus
```

The Crew of each Unit that the planner added then picks up its issues, as in
[Your first app](first-app.md#5-watch-it-build).

## Run what it builds

On the chart's Gitea this doesn't work out of the box, because no runner there
builds a project's images yet. You can stop here: the code and the manifests are
in the repositories.

Nothing is deployed until you say where. Each Unit names the DeployTarget
`kind-cluster`, an Argo CD in the factory's own cluster. With Argo CD
installed, apply
[deploytarget-argocd.yaml](../../config/samples/webshop/deploytarget-argocd.yaml),
and each release ships there. A Unit is released only when its Crew has
`tagReleases: true`, so the four hand-written Units need a Crew for that too.
[Releases and deploys](deploys.md) says what it needs.

> [!IMPORTANT]
> On the chart's Gitea, the release job that builds the image waits until you
> register a runner with the label `image` for the project's organization
> ([What you need](../install/requirements.md#the-cluster)).

## Remove it

A Problem owns its Units: delete it, and its Units and their Crews go too. The
repositories stay.

```bash
kubectl -n webshop delete problem webshop webshop-core
```

If you also made [Your first app](first-app.md), its Unit `orders-cli` belongs
to `webshop-core` too and would go with it. To keep it, delete the webshop's
Units instead:

```bash
kubectl -n webshop delete problem webshop
kubectl -n webshop delete unit storefront catalog-api orders-api payments-worker
```

## A project of its own

An app can have a project of its own, with its own namespace and its own
organization in Gitea. Add its name to `gitea.projects` when you [install or
upgrade](../getting-started.md), such as `gitea.projects={webshop,cel-lens}`.
[cel-lens.yaml](../../config/samples/problem/cel-lens.yaml) is an idea for that
project, an extension for VS Code. On v0.33.2 or older, first [set the
project's layout](problems.md#on-v0332-or-older), with `cel-lens` in place of
`webshop` in the command:

```bash
kubectl apply -f config/samples/problem/cel-lens.yaml
```
