# Feature status

With real models there is one recorded change, made by thopus 0.3.0, and most
connections to other services have only met an imitation. This page says how far each
part has been tested, as of thopus 0.33.2.

## What the levels mean

| Level | It means |
| --- | --- |
| **Run for real** | A real model or service did it, and there is a record. It worked at least once, on the version named |
| **Run with stand-ins** | A real install and cluster; a script played the model. Says nothing about what a model writes |
| **Tested against fakes** | Against an imitation of the service. The first real use can surprise |
| **Not tested** | No recorded try. Try it where it can do no harm |

A higher level includes the ones below. If a feature that is "tested against fakes" works
for you, [report it](../help/support.md).

## Known problems

| Versions | What goes wrong | What to do |
| --- | --- | --- |
| v0.33.0 to v0.33.2 | TypeScript, Python and AWS parts in a shared repository fail their own checks | [Read before your first app](../help/troubleshooting.md#parts-fail-their-checks-on-v0330-to-v0332) |
| v0.34.0, v0.34.1 | On Gitea, parts without an image release no files | [Mend them](../help/troubleshooting.md#a-release-has-no-files) |
| v0.33.2 and older | [Restoring a backup](../operate/backup.md) of the built-in Gitea stops with `can't rename '/var/lib/gitea'`; what was there stays | Keep the backup, and restore it with the next release's `restore.sh` |
| v0.33.2 and older | On Kubernetes 1.33 and later, [deleting a project's namespace](../install/uninstall.md) can hang for up to two hours | Wait: it ends by itself |

## The loop

| Feature | Level | How it was checked |
| --- | --- | --- |
| Issue to merge on the built-in Gitea, with Claude Code | Run for real, 0.3.0 | [One pull request](../concepts/what-is-thopus.md#a-real-change), about four minutes. No later run is published |
| Idea to release `v0.1.0`: plan, scaffold, build, review, merge, release on Gitea | Run with stand-ins | A new Kind cluster, each minor release |
| The [quickstart](../getting-started/quickstart.md) without a key | Run with stand-ins | GitHub's Linux runner, weekly and each checked release |
| The quickstart with `--key` | Not tested | No run |
| The quickstart in WSL | Run with stand-ins | One Windows 11 machine by hand, and GitHub's Windows machine, weekly |
| The quickstart on ARM Linux, from 0.34.1 | Run with stand-ins | GitHub's ARM machine, weekly, on images built from the code |
| The quickstart on macOS | Tested in parts | On GitHub's Intel Mac: its dry run, and what it says when port 8080 is taken. No cluster yet |
| [Specs](../guides/write-issues.md#3-ask-for-a-spec-when-the-shape-is-open), triage and the verifier | Tested against fakes | A test API server, a fake Git host |
| [Approval rules](../guides/approvals.md) | Tested against fakes | The same |
| [Autopilot](../guides/steer.md#decide-what-happens-to-failed-issues), [schedules](../guides/schedules.md), [Benchmarks and Scorers](../guides/benchmarks.md) | Tested against fakes | The same |

A changed [template](templates.md) is written out in combinations, and each one's
checks run. Nothing is deployed.

## The ontology

All of it is [`after v0.33.2`](status.md).

| Feature | Level | How it was checked |
| --- | --- | --- |
| [Layers, rules and questions](../concepts/how-thopus-understands.md), read and checked | Tested against fakes | A test API server, a fake Git host |
| [The three passes](../concepts/idea-to-plan.md) of a plan | Tested in parts | Real models planned eleven ideas outside a cluster, [with these results](../concepts/idea-to-plan.md#what-was-measured). In a factory: against fakes |
| [Looking up facts](../concepts/idea-to-plan.md#facts-come-with-a-source) | Tested in parts | Real models on the real web, in trials. In a factory: against fakes |
| [Kubernetes or AWS](../concepts/idea-to-plan.md#kubernetes-or-aws) for each part | Tested in parts | Real models chose in plans. Nothing was deployed |
| Links [seen working](../guides/explorer.md#see-what-works) | Tested against fakes | A fake Git host. No factory has watched its own checks yet |
| [The explorer](../guides/explorer.md) | Tested against fakes | In Chromium, on made-up data. No real phone |
| [The diagrams](../concepts/diagrams.md) | Tested against fakes | Drawn from made-up apps. Nobody from those fields has judged them for us |
| [Drafting a missing template](../guides/shared-templates.md#when-nothing-installed-fits), and shared templates | Tested against fakes | A test API server. The one shared template is proven in CI |

No factory with real models has been watched from an idea to a release with these.

## Agents and models

| Feature | Level | How it was checked |
| --- | --- | --- |
| Claude Code | Run for real, 0.3.0 | The run above |
| [Codex, OpenCode, Gemini CLI](../guides/models.md#codex-opencode-or-the-gemini-cli) | Tested against fakes | The real CLIs, recorded in CI on a small free model. None has called its vendor's own service or done a Task |
| [A model you host](../guides/models.md#a-model-you-host) | Tested against fakes | A fake server. The agent's own program also ran on a small model on Ollama, in CI: no Task on a cluster yet |
| [An Agent without an image](../guides/models.md#send-some-issues-to-another-agent), and [choices in the UI that an upgrade keeps](../install/upgrade.md#what-happens-to-work-that-is-going-on), [`after v0.34.1`](status.md) | Tested against fakes | A test API server, and the forms in a browser |
| [Your own AI plans an app](../guides/external-agents.md), [`after v0.34.1`](status.md) | Tested against fakes | From the connection to the parts and the context, with a recorded plan. No real AI has planned one this way. [Its states](conditions.md#a-plan-by-your-own-ai) |
| [Your own AI in a crew](../guides/your-ai-in-a-crew.md) | Tested against fakes | No real agent has done a Task this way |

## Git hosts

| Feature | Level | How it was checked |
| --- | --- | --- |
| Gitea, installed by the chart | Run for real, 0.3.0 | Also against the real Gitea program |
| [GitHub](../guides/github.md) | Tested against fakes | No real organization yet |
| [GitLab](../guides/github.md#use-gitlab-as-the-git-host) | Run with stand-ins, after 0.33.2 | GitLab 19.7 Community Edition on GitHub's Linux runner, weekly. gitlab.com: not tested |
| A token the host refuses [shows on the GitProvider](conditions.md#connections), after 0.34.1 | Tested against fakes | Also against the real Gitea program. No real GitHub or gitlab.com yet |
| [Adopting a repository](../guides/adopt.md) | Tested against fakes | Not on a real cluster |

## Settings in the UI

All of it is [`after v0.34.1`](status.md), or later where it says so. Each form is Tested against fakes: its rules on a test API server, and the form itself in Chromium, against
an API that imitates the cluster. Nobody has set up a real project with them yet.

| What you set | Where |
| --- | --- |
| [Where an app goes](../guides/deploys.md#choose-where-an-app-goes), and [back to an earlier version](../guides/deploys.md#go-back-to-an-earlier-version) | The app's *Settings*, the part's page |
| [What waits for you](../guides/approvals.md#choose-what-waits-for-you) | The app's *Settings*, the crew's page |
| [Who helps a crew, who takes which label](../concepts/crews.md#change-a-crew), and [the cost of an attempt](../operate/cost.md#limit-the-cost-of-an-attempt) | The same |
| [Work on a timer, and when releases go out](../guides/schedules.md) | The crew's page, the app's *Settings* |
| [What a part promises](../guides/aws.md#say-what-the-app-promises) | The part's page |
| [House rules](../guides/better-results.md#set-the-house-rules) and [model servers](../guides/models.md#a-model-you-host) | **Settings** |
| [Linear and Jira](../guides/requests.md#from-linear-or-jira), and [alerts](../guides/alerts.md#connect-a-tool) | The app's *Settings*, **Settings** |
| [A repository you have](../guides/adopt.md) | *New idea* |
| Its pause and budgets, and [releases on GitHub with a pasted token](../guides/deploys.md#publish-to-github-or-gitlab), [`after v0.35.0`](status.md) | The app's page |
| Removing [an app](../guides/steer.md#remove-an-app) or [a project](../getting-started/operations.md#add-or-remove-a-project) | The app's *Settings*, **Settings** |

## Requests, chat and alerts

| Feature | Level | How it was checked |
| --- | --- | --- |
| [Requests from GitHub, Linear and Jira](../guides/requests.md) | Tested against fakes | On a real cluster, accepted and declined in the UI, from a fake Linear. No real workspace yet |
| [Slack](../guides/matrix.md#approve-in-slack) | Tested against fakes | No real workspace yet |
| [Matrix](../guides/matrix.md) | Tested in parts | Rooms, invites and messages on a real Synapse 1.167.1; the rest on a fake homeserver. On the chart's own homeserver: you sign in, join, and `status` is answered. No real project yet |
| [Alerts](../guides/alerts.md) from Alertmanager, Sentry and others | Tested against fakes | Those tools' formats |

## Releases, deploys and test environments

| Feature | Level | How it was checked |
| --- | --- | --- |
| A release on the built-in Gitea, with its binaries and `SHA256SUMS` | Run with stand-ins | Each minor release |
| [Releases on GitHub](../guides/deploys.md) or [GitLab](../guides/deploys.md#publish-to-github-or-gitlab) | Tested against fakes | |
| A release that builds an image, of a part in a shared repository | Tested against fakes | Each host's release steps, with either part first |
| [Deploys to AWS](../guides/aws.md) | Tested against fakes | No real account yet |
| [Deploys with Argo CD](../guides/deploys.md) | Tested against fakes | |
| [A part in a cluster calls a function on AWS](../guides/aws-from-cluster.md) | Tested against fakes | No real account yet |
| [Browser test environment](../guides/test-environments.md) | Tested against fakes | A test API server |
| GPU machine, Mac and phones on AWS | Tested against fakes | No real account yet |

## Installing and operating

| Feature | Level | How it was checked |
| --- | --- | --- |
| Install with Helm on Kind, one node and three | Run with stand-ins | Each minor release |
| Install on a managed cluster, such as EKS or GKE | Not tested | No run is on record |
| A node drained while an agent works | Run with stand-ins | Each minor release: the Task goes on |
| [Upgrade](../install/upgrade.md) from the release before | Run with stand-ins | Each minor release, except across an API break |
| [Roll back](../install/upgrade.md#roll-back) | Run with stand-ins | Once, from the code before 0.33.3 to 0.33.2 |
| Monitoring with Prometheus | Not tested | |
| An image runner for the built-in Gitea | Run with stand-ins | Once, on Kind: a tag's image was built and put on its release |
| An upgrade across an API break | Not tested | That the chart refuses it is, on a real cluster |
| [The UI's own sign-in](../operate/access.md#for-yourself-alone), [`after v0.34.1`](status.md) | Tested against fakes | Its roles on a test API server |
| [The settings grant](../operate/access.md#let-people-change-settings), [`after v0.34.1`](status.md) | Tested against fakes | Its roles and policies on a test API server; the forms in a browser, with no real host |
| [A project's daily budget](../operate/cost.md#limit-the-day-of-a-whole-project), [`after v0.34.1`](status.md) | Tested against fakes | A test API server; the form in a browser |
| [A new project's starter](../operate/access.md#a-new-project-sets-itself-up), [`after v0.34.1`](status.md) | Tested against fakes | Its Job's scripts on a test API server and a local Gitea; no Job ran in a cluster yet |
| [Single sign-on](../operate/access.md) and [the production profile](../getting-started/dedicated.md) | Tested against fakes | Stand-in sign-in, faked cluster |
| [Back up and restore](../operate/backup.md) | Run with stand-ins, after 0.33.2 | A backup of one Kind cluster restored on a new one: every repository, `main`'s commit, the issues and the chat. Then a crew merged a change there |
| [Uninstall](../install/uninstall.md) | Run with stand-ins | Once, on Kind: nothing was left |
| [`uninstall.sh`](../install/remove.md#with-one-command), and `install.sh`'s questions and sign-in link, [`after v0.34.1`](status.md) | Tested against fakes | Faked cluster |
| Nodes with ARM processors | Not tested | From 0.34.1. *Release* starts each image on ARM before it publishes; no install is on record. The Android emulator is for `amd64` only |

## Example: read a row

GitHub is "tested against fakes". So try one repository that you can lose, with
[a person on every merge](../guides/approvals.md), and [tell us how it
went](../help/support.md).
