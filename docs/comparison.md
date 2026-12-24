# How thopus compares

thopus runs on your own Kubernetes cluster and merges by itself what its
reviewer approved. Warp Factories is a hosted service that opens pull requests
and by default leaves the merge to you. A coding agent on its own, such as GitHub's Copilot
cloud agent, does the tasks you hand it, in repositories you have. All three turn
an issue into a pull request.

Checked on 2026-12-24, against thopus 0.33.2 and the public documentation of the
others, linked at each claim. We have not used Warp Factories.

## Which one to choose

**Choose thopus when**

- the agents, the Git host and the model key must all be on machines you run;
- you start new software, and want several apps built from the same templates and
  kept to the same rules;
- you want small changes to merge without you, with rules for those that may not;
- you have a Kubernetes cluster to spare, or somebody who can run one.

**Choose Warp Factories when**

- you don't want to run a cluster;
- your code is on GitHub, GitLab.com or Azure DevOps and stays there;
- your team works in Microsoft Teams, or you want a vendor and a contract;
- a person merges every change anyway.

**Choose a coding agent on its own when**

- you have one repository, and hand over a task now and then;
- you want to start today, with an account that you already have;
- you are glad to write the issue, read the result and merge it yourself.

You can combine them: a Task of thopus can go to [an agent outside the
cluster](external-agents.md), such as one on your laptop. Nobody has recorded that
with a real agent yet.

