# Day to day with kubectl

For people who know Kubernetes, at your own risk. The UI does what most people need:
[Day to day](../getting-started/operations.md). These are the same jobs as commands, and a few that the UI doesn't
have yet.

| To | Go to |
| --- | --- |
| Look around | [Each week](#each-week) |
| Describe and follow an app | [An app from a file](#an-app-from-a-file) |
| Say how all apps of a project are built | [Preferences of a project](#preferences-of-a-project) |
| Let someone in | [Rights for one person](#rights-for-one-person), [a new setup link](#a-new-setup-link) |
| Look after the cluster | [Remove a project](#remove-a-project), [drain a node](#drain-a-node) |

## What you need

`kubectl`, pointing at the cluster. After the quickstart:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
```

## Each week

| Check | Run | Normal |
| --- | --- | --- |
| thopus is up | `kubectl -n thopus-system get deployments`, and `-n gitea` | `READY` numbers match |
| Nothing waits for you | `kubectl -n webshop get problems` | `FAILED`, `NEEDS YOU` empty |
| Tasks move | `kubectl -n webshop get tasks` | mostly `Merged`; no `NeedsInput` or `Failed` under `PHASE` |
| Cost | the command below | close to last week |

```console
$ kubectl -n webshop get tasks
NAME                 UNIT         ISSUE   PHASE              ROUND   CHECKS    REVIEW    AGE
orders-api-14        orders-api   14      Implementing       2       success   changes   29m
orders-api-21-spec   orders-api   21      AwaitingApproval   1       success   approve   70m
```

Demo data, some columns and rows left out. [`AwaitingApproval`](../guides/approvals.md#answer-a-change-that-waits)
waits for you. A Task stuck in one phase for a day is in
[Troubleshooting](../help/troubleshooting.md#a-task-that-doesnt-move).

```bash
kubectl -n webshop get tasks \
  -o custom-columns='TASK:.metadata.name,ROUND:.status.round,MILLIUSD:.status.costMilliUSD'
```

The cost is in thousandths of a US dollar.

## An app from a file

```bash
kubectl apply -f - <<'EOT'
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: webshop
  namespace: webshop
spec:
  idea: >-
    A shop for a small business that sells home goods. Customers browse the
    products and pay by card on the payment provider's page. A signed-in
    customer reorders a past order in two clicks, at today's prices.
EOT
```

Wait for the plan, and read what the planner chose:

```bash
kubectl -n webshop wait problem/webshop --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem webshop -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
kubectl -n webshop get units,crews,tasks
```

This caps what one task may cost, in US dollars; 10 is only an example. A task that has cost this much starts no
further run. Parts that a later round adds have the limit too:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"crewDefaults":{"taskBudgetUSD":10}}}'
```

To remove the app, its parts and crews, delete the Problem. The repositories stay. To start over, delete them on the
Git host first: a new part can't use the name of an old repository with changes in it.

```bash
kubectl -n webshop delete problem webshop
```

## Preferences of a project

They hold for every app in the project that states none of its own:

```bash
kubectl -n webshop patch project webshop --type merge \
  -p '{"spec":{"preferences":["TypeScript for anything with a UI","Keep dependencies few"]}}'
```

Parts built the same way share one repository, a folder each, unless you set `layout: multirepo`. Setting it later
moves no part that exists.

### On v0.33.2 or older

On v0.33.0 to v0.33.2, a TypeScript, Python or AWS part in a shared repository fails its own first check. Before the
first plan, give each part its own:

```bash
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
```

## Rights for one person

With [your sign-in provider](../operate/access.md#let-people-act-in-the-ui), a group may act in every project. For one
person in one project only:

```bash
kubectl -n webshop create rolebinding ui-actions-alice \
  --clusterrole=thopus-ui-actions --user=oidc:alice@example.com
```

## A new setup link

[`after v0.34.1`](../reference/status.md) The quickstart and `install.sh` do this with `--new-code`. After an install
with Helm, this ends every session and forgets the password:

```bash
kubectl -n thopus-system patch secret thopus-ui-account --type=merge -p '{"data":null}'
```

The UI makes a new code within a minute. This prints its link, for the port-forward on 8080:

```bash
echo "http://localhost:8080/#setup=$(kubectl -n thopus-system get secret thopus-ui-account -o jsonpath='{.data.setup-code}' | base64 -d)"
```

## Remove a project

> [!CAUTION]
> Take it out of `gitea.projects` and [apply that](../install/upgrade.md#change-a-setting) **first**, or the next upgrade makes it again.

[Delete its work](../install/uninstall.md#2-delete-the-projects-while-the-operator-runs) after. Its repositories stay in
Gitea.

## Drain a node

> [!WARNING]
> With Gitea on node-local storage, it stays down until you `kubectl uncordon` that node. Back up before you replace it.

```bash
kubectl drain NODE --ignore-daemonsets --delete-emptydir-data --force --timeout=5m
```

| What you see | Do |
| --- | --- |
| the drain times out on finished CI pods | nothing: harmless |
| `Multi-Attach error` for some minutes | wait; if the node is gone for good, `kubectl delete node NODE` |

## Next steps

- [Upgrade with Helm](../install/upgrade.md), and [uninstall by hand](../install/uninstall.md).
- [When a node goes away](../getting-started/operations.md#when-a-node-goes-away): what to set so that less stops.
