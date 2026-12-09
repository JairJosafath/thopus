# Operations: upgrades, access and nodes

Running the factory once it is installed: upgrading to a new release,
letting people act in the UI behind an Ingress, giving the chart's Gitea an
address outside the cluster, and what one node's loss costs.

## Upgrading

Upgrade whenever a release is out, while Tasks run; there is no need to
wait for a quiet moment. Use the new `VERSION` and the same values as the
install (`--reuse-values` keeps them):

```bash
VERSION=0.33.1
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --wait --timeout 10m
```

**Running Tasks carry on**, in the same sandbox, at the same round, with the
same token:

- A Task keeps its whole state in its status, so the restarted operator finds
  its sandbox again and reads the result of a run that ended while it was
  away. A sandbox is never changed under a running agent.
- The agents' Git token is read once, when the sandbox starts; the upgrade
  doesn't touch it.
- The seed applies the Agents, the catalog and the GitProviders in place, so
  they keep their UIDs and no Task loses its Agent for a moment.
- A sandbox waits up to about five minutes for a Gitea that restarts on a new
  image. A run that still couldn't reach Gitea is rerun for free, without
  costing the Task a round.

**What changes at once:**

- A new Agent image, model or other Agent value applies from each Task's next
  run; a run already going finishes on the old one.
- A lower `maxRounds` applies to running Tasks too: one already at or past it
  fails if its current round isn't accepted, instead of starting another.
- A new template tag moves each Standard's `ref`, and the operator opens and
  merges a Standard update pull request in each of its Units. A running
  Task's pull request goes behind `main` and takes a merge round, as after any
  other merge.

