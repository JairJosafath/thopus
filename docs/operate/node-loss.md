# When a node goes away

With the chart's defaults, losing the node that holds Gitea stops the whole factory,
and on node-local storage it can take your repositories with it. Four settings
prevent most of that: Gitea and the operator then come back on another node by
themselves.

Agents are spread over the nodes, but the parts that every run needs are single pods,
and Gitea holds the install's data on one volume. The chart's Gitea can't be made
highly available.

> **Status:** a node drained while an agent works is run with stand-ins for each minor
> release. Losing Gitea's node isn't on record.
> [What the levels mean](../reference/status.md)

## What you need

- Two nodes or more.
- A StorageClass whose volumes can move between nodes: a cloud's block storage,
  Longhorn or Ceph. `kubectl get storageclass` shows yours. The provisioner
  `rancher.io/local-path`, the default of Kind and k3s, is node-local and can't.
- **To choose Gitea's class at the install.** A volume keeps the class it was made
  with. [Back up and restore](backup.md) onto a new install is the way to change it.
- Your settings in a file ([Change a setting](../install/upgrade.md#change-a-setting)).

## What stops, and what to set

| Part | When its node goes away | To lose less |
| --- | --- | --- |
| **Gitea**: one pod, one volume | Everything that needs Git stops: Crews, CI, image pulls. With **node-local** storage, which is the default of Kind and k3s, Gitea waits for that same node, and **a node that never comes back takes the data with it**. With **network** storage it starts on another node. | `gitea.persistence.storageClassName`: a network class, from the start. `gitea.database`: a database server of yours. Or a Git host outside the cluster. |
| **Operator**: one pod | Nothing new happens until the pod runs again. | `manager.replicas: 2`, with `manager.topologySpreadConstraints` or `manager.affinity`. The second takes over within a minute. |
| **UI**: one pod | The page is gone until the pod runs again. | `ui.replicas: 2`, but not with sign-in on. The chart refuses the two together, because a UI pod keeps its sign-ins in memory. |
| **Model proxy**: two pods | The other one serves. | Nothing to do. |
| **An agent's run**: a sandbox and a small checkpoint volume | The run goes on from its checkpoint if the volume can move to another node. If not, it waits or starts again. | `checkpointStorageClass`: a network class. |
| **Shared CI runners**: one pod for each label | The checks of the templates wait. | `runners.<label>.replicas` |
| **A project's CI runners** | The operator makes new ones. | Nothing to do. |
| **Chat**, if on: one pod, and one for the chart's homeserver | The chats are silent until the pods run again. The homeserver's data has the same risk as Gitea's. | `chat.homeserver.persistence.storageClassName`, or a homeserver of your own (`chat.homeserverURL`). Don't scale `thopus-chat` up: two pods would answer each command twice. |

A [production install](../getting-started/dedicated.md) sets the first two and
the checkpoints for you, once you name a network StorageClass.

## Set it

1. At the install, put this in your settings file:

   ```yaml {filename="values.yaml"}
   gitea:
     persistence:
       storageClassName: network-block   # a class that can move between nodes
   checkpointStorageClass: network-block
   manager:
     replicas: 2
     topologySpreadConstraints:
       - maxSkew: 1
         topologyKey: kubernetes.io/hostname
         whenUnsatisfiable: ScheduleAnyway
         labelSelector:
           matchLabels:
             app.kubernetes.io/name: thopus
             control-plane: controller-manager
   ```

2. [Install](../getting-started.md#1-install-the-factory) with it. On an
   install that runs, you can still [change](../install/upgrade.md#change-a-setting)
   everything but Gitea's class.

## See that it worked

```bash
kubectl -n gitea get pvc gitea-data \
  -o custom-columns='CLASS:.spec.storageClassName,STATUS:.status.phase'
kubectl -n thopus-system get pods -l control-plane=controller-manager -o wide
```

The class is yours, and the two operators are on two different nodes. A drill is
better still: [drain a node](#drain-a-node) while nobody waits for it.

**To undo it,** take the settings out and apply again. Gitea's class stays.

## Give Gitea a database server

The database then outlives Gitea's pod and its node, with whatever failover your
server has. The repositories and packages stay on the volume, so it still needs a
network class. Gitea still runs as one pod. Don't scale it up by hand: several
pods would need shared storage, a cache and a queue, which the chart doesn't set
up.

> [!IMPORTANT]
> Choose this at the install. The chart doesn't move an existing SQLite database
> to a server.

1. Make an empty database and a user for it on your server.
2. Put the password in Gitea's namespace, from a file that only you can read, with no
   line break after the password.
   Make the namespace first if it isn't there, as the
   [install](../getting-started.md#1-install-the-factory) does:

   ```bash
   kubectl -n gitea create secret generic gitea-db --from-file=password=./gitea-db-password
   ```

3. Add this to your settings file, and install with it:

   ```yaml
   gitea:
     createNamespace: false
     database:
       type: postgres                 # or mysql
       host: gitea-db.example.com:5432
       name: gitea
       user: gitea
       sslMode: require               # disable, require or verify-full
       existingSecret: gitea-db
       existingSecretKey: password
   ```

**See that it worked.** Gitea starts, and your database has its tables. If it
doesn't, `kubectl -n gitea logs deployment/gitea --all-containers` says why.

For a Git host that survives a node without any wait, run a Gitea of your own
across several nodes, or use GitHub: set `gitea.enabled: false` and describe it
in `gitProviders`. [GitHub](../github.md) shows how.

## Drain a node

```bash
kubectl drain NODE --ignore-daemonsets --delete-emptydir-data --force --timeout=5m
```

The flags are needed: the factory's pods use temporary storage, and an agent's or
a CI job's pod may have no controller that kubectl knows. The drain can end with a
timeout because of CI pods that are done. The factory keeps those for up to two
hours to read their result. They do no harm, and the node is ready to go once only
they are left.

If the node holds Gitea, the factory pauses until Gitea has started elsewhere: the
volume has to detach, attach, and Gitea has to start.

> [!WARNING]
> With Gitea on node-local storage, Gitea stays down until you run
> `kubectl uncordon` on that same node. Back up before you replace such a node.

When a node is lost without a drain, Kubernetes waits for about five minutes
before it starts the pods elsewhere. A volume on a node that is gone takes some
minutes more to detach.

Afterwards, see that Gitea and the operator run, and that Tasks move:

```bash
kubectl -n gitea get pods -o wide
kubectl -n thopus-system get pods -o wide
kubectl get tasks -A
```

With two operators, only the leading one takes Gitea's events, so an event that
reaches the other is refused. The operator also asks Gitea regularly, so nothing
is lost and some steps only start later. A sender of alerts that tries again,
as Alertmanager does, gets through on a later try.

## When it doesn't work

| What you see | Why, and what to do |
| --- | --- |
| Gitea's pod stays `Pending` | Its volume belongs to the node that is gone. Bring that node back, or [restore a backup](backup.md#restore-onto-a-new-cluster). |
| Gitea's pod stays `ContainerCreating`, with `Multi-Attach error` in its events | The volume hangs on the old node still. Wait some minutes. If the node is gone for good, delete it: `kubectl delete node NODE`. |
| An agent's Task says `Interrupted` | Its sandbox went with the node. It goes on by itself. |
| `helm` refuses `ui.replicas` | Sign-in is on, and then the UI is one pod. |

## Next steps

- [Back up and restore](backup.md), for the node that you can't get back.
- [A production install](../getting-started/dedicated.md), which sets the first two
  parts and the checkpoints once you name a network StorageClass.
- [Monitor the factory](../monitoring.md), to hear of it.