**Don't choose thopus yet** if you need GitHub or GitLab to be proven. Those have
run only against imitations: see [Where thopus is behind](#where-thopus-is-behind).

## Side by side

| What | thopus | Warp Factories | Copilot cloud agent |
| --- | --- | --- | --- |
| Where agents run | Pods on [your cluster](concepts/where-it-runs.md) | [Warp's machines; your own on Enterprise](https://docs.warp.dev/factories/self-hosting/) | [GitHub's sandboxes, or GitHub Actions, also on runners of your own](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github) |
| Who runs the control plane | You | [Warp, also when you host the agents](https://docs.warp.dev/factories/self-hosting/) | GitHub |
| Who merges | thopus, after CI and a reviewer; [a person where you say so](getting-started/approvals.md) | [Your team, by default](https://docs.warp.dev/factories/how-factories-work/#where-your-team-stays-in-charge) | [A person](https://docs.github.com/en/copilot/concepts/security-governance-and-network-settings/risks-and-mitigations) |
| Who reviews | A second agent that didn't write the change | [The same worker by default, or a separate one](https://docs.warp.dev/factories/factory-agents/#review) | [Copilot code review, then a person](https://docs.github.com/en/copilot/concepts/security-governance-and-network-settings/risks-and-mitigations) |
| Git host | Its own Gitea, [GitHub on the Team or Enterprise plan, or GitLab](guides/git-hosts.md#compare-the-three) | [GitHub, GitLab.com, Azure DevOps](https://docs.warp.dev/factories/connect-your-factory/); [others for access only](https://docs.warp.dev/factories/code-forges/other-code-forges/) | [GitHub only](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github) |
| New software | [Plans it from an idea](getting-started/problems.md) and makes the repositories | [Works on repositories you connect](https://docs.warp.dev/factories/quickstart/) | [Works in repositories you have](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github) |
| Shared rules | [Standards](concepts/scaffolding.md#standards-keep-following), updated in every app by pull request | [Shared components from Warp; your own on Enterprise](https://docs.warp.dev/factories/shared-components/) | [Custom instructions, agents and skills](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github) |
| Agent programs | Claude Code; [Codex as an experiment](guides/models.md#codex-instead-of-claude-code-experimental) | [Warp Agent; Claude Code, Codex and Pi from the Scale plan](https://docs.warp.dev/factories/harnesses/) | Copilot |
| Model key | [Outside the sandbox](concepts/fence.md#what-an-agent-can-read), unless you give an Agent its own | [Outside for the Warp Agent, inside for the others](https://docs.warp.dev/factories/security/) | No key of yours: part of the plan |
| Agents' network | [Any public HTTPS site; the usual private ranges are closed](concepts/fence.md#what-an-agent-can-reach) | [Limits you write in the factory's definition](https://docs.warp.dev/factories/security/#network-controls) | [A firewall with a list of allowed sites](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/customize-the-firewall) |
| Work comes from | Issues, [GitHub, Linear, Jira](getting-started/requests.md), Slack, Matrix, [alerts](alerts.md), schedules | [Slack, Teams, GitHub, GitLab, Azure DevOps, Linear, Jira, webhooks, schedules](https://docs.warp.dev/factories/connect-your-factory/) | [Issues, chat, schedules, repository events, Slack, Teams](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github) |
| Releases and deploys | [Ships each release](concepts/releases.md) to GitHub, GitLab, AWS or Argo CD | Not in the [default stages](https://docs.warp.dev/factories/how-factories-work/#stages) | Not part of it |
| Comparing setups | [Benchmarks and Scorers](guides/benchmarks.md) | [Benchmarks and Scorers](https://docs.warp.dev/factories/measure-and-improve/) | Not checked |
| First run | [One command](getting-started/quickstart.md) and Docker; no key for the demo | [Sign in, connect repositories, send a request](https://docs.warp.dev/factories/quickstart/) | Ask it from the repository on GitHub; [every plan has it](https://docs.github.com/en/copilot/get-started/plans) |
| Price | Free, Apache 2.0; you pay your cluster and your model | [$0 a month plus usage, $250 a month for a team plus usage, or a contract](https://www.warp.dev/pricing) | [Free, or from $10 a month; each plan has an allowance](https://docs.github.com/en/copilot/get-started/plans) |

Claude Code can work the same way in your own CI. Its [GitHub
Action](https://code.claude.com/docs/en/github-actions) answers `@claude` in an
issue or a pull request, and turns issues into pull requests. The key is then a
secret of the repository.

Warp describes what such a factory does as a loop of triage, spec,
implement, review, verify, ship and monitor ([its
overview](https://docs.warp.dev/factories/)). The [README](../README.md#how-it-works)
shows thopus's version in four steps, and [How a change gets
built](concepts/change.md) follows one issue through it.

## Where thopus is ahead

- **It is yours.** The agents, the orchestration and the Git host run where you
  install them, and the code that decides what an agent may do is there to read.
- **It builds, and doesn't only maintain.** An idea becomes repositories with
  code that runs, tests and CI from the first commit. On v0.33.0 to v0.33.2 one
  setting has to come first, or a Unit in TypeScript, Python or on AWS [fails
  those checks](reference/status.md#known-problems).
- **It leaves you plain Git.** Deleting an object in the cluster never deletes a
  repository, and each one holds its own checks and CI.
- **It merges.** Small changes land without you, once CI and another agent agree.
  That is also its largest [risk](concepts/risks.md).

## Where thopus is behind

- **Proof.** With real models we can show one merged change, from version 0.3.0,
  and none of a later one.
  GitHub, GitLab, AWS, Slack, Linear and Jira are tested only against imitations.
  [Feature status](reference/status.md) has each one.
- **What you must bring.** A Kubernetes cluster of its own, with `amd64` nodes
  and a network plugin that enforces policies. For GitHub also an organization on
  the Team or Enterprise plan, and a token of an account that administers its
  repositories; for GitLab.com a Premium group.
- **Agent programs.** Claude Code, and Codex as an experiment. No OpenCode, no
  Gemini CLI, no Pi.
- **The first run is a demo.** The one command shows a scripted agent on a small
  cluster, not your own code.
- **Places to work from.** No Microsoft Teams and no Azure DevOps.
- **Container images.** On the built-in Gitea a project has no CI runner that
  builds images. You [register one
  yourself](operate/gitea.md#build-container-images).
- **Numbers.** It publishes none about its own results.
- **Support.** Answers come from maintainers and users, with [no promised
  time](help/support.md#what-to-expect). There is no paid plan.

## What we could not check

- How well any of the three does on the same work. We know of no comparison, and
  have made none.
- What Warp Factories costs for a given amount of work: usage comes on top of the
  plan.
- Features that a vendor sells or announces but doesn't document.

Something wrong or out of date? [Tell us](help/support.md), with a link to the
source.

## Next steps

- [Quickstart](getting-started/quickstart.md): see the loop run on your machine
  before you decide.
- [Risks of agents that merge code](concepts/risks.md): what you take on with
  thopus, and what limits it.
- [Feature status](reference/status.md): whether the part you need has run for
  real.
- [What runs where](concepts/where-it-runs.md): what an install asks of your
  cluster.
