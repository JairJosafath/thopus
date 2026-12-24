# A production install for one team

Install thopus for a team that relies on it: the web UI at a host name such as
`factory.example.com` and Gitea at `git.example.com`, both behind TLS, one account
of yours for both, two operators, and data that survives a lost node. One command
does it, from one file of your own, and the same command upgrades it later.

> **Status:** the scripts and the chart are tested with a faked cluster, and sign-in
> with a stand-in provider, not yet with a real one.
> [What the levels mean](../reference/status.md)

"Production" means that the factory itself is in daily use. It still gets
**a cluster of its own**, not the one that runs your production services
([why](../install/requirements.md#what-the-factory-trusts)).

## What you need

- A cluster that meets the [requirements](../install/requirements.md), with an
  Ingress controller and a **network** StorageClass: a cloud's block storage,
  Longhorn or Ceph. A class that keeps data on the node loses it with the node. The
  two operators run on two nodes where there are two.
- Two host names, one for the UI and one for Gitea, with DNS records that point at
  the Ingress controller, and certificates for them.
- The right to register clients at your OpenID Connect provider, such as Keycloak,
  Okta or Entra ID.
- `kubectl`, `helm`, `curl` and `git`; for the backup before an upgrade also `jq`
  and bash 4 or later.

## Decide before you install

These choices are hard to take back once the factory has made repositories:

| Decision | Our advice | Can you change it later? | Page |
| --- | --- | --- | --- |
| Which cluster | One for the factory alone | No. You move by restoring a backup on another cluster | [What you trust](../install/requirements.md#what-the-factory-trusts) |
| Host names of the UI and Gitea | Names of your own domain, which you can point at a new cluster | Yes, but every clone and both sign-in clients name them | [Configure Gitea](../operate/gitea.md#set-the-address) |
| Git host | The Gitea of the chart, unless your team reviews on GitHub or GitLab today | For new apps. A Unit (one app or service) stays on the host it was made on | [Choose a Git host](../guides/git-hosts.md) |
| Size of Gitea's volume | 50 GiB, as the profile sets | Only if your StorageClass can make a volume larger | [Requirements](../install/requirements.md) |
| Class of Gitea's volume | A network class | Only with a backup and a new install | [When a node goes away](../operate/node-loss.md) |
| Gitea's database | SQLite on that volume, or a server of yours (`gitea.database`) if you run one | No. The chart doesn't move the data | [When a node goes away](../operate/node-loss.md) |
| One repository for a Problem (a described app), or one for each Unit | On v0.33.0 to v0.33.2 one for each: `spec.layout: multirepo` of the Project | For new Units. Changing the setting moves no Unit that exists, and one that shares a repository with others can't move out to its own | [Build your first app](problems.md#on-v0332-or-older) |
| Idea, or written by hand | An idea, so that a planner makes the Units | No. A Problem is one or the other for good | [Build your first app](problems.md) |

## The install

Clone the repository at the release's tag, so that the profile and the chart are
the same release's:

```bash
VERSION=0.33.2
git clone --branch "v$VERSION" https://github.com/JairJosafath/thopus
cd thopus
cp deploy/dedicated/customer.example.yaml customer.yaml
```

### 1. Register two clients at your provider

[Providers](../operate/access.md#providers) says what each provider calls them.

| Client | Redirect URL |
| --- | --- |
| the UI | `https://factory.example.com/ui/callback` |
| Gitea | `https://git.example.com/user/oauth2/sso/callback` |

### 2. Fill in your file

`customer.yaml` holds what differs from one install to the next. It has no Secret's
data, only the names of Secrets, so keep it in Git. Below is the example that you
copied, without its comments: change the hosts, the provider, the groups, the
class and the projects to yours. [The values you
give](#the-values-you-give) says what each one is.

```yaml {filename="customer.yaml"}
ui:
  ingress:
    host: factory.example.com
    className: nginx
    tlsSecretName: thopus-ui-tls
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt
  auth:
    oidc:
      issuerURL: https://login.example.com
      clientID: thopus-ui
      scopes: [openid, email, profile, groups]
      actionGroups: [factory-actors]
gitea:
  externalURL: https://git.example.com
  ingress:
    className: nginx
    tlsSecretName: gitea-tls
    annotations:
      cert-manager.io/cluster-issuer: letsencrypt
      nginx.ingress.kubernetes.io/proxy-body-size: "0"
  auth:
    oidc:
      issuerURL: https://login.example.com
      clientID: thopus-gitea
      scopes: [openid, email, profile, groups]
      groupTeamMap:
        factory-actors:
          webshop: [builders]
  persistence:
    storageClassName: network-block
  projects:
    - webshop
checkpointStorageClass: network-block
```

To let people set the model key in the UI, also add their group:
`credentialGroups: [factory-admins]` under `ui.auth.oidc`. The example names nobody.

### 3. Make the Secrets

Put each client's secret in a file that only you can read (mode 0600), with no line
break after it: sign-in sends the file's content as it is. Make the namespaces and the
Secrets from them:

```bash
kubectl create namespace thopus-system
kubectl create namespace gitea
kubectl -n thopus-system create secret generic thopus-ui-oidc \
  --from-file=client-secret=./client-secret
kubectl -n gitea create secret generic thopus-gitea-oidc \
  --from-file=client-secret=./gitea-client-secret
```

Without cert-manager, make the two TLS Secrets of your file as well. A database
password, a pull secret or the Secret of another Git host is made in the same way,
if your file names one.

### 4. Install

```bash
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

It checks your values and the versions before it changes anything, and your Secrets
before it installs. With a Secret not made, it stops like this (example output, cut):

```console
==> The Secrets your values name
install: make these Secrets before the install (...), then run this again:
  thopus-system/thopus-ui-oidc, named by ui.auth.oidc.existingSecret
  gitea/thopus-gitea-oidc, named by gitea.auth.oidc.existingSecret
```

Fix what it names and run it again: every step is safe to repeat. To see
the commands first, add `--dry-run`, which prints them and runs none.
[What the script does](#what-the-script-does) has the steps, and how to take them
by hand.

### 5. Give the agents their credential

The script doesn't ask for it, because with sign-in on the UI can take it. Until
you do one of these, no agent gets an answer from its model:

- let someone of a group in `ui.auth.oidc.credentialGroups`
  [set it in the UI](../operate/access.md#set-model-keys-from-the-ui). If your file names
  no group there yet, add one and run the script again first;
- or [store it with `kubectl`](../install/credentials.md).

**Before the first Problem on v0.33.0 to v0.33.2,** set each project to
[a repository for each Unit](problems.md#on-v0332-or-older). In a shared one, a Unit in
TypeScript, Python or on AWS fails its first check.

## See that it worked

The script ends with its own check: every Deployment is available, each GitProvider
can log in to its host and give agents access, and both addresses answer. The last
lines are these (example output, cut):

```console
==> The check
Every GitProvider has its login and its agents' access.
https://factory.example.com/ answers (200).
https://git.example.com/ answers (200).

thopus 0.33.2 is installed and answers. ...
```

It exits with 1 and names what failed otherwise, with the release installed.

Then sign in yourself: **Sign in** in the UI, and **Sign in with sso** in Gitea, both
take you to your provider. No test does this with a real provider, so go through
[the check by hand](../operate/access.md#check-it-with-your-own-provider) once, with
someone who may act and someone who may not.

## Upgrade it, or undo it

An upgrade is the install's command at the new release, after a backup. Set
`VERSION` to the new release, as in [Know your two
versions](../install/upgrade.md#know-your-two-versions):

```bash
git fetch --tags && git checkout "v$VERSION"
deploy/dedicated/backup.sh --to "backups/before-$VERSION"
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

The script reads your file again, and never the values that Helm holds. It refuses
a release across an API break, and one older than the one installed. [Upgrade and
roll back](../install/upgrade.md) says what happens to running Tasks, and how to go
back. To take thopus off the cluster, see [Uninstall](../install/uninstall.md).

## What the profile sets

Your file comes on top of the
[profile](../../deploy/dedicated/values.yaml), the settings that every production
install shares. It names no cloud: what only one cloud has, such as a StorageClass
or an Ingress controller's annotations, goes in your file.

| It sets | So that |
| --- | --- |
| `ui.ingress` on, always with TLS | People open the UI at your host. The sign-in's session cookie works over `https` only. |
| `ui.auth.oidc`, `ui.actions.enabled: true` | Every write the UI makes is made as the person signed in, so the cluster's own permissions decide ([Let people act in the UI](../operate/access.md#let-people-act-in-the-ui)). The UI stays one pod, because it keeps its sign-ins in memory; the chart refuses more. |
| `gitea.ingress` on, `gitea.auth.oidc` | People sign in to Gitea with the same account, are signed up the first time and join the teams of their groups. Nobody signs up with a password ([Sign in to Gitea](../operate/access.md#sign-in-to-gitea-with-the-same-account)). |
| `gitea.persistence.size: 50Gi` | Gitea has room for a team's repositories, packages, images and CI logs. |
| `manager.replicas: 2`, spread over nodes | One operator leads, and the other takes over within a minute when its node goes away. Gitea stays one pod, which starts again on another node ([When a node goes away](../operate/node-loss.md)). |
| `gitea.createNamespace: false` | The Secret of Gitea's client is there when Gitea first starts. |
| `requiredValues` | The chart refuses the install, naming each value, while one that only you can give is empty. |

## The values you give

| Value | What it is |
| --- | --- |
| `ui.ingress.host` (required) | The UI's host name. |
| `ui.ingress.className`, `gitea.ingress.className` | The cluster's IngressClass; empty, its default class. |
| `ui.ingress.tlsSecretName`, `gitea.ingress.tlsSecretName` | The certificate: a `kubernetes.io/tls` Secret that you make, or cert-manager's through an annotation. Empty, the controller's default certificate. |
| `gitea.ingress.annotations` | Lift the controller's limit on a request's size: an image push sends hundreds of MB in one request. |
| `ui.auth.oidc.issuerURL`, `gitea.auth.oidc.issuerURL` (required) | Your provider, `https`, exactly as its ID tokens name it. |
| `ui.auth.oidc.clientID`, `gitea.auth.oidc.clientID` (required) | The two clients of step 1, one each. |
| `ui.auth.oidc.scopes`, `gitea.auth.oidc.scopes` | `openid`, `email` and `profile` by default. Add `groups` only where the provider has that scope. |
| `gitea.auth.oidc.groupsClaim` | The claim that lists a person's groups; `groups` by default. `ui.auth.oidc` has the same. |
| `ui.auth.oidc.actionGroups` (required) | The groups whose people may take every action in the UI. Grant others with your own RoleBindings. |
| `gitea.auth.oidc.groupTeamMap` | Which teams a group's people join, `{group: {organization: [team, ...]}}`. An organization is one of `gitea.projects`. A missing team is made, with write on the organization's repositories. |
| `gitea.externalURL` (required) | Where people and CI reach Gitea: `https://` and a host ([Configure the built-in Gitea](../operate/gitea.md)). |
| `gitea.persistence.storageClassName` (required) | The network StorageClass for Gitea's volume. |
| `gitea.projects` (required) | Your projects: for each a namespace, a Gitea organization and a GitProvider. |
| `checkpointStorageClass` (required) | A network StorageClass for the agents' checkpoints, so an interrupted run goes on at another node. |

Any other value of [the chart](../../dist/chart/values.yaml) goes in the same file,
such as `gitea.database` for a database server of your own, or
`goCache.storageClass` for a `ReadWriteMany` class that the CI runners' cache goes on.

### With GitHub or GitLab instead of Gitea

Set `gitea.enabled: false` and name your host in `gitProviders`
([GitHub](../github.md), [GitLab](../guides/gitlab.md)). Leave out the rest of
`gitea`, and give the list of required values without its entries:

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

## What the script does

[install.sh](../../deploy/dedicated/install.sh) takes these steps. A second run with
the same file changes nothing:

1. It renders the chart with the profile and your file, offline, which finds a
   value left empty. Then it prints the cluster it will change: the current
   kubeconfig context, or `--context NAME`.
2. It refuses a version across an API break from the one installed, or below it.
3. It makes the namespaces `thopus-system` and `gitea`, if they aren't there.
4. It looks for each Secret that your values name, by name alone. It never reads
   one.
5. It applies Agent Sandbox and its patch, once per version.
6. It runs `helm upgrade --install` with the profile, then your file, and never
   with `--reuse-values`: your file in Git is what the install is.
7. It checks the result.

`THOPUS_NAMESPACE` changes the release's namespace and `THOPUS_REGISTRY` where the
chart comes from; `--help` lists the rest.

**By hand**, apply [Agent Sandbox](../getting-started.md#1-install-the-factory), make
the namespaces and the Secrets above, and install the release with the profile
first:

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

## Next steps

- [Back up and restore](../operate/backup.md) before the team depends on it. The
  backup doesn't run by itself.
- [Monitoring](../monitoring.md): the factory's numbers, and alerts on them.
- [Control cost](../operate/cost.md): what drives the bill of the cluster and of your
  model provider.
- [Build your first app](problems.md) with the team.
