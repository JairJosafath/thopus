# Release and deploy an app

A release is a version of your app, and an environment is a place it goes. You name the places once, and thopus ships
every new version there.

![One release, v0.2.0, and the four places it can go: a GitHub repository, a GitLab project, a cluster through Argo CD, or an AWS account. A production place waits for your yes.](../drawings/four-places.svg)

Deploys and publishing are [Tested against fakes](../reference/status.md).

## Turn releases on

On the app's page, under *Ask for a change*, write "Release the orders API." The planner turns its releases on. From
then on merged work goes out [once a day](schedules.md#choose-when-releases-go-out), at 18:00 UTC.

A crew that you wrote yourself has *Tag releases* and *Prepare releases* on its own page. Turn on both, and put its issues in
a [milestone](../concepts/releases.md#a-release-is-a-milestone) with a due date and a version as its title, such as
`v0.1.0`. Without a milestone nothing is released.

> [!IMPORTANT]
> On the Git host that comes with thopus, a part that builds a container image releases nothing until whoever runs the
> cluster [registers an image runner](../operate/gitea.md#build-container-images). That is a part shipped with
> `k8s-manifests`, one of type `operator`, and one on `aws-fargate-ts`.

### Turn releases off

On the app's page, tab *Settings*, press *Stop publishing* under the part, if it is there. Then turn off *Tag releases* and
*Prepare releases* on the crew's page.

## Add an environment

[`after v0.34.1`](../reference/status.md) Go to **Settings**, **Environments**, and press *Add an environment*:

![Two environments: staging, for development, where every release ships by itself, and prod, for production, where a person approves each version](images/crop-environments.webp "Staging and production. Demo data.")

| Where | You give | The token |
| --- | --- | --- |
| GitHub releases | The repository, such as `your-name/orders-api` | Fine-grained, with *Contents: read and write* on that repository alone |
| GitLab releases | The project | A project access token, role *Maintainer*, scope `api` |
| AWS | The region and the account number | An access key: [prepare the account](aws.md#1-prepare-the-account) first |

The repository or project needs a first commit. For the container image of a part, GitHub also takes a *Token for images*:
a **classic** one with `write:packages` and `read:packages`.

Whoever runs the cluster [adds one that ships through Argo CD](../advanced/deploys.md#deploy-to-a-cluster-with-argo-cd). It
then stands in this list too.

*Remove* takes an environment away, once no part goes there. What runs there keeps running, and costs.

### Choose who approves

| *Approval* | What happens |
| --- | --- |
| As usual | Production waits for a person, development doesn't |
| A person approves each version | Every version waits, in development too |
| Every release ships by itself | Nothing waits, also not in production |

To change it later, press *Change* beside the environment.

## Choose where an app goes

[`after v0.34.1`](../reference/status.md) Open the app, tab *Settings*. *Where it goes* is at the top:

![Where it goes, on an app that goes nowhere yet. One button sends it to staging, then prod. Another lets you choose](images/crop-where-it-goes.webp "One environment of each kind, so one click is enough. Demo data.")

Press *Send it to staging, then prod*: the button has your environments' names. Every part of the app now goes to staging,
and to production once staging runs it:

![The road of release v0.2.0. thopus ships it to staging by itself. Once staging runs it, the version waits until you approve it, and then thopus ships it to production. A deploy that fails, in either place, becomes a proposed issue. When you accept it and put it in the next release's milestone, agents repair it, and the repair ships with that version, by the same road.](../drawings/release-road.svg)

| Want to | Press |
| --- | --- |
| Use another order | *Choose where it goes*: up to five places, each at once or once an earlier one runs the version |
| Send a new part along | *Send it the same way*, beside its name. Until then it goes nowhere |
| Send one part somewhere else | *Send it somewhere else*, on the part's page under *Where it ships* |
| Take a place out | *Change where it goes*. No new version goes there. What runs there keeps running, and the form says where to stop it |

A part that can't go to a place is named, with why. It isn't sent to what comes after that place either.

**Nothing arrives?** The app says what is missing: an environment, one that is ready, or releases that are turned off, with
*Turn releases on* beside it.

## Approve a version

Open *Decisions*, or the part's page, and press *Release to production*. In [chat](matrix.md), answer
`approve v0.2.0`:

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](images/crop-decision-production.webp "A version waits under Decisions. Demo data.")

## Go back to an earlier version

You can always ask for a repair: "Reorder charges twice since v0.3.0, undo that change." It ships as the next version.

To put the old version itself back ([`after v0.34.1`](../reference/status.md)):

1. Open the part. Under *Where it ships*, press *Go back to v0.2.0* at the place that has the bad version. The button names the
   version that ran there before.
2. Choose another version if you want one, and read what it means.
3. Press the button again. In production, this is your yes for it.

![Going back in production from v0.3.0 to v0.2.0. You press Go back to v0.2.0, and production runs v0.2.0. The newer release v0.4.0 waits until you press Follow new versions again.](../drawings/go-back.svg)

**Your data is not put back.** A version that can't read today's data may fail.

**Newer versions wait** at that place, and at each place that comes after it, until you press *Follow new versions again*. In
production the newest one then waits for your yes. A page of releases, on GitHub or GitLab, has no such button: it keeps
every version.

## Publish to GitHub or GitLab

What goes public, and what stays yours:

![What a release puts on GitHub. The notes and files go there with either entry. The code goes only with source on a target, and without the agents' files. The image goes to GitHub's registry only from a DeployTarget whose Secret has a packagesToken. Issues, pull requests and the agents' files stay in your repository.](../drawings/goes-public.svg)

Use an environment, as above, or the app's page, never both for the same part and repository.

[`after v0.35.0`](../reference/status.md) Open the app, tab *Settings*, *Releases on GitHub*, and press *Publish releases on
GitHub*:

| Field | What to give |
| --- | --- |
| *Show its newest release as Latest* | Off for all but the part that people install |
| *Put a word before each version* | When several parts share a repository: `cli-v0.2.0` |
| *Put its source there too* | A folder, without the agents' files. Needs a licence, a README and no secrets |
| *Take requests from the issues there* | [Whose issues are requests](requests.md#from-github-issues) |
| *Token* | The form links to where you make it |

The token goes to GitHub and nowhere else, and no page shows it again. *Stop publishing* leaves what is on GitHub. Both need
the right to [change the project's settings](../operate/access.md#who-can-do-what).

## When it doesn't work

*Decisions* shows a deploy that failed, and the part's page says why:

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete`, `CredentialRefused` | **Settings**, **Environments**, *Replace the token*. For the app's own releases: the same button on the app's page |
| `Unreachable` | Nothing: thopus tries again |
| `Incompatible` | This part can't ship to that kind of place |
| `EmptyRepository` | Push a first commit |
| `PrerequisiteMissing`, `ReleaseNotFound`, `NameRejected` | The message says what is wrong. thopus tries again |
| `FolderOverlaps` | Two parts publish to one folder: change one of the two |
| `TargetDiffersFromProblem` | The crew publishes somewhere else than the app says. The crew's page settles it |
| `ArtifactMissing`, `DeployFailed`, `SyncFailed` | Repair, then release again |
| `LicenseMissing`, `ReadmeMissing` | Add the file, then release again |
| `SecretFound` | Take the secret out **and replace it with a new one**: the old one stays in the Git history. Then release again |
| `NoRelease` | No release has all its CI runs green yet |