**Hand edits** of the chart's Agents, catalog and GitProviders stay only
where the chart doesn't set the field: an `env` you added to an Agent stays,
an `image` or `model` you changed goes back to the chart's. To change what
the chart sets, set its values (`agents.*`, `catalog.*`, [the chart's
README](../../dist/chart/README.md#values)), or turn `agents.enabled` or
`catalog.enabled` off and keep your own. An object the chart stops rendering
stays until you delete it.

**Your objects keep working.** Write them at `factory.thopus.io/v1beta1`, the
one version served. Within a served version a release never removes, renames
or retypes a field, never adds a required one and never tightens a rule so
that an object you applied before is refused after; a change that must break
waits for a new version that converts your objects. See [Compatibility](../design.md#compatibility).

**A quiet moment anyway.** Pause a Problem, and with it every Crew it made, in
one step: the Pause button on its card in the UI sets its `spec.paused` to
`true`, and Resume sets it back to `false`. Pause a Crew of your own with its
`spec.paused` through kubectl, or, with the UI's actions on (*UI actions behind
an Ingress* below), with the Pause crew button on its page. A paused Crew starts no issue and a paused
Problem no round, but a Task already started runs to its end. The Problem's
`Paused` condition, which its card shows while it is paused, counts them down
until it says `Paused; nothing is running`; for a Crew, `kubectl get tasks`
shows which are still running. With kubectl:

```bash
kubectl -n cel-lens patch problem cel-lens --type merge -p '{"spec":{"paused":true}}'
kubectl -n cel-lens get problem cel-lens -o jsonpath='{.status.conditions[?(@.type=="Paused")].message}'; echo
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"paused":true}}'
kubectl -n webshop get tasks
```

Resume with `false`, or a Problem with its card's Resume button. Resuming a
Problem unpauses only the Crews it paused (the annotation
`factory.thopus.io/paused-by: problem` marks them), so a Crew you paused by hand
stays paused.

## UI actions behind an Ingress

Off by default, the UI's actions (a Problem's and a Crew's settings, a release
re-run, a scaffold retry, a Unit's checks and its answer to a Standard's
bump, a Task from a goal, a Benchmark, a Standard's `ref`) are made as
the UI's ServiceAccount over port-forward, with `ui.actions.enabled: true`
alone. Behind an Ingress a person signs in with OIDC, and every write is made
as them, so your cluster's RBAC decides who does what.

1. Register the UI as a client at your issuer (Dex, Keycloak, Google, ...),
   with the redirect URL `https://factory.example.com/ui/callback` for your
   Ingress host, and keep its client secret in a Secret:

   ```bash
   kubectl -n thopus-system create secret generic thopus-ui-oidc \
     --from-file=client-secret=./client-secret   # a file holding the secret, mode 0600
   ```

2. Set the values and upgrade:

   ```yaml
   ui:
     allowedHosts: [factory.example.com]
     actions:
       enabled: true
     auth:
       oidc:
         issuerURL: https://dex.example.com   # exactly as the ID tokens name it
         clientID: thopus-ui
         existingSecret: thopus-ui-oidc
         scopes: [openid, email, profile, groups]   # groups only if the issuer has it
         actionGroups: [factory-actors]            # may take every action
   ```

   Then put your Ingress in front of Service `thopus-ui`, port 8080, with
   TLS: the session cookie is `Secure`, so sign-in needs `https`.

3. Grant the people. The UI acts as `oidc:` + their verified email and as
   `oidc:` + each of their groups (`usernamePrefix` and `groupsPrefix` change
   the prefixes), so no one signed in becomes a cluster user or a `system:`
   group. `actionGroups` binds ClusterRole `thopus-ui-actions` (exactly
   the UI's writes) to those groups; grant anyone else with your own binding,
   in one namespace if you like:

   ```bash
   kubectl -n webshop create rolebinding ui-actions-alice \
     --clusterrole=thopus-ui-actions --user=oidc:alice@example.com
   ```

4. Sign in. With OIDC on, the UI's top bar shows **Sign in** (it opens
   `https://factory.example.com/ui/login`, which sends you to the issuer and
   back to the page you left); a write made while signed out is refused with
   "Sign in to act" and the same link. Signed in, the top bar shows who the UI
   acts as, and **Sign out**.

The UI's ServiceAccount gets `impersonate` on users and groups, which RBAC
can't narrow to the prefixed names: the UI pod can act as anyone, so keep
who can exec into it or read its token as short as for the operator. Reads
stay the ServiceAccount's, the same for everyone who reaches the page. A
restart of the UI, or the ID token's expiry, signs everyone out.

## Gitea outside the cluster

The chart's Gitea answers at `http://gitea.gitea.svc.cluster.local:3000`, a
name only the cluster's pods resolve: people reach it by port-forward, and
the cluster's nodes, which resolve names with their own DNS, can't pull an
image from its registry. One setting gives it an address outside the
cluster (#121):

```yaml
gitea:
  externalURL: https://git.example.com
  ingress:
    enabled: true
    className: nginx                  # empty: the cluster's default class
    tlsSecretName: gitea-tls          # yours or cert-manager's
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt
      nginx.ingress.kubernetes.io/proxy-body-size: "0"   # image layers are large
```

Without an Ingress, `gitea.service.type: LoadBalancer` (or `NodePort`, with
`gitea.service.nodePort`) serves Gitea on port 3000 over plain HTTP; put
your own proxy with TLS in front, and give its address as `externalURL`.

What the address changes:

- **Gitea's `ROOT_URL` and `DOMAIN`.** The links Gitea makes (issues, pull
  requests, clone URLs, the registry's sign-in) use it. The operator, the
  seed and the agents keep talking to Gitea at its in-cluster URL, the
  GitProviders' `url`.
- **The UI.** It links repositories, issues and pull requests at the
  address, and drops the port-forward note.
- **Remote CI.** With an `https://` address on port 443, the chart's
  GitProviders get it as `ci.giteaActions.publicURL`, so a remote test
  environment runs CI jobs ([Run CI jobs on it](agents.md#run-ci-jobs-on-it)).
- **Deploys to this cluster.** An Application names a Unit's image by
  the registry the operator pushed it to, the in-cluster name. Give the
  `argoCD` DeployTarget the address's host as `imageRegistry` and the
  operator copies each release's image there (the same Gitea and
  repository, under its public name) and names that copy, which every node
  pulls over TLS:

  ```yaml
  argoCD:
    destination: {namespace: webshop-apps}
    imageRegistry: git.example.com
  ```

  The copy signs in with the target's Secret's `registryUsername` and
  `registryPassword`, a Gitea user with write access to the organization's
  packages (`credentialsSecretRef`). An address on plain HTTP needs
  `imageRegistryInsecure: true` and each node's container runtime told to
  pull from it without TLS; the Kind rig's `hack/kind.sh registry-hosts`
  shows how for containerd.

Gitea gives the address to every CI job, which fetches the repository from
it, and its registry sends the operator there to sign in before a push, so
the address must reach Gitea from the cluster's pods as well as from
outside. A CI job's fence lets it out to DNS, Gitea's pod and HTTPS on 443
at public addresses only: an Ingress whose address is private (an internal
load balancer) leaves in-cluster CI unable to fetch. Check a CI run after
the upgrade. Unset, nothing changes: Gitea, the UI and CI keep the
in-cluster address, as on the quickstart's Kind cluster.

## When a node goes away

thopus is distributed in its agents, not in the factory around them. With
the chart's defaults the parts every run depends on are single pods, and
the chart's Gitea holds the install's state on one volume, so draining or
losing the node that holds it stops the factory until Gitea is back. Nothing
in the chart is highly available by default, and the chart's Gitea is not
highly available whatever you set (#124).

What one node's loss costs, with the chart's defaults, and what to set to
cost less:

| Part | Default | When its node goes away | To cost less |
| --- | --- | --- | --- |
| Gitea | one pod, `Recreate`, a ReadWriteOnce volume holding every repository, issue, package, image and CI log, and SQLite | every Crew, clone, push, CI job and image pull from its registry stops. On a node-local StorageClass (Kind's and k3s's default) Gitea can't start anywhere else: it waits for the node, and a node gone for good takes the data with it. On a network StorageClass it starts on another node once the volume detaches | `gitea.persistence.storageClassName`: a network class, set at install (a bound volume keeps its class). `gitea.database`: a database server of yours instead of SQLite. Or a Git host of your own that survives a node: `gitea.enabled: false` and `gitProviders` |
| Operator | `manager.replicas: 1`, leader election | nothing reconciles until its pod runs again | `manager.replicas: 2` with `manager.topologySpreadConstraints` or `affinity`: the standby leads within the lease, a minute |
| UI | `ui.replicas: 1` | the UI is gone until its pod runs again; the health view's last hour starts again | `ui.replicas: 2` or more: spread over nodes, with a PodDisruptionBudget. Refused with `ui.auth.oidc`'s sign-in, which a pod keeps in its memory |
| Model proxy | `agents.modelProxy.replicas: 2`, a PodDisruptionBudget | the other replica serves | — |
| Agents' runs | a Sandbox each, and a checkpoint volume (`checkpointStorageClass`) | a run resumes from its checkpoint where the volume can attach: on node-local storage, not on another node | a network class as `checkpointStorageClass` |
| Shared CI runners (the templates' checks) | one pod per label | that label's checks wait | `runners.<label>.replicas` |
| A project's CI runners | the operator's pool per label | the operator makes the pool's pods again | — |
| Chat (`chat.enabled`) | thopus-chat, one pod; the homeserver, a StatefulSet of one on a ReadWriteOnce volume | the Chats are silent until they run again; the homeserver, as Gitea, moves only on a network StorageClass | `chat.homeserver.persistence.storageClassName`, or a homeserver of your own (`chat.homeserverURL`). thopus-chat stays one pod: two would answer each command twice |

Kubernetes gives an unreachable node's pods about five minutes before it
starts them elsewhere, and a ReadWriteOnce volume on a node that is gone
rather than drained takes some more minutes to detach. A drain moves Gitea
in the time its volume takes to detach and attach, and Gitea to start. A Gitea, homeserver or operator kept
to one pod gets no PodDisruptionBudget: it would block every drain.

A database server for Gitea:

```yaml
gitea:
  persistence:
    storageClassName: gp3          # a network class: the repositories stay on the volume
  database:
    type: postgres                 # or mysql
    host: gitea-db.example.com:5432
    name: gitea
    user: gitea
    sslMode: require               # disable, require or verify-full
    existingSecret: gitea-db       # yours, in Gitea's namespace
    existingSecretKey: password
```

```sh
kubectl -n gitea create secret generic gitea-db --from-file=password=./gitea-db-password
```

The database then outlives Gitea's pod and its node, and has whatever
failover your server has, such as a cloud's managed database across zones;
the repositories, packages and images stay on the volume, so Gitea still
runs one pod and still moves only with a network StorageClass. Running the
chart's Gitea on more than one pod would also take shared storage
(ReadWriteMany), a shared cache, session store and queue, and a shared
issue indexer, which the chart doesn't set up: for that, run a Gitea of
your own and give it to the factory in `gitProviders`. The choice is made
at install: the chart doesn't move a SQLite database's contents to the
server (`gitea dump` and a restore do).

With `manager.replicas` above 1, only the leader listens on
`gitEvents.port`, while the Service sends to every replica: a delivery that
reaches the standby is refused. Polling is the factory's contract, so a
missed Git event only makes a wait longer; an alert sender that retries
(Alertmanager does) delivers on a later try.

## What the install used, for its cost

The cost of an install is the bill of the account its cluster runs in.
What drives that bill is `thopus-session report --usage` (#617): over a
period, from the cluster your kubeconfig names, changing nothing there.

```sh
thopus-session report --name 2026-11 --dir usage \
  --from 2026-11-01T00:00:00Z --to 2026-12-01T00:00:00Z \
  --usage --prices prices.yaml
```

It writes the factory's numbers, `usage/2026-11.md` and `.json`, with a
section *What the install used* (`usage` in the JSON). It lists the nodes,
pods, persistent volumes and Services of the whole cluster, so whoever runs
it needs to list those, and it takes `--from` and no `--namespace`. Read it
so:

- **Nodes, by instance type and hours.** From each node's
  `node.kubernetes.io/instance-type` label and when it was made. A node that
  is gone isn't in the API, so a node that came and went before the report
  is missing from it: an autoscaler's churn shows on the bill only.
- **Baseline.** What the release's own pods request now, with no work: the
  pods in `--baseline-namespaces`, by default `thopus-system,gitea`, the
  chart's. The default chart requests about 2.1 CPU and 3.4 GiB
  ([getting-started](../getting-started.md)); a test holds the two to each
  other.
- **Agent sandbox hours.** From each Task's `status.runs[]`: a run's
  `startedAt`, when its pod was made, to its `endedAt`, and the run going on
  now to the period's end. A run recorded before `startedAt` was (releases
  before #617) is counted under *recorded no start*, with no hours.
- **CI runner pod hours, volumes and load balancers.** As they are now, from
  when each was made. A runner pod that ended or a volume deleted in the
  period isn't there to read: these are a lower bound.
- **Model spend.** What the runs that ended in the period recorded, on the
  install's own key; runs whose agent said nothing of it are counted apart.
  It is the model provider's bill, not the cluster's.

`--prices` takes a file of your own prices; copy
[deploy/dedicated/prices.example.yaml](../../deploy/dedicated/prices.example.yaml),
whose numbers are made up, and write what you pay. The report then adds
*A month at the prices given*: the period's use at those prices, scaled to
730 hours, and what a node hour cost on average. An instance type, the
volumes or the load balancers with no price are named and left out of the
total, never counted as free. Set the month beside the bill: the gap is
what the report doesn't see (traffic, snapshots, a NAT gateway, support).
The baseline and the sandbox hours are what a flat price per install and a
price per sandbox hour are set from.
