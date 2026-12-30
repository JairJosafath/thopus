# Day to day

Once a week, check five things. Agents stop quietly: at an expired token, a red `main`, or a
question only you can answer.

![The Health page: four things that are stuck with their fixes, and the agent slots, 2 of 2 in use](../guides/images/health.webp "Health in the UI. Demo data.")

## Each week

| Check | Run | Normal | In the UI |
| --- | --- | --- | --- |
| The factory is up | `kubectl -n thopus-system get deployments`, and `-n gitea` | `READY` numbers match | *Health* |
| Nothing waits for you | `kubectl -n webshop get problems` | `FAILED`, `NEEDS YOU` empty | *Decisions* |
| Tasks move | `kubectl -n webshop get tasks` | mostly `Merged`; no `NeedsInput` or `Failed` under `PHASE` | *Apps* |
| Cost | the command below | close to last week | *Cost & performance* |
| Last night's backup | its `backup.txt` | from last night, kept off the cluster | none |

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

| Trouble | First |
| --- | --- |
| Cost rose (the column is thousandths of a US dollar) | [set a limit](../operate/cost.md#limit-the-cost-of-an-attempt) |
| Agents do damage | [pause the app and its runs](../guides/approvals.md#pause-an-app), or [stop everything](../help/support.md#how-do-i-stop-everything-at-once) |

## Add or remove a project

To add one, add its name to `gitea.projects` and
[apply it](../install/upgrade.md#change-a-setting). Does
[Gitea have an organization of that name](../operate/gitea.md#an-organization-has-the-name-already)?

> [!CAUTION]
> To remove one, take it out of `gitea.projects` and apply **first**, or the next upgrade makes it again. [Delete its work](../install/uninstall.md#2-delete-the-projects-while-the-operator-runs) after. Its repositories stay in Gitea.

## When a node goes away

![A node goes dark. The operator, the UI and the model proxy start again on another node. Gitea and an agent's run follow only when their volumes can move. On node-local storage Gitea waits for the same node and its data can be lost, and a run waits or starts again.](../drawings/node-dark.svg)

A node drained while an agent works is [Run with stand-ins](../reference/status.md); losing
Gitea's node isn't on record.

| To lose less | Set |
| --- | --- |
| Gitea moves with its data | `gitea.persistence.storageClassName`: a network class, **at the install** |
| An agent's run resumes elsewhere | `checkpointStorageClass`: a network class |
| The operator doesn't pause | `manager.replicas: 2`, spread with `manager.topologySpreadConstraints` |
| The UI stays up | `ui.replicas: 2`, but not with sign-in on |
| The chart's chat homeserver keeps its rooms | `chat.homeserver.persistence.storageClassName`: a network class, **when you turn it on** |
| The database outlives the node | `gitea.database`, chosen at the install: nothing moves an existing database |

[A production install](dedicated.md) sets the first three. Don't scale `thopus-chat` up: two
pods would answer each command twice. To drain a node:

> [!WARNING]
> With Gitea on node-local storage, it stays down until you `kubectl uncordon` that node. Back up before you replace it.

```bash
kubectl drain NODE --ignore-daemonsets --delete-emptydir-data --force --timeout=5m
```

| After a drain or a lost node | Do |
| --- | --- |
| the drain times out on finished CI pods | nothing: harmless |
| Gitea stays `Pending` | its volume is on the lost node: bring the node back, or [restore a backup](../operate/backup.md#restore-onto-a-new-cluster) |
| `Multi-Attach error` for some minutes | wait; if the node is gone for good, `kubectl delete node NODE` |

## Where each job is described

Messages of thopus name these headings.

### Upgrading

[Upgrade](../install/upgrade.md#upgrade). The newest release when this page was published:

```bash
VERSION=0.34.1
```

#### Going back

Within a minor release, `helm rollback`; across one, a new cluster and your backup:
[Roll back](../install/upgrade.md#roll-back).

#### Across an API break

No install upgrades across one: [Cross an API break](../install/upgrade.md#cross-an-api-break).

#### Across the v0.33.0 break

Gitea's data comes over and you describe the apps again:
[Notes for v0.33.0](../install/upgrade.md#notes-for-v0330).

### UI actions behind an Ingress

[Let people act in the UI](../operate/access.md#let-people-act-in-the-ui).

### Model keys from the UI

[Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

### Single sign-on

[One account for the UI and Gitea](../operate/access.md#sign-in-to-gitea-with-the-same-account),
with settings for [each provider](../operate/access.md#providers).

### Gitea outside the cluster

[`gitea.externalURL`](../operate/gitea.md#set-the-address) gives Gitea an address.

### Backup and restore

[`backup.sh` and `restore.sh`](../operate/backup.md), the chart's chat homeserver included.

### What the install used, for its cost

`thopus-session report --usage` ([See what you spent](../operate/cost.md#see-what-you-spent)).

## Next steps

- [Monitoring](../operate/monitoring.md): alerts instead of looking.
- [Troubleshooting](../help/troubleshooting.md), then [collect the facts](../help/support.md#collect-the-facts).
