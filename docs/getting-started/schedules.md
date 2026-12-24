# Schedules

A schedule files an issue at a set time, such as a dependency update every Monday. A release schedule sets when
merged work goes out.

![One week of a crew. On Monday at six a schedule files an issue to update the dependencies. An agent builds it, another reviews it, and thopus merges it. On Friday at six in the evening one release takes what was merged for it.](../drawings/week.svg)

The examples use a made-up app, `webshop`. Schedules are [tested against fakes](../reference/status.md).

## Update dependencies on a schedule

File an issue every Monday at six to update what has a new version:

```yaml {filename="schedules.yaml"}
spec:
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"            # minute, hour, day, month, weekday
      timeZone: Europe/Amsterdam   # UTC when left out
      goal: >-
        Update the dependencies that have a new minor or patch version.
        Say what you updated, and what you left and why.
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file schedules.yaml
```

The issue goes the way of every other: checks, reviewer and your [approval rules](approvals.md). A run that finds
nothing to update still costs the implementer's run. The patch replaces the crew's whole list of schedules, which holds at most 8.
If no version is under way, the update is merged but not released until the next one.
While the schedule's last issue is open, no new one is filed. A paused crew files none
until you resume it.

### Run a schedule now

File the issue without waiting for Monday:

```sh
kubectl annotate crew orders-api -n webshop factory.thopus.io/run-schedule=dependencies
```

## Set a release schedule

Set it on the app (a `Problem`), and all the crews that the planner made follow:

```yaml {filename="cadence.yaml"}
spec:
  releaseCadence:
    every: Week
    weekday: Friday
    at: "18:00"
    timeZone: Europe/Amsterdam
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file cadence.yaml
```

| `every` | When a release goes out |
| --- | --- |
| `Day` | Each day at `at`; for a planned app 18:00 UTC, unless you set it |
| `Week` | Once a week, on `weekday` |
| `Release` | As soon as its work is merged |

This sets when, not whether: a part releases nothing until you [turn its releases on](deploys.md#turn-releases-on).

**What overrules it:** the label `release/now`. On a crew that you wrote yourself, set `releaseCadence` there,
with `tagReleases: true` and `prepareReleases: true`, and [make a
milestone](../concepts/releases.md#a-release-is-a-milestone) `v0.1.0` with a due date and your issues in it.
Without one nothing goes out.

## Release or build one issue now

| Label on the issue | What it does |
| --- | --- |
| `status/ready` | An agent may take it |
| `unit/<name>` | It is for this part. An issue in a shared repository needs it |
| `priority/urgent` | It goes before every other issue |
| `release/now` | With `Day` or `Week`, it is released once it is merged. It must be in the milestone of a version that isn't out yet: put your own issue in one |

An urgent issue still waits for a free place.

## When it doesn't work

Ask the crew about its schedules:

```sh
kubectl get crew orders-api -n webshop \
  -o jsonpath='{.status.conditions[?(@.type=="Scheduled")].message}{"\n"}'
```

The message names a time or a time zone that can't be read. Names such as `MON` and `@daily` are refused.

## Next steps

- [Write a good issue](../guides/write-issues.md): the goal becomes the issue's text.
- [Releases](deploys.md): what a release does.
