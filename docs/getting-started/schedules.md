# Schedule recurring work

A Crew (the agents that work on one Unit) can start work from the clock:
update the dependencies every Monday, or check each week that the README still
matches the code. When the time comes it files an issue, and builds that like
any other.

## What you need

- A Crew, such as `orders-cli` of [Build an app by hand](first-app.md) in project
  `webshop`.
- `kubectl` on the cluster. To take a ready-made schedule or run one now, the web
  UI with [its actions turned on](../guides/ui.md#turn-on-more-actions) will do.
- Each run is a Task, which spends from your model account. A run that finds
  nothing to do still costs the implementer's run.

## Add a schedule

This has the Crew update its dependencies every Monday at 06:00 in Amsterdam:

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"schedules":[{"name":"dependencies","cron":"0 6 * * 1","timeZone":"Europe/Amsterdam","goal":"Update the dependencies that have a new minor or patch version. One pull request. Say what you updated, and what you left and why."}]}}'
```

> [!IMPORTANT]
> The patch replaces the Crew's whole list of schedules. If it has some already,
> put them in the patch too. The rest of the Crew stays as it is.

A Crew has at most 8 schedules. Each has these
[fields](../../config/crd/bases/factory.thopus.io_crews.yaml#spec-schedules):

| Field | What it says |
| --- | --- |
| `name` | What the schedule is called. The issue's title starts with it. |
| `cron` | Minute, hour, day of month, month and day of week (0 or 7 is Sunday): numbers, ranges (`1-5`), steps (`*/15`) and lists (`8,17`). Names such as `MON` and macros such as `@daily` are refused. With both a day of month and a day of week set, either one is enough. |
| `timeZone` | Such as `Europe/Amsterdam`. Without it, UTC. |
| `goal` | The work, in plain words: how far to go, and what to leave. It becomes the issue's text. thopus adds the checklist. |

If your Crew is a file, put the schedule there. [This
sample](../../config/samples/first-app/crew-schedule.yaml) is the same Crew.
It names no namespace, so apply it with `kubectl -n webshop apply -f`. Applying a
file removes what an earlier file set and this one leaves out, such as `approval`
rules.

## Take one your Standard proposes

A Unit's Standard (its coding rules and checks) can propose schedules. With
thopus come `dependencies`, Mondays at 06:00 UTC, for units on `go-standard`,
`go-operator-standard`, `ts-standard` and `python-standard`. None runs until you
take it.

The Crew's page in the UI lists the ones the Crew doesn't have. Type the time
zone and press *Take dependencies*. From then on it is the Crew's own, to change like any
other. If the Crew already has a schedule of that name, the page shows where the
two differ.

## What happens when it is due

The Crew files an issue such as `dependencies, 2026-11-09`, labelled
`kind/schedule` and `status/ready`. A Task builds it, CI checks it, the reviewer
judges it and the operator merges it.

- **Nothing to update is fine.** The agent answers `Nothing to do:` and why. The
  Crew closes the issue with those words, without a pull request.
- **One at a time.** While the schedule's last issue is open, its next time is
  passed over. Runs never pile up.
- **Missed times aren't made up for.** After an outage one issue is filed, not one
  for each time missed. A new schedule waits for its next time.
- **A paused Crew files nothing.** When you resume it, it files one issue for a
  time that came while it was paused.
- **Daylight saving:** a local time that the clock skips doesn't come that day,
  and one that comes twice runs twice. UTC has neither.

## See that it worked

```bash
kubectl -n webshop get crew orders-cli \
  -o jsonpath='{.status.conditions[?(@.type=="Scheduled")].message}{"\n"}'
```

The demo's Crew `orders-api` has two schedules and says (demo data):

```console
2 schedules, the next due at 2026-12-25T00:00:00Z
```

You don't have to wait for Monday. Press *Run now* beside the schedule on the
Crew's page, or:

```bash
kubectl -n webshop annotate crew orders-cli factory.thopus.io/run-schedule=dependencies
```

Within a minute the issue is in the repository. `status.schedules` keeps each
schedule's next time and the last issue it filed.

## Remove it

Patch the list without that schedule. This removes all of them:

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"schedules":null}}'
```

An issue that was filed already stays open until you close it.

## When it doesn't work

The condition `Scheduled` is False, with one of these reasons:

| Reason | What to do |
| --- | --- |
| `InvalidSchedule` | The cron expression or the time zone can't be read. The message names it. |
| `UnknownSchedule` | You asked to run a schedule that the Crew doesn't have. Check the name. |
| `ScheduleNotFiled` | The Git host didn't take the issue. The message says why. |

If *Run now* does nothing, the schedule's last issue is still open, or the Crew
is paused. The run waits, and the Crew's page says which.

## Next steps

- [Require your approval](approvals.md): decide what may merge before a timer
  files work that nobody watches.
- [Write a good issue](../guides/write-issues.md): the goal is an issue's text.
- [Control cost](../operate/cost.md): what the runs spend.
