# More for a production install

For people who know Kubernetes, at your own risk. A [production install](../getting-started/dedicated.md) works without
any of this. Take what you need: each part stands alone, and changes the same `customer.yaml`.

Feature status: [Tested against fakes](../reference/status.md).

| To | Go to |
| --- | --- |
| Give the install a certificate or a password it needs | [Make the Secrets by hand](#make-the-secrets-by-hand) |
| Keep Gitea's data on your own server | [A database server](#a-database-server) |
| Keep agents away from Gitea | [Run agents on their own nodes](#run-agents-on-their-own-nodes) |
| Run only images that thopus signed | [Refuse unsigned images](#refuse-unsigned-images) |
| Pull from inside your network | [Use your own registry](#use-your-own-registry) |

## What you need

`kubectl` and `helm`, pointing at the cluster, and the clone and `customer.yaml` of your install.

## Make the Secrets by hand

[`after v0.34.1`](../reference/status.md) `install.sh` asks for the secrets of the two sign-in clients and makes both
Secrets. On an older release, or to do it yourself, put each client's secret in a file of mode 0600, with no line
break at its end:

```bash
kubectl create namespace thopus-system
kubectl create namespace gitea
kubectl -n thopus-system create secret generic thopus-ui-oidc \
  --from-file=client-secret=./client-secret
kubectl -n gitea create secret generic thopus-gitea-oidc \
  --from-file=client-secret=./gitea-client-secret
```

Without cert-manager, make the TLS Secrets that `customer.yaml` names too. A new secret for Gitea's client needs a
restart of `deployment/gitea`. If Gitea's pod doesn't start, the provider didn't answer: read
`kubectl -n gitea logs deployment/gitea -c setup`.

The model key can go in [with a command](../getting-started.md#2-the-agents-token) as well.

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
deploy/dedicated/install.sh -f customer.yaml
```

**Then** every agent's sandbox lands on that pool, away from Gitea. **What overrules it:** the
same field on an Agent, which replaces the chart's.

## Refuse unsigned images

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

## Use your own registry

> [!WARNING]
> A signature stays with its image only if your copy tool copies it. Without it, a cluster that refuses unsigned images refuses yours.

Copy the images that this lists to your registry, at the release's tag, with Gitea's and Agent
Sandbox's if the nodes can't reach theirs:

```bash
VERSION=$(sed -n 's/^version: //p' dist/chart/Chart.yaml)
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

- [Upgrade with Helm](../install/upgrade.md), and [day to day with kubectl](day-to-day.md).
