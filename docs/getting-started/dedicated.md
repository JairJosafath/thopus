# Production install

A production install gives a team the UI and Gitea at their own host names, behind TLS, with one
sign-in, two operators and network storage. One command installs it from one file of yours, and
the same command upgrades it.

![One command makes a production install. Your file customer.yaml and the secrets of two sign-in clients go into install.sh. On your cluster it sets up thopus, the UI at factory.example.com and Gitea at git.example.com. Your team signs in to both with one account.](../drawings/one-file.svg)

Feature status: [Tested against fakes](../reference/status.md). Read [your responsibility](../install/responsibility.md) first.

## Decide before you install

| Decision | Advice | Change it later? |
| --- | --- | --- |
| Which cluster | one for the factory alone ([why](../install/requirements.md#what-the-factory-trusts)) | No. You move by restoring a backup on another cluster |
| Host names of the UI and Gitea | names of your own domain, which you can point at a new cluster | Yes, but every clone and both sign-in clients name them |
| [Git host](../guides/github.md#compare-the-three) | the chart's Gitea, unless your team reviews on GitHub or GitLab today | For new apps. A part stays on the host it was made on |
| Size of Gitea's volume | 50 GiB, as the profile sets | Only if your StorageClass can grow a volume |
| Class of Gitea's volume | a network class | Only with a backup and a new install |
| Gitea's database | SQLite, or [a server of yours](../advanced/production.md#a-database-server) | No. The chart doesn't move the data |
| [Unfenced agents](../concepts/fence.md#how-thopus-checks-it) | `fenceCheck.unfencedAgents: hold` | Yes |

## What you need

- A cluster that meets the [requirements](../install/requirements.md), with an Ingress
  controller, a network StorageClass and, best, cert-manager for the certificates.
- Two host names with DNS records, and two clients at your OpenID Connect provider.
- On your machine: `git`, `curl`, and the two command-line tools of Kubernetes, set up for that
  cluster. The script looks for them and says what is missing.

No cluster, or nobody who knows one? [Where can I run it?](../install/where.md)

## The install

### 1. Register two clients

| Client | Redirect URL |
| --- | --- |
| the UI | `https://factory.example.com/ui/callback` |
| Gitea | `https://git.example.com/user/oauth2/sso/callback` |

[Providers](../operate/access.md#providers) says where each provider wants them.

> [!WARNING]
> Sign-in guards changes, not reading. Whoever reaches the UI's host reads all it shows, and whoever reaches Gitea's host reads every repository, without signing in.
> Limit who reaches both. Gitea's address must still be public, or CI can't fetch: [read this first](../operate/gitea.md#what-you-need).

### 2. Get the files, and fill in yours

```bash
VERSION=0.35.0
git clone --branch "v$VERSION" https://github.com/JairJosafath/thopus
cd thopus
[ -e customer.yaml ] || cp deploy/dedicated/customer.example.yaml customer.yaml
```

`customer.yaml` holds no passwords or keys, so keep it in Git. Change hosts,
provider, groups, classes and projects. [Every value](../../dist/chart/values.yaml) can go here.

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

To let people set model keys and change settings in the UI, add `credentialGroups: [factory-admins]` and
`settingsGroups: [factory-admins]` under `ui.auth.oidc`. The second is new [`after v0.34.1`](../reference/status.md).

> [!WARNING]
> Your file may have each top-level key, such as `gitea:`, only once. With two, the first is silently dropped.

### 3. Install

```bash
deploy/dedicated/install.sh -f customer.yaml
```

[`after v0.34.1`](../reference/status.md) The script asks for what is missing. A value you left out goes into your file, and
the secrets of the two clients go straight to the cluster, without showing. On v0.34.1 and older, and for any other
Secret, [make them by hand](../advanced/production.md#make-the-secrets-by-hand).

It checks everything before it changes anything, names what is missing, and is safe to
repeat. `--dry-run` prints the commands instead.

### 4. See that it worked

The script ends by checking every part, every login on Gitea and both addresses, and names what
failed. Then [sign in as two people](../operate/access.md#check-it-with-your-own-provider), and go through
[Set up](set-up.md): someone in `credentialGroups` adds the model key.

## Change it, or upgrade it

Edit `customer.yaml` and run the same command again. For a new release, back up first:
[Upgrade and roll back](../install/update.md#on-a-cluster).

## What the profile sets

Your file goes over the [profile](../../deploy/dedicated/values.yaml):

| It sets | So that |
| --- | --- |
| `ui.ingress`, `ui.auth.oidc`, `ui.actions.enabled` | the UI has TLS and writes are made as the person signed in; one UI pod |
| `gitea.ingress`, `gitea.auth.oidc` | one account for Gitea, no password sign-up |
| `gitea.persistence.size: 50Gi` | room for a team |
| `chat.enabled` ([`after v0.34.1`](../reference/status.md)) | thopus-chat waits for a project's [Chat](../guides/matrix.md). It may act as any person there, by their own rights; `enabled: false` takes it away |
| `manager.replicas: 2`, spread over nodes | a second operator takes over within a minute |
| `requiredValues` | the chart refuses an install with a value you must give left empty |

### With GitHub or GitLab

Set `gitea.enabled: false` and name your host in `gitProviders` ([GitHub](../guides/github.md),
[GitLab](../guides/github.md#use-gitlab-as-the-git-host), [your own Gitea](../guides/github.md#compare-the-three)). thopus then makes no
project or Agents for you. For the catalog, name your projects in
[`catalog.projects`](../guides/github.md#the-catalog). Leave out the rest of
`gitea`, and give the required values without its entries:

```yaml {filename="customer.yaml"}
gitea:
  enabled: false
requiredValues:
  - ui.ingress.host
  - ui.auth.oidc.issuerURL
  - ui.auth.oidc.clientID
  - ui.auth.oidc.actionGroups
  - checkpointStorageClass
```

## Without a sign-in provider

[`after v0.34.1`](../reference/status.md). For one person, on their own machine only: the UI has a
[sign-in of its own](../operate/access.md#for-yourself-alone).

```yaml {filename="customer.yaml"}
ui:
  ingress: {enabled: false}
  auth: {oidc: null}
```

Give `requiredValues` without its `ui` entries too. The install ends with a link to choose your
password. It is printed only on a terminal, and works once, for 24 hours. For a new link, which also
ends every session:

```bash
deploy/dedicated/install.sh --new-code
```

## Verify and mirror

### Check the signatures

Optional. With `cosign`, `jq` and `curl`, in a clone at the release's tag:

```bash
hack/verify-signatures.sh "v${VERSION:?set it first}"
```

Success ends with `every image and the chart are signed by ...`. Don't install a release that
fails; the first releases weren't signed. A cluster can also
[refuse unsigned images](../advanced/production.md#refuse-unsigned-images) by itself.

### Use your own registry

Copy the images there and name them in your file: [the steps](../advanced/production.md#use-your-own-registry).

## Next steps

- [Back up and restore](../operate/backup.md): the backup doesn't run by itself.
- [Day to day](operations.md): what to look at each week.
- [More for a production install](../advanced/production.md): a database server, and agents on their own nodes.
- [Uninstall](../install/remove.md): one command that says what goes, and asks.
