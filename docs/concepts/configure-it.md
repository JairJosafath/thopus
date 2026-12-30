# Configuration

You change how thopus works on five pages of the UI: the project's settings, an app, a part, a crew and an agent.

![What you can set, and on what. A project holds apps, an app holds parts, each part has a crew, and the crew names its agents. The project has a daily budget, its Git hosts, environments and chat. The app has a daily budget, how many issues at once, and what happens to failed issues. The part has when the full checks run, and which version goes live. The crew has schedules, releases and a pause. The agent has its tool, model and limits.](../drawings/settings-map.svg)

Two more ways need no setting at all: say it under [*Ask for a change*](../guides/steer.md), such as "Release the orders API"
or "Put the two APIs together", or write it in [your coding rules](../guides/better-results.md).

## Where to set what

| You want to | Go to | Guide |
| --- | --- | --- |
| Limit a day's cost | **Settings**, *Projects & budgets*, or the app's *Settings* | [Cost](../operate/cost.md#limit-the-cost-of-a-day) |
| Use another model or tool | **Settings**, *Agents* | [Models](../guides/models.md#change-an-agents-model) |
| Keep code on GitHub or GitLab | **Settings**, *Git hosts* | [GitHub or GitLab](../guides/github.md) |
| Add a place to ship to | **Settings**, *Environments* | [Release and deploy](../guides/deploys.md#add-an-environment) |
| Choose where an app goes | The app's *Settings*, *Where it goes* | [Release and deploy](../guides/deploys.md#choose-where-an-app-goes) |
| Approve from your phone | **Settings**, *Chat* | [Slack and Matrix](../guides/matrix.md) |
| Build more at once | The app's *Settings*, *Parallel* | [Limit the work](../operate/cost.md#change-how-much-runs-at-once) |
| Decide about failed issues | The app's *Settings*, *Autopilot* | [Autopilot](../guides/steer.md#decide-what-happens-to-failed-issues) |
| Do work on a timer | The crew's page | [Schedules](../guides/schedules.md) |
| Stop | *Pause* on the app or the crew | [Pause](../guides/approvals.md#pause-an-app) |

## Rules that hold a change for you

By default, no merge waits for you. A rule changes that, for every change or for some files:

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

Each file takes the first rule that matches it. The strictest answer then holds for the whole change:

![One change touches three files, and the strictest answer decides for all of it. The usage page needs only green checks. The Python file needs the reviewer. The file with the dependencies needs you. So the whole change waits for you.](../drawings/strictest-wins.svg)

Rules have no form in the UI yet: [Approvals](../guides/approvals.md) says who sets them, and how you answer.

## When a change takes effect

| Set once, when the part is made | Follows by pull request | At any time |
| --- | --- | --- |
| Tech stack, machine size, way to ship | The quality standard's files, when you choose a new version | Approval, reviewer, agents |
| Data stores and guides to your field | When the full checks run | Budgets and limits |
| Licence | | Issues at once, release schedule, pause |
| Git host, repository and folder | | Where a part deploys |

## If two settings disagree

| Setting | What wins |
| --- | --- |
| Daily budget of an app and of its project | The lower one, as each stops runs |
| Issues at once, and the release schedule | The app, on crews that it planned |
| Approval rules, and the limit for one attempt | The crew, over the app |
| Preferences | The app's list replaces the project's |
| An agent's model | What you chose in the UI, over the release's |

Some settings are only in files, such as routes to another agent or a repository for each part. [Crews from
files](../advanced/crew.md) and [templates and rules from files](../advanced/templates.md) have them.

## Next steps

- [Approvals](../guides/approvals.md): what waits for you, and how you answer.
- [Change a running app](../guides/steer.md): most changes need no setting.
