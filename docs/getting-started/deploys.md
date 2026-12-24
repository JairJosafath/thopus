# Release and deploy an app

A release is a version of your app, and a `DeployTarget` is a place it goes. You name
the places once, and thopus ships every new version there.

![One release, v0.2.0, and the four places it can go: a GitHub repository, a GitLab project, a cluster through Argo CD, or an AWS account. A production place waits for your yes.](../drawings/four-places.svg)

Deploys and publishing are [Tested against fakes](../reference/status.md).

## Turn releases on

**You need** an app that merges work, and an account at each place.

| Your app | Turn them on |
| --- | --- |
| Planned | ask for it: "Release the orders API." |
| With a Crew you wrote | set `tagReleases: true` on the Crew |

## Choose how often

A planned app releases once a day at 18:00 UTC. Set `spec.releaseCadence.every` on the
app (`Release`, `Day` or `Week`). A merged issue labelled `release/now` cuts its release
at once.

## Publish releases on GitHub

Keep the work inside, and show the world the releases. Put a fine-grained token with
*Contents: read and write* on that one repository in a Secret `orders-api-github`, key
`token`. Then:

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

**Then:** releases go on, and each appears on GitHub with its notes and files. Code and
issues stay where they are. The patch replaces the whole list. **What overrules it:** a
different target on the Crew, and thopus asks you which one is right.

## Ship each release to its targets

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

For a `github` or `gitlab` target, give `repository` or `project` instead. Name them on
the part, in order, up to five. [AWS](../guides/aws.md) makes the keys.

### Staging first, then production

```yaml {filename="order.yaml"}
spec:
  deploy:
    - target: staging
    - target: prod
      after: staging
```

```sh
kubectl patch unit orders-api -n webshop --type merge --patch-file order.yaml
```

**Then:** each release goes to staging by itself, and waits at production. **What
overrules it:** `approval` on the target beats its `tier`. Don't use one Argo CD for
both targets: read in the code, not tried, both would share one Application name.

## Approve a version

Open *Decisions* in the UI, answer `approve v0.2.0` in chat, or set `approved` on the
entry (`prod` is number 1):

```bash
kubectl -n webshop patch unit orders-api --type json \
  -p '[{"op":"add","path":"/spec/deploy/1/approved","value":"v0.2.0"}]'
```

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "In the UI the version waits under Decisions. Demo data.")

To go back, set `version` on the entry, and `approved` too for production.

## Deploy to a cluster with Argo CD

It needs a part with the Deployment `k8s-manifests`, and an Argo CD that you installed.
On Gitea, first [register an image runner](../operate/gitea.md#build-container-images),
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

## Publish a service on GitHub

A `github` target with `source` also publishes the code, without the agents' files:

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

It needs a license, a README and no secrets. A `packagesToken` in the Secret also
copies the image to `ghcr.io`.

## Publish releases to GitLab

Each release becomes a GitLab release.

| Set | To |
| --- | --- |
| `gitlab.project` on a `DeployTarget` | your project |
| `token` in its Secret | a project access token with the role *Maintainer* and scope `api` |

## Still using publishReleases?

That field of a Crew is deprecated. Make a `github` target with the same Secret, set
`github.tagPrefix: ""` to keep your tags, name it on the part, then remove the field.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `CredentialRefused` | The place refused the Secret. |
| `Incompatible` | This part can't ship to that kind of place. |
| `DeployFailed`, `SyncFailed` | Read the message, repair, and release again. |
