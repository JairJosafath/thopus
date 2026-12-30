# Production install

A production install gives a team the UI and Gitea at their own host names, behind TLS, with one
sign-in, two operators and network storage. One command installs it from one file of yours, and
the same command upgrades it.

Feature status: [Tested against fakes](../reference/status.md). Read [your responsibility](../install/responsibility.md) first.

## Decide before you install

| Decision | Advice | Change it later? |
| --- | --- | --- |
| Which cluster | one for the factory alone ([why](../install/requirements.md#what-the-factory-trusts)) | No. You move by restoring a backup on another cluster |
| Host names of the UI and Gitea | names of your own domain, which you can point at a new cluster | Yes, but every clone and both sign-in clients name them |
| [Git host](../guides/github.md#compare-the-three) | the chart's Gitea, unless your team reviews on GitHub or GitLab today | For new apps. A part stays on the host it was made on |
| Size of Gitea's volume | 50 GiB, as the profile sets | Only if your StorageClass can grow a volume |
| Class of Gitea's volume | a network class | Only with a backup and a new install |
| Gitea's database | SQLite, or a server of yours ([example](#a-database-server)) | No. The chart doesn't move the data |
| [Layout](problems.md#on-v0332-or-older): one repository per app or per part | one per part (`multirepo`) on v0.33.0 to v0.33.2 | For new parts only, and none can move out of a shared one |
| [Unfenced agents](../concepts/fence.md#how-thopus-checks-it) | `fenceCheck.unfencedAgents: hold` | Yes |
| Idea, or written by hand | an idea, so that a planner makes the parts | No |

## What you need

- A cluster that meets the [requirements](../install/requirements.md), with an Ingress
  controller and a network StorageClass.
- Two host names with DNS records and certificates, and two clients at your OpenID Connect
  provider.
- `kubectl`, `helm`, `curl`, `git`; `jq` for backups.

## The install

```bash
VERSION=0.34.1
git clone --branch "v$VERSION" https://github.com/JairJosafath/thopus
cd thopus
[ -e customer.yaml ] || cp deploy/dedicated/customer.example.yaml customer.yaml
```

### 1. Register two clients

| Client | Redirect URL |
| --- | --- |
| the UI | `https://factory.example.com/ui/callback` |
| Gitea | `https://git.example.com/user/oauth2/sso/callback` |

[Providers](../operate/access.md#providers) says where each provider wants them.

> [!WARNING]
> Sign-in guards changes, not reading. Whoever reaches the UI's host reads all it shows, and whoever reaches Gitea's host reads every repository, without signing in.
> Limit who reaches both. Gitea's address must still be public, or CI can't fetch: [read this first](../operate/gitea.md#what-you-need).

### 2. Fill in your file

> [!WARNING]
> Your file may have each top-level key, such as `gitea:`, only once. Put the lines of the later examples under the one you have. With two, Helm silently drops the first.

`customer.yaml` holds names of Secrets and no Secret's data, so keep it in Git. Change hosts,
provider, groups, classes and projects. [Every value](../../dist/chart/values.yaml) can go here.

`install.sh` asks for a value you must give and left out, and writes it into this file
([`after v0.34.1`](../reference/status.md)). It asks only on a terminal, and makes the file if there is none.
It doesn't ask for certificates, the IngressClass, scopes or teams.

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

To let people set the model key in the UI, add `credentialGroups: [factory-admins]` under
`ui.auth.oidc`.

### 3. Make the Secrets

Put each client's secret in a file of mode 0600, with no line break at its end:

```bash
kubectl create namespace thopus-system
kubectl create namespace gitea
kubectl -n thopus-system create secret generic thopus-ui-oidc \
  --from-file=client-secret=./client-secret
kubectl -n gitea create secret generic thopus-gitea-oidc \
  --from-file=client-secret=./gitea-client-secret
```

Without cert-manager, make the TLS Secrets too.

`install.sh` also asks for the two clients' secrets, without showing them, and makes both Secrets
([`after v0.34.1`](../reference/status.md)). No other Secret is made for you.

### 4. Install

```bash
deploy/dedicated/install.sh -f customer.yaml --version "${VERSION:?set it first}"
```

It checks values and versions before it changes anything, and your Secrets before it installs.
It names what is missing and is safe to repeat. `--dry-run` prints the commands.

### 5. Give the agents their credential

> [!IMPORTANT]
> Before the first app on v0.33.0 to v0.33.2, [give each part a repository of its own](problems.md#on-v0332-or-older), or some fail their first check.

| Who | Where |
| --- | --- |
| a person in `credentialGroups` | [in the UI](../operate/access.md#set-model-keys-from-the-ui) |
| whoever runs the cluster | [with `kubectl`](../getting-started.md#2-the-agents-token) |

## See that it worked

The script ends by checking every Deployment, every GitProvider's login and both addresses, and
exits with 1 naming what failed. Then [sign in as two
people](../operate/access.md#check-it-with-your-own-provider).

## Upgrade it, or undo it

Set `VERSION` to the **new** release first
([your two versions](../install/upgrade.md#know-your-two-versions)):

```bash
git fetch --tags && git checkout "v${VERSION:?set it first}" &&
  deploy/dedicated/backup.sh --to "backups/before-${VERSION:?set it first}"
```

Go on only when it ends with `Backed up N objects`, and not with `Gitea: none`. If it failed,
delete that folder and run it again.

```bash
deploy/dedicated/install.sh -f customer.yaml --version "${VERSION:?set it first}"
```

[Upgrade](../install/upgrade.md) says how to go back.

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

[`after v0.34.1`](../reference/status.md). For one person, over a port-forward: the UI has a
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

## A database server

Choose it at the install. Make an empty database and a user on your server, and put the password
in a file of mode 0600 with no line break:

```bash
kubectl create namespace gitea --dry-run=client -o yaml | kubectl apply -f -
kubectl -n gitea create secret generic gitea-db --from-file=password=./gitea-db-password
```

The chart's default `sslMode` is `disable`, so set it:

```yaml {filename="customer.yaml"}
gitea:
  createNamespace: false
  database:
    type: postgres            # or mysql
    host: gitea-db.example.com:5432
    name: gitea
    user: gitea
    sslMode: require          # disable, require or verify-full
    existingSecret: gitea-db
    existingSecretKey: password
```

The database then outlives Gitea's node. Repositories stay on the volume. Nothing moves an
existing SQLite database, and don't scale Gitea past one pod.

## Run agents on their own nodes

Label and taint the nodes first. With no matching node, **no agent starts**:

```bash
kubectl label node NODE pool=agents
kubectl taint node NODE agents=true:NoSchedule
```

Put this in `customer.yaml`, not in a second file that the next upgrade would leave out:

```yaml {filename="customer.yaml"}
agentSandboxes:
  perNode: 3
  placement:
    nodeSelector: {pool: agents}
    tolerations:
      - {key: agents, operator: Exists, effect: NoSchedule}
```

```bash
deploy/dedicated/install.sh -f customer.yaml --version "${VERSION:?set it first}"
```

**Then** every agent's sandbox lands on that pool, away from Gitea. **What overrules it:** the
same field on an Agent, which replaces the chart's.

## Verify and mirror

### Check the signatures

Optional. With `cosign`, `jq` and `curl`, in a clone at the release's tag:

```bash
hack/verify-signatures.sh "v${VERSION:?set it first}"
```

Success ends with `every image and the chart are signed by ...`. Don't install a release that
fails; the first releases weren't signed.

### Refuse unsigned images

The policy checks only thopus's images, when a pod is made. Apply it after you run a signed
release, with Kyverno 1.13 or later:

```yaml
apiVersion: kyverno.io/v1
kind: ClusterPolicy
metadata:
  name: thopus-signed-images
spec:
  webhookTimeoutSeconds: 30
  rules:
    - name: thopus-release
      match:
        any:
          - resources:
              kinds: [Pod]
      verifyImages:
        - imageReferences:
            - "ghcr.io/jairjosafath/thopus/*"
          failureAction: Enforce
          mutateDigest: true
          attestors:
            - entries:
                - keyless:
                    subject: "https://github.com/JairJosafath/thopus/.github/workflows/release.yml@refs/tags/v*"
                    issuer: "https://token.actions.githubusercontent.com"
                    rekor:
                      url: https://rekor.sigstore.dev
```

Or with the sigstore policy-controller. It checks **only** namespaces with the label
`policy.sigstore.dev/include=true`: label `thopus-system`, `gitea` and each project's namespace,
or nothing is checked.

```yaml
apiVersion: policy.sigstore.dev/v1beta1
kind: ClusterImagePolicy
metadata:
  name: thopus-signed-images
spec:
  images:
    - glob: "ghcr.io/jairjosafath/thopus/**"
  authorities:
    - keyless:
        url: https://fulcio.sigstore.dev
        identities:
          - issuer: https://token.actions.githubusercontent.com
            subjectRegExp: '^https://github\.com/JairJosafath/thopus/\.github/workflows/release\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$'
```

To test either policy, run `kubectl -n thopus-system rollout restart deployment/thopus-ui`, then
`kubectl -n thopus-system rollout status deployment/thopus-ui`. A refused image stops the rollout,
and `kubectl -n thopus-system get events` says why. To undo it, delete the policy.

### Use your own registry

> [!WARNING]
> A signature stays with its image only if your copy tool copies it. Without it, a cluster that refuses unsigned images refuses yours.

Copy the images that this lists to your registry, at the release's tag, with Gitea's and Agent
Sandbox's if the nodes can't reach theirs:

```bash
helm show values oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${VERSION:?set it first}" |
  grep -o 'ghcr.io/jairjosafath/thopus/[a-z-]*' | sort -u
```

Set each `repository` under `manager.image`, `ui.image`, `ciImages`, `gitea.seed.image`,
`runners`, `agents.image` and `testEnvironments` to your copy. If it needs a login, make the pull
secret in both namespaces first:

```bash
printf 'Registry user: '; read -r REGISTRY_USER
printf 'Registry password: '; read -rs REGISTRY_PASSWORD; echo
for ns in thopus-system gitea; do
  kubectl create namespace $ns --dry-run=client -o yaml | kubectl apply -f -
  kubectl -n $ns create secret docker-registry mirror --docker-server=registry.example.com \
    --docker-username="$REGISTRY_USER" --docker-password="$REGISTRY_PASSWORD"
done
unset REGISTRY_PASSWORD
```

```yaml
global:
  imagePullSecrets: [{name: mirror}]
manager:
  imagePullSecrets: [{name: mirror}]
gitea:
  createNamespace: false
```

thopus copies the secret to the projects' namespaces.

If the cluster also refuses unsigned images, put your registry in the policy's image pattern,
and give the controller the pull secret: Kyverno in
`verifyImages[].imageRegistryCredentials.secrets`, the policy-controller in
`authorities[].source[].signaturePullSecrets`.

## Next steps

- [Back up and restore](../operate/backup.md): the backup doesn't run by itself.
- [Uninstall](../install/uninstall.md): one command that says what goes, and asks.
- [Monitoring](../operate/monitoring.md) and [Control cost](../operate/cost.md).
