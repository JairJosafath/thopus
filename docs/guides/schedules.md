# Schedules

A schedule files an issue at a set time, such as a dependency update every Monday. A release schedule sets when
merged work goes out.

![One week of a crew. On Monday at six a schedule files an issue to update the dependencies. An agent builds it, another reviews it, and thopus merges it. On Friday at six in the evening one release takes what was merged for it.](../drawings/week.svg)

Schedules are [tested against fakes](../reference/status.md).

## Take a schedule

A part's quality standard proposes schedules that fit it, such as *dependencies* or *docs*. Nothing runs until you take
one. Open the crew's page, find it under *Schedules its quality standard proposes*, choose your time zone and
press *Take dependencies*. From then on it is the crew's own:

![Work on a timer: the crew's schedules dependencies and docs, each with its goal, when it is next due and the button Run now](images/crop-schedules.webp "The schedules of a crew. Demo data.")

The issue goes the way of every other: checks, reviewer and your [approval rules](approvals.md). While a schedule's last
issue is open, it files no new one. A paused crew files none. A run that finds nothing to do still costs the agent's run.

A schedule with a goal of your own, or another time, has no form yet: [write it in a
file](../advanced/crew.md#schedules).

### Run a schedule now

Press *Run now* beside it. The issue is filed at once.

## Set a release schedule

Merged work of a planned app goes out once a day, at 18:00 UTC. It can also be once a week, or as soon as the work for
a version is merged. That has no form yet: [set it from a file](../advanced/crew.md#a-release-schedule).

This is when, not whether: a part releases nothing until you [turn its releases on](deploys.md#turn-releases-on).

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
| Next to the schedule: its time or time zone can't be read | It came from a file: [correct it there](../advanced/crew.md#schedules) |

## Next steps

- [Write a good issue](write-issues.md): the goal becomes the issue's text.
- [Releases](deploys.md): what a release does.
