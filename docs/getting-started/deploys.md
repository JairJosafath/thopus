# Deploy an app

Send each release of an app to the places where it runs or is downloaded: a
GitHub repository, a GitLab project, a Kubernetes cluster or an AWS account. You
name the places once. After that thopus ships every new version by itself, and
asks a person before production.

> **Status:** tested against a fake GitHub and a fake Argo CD, not yet against the real ones.
> [What the levels mean](../reference/status.md)

## What you need

- **An app with a Crew,** its team of agents, that merges work. Here that is
  `orders-cli` of [Build an app by hand](first-app.md), in project `webshop`.
- **A Deployment on the Unit,** the object that describes the app. Its
  `deploymentRef` names the template that builds a release's files, such as
  `gitea-release`. A Unit scaffolded without one never ships.
- **Releases.** A Crew you wrote yourself makes none until you say so:

  ```bash
  kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"tagReleases":true}}'
  ```

  It then releases a version when the issues of its milestone are done:
  [a release is a milestone](../concepts/releases.md#a-release-is-a-milestone).
  For an app planned from an idea, see [Release an app](releases.md).
- **An account at the place you ship to,** and a credential for it.

| Ship to | Which apps can | Go to |
| --- | --- | --- |
| a GitHub repository | every kind | [Ship each release to its targets](#ship-each-release-to-its-targets); for a container image too, [Publish a service on GitHub](#publish-a-service-on-github) |
| a GitLab project | every kind | [Publish releases to GitLab](../guides/gitlab.md#publish-releases-to-gitlab) |
| a Kubernetes cluster | those with the Deployment `k8s-manifests` | [Deploy to a cluster with Argo CD](#deploy-to-a-cluster-with-argo-cd) |
| an AWS account | those on an AWS Framework | [Deploy to AWS](../guides/aws.md) |

## Ship each release to its targets

A [DeployTarget](../../config/crd/bases/factory.thopus.io_deploytargets.yaml) is
one place, with its own credential. This one is a GitHub repository. Put your
own in place of `your-name/orders-cli`.

1. **Make the token.** On GitHub, open *Settings → Developer settings →
   Personal access tokens → Fine-grained tokens → Generate new token*. Under
   *Repository access* choose *Only select repositories* and the one repository.
   Give it the permission *Contents: Read and write*, and nothing else. The
   repository needs a first commit, because a release's tag points at one.
2. **Store it** in a Secret in the app's namespace:

   ```bash
   printf 'GitHub token: '; read -rs GH_TOKEN; echo
   kubectl -n webshop create secret generic orders-cli-deploy --from-literal=token="$GH_TOKEN"
   unset GH_TOKEN
   ```

   A [GitHub App](#a-github-app-instead-of-a-token) works in place of a token.
3. **Add the target.** Save this and apply it with `kubectl apply -f`:

   ```yaml {filename="deploytarget.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: DeployTarget
   metadata:
     name: orders-cli-releases
     namespace: webshop
   spec:
     github:
       repository: your-name/orders-cli
     credentialsSecretRef:
       name: orders-cli-deploy
     tier: development   # production waits for a person
   ```

   `kubectl -n webshop get deploytargets` shows `READY` as `True` once GitHub
   takes the token.
4. **Name it on the Unit,** in
   [`spec.deploy`](../../config/crd/bases/factory.thopus.io_units.yaml#spec-deploy).
   The Unit of the sample has this already:

   ```bash
   kubectl -n webshop patch unit orders-cli --type merge \
     -p '{"spec":{"deploy":[{"target":"orders-cli-releases"}]}}'
   ```

   This replaces the whole list. It may change at any time, and never scaffolds
   the Unit again.

The newest release ships at once, and each one after it when its CI runs have
succeeded. On GitHub, `v0.1.0` of `orders-cli` gets the tag `orders-cli-v0.1.0`,
so that several apps can share a repository. `github.tagPrefix: ""` leaves the
name out. When apps share a repository, set `github.latest: false` on all targets
but one, or GitHub's *Latest* goes from app to app. For a GitHub Enterprise Server,
set `github.url` to its address.

### Staging first, then production

List up to five targets, in order. This is the Unit `orders-api`, which has two:

```yaml
spec:
  deploy:
    - target: staging
    - target: prod
      after: staging       # ships once staging runs the version, in good health
      approved: v0.1.0     # the version a person let in
```

An entry whose target has `tier: production` waits for a person at every
version. To ask for approval on a development target as well, or for none in
production, set the target's `approval` to `Required` or `None`.

### Approve a version

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "In the web UI the version waits under Decisions. Demo data.")

- **In the web UI:** open *Decisions* and choose *Release to production*. The
  UI's [actions](../guides/ui.md#turn-on-more-actions) must be on.
- **In chat:** answer `approve v0.2.0` in the deploy's
  [thread](../guides/matrix.md#rooms-and-commands).
- **With `kubectl`:** set `approved` on the entry. `prod` is the second entry, so
  it has number 1:

  ```bash
  kubectl -n webshop patch unit orders-api --type json \
    -p '[{"op":"add","path":"/spec/deploy/1/approved","value":"v0.2.0"}]'
  ```

An approval holds for that one version. The next one asks again.

## See that it worked

```bash
kubectl -n webshop get unit orders-api \
  -o jsonpath='{range .status.deploys[*]}{.target} {.phase}, runs {.version}, wants {.wantedVersion}: {.message}{"\n"}{end}'
```

```console
staging Deployed, runs v0.2.0, wants v0.2.0: staging runs v0.2.0
prod Waiting, runs v0.1.0, wants v0.2.0: v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry
```

This is example output. `staging` has the new version, and `prod` waits for you.
If `staging` isn't healthy, `prod` waits for that first, with the reason
`WaitingForPrevious`, and thopus
[files a bug](../concepts/releases.md#when-it-breaks) in the app's repository.

Each entry of `status.deploys` also has a `health`, a `url`, and for a copied
image its `image`. The Unit's condition `Deployed` is `True` when every entry
runs the version it wants, and `kubectl -n webshop events --for unit/orders-api`
lists what happened.

## Go back to an earlier version

Pin the version on the entry. This puts `v0.1.0` back on `prod`:

```bash
kubectl -n webshop patch unit orders-api --type json \
  -p '[{"op":"add","path":"/spec/deploy/1/version","value":"v0.1.0"},
       {"op":"add","path":"/spec/deploy/1/approved","value":"v0.1.0"}]'
```

A pinned version doesn't wait for `after`, but production still needs the
approval, so the command gives both. The entry stays there until you take the
pin out:

```bash
kubectl -n webshop patch unit orders-api --type json \
  -p '[{"op":"remove","path":"/spec/deploy/1/version"}]'
```

To stop shipping somewhere, remove its entry. What runs there stays.

## A GitHub App instead of a token

A GitHub App belongs to an organization and not to a person, and its tokens last
an hour.

1. On GitHub, open *Settings → Developer settings → GitHub Apps → New GitHub
   App*; for an organization's App, start from the organization's settings. It
   needs no webhook. Give it the repository permission *Contents: Read and
   write*, and *Issues: Read and write* too if you [take
   requests](requests.md) from the repository.
2. Generate a private key, and install the App on the one repository.
3. The App's page shows its *App ID*. The address of the installation's page ends
   in the *installation ID*. Store the three, with your own numbers and file:

   ```bash
   kubectl -n webshop create secret generic orders-cli-deploy \
     --from-literal=appId=123456 --from-literal=installationId=7890123 \
     --from-file=privateKey=orders-cli.private-key.pem
   ```

If the Secret also has a `token`, the token is used. To publish an image, an App
needs the [`packagesToken`](#publish-a-service-on-github) beside it.

## Publish a service on GitHub

A `github` target can publish more than files: the app's source, and its
container image.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata:
  name: webshop-oss
  namespace: webshop
spec:
  github:
    repository: your-name/webshop
    source: {}
  credentialsSecretRef:
    name: webshop-github
```

**The source.** With `source: {}`, each release replaces the folder named after
the Unit, `orders-api/`, in one commit with the tag `orders-api/v0.1.0`. Every
other file stays. For a repository with one app, `source: {path: "."}` takes the
whole of it. The files that configure the factory's agents and its CI are left
out: `AGENTS.md`, `CLAUDE.md`, `docs/agents/`, `.claude/`, `.mcp.json`,
`.devcontainer/`, `.thopus.yaml` and the CI system's folder. Three things stop
it: no license at the app's root, no `README.md` there, and a secret in a file.
Set `spec.license`, such as `MIT`, on the Project or the Unit before the Unit is
scaffolded; later, commit a `LICENSE` file.

**The image.** For an app that builds one, add the key `packagesToken` to the
Secret: a classic token with `write:packages` and `read:packages`, as GitHub's
registry takes no other. The image goes to `ghcr.io/your-name/webshop/orders-api`,
and `status.deploys` names it by digest.

```bash
printf 'GitHub token: '; read -rs GH_TOKEN; echo
printf 'Packages token: '; read -rs GHCR_TOKEN; echo
kubectl -n webshop create secret generic webshop-github \
  --from-literal=token="$GH_TOKEN" --from-literal=packagesToken="$GHCR_TOKEN"
unset GH_TOKEN GHCR_TOKEN
```

[config/samples/webshop-github](../../config/samples/webshop-github/) has this
target added to a whole sample shop.

> [!IMPORTANT]
> On the Gitea that thopus installs, the job that builds a release's image waits
> until you [register a runner that builds
> images](../operate/gitea.md#build-container-images). A project gets none by itself.

## Deploy to a cluster with Argo CD

[Argo CD](https://argo-cd.readthedocs.io) keeps a cluster equal to files in Git.
thopus tells it which version to run. It can deploy a service, worker, job or
static site whose Deployment is `k8s-manifests`.

**On the Gitea that thopus installs, do one thing first:** [register a runner that
builds images](../operate/gitea.md#build-container-images). Without it a release has
no image, and Argo CD gets nothing to deploy.

1. **Install Argo CD,** if the cluster has none. thopus never does. Its core
   install, without a web page, is enough:

   ```bash
   kubectl create namespace argocd
   kubectl apply -n argocd -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.5.6/manifests/core-install.yaml
   ```

2. **Add the target.** This one is the cluster that thopus runs on, and needs no
   Secret for that:

   ```yaml {filename="staging.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: DeployTarget
   metadata:
     name: staging
     namespace: webshop
   spec:
     argoCD:
       destination:
         namespace: webshop-apps
     tier: development
   ```

   `argoCD.namespace` (default `argocd`) and `argoCD.project` (default `default`)
   say which Argo CD. For one on another cluster, name a Secret with the key
   `kubeconfig` in `credentialsSecretRef`.
3. **Give the nodes a registry they can reach.** They can't pull from Gitea by the
   name it has inside the cluster. [Deploy to this cluster from Gitea's
   registry](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry) has
   the fields to set.
4. **Name the target** in the Unit's `spec.deploy`, as above.

For each release the operator writes one Argo CD Application, named after the
namespace and the Unit. It points at the release's tag, the folder `deploy/k8s`
and the image by its digest. Watch both sides:

```bash
kubectl -n argocd get application webshop-orders-api
kubectl -n webshop-apps get deployment,service
```

## Publish releases to GitHub

An older field of the Crew, `publishReleases`, also copies releases to GitHub. It
is deprecated, and the steps above replace it. [Publish releases, the older
way](../guides/publish-releases.md) says what it does, what its errors mean and
how to move.

## When it doesn't work

First the target. `kubectl -n webshop get deploytargets` shows why one is not
ready:

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret, with the keys that the message names. |
| `CredentialRefused` | The place refused the credential. The target's condition has its answer. |
| `Unreachable` | The operator can't reach it. It tries again. |

Then the entry, in `status.deploys[].reason`. thopus tries these again by itself,
so repairing the cause is enough:

| Reason | What to do |
| --- | --- |
| `Incompatible` | The app can't ship to this kind of place: see the [table above](#what-you-need). |
| `PrerequisiteMissing` | Something at the place is missing. The message names it. |
| `ReleaseNotFound` | The pinned version is no release of this app. |
| `NameRejected` | The Argo CD Application's name, namespace and Unit together, is over 63 characters. |
| `FolderOverlaps` | Two apps publish their source to the same folder. Give one another `source.path`. |

After these, a version is not tried again. Repair the cause and make a new
release, or pin another version:

| Reason | What to do |
| --- | --- |
| `ArtifactMissing` | The release has nothing to ship. Look at the CI run of its tag. |
| `DeployFailed`, `SyncFailed` | The place, or Argo CD, gave up on it. The message has its reason. |
| `LicenseMissing`, `ReadmeMissing` | Commit the file at the app's root. |
| `SecretFound` | The message names the file and line. Take the secret out and replace it. For a false alarm, put `thopus:allow-secret` on the line. |

If the Unit's condition `Deployed` says `NoRelease`, there is no release yet
whose CI runs all succeeded. [Conditions and
reasons](../reference/conditions.md#deploys-of-a-unit) has every other one.

## Next steps

- [Turn alerts into issues](../alerts.md), so that trouble that shows later is
  filed too.
- [Deploy to AWS](../guides/aws.md), if the app is built for it.
- [Releases and deploys](../concepts/releases.md): what happens between a merge
  and a deploy, and what thopus leaves to you.
