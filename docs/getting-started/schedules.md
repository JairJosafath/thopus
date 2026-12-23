# Give a Crew work on a timer

A Crew can start work from the clock: update the dependencies every Monday,
look for flaky tests every night, or check each month that the README still
matches the code.

You need a Crew, such as `orders-cli` of [Your first app](first-app.md). The
commands name it and its project, `webshop`.

## Add a schedule

Give the Crew
[`schedules`](../../config/crd/bases/factory.thopus.io_crews.yaml#spec-schedules):
each has a name, a five-field cron expression, a time zone and the goal in plain
words:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-cli
spec:
  unitRef: {name: orders-cli}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"            # Mondays at 06:00
      timeZone: Europe/Amsterdam
      goal: >-
        Update the dependencies that have a new minor or patch version. One
        pull request. Say what you updated, and what you left and why.
```

This adds the schedule to the Crew you have:

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"schedules":[{"name":"dependencies","cron":"0 6 * * 1","timeZone":"Europe/Amsterdam","goal":"Update the dependencies that have a new minor or patch version. One pull request. Say what you updated, and what you left and why."}]}}'
```

The patch leaves the rest of the Crew as it is, but replaces its whole list of
schedules: if it has some already, put them in the patch too. Applying [the
sample](../../config/samples/first-app/crew-schedule.yaml) instead also removes
what you applied before and the sample leaves out, such as `approval` rules.

## What happens when it is due

When a schedule comes due, the Crew files an issue in the repository, such as
`dependencies, 2026-11-09`, labelled `kind/schedule` and `status/ready`, and
works it like any other: a Task, CI, the reviewer, a merge. A week with nothing
to update is no failure: the agent says `Nothing to do:` and why, and the Crew
closes the issue with those words, with no pull request and nothing for you to
look at.

## Good to know

- **One at a time.** While the issue a schedule filed is open, its next time
  is passed over. A schedule that is slower than its interval never piles up.
- **Nothing is made up for.** A new schedule waits for its next time, and
  after an outage one issue is filed, not one per time missed.
- **Paused means paused.** A paused Crew files nothing.
- **Run one now.** With [the UI's actions](../guides/ui.md#turn-on-more-actions)
  on, *Run now* beside a schedule on the Crew's page files its issue at once. So
  does
  `kubectl -n webshop annotate crew orders-cli factory.thopus.io/run-schedule=dependencies`.
  While the schedule's last issue is open, or the Crew is paused, the run waits
  and the page says which.
- **Take one your Standard proposes.** A Standard can propose schedules
  (`spec.schedules`, such as its language's weekly dependency update). An
  install from the chart proposes `dependencies`, Mondays at 06:00 UTC, from
  `go-standard`, `go-operator-standard`, `ts-standard` and `python-standard`
  (`aws-standard` and `factory-self` propose none); a chart value changes the
  words or the day, or drops it. None runs by itself. The Crew's page lists the
  ones the Crew doesn't have; with [the UI's
  actions](../guides/ui.md#turn-on-more-actions) on, type the time zone and
  press *Take*, and the Crew has it as its own, to change like any other. For a
  name the Crew already uses, the page shows where the Crew's schedule differs
  from the proposal.
- **Where it stands:** `kubectl -n webshop get crew orders-cli -o jsonpath='{.status.schedules}'`
  shows each schedule's next time and the last issue it filed, and the
  `Scheduled` condition says why a schedule can't be used: `InvalidSchedule`
  for a cron expression or a time zone the operator can't read.

## The cron expression

The fields are minute, hour, day of month, month and day of week (0 or 7
is Sunday): numbers, ranges (`1-5`), steps (`*/15`) and lists (`8,17`).
Names such as `MON` and macros such as `@daily` are refused.

## What next

- [Choose what merges without you](approvals.md), before a timer files work that
  nobody watches.
- [See what the install costs](../operate/cost.md)
