# Schedules

A schedule files an issue at a set time, such as a dependency update every Monday. A release schedule sets when
merged work goes out.

![One week of a crew. On Monday at six a schedule files an issue to update the dependencies. An agent builds it, another reviews it, and thopus merges it. On Friday at six in the evening one release takes what was merged for it.](../drawings/week.svg)

Schedules are [tested against fakes](../reference/status.md).

## Ask for something regularly

[`after v0.34.1`](../reference/status.md) Open the crew's page. Under *Ask for something regularly*, press *Ask for something*:

![Ask for something regularly: what the crew does on a timer, each with its goal, when it is next due and the button Run now](images/crop-schedules.webp "The schedules of a crew. Demo data.")

1. Start from an example, such as *Update the dependencies*, or write your own words under *What to ask for*.
2. Choose how often, and at what time on your own clock.

Each time, the crew makes an issue of it. That goes the way of every other: checks, reviewer and your [approval
rules](approvals.md). While the last one is still open, a time is passed over. A paused crew files none. A crew takes up to eight.
*Change* and *Remove* stand beside each.

A run that finds nothing to do still costs the agent's run.

### Start one now

Press *Run now* beside it. The form says what it may cost. *Start one now* files the issue at once.

## Choose when releases go out

[`after v0.34.1`](../reference/status.md) Merged work of an app goes out once a day, at 18:00 UTC, until you choose otherwise. Open the app, tab
*Settings*, *When releases go out*, and press *Change when*:

| Choose | What goes out |
| --- | --- |
| *Each when it is done* | A version as soon as its work is merged |
| *Every day* | What is finished by that time. The rest waits for the next |
| *Every week* | The same, on the day you choose |

It holds for every crew of the app. This is when, not whether: a part releases nothing until you [turn its releases
on](deploys.md#turn-releases-on).

## Release or build one issue now

Labels on the issue, in its repository, overrule the schedule:

| Label | What it does |
| --- | --- |
| `status/ready` | An agent may take it |
| `unit/<name>` | It is for this part. An issue in a shared repository needs it |
| `priority/urgent` | It goes before every other issue, and still waits for a free place |
| `release/now` | It is released once it is merged. It must be in the milestone of a version that isn't out yet: put your own issue in one |

## When it doesn't work

| What you see | What to do |
| --- | --- |
| *Run now* files nothing | The schedule's last issue is still open, or the crew is paused |
| Next to the schedule: its time or time zone can't be read | Somebody wrote it in a file. Press *Change*, and choose a time |

## Next steps

- [Write a good issue](write-issues.md): the goal becomes the issue's text.
- [Releases](deploys.md): what a release does.
