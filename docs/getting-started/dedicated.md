# A production install for one team

The [guide](../getting-started.md)'s install is the quickstart's: one node,
no Ingress, the UI over port-forward. A team that runs thopus for real needs
the same chart with a few choices changed, and some values only that team can
give. [deploy/dedicated/](../../deploy/dedicated) holds both:

| File | What it holds |
| --- | --- |
| [values.yaml](../../deploy/dedicated/values.yaml) | the profile: the settings every production install for one team shares. Change it only to change them for every install. |
| [customer.example.yaml](../../deploy/dedicated/customer.example.yaml) | the values one install differs in: its hosts, its sign-in, its storage, its projects. Copy it and fill in your own. |

Neither file holds a Secret's data, only the names of Secrets you make in the
cluster before the install, so your copy of the customer's file can sit in
Git. The profile names no cloud: a choice that only one cloud has (a
StorageClass, an Ingress controller's annotations, a load balancer) goes in
the customer's file.

This is how the hosted service installs a customer's cluster
([hosted-dedicated.md](../plans/hosted-dedicated.md)), and it is open: any
team can install its own factory this way.

## What the profile sets

- **The UI behind an Ingress with TLS** (`ui.ingress`), at the customer's
  host. TLS always: the sign-in's session cookie is `Secure`.
- **Sign-in at the customer's OpenID Connect provider, and the UI's actions
  on** (`ui.auth.oidc`, `ui.actions.enabled`): every write the UI makes is
  made as the person signed in, so the cluster's RBAC decides
  ([UI actions behind an Ingress](operations.md#ui-actions-behind-an-ingress)).
  The UI stays one pod: a pod keeps its sign-ins in its memory, and the chart
  refuses more with sign-in on.
- **Gitea behind an Ingress with TLS** (`gitea.ingress`), at
  `gitea.externalURL` ([Gitea outside the cluster](operations.md#gitea-outside-the-cluster)),
  on a 50 GiB volume.
- **Single sign-on for Gitea at the same provider** (`gitea.auth.oidc`), as
  a client of its own: people sign in to the UI and Gitea with one account,
  are signed up in Gitea on first sign-in and join the teams their groups
  map to, and nobody signs up with a password
  ([Single sign-on](operations.md#single-sign-on)).
- **Two operators spread over nodes** (`manager.replicas: 2` and a topology
  spread): one leads, the other takes over within a minute when its node goes
  away ([When a node goes away](operations.md#when-a-node-goes-away)).
- **Gitea's namespace made before the install** (`gitea.createNamespace:
  false`), so the Secret of Gitea's client is in it when Gitea first starts.
- **What only you can give, required** (`requiredValues`): the chart refuses
  the install, naming each value, while one is empty. Without them the
  profile would install a UI nobody can reach and volumes on a class that
  loses its data with a node.

## The values you give

Each is in [customer.example.yaml](../../deploy/dedicated/customer.example.yaml);
the ones the chart requires are marked.

| Value | What it is |
| --- | --- |
| `ui.ingress.host` (required) | The host name the customer's people open the UI at, such as `factory.example.com`. Its DNS record points at the cluster's Ingress controller. |
| `ui.ingress.className` | The cluster's IngressClass; empty, its default class. |
| `ui.ingress.tlsSecretName`, `ui.ingress.annotations` | The certificate: a `kubernetes.io/tls` Secret you make, or cert-manager's through its annotation. Empty, the controller's default certificate. |
| `ui.auth.oidc.issuerURL` (required) | The customer's OpenID Connect provider, `https`, exactly as its ID tokens name it. |
| `ui.auth.oidc.clientID` (required) | The UI's client at that provider, registered with the redirect URL `https://<ui.ingress.host>/ui/callback`. Its secret goes in Secret `thopus-ui-oidc` (below). |
| `ui.auth.oidc.scopes` | `openid`, `email` and `profile` by default; add `groups` where the provider needs that scope to send the groups claim. |
| `ui.auth.oidc.actionGroups` (required) | The provider's groups whose people may take every action in the UI. Grant others with your own RoleBindings. |
| `gitea.externalURL` (required) | Where the customer's people and CI reach Gitea, `https://` and a host, such as `https://git.example.com`. |
| `gitea.auth.oidc.issuerURL` (required) | The same provider as the UI's. |
| `gitea.auth.oidc.clientID` (required) | Gitea's own client at that provider, not the UI's, registered with the redirect URL `https://<gitea.externalURL's host>/user/oauth2/sso/callback`. Its secret goes in Secret `thopus-gitea-oidc` in namespace `gitea` (below). |
| `gitea.auth.oidc.scopes`, `.groupsClaim` | As for the UI; `groups` is the claim by default. |
| `gitea.auth.oidc.groupTeamMap` | The provider's groups and the teams their people join, `{group: {organization: [team, ...]}}`, an organization being one of `gitea.projects`. The seed makes a team that is missing, with write on the organization's repositories. |
| `gitea.ingress.className`, `.tlsSecretName`, `.annotations` | As for the UI. Lift the controller's body size limit: an image push sends hundreds of MB in one request. |
| `gitea.persistence.storageClassName` (required) | A network StorageClass of the cluster (a cloud's block storage, Longhorn, Ceph) for Gitea's volume: every repository, package, image and CI log. A node-local class loses them with the node. |
| `gitea.projects` (required) | The customer's projects: for each, a namespace, a Gitea organization and a GitProvider. |
| `checkpointStorageClass` (required) | The StorageClass of the agent sandboxes' checkpoint volumes, a network class too, so an interrupted run resumes on another node. |

Any other value of [the chart](../../dist/chart/values.yaml) goes in the
same file, such as `gitea.database` for a database server of your own, or
`goCache.storageClass` for a `ReadWriteMany` class.

**A Git host other than the chart's Gitea**, such as GitHub: set
`gitea.enabled: false` and the GitProviders in `gitProviders`
([github.md](../github.md)), and give your own `requiredValues`, the
profile's list without its `gitea.` entries:

```yaml
gitea:
  enabled: false
requiredValues:
  - ui.ingress.host
  - ui.auth.oidc.issuerURL
  - ui.auth.oidc.clientID
  - ui.auth.oidc.actionGroups
  - checkpointStorageClass
```

## The install

You need what the [guide](../getting-started.md) needs, on a cluster with
nodes enough for the work, an Ingress controller and a network StorageClass,
and DNS records for the two hosts; and `kubectl`, `helm` and `curl`.

From a clone of this repository at the release's tag, so the profile and the
chart are the same release's, one command installs, and the same command
upgrades:

```bash
VERSION=0.33.1
git checkout "v$VERSION"
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

[install.sh](../../deploy/dedicated/install.sh) runs these steps, each safe to
run again; a second run with the same file changes nothing:

1. **The render and the cluster.** It renders the chart with the profile and
   your file, offline, so a value you left empty is refused by name before
   anything changes; then it prints the cluster it will change (the current
   kubeconfig context, or `--context NAME`).
2. **The version.** It refuses a version across an API break from the one
   installed, with the break's reason from
   [breaks.txt](../../test/compat/breaks.txt), and one below it (going back is
   `helm rollback` or a restore), before it changes anything.
3. **The namespaces** the release and Gitea go in (the profile sets
   `gitea.createNamespace: false`, so Gitea's Secrets can be there first).
4. **The Secrets your values name**, each asked for by name alone; it never
   reads a value. It refuses the install naming each one missing and the
   value that names it, such as `thopus-system/thopus-ui-oidc, named by
   ui.auth.oidc.existingSecret`. Make them, then run it again:

   ```bash
   kubectl -n thopus-system create secret generic thopus-ui-oidc \
     --from-file=client-secret=./client-secret         # the UI client's secret, a file of mode 0600
   kubectl -n gitea create secret generic thopus-gitea-oidc \
     --from-file=client-secret=./gitea-client-secret   # Gitea's client's secret
   ```

   The chart lists them in ConfigMap `thopus-install-needs`: the UI's and
   Gitea's client secrets, a TLS Secret no cert-manager annotation makes, the
   agents' key `claude-credentials` unless the UI takes it
   (`ui.credentials`), Gitea's database password, pull secrets, and each
   GitProvider's Secret.
5. **Agent Sandbox**, the guide's pinned version with its patch, once: an
   annotation on its namespace says which version the script applied.
6. **The release:** `helm upgrade --install` with the profile, then your
   file, and `--wait`. Never `--reuse-values`: your file in Git is what the
   install is.
7. **The check:** the Deployments available; each GitProvider has read its
   login on its host and has its agents' access (`AgentAccess`); and the UI's
   and Gitea's addresses answer. It ends 1 naming what failed, with the
   release installed. Then sign in yourself: `https://<ui.ingress.host>/`
   and Gitea's **Sign in with sso** both take you to your provider.

`--dry-run` prints what it would run against the cluster and runs none of
it:

```bash
deploy/dedicated/install.sh -f deploy/dedicated/customer.example.yaml --dry-run
```

`THOPUS_NAMESPACE` changes the release's namespace and `THOPUS_REGISTRY`
where the chart comes from; `--help` lists the rest.

**By hand**, the same install is the guide's
[section 1](../getting-started.md#1-install-the-factory) for Agent Sandbox and
the namespaces, the Secrets above, then the release with the profile first:

```bash
helm upgrade --install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --wait --timeout 10m \
  -f deploy/dedicated/values.yaml -f customer.yaml
```

To see what the install would make without a cluster:

```bash
helm template thopus dist/chart -n thopus-system \
  -f deploy/dedicated/values.yaml -f customer.yaml
```

## Upgrading

An upgrade is the install's command with the new release, after a backup,
then its check:

```bash
git checkout "v$VERSION"
deploy/dedicated/backup.sh --to backups/before-$VERSION
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

Your file in Git is what the install is, so the upgrade reads it again and
never reuses the values Helm holds. `install.sh` refuses, before it changes
anything, a release across an API break, with the line from
[breaks.txt](../../test/compat/breaks.txt) that names the break, why, and its
notes; and a release below the one installed. [Operations,
Upgrading](operations.md#upgrading) says what carries on while Tasks run,
what to do [across an API break](operations.md#across-an-api-break) (a new
cluster, and the work brought over as the break's notes say), and how to
[go back](operations.md#going-back) (`helm rollback` within a minor, a
restore across one).

## Backup and restore

`deploy/dedicated/backup.sh --to DIR` backs the install up while it runs,
and `deploy/dedicated/restore.sh --from DIR` brings it back on a new cluster
with the same release installed and its Secrets made again. The same scripts
serve every install: [Operations, Backup and
restore](operations.md#backup-and-restore) says what is kept, what comes
back from elsewhere and how to try one.

## What it costs

The cost is the bill of the account the cluster runs in. What drives it,
over a period, is `thopus-session report --usage`, and with
`--prices` and your own prices
([deploy/dedicated/prices.example.yaml](../../deploy/dedicated/prices.example.yaml)
shows the form, with made-up numbers) a month's estimate to set beside the
bill: [What the install used, for its cost](operations.md#what-the-install-used-for-its-cost).
