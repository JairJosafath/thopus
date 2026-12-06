# Your first app: a model, a Crew and a real agent

After [1. Install the factory](../getting-started.md#1-install-the-factory)
and [2. The agents' token](../getting-started.md#2-the-agents-token), this
page describes a small Go command-line program as a C4 model and has a Crew
of Claude Code Agents turn a Gitea issue into a merged pull request. Then it
says how much to let the factory merge on its own, how to give a Crew work on
a timer, and when CI runs a repository's full check.

## 3. The model and the Crew

[config/samples/first-app/](../../config/samples/first-app/) holds the first app:

| File | What it is |
| --- | --- |
| `project.yaml` | Project `webshop`, named after its namespace |
| `story.yaml` | Person `staff`, SoftwareSystem `webshop-core`, Container `orders-cli` (a Go command-line program, released on Gitea) and two Relationships |
| `crew.yaml` | Crew `orders-cli`: picks up `orders-cli`'s ready issues, implemented by Agent `implementer` and reviewed by Agent `reviewer` |

The Container picks Framework `go-cli`, Standard `go-standard` and Deployment
`gitea-release`, and the Crew names Agents `implementer` and `reviewer`: all
five came with the release, so the sample makes none of them. The Container is
scaffolded once, so it names `gitea-release` from the start: a Crew that tags
releases, as in [Publish releases to GitHub](deploys.md#publish-releases-to-github), waits on the release run its
workflow starts, and without it a tag starts none. A Crew can also send the issues with a label to
other Agents, such as `kind/docs` to a cheaper model, in `spec.routes`
(`kubectl explain crew.spec.routes`).

Apply it and wait for the Container to be scaffolded:

```bash
kubectl apply -k config/samples/first-app
kubectl -n webshop wait container/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop get thopus
```

Gitea now holds `webshop/orders-cli`: a Go module, the Standard's `Makefile`,
linter settings, the guides agents read, CI that runs `make check` on the
`go` runner, and a release workflow that puts the binaries on the Gitea
release of each version tag. Open it:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000 &   # http://localhost:3000/webshop/orders-cli
```

The repositories are public; to sign in, the admin's name and password are in
Secret `gitea/gitea-admin`:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d; echo
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

Once the Crew has polled the repository its phase is `Idle`, and the
repository has the labels it works with, `status/ready` among them:

```bash
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

## 4. The first issue

A Crew works on open issues labelled `status/ready` whose body has an
`## Acceptance criteria` section with a checklist; the reviewer judges each
item. File one as the admin, through Gitea's API (or in its web UI, with the
same title, body and label):

```bash
GITEA=http://localhost:3000
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
READY=$(curl -fsS -u "$ADMIN:$PASS" "$GITEA/api/v1/repos/webshop/orders-cli/labels" |
  jq '.[] | select(.name == "status/ready") | .id')
jq -n --argjson ready "$READY" '{
  title: "Total an order",
  labels: [$ready],
  body: "## Goal\n\n`orders-cli total` reads an order from standard input, one line per item as `QUANTITY PRICE` (such as `2 4.50`), and prints the order'"'"'s total with two decimals.\n\n## Acceptance criteria\n\n- [ ] `printf \"2 4.50\\n1 10\\n\" | orders-cli total` prints `19.00` and exits 0.\n- [ ] Empty input prints `0.00`.\n- [ ] A line that is not two numbers prints an error naming its line number to standard error and exits 1.\n- [ ] `orders-cli` without a command prints its usage, which lists `total`, and exits 2.\n- [ ] Table tests cover each case, and `make check` passes.\n"
}' | curl -fsS -u "$ADMIN:$PASS" -H 'Content-Type: application/json' \
  -d @- "$GITEA/api/v1/repos/webshop/orders-cli/issues" | jq '{number, html_url}'
```

## 5. Watch it build

Within a minute the Crew's phase turns `Working`: it starts Task
`orders-cli-1` and labels the issue
`status/in-progress`. The implementer works in an Agent Sandbox pod, pushes a
branch and opens a pull request; CI runs `make check`; the reviewer approves or
asks for changes, up to the Agent's `maxRounds`; an approved, green pull request
is merged and the issue closed. With Claude Code that takes 10 to 30 minutes.

```bash
kubectl -n webshop get crew,tasks
kubectl -n webshop get task orders-cli-1 -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
kubectl -n webshop get sandboxes,pods
```

The Task's phase ends `Merged`. The pull request, its review and CI run are on
<http://localhost:3000/webshop/orders-cli/pulls>. A Task that fails labels its
issue `status/needs-human` with the reason in a comment; label it
`status/ready` again to try once more.

## Start small: let the factory merge only what you are sure of

Out of the box a Crew merges every change its checks and its reviewer pass.
On a repository that matters you may not want that on the first day. Give
the Crew `approval` rules, and it merges what you are sure of and holds the
rest for you:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-cli
spec:
  containerRef: {name: orders-cli}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  approval:
    - paths: ["docs/", "*.md"]
      require: None              # documentation merges once CI passes
    - require: Person            # everything else waits for you
```

Each rule says what it `require`s: `Person` (you approve the pull request),
`Reviewer` (the reviewer Agent's approval merges it, which is what happens
without rules) or `None` (CI alone; no reviewer runs). And it says what it is
for:

- `paths`: a file, a folder ending in `/`, or a pattern with `*` (`*.md`).
- `labels`: the issue has one of these labels.
- `changedLinesOver`: the pull request adds and deletes more lines than this.

**Each changed file takes the first rule that matches it, and the change
needs the strictest of what its files need.** With the rules above, a pull
request that changes `docs/usage.md` merges on CI; one that changes
`docs/usage.md` and `main.go` waits for you, because `main.go` falls to the
second rule. A rule can only loosen the files it names, so you can't let
something through by accident.

A change that waits for you has passed CI and the reviewer (and the
verifier, when the Crew has one); their approvals are on the pull request.
You find it under *Needs you* in the UI, and in the Task:

```console
$ kubectl -n webshop get task orders-cli-7 -o jsonpath='{.status.approval.reason}'
approval rule 2 (every change) asks for a person
```

On the Git host, **approve** the pull request and the Crew merges it;
**request changes** and the implementer gets another round with your words;
close it and the Task ends. With a Chat, the change has a thread in its
`reviews` room: say `approve` there, or `changes: <what to change>`. While it waits it holds nothing up: the Crew
goes on with the next issue.

Widen as you gain trust. A common second step is the other way round, with
the Crew merging by itself except where it hurts:

```yaml
  approval:
    - paths: ["migrations/", "internal/auth/"]
      require: Person
    - labels: ["risk/high"]
      require: Person
    - changedLinesOver: 400
      require: Person
    - paths: ["docs/", "*.md"]
      require: None
```

`risk/high` is one of the factory's own labels. A Crew with a triager has it
put on an issue whose change, done wrong, would be costly or hard to undo (a
data migration, who may sign in, money), and you can put it on any issue
yourself. It does nothing until a rule names it.

The reviewer can ask for you too. When it approves a change that no rule
holds and finds it high-risk all the same, the change waits for you with the
reviewer's reason, as if a rule had asked. It never works the other way: no
agent lets a change past a rule of yours. A Crew with no `approval` at all
merges on its reviewer's word, as before.

[config/samples/first-app/crew-approval.yaml](../../config/samples/first-app/crew-approval.yaml)
is a Crew with such rules. Changing the rules takes effect at once, also for
changes under way: take a rule away and what waited for it merges. Specs have
their own setting, `specApproval`, and a Standard change is always reviewed.

## Work on a timer

A Crew can start work from the clock: update the dependencies every Monday,
look for flaky tests every night, check each month that the README still
matches the code. Give it `schedules`, each a name, a five-field cron
expression, a time zone and the goal in plain words:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-cli
spec:
  containerRef: {name: orders-cli}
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

[config/samples/first-app/crew-schedule.yaml](../../config/samples/first-app/crew-schedule.yaml)
is that Crew. When a schedule comes due, the Crew files an issue in the
repository, `dependencies, 2026-11-09`, labelled `kind/schedule` and
`status/ready`, and works it like any other: a Task, CI, the reviewer, a
merge. A week with nothing to update is no failure: the agent says
`Nothing to do:` and why, and the Crew closes the issue with those words,
with no pull request and nothing for you to look at.

- **One at a time.** While the issue a schedule filed is open, its next time
  is passed over. A schedule that is slower than its interval never piles up.
- **Nothing is made up for.** A new schedule waits for its next time, and
  after an outage one issue is filed, not one per time missed.
- **Paused means paused.** A paused Crew files nothing.
- **Run one now.** *Run now* beside a schedule on the Crew's page files its
  issue at once; so does
  `kubectl annotate crew orders-cli factory.thopus.io/run-schedule=dependencies`.
  The same two rules hold: while the schedule's last issue is open, or the
  Crew is paused, the run waits and the page says which.
- **Take one your Standard proposes.** A Standard can propose schedules
  (`spec.schedules`, such as its language's weekly dependency update). An
  install from the chart proposes `dependencies`, Mondays at 06:00 UTC, from
  `go-standard`, `go-operator-standard`, `ts-standard` and `python-standard`
  (`aws-standard` and `factory-self` propose none); a chart value changes the
  words or the day, or drops it. None runs by itself. The Crew's page lists the
  ones the Crew doesn't have; with the UI's actions on, type the time zone and
  press *Take*, and the Crew has it as its own, to change like any other. For a
  name the Crew already uses, the page shows where the Crew's schedule differs
  from the proposal.
- **Where it stands:** `kubectl get crew orders-cli -o jsonpath='{.status.schedules}'`
  shows each schedule's next time and the last issue it filed, and the
  `Scheduled` condition says why a schedule can't be used: `InvalidSchedule`
  for a cron expression or a time zone the operator can't read.

The cron fields are minute, hour, day of month, month and day of week (0 or 7
is Sunday): numbers, ranges (`1-5`), steps (`*/15`) and lists (`8,17`).
Names such as `MON` and macros such as `@daily` are refused.

## When CI runs the full check

Each Container chooses when its CI runs the app's full `make check`, in
`spec.checks`:

- `EveryChange`, the default: every pull request and every push to `main` runs
  `make check`.
- `BeforeRelease`: each change runs a light check, `make check-light` (lint
  and the type or vet checks, no tests), trusting the agent's own
  `make check` in its workspace; the full `make check` runs on the commit a
  release will be tagged at, before the tag. Choose it when the full check is
  slow and changes come often.

```bash
kubectl -n webshop patch container orders-api --type merge -p '{"spec":{"checks":"BeforeRelease"}}'
```

With UI actions on, the Container's page sets it too (*When CI runs the full
check*). A new Container is scaffolded with its checks. On a Container already
scaffolded, earlier releases included, patching `spec.checks` is enough, with
no need to recreate it: the change reaches the repository through the Standard
update's pull request, which the factory merges once its checks pass; the page
says when the repository still runs the other mode, and so does
`ChecksApplied`: False, reason `Pending`, until the pull request merges. It takes effect only when the Container's
Standard can do it (`checksBeforeRelease: true` on the Standard: go-standard,
go-operator-standard, ts-standard and python-standard): otherwise CI keeps the
full check on every change, and the Container's `ChecksApplied` condition is
False, reason `StandardRunsFullChecks`, which the page shows.

The light check is a target of the app's `Makefile`. A repository that still
has its Standard's Makefile has it; an app with a Makefile of its own, such as
one a Standard update left out because the app changed the same lines
(`StandardUpdated` False, `FilesBehind`), needs a `check-light` target before
it switches: lint and the type or vet checks, the fast part of its `check`.
Until it has one, the factory holds the switch rather than let CI fail every
change: `ChecksApplied` and `StandardUpdated` are False, reason
`NoLightCheck`, and CI keeps running the full check on every change. Adding
the target, through a normal issue for the app, lets the switch through on
its own.

With `BeforeRelease`, a Crew that tags releases (`tagReleases`) doesn't tag at
once: it pushes the branch `release-check/vX.Y.Z` at the release's commit, waits
for its `full` job, tags once it passes and deletes the branch. If you tag by
hand, do the same, since nothing else runs the full check:

```bash
git push origin <commit>:refs/heads/release-check/v1.4.0
# wait for "check / full (push)" on that commit to pass in the repository's Actions
git tag v1.4.0 <commit> && git push origin v1.4.0
git push origin --delete release-check/v1.4.0
```

A failed `full` job means the commit isn't fit to release: fix it on `main`
and run the check again on the new commit. The Crew tags nothing then (its
`Released` condition says `FullCheckFailed`) and files `Full check fails for
vX.Y.Z` in the release's milestone, whose merge brings the release round again.

One case doesn't reach the repository: a change of checks whose files were
changed in the repository since in a way that doesn't merge with it, such as a
hand-edited `.gitea/workflows/check.yaml`. No pull request opens; the
Container's `StandardUpdated` and `ChecksApplied` are False, reason
`ChecksLeftOut`, naming the file, and CI keeps its mode until the Container's
checks or the Standard's `ref` change again.
