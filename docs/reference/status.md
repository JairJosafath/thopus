# Feature status

On the built-in Gitea, thopus takes an idea to a released app with a scripted
agent in place of a model, on a new cluster for each minor release. With real
models we can show one change, made by thopus 0.3.0. Most connections to other
services have only met an imitation of that service. This page says which is
which, as of thopus 0.33.2.

## What the levels mean

| Level | It means | What you can expect |
| --- | --- | --- |
| **Run for real** | A real model or the real service did the work, and there is a record of it | It worked at least once, on the version named |
| **Run with stand-ins** | A real install on a real cluster, where a script played the model | The machinery works. It says nothing about what a model writes |
| **Tested against fakes** | Tests run the code against an imitation of the service | It follows the service's documentation. The first real use can still find a surprise |
| **Not tested** | Nobody has recorded a try of the whole thing | Try it where it can do no harm |

A higher level includes the ones below it. A feature that works for you and is
"tested against fakes" here is worth [a report](../help/support.md): it moves
the feature up.

## Known problems

| Versions | What goes wrong | What to do |
| --- | --- | --- |
| v0.33.0 to v0.33.2 | A Unit in TypeScript, Python or on AWS fails its own checks from the start when it is a folder of a shared repository, which is the default for the Units of a Problem | Before the first plan, [give each Unit a repository of its own](../getting-started/problems.md#on-v0332-or-older). Changing the setting later moves no Unit that exists. Fixed in the release after v0.33.2 |

## The loop

| Feature | Level | How it was checked |
| --- | --- | --- |
| Issue to merge on the built-in Gitea, with Claude Code | Run for real, 0.3.0 | [One pull request](../concepts/change.md#3-an-agent-writes-the-change): written, reviewed and merged, in about four minutes. No run of a later version is published |
| Idea to release `v0.1.0`: plan, scaffold, build, review, merge, release on Gitea | Run with stand-ins | The published chart on a new Kind cluster, for each minor release |
| The [quickstart](../getting-started/quickstart.md) without a key | Run with stand-ins | On GitHub's hosted Linux runner, every week and for each release that is checked |
| The quickstart with `--key` | Not tested | No run is on record |
| The quickstart on macOS or in WSL | Not tested | No run is on record |
| [Specs](../guides/write-issues.md#3-ask-for-a-spec-when-the-shape-is-open), triage and the verifier | Tested against fakes | Against a test API server and a fake Git host |
| [Approval rules](../getting-started/approvals.md) | Tested against fakes | The same |
| [Autopilot](../guides/autopilot.md), [schedules](../getting-started/schedules.md), [Benchmarks and Scorers](../guides/benchmarks.md) | Tested against fakes | The same |

The catalog's [templates](../templates.md) are checked in another way. When one
changes, a set of combinations is written out, such as a Go command-line tool or
a FastAPI service with Postgres, and the checks of each one run. That doesn't
deploy them.

## Agents and models

| Feature | Level | How it was checked |
| --- | --- | --- |
| Claude Code | Run for real, 0.3.0 | The run above |
| [Codex](../guides/models.md#codex-instead-of-claude-code-experimental) | Tested against fakes, experimental | Its output was written after Codex's documentation, not recorded |
| [A model you host](../guides/models.md#a-model-you-host) | Tested against fakes | The model proxy, against a fake server |
| [Agents outside the cluster](../external-agents.md) | Tested against fakes | No real agent has done a Task this way |
| OpenCode, Gemini CLI | Not built | |

## Git hosts

| Feature | Level | How it was checked |
| --- | --- | --- |
| Gitea, installed by the chart | Run for real, 0.3.0 | Also tested against the real Gitea program |
| [GitHub](../github.md) | Tested against fakes | No real organization yet |
| [GitLab](../guides/gitlab.md) | Tested against fakes | No real group yet |
| [Adopting a repository](../adopt.md) | Tested against fakes | Not on a real cluster |

## Requests, chat and alerts

| Feature | Level | How it was checked |
| --- | --- | --- |
| [Requests from GitHub, Linear and Jira](../getting-started/requests.md) | Tested against fakes | No real workspace or site yet |
| [Slack](../chat-slack.md) | Tested against fakes | No real workspace yet |
| [Matrix](../guides/matrix.md) | Tested against fakes | A fake homeserver |
| [Alerts](../alerts.md) from Alertmanager, Sentry and others | Tested against fakes | Deliveries in the form those tools send |
| Microsoft Teams | Not built | |

## Releases, deploys and test environments

| Feature | Level | How it was checked |
| --- | --- | --- |
| A release on the built-in Gitea, with its binaries and `SHA256SUMS` | Run with stand-ins | For each minor release |
| [Releases on GitHub](../getting-started/deploys.md) or [GitLab](../guides/gitlab.md#publish-releases-to-gitlab) | Tested against fakes | |
| [Deploys to AWS](../guides/aws.md) | Tested against fakes | No real account yet |
| [Deploys with Argo CD](../getting-started/deploys.md) | Tested against fakes | |
| [Browser test environment](../guides/test-environments.md) | Tested against fakes | The objects it makes, on a test API server |
| GPU machine, Mac and phones on AWS | Tested against fakes | No real account yet |

## Installing and operating

| Feature | Level | How it was checked |
| --- | --- | --- |
| Install with Helm on Kind, one node and three | Run with stand-ins | For each minor release |
| Install on a managed cluster, such as EKS or GKE | Not tested | No run is on record |
| A node drained while an agent works | Run with stand-ins | For each minor release: the Task goes on and the app is released |
| [Upgrade](../install/upgrade.md) from the release before | Run with stand-ins | For each minor release, except across an API break such as v0.33.0 |
| [Roll back](../install/upgrade.md#roll-back) | Not tested | |
| [Single sign-on](../operate/access.md) and [the production profile](../getting-started/dedicated.md) | Tested against fakes | A stand-in sign-in provider and a faked cluster |
| [Back up and restore](../operate/backup.md) | Tested in parts | A real Gitea and a test API server. No whole restore is on record |
| [Uninstall](../install/uninstall.md) | Not tested | Written from the chart and the code |
| Nodes with ARM processors | Not supported | The images are for `amd64` only |

## Example: read a row

You want agents on your GitHub organization. GitHub is "tested against fakes":
the calls follow GitHub's documentation, and nobody has recorded them against a
real organization. So begin with one repository that you can afford to lose, and
put [a person on every merge](../getting-started/approvals.md). Then tell us [how
it went](../help/support.md).
