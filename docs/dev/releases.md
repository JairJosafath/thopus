# Releases

When thopus is released, which number a release gets and what may not go out. The owner cuts each one with
a button, or an owner's session with one command ([Governance](../../GOVERNANCE.md#what-agents-decide)).

| To | Go to |
| --- | --- |
| decide whether to release | [When](#when), [Which number](#which-number), [What waits](#what-waits) |
| publish the factory's numbers | [The numbers](#the-numbers) |
| release | [Cut a release](#cut-a-release) |
| go on after a release that stopped halfway | [When it stops halfway](#when-it-stops-halfway) |
| see why *Release* failed | [What the tag starts](#what-the-tag-starts), [The GHCR packages](#the-ghcr-packages) |
| see whether a release installs | [Check a release](#check-a-release) |

## When

- **As soon as there is something to ship.** A tag `vX.Y.Z` goes on main once a `feat` or a `fix` has
  landed since the last tag, main is green and nothing half-built would ship. There is no daily limit,
  and changes aren't saved up for a bigger release.
- **A fix doesn't wait** for anything else that is under way.

## Which number

| Since the last tag | The next release |
| --- | --- |
| at least one `feat` | minor, `0.33.2` to `0.34.0` |
| only `fix` changes | patch, `0.33.2` to `0.33.3` |

This holds before 1.0. [What 1.0 means](../../ROADMAP.md#what-10-means) is in the roadmap, and a change to
the API follows [its own rules](../design.md#compatibility).

## What waits

A release never ships a half-built feature that users can see. When main already shows it, as a box in
the UI or a value of the chart, and the step that turns it on is still in progress, the release waits for
that step.

Two releases go out anyway, and their notes say what is a preview:

- one that a reporter waits for;
- a security fix: a change that fixes a reported vulnerability, or one that a scanner (govulncheck, Trivy
  or CodeQL) finds reachable. A new version of a dependency with no finding doesn't count.

## The notes

*Release* drafts them with `hack/release-notes.sh`, from the pull requests merged since the last published
release, in the categories of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). It counts a merge
commit ("Merge pull request #N") and a squashed one, whose title ends in `(#N)` (#896). Left out are a
pull request that only touches the project's own files, such as `hack/` and `docs/dev/`, and one of type
`chore`, `ci`, `test` or `docs`, unless it is a security or a breaking change.

## The numbers

A release goes out with [the factory's own numbers](../design.md#measuring-the-factory): how many changes
its agents merged, how many without a person's commit, and what one cost. Whoever's `kubectl` reaches the
factory makes them, before the release is cut:

```sh
hack/publish-results.sh vX.Y.Z --projects factory
```

It reads the cluster, shows the page, writes README's numbers and prints the commands that open the pull
request. It changes nothing on the cluster and pushes nothing.

| What | Leaves the cluster |
| --- | --- |
| Counts, shares, times and costs of the projects you choose | yes |
| The names of public models | yes |
| Projects, repositories, Tasks, pull requests, Agents, Scorers, other models | only with `--names` |
| What the install used and paid | never by this script |

- **Which projects?** Without `--projects`, a cluster with several lists them for you to choose from.
- **Which period?** Since the release before. `--from first` counts from the first Task.
- **Refused?** It says why: fewer than five changes, no cost reported, or a script that played the agent.
- **No report?** `hack/release.sh` and *Release* remind you, and release all the same. README keeps the
  numbers of the newest report, with its dates.

No one types a number. `go run ./hack/results` writes README, the docs site's first page and the report's
page from `docs/results/<tag>.json`, and the checks fail when they differ.

## Cut a release

There are two ways. Both end in a tag `vX.Y.Z` on a commit of main that names the version, and *Release* on
that tag.

| | Who | From |
| --- | --- | --- |
| [The button](#the-button) | the owner alone | GitHub's page, a phone's too |
| [A tag pushed by hand](#a-tag-pushed-by-hand) | the owner, or a session of theirs | a computer |

### The button

1. **Main names the version.** Merge a pull request with what `hack/release.sh --bump X.Y.Z` changes. An
   agent may make it.
2. **Press.** On GitHub: *Actions*, *Cut a release*, *Run workflow*. Leave the branch on `main`, type the
   version that main names, such as `0.35.0`, and press *Run workflow*.

The workflow (`.github/workflows/cut-release.yml`, `hack/cut-release.sh`) tags the commit that was main's
newest at the press, and starts *Release* on the tag. It does nothing when:

- someone other than the repository's owner pressed it, or re-ran it, or it runs on another branch;
- the typed version isn't the one main names (`hack/release.sh --check`), so a press by mistake is harmless;
- the version is released, or its tag is there and *Release* ran for it;
- main isn't green: for each workflow that runs on a push to main, its newest run up to that commit must
  have succeeded. *On GitHub* doesn't count, as after a bump it waits for this very release.

**Agents never start it**, nor *Release*, whatever token they hold. **What the check of who pressed can't
tell:** GitHub names the account, not the person. A token of the owner's counts as the owner, so an agent
that holds one would pass. The check also doesn't hold back someone who may write to the repository: they
could push the tag itself. It guards against a mistake.

It needs no secret: the run's own token makes the tag. Such a tag starts no workflow, so the button starts
*Release* on it, as *Run workflow* with the tag would. The version, the checks, the signatures' identity
(`release.yml@refs/tags/vX.Y.Z`) and what is published are the same as for a pushed tag. *Docs* waits for a
pushed tag's *Release*, so a started one starts *Docs* itself, last. In a fork that an organization owns nobody
is the owner, so the button does nothing there; push the tag by hand.

### When it stops halfway

A tag never moves, and nothing here deletes one.

| What you see | What to do |
| --- | --- |
| *Cut a release* failed, and there is no tag | Read its message, and press again once that is solved |
| The tag is there, and *Release* never ran for it | Press again with the same version. It starts *Release* on the tag where it is, also when main has moved on |
| *Release* failed by chance: the network, a full disk, a denied push | Open that run, *Re-run failed jobs* |
| *Release* failed because of the code | Fix main, name the next patch there, and press for that one. The next notes carry what the failed tag did |
| *Release* published, and *Start Docs* failed | Open that run, *Re-run failed jobs*, or run *Docs* on main |

If main names a later version by the time you press again, the version of the halfway tag no longer passes.
Release the later one, or start *Release* yourself: *Actions*, *Release*, *Run workflow*, with the tag in
place of the branch. *Release* refuses a start on a branch, on a tag that is released, and by anyone but the
owner and the button.

### A tag pushed by hand

An owner's session can cut a release with one command
([GOVERNANCE.md](../../GOVERNANCE.md), "What agents decide"):
`hack/release.sh minor`, `patch` or `X.Y.Z`. From origin/main, in a worktree
of its own, it names the version in `dist/chart/Chart.yaml` and in
`docs/getting-started.md` (its `VERSION` and the release its prose names) and
in each page under `docs/getting-started/` that sets a `VERSION` (the
upgrade's),
merges that bump as a pull request of its own with a merge commit, and pushes
the tag `vX.Y.Z` on the merge commit, so the guide at a tag installs that
tag's release (#370). It refuses a version that isn't above the chart's, or
whose tag already exists. The tag starts *Release*, which first runs
`hack/release.sh --check vX.Y.Z` and builds nothing when the chart or the
guide names another version; `hack/release_test.sh` holds both to that, and
`test/chart/guide_version_test.go` keeps main's guide on the chart's version.

### The checks of the bump

The bump names a release that is made only after it is merged, and two checks ask GitHub and GHCR for the
release that a commit names: *On GitHub* and *Quickstart*. `hack/release-to-test.sh` tells them which one to
ask for (#896):

| Where | They ask for |
| --- | --- |
| The bump's pull request | The newest published release. A warning on the run says that the new one was **not** tested |
| Main, at the bump's merge | The new release. *On GitHub* waits for *Release* to publish it, up to two hours, and fails if it doesn't. The button doesn't wait for it |
| Any other pull request or push, the schedule, a run by hand | The release the commit names, published or not |

- **What is a bump?** A pull request whose chart version is above its base's and has neither a published release
  nor a tag. A tag without a release is one whose *Release* failed, so the checks fail on it.
- **Release took longer than two hours, or the button was pressed later?** Main's *On GitHub* is red. Once the
  release is out, re-run it.
- **Another pull request in that hour?** It asks for the new release, so it can fail until that is published.
  Re-run it then.

A release that deprecates a version gives its drop issue the date: once the
release is published, the session that cut it writes the earliest drop date (the
release's date plus 90 days) into that issue's body. The CRDs' warnings,
the guide and the chart's README name the rule ("a release 90 or more days
after vX.Y.Z"), never the date (#1983). No version is deprecated today:
every kind is served at `v1beta1` alone, `v1alpha1` dropped before thopus's
first release (#1963).

## What the tag starts

A pushed `vX.Y.Z` tag runs the *Release* workflow, and [the button](#the-button) starts it on the tag it
made. Its first job, *Full
check*, runs `make check FORCE=1` (every step, on every package, past every
cache), `make check-generated` and `make test-gitea`, whatever the weekly full
check of main said (#127, #886): a tag whose full check fails is not a
release. Beside it, *Images* builds the operator, UI, toolchain, agent and
runner images for [each platform](#one-name-for-each-platform). Once both have
passed, *Build and publish* pushes the images and the chart to GHCR and creates the GitHub release ([plan](../plans/done/release-workflow.md)), its
notes drafted by `hack/release-notes.sh` from the pull requests merged since
the previous release. The previous release is the highest published release
below the tag (`hack/previous-release.sh`; drafts and prereleases don't
count): a tag whose *Release* failed has no release, so the next notes carry
what it did. The tag must be the `version` of `dist/chart/Chart.yaml`, or
*Release* stops; the commit that bumps it bumps `VERSION` in
[getting-started](../getting-started.md) too, so the guide at a tag installs
that release (`make check` holds the two together).

Before the images and the chart it pushes each template of
`templates/versions.txt` that has no tag yet to this repository, as
`<name>/<version>` with that template's files alone (`go-cli/v1.4.0`,
`hack/seed/push-templates.sh`, #779): the default of the chart's
`catalog.templates.url`. A tag is never moved. "WARNING: ... with other files"
in that step means a template changed without a new version: bump it in the
next release. The tags stay when the release fails, and a rerun finds them.

A release builds on the self-hosted runners' Docker, whose build cache a rerun
reuses, so a step that leaves a broken layer fails every rerun too. Every
image it builds starts from bases pinned by version and digest
(`hack/check-pinned-images.sh`, in `make check`, #919), except the agent and
runner images' `${BASE}`, our own toolchain image built in the same run; to
take a newer base, bump the tag and its digest together (`docker buildx
imagetools inspect IMAGE:TAG` prints the digest). The UI's `npm ci` step fails unless every native binding the
lockfile lists for the platform is installed (`ui/scripts/check-native.mjs`):
npm skips an optional package it fails to fetch without failing, which broke
v0.19.0 (#912). Every download in those Dockerfiles retries, since the
runners share a busy device and one TLS handshake timeout failed v0.28.1
(#1494): curl takes `--retry 5 --retry-all-errors` and writes to a file, as
a retried transfer piped to `tar` would arrive twice; `go install`, `go get`,
`go mod download`, `setup-envtest use` and `apk add` run under a `retry`
shell function that the same `RUN` defines; apt-get sets `Acquire::Retries`
and npm `--fetch-retries` (`hack/check-download-retries.sh`, in `make
check`).

### One name for each platform

Each image is one name and tag for `linux/amd64` and `linux/arm64` (#780,
[plan](../plans/done/arm64-images.md)).

| Step | What it does |
| --- | --- |
| *Images amd64*, *Images arm64* | Each builds on a machine of its platform, with a token that can only read |
| `hack/check-images.sh` | Each image is for that platform, is labelled, and its programs start there |
| `syft` | One SBOM per image and platform |
| `hack/push-release.sh` | Pushes `X.Y.Z-amd64` and `X.Y.Z-arm64`, refuses one with a layer that isn't compressed (#902), then the index `X.Y.Z` of the two |
| `cosign`, provenance | Bound to the index's digest; the platforms' images are signed too |

- **Which to pin?** The digest of `X.Y.Z`, the index's. It covers both platforms.
- **One platform fails?** Nothing is published.
- **`env-android` is for amd64 alone.** Google publishes the Android emulator and build tools for Linux on
  x86_64 only. The release's `AMD64_ONLY` names it.
- **A new version of a tool?** Take both sums from its publisher's list. They stand side by side in the
  Dockerfile.
- **A new image?** Add it to `IMAGES`, to the build and to `hack/check-images.sh`.
- **A new base?** Pin the digest that `docker buildx imagetools inspect` prints first. One platform's own
  fails the check on the other.

The arm64 runner is GitHub's hosted `ubuntu-24.04-arm`, as no device is one. `hack/check-workflows.sh` lets
only this job name it.

## Check a release

No agent touches a cluster, so a workflow installs a release. Once *Release* has
published `vX.Y.Z`, *Verify Release* (`.github/workflows/verify-release.yml`)
checks it twice, each on a Kind cluster of its own, building nothing.
*Release* dispatches it on main, with `from` empty, for every minor it
publishes (`vX.Y.0`, #1105); `hack/check-workflows.sh` keeps that step and its
condition, and the last step of each workflow, under `if: always()`, that
removes the images it built or pulled from the device's Docker ("Disk space
on WSL"). A patch isn't checked: it ships a fix within the hour on the
upgrade path its minor checked. A human checks any other release by hand:
Actions → Verify Release → Run workflow, or `gh workflow run
verify-release.yml -f tag=vX.Y.Z`. Agents never dispatch it. A failed run on
main files (or comments on) `Release vX.Y.Z fails its check`, ready and
`priority/1`, as for a red main.

The install check installs the published chart and images on a fresh cluster,
waits for the seed's repositories, the runners, the manager and the UI, and
scaffolds the release's `orders-api` sample. Then it follows
[getting-started](../getting-started.md) for the first app: the `ghcr` pull
Secret on `webshop`'s `default` ServiceAccount (it pulls `agent-go` through
it) and `config/samples/first-app/`, set to the release's agent tag and
template refs, until `orders-cli` is scaffolded and its Crew is `Idle`; no
Claude Agent runs, as CI has no Claude token. A tag without `first-app` skips that
part and says so. Then it follows the guide's *Without a token* command for
command: a Problem on the chart's Agent `stand-in` plans, its Crew's stand-in
Tasks merge the issue and "Prepare v0.1.0", the Crew tags `v0.1.0` and the
release run puts the binaries and `SHA256SUMS` on the Gitea release, in up to
75 minutes (#1083). `test/chart/verify_release_guide_test.go` holds that step
to the guide's commands. A tag before v0.24.0, whose stand-in releases
nothing, stops at the Crew's first Task; from v0.24.0 on a Crew without
`tagReleases` fails the step (#1240). Publishing to GitHub isn't checked: it
needs a repository and token of the owner's (#1216).

The upgrade check takes the path a device takes: `helm upgrade` from the
release it already runs. It installs the previous release (the highest
published release below this one; the summary names any tag it skipped for
having none) the same way, with its own `orders-api` sample and its
`first-app` (else the guide's) until `orders-cli`'s Crew is `Idle`, notes what
is there,
and `helm upgrade`s to the new release with the same values. Then it checks
that the CRDs are the new chart's (`kubectl diff` against the CRDs it
renders), that every earlier `thopus` and `c4catalog` object is still
there with its phase and its `Ready` condition, that the new manager logs no
`Reconciler error` in its first two minutes (optimistic-lock conflicts
aside), that Secrets `gitea-admin` and `gitea-runner` are unchanged (one
exception: a `gitea-runner` that held an instance token before, with no
`factory.thopus.io/token-owner` annotation, is replaced once by the templates
organization's token the seed stores, and the check wants that one to be
there after), and that
every Gitea repository is still there with its earlier head commit (the seed
may add template tags). The chart up to v0.12.0 recreated its GitProviders,
catalog and Agents as hooks on every upgrade; later ones have the seed apply
them in place, keeping their uid, but objects are still matched by kind,
namespace and name, not uid. On the first release there is no previous one, and the
check is skipped and says so. A release whose chart has no catalog (v0.3.0 and
older) has no `first-app` of its own that works on it, so either check takes
the newest samples that made their own catalog and Agents, from history.

*Cluster Checks* (`.github/workflows/cluster-checks.yml`) runs beside them: what a person would else check
by hand on a throwaway cluster (#361). Its five jobs run `hack/cluster-checks.sh` on Kind clusters of their
own: requests from a fake Linear, an agent outside the cluster (the client, then the real Claude Code on a
scripted model), approval, chat and uninstall; an image
runner, and a backup restored on a new cluster; shared storage on three nodes; upgrade and rollback; an upgrade
across an API break, which the chart must refuse. A
failure reddens the run and files no issue. A check that fails saves what the cluster was doing at that moment into
the run's artifact, in `CHECK-failed`: the operator's and the CI runners' logs, the pods, the events, the project's
objects and Gitea's queue, without a Secret's values. To run it alone: `gh workflow run cluster-checks.yml -f
tag=vX.Y.Z`. On a pull request that changes the checks, and on main every Monday, it checks the code itself: one
job builds it as the next release, into a registry of the run's own (`hack/checkout-release.sh`), and
nothing is published. What needs a real account, model or screen is a [sitting](manual-checks.md).

Their results are the run's job summaries and the artifacts
`release-vX.Y.Z-install` and `release-vX.Y.Z-upgrade` (Actions → Verify
Release). When a dispatch on main fails it files `Release vX.Y.Z fails its check` (`status/ready`, `priority/1`), or
comments on the open one; the issue says which check
failed and if the runner ran short of memory or disk. A dispatch on another
branch only reports in its run. Any published release can be checked; add
`--ref <branch>` to try a branch's workflow, and `-f from=vA.B.C` to upgrade
from another release than the one below (the same tag upgrades it to itself,
which tries the check's own steps). The install check takes the `first-app` samples from the ref it runs on, so on main it checks
the guide's current samples against that release.

An upgrade from v0.2.0 is one Verify Release no longer takes: from v0.4.0
on it upgrades from the release just below. What that upgrade alone runs is
the chart's pre-upgrade hook `templates/gitea/keep-secrets.yaml`, which marks
the Secrets `gitea-admin` and `gitea-runner` that a chart up to 0.2.0 rendered
`helm.sh/resource-policy: keep`, so the upgrade keeps Gitea's admin password
and runner token. It renders only on an upgrade whose `lookup` finds those
Secrets owned by the release, so no `helm template` shows it. `make test`
covers it in `test/chart`: `helm template --is-upgrade --dry-run=server`
against envtest's API server, holding such Secrets, must render the hook for
the release's own Secrets alone and nothing on an install; the test creates
what it renders and, as the hook's ServiceAccount, does what its Job's
`kubectl annotate` does; and the seed image the Job runs must still install
kubectl. What it leaves to a node, the Job's pod running, was checked by hand
on Kind in #329; `gh workflow run verify-release.yml -f tag=vX.Y.Z -f
from=v0.2.0` runs the whole upgrade again.

## The GHCR packages

*Release* pushes each image to `ghcr.io/<owner>/<repository>/<name>` and the
chart to `.../charts/thopus` with the workflow's `GITHUB_TOKEN`, through
`hack/push-release.sh`. A push GHCR refuses fails with `error from registry:
denied`, after the layers went up, when GHCR denies the manifest.

**A first release may hit it once.** v0.32.0 was denied twice: on
`operator` in its first attempt, on `gitea-runner-base` in its second. The
package list showed `gitea-runner-base` created at the second its push was
denied, linked to this repository, by that push itself; six other new
packages pushed fine in the same run, and `operator`, which the first
attempt created, pushed in the second. GHCR can deny the first push of a
package it is creating that moment. So each push that fails is tried again,
up to 4 times, 15, 30 and 60 seconds apart (`PUSH_TRIES`, `PUSH_WAIT`); a
retry is a `::warning::`, and a push that passes on one is a release like
any other.

**What the error says.** `hack/push-release.sh` pushes every image and the
chart whatever happens to the others, then fails the step with one
`::error::` per package still denied after every try, naming the package
and its settings page,
`https://github.com/users/<owner>/packages/container/<repository>%2F<name>/settings`
(`orgs/` for an organization). On that page, *Manage Actions access*:

- If this repository isn't listed with the *Write* role, add it (*Add
  repository*, role *Write*). That is a package that existed before this
  repository pushed to it, under the owner and not connected to it: the
  token may create a package but not write to such a one, and no workflow can
  grant itself the access, so it is the owner's step, once per package.
  *Release* holds no long-lived token to get around it.
- If it is listed with *Write*, as a package this repository created is, the
  denial was GHCR's, and longer than the retries.

Either way, re-run the failed jobs: what pushed pushes again to the same
digest. A push that failed another way (the network, a timeout) gets its own
`::error::` without a settings page.

**Packages stay connected.** Every Dockerfile *Release* builds labels its
image `org.opencontainers.image.source` with the repository (`ARG
IMAGE_SOURCE`, defaulting to `https://github.com/JairJosafath/thopus`;
*Release* passes its own repository, so a fork's images name the fork, and
checks each image's label before anything is pushed), and GHCR connects a new package
to the repository its label names, whoever pushes it first. The chart's
first `sources` entry is its label: `helm push` writes it as the same
annotation, and *Release* sets it to its own repository before packaging.
`hack/check-image-source.sh` (in `make check`) fails on a Dockerfile
*Release* builds that lacks the label.

GHCR reads the label only from a single image's config, never from inside an
index. The owner pushed a labelled image with `docker buildx` and its default
attestations, which push an index, and the packages came out unconnected. So
*Release* builds with `--provenance=false --sbom=false` and pushes one
manifest per image and platform (its SBOMs and provenance are attested
separately, after the push), which connects the package, before the index of
them; and `make docker-buildx`, which pushes a multi-platform index,
sets the source as an annotation on the index and on each manifest too
(`--annotation "index,manifest:org.opencontainers.image.source=..."`). Do the
same in any push of your own: a single-platform `docker build
--provenance=false` and `docker push`, or that annotation.

**A package made by hand needs the access granted.** A package someone
creates outside *Release* (a person's push with their own token, or a push
whose label GHCR didn't read) is not writable by this repository's
`GITHUB_TOKEN` until its *Manage Actions access* lists this repository with
the *Write* role. Add it there before the next release, or *Release* is
denied the package and names it.

**Why there is no preflight.** A check before the hour-long build would have
to tell, for each package, whether this run's token may write to it, and
leave nothing behind. GHCR's token endpoint doesn't tell: it granted push to
`gitea-runner-base`, and its layers went up, before the manifest was denied.
Only a manifest `PUT` asks the question that fails, and one that succeeds
leaves a version in the package; a `PUT` of a manifest whose blobs don't
exist might be refused for either reason, in an order GHCR doesn't document.
And a transient denial of a package that doesn't exist yet is no preflight's
to see. So *Release* retries at the push, and names in one run every package
that still fails.

## Support

Only the newest release gets fixes ([Security policy](../../SECURITY.md#supported-versions)).
