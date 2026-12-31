# Day to day

Once a week, check five things. Agents stop quietly: at an expired token, a red `main`, or a
question only you can answer.

![The Health page: four things that are stuck with their fixes, and the agent slots, 2 of 2 in use](../guides/images/health.webp "Health in the UI. Demo data.")

## Each week

| Look at | Normal | If not |
| --- | --- | --- |
| *Health* | nothing is stuck | each row has its fix |
| *Decisions* | empty, or things you know of | answer them: work waits for you there |
| *Apps* | changes keep being merged | [an app that doesn't move](../help/troubleshooting.md#work-that-doesnt-move) |
| *Cost & performance* | close to last week | [set a limit](../operate/cost.md#limit-the-cost-of-an-attempt) |
| Last night's backup | its `backup.txt` is from last night, kept off the cluster | [run one now](../operate/backup.md#back-up) |

![Decisions: a list of what waits for a person on the left, and the first of them opened on the right](../guides/images/ui-decisions.webp "What waits for you, in one list. Demo data.")

| Trouble | First |
| --- | --- |
| Agents do damage | *Pause* on the app's page. It [stops new work](../guides/approvals.md#pause-an-app); you can also [stop everything](../help/support.md#how-do-i-stop-everything-at-once) |
| A key or token ran out | Replace it in **Settings**: [Model keys](set-up.md#add-a-model-key), or **Git hosts** |

You know Kubernetes? [The same with commands](../advanced/day-to-day.md).

## Add or remove a project

To add one, go to **Settings**, **Projects & budgets**, and press *New project*
([`after v0.34.1`](../reference/status.md)). [What it brings](../operate/access.md#a-new-project-sets-itself-up).

Projects of the install itself stand under `gitea.projects` in your file. Add a name there and run
the [install command](dedicated.md#3-install) again, on older releases too. If
[Gitea has an organization of that name](../operate/gitea.md#an-organization-has-the-name-already), say what to do with it.

To remove one, press *Remove* beside it and type its name. Its apps go first, then its agents, Git hosts, chat and tokens. **This
can't be undone.** Keep the page open until it says that the project is removed: if you close it, open it again and it goes on. If a
Git host doesn't answer, thopus goes on without it after ten minutes.

| Afterwards | |
| --- | --- |
| The repositories | Stay |
| The tokens you made for it | End them where you made them |
| Its name on the built-in Git host | Stays taken: choose another for a new project |

*Stop and keep the project* keeps what isn't gone yet. No *Remove* beside a project? It came with the install, and whoever installed
thopus [removes it](../advanced/day-to-day.md#remove-a-project).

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
pods would answer each command twice. To take a node out yourself, [drain it](../advanced/day-to-day.md#drain-a-node).

| After a lost node | Do |
| --- | --- |
| The Git host doesn't come back | its volume is on the lost node: bring the node back, or [restore a backup](../advanced/restore.md#onto-a-new-cluster) |

## Where each job is described

Messages of thopus name these headings.

### Upgrading

[Upgrade and roll back](../install/update.md). The newest release when this page was published:

```bash
VERSION=0.34.1
```

#### Going back

Within a minor release, one command by hand; across one, a new cluster and your backup:
[Roll back](../install/update.md#roll-back).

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
