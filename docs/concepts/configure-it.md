# Configuration

You configure thopus by changing fields on its objects: the project, an app, a part, a
crew or an Agent.

![The five objects you configure, and what you set on each. A project holds apps, an app holds parts, each part has a crew, and the crew names its Agents. The project has defaults for its apps. The app has preferences, Domains, the number of issues at once and the release schedule. The part has its framework and licence. The crew has approval, routes and a cost limit. The Agent has its model and machines.](../drawings/settings-map.svg)

The examples below work on an app called `webshop` with a part `orders-api`. Each
file holds only the lines that change. A patch keeps the rest of the object, but it
replaces a whole list: name every route or rule you want to keep.

## Require your approval

By default, no merge waits for you. With this rule, every change of the app does:

```yaml {filename="approval.yaml"}
spec:
  crewDefaults:
    approval:
      - require: Person
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file approval.yaml
```

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

Approve the pull request [with an account of your
own](../getting-started/approvals.md#make-yourself-an-account-in-gitea): the approval of
`c4admin` doesn't count. The changes that prepare a release wait for you too.

Each part has its own crew, and the crew of a part that comes later starts with the app's
rules too.

**What overrules it:** [rules on a crew](../getting-started/approvals.md#other-rules-for-one-part),
for that part. An agent's change to a protected file, such
as the CI workflow, goes separately and merges once the reviewer approves it.

### Only for some files

A rule can [name the files that matter](../getting-started/approvals.md#what-a-rule-says).
Each file takes the first rule that matches it, so put the strict rules first. The
strictest answer then holds for the whole change:

![One change touches three files, and the strictest answer decides for all of it. The usage page needs only green checks. The Python file needs the reviewer. The file with the dependencies needs you. So the whole change waits for you.](../drawings/strictest-wins.svg)

## Send hard issues to a stronger model

[Create the Agent `implementer-strong`](../guides/models.md#send-some-issues-to-another-agent)
first: a crew that names a missing Agent starts no issues. Then add a route to the crew:

```yaml {filename="routes.yaml"}
spec:
  routes:
    - label: hard
      implementer: {name: implementer-strong}
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file routes.yaml
```

Make the label `hard` in the part's repository (*Issues*, *Labels*), and put it on an issue
before `status/ready`. Then `implementer-strong` writes the change, and the crew's reviewer
still judges it. A label added once the work has started counts only for the next try.

**What overrules it:** a route higher in the list that fits the same issue.

## Use fewer repositories

If your project gives every part a repository of its own (`multirepo`), one app can
choose otherwise:

```yaml {filename="layout.yaml"}
spec:
  layout: monorepo
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file layout.yaml
```

New parts with the same Git host, Standard and Deployment now share a repository. Planned
this way from the start, the webshop has two: one for its three Python parts, one for the
storefront in TypeScript.

**What overrules it:** nothing, but a part that exists stays where it is. On v0.33.0 to
v0.33.2, TypeScript, Python and AWS parts [need
`multirepo`](../getting-started/problems.md#on-v0332-or-older).

## Say what your cluster is good for

[`after v0.33.2`](../reference/status.md)

The planner [chooses between your cluster and AWS](idea-to-plan.md#kubernetes-or-aws) for each part. It weighs how
many people use the app at once against this number of the chart:

```yaml {filename="values.yaml"}
# 10000 is the default, an estimate for a cluster of one machine
clusterPeople: 500   # a mini PC at home
```

[Put it in your settings file](../install/upgrade.md#change-a-setting). It counts for parts planned after it.

**What overrules it:** you, in a prompt. AWS always waits for your yes.

## When a change takes effect

| Set once, when the part is made | Follows by pull request | At any time |
| --- | --- | --- |
| Framework, Compute, Deployment | The Standard's files, when you choose a new version | Approval, routes, reviewer |
| Connectors and Domains | The part's `checks` | Cost limit |
| Licence | | `parallel`, release schedule, pause |
| Git host, repository and folder | | Where a part deploys |

## Main settings

On a crew that the planner made, the app writes `parallel` and `releaseCadence` back, so
set those two on the app. `crewDefaults` on the app fills approval and the cost limit where
such a crew has none.

| Setting | Where you set it | If two disagree | Guide |
| --- | --- | --- | --- |
| Repositories, `layout` | App or project | The app | [Use fewer repositories](#use-fewer-repositories) |
| Preferences, `preferences` | App or project | The app's list replaces the project's | [Your first app](../getting-started/problems.md#2-say-how-you-like-things-built) |
| Licence, `license` | Part or project | The part | [Your repositories](scaffolding.md#what-a-new-repository-contains) |
| Issues at once, `parallel` | App, or a crew you wrote | The app, on crews it planned | [Limit the work](../operate/cost.md#change-how-much-runs-at-once) |
| Release schedule, `releaseCadence` | App, or a crew you wrote | The app, on crews it planned | [Schedule](../getting-started/schedules.md#set-a-release-schedule) |
| Who writes and reviews, `routes` | Crew | The first route that matches, for each role | [Models](../guides/models.md#send-some-issues-to-another-agent) |
| Approval, `approval` | App, in `crewDefaults`, or crew | The crew. Then the first rule that matches each file; then the strictest of all files | [Approvals](../getting-started/approvals.md#require-approval-for-risky-changes) |
| Cost limit, `taskBudgetUSD` | App, in `crewDefaults`, or crew | The crew | [Cost](../operate/cost.md#limit-the-cost-of-an-attempt) |
| Daily budget, `dailyBudgetUSD` | App | | [Cost](../operate/cost.md#limit-the-cost-of-a-day) |
| Model, `model` | Agent, or the chart for its own Agents | An upgrade sets the chart's Agents back | [Models](../guides/models.md#set-the-charts-models) |
| Machines for agents | Agent or chart | The Agent, field by field | [Requirements](../install/requirements.md#what-the-factory-trusts) |
| Failed issues, `autopilot` | App | | [Autopilot](../getting-started/steer.md#decide-what-happens-to-failed-issues) |
| People at once, `clusterPeople` | Chart | | [For your cluster](#say-what-your-cluster-is-good-for) |
| Drafting a missing template, `templateDrafts` | Project | | [Shared templates](../shared-templates.md#when-nothing-installed-fits) |
| Tries to correct a plan, `correctionTries` | App | | 2 by default, at most 5. More can cost more |
| Coding rules | Standard, or `AGENTS.md` | | [Rules](../guides/better-results.md#tell-the-agents-how-you-work) |

## Next steps

- [Require your approval](../getting-started/approvals.md): the rules in full.
- [Change a running app](../getting-started/steer.md): most changes need no setting.
