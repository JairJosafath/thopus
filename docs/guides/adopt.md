# Bring your own repository

thopus can put a crew on a repository you already have. Your CI checks the changes, and thopus scaffolds and rewrites
nothing.

> **Status:** tested against fakes, not on a real cluster with a real repository. [What the levels mean](../reference/status.md)

![What thopus changes in a repository you have. You add one file, .thopus.yaml, and thopus puts one rule on main and one on tags that begin with v. Your code, your CI and your history stay as they are.](../drawings/your-house.svg)

## What you need

| You need | Notes |
| --- | --- |
| [Your Git host, connected](github.md) | On GitHub, with the agents' App on this repository |
| A default branch `main` | With CI on each pull request and push |
| A model key and a budget | [Set up](../getting-started/set-up.md) |

## 1. Add the repository

[`after v0.34.1`](../reference/status.md) Press *New idea*, then *I have a repository*:

| Field | What to give |
| --- | --- |
| *Which repository?* | Its name or its address, such as `orders-api` |
| *Which command checks it?* | One command, such as `npm test`. An agent runs it before it hands in a change. Empty is `make check` |
| *Name* | What the app is called here. Empty takes the repository's |

Press *Add the repository*. Nothing is written to it.

## 2. Let the repository say yes

thopus shows the text of one small file, `.thopus.yaml`. Press *Copy the text*, then *Add it on the Git host*, and commit
the file to `main`. It proves that whoever adds the repository may write to it: without it, thopus never writes there.

thopus looks again each minute. If the app's page doesn't go on, open *The file is there, and nothing happens?* on it.

## 3. Guard main with your checks

A check whose name starts with `check` guards `main` at once. If yours have other names, the app's page lists what thopus
found: untick what shouldn't count, and press *Guard main with these checks*. That takes the right to [change the
project's settings](../operate/access.md#who-can-do-what). Until `main` is guarded, no agent starts.

| Rule | What it means for you |
| --- | --- |
| On `main` | Only thopus or an administrator merges: tell the people who push to it |
| On tags that begin with `v` | Only they make those tags: check the workflow that tags your releases |

## 4. Start with one issue

Every feature waits for you, in [*Decisions*](approvals.md#answer-a-change-that-waits). **One kind of change never
waits:** an agent's separate change to a protected file, such as `.devcontainer/`. The reviewer judges it, and no
rule can hold it.

The first pull request is an `AGENTS.md` for later agents: correct it, approve it. Then label your issues
`status/ready`, each with [a checklist](write-issues.md).

There is no limit in money until you set one. [`after v0.34.1`](../reference/status.md) On the app's page:

| Want to | Do |
| --- | --- |
| Limit [a day](../operate/cost.md#limit-the-cost-of-a-day) | Tab *Settings*, *Budget per day* |
| Limit [each attempt at an issue](../operate/cost.md#limit-the-cost-of-an-attempt) | Tab *Settings*, *Cost per attempt* |
| Do more | Tab *Settings*, *Parallel* |
| Start nothing new | [*Pause*](approvals.md#pause-an-app) |

## Let go over four weeks

At first every change waits for you. Open the crew's page, *What waits for you*, *Change what waits*. The pace is a
suggestion:

| Week | Set |
| --- | --- |
| 1 and 2 | *Everything*, as it is |
| 3 | *Everything* off. On: *New or updated dependencies*, *What is called risky* and *Big changes*. With *Add a rule*, what agents are told: `AGENTS.md`, `CLAUDE.md` and `docs/agents/` |
| 4 | *Documentation* on too: it then merges on green checks |

The rest merges after your checks and the reviewer. [How the rules work](approvals.md#choose-what-waits-for-you).

## Stop

Open the app's *Settings* and press [*Remove*](steer.md#remove-an-app) with its name. Your repository stays, with its issues and
its history. Taking `.thopus.yaml` away stops nothing by itself. On GitHub, delete the two rulesets whose names begin with
`thopus:`, or only administrators can merge.

## When it doesn't work

The app's page says what to do next. These are the common ones:

| What you see | Do |
| --- | --- |
| It still waits for the file | The file has exactly the text shown, and is on `main`, not on another branch |
| No check is found | Let your checks run on pushes to `main` too: thopus takes one that finished there at least once |
| The name is taken | Another app here works on this repository already |

## Next steps

- [Write a good issue](write-issues.md), and [your coding rules](better-results.md).
- You like files better? [The same by hand](../advanced/adopt.md).
