# Releases and deploys

When a Crew has merged the issues of a release, the factory tags it, builds its
files and ships them to the places you name. This guide sets those places up:
a GitHub repository, a GitLab project, a Kubernetes cluster or an AWS account.

## What you need

- A factory that runs, and an app with a Crew that merges, such as
  `orders-cli` of [Your first app](first-app.md), in project `webshop`.
- `tagReleases: true` on the Crew. It then tags a release, a milestone titled
  `vMAJOR.MINOR.PATCH` with a due date, once the milestone's issues are
  merged. The apps of a Problem release as
  [Release an app](releases.md) says.
- A Deployment on the Unit, such as `gitea-release`. Its workflow builds the
  files when the tag comes. A Unit scaffolded without one never ships.
- An account at the place you ship to, and a credential for it.

| Ship to | Which apps | Read |
| --- | --- | --- |
| a GitHub repository | every kind | [Ship each release to its targets](#ship-each-release-to-its-targets), then [Publish a service on GitHub](#publish-a-service-on-github) for an image |
| a GitLab project | every kind | [Publish releases to GitLab](../guides/gitlab.md#publish-releases-to-gitlab) |
| a Kubernetes cluster | those on `k8s-manifests` | [Deploy to a cluster with Argo CD](#deploy-to-a-cluster-with-argo-cd) |
| an AWS account | those on an AWS Framework | [Deploy to AWS](../guides/aws.md) |

## Ship each release to its targets

A Unit names the places its releases ship to in
[`spec.deploy`](../../config/crd/bases/factory.thopus.io_units.yaml#spec-deploy),
in order; each is a
[DeployTarget](../../config/crd/bases/factory.thopus.io_deploytargets.yaml), a
place with its own credential and tier. `orders-cli` in
[story.yaml](../../config/samples/first-app/story.yaml) names
`orders-cli-releases`, a GitHub repository whose releases are the deploys:

1. **The token.** On GitHub, *Settings → Developer settings → Fine-grained
   tokens → Generate new token*: *Repository access: Only select repositories*,
   the one repository; *Repository permissions: Contents: Read and write*
   (*Metadata: Read* comes with it). Nothing else. The repository needs a first
   commit: a release's tag goes at its default branch's head.
2. **The Secret**, in the app's namespace, with the key `token`:

   ```bash
   read -rsp 'GitHub token: ' GH_TOKEN; echo
   kubectl -n webshop create secret generic orders-cli-deploy --from-literal=token="$GH_TOKEN"
   unset GH_TOKEN
   ```

   A [GitHub App](#a-github-app-instead-of-a-token) works in place of a token.

3. **The target.** Set your repository in
   [deploytarget.yaml](../../config/samples/first-app/deploytarget.yaml) and
   apply it with `kubectl apply -n webshop -f deploytarget.yaml`. Its `Ready`
   condition says whether GitHub takes the token: `SecretIncomplete` names
   the keys missing, and `CredentialRefused` carries GitHub's message.

### Order, approval and rollback

Once a release's runs succeed, the operator ships it to each entry: the
entry's pinned `version`, else the newest release. An entry with `after`
waits until that earlier entry runs the version, and an entry whose target
is `tier: production` waits for a person, who lets the version in by setting
the entry's `approved`:

```yaml
spec:
  deploy:
    - target: staging
    - target: prod
      after: staging
      approved: v0.3.0   # the version a person let into prod
    - target: oss
      version: v0.2.0    # pinned: how you roll back
```

The list may change at any time; it never scaffolds the Unit again,
and removing an entry leaves what runs there alone. A rollout the target's
tool reports failed isn't tried again until a newer release or a pin.

### See that it worked

```bash
kubectl -n webshop get unit orders-cli -o jsonpath='{.status.deploys}{"\n"}'
kubectl -n webshop get unit orders-cli -o jsonpath='{.status.conditions[?(@.type=="Deployed")]}{"\n"}'
kubectl -n webshop events --for unit/orders-cli
```

Each of `status.deploys` says the `version` running, the `wantedVersion`,
the `phase` (`Waiting`, `Deploying`, `Deployed`, `Failed`), the `health` the
tool reports, the `url`, and why in `reason` and `message`. `Deployed` is
True once every entry runs its wanted version, else False with the first of
`Incompatible`, `TargetNotReady`, `DeployFailed`, `WaitingForApproval`,
`WaitingForPrevious`, `Deploying` and `NoRelease`. Events: `Deployed` when an
entry turns Deployed, `ApprovalNeeded` once per version, and a Warning
`DeployFailed` once per version and reason.

### A GitHub App instead of a token

A GitHub App is a credential that belongs to an organisation,
expires every hour and is revoked by uninstalling it. On GitHub, *Settings
→ Developer settings → GitHub Apps → New GitHub App* (an organisation's
own settings for one it owns): no webhook; *Repository permissions:
Contents: Read and write*, plus *Issues: Read and write* if a Problem takes
requests from the repository ([Take requests from GitHub issues](requests.md)).
Generate a private key, then *Install App* on the one repository. The App's
page shows its *App ID*; the installation's URL ends in its *installation
ID*. The Secret holds the three instead of `token`:

```bash
kubectl -n webshop create secret generic orders-cli-deploy \
  --from-literal=appId=123456 --from-literal=installationId=7890123 \
  --from-file=privateKey=orders-cli.private-key.pem
```

The operator mints an installation token from them and renews it before
it expires; a Secret with both `token` and the App's keys uses `token`.
Copying the image to GHCR (`packagesToken` on a DeployTarget) still needs a
classic token: GHCR takes no installation token.

## Publish a service on GitHub

A `github` DeployTarget does more than copy the release. With `source` it
commits the app's own files at the release's tag into a folder of the
repository, tagged, and makes the GitHub release of that commit; with a
`packagesToken` it copies the release's image to GHCR (a `k8s-manifests`
Unit's, or an `operator`'s with `gitea-release`). The
overlay [config/samples/webshop-github](../../config/samples/webshop-github/)
publishes the webshop's `orders-api` that way, after it ships to the Argo
CD in the cluster. `orders-api` needs a Crew with `tagReleases: true` for that.

> [!IMPORTANT]
> On the chart's Gitea, the release job that builds the image waits until you
> register a runner with the label `image` for the project's organization
> ([What you need](../install/requirements.md#the-cluster)).

Source goes out only with a license and a README at its root, and with no
secret in it. Set `spec.license` (such as `MIT`) on the Project or the Unit
before the Unit is scaffolded; for one that is scaffolded already, commit a
`LICENSE` file to its repository.

1. **The repository and Secret.** Make the repository on GitHub, then the
   Secret `webshop-github` with the key `token` (a fine-grained token for
   that repository alone, *Contents: Read and write*) or the App's `appId`,
   `installationId` and `privateKey`, as
   [above](#ship-each-release-to-its-targets); and, for the image, `packagesToken`, a classic token with
   `write:packages` and `read:packages`:

   ```bash
   read -rsp 'GitHub token: ' GH_TOKEN; echo
   read -rsp 'GHCR token: ' GHCR_TOKEN; echo
   kubectl -n webshop create secret generic webshop-github \
     --from-literal=token="$GH_TOKEN" --from-literal=packagesToken="$GHCR_TOKEN"
   unset GH_TOKEN GHCR_TOKEN
   ```

2. **The target and the entry.** Set your repository in
   [deploytarget.yaml](../../config/samples/webshop-github/deploytarget.yaml)
   and apply the overlay, which adds `webshop-oss` to `orders-api`'s
   `spec.deploy`, after `kind-cluster`:

   ```bash
   kubectl apply -k config/samples/webshop-github
   ```

   ```yaml
   spec:
     github:
       repository: your-name/webshop
       source: {}                 # folder orders-api/, tags orders-api/v0.1.0
       # source: {path: ., tagPrefix: v}  # the whole repository, for one app
     credentialsSecretRef: {name: webshop-github}
   ```

   Unset, the folder is the Unit's name and its tag prefix the folder
   and `/`, so any number of Units share the target; a `cli` Unit
   publishes its files to the release as well, and a service with no
   `packagesToken` publishes its source alone.

3. **Watch it.** Once a release's runs succeed, the entry turns `Deployed`,
   and `status.deploys[].image` names the copy on GHCR
   (`ghcr.io/your-name/webshop/orders-api@sha256:...`):

   ```bash
   kubectl -n webshop get unit orders-api -o jsonpath='{.status.deploys}{"\n"}'
   ```

In the UI, the DeployTarget's page shows the repository, the tags, the
source's folder and tag prefix, the image's name and the keys the Secret
takes (never a value: the UI never reads it); the Unit's page shows
each entry's image.

## Deploy to a cluster with Argo CD

> [!IMPORTANT]
> On the chart's Gitea, the release job that builds the image waits until you
> register a runner with the label `image` for the project's organization
> ([What you need](../install/requirements.md#the-cluster)).

A Unit built with the `k8s-manifests` Deployment (a `service`, `worker`,
`static-site` or `job`) ships to a Kubernetes cluster through Argo CD. The
webshop's four services in [story.yaml](../../config/samples/webshop/story.yaml)
name `kind-cluster`, an `argoCD` DeployTarget that deploys into the cluster
the factory runs on. A Unit is released when it has a Crew with
`tagReleases: true`, and these four come without one:

1. **Argo CD.** The factory never installs it. Its core install (no API
   server, UI or dex) is enough:

   ```bash
   kubectl create namespace argocd
   kubectl apply -n argocd -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.5.6/manifests/core-install.yaml
   ```

2. **The target.** [deploytarget-argocd.yaml](../../config/samples/webshop/deploytarget-argocd.yaml)
   names Argo CD's namespace and project (`argocd` and `default`, the
   defaults) and the destination namespace `webshop-apps`; the webshop's
   kustomization applies it. It needs no Secret: the operator writes
   Applications with its own ServiceAccount, and `Ready` says whether Argo
   CD and the project are there. On the chart's Gitea, set its
   `argoCD.imageRegistry` too, with a login in a Secret, as told below.
3. **The entry.** Each Unit names the target in `spec.deploy`, as
   above. A Unit whose Deployment is not `k8s-manifests` (a `cli`, an
   `operator`) gets `Incompatible`.

Once a release's runs succeed, the operator writes one Argo CD Application
per Unit, named after the Unit's namespace and name: the
repository at the release tag, path `deploy/k8s`, the image CI pushed, by
digest, and automated sync. Argo CD rolls it into `webshop-apps`, and the
operator reads its sync and health back:

```bash
kubectl -n argocd get application webshop-orders-api
kubectl -n webshop get unit orders-api -o jsonpath='{.status.deploys}{"\n"}'
kubectl -n webshop-apps get deployment,service
```

The entry's `phase` goes `Deploying` while Argo CD syncs, then `Deployed`,
with `health` as Argo CD reports it (`Healthy`, `Progressing`, `Degraded`);
a sync Argo CD gives up on is `Failed` with reason `SyncFailed` and Argo CD's
message. Nothing is written to the repository at deploy; a rollback pins
`version` in the entry.

The cluster's nodes pull the image, and they can't resolve the name Gitea has
inside the cluster. Give Gitea an address and name its host in the target's
`argoCD.imageRegistry`, with a login in the target's Secret. The operator then
copies each release's image there. [Deploy to this cluster from Gitea's
registry](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry) has
the fields.

## What an app promises: operations

A Unit's optional `spec.operations` says what the app promises wherever
it runs: how long its backups are kept (`backups.retentionDays`, 0 for
point-in-time recovery only) and the second AWS region they are copied to
(`backups.copyToRegion`; the factory can't ship
such an app to production yet, see [Deploy to AWS](../guides/aws.md#go-to-production)), its recovery objectives (`recovery.rpo` and
`recovery.rto`, such as `15m` or `4h`), and who its alarms tell
(`alerts.email`). Only a Framework that says `readsOperations: true` renders
the block: today the nine AWS Frameworks (`aws-lambda-ts`, `aws-lambda-go`,
`aws-lambda-py`, `aws-ec2-ts`, `aws-fargate-ts`, `aws-static-site-ts`,
`aws-queue-ts`, `aws-schedule-ts` and `aws-event-ts`), none of the
Kubernetes ones. The webshop's Units all run on Kubernetes Frameworks,
so patching the block onto `orders-api` (`python-fastapi`) shows what the
refusal looks like:

```bash
kubectl -n webshop patch unit orders-api --type merge \
  -p '{"spec":{"operations":{"recovery":{"rpo":"15m"},"alerts":{"email":"ops@webshop.example"}}}}'
kubectl -n webshop get unit orders-api \
  -o jsonpath='{.status.conditions[?(@.type=="OperationsApplied")]}{"\n"}'
```

The Unit's page shows the block, and its `OperationsApplied` condition
is False, reason `NotReadByFramework`, naming `python-fastapi`: the
repository holds none of it, so file an issue in the app that changes it, or
leave the block out. A Unit on such a Framework shows no
`OperationsApplied` condition until the block is set, and a Problem's planner
refuses `operations` on it. Take the block off again and the condition goes
with it:

```bash
kubectl -n webshop patch unit orders-api --type json \
  -p '[{"op":"remove","path":"/spec/operations"}]'
```

Leave out what you don't need to say: the factory fills in 35 days, `1h`,
`4h`, no copy and nobody told, without writing them into the Unit. There
is no tier: whether the app runs as `production` or `development` is the
place it is deployed to, and a deploy that says nothing is `development`. A
Problem's planner writes the block on a Unit it makes, from what your idea
states, and never a tier.

On a Framework that reads it, the block renders into the repository when the
Unit is scaffolded, and its `OperationsApplied` condition is True.
Change it afterwards and the
operator renders `infra/operations.ts` again from the new block, opens a
pull request with that file alone, and merges it once CI passes:
`OperationsApplied` is False, reason `Updating`, with the pull request's
address while CI runs, then True, reason `UpdateMerged`, naming the commit.
Failed CI leaves it False, reason `ChecksFailed`, with the pull request;
re-run CI and it merges. A Framework that says it reads the block but
renders no `infra/operations.ts` leaves it False, reason
`ChangedAfterScaffold`: file an issue in the app that changes the file.
So does a change on a Unit that adopted its repository
(`spec.adopt`), reason `AdoptedRepository`: the factory never scaffolded
it, so it can't know whether the file there is one it can render again.

## Publish releases to GitHub

> [!WARNING]
> This is the older way, and it is deprecated: a DeployTarget, as above, does
> the same and more. It keeps working in `v1beta1`. For the apps of a Problem,
> `spec.releases` is still the way, and it sets this field for you
> ([Release an app](releases.md)).
> [design.md](../design.md#publishing-a-release) says how to move over, and the
> Crew's page in the UI links it.

A Crew with `publishReleases` copies each of its releases to a GitHub
repository, with the same tag, notes and files. The factory only adds releases
there and, when you ask for the app's source too, one commit per release
inside the folder you name: it never touches another file.

1. **The token and Secret,** as in steps 1 and 2 of
   [Ship each release to its targets](#ship-each-release-to-its-targets) (a
   token or a GitHub App), in a Secret named `orders-cli-github`.
2. **The Crew field.** [config/samples/first-app/crew-publish.yaml](../../config/samples/first-app/crew-publish.yaml)
   is the first app's Crew with it; set your repository and apply it:

   ```yaml
   spec:
     tagReleases: true          # publishReleases needs it
     publishReleases:
       github:
         repository: your-name/orders-cli   # owner/name on github.com
         tokenSecretRef: {name: orders-cli-github}
       tagPrefix: ""            # optional: "cli-" publishes v0.2.0 as cli-v0.2.0
       latest: true             # optional: false never makes its releases GitHub's Latest
       source:                  # optional: the app's source goes out with each release
         path: cli              # the folder in the repository; "." is the whole repository
         tagPrefix: cli/        # optional; defaults to path + "/", "" for "."
   ```

Once a release's runs succeed, the Crew copies it: the notes are the Gitea
release's, or, when nobody wrote any, the titles of its merged issues, which it
writes on the Gitea release too. It builds a draft, uploads each file, then
publishes it, so a release is never seen half done. Only the last release is
published; one tagged before the previous was published leaves that one to
you, with a Warning Event `ReleaseNotPublished`. Removing `publishReleases`
stops publishing; what is on GitHub stays.

Each release is named after the app and its version, the Unit's
`displayName` (else its name) then the tag, such as `Orders CLI v0.2.0`, so a
repository several apps publish to (each with its own `tagPrefix`) says whose
each release is. GitHub's Latest goes to the release published last; set
`latest: false` on every app but the one people install, and only its
releases take Latest.

**The source.** With `source`, each release also puts the app's source, as of
its tag, into that folder of the repository: everything the Unit's
repository holds at the tag but the factory's own files (`AGENTS.md`,
`docs/agents/`, `.thopus.yaml`, `.devcontainer/`, `.gitea/`). It is one
commit on the default branch that replaces only the folder, so files removed
from the app disappear from it too, and whatever was in it before (a copy made
by hand) is replaced on the first publish; every other file stays. It is
tagged `source.tagPrefix` and the Crew's tag, by default the folder, a slash
and the tag (`cli/v0.2.0`), which is the tag Go looks for, so

Source goes out only with a license and a README at its root, and with no
secret in it. Set `spec.license` (such as `MIT`) on the Project or the Unit
before the Unit is scaffolded; for one that is scaffolded already, commit a
`LICENSE` file to its repository.

```bash
go install github.com/your-name/orders-cli/cli@v0.2.0
```

works once the app's `go.mod` declares `module github.com/your-name/orders-cli/cli`.
A `go.mod` declaring another path is published anyway, with a Warning Event
`SourceNotGoInstallable` that says the path and tag Go expects. The source goes
out first and the release's tag names the same commit, so the release's
*Source code* archive is that app's source. The token needs nothing more than
*Contents: Read and write*; the default branch must take its pushes (no branch
protection the token's user can't pass). Apps sharing a repository each take
their own folder, neither inside the other's; turning `source` on applies from
the next release, and removing it stops publishing the source, leaving what
is on GitHub. With UI actions on, the Crew's release settings (and a Problem's
*Releases published to GitHub*) set the folder and its tag prefix, showing the
tag they make, and the Crew's page links the source at its tag and says each
`Failed` reason in words.

**Reading how it went:**

```bash
kubectl -n webshop get crew orders-cli -o jsonpath='{.status.lastRelease.publish}{"\n"}'
kubectl -n webshop get crew orders-cli -o jsonpath='{.status.conditions[?(@.type=="Published")]}{"\n"}'
kubectl -n webshop events --for crew/orders-cli
```

`publish.state` is `Pending` until the release runs succeed, `Publishing`,
then `Published` with the release's `url` (and `source`, its `commit`, `tag` and
the folder's `url`, once the source is out), or `Failed`. A failure is a Warning
Event `ReleasePublishFailed`, once per reason, and is tried again every
minute, so fixing the cause is enough. The `Published` condition's reason
says what to fix:

| Reason | What to do |
| --- | --- |
| `Waiting` | The release runs haven't succeeded yet; a failed run is published once a re-run succeeds. |
| `SecretMissing` | Create the Secret of step 1, in the Crew's namespace, with the key `token`, or the App's `appId`, `installationId` and `privateKey`; the message names a key that is missing. |
| `SecretUnreadable` | The operator couldn't read the Secret (Forbidden, a timeout); the message says why. Check the operator's role can read Secrets in the Crew's namespace. |
| `Unauthorized` | GitHub refused the token: expired, revoked, or without *Contents: Read and write*. Make a new one and replace the Secret. For an App, GitHub refused to mint its installation token (the message says why): check `appId`, `installationId`, that the private key is the App's current one and that the App is still installed. |
| `RepositoryNotFound` | No such repository, or the token can't see it: check `repository` and the token's *Repository access*. |
| `EmptyRepository` | The repository has no commit to tag; push one. |
| `NoReleaseFiles` | The Gitea release of the tag is missing or has no files: check the tag's release run. |
| `TagTaken` | The repository already has a release or tag of that name the factory didn't make; it leaves it alone. Delete it, or set a `tagPrefix`. |
| `SourceTagTaken` | The repository already has the source tag on another folder tree; it leaves it alone. Delete the tag, or set `source.tagPrefix`. |
| `FolderOverlaps` | Another Crew publishes source to the same repository in this folder, or one inside or around it; the message names it. Both wait until one moves. |
| `SourceTooLarge` | A file of the source is over GitHub's 100 MiB; take it out of the repository, or mark it `export-ignore` in `.gitattributes`. |
| `BranchProtected` | GitHub refused the source commit on the protected default branch: let the token's user push to it, or drop the protection. |
| `LicenseMissing` | Commit a `LICENSE` file at the root of the app. |
| `ReadmeMissing` | Commit a `README.md` at the root of the app. |
| `SecretFound` | The message names the file and line. Take the secret out and replace it. If it is a false alarm, mark the line with `thopus:allow-secret`. |
| `GitHubError` | GitHub failed, rate-limited, or couldn't be reached; it is tried again. |

For `LicenseMissing`, `ReadmeMissing` and `SecretFound`, fixing the cause is not
enough: the source is read at the release's tag, so it goes out with the next
release. This holds for a DeployTarget too.

## What next

- [Alerts from your apps](../alerts.md) turn what goes wrong into issues.
- [How often a Problem's apps release](releases.md#how-often-it-releases)
