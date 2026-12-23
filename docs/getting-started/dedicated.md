# A production install for one team

Install thopus for a team that relies on it: the UI and Gitea behind TLS, sign-in
at your own provider, two operators, and storage that survives a node.

"Production" here means that the factory itself is in earnest use. It still gets
**a cluster of its own**, not the one that runs your production services
([why](../install/requirements.md#what-the-factory-trusts)).

It is the same chart as in [Install with Helm](../getting-started.md), with a few
choices changed and some values that only you can give.
[deploy/dedicated/](../../deploy/dedicated) holds both:

| File | What it holds |
| --- | --- |
| [values.yaml](../../deploy/dedicated/values.yaml) | the profile: the settings every production install for one team shares. Change it only to change them for every install. |
| [customer.example.yaml](../../deploy/dedicated/customer.example.yaml) | the values one install differs in: its hosts, its sign-in, its storage, its projects. Copy it and fill in your own. |

Neither file holds a Secret's data, only the names of Secrets you make in the
cluster before the install, so your copy of the customer's file can sit in
Git. "The customer" on this page is the team that will use the install: yours,
if you install it for yourselves. The profile names no cloud: a choice that only
one cloud has (a StorageClass, an Ingress controller's annotations, a load
balancer) goes in the customer's file.

## What the profile sets

- **The UI behind an Ingress with TLS** (`ui.ingress`), at the customer's
  host. TLS always: the sign-in's session cookie is `Secure`.
- **Sign-in at the customer's OpenID Connect provider, and the UI's actions
  on** (`ui.auth.oidc`, `ui.actions.enabled`): every write the UI makes is
  made as the person signed in, so the cluster's RBAC decides
  ([Let people act in the UI](../operate/access.md#let-people-act-in-the-ui)).
  The UI stays one pod: a pod keeps its sign-ins in its memory, and the chart
  refuses more with sign-in on.
- **Gitea behind an Ingress with TLS** (`gitea.ingress`), at
  `gitea.externalURL` ([Give Gitea an address](../operate/gitea.md)),
  on a 50 GiB volume.
- **Single sign-on for Gitea at the same provider** (`gitea.auth.oidc`), as
  a client of its own: people sign in to the UI and Gitea with one account,
  are signed up in Gitea on first sign-in and join the teams their groups
  map to, and nobody signs up with a password
  ([Sign in to Gitea with the same account](../operate/access.md#sign-in-to-gitea-with-the-same-account)).
- **Two operators spread over nodes** (`manager.replicas: 2` and a topology
  spread): one leads, the other takes over within a minute when its node goes
  away ([When a node goes away](../operate/node-loss.md)).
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

**A Git host other than the chart's Gitea**, such as GitHub or GitLab: set
`gitea.enabled: false` and the GitProviders in `gitProviders`
([GitHub](../github.md), [GitLab](../guides/gitlab.md)), and give your own
`requiredValues`, the profile's list without its `gitea.` entries:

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

You need:

- a cluster that meets the [requirements](../install/requirements.md), with
  nodes enough for the work, an Ingress controller and a network StorageClass;
- DNS records for the two hosts, and certificates for them;
- two clients at your sign-in provider
  ([how each provider does it](../operate/access.md#providers));
- `kubectl`, `helm`, `curl` and `git`; for the backup before an upgrade, also `jq`
  and bash 4 or later.

Clone this repository at the release's tag, so that the profile and the chart are
the same release's, and copy the example of the customer's file:

```bash
VERSION=0.33.2
git clone --branch "v$VERSION" https://github.com/JairJosafath/thopus
cd thopus
cp deploy/dedicated/customer.example.yaml customer.yaml
```

Fill in `customer.yaml`. Then one command installs, and the same command upgrades:

```bash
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
   ui.auth.oidc.existingSecret`. Make them, each from a file
   that only you can read (mode 0600), then run it again:

   ```bash
   kubectl -n thopus-system create secret generic thopus-ui-oidc \
     --from-file=client-secret=./client-secret
   kubectl -n gitea create secret generic thopus-gitea-oidc \
     --from-file=client-secret=./gitea-client-secret
   ```

   The chart lists them in ConfigMap `thopus-install-needs`: the UI's and
   Gitea's client secrets, a TLS Secret no cert-manager annotation makes, the
   agents' key `claude-credentials` unless the UI takes it
   (`ui.credentials`), Gitea's database password, pull secrets, and each
   GitProvider's Secret.
5. **Agent Sandbox**, the version and patch of [Install with
   Helm](../getting-started.md#1-install-the-factory), once: an annotation on its
   namespace says which version the script applied.
6. **The release:** `helm upgrade --install` with the profile, then your
   file, and `--wait`. Never `--reuse-values`: your file in Git is what the
   install is.
7. **The check:** the Deployments available; each GitProvider has read its
   login on its host and has its agents' access (`AgentAccess`); and the UI's
   and Gitea's addresses answer. It ends 1 naming what failed, with the
   release installed.

**See that it worked.** The script's check passed. Then sign in yourself:
`https://<ui.ingress.host>/` and Gitea's **Sign in with sso** both take you to
your provider
([a check to do with your own provider](../operate/access.md#check-it-with-your-own-provider)).

**Give the agents their credential.** The script doesn't ask for it, because with
sign-in on, the UI can take it. Do one of these, or no agent gets an answer from
its model:

- name the people who may set it, in `ui.auth.oidc.credentialGroups` of your
  file, run the script again, and let one of them
  [set it in the UI](../operate/access.md#set-model-keys-from-the-ui). The example
  file names nobody;
- or [store it with `kubectl`](../install/credentials.md).

**To undo the install,** see [Uninstall](../install/uninstall.md).

`--dry-run` prints what it would run against the cluster and runs none of
it:

```bash
deploy/dedicated/install.sh -f deploy/dedicated/customer.example.yaml --dry-run
```

`THOPUS_NAMESPACE` changes the release's namespace and `THOPUS_REGISTRY`
where the chart comes from; `--help` lists the rest.

**By hand**, the same install is section 1 of [Install with
Helm](../getting-started.md#1-install-the-factory) for Agent Sandbox and the
namespaces, the Secrets above, then the release with the profile first:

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

An upgrade is the install's command with the new release, after a backup. Set
`VERSION` to the new release, as in [Know your two
versions](../install/upgrade.md#know-your-two-versions):

```bash
git fetch --tags && git checkout "v$VERSION"
deploy/dedicated/backup.sh --to "backups/before-$VERSION"
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

The script reads your file again, and never the values that Helm holds. Before it
changes anything, it refuses a release across an API break and one older than the
one installed. [Upgrade and roll back](../install/upgrade.md) says what happens to
running Tasks, and how to go back.

## Backup and restore

`deploy/dedicated/backup.sh` copies the install while it runs, and `restore.sh`
brings it back on a new cluster: [Back up and restore](../operate/backup.md).

## What it costs

The bill of the account that the cluster runs in, and your model provider's.
[See what the install costs](../operate/cost.md) reports what drives both.

## Next

- [Your first app](first-app.md), or [an idea in plain words](problems.md).
- [Operate the factory](operations.md): a page for each task.
