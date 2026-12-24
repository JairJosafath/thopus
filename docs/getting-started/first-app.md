# Build an app by hand

You write what a planner would write: an app, its crew and one issue. The app is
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
VERSION=0.33.2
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

The repository `webshop/orders-cli` is now in Gitea. In a second terminal:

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

```bash
kubectl -n webshop wait task/orders-cli-1 --for=jsonpath='{.status.phase}'=Merged --timeout=45m
```

The implementer writes, CI runs `make check`, the reviewer judges, and thopus
merges. This crew asks no person. A `Failed` issue gets `status/needs-human`: fix it
and set `status/ready` again.

## 6. Read the pull request

![Pull request 2 of orders-cli in Gitea, "Total an order", merged, with the implementer's summary and its five acceptance criteria](../images/real-pull-request.webp "A real run, thopus 0.3.0. 232 lines added, 19 removed in 5 files.")

## 7. Run it

```bash
cd .. && git clone http://localhost:3000/webshop/orders-cli && cd orders-cli
printf '2 4.50\n1 10\n' | go run . total
```

It prints `19.00`.

## Choose the stack for the shop

The same way, each part of the webshop takes its stack from you. Apply an app
without an `idea`, and a part:

```yaml {filename="orders-api.yaml",hl_lines=["14-15"]}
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

No planner runs: you get FastAPI, the Python rules and PostgreSQL. Give it a crew.
**What overrules it:** a `bundleRef` stands for four template refs; name one or the
other. [config/samples/webshop/story.yaml](../../config/samples/webshop/story.yaml)
has all four parts.

## Clean up

```bash
kubectl -n webshop delete problem webshop-core
```
