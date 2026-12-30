# Day to day with kubectl

For people who know Kubernetes, at your own risk. The UI does what most people need:
[Day to day](../getting-started/operations.md). These are the same jobs as commands, and a few that the UI doesn't
have yet.

| To | Go to |
| --- | --- |
| Look around | [Each week](#each-week) |
| Describe and follow an app | [An app from a file](#an-app-from-a-file), [ask for a change](#ask-for-a-change) |
| Say how all apps of a project are built | [Preferences of a project](#preferences-of-a-project) |
| Let someone in | [Rights for one person](#rights-for-one-person), [a new setup link](#a-new-setup-link) |
| Look after the cluster | [Remove a project](#remove-a-project), [drain a node](#drain-a-node), [stop everything](#stop-everything) |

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
[Troubleshooting](../help/troubleshooting.md#work-that-doesnt-move).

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

## Ask for a change

A wish is a prompt on the app. The first one makes the list, later
ones go at the end. A prompt can't be edited, only added:

```bash
kubectl -n webshop patch problem webshop --type merge \
  -p '{"spec":{"prompts":["Let customers save a cart."]}}'
kubectl -n webshop patch problem webshop --type json \
  -p '[{"op":"add","path":"/spec/prompts/-","value":"Show delivery cost before paying."}]'
```

### Make room for more wishes

An app holds 50. In one change, take the oldest planned ones out of `spec.prompts` and raise `spec.promptsRetired` by as
many:

```bash
kubectl -n webshop edit problem webshop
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

## Turn on more actions

In v0.34.1 and older, the UI as installed creates apps, takes requests and pauses. To
approve, retry or change a crew, turn actions on. After the Quickstart, first repeat its [two
`export` lines](../getting-started/quickstart.md#4-open-the-merged-change):

```bash
VERSION=...   # the version you run
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set ui.actions.enabled=true
```

The command restarts the page, so open it again:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

Running `quickstart.sh` again turns these actions off.

> [!WARNING]
> With a settings file, [put the setting there](../install/upgrade.md#change-a-setting).
> Through a port-forward, whoever reaches the page acts with the UI's own account.
> Before you give it an address, [set up
> sign-in](../operate/access.md#let-people-act-in-the-ui). Approving a spec or a
> held change in the page needs that sign-in.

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

## Stop everything

[Pause each app first](../help/support.md#how-do-i-stop-everything-at-once), with its runs. When nothing runs any more,
turn the operator off, so that nothing new starts. If you turn it off first, running agents go on to their end:

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

To start again, set `--replicas=1`, or `2` on a [production install](../getting-started/dedicated.md). Then resume what you
paused.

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
