# Deploys from files

For people who know Kubernetes, at your own risk. [Release and deploy an app](../guides/deploys.md) is the way through the UI:
releases, environments, where an app goes, approvals, and going back. This is the same from files, and how to add an Argo CD as
an environment, which is only done here.

## Ship each release to its targets

The UI [adds an environment](../guides/deploys.md#add-an-environment) and keeps its key. This is the same from a file: an
environment is a `DeployTarget`.

`receipts` [ships to AWS](aws.md#make-the-app). Here it gets a staging and a
production account. [Prepare each one](../guides/aws.md#1-prepare-the-account) first, and
give each its own key:

```bash
for name in staging-aws prod-aws; do
  printf '%s access key ID: ' "$name"; read -r KEY_ID
  printf '%s secret access key: ' "$name"; read -rs KEY; echo
  kubectl -n webshop create secret generic "$name" \
    --from-literal=accessKeyId="$KEY_ID" --from-literal=secretAccessKey="$KEY"
done
unset KEY_ID KEY
```

```yaml {filename="targets.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: staging, namespace: webshop}
spec:
  cloudFormation: {region: eu-west-1, account: "111111111111"}
  credentialsSecretRef: {name: staging-aws}
  tier: development
---
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: prod, namespace: webshop}
spec:
  cloudFormation: {region: eu-west-1, account: "222222222222"}
  credentialsSecretRef: {name: prod-aws}
  tier: production
```

Apply it with `kubectl apply -f targets.yaml`. For a `github` or `gitlab` target, give `repository` or `project` instead. Name targets
on the part, in order, up to five.

### Staging first, then production

The app's *Where it goes* [does this](../guides/deploys.md#choose-where-an-app-goes), for all its parts. From a file, for one part:

```yaml {filename="order.yaml"}
spec:
  deploy:
    - target: staging
    - target: prod
      after: staging
```

```sh
kubectl patch unit receipts -n webshop --type merge --patch-file order.yaml
```

**The patch replaces the whole list.** **What overrules it:** `approval` on the target
beats its `tier`. Don't use one Argo CD for both targets: both write the same
Application, so a deploy to staging can replace what runs in production, without your
approval.

### Approve from a file

*Decisions* does this. Set `approved` on the entry (`prod` is number 1):

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"add","path":"/spec/deploy/1/approved","value":"v0.2.0"}]'
```

### Go back to an earlier version

Set `version` on the entry, and `approved` too for production. **No newer release ships
there until you remove `version`:**

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"remove","path":"/spec/deploy/1/version"}]'
```

To stop shipping somewhere, remove its entry. What runs there stays.

## Deploy to a cluster with Argo CD

It needs a part with the Deployment `k8s-manifests`, and an Argo CD that you installed.
On the built-in Gitea, first [register an image runner](../operate/gitea.md#build-container-images),
and [give your nodes a registry](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry).

```yaml {filename="argo.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: cluster, namespace: webshop}
spec:
  argoCD:
    destination: {namespace: webshop-apps}
  tier: development
```

Apply it with `kubectl apply -f argo.yaml`, then [send the app there](../guides/deploys.md#choose-where-an-app-goes). `argoCD.namespace` and `argoCD.project` pick the Argo CD (defaults
`argocd` and `default`). For another cluster, name a Secret with the key `kubeconfig` in
`credentialsSecretRef`.

### A database for a part

A part with the Connector `postgres` needs its password before its first deploy, in the namespace it runs in:

```bash
kubectl -n webshop-apps create secret generic orders-api-postgres \
  --from-literal=password="$(openssl rand -hex 24)"
```

## Publish releases on GitHub

The app's page [takes the token itself](../guides/deploys.md#publish-to-github-or-gitlab). By hand, or for a GitHub App,
make the Secret first. A fine-grained token needs *Contents: read and write* on that one repository, which needs a first
commit:

```sh
printf 'GitHub token: '; read -rs GH_TOKEN; echo
[ -n "$GH_TOKEN" ] && printf '%s' "$GH_TOKEN" | kubectl -n webshop create secret generic orders-api-github \
  --from-file=token=/dev/stdin
unset GH_TOKEN
```

Then write the entry:

```yaml {filename="releases.yaml"}
spec:
  releases:
    - unit: orders-api
      github:
        repository: your-name/orders-api
        tokenSecretRef: {name: orders-api-github}
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file releases.yaml
```

[`after v0.34.1`](../reference/status.md) Another repository or token takes the right to [change the project's
settings](../operate/access.md#let-people-change-settings), or to read its Secrets.

**The patch replaces the whole list.** If the Crew names another target, thopus publishes nothing until the two agree. An
entry that you take out stays in the Crew's `publishReleases`, and is published on: remove that too. *Stop publishing* on
the app's page does both.

### Publish a service on GitHub

Use a `github` target with `source` **instead of** the entry above: both publish the same
part to the same repository.

```yaml {filename="public.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: public, namespace: webshop}
spec:
  github:
    repository: your-name/orders-api
    source: {}
  credentialsSecretRef: {name: orders-api-github}
  tier: production
```

Apply it with `kubectl apply -f public.yaml`, then name it in the part's `spec.deploy`.
It needs a license, a README and no secrets. For the image, add the key `packagesToken`
to the Secret: a **classic** token with `write:packages` and `read:packages`. GitHub's
registry takes no fine-grained token.

| Also | How |
| --- | --- |
| Several apps in one repository | `github.latest: false` on all but one. `github.tagPrefix: ""` drops the app's name from tags |
| GitHub Enterprise | `github.url` |
| A GitHub App, not a token | Secret keys `appId`, `installationId`, `privateKey`; an image still needs `packagesToken` |

## Still using publishReleases?

That field of a Crew is deprecated. Make a `github` target and copy the settings:

| From the Crew's `publishReleases` | To the target |
| --- | --- |
| `github.tokenSecretRef` | `credentialsSecretRef` |
| `tagPrefix`, or nothing | `github.tagPrefix`, or `""` |
| `latest` | `github.latest` |
| `source` | `github.source` |

Name it on the part, wait until it shows `Deployed`, then remove the field:

```bash
kubectl -n webshop patch crew orders-cli --type json \
  -p '[{"op":"remove","path":"/spec/publishReleases"}]'
```

A planned app has nothing to move.

## When it doesn't work

The reasons stand in [Release and deploy an app](../guides/deploys.md#when-it-doesnt-work).
