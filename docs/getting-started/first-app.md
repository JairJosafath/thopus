# Build an app by hand

For people who know Kubernetes, at your own risk. [The UI](problems.md) needs none of
this. You write what a planner would write: an app, its crew and one issue. The app is
`orders-cli`, a small Go program that totals an order.

![An app built by hand. Three files, for the project, the app with its part, and the crew, make one repository, orders-cli. An issue there becomes a pull request.](../drawings/by-hand.svg)

## What you need

| You need | Notes |
| --- | --- |
| A factory with a model key | [Quickstart](quickstart.md#with-a-model-key) or [Helm](../getting-started.md) |
| `git`, and Go 1.27 or Docker | For the last step |
| About 10 minutes, and 10 to 30 for the agents | Spends from your model account |

## 1. Check the factory

```bash
export KUBECONFIG=~/.thopus/kubeconfig   # after the Quickstart
export PATH="$PATH:$HOME/.thopus/bin"
kubectl -n webshop get project,agents
```

## 2. Get the files

With Helm you have a clone already. Else:

```bash
VERSION=0.35.0
git clone --branch "v$VERSION" --depth 1 https://github.com/JairJosafath/thopus
cd thopus
```

## 3. The model and the Crew

[config/samples/first-app/](../../config/samples/first-app/) holds the three files.
The part (a `Unit`) names its templates: `go-cli`, `go-standard` and
`gitea-release`.

```bash
kubectl apply -k config/samples/first-app
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

The repository `webshop/orders-cli` is now in Gitea. The part also names a place to
ship to, `orders-cli-releases`, which doesn't exist yet: nothing leaves Gitea until
you [make it](../guides/deploys.md).

In a second terminal, repeat the two `export` lines of step 1, then keep this
running:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

## 4. The first issue

On <http://localhost:3000/webshop/orders-cli>, sign in as Gitea's admin, `c4admin`:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

File **Total an order** with the label `status/ready`:

```markdown {filename="issue.md"}
## Goal

`orders-cli total` reads an order from standard input, one line per item as `QUANTITY PRICE` (such as `2 4.50`), and prints the order's total with two decimals.

## Acceptance criteria

- [ ] `printf "2 4.50\n1 10\n" | orders-cli total` prints `19.00` and exits 0.
- [ ] Empty input prints `0.00`.
- [ ] A line that is not two numbers prints an error naming its line number to standard error and exits 1.
- [ ] `orders-cli` without a command prints its usage, which lists `total`, and exits 2.
- [ ] Table tests cover each case, and `make check` passes.
```

## 5. Watch it build

Within a minute the crew starts a Task, `orders-cli-1`. Once the first command lists
it, run the second:

```bash
kubectl -n webshop get crew,tasks
kubectl -n webshop wait task/orders-cli-1 --for=jsonpath='{.status.phase}'=Merged --timeout=45m
```

The implementer writes, CI runs `make check`, the reviewer judges, and thopus
merges. This crew asks no person.

If the Task ends `Failed`, stop the `wait` with Ctrl+C. The issue gets
`status/needs-human` and a comment that says why: fix it and set `status/ready`
again. The next Task is `orders-cli-1-2`.

## 6. Read the pull request

![Pull request 2 of orders-cli in Gitea, "Total an order", merged, with the implementer's summary and its five acceptance criteria](../images/real-pull-request.webp "A real run, thopus 0.3.0. 232 lines added, 19 removed in 5 files.")

## 7. Run it

```bash
cd .. && git clone http://localhost:3000/webshop/orders-cli && cd orders-cli
printf '2 4.50\n1 10\n' | go run . total
```

It prints `19.00`. Without Go, let Docker run the last line:

```bash
printf '2 4.50\n1 10\n' | docker run --rm -i -v "$PWD":/src -w /src golang:1.27 go run . total
```

## Choose the stack for the shop

The same way, each part of the webshop takes its stack from you. First run
`kubectl -n webshop get units`. If it lists `orders-api`, for example from [Build your
first app](problems.md), stop here: the delete below would remove that part.

Apply an app without an `idea`, and a part:

```yaml {filename="orders-api.yaml",hl_lines=["15-16"]}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop-core, namespace: webshop}
spec:
  displayName: Webshop Core
  description: Catalog, cart and ordering
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: orders-api, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  type: service
  gitProviderRef: {name: gitea}
  bundleRef: {name: python-service}
  connectorRefs: [postgres]
```

```sh
kubectl apply -f orders-api.yaml
```

No planner runs: you get FastAPI, the Python rules and PostgreSQL. For a crew,
apply `crew.yaml` of [step 3](#3-the-model-and-the-crew) with `orders-api` for
`orders-cli`, in `-n webshop`.
**What overrules it:** `bundleRef` replaces four template refs.

[config/samples/webshop/story.yaml](../../config/samples/webshop/story.yaml) has
all four parts. It names `orders-api`'s templates one by one and gives it a
`place`, and neither can change on a Unit. So delete yours first; its crew goes with
it. On v0.33.2 or older, also delete the repository `webshop/orders-api` in Gitea,
and remove the file's three `place:` blocks
([why](../advanced/day-to-day.md#on-v0332-or-older)). Then:

```bash
kubectl -n webshop delete unit orders-api
kubectl apply -n webshop -f config/samples/webshop/story.yaml
```

The file has no crews, so no agent works on these parts yet. Apply a `crew.yaml` for
each, as above. The parts name a place to ship to, `kind-cluster`, that no step here
makes. Nothing is deployed until you [add one](../guides/deploys.md).

## Clean up

This removes `orders-cli` too. Its repository stays in Gitea: delete it there before
you do this page again, or the part fails.

```bash
kubectl -n webshop delete problem webshop-core
```
