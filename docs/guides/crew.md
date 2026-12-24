# Configure a Crew

A Crew works the issues of one Unit, which is one app or service. Its settings
decide which Agents write and judge a change, how many issues they work on at
once, what may merge without you, and what a change may cost. Come here to set
those for a Unit you have, or to give a Unit its first Crew.

When a planner made your app, it made the Crews too, each with an implementer, a
reviewer and `parallel: 3`. You can change those the same way.

## What you need

- A Unit that is `Ready`, such as `orders-cli` of
  [Build an app by hand](../getting-started/first-app.md).
- The Agents it names, in the same project. The chart brings `implementer` and
  `reviewer`: [choose Agents](../getting-started/agents.md).

## Apply a whole Crew

```yaml {filename="crew.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-cli
  namespace: webshop
spec:
  unitRef: {name: orders-cli}      # can't change later
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}        # one Agent may do several jobs
  parallel: 2                      # two issues at once
  taskBudgetUSD: 20                # no further run once a Task has cost this
  approval:
    - paths: ["go.mod", "go.sum"]
      require: Person              # you approve a new dependency
    - paths: ["docs/", "*.md"]
      require: None                # documentation merges once CI passes
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"            # Mondays at 06:00
      timeZone: Europe/Amsterdam
      goal: Update the dependencies that have a new minor or patch version.
```

```bash
kubectl apply -f crew.yaml
```

Only `unitRef`, `implementer` and `reviewer` are required.

> [!NOTE]
> `kubectl apply` removes what an earlier `apply` set and the file now leaves
> out, so keep one file with all of it. `kubectl patch --type merge` keeps the
> other fields, but replaces a list whole.

## What happens then

1. The operator reads the Unit's issues once a minute. Where the Git host tells it
   of each change, it acts at once, and reads them all every ten minutes.
2. It takes an open issue that is labelled `status/ready`, has an *Acceptance
   criteria* heading with a checklist, and whose dependencies are closed. In a
   repository that several Units share, it takes only issues with its own Unit's
   label, `unit/<name>`. An issue without the checklist goes back to you, with a
   comment.
3. It starts a Task named after the Unit and the issue, such as `orders-cli-12`,
   up to `parallel` at a time. An issue labelled `priority/urgent` goes first,
   then what the next release needs.
4. The implementer pushes a branch, CI checks it and the reviewer judges it. The
   operator merges what passes, unless a rule of yours holds it.
5. When a Task fails, the issue gets `status/needs-human` and a comment that says
   why. It is tried again once it is labelled `status/ready`: by you, or by an
   app's [autopilot](autopilot.md). After three failed Tasks the Crew takes that
   issue no more.

A Task that waits for you or for something else takes no place from `parallel`.
[Crews, Agents and Tasks](../concepts/crews.md) follows one issue through all of it.

## Change what it does

Each block below goes under the Crew's `spec`.

### Let agents sort and prepare the issues

```yaml
triager: {name: reviewer}
specWriter: {name: planner}
specApproval: Person
```

The triager reads issues labelled `status/proposed`, one at a time, and decides:
ready, needs a spec, needs you, or a duplicate. It leaves issues in the milestone
`Later` alone. The spec writer writes `docs/specs/<issue>.md` for an issue
labelled `status/needs-spec`. You approve that, or the reviewer does with
`specApproval: Reviewer`. Without these two, both jobs are yours.

### Have each change tried out

```yaml
verifier: {name: reviewer}
```

After the reviewer approves, the verifier builds and starts the change, with
`make verify` or as the README says, and tries each acceptance criterion. This is
one more agent run for each round.

### Send some issues to another Agent

```yaml
routes:
  - label: hard
    implementer: {name: implementer-strong}
  - label: kind/docs
    reviewer: {name: implementer}
```

