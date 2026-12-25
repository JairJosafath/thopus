# Issue labels

A label on an issue says where it stands. The labels are the same on Gitea, GitHub
and GitLab. thopus makes those about status, and most others when it first needs them. Your
own labels, and `env/<name>`, you make yourself.

![The stations of an issue. A proposed issue waits until you or a triager let it in. A ready one is taken by the crew and is in progress until thopus merges its change. When agents can't go on, the issue needs a human, and is ready again once you have repaired it. An issue that needs a spec gets one first, and is ready once the spec is approved.](../drawings/issue-life.svg "Each box but merged is the label status/… of that name.")

## Where an issue stands

One at a time. By hand on GitHub or GitLab, take the old one off.

| Label | What happens | Set by |
| --- | --- | --- |
| `status/proposed` | Nobody builds it. A `triager` sorts it, unless its milestone is `Later`, where a reviewer's follow-ups go | You, an issue template, a reviewer's follow-up, an alert |
| `status/ready` | The crew takes it, once a place is free and nothing blocks it. It needs a [checklist](../guides/write-issues.md) | You, a triager, the planner, thopus |
| `status/in-progress` | A Task works on it | thopus |
| `status/needs-human` | A comment says why. Repair, then set `status/ready` | thopus |
| `status/needs-spec` | A `specWriter` proposes a plan as a pull request. Without one, you do | A triager, you |
| `status/spec-review` | Waits for approval. Merged, it becomes `status/ready` | thopus |

Without one of these, it is left alone. [Where issues come from](../concepts/crews.md#where-issues-come-from).

## Labels you can add

| Label | What it does |
| --- | --- |
| `unit/<name>` | **Needed where parts share a repository**, the default for a planned app. A crew takes only its own. Add it to your issues |
| `priority/urgent` | Goes before all others. Still waits for a free place (`parallel`) |
| `env/<name>` | The implementer and the verifier can use that [test environment](../guides/test-environments.md), such as `env/browser` |
| `kind/bug`, `kind/test` | Marks a fix. It can raise a patch release |
| `release/now` | With a daily or weekly `releaseCadence`, releases it once merged, if it is in a release's milestone |
| `risk/high` | Does nothing by itself. Name it in an [approval rule](../getting-started/approvals.md#what-a-rule-says) |

Your own labels work in `routes` and rules.

## Labels thopus sets

| Label | The issue |
| --- | --- |
| `kind/standard-change` | Changes protected files for another issue. Only thopus files these: on an issue of yours it gives no right to such files |
| `kind/release` | Sets the version and writes the changelog. You may file one |
| `kind/schedule` | Came from a [schedule](../getting-started/schedules.md) |
| `kind/bump` | Moves to a new release of a part that it bundles |
| `kind/onboarding` | Writes `AGENTS.md` in an [adopted repository](../adopt.md) |
| `kind/by-hand` | No agent can check it: it's yours |
| `kind/improvement` | Proposed by a [Scorer](../guides/benchmarks.md#have-it-propose-a-fix) |
| `ontology/changed` | What it was planned from has changed since, whether it is open or done. Its text lists the changes. The next planning round looks at it |
| `source/monitor` | Came from an [alert](../alerts.md) or an unwell deploy |

## A bug that can't wait

On `orders-api`, in a shared repository:

```text
status/ready
priority/urgent
kind/bug
unit/orders-api
```

## Which goes first

Urgent ones, then changes to protected files that another issue waits for, then by the
release that is due, then the lowest number. While a release is being prepared, only
the first two start.

After **each** failed Task the issue gets `status/needs-human` and waits for you. After
three, the crew takes it no more. A failure of the CI runner
[doesn't count](conditions.md#a-task-that-ended).
