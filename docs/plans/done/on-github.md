# GitHub's answers, from GitHub's own runner

GitHub issues #372, #375 and the GitHub half of #369, with what of #362 can go along; steps of #361. Written 2026-12-25.

## Goal

What the issues ask a person to see on GitHub, this repository's own GitHub Actions show for real where a job can,
with nothing but the job's short-lived token and `contents: read`. What is left names why it needs a person.

## Choices

| Choice | Why |
| --- | --- |
| A rendered workflow's job becomes a composite action (`hack/job-action`), and a job of `on-github.yml` uses it | A scaffolded repository's workflow can't be started from this one: `uses:` takes only workflows committed here. A script that reads the `run:` steps would have to evaluate `if:` and `${{ }}` itself. In an action, GitHub's runner does, so conditions, outputs and shells are the real ones |
| The converter refuses what it doesn't know | A template's new key would otherwise be left out quietly, and the green run would show less than it says |
| The checkout runs, and the render then takes its place | The pinned checkout leaves its traces (the workspace's owner, its Git configuration), which later steps meet in a real run |
| Releases go to the adapter's fake GitHub, served over TLS as an Enterprise Server, with a real registry behind it | A release run writes a release. The owner allows none here, and the job's token stays read-only. The templates support an Enterprise Server, so nothing in them is changed for the test |
| For github.com, the release job asks the real `ghcr.io`, and attaches to the stand-in | What GHCR answers a job's token for an image that isn't there is what #375 wants recorded, and asking writes nothing |
| thopus's own `PublishImage` pushes the archive | It is what pushes it in production, and `install.yaml` must name what it pushed |
| One required check, *On GitHub*, for the workflow | The matrix's rows come from the templates, so a list of their names would go stale. `hack/check-workflows.sh` allows it only for a job that needs every other and reads each result |
| A Go render asks for the Go its image has | A workflow names the last release's toolchain image. Between releases main's templates can ask for a newer Go, which no released pair does. `hack/on-github.sh` then lowers the `go` line of the render's `go.mod`, says so in *Render*'s log, and changes nothing else |
| The literal `ubuntu-latest` | The evidence is about the hosted runner. No job may write, which the script checks too |

## What the first run found

| Found | Issue | Fixed in |
| --- | --- | --- |
| Git refuses the checkout in a job's container ("dubious ownership"): the runner's user owns it and the job is root. A change to `docs/` alone ran every step, and an operator's `make check`, which asks Git what changed, always failed | #369 | Every template's GitHub workflow, `TestGitReadsTheCheckout369` |
| The image of a Python Unit can't be built for arm64: the build stage copied the target platform's `uv` | #375 | `k8s-manifests` v1.16.0, `TestDockerfilesRunOnlyOnTheBuildPlatform` |
| `ListClosedIssues` returned none where the newest closed ones are all pull requests, so a triager saw no closed issue | #362 | The GitHub adapter, `TestIssuesOnGitHub`, "closed issues are found behind newer closed pull requests" |
| A page of issues over 1 MiB was cut off, so listing the issues of a repository with long ones failed | #362 | The GitHub adapter's `maxBody`, as GitLab's; `TestIssuesOnGitHub`, "a page of long issues is read whole" |
| The fake GitHub answered no call while a release file was still being read, so thopus, which reads the archive as it pushes the image, waited for ever. Now it redirects to the file, as GitHub does | #375 | `githubtest`, `TestStandinServesWhileAFileDownloads375` |

Beside these, a run of the repository's own tests found a failed issue's Event told twice when the status that lists it
met a conflict: it waits for that status now, as the round's own Events do (#532, `TestIssueFailedEventOnce`).

GitHub's answers for a repository that is missing or out of sight are the ones thopus assumes: 404 with a token it
takes, 401 with one it refuses, and 401 to Git without one (#372).

## Steps

1. [x] The fake GitHub makes releases, takes and deletes files, and has the registry's token endpoint.
2. [x] `hack/job-action`, `hack/github-standin`, `hack/on-github.sh`, `on-github.yml`.
3. [x] A green run, and what it found fixed.
4. [x] The evidence in `docs/screenshots/manual/github/`.

## What stays a person's

| Issue | Left | Why |
| --- | --- | --- |
| #372 | The same question with a personal access token | A job's token is an App's installation token; the operator's is a classic one, which only a person has |
| #369 | The check started by a pull request and required by a branch rule; GitLab | It takes a repository of its own, with a rule on `main`. GitLab is another host |
| #375 | A pushed tag that starts the workflow; the release, and the package linked to its repository, on GitHub; a real Enterprise Server | Each writes to GitHub, or needs a server |
| #362 | Every suite that writes: repositories, pull requests, issues, webhooks, Actions settings, the agents' App | They need an organization's owner and an App |

## Done when

*On GitHub* is green on the pull request, and `docs/screenshots/manual/github/` has what it printed.
