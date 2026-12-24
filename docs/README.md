# The docs of thopus

<!-- Made from docs/site/nav: change it there, then run `go run . index` in docs/site. -->

These are the guides of this branch. <https://jairjosafath.github.io/thopus/> has them for each
release, with search and with a page for every custom resource and chart value.

## Get started

New here? Run the [quickstart](getting-started/quickstart.md) to watch one change go from a plan to a merge on your own machine, then [build an app of your own](getting-started/problems.md). To put thopus on a cluster for real, begin with its [requirements](install/requirements.md).

- [What is thopus](concepts/what-is-thopus.md): One real change from issue to merge, who thopus is for, and what it does not do.
- [Quickstart](getting-started/quickstart.md): Run the whole loop on your own machine with one command, without an account or a model key.
- [Build your first app](getting-started/problems.md): Describe an app in a few sentences, let agents build it, run it, and ask for a change.
- [Tour of the UI](guides/ui.md): What each screen of the web UI is for, and where you approve, ask and pause.
- [Set up with an AI agent](getting-started/ai-agent.md): Paste a prompt, and your own coding agent checks the machine, shows its plan and does the setup.

### Install

Put thopus on a Kubernetes cluster you own. Read the [requirements](install/requirements.md) first: an install needs a cluster it can trust with everything on it. Then take the short way, [Install with Helm](getting-started.md), or a [production install](getting-started/dedicated.md) for a team.

- [Requirements](install/requirements.md): What the cluster needs, what the install reaches, and who you trust by running it.
- [Install with Helm](getting-started.md): Install the chart, check it with a scripted agent, and connect a model.
- [Model credentials](install/credentials.md): Give the agents a Claude subscription token or an API key, check it and replace it.
- [Production install](getting-started/dedicated.md): A team install with TLS, single sign-on, two operators and backups.
- [Verify and mirror](install/verify.md): Check the signatures of a release, refuse unsigned images, and pull from your own registry.
- [Upgrade](install/upgrade.md): Move to a new release, change a setting, or go back.
- [Uninstall](install/uninstall.md): What helm uninstall removes, what it leaves, and how to remove the rest.

## Concepts

How thopus works, for people who decide on it or run it. Start with [How a change gets built](concepts/change.md), which follows one issue to its merge. If you decide on it, read [Risks](concepts/risks.md) and [How thopus compares](comparison.md) next.

- [How a change gets built](concepts/change.md): One issue from label to merge, step by step, with who acts and where you can step in.
- [Problems and Units](concepts/model.md): The objects you write, the ones thopus makes, and which owns which.
- [Scaffolding and Standards](concepts/scaffolding.md): What is written into a Unit's repository once, and which files stay current.
- [Crews, Agents and Tasks](concepts/crews.md): Who does each job, what needs your approval, and what stops a Crew.
- [Releases and deploys](concepts/releases.md): How merged changes get a version and reach the place they run.
- [What runs where](concepts/where-it-runs.md): The pods, namespaces and credentials of an install, and what leaves the cluster.
- [The fence](concepts/fence.md): What an agent can reach, change and spend, and how to check it yourself.
- [Risks](concepts/risks.md): What can go wrong with agents that merge code, what limits it, and what is left to you.
- [How thopus compares](comparison.md): When to choose thopus, Warp's factory or a coding agent on its own, with sources.
- [Glossary](concepts/glossary.md): Every kind and every word of ours, in a sentence or two.

## Guides

One task per page, for a thopus that runs. If agents already work for you, start with [Write a good issue](guides/write-issues.md): it decides most of what you get back.

### Recipes

A recipe is one whole path with all its files, where the other guides take one task each. Start with [Your first month on your own code](guides/recipe-first-month.md) if you bring a repository. Take [From an alert to a fix](guides/recipe-alert-to-fix.md) when an app already runs.

- [Your first month on your own code](guides/recipe-first-month.md): Put agents on a repository you have, and loosen what waits for you step by step.
- [From an alert to a fix](guides/recipe-alert-to-fix.md): Let an alert become an issue, a pull request and, once you approve it, a fix.

### Ask for work

Agents start from an issue on your Git host, or from a sentence that you give an app and that a planner turns into issues. Start with [Write a good issue](guides/write-issues.md). When you already have an app that a planner made, [Change a running app](getting-started/steer.md) is the shorter way.