An issue with the label goes to the Agent the route names. For each job the first
route that matches decides. A route may name an implementer, a reviewer or a
verifier, at most 20 routes in all. The labels are read when the Task starts.
[Models and providers](models.md#send-some-issues-to-another-agent) makes the
second Agent.

### Choose what waits for you

```yaml
approval:
  - labels: ["risk/high"]
    require: Person
  - changedLinesOver: 400
    require: Person
```

Each changed file takes the first rule that matches it, and the strictest answer
counts for the change. A file that no rule matches needs the reviewer. A new rule
also holds for Tasks under way. Paths start at the root of the repository, so in a
shared one put the Unit's folder first.
[Require your approval](../getting-started/approvals.md) explains them.

### Limit the work and its cost

```yaml
parallel: 1          # 1 to 5
taskBudgetUSD: 10    # unset means no limit
```

The budget counts what the agents report, and is checked before a run starts, so
the last run can go past it. A Task at the limit waits with the reason
`OverBudget` until you raise it. A model other than Claude's needs
[a price](models.md#give-a-model-a-price) to be counted.

### Release what merged

```yaml
prepareReleases: true
tagReleases: true
releaseCadence: {every: Week, weekday: Friday, at: "17:00", timeZone: Europe/Amsterdam}
```

`prepareReleases` writes the changelog, `tagReleases` sets the tag, and the
cadence says how often: `Release` (as soon as it is done), `Day` or `Week`.
[Release an app](../getting-started/releases.md) does this from the app's Problem
instead, which then writes the cadence onto the Crews it made.

### Pause it

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"paused":true}}'
```

A paused Crew takes no new issue, and what is under way goes on. With
`pauseRuns: true` as well, the running agents stop too and save their work.
Set both to `false` to go on where they stopped.

## See that it worked

```console
$ kubectl -n webshop get crews
NAME          UNIT          IMPLEMENTER          REVIEWER          PHASE     PARALLEL   TASKS                               AGE
catalog-api   catalog-api   claude-implementer   claude-reviewer   Waiting   1                                              3h
orders-api    orders-api    claude-implementer   claude-reviewer   Working   2          ["orders-api-14","orders-api-15"]   3h
storefront    storefront    claude-implementer   claude-reviewer   Paused    1                                              3h
```

This is demo data. `Idle` means that no issue is ready, `Working` that `TASKS` has
work, and `Waiting` that something stops the Crew. The message says it in words:

```bash
kubectl -n webshop get crew orders-cli \
  -o jsonpath='{.status.conditions[?(@.type=="Ready")].message}{"\n"}'
```

An idle Crew answers `No ready issues`, or for example `No ready issues; 1 waits on
open dependencies`. `status.ready` lists the issues that wait for a free place, and
`status.waiting` those that wait for another issue.

## When it doesn't work

While the Crew is `Waiting`, its condition `Ready` is False, with one of these
reasons:

| Reason | What to do |
| --- | --- |
| `UnitNotFound` | Correct `unitRef`: it names no Unit in this project. As it can't change, make a new Crew. |
| `UnitNotReady` | Look at the Unit: `kubectl -n webshop get unit orders-cli -o yaml` says what it waits for. |
| `UnitNotProtected` | The repository's `main` doesn't require its checks yet. This is about [adopted repositories](../adopt.md#when-it-doesnt-work). |
| `AgentNotFound` | Make the Agent that the message names, or name another. |
| `ExternalNotAllowed` | An [agent outside the cluster](../external-agents.md) can't have this job. |
| `InvalidTimeZone` | Give `releaseCadence.timeZone` an IANA name, such as `Europe/Amsterdam`. |
| `GitProviderUnavailable`, `GitHostUnavailable` | The operator can't use the Git host. Read the message, and check the GitProvider. The Crew tries again by itself. |

Other conditions appear when you use what they are about: `Scheduled` for
`schedules`, `Released` for `tagReleases`, `Published` for releases on GitHub, and
`OutsideAgents` for agents outside the cluster.
[Conditions](../reference/conditions.md) lists the reasons.

The API server refuses a Crew that contradicts itself, and says why. This is its
answer to `publishReleases` without `tagReleases`:

```console
$ kubectl apply -f crew.yaml
The Crew "orders-cli" is invalid: spec: Invalid value: publishReleases needs tagReleases: only a release the Crew tagged is published
```

If the Crew is `Idle` and your issue stays where it is, check its label and its
checklist: [write an issue an agent can build](write-issues.md).

## Next steps

- [Require your approval](../getting-started/approvals.md), before you
  raise `parallel`.
- [Schedule recurring work](../getting-started/schedules.md), to keep
  dependencies current without asking each time.
- [Compare Agents](benchmarks.md), to know which one earns the job.
- [Every field of a Crew](../../config/crd/bases/factory.thopus.io_crews.yaml), with
  its limits and defaults.
