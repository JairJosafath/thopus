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
| With a Crew you wrote | set `tagReleases: true` on the Crew, and put its issues in a [milestone](../concepts/releases.md#a-release-is-a-milestone) with a due date and a version as its title, such as `v0.1.0`. Without a milestone nothing is released |

| A planned app releases | When |
| --- | --- |
| By itself | once a day at 18:00 UTC |
| At another pace | `spec.releaseCadence.every` on the app: `Release`, `Day` or `Week` |
| At once | label a merged issue `release/now`, if it is in a version's [milestone](../concepts/releases.md#a-release-is-a-milestone) |

> [!IMPORTANT]
> On Gitea, a part that builds a container image releases nothing until you [register an
> image runner](../operate/gitea.md#build-container-images). That is a part with the
> Deployment `k8s-manifests`, one of type `operator`, and one on `aws-fargate-ts`: its
> release waits for the image, wherever it ships.

### Turn releases off

Releases don't turn off by themselves. Do this:

1. If the app has a `spec.releases` entry for the part, remove it.
2. Then wait a few seconds: thopus sets the Crew one last time.
3. On the Crew, set `tagReleases` and `prepareReleases` to `false`, and `publishReleases` to `null`.
4. Check that `tagReleases` stays `false`.

## Publish to GitHub or GitLab

![What a release puts on GitHub. The notes and files go there with either entry. The code goes only with source on a target, and without the agents' files. The image goes to GitHub's registry only from a DeployTarget whose Secret has a packagesToken. Issues, pull requests and the agents' files stay in your repository.](../drawings/goes-public.svg)

### Publish releases on GitHub

Put a fine-grained token with *Contents: read and write* on that one repository in a
Secret `orders-api-github`, key `token`. The repository needs a first commit. Then:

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

**The patch replaces the whole list.** If the Crew names another target, thopus publishes
nothing until the two agree.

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

### Publish releases to GitLab

Each release becomes a GitLab release. The project needs a first commit.

| Set | To |
| --- | --- |
| `gitlab.project` on a `DeployTarget` | your project |
| `token` in its Secret | a project access token with the role *Maintainer* and scope `api` |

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

Apply it with `kubectl apply -f argo.yaml`, then [name it on the part](#staging-first-then-production). `argoCD.namespace` and `argoCD.project` pick the Argo CD (defaults
`argocd` and `default`). For another cluster, name a Secret with the key `kubeconfig` in
`credentialsSecretRef`.

## Ship each release to its targets

`receipts` [ships to AWS](../guides/aws.md#4-make-the-app). Here it gets a staging and a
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

![The road of release v0.2.0. thopus ships it to staging by itself. Once staging runs it, the version waits until you approve it, and then thopus ships it to production. A deploy that fails, in either place, becomes a proposed issue. When you accept it and put it in the next release's milestone, agents repair it, and the repair ships with that version, by the same road.](../drawings/release-road.svg)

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

### Approve a version

Open *Decisions* in the UI (with [its actions](../guides/ui.md#turn-on-more-actions) on),
answer `approve v0.2.0` in chat, or set `approved` on the
entry (`prod` is number 1):

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"add","path":"/spec/deploy/1/approved","value":"v0.2.0"}]'
```

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "In the UI a version waits under Decisions. This card is for another part, Orders API. Demo data.")

### Go back to an earlier version

![Going back in production from v0.3.0 to v0.2.0. You set the entry's version to v0.2.0 and approve it, and production runs v0.2.0. The newer release v0.4.0 waits for as long as that version is set. Once you remove it, v0.4.0 can ship again.](../drawings/go-back.svg)

Set `version` on the entry, and `approved` too for production. **No newer release ships
there until you remove `version`:**

```bash
kubectl -n webshop patch unit receipts --type json \
  -p '[{"op":"remove","path":"/spec/deploy/1/version"}]'
```

To stop shipping somewhere, remove its entry. What runs there stays.

### Still using publishReleases?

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

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete`, `CredentialRefused` | Repair the Secret that the message names. |
| `Unreachable` | thopus tries again. |
| `Incompatible` | This part can't ship to that kind of place. |
| `EmptyRepository` | Push a first commit. |
| `PrerequisiteMissing`, `ReleaseNotFound`, `NameRejected` | The message says what is wrong. thopus tries again. |
| `FolderOverlaps` | Two parts publish to one folder: change one `source.path`. |
| `TargetDiffersFromProblem` | Make the Crew and `spec.releases` agree. |
| `ArtifactMissing`, `DeployFailed`, `SyncFailed` | Repair, then release again. |
| `LicenseMissing`, `ReadmeMissing` | Add the file, then release again. |
| `SecretFound` | Take the secret out **and replace it with a new one**: the old one stays in the Git history. Then release again. |
| `NoRelease` | No release has all its CI runs green yet. |