- [Write a good issue](guides/write-issues.md): What a Crew needs in an issue, with weak and strong examples side by side.
- [Change a running app](getting-started/steer.md): Ask for a change in your own words, answer questions, and handle suggestions and failed issues.
- [Let an app fix itself](guides/autopilot.md): Choose what a Problem may decide without you, and what still reaches you.
- [Schedule recurring work](getting-started/schedules.md): File an issue on a timer, such as dependency updates every Monday.
- [Build an app by hand](getting-started/first-app.md): Write the Unit, the Crew and the issue yourself, and read the pull request that comes back.
- [Example: the webshop](getting-started/webshop.md): Four Units that use each other, read through file by file.

### Review and quality

In a new app a change merges when its checks pass and a second agent approves it; no person has to. Start with [Require your approval](getting-started/approvals.md) if you want to see some changes first. Go to [Get better results](guides/better-results.md) when what merges isn't good enough.

- [Require your approval](getting-started/approvals.md): Hold changes for a person by path, label or size, and let the rest merge.
- [Choose when CI runs](getting-started/checks.md): Run the full check on every change, or a light one until a release.
- [Get better results](guides/better-results.md): From what you see an agent do wrong to the one setting to change.

### Repositories

A new app starts from templates: a Framework gives it its first code, a Standard its rules and checks. Code that you already have keeps its own. Start with [Adopt a repository](adopt.md) to put agents on such code, or with [Write a template](template-authoring.md) when new apps should start your way.

- [Adopt a repository](adopt.md): Put a Crew on a repository you already have, with its own CI.
- [Write a template](template-authoring.md): Keep a Framework, a Standard or another part of the catalog in a Git repository of your own.

### Agents

A Crew names the Agents that work on one app: who writes, who reviews. An Agent names a program, such as Claude Code, and a model. Start with [Configure a Crew](guides/crew.md), then pick [other Agents](getting-started/agents.md) or [other models](guides/models.md) for it.

- [Configure a Crew](guides/crew.md): A whole Crew to copy, what each part does, and how to read its status.
- [Choose agents](getting-started/agents.md): The Agents that come with the chart, and which harness, provider and machine each can use.
- [Models and providers](guides/models.md): Change the model of a role, use Codex, or connect a model you host.
- [Test environments](guides/test-environments.md): Lease agents and CI a browser, a GPU, a Mac or a real phone.
- [Compare agents](guides/benchmarks.md): Run the same work on two Agents, and score finished work by your criteria.
- [Use your own Claude Code](external-agents.md): Take a Task on your laptop with your own agent, and hand it back for review.

### Connect

thopus works without any of these: the chart brings a Git host, Gitea. Connect GitHub or GitLab to keep the code there, Linear or Jira to take requests from, and Slack or Matrix to follow the work. Read [Choose a Git host](guides/git-hosts.md) before you describe your first app, because an app doesn't move to another host later.

- [Choose a Git host](guides/git-hosts.md): Gitea, GitHub or GitLab: what each needs, and what differs.
- [GitHub](github.md): Keep the repositories in your GitHub organization, with GitHub Actions as CI.
- [GitLab](guides/gitlab.md): Keep the repositories in a GitLab group, or publish releases to a GitLab project.
- [Take requests](getting-started/requests.md): Choose GitHub issues, Linear or Jira, and see how a user's request becomes planned work.
- [Requests from Linear](requests-linear.md): Turn labelled Linear issues into planned work, and report back on them.
- [Requests from Jira](requests-jira.md): Turn labelled Jira work items into planned work, and report back on them.
- [Chat on Matrix](guides/matrix.md): Follow and steer a project from Matrix rooms. Has the rooms and commands for Slack too.
- [Chat on Slack](chat-slack.md): Set up the same rooms and commands in your Slack workspace.

### Ship

A release is a version of an app that somebody can download or run. A deploy takes it to a place: a GitHub repository, a cluster or an AWS account. Start with [Release an app](getting-started/releases.md), then [deploy it](getting-started/deploys.md). [Alerts](alerts.md) from what runs come back as issues.

