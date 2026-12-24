# Production install

A production install gives a team the UI and Gitea at their own host names, behind TLS, with one
sign-in, two operators and network storage. One command installs it from one file of yours, and
the same command upgrades it.

[`tested against a stand-in`](../reference/status.md)

## Decide before you install

![Choices to make before the install. Five are set for good: the class of Gitea's volume, Gitea's database, the Git host of a part, the repository layout of a part, and whether an app is planned from an idea or written by hand. Host names and the size of the volume can change later.](../drawings/for-good.svg)

| Decision | Our advice |
| --- | --- |
| Cluster | one for the factory alone ([why](../install/requirements.md#what-the-factory-trusts)) |
| Gitea's volume class and size | a network class; 50 GiB, as the profile sets |
| Gitea's database | SQLite, or your server (`gitea.database`) |
| [Git host](../guides/git-hosts.md) | the chart's Gitea, unless you review on GitHub or GitLab today |
| Layout | one repository per part (`multirepo`) on v0.33.0 to v0.33.2 |

## What you need

- A cluster that meets the [requirements](../install/requirements.md), with an Ingress
  controller and a network StorageClass.
- Two host names with DNS records and certificates, and two clients at your OpenID Connect
  provider.
- `kubectl`, `helm`, `curl`, `git`; `jq` and bash 4 for backups.

## The install

```bash
VERSION=0.33.2
git clone --branch "v$VERSION" https://github.com/JairJosafath/thopus
cd thopus
cp deploy/dedicated/customer.example.yaml customer.yaml
```

### 1. Register two clients

| Client | Redirect URL |
| --- | --- |
| the UI | `https://factory.example.com/ui/callback` |
| Gitea | `https://git.example.com/user/oauth2/sso/callback` |

[Providers](../operate/access.md#providers) says where each provider wants them.

### 2. Fill in your file

`customer.yaml` holds names of Secrets and no Secret's data, so keep it in Git. Change hosts,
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

### 4. Install

```bash
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

It checks values, versions and Secrets before it changes anything, names what is missing, and is
safe to repeat. `--dry-run` prints the commands.

### 5. Give the agents their credential

| Who | Where |
| --- | --- |
| a person in `credentialGroups` | [in the UI](../operate/access.md#set-model-keys-from-the-ui) |
| whoever runs the cluster | [with `kubectl`](../getting-started.md#2-the-agents-token) |

## See that it worked

The script ends by checking every Deployment, every GitProvider's login and both addresses, and
exits with 1 naming what failed. Then [sign in as two
people](../operate/access.md#check-it-with-your-own-provider).

## Upgrade it, or undo it

```bash
git fetch --tags && git checkout "v$VERSION"
deploy/dedicated/backup.sh --to "backups/before-$VERSION"
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

[Upgrade](../install/upgrade.md) says how to go back.

## What the profile sets

Your file goes over the [profile](../../deploy/dedicated/values.yaml):

| It sets | So that |
| --- | --- |
| `ui.ingress`, `ui.auth.oidc`, `ui.actions.enabled` | the UI has TLS and writes are made as the person signed in; one UI pod |
| `gitea.ingress`, `gitea.auth.oidc` | one account for Gitea, no password sign-up |
| `gitea.persistence.size: 50Gi` | room for a team |
| `manager.replicas: 2`, spread over nodes | a second operator takes over within a minute |
| `requiredValues` | the chart refuses an install with a value you must give left empty |

With GitHub or GitLab, set `gitea.enabled: false`; thopus then makes no project, catalog or
Agents for you, and you push the templates yourself ([GitHub](../github.md),
[GitLab](../guides/gitlab.md), [your own Gitea](../guides/git-hosts.md)). Give `requiredValues`
without the `gitea.` entries.

## Only on the machines I give it

Put this in your settings file and apply it:

```yaml {filename="values.yaml"}
agentSandboxes:
  perNode: 3
  placement:
    nodeSelector: {pool: agents}
    tolerations:
      - {key: agents, operator: Exists, effect: NoSchedule}
```

```bash
deploy/dedicated/install.sh -f customer.yaml -f values.yaml --version "$VERSION"
```

**Then** every agent's sandbox lands on that pool, away from Gitea. **What overrules it:** the
same field on an Agent, which replaces the chart's.

## Verify and mirror

### Check the signatures

Optional. With `cosign`, `jq`, `curl` and bash 4, in a clone at the release's tag:

```bash
hack/verify-signatures.sh "v$VERSION"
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

Or with the sigstore policy-controller, on namespaces labelled
`policy.sigstore.dev/include=true`:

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

A refused image stops a rollout; delete the policy to undo it.

### Use your own registry

Copy the images that this lists to your registry, at the release's tag, with Gitea's and Agent
Sandbox's if the nodes can't reach theirs:

```bash
helm show values oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" |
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

## Next steps

- [Back up and restore](../operate/backup.md): the backup doesn't run by itself.
- [Monitoring](../monitoring.md) and [Control cost](../operate/cost.md).
