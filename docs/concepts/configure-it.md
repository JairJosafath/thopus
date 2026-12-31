# Configuration

You change how thopus works on five pages of the UI: the project's settings, an app, a part, a crew and an agent.

![What you can set, and on what. A project holds apps, an app holds parts, each part has a crew, which names its agents. The project has a budget, house rules, Git hosts, environments, chat and alerts. The app has where it goes, what waits for you, releases and a budget. The part has its full checks, the version that goes live and its promises. The crew has who helps, labels, and work on a timer. The agent has its tool, model and limits.](../drawings/settings-map.svg)

Two more ways need no setting at all: say it under [*Ask for a change*](../guides/steer.md), such as "Release the orders API"
or "Put the two APIs together", or write it in [your coding rules](../guides/better-results.md).

## Where to set what

| You want to | Go to | Guide |
| --- | --- | --- |
| Limit a day's cost | **Settings**, *Projects & budgets*, or the app's *Settings* | [Cost](../operate/cost.md#limit-the-cost-of-a-day) |
| Limit one attempt at an issue | The app's *Settings*, *Cost per attempt* | [Cost](../operate/cost.md#limit-the-cost-of-an-attempt) |
| Use another model or tool | **Settings**, *Agents* | [Models](../guides/models.md#change-an-agents-model) |
| Use a model you host | **Settings**, *Model servers* | [Models](../guides/models.md#a-model-you-host) |
| Say how code is written | **Settings**, *Projects & budgets*, *Change the house rules* | [Your coding rules](../guides/better-results.md#set-the-house-rules) |
| Keep code on GitHub or GitLab | **Settings**, *Git hosts* | [GitHub or GitLab](../guides/github.md) |
| Add a place to ship to | **Settings**, *Environments* | [Release and deploy](../guides/deploys.md#add-an-environment) |
| Choose where an app goes | The app's *Settings*, *Where it goes* | [Release and deploy](../guides/deploys.md#choose-where-an-app-goes) |
| Choose what waits for you | The app's *Settings*, *What waits for you* | [Approvals](../guides/approvals.md#choose-what-waits-for-you) |
| Publish releases on GitHub | The app's *Settings*, *Releases on GitHub* | [Release and deploy](../guides/deploys.md#publish-to-github-or-gitlab) |
| Choose when releases go out | The app's *Settings*, *When releases go out* | [Schedules](../guides/schedules.md#choose-when-releases-go-out) |
| Name more agents for a crew | The crew's page, *Who helps* | [Change a crew](crews.md#change-a-crew) |
| Take requests from Linear or Jira | The app's *Settings* | [Requests](../guides/requests.md#from-linear-or-jira) |
| Turn alerts into issues | **Settings**, *Alerts* | [Alerts](../guides/alerts.md#connect-a-tool) |
| Say what a part promises | The part's page, *Backups and recovery* | [Deploy to AWS](../guides/aws.md#say-what-the-app-promises) |
| Use a repository you have | *New idea*, *I have a repository* | [Bring your own repository](../guides/adopt.md) |
| Approve from your phone | **Settings**, *Chat* | [Slack and Matrix](../guides/matrix.md) |
| Build more at once | The app's *Settings*, *Parallel* | [Limit the work](../operate/cost.md#change-how-much-runs-at-once) |
| Decide about failed issues | The app's *Settings*, *Autopilot* | [Autopilot](../guides/steer.md#decide-what-happens-to-failed-issues) |
| Do work on a timer | The crew's page, *Ask for something regularly* | [Schedules](../guides/schedules.md) |
| Stop | *Pause* on the app or the crew | [Pause](../guides/approvals.md#pause-an-app) |

## Rules that hold a change for you

By default, no merge waits for you. A rule changes that, for every change or for some files:

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

Each file takes the first rule that matches it. The strictest answer then holds for the whole change:

![One change touches three files, and the strictest answer decides for all of it. The usage page needs only green checks. The Python file needs the reviewer. The file with the dependencies needs you. So the whole change waits for you.](../drawings/strictest-wins.svg)

[Approvals](../guides/approvals.md) shows how you choose them, and how you answer.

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
| Issues at once, and the release schedule | The app, on crews that it planned or made for a repository you have |
| Approval rules, and the limit for one attempt | The crew, over the app |
| Preferences | The app's list replaces the project's |
| An agent's model | What you chose in the UI, over the release's |

## What stays with whoever runs the cluster

Some things belong to the cluster or cost it something, and aren't an everyday choice:

| What | Where |
| --- | --- |
| Test environments, such as a database or a GPU | [Test environments](../advanced/test-environments.md) |
| Templates, standards and guides of your own | [Templates and rules](../advanced/templates.md) |
| Scorers, which judge merged work | [Scorers](../advanced/benchmarks.md#a-scorer) |
| Shipping through Argo CD, and logging in to AWS from the cluster | [Argo CD](../advanced/deploys.md#deploy-to-a-cluster-with-argo-cd), [the issuer](../advanced/cluster-to-aws.md) |
| A Matrix server of your own, and the port for alerts | [Chat](../advanced/chat.md), [the port](../advanced/alerts.md#open-the-port-to-the-sender) |
| The built-in Git host, and monitoring | [Gitea](../operate/gitea.md), [Monitoring](../operate/monitoring.md) |

## Next steps

- [Approvals](../guides/approvals.md): what waits for you, and how you answer.
- [Change a running app](../guides/steer.md): most changes need no setting.