- [Release an app](getting-started/releases.md): Turn releases on, publish them to GitHub, and choose how often they go out.
- [Deploy an app](getting-started/deploys.md): Send each release to staging and production, approve it, and go back.
- [Publish releases, the older way](guides/publish-releases.md): What spec.publishReleases of a Crew does, for installs that still use it, and how to move to deploys.
- [Deploy to AWS](guides/aws.md): Ship each release to your AWS account as CloudFormation stacks.
- [Turn alerts into issues](alerts.md): Let Alertmanager or Sentry file a bug that a Crew picks up.

## Operate

Keep an install running, safe and affordable. [Day-to-day checks](getting-started/operations.md) says what to look at and what is normal; the other pages are one job each. No thopus yet? [Install it](getting-started.md) first.

- [Day-to-day checks](getting-started/operations.md): What to look at each week, what is normal, and where each job is described.
- [Access and single sign-on](operate/access.md): Let people sign in to the UI and Gitea with one account, and decide who may act.
- [The built-in Gitea](operate/gitea.md): Reach the chart's Gitea from outside the cluster, and replace its password and token.
- [Control cost](operate/cost.md): What drives the bill, how to cap it, and how to report what was spent.
- [Monitoring](monitoring.md): The factory's own metrics for Prometheus, with a Grafana dashboard and alerts.
- [Backup and restore](operate/backup.md): Copy an install while it runs, and bring it back on a new cluster.
- [When a node fails](operate/node-loss.md): What a drained or lost node stops, and what to set so that less does.

## Reference

Facts to look up. For what is proven and what is not, start with [Feature status](reference/status.md). For what a word means, the [Glossary](concepts/glossary.md) is quicker.

- [Feature status](reference/status.md): Which features have run for real, which with scripted agents, and which only in tests.
- [Conditions and reasons](reference/conditions.md): Each reason in the status of an object, what it means and what to do.
- [Issue labels](reference/labels.md): What each label on an issue starts, and who sets it.
- [Templates](templates.md): What each template gives an app, and which of them go together.
- [Compatibility](reference/compatibility.md): The Kubernetes and API versions, and how long each is supported.

### Commands

The options of each command, as it prints them. You run [quickstart.sh](reference/commands/quickstart.md), [thopus](reference/commands/thopus.md) and [thopus-session](reference/commands/thopus-session.md) yourself. The chart runs the operator, and an agent runs thopus-env.

- [thopus](reference/commands/thopus.md): Take Tasks with an agent outside the cluster.
- [thopus-session](reference/commands/thopus-session.md): Register work in a devcontainer, adopt a repository, or write a report.
- [thopus-env](reference/commands/thopus-env.md): Run commands and tests in a leased test environment.
- [operator](reference/commands/operator.md): The controller manager's flags.
- [quickstart.sh](reference/commands/quickstart.md): The quickstart script's options and variables.

## Help

When something does not work, look for what you see in [Troubleshooting](getting-started/troubleshooting.md) first. To work on thopus itself, begin with [From an issue to a merge](../CONTRIBUTING.md).

- [Troubleshooting](getting-started/troubleshooting.md): Find what you see, why it happens, and what to do.
- [FAQ](help/faq.md): Short answers to what people ask before and after they install.
- [Get help](help/support.md): Where to ask, what to send, and how to report a security problem.
- [Roadmap](../ROADMAP.md): What comes next in thopus, and what has to be true before it is called 1.0.
- [Instructions for AI agents](getting-started/agent-setup.md): What the prompt of "Set up with an AI agent" makes an agent do. Written for the agent, not for you.

### Contribute

Work on thopus itself: from an issue to a merged pull request, and how the code, the tests and these docs are put together.

- [From an issue to a merge](../CONTRIBUTING.md): Pick an issue, make the change, check it, and open the pull request.
- [Development environment](../DEVELOPMENT.md): Set up Linux, WSL or macOS, with every download in one folder of the checkout.
- [Project structure](dev/structure.md): What each folder of the repository holds.
- [API types and controllers](dev/api-and-controllers.md): Add or change a kind, a reconciler or a log line.
- [Tests](dev/testenv.md): What each tier of the tests covers, and how to run it.
- [Template tests](dev/templates-tested.md): The evidence behind each template, and which check to run after a change.
- [Release policy](dev/releases.md): When a release is cut, which number it gets, and what may not go out.
- [Writing style](dev/writing.md): The page shapes, words and evidence these docs use.
- [Build the docs site](site/README.md): Preview an edit, add a page, and see how a release publishes the docs.
