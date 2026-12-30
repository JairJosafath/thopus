# Bring your own repository

thopus can put a crew on a repository you already have. Your CI checks the changes, and thopus scaffolds and rewrites
nothing.

> **Status:** tested against fakes, not on a real cluster with a real repository. [What the levels mean](../reference/status.md)

![What thopus changes in a repository you have. You add one file, .thopus.yaml, and thopus puts one rule on main and one on tags that begin with v. Your code, your CI and your history stay as they are.](../drawings/your-house.svg)

The first step has no form in the UI yet: whoever runs the cluster [adds the repository with a
file](../advanced/adopt.md). Everything after it is in the UI and on your Git host.

## What you need

| You need | Notes |
| --- | --- |
| [Your Git host, connected](github.md) | On GitHub, with the agents' App on this repository |
| A default branch `main` | With CI on each pull request and push |
| A model key and a budget | [Set up](../getting-started/set-up.md) |

## 1. Say that thopus may work here

You add one small file, `.thopus.yaml`, to `main`. It names the project that may work here, and it proves that whoever
adds the repository may write to it. [The command that adds the repository](../advanced/adopt.md#1-ask-what-thopus-sees)
writes this file for you.

## 2. See that main is guarded

thopus protects `main` once it finds your checks. The part's page then says so. Until then, no agent starts.

| Rule | What it means for you |
| --- | --- |
| On `main` | Only thopus or an administrator merges: tell the people who push to it |
| On tags that begin with `v` | Only they make those tags: check the workflow that tags your releases |

## 3. Start with one issue

Every feature waits for you, in [*Decisions*](approvals.md#answer-a-change-that-waits). **One kind of change never
waits:** an agent's separate change to a protected file, such as `.devcontainer/`. The reviewer judges it, and no
rule can hold it.

The first pull request is an `AGENTS.md` for later agents: correct it, approve it. Then label your issues
`status/ready`, each with [a checklist](write-issues.md).

There is no limit in money until you [set one](../operate/cost.md) for the project. To stop new work, press *Pause crew* on
the crew's page.

## Let go over four weeks

The pace is a suggestion:

| Week | What waits for you |
| --- | --- |
| 1 and 2 | Every change |
| 3 | Every change but documentation, which merges on green checks |
| 4 | Only risky changes: what agents are told, dependencies, the label `risk/high`, more than 400 lines |

The rest merges after CI and the reviewer. [The rules for each week](../advanced/adopt.md#let-go-over-four-weeks) are
ready to copy.

## When it doesn't work

The part's page says why it isn't ready:

| Reason | Do |
| --- | --- |
| `IdentityMismatch` | Push `.thopus.yaml` to `main`, then press *Retry the scaffold* on the part's page |
| `NoMatchingCheck` | Your checks have other names than the ones given: [name them](../advanced/adopt.md#when-it-doesnt-work) |
| `NothingToAdopt` | The repository is empty, or has another name than the part: [what to do](../advanced/adopt.md#when-it-doesnt-work) |

## Next steps

- [Write a good issue](write-issues.md), and [your coding rules](better-results.md).
- [Undo it](../advanced/adopt.md#undo-it): your repository stays.
