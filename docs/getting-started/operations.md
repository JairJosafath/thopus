# Operations: upgrades, access, nodes and backups

Running the factory once it is installed: upgrading to a new release,
letting people act in the UI behind an Ingress, giving the chart's Gitea an
address outside the cluster, signing people in to the UI and Gitea with one
account, what one node's loss costs, and backing an install up and
restoring it onto a new cluster.

## Upgrading

Upgrade whenever a release is out, while Tasks run; there is no need to
wait for a quiet moment. Set the release you upgrade to:

```bash
VERSION=0.33.1
```

An upgrade is three steps, the same for every install:

1. **Back up** (*Backup and restore* below), from a clone of this repository
   at the new release's tag, so that going back past the release you leave
   is a restore:

   ```bash
   git checkout "v$VERSION"
   deploy/dedicated/backup.sh --to backups/before-$VERSION
   ```

2. **Upgrade.** An install made with
   [`deploy/dedicated/install.sh`](dedicated.md#the-install) upgrades with the
   same command, from the same clone, with your values file as it is in Git:

   ```bash
   deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
   ```

   It refuses, before it changes anything, a release across an API break from
   the one installed, naming the break, why, and its notes (*Across an API
   break* below), and one below the installed (*Going back* below). An install
   made as [the guide](../getting-started.md) makes it upgrades with Helm, with
   the same values as the install (`--reuse-values` keeps them); check
   [breaks.txt](../../test/compat/breaks.txt) yourself first, since Helm
   doesn't:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --reuse-values --wait --timeout 10m
   ```

3. **Check.** `install.sh` ends with its check: the Deployments available,
   each GitProvider logged in to its host with its agents' access, and the
   UI's and Gitea's addresses answering; it ends 1 naming what failed. After
   `helm upgrade`, check the same by hand:

   ```bash
   kubectl -n thopus-system get deployments
   kubectl get gitproviders -A \
     -o custom-columns='NAME:.metadata.name,LOGIN:.status.operatorLogin,ACCESS:.status.conditions[?(@.type=="AgentAccess")].status'
   ```

   Then open the UI, and see a Crew take an issue as before.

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

### Across an API break

A release the owner let break the API with no migration names itself in
[test/compat/breaks.txt](../../test/compat/breaks.txt), with why and where its
notes are ([Compatibility](../design.md#compatibility)). An install's objects
don't survive an upgrade across one, so no install upgrades across it:
`install.sh` refuses, and Verify Release checks no such upgrade. Until a break
ships a migration, the way over is a new cluster:

1. Back up the old install, with `backup.sh` from a clone at the **new**
   release's tag (its scripts read any release's `factory.thopus.io`
   objects). Keep the old cluster running until the new one checks out.
2. Make a new cluster and install the new release on it with the same values
   file, as for a first install: `install.sh`, or the guide's steps.
3. Bring the work over as the break's notes below say.
4. Check the new install (step 3 above), point the DNS names at it, and only
   then take the old cluster down.

#### Across the v0.33.0 break

v0.33.0 replaced the old model's kinds (its software systems, containers,
people, data stores, relationships and briefs) with Problem and Unit,
deleted, not converted (#499, #508). Crews, Tasks, Sessions, Benchmarks and
Scorers named a container, which v0.33.0's schema has no field for. What carries over is the
Git host: every repository, issue, pull request and package, and the
customer's history in them.

1. From the backup, make a copy that keeps the Gitea dump and none of the
   objects:

   ```bash
   cp -r backups/before-0.33 backups/gitea-only
   jq '.items = []' backups/before-0.33/objects.json >backups/gitea-only/objects.json
   ```

2. Restore that copy onto the new install (`restore.sh --from
   backups/gitea-only`, *Backup and restore* below). Gitea comes back as it
   was; the chart makes the Project, the Agents, the catalog and the
   GitProviders again from the same values file.
3. Describe what the old objects described, at v0.33.0's kinds: a
   [Problem](problems.md) for each software system, and for each container
   a Unit that **adopts** its repository (`spec.adopt`, [Bring a repository
   you already have](../adopt.md)): the repository exists, so the Unit
   scaffolds nothing and writes no file to `main`. Then a Crew for each Unit,
   at `spec.unitRef`. Its open issues are still in Gitea, and the Crew takes
   them.
4. An object you made by hand that isn't among those (an Agent or a
   GitProvider outside the chart) is in the backup's `objects.json`: apply it
   again once `kubectl apply --dry-run=server` accepts it at the new release.

Tasks that were running on the old cluster don't come over: their branches
are in Gitea, and their issues are taken again by the new Crews.

### Going back

`install.sh` refuses a release below the one installed, and points here.

- **Within a minor** (0.33.1 back to 0.33.0), `helm rollback` takes the
  release, its CRDs included, back to the revision before the upgrade. A
  patch release holds only fixes ([ROADMAP.md](../../ROADMAP.md), *Releases
  are a train*); a new field is a feature and comes in a minor, so nothing an
  object holds is lost:

  ```bash
  helm -n thopus-system history thopus
  helm -n thopus-system rollback thopus     # or: rollback thopus REVISION
  ```

  Run the old release's `install.sh` afterwards, from a clone at its tag, to
  check it.
- **Across a minor** (0.34.0 back to 0.33.1), restore. A newer minor may add
  fields; going back to an older schema drops them from each object as it is
  next written. Make a new cluster, install the old release on it, and
  restore the backup taken before the upgrade (step 1). Work since the backup
  is lost, apart from what you back up again and bring over by hand, so go
  back soon or not at all.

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
   TLS: the session cookie is `Secure`, so sign-in needs `https`. Or let the
   chart make it: `ui.ingress.enabled: true` with `ui.ingress.host` (and
   `className`, `annotations`, `tlsSecretName` as for Gitea's below) in place
   of `allowedHosts` ([a production install](dedicated.md)).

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

## Model keys from the UI

With OIDC sign-in on (above), the people you name set the agents' model key
from the UI, so the key never passes through whoever runs the cluster. It is
write-only: the UI shows whether each key is set, when and by whom, and takes
a new value; nobody can read one back through it.

1. List the Secrets and the groups. `ui.credentials` names Secrets in the
   release namespace, by default `[claude-credentials]`, the Secret
   `agents.credentialsSecret` names and the model proxy reads:

   ```yaml
   ui:
     credentials: [claude-credentials]
     auth:
       oidc:
         # ...the settings above
         credentialGroups: [factory-admins]   # may set the keys
   ```

2. Upgrade. The UI makes each missing Secret, empty; until a key is set the
   model proxy answers 503 and the agents get no answer from the model. A
   Secret you made with `kubectl` stays as it is.

3. Set the key. In **Agents & models**, tab **Model keys**, sign in, pick the
   key (`CLAUDE_CODE_OAUTH_TOKEN` from `claude setup-token`, or
   `ANTHROPIC_API_KEY`) and paste the value. The kubelet updates the model
   proxy's volume within a minute or so, and the proxy reads the key on its
   next request: the agents run on it with no restart. Setting a key replaces
   that key only; the Secret's other keys stay.

What the chart grants:

- ClusterRole `thopus-ui-credentials`: `patch` on the listed Secrets only,
  bound with a RoleBinding in the release namespace alone to
  `credentialGroups` (prefixed as the ID token's groups are). Never `get`:
  a person can't read the key back with `kubectl` either. Grant anyone else
  with your own RoleBinding in the release namespace.
- Role `thopus-ui-credentials-keeper`, the UI's ServiceAccount's: `create` on
  Secrets in the release namespace (RBAC can't narrow `create` by name) and
  `get` on the listed ones. The UI asks the API for their metadata only, and
  learns which keys are set and when from `managedFields`, never from the
  data. The ServiceAccount could read them; it can already impersonate
  anyone (above), so this adds no reach.

Without OIDC there is no tab, and the Secret is made with `kubectl` as the
guide says. Empty `ui.credentials` turns the tab off with OIDC on.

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

## Single sign-on

People sign in to the UI and to the chart's Gitea at one OpenID Connect
issuer, yours, with one account: who reads an issue or reviews a pull
request in Gitea needs no Gitea password, and taking someone out at the
issuer takes them out of both (#613). The UI and Gitea are two clients at
the issuer, each with its own redirect URL and secret, so taking one away
leaves the other.

1. Register two clients at the issuer, with these redirect URLs:

   | Client | Redirect URL |
   | --- | --- |
   | the UI | `https://factory.example.com/ui/callback` |
   | Gitea | `https://git.example.com/user/oauth2/sso/callback` (`sso` is `gitea.auth.oidc.name`) |

   Keep each client secret in a Secret: the UI's in the release namespace
   ([UI actions behind an Ingress](#ui-actions-behind-an-ingress)), Gitea's
   in Gitea's:

   ```bash
   kubectl -n gitea create secret generic thopus-gitea-oidc \
     --from-file=client-secret=./gitea-client-secret   # a file holding the secret, mode 0600
   ```

2. Set the values beside `ui.auth.oidc` and upgrade. Gitea needs its
   address outside the cluster ([Gitea outside the cluster](#gitea-outside-the-cluster)),
   where the issuer sends people back:

   ```yaml
   gitea:
     externalURL: https://git.example.com
     auth:
       oidc:
         issuerURL: https://dex.example.com     # the UI's issuer, exactly as its ID tokens name it
         clientID: thopus-gitea                 # Gitea's own client, not the UI's
         existingSecret: thopus-gitea-oidc
         scopes: [openid, email, profile, groups]
         groupsClaim: groups
         groupTeamMap:                          # group: {organization: [team, ...]}
           factory-actors:
             webshop: [builders]
         adminGroup: factory-admins             # optional: these people are Gitea admins
   ```

3. Sign in. Gitea's sign-in page shows **Sign in with sso**. A person signs
   up on their first sign-in, named after the part of their email before
   the `@` (set `gitea.config.GITEA__oauth2_client__USERNAME` to
   `preferred_username` or `nickname` for another claim), and joins the
   teams their groups map to; one taken out of a group leaves its teams at
   their next sign-in.

What the chart does with it:

- **Gitea's pod adds the sign-in** on every start, with Gitea's own CLI
  (`dist/chart/files/gitea-oidc.sh`), since Gitea has no API for it, or
  updates it to the values. The issuer must answer when Gitea first starts
  with it: a wrong issuer stops Gitea's pod, with the reason in its `setup`
  container's log. Later, an issuer that doesn't answer leaves the sign-in
  as it was and Gitea starts.
- **Password sign-up is off.** People are signed up through the issuer
  only. The admin, the agents' bot users and accounts made before keep
  their passwords and tokens.
- **The seed makes the teams** `groupTeamMap` names that are missing, with
  write on every repository of the organization (code, issues, pull
  requests); it never changes a team that exists, `Owners` among them. The
  organization must exist: one of `gitea.projects`, or `templates`.
- **A new client secret** takes a restart of Gitea:
  `kubectl -n gitea rollout restart deployment/gitea`.
- **Unset again**, password sign-up is off as before, and the sign-in stays
  in Gitea until an admin deletes it (*Site Administration*,
  *Authentication Sources*).
- **Someone taken out at the issuer** can't sign in again, but a Gitea
  session they hold lasts until it expires: prohibit
  their sign-in in Gitea's *Site Administration* to end it at once.

The issuers differ in the groups claim and the scopes. Set the same groups
in the UI's `actionGroups` and Gitea's `groupTeamMap`:

- **Keycloak.** The issuer is `https://keycloak.example.com/realms/<realm>`.
  Add a client scope `groups` with a *Group Membership* mapper (token claim
  name `groups`, *Full group path* off) and make it an optional scope of
  both clients; ask for `[openid, email, profile, groups]`. The redirect
  URLs go in each client's *Valid redirect URIs*.
- **Okta.** The issuer is your authorization server,
  `https://<org>.okta.com/oauth2/default`. Add a `groups` claim to it (a
  filter such as *Matches regex* `.*`, in the ID token) and ask for
  `[openid, email, profile, groups]`. The redirect URLs are each app
  integration's *Sign-in redirect URIs*.
- **Microsoft Entra ID.** The issuer is
  `https://login.microsoftonline.com/<tenant-id>/v2.0`; ask for
  `[openid, email, profile]`. In each app registration's *Token
  configuration*, add the optional `email` claim and a groups claim: the
  `groups` claim holds the groups' object IDs, so the IDs are what
  `groupTeamMap`, `adminGroup` and `actionGroups` name. Or give the app
  roles and set `groupsClaim: roles`. The redirect URLs are each app
  registration's *Web* redirect URIs.
- **Google Workspace.** The issuer is `https://accounts.google.com`; ask
  for `[openid, email, profile]`. Google's ID tokens carry no groups: grant
  people one by one (a RoleBinding for the UI, team membership in Gitea),
  or put an issuer that reads Google's groups in front (Dex's Google
  connector, Keycloak). The redirect URLs are each OAuth client's
  *Authorized redirect URIs*.

Check the customer's issuer by hand on their install: a person signs in to
the UI and Gitea, their group grants the UI's actions and the Gitea team,
and taking them out at the issuer keeps them out. The tests run both
sign-ins against a fake issuer only (`ui/test/decide.e2e.mjs`,
`test/gitea`).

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
server (`gitea dump` and a restore do, as *Backup and restore* below).

With `manager.replicas` above 1, only the leader listens on
`gitEvents.port`, while the Service sends to every replica: a delivery that
reaches the standby is refused. Polling is the factory's contract, so a
missed Git event only makes a wait longer; an alert sender that retries
(Alertmanager does) delivers on a later try.

## Backup and restore

Two scripts in [`deploy/dedicated/`](../../deploy/dedicated/) back an install
up while it runs and bring it back on a new cluster. They are for every
install, not only a dedicated one, and need `kubectl` and `jq`:

```bash
deploy/dedicated/backup.sh --to backups/$(date +%F)
# ... a new cluster, the same release installed on it, its Secrets made again ...
deploy/dedicated/restore.sh --from backups/2026-12-09
```

Both take `--namespace` (the release's, `thopus-system` by default),
`--gitea-namespace` (`gitea`) and `--context`. Where a backup is copied
(a bucket, another machine) and how often one runs (a CronJob, a timer) are
yours: the scripts write to a directory and stop there.

**What a backup keeps:**

- **The chart's Gitea:** `gitea dump`, taken from the running pod, holds the
  repositories, issues, pull requests, packages, images, attachments and the
  database, SQLite or a server's. A Git host outside the cluster
  (`gitea.enabled: false`) is backed up where it runs, and a backup has no
  dump then.
- **The factory's objects:** every `factory.thopus.io` object, spec and
  status, without `uid`, `resourceVersion` and `ownerReferences`; the
  operator sets those again. Their namespaces, with their labels.
- **The Secrets' names, never their data:** `secrets-named.tsv` lists each
  Secret an object names and where, `secrets-present.tsv` those in the
  install's namespaces.

**What comes back from elsewhere:** the Secrets. Make them again on the new
cluster from where they came from, before the restore: the clients'
secrets of single sign-on (*Single sign-on* above), a GitHub App's key, a
database password, and the model key (`claude-credentials`), or have
someone set it again in the UI after the restore when the UI takes it
(*Model keys from the UI* above). The Gitea tokens are not among them: they
come back with Gitea's database, and the restore runs the seed again, which
gives each project's `gitea-credentials` a token the restored Gitea knows.

**What a restore does,** onto a new install of the same release, made with
the same values file by `deploy/dedicated/install.sh` ([A production install
for one team](dedicated.md)) or as [the guide](../getting-started.md)
installs the chart:

1. It refuses, before it changes anything, a kind it has no place for and an
   install that already holds Units (`--force` runs it again after a failed
   run).
2. It scales the operator to zero. A Unit is scaffolded once, and one the
   operator saw without its status would be scaffolded a second time over
   its own repository.
3. It stops Gitea, loads the dump onto Gitea's volume from a pod of Gitea's
   image, starts Gitea, and runs the seed again. With a database server
   (`gitea.database`) it stops after the files: load `gitea-db.sql` from the
   dump into the empty database with your server's client, then run it
   again with `--force --gitea-db-loaded`.
4. It applies the objects, parents first (the Project; the catalog, Agents
   and GitProviders; Problems; Units; Crews and Sessions; Tasks), each
   followed by its status through the status subresource.
5. It scales the operator back. The operator sets the ownerReferences again;
   a Unit restored with its status opens no repository and pushes nothing; a
   Task that was running when the backup was taken runs its round again in
   a new sandbox, without spending a round.

It ends by naming each Secret the objects name and the cluster lacks; a
GitProvider or an Agent waits for its Secret, and the rest carries on.

**How long it takes:** the dump's size over the network, twice (out of the
old Gitea, into the new one), and a few seconds per hundred objects. Gitea
and the operator are stopped meanwhile; the UI shows the restored objects as
they arrive.

**Try one** before you need it: back up, make a new cluster, install the
same release, make the Secrets, restore, and check that a Crew takes an issue
to a merged change. `make test-backup-gitea` runs the Gitea half on your
machine, against a local Gitea, with no cluster.

**Not covered yet:** the chart's chat homeserver (`chat.homeserver`). Both
scripts refuse an install that runs it, naming its StatefulSet; a Chat on a
homeserver outside the cluster is restored like any object. An upgrade
across an API break isn't a whole restore either: the objects of one version
don't apply to the next, and the break's notes (*Across an API break* above)
say what to bring over.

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
