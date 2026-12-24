# Example: the webshop

A shop where customers browse, order, pay through a payment provider and order
again. It is the example that thopus is tried out on. You read its two files,
one written by hand and one in a customer's words, and apply them. At the end you
have four Units (apps and services) that use each other, and a planner that adds
to them without changing them.

## What you need

- A factory with a model key, as for [Build your first app](problems.md).
- A clone of thopus at the release you run. [Install with
  Helm](../getting-started.md) makes one, and so does [Build an app by
  hand](first-app.md#2-get-the-files).
- 10 to 30 minutes for the plan, and longer for what the agents then build.
- Money: this uses far more of your model account than a first app. To only look,
  stop before step 3. Steps 1 and 2 run no agent.

## 1. Read the model

[story.yaml](../../config/samples/webshop/story.yaml) is written by hand. It holds
one Problem (what the software is for), `webshop-core`, and its four Units:

| Unit | What it is | Uses |
| --- | --- | --- |
| `storefront` | The shop in the browser, on `react-vite` | `catalog-api`, `orders-api` |
| `catalog-api` | Products, prices and stock, on `python-fastapi` with Postgres | |
| `orders-api` | Accounts, carts and orders, on `python-fastapi` with Postgres | `catalog-api` |
| `payments-worker` | Confirms payments with the provider, on `python-cli` | `orders-api` |

`orders-api` shows most of what a Unit can say. This is the part of it that
matters here:

```yaml
spec:
  problemRef:
    name: webshop-core
  place:                       # a folder in a repository that three Units share
    repository: webshop-core
    path: orders-api
  description: Keeps customers' accounts, takes and tracks carts, orders and reorders, and starts their payments.
  type: service
  frameworkRef:
    name: python-fastapi       # the skeleton
  standardRef:
    name: python-standard      # the coding rules and the checks
  deploymentRef:
    name: k8s-manifests        # a Dockerfile and Kubernetes manifests
  connectorRefs: [postgres]    # code that connects to a database
  uses:
  - unit: catalog-api          # tells the agents which other Unit matters here
```

The three Python Units share the repository `webshop-core`, a folder each, with
one check. `storefront` is TypeScript and has a repository of its own.

The Problem has no `idea`, so no planner works on it. Its phase is `HandWritten`.
It names the Domain `webshop`, a guide to what a webshop does and what often goes
wrong in one. Each Unit gets it in its folder or repository, under
`docs/agents/domain/webshop/`.

## 2. Apply the model

> [!IMPORTANT]
> On v0.33.2 or older, first delete the three `place:` blocks (three lines each)
> from `story.yaml`. Each Unit then gets a repository of its own. In a folder, a
> Python Unit fails its own first check on those releases. Then [set the
> project's layout](problems.md#on-v0332-or-older), or the Units that the planner
> adds fail in the same way.

From the clone:

```bash
kubectl apply -n webshop -f config/samples/webshop/story.yaml
kubectl -n webshop wait unit/storefront unit/catalog-api unit/orders-api unit/payments-worker \
  --for=jsonpath='{.status.phase}'=Ready --timeout=10m
```

Each Unit prints `condition met`, and its code is in Gitea. These four have no
Crew, so no agent builds on them. To have agents work on one, write a Crew for
it, as in [Build an app by hand](first-app.md#3-the-model-and-the-crew).

## 3. Hand over the idea

[problem.yaml](../../config/samples/webshop/problem.yaml) is a second Problem,
`webshop`. It has an `idea` and no Units. This is how it goes on about paying:

```text
They pay by card through an external payment provider, on the provider's own page,
so the shop never sees a card number; an order counts as placed once the provider
says the payment went through, and the customer sees that on the order's page
within a minute.
```

It says what a customer can do and see, and leaves the technology to the planner.
Apply it, and wait for the plan:

```bash
kubectl apply -n webshop -f config/samples/webshop/problem.yaml
kubectl -n webshop wait problem/webshop --for=jsonpath='{.status.phase}'=Planned --timeout=45m
```

The planner works in a repository of the Problem's own, `webshop/problem-webshop`.
It reads the four Units and never changes them. It adds Units of its own
beside them, makes a Crew for each new one and files their first issues. See what
it chose, and what is there now:

```bash
kubectl -n webshop get problem webshop -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
kubectl -n webshop get thopus
```

The new Crews then pick up their issues, as in [Build an app by
hand](first-app.md#5-watch-it-build). If the phase becomes `NeedsInput`, the
planner [asks you something](steer.md#answer-a-question).

## 4. Run it on a cluster, if you want

You can stop here: the code and the manifests are in the repositories. Nothing is
deployed until three things are there:

- **A CI runner that builds images.** On the chart's Gitea, a release waits until
  you register a runner with the label `image` for the project's organization
  ([Requirements](../install/requirements.md#the-cluster)).
- **A place to go.** Each hand-written Unit names the DeployTarget
  `kind-cluster`, an Argo CD in the factory's own cluster. With Argo CD
  installed, apply
  [deploytarget-argocd.yaml](../../config/samples/webshop/deploytarget-argocd.yaml)
  with `kubectl apply -n webshop -f`.
- **A release.** A Unit is released only when its Crew has `tagReleases: true`.
  The four hand-written Units need a Crew for that too.

[Deploy an app](deploys.md) has the steps.

## Clean up

```bash
kubectl -n webshop delete problem webshop webshop-core
```

Their Units and Crews go too. The repositories stay in Gitea.

If you also made `orders-cli` in [Build an app by hand](first-app.md), it belongs
to `webshop-core` and would go with it. To keep it, delete these instead:

```bash
kubectl -n webshop delete problem webshop
kubectl -n webshop delete unit storefront catalog-api orders-api payments-worker
```

## A project of its own

An app can have a project of its own, with its own namespace and its own
organization in Gitea. Add its name to `gitea.projects` in your
[settings](../install/upgrade.md#change-a-setting), such as
`gitea.projects={webshop,cel-lens}`.
[cel-lens.yaml](../../config/samples/problem/cel-lens.yaml) is an idea for that
project, an extension for VS Code. On v0.33.2 or older, first [set that project's
layout](problems.md#on-v0332-or-older), with `cel-lens` in place of `webshop` in
the command:

```bash
kubectl apply -f config/samples/problem/cel-lens.yaml
```

## Next steps

- [Change a running app](steer.md): ask the shop's planner for one more thing.
- [Deploy an app](deploys.md): ship it to a cluster.
- [The model](../concepts/model.md): Projects, Problems and Units, and how they
  belong together.
