# Issue labels

An issue with the label `status/ready` starts an agent. This page lists the labels
that thopus reads or sets on an issue, who sets each, and what it starts. They
are the same on Gitea, GitHub and GitLab, and the operator makes each one in a
repository when it first needs it.

## Where an issue stands

An issue has one of these at a time. On GitHub and GitLab, which have no such rule of
their own, thopus takes the old one off when it sets a new one. When you change a
label there yourself, take the old one off too.

| Label | Who sets it | What happens |
| --- | --- | --- |
| `status/proposed` | You, through the issue template; a reviewer's follow-up; an alert | No agent builds it. A Crew with a `triager` sorts it, unless it is in the milestone `Later`. Otherwise it waits for you. |
| `status/ready` | You, a triager, a planner, or thopus for work of its own | **The Crew takes it,** when a place is free and no open issue blocks it. It needs a [checklist of acceptance criteria](../guides/write-issues.md). |
| `status/in-progress` | thopus | A Task works on it. |
| `status/needs-human` | thopus | Agents can't go on. A comment says why. Repair the issue, then set `status/ready`. |
| `status/needs-spec` | A triager, or you | A Crew with a `specWriter` writes a plan for it first, as a pull request. Without one, you do. |
| `status/spec-review` | thopus | The spec waits for approval. When it merges, the issue becomes `status/ready`. |

An issue without any of them is left alone.
[Crews, Agents and Tasks](../concepts/crews.md#where-issues-come-from) shows where issues come from.

## Labels you can add

These stand beside the `status/` label.

| Label | What it does |
| --- | --- |
| `priority/urgent` | The issue goes before all others, whatever its release. It still waits for a free place: the Crew's `parallel` holds. |
| `env/<name>` | Each run on the issue gets the TestEnvironment of that name, and so do its checks. For the chart's browser that is `env/browser`. A triager can add it too. |
| `unit/<name>` | **Needed when several Units share a repository,** which is the default for a planned app. A Crew there takes only the issues with its own Unit's label. thopus adds it to the issues that it files. Add it to yours. |
| `kind/bug`, `kind/test` | Marks a fix. With a daily or weekly `releaseCadence`, a release of fixes alone gets the next patch version. With `every: Release`, the fixes that a Problem files or takes go into a patch release of their own. |
| `release/now` | With a daily or weekly `releaseCadence`: once the issue is merged, its release goes out at once. |
| `risk/high` | Does nothing by itself. A triager adds it when a mistake would be costly. Name it in an [approval rule](../getting-started/approvals.md#what-a-rule-says) to hold such changes for a person. |

Any label of your own works in a Crew's `routes` and approval rules, matched letter
for letter.

## Labels that say where an issue came from

thopus sets these. You need none of them, but you can filter on them.

| Label | The issue |
| --- | --- |
| `kind/standard-change` | changes protected files, such as a CI workflow, for another issue. Only thopus files these: on an issue of yours it gives no right to such files. |
| `kind/release` | sets the version and writes the changelog of a release. You may file one yourself if work merged after it. |
| `kind/schedule` | came from a Crew's [schedule](../getting-started/schedules.md). |
| `kind/bump` | moves this Unit to a new release of a Unit that it bundles. |
| `kind/onboarding` | is the first one on an [adopted repository](../adopt.md): write `AGENTS.md`. |
| `kind/by-hand` | holds what no agent can check. It has `status/needs-human`, and is for you. |
| `kind/improvement` | proposes a change to how the agents work, from a [Scorer](../guides/benchmarks.md#have-it-propose-a-fix). |
| `source/monitor` | came from an [alert](../alerts.md) or from a deploy that isn't well. |

## Example: a bug that can't wait

An order's total is wrong in production, and `orders-api` shares its repository with
other Units. Give the issue these four labels:

```text
status/ready
priority/urgent
kind/bug
unit/orders-api
```

The Crew of `orders-api` takes it as soon as one of its places is free, before every
other ready issue.

## Which one goes first

Urgent issues first. Then the changes to protected files that another issue waits for.
Then the issues of the release that is due first, and last those without a release.
Among equals, the lowest number. While a Crew prepares a release, it starts only the
first two kinds.

After each failed Task the issue gets `status/needs-human`, and waits until it is
labelled `status/ready` again. After three failed Tasks the Crew takes it no more. A try
that ended because of the CI runner [doesn't count](conditions.md#a-task-that-ended).

`Later` is a milestone and no label. Reviewers' follow-ups go there. Move one into a
release's milestone to have it built for that release.

## Next steps

- [Write a good issue](../guides/write-issues.md): what the checklist needs.
- [Configure a Crew](../guides/crew.md): add a triager, a spec writer or routes.
- [Conditions and reasons](conditions.md): when an issue is in progress and nothing
  moves.
