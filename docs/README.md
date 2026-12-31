# The docs of thopus

<!-- Made from docs/site/nav: change it there, then run `go run . index` in docs/site. -->

These are the guides of this branch. <https://jairjosafath.github.io/thopus/> has them for each
release, with search and with a page for every custom resource and chart value.

## Get started

New here? Run the [quickstart](getting-started/quickstart.md) to watch one change go from a plan to a merge on your own machine. Then [set up](getting-started/set-up.md) a project and an AI in the browser, and [build an app of your own](getting-started/problems.md).

- [What is thopus](concepts/what-is-thopus.md): All of thopus on one page, one true change, what it can build, and whether it's for you.
- [Quickstart](getting-started/quickstart.md): Run the whole loop on your own machine with one command, or paste a prompt and let your coding agent do it. No account or model key.
- [Set up](getting-started/set-up.md): Five steps in the browser: sign in, a project, an AI, a daily budget and your first idea.
- [Build your first app](getting-started/problems.md): Describe an app in a few sentences, let agents build it, run it, and ask for a change.
- [Tour of the UI](guides/ui.md): What each screen of the web UI is for, and where you approve, ask and pause.

### Work with it

Agents start from an issue on your Git host, or from a sentence that you give an app. Start with [Write a good issue](guides/write-issues.md): it decides most of what you get back.

- [Write a good issue](guides/write-issues.md): What a Crew needs in an issue, with weak and strong examples side by side.
- [Change a running app](guides/steer.md): Ask for a change in your own words, answer questions, and handle suggestions and failed issues.
- [Bring your own repository](guides/adopt.md): Put a Crew on a repository you already have, with its own CI.

## How it works

Begin with [the ontology](concepts/how-thopus-understands.md), what thopus knows about your app. Then see [how that guides an agent](concepts/how-agents-are-guided.md) to one line of code.

- [The ontology](concepts/how-thopus-understands.md): What thopus knows about your app, from its goals to its parts, and what each agent gets of it.
- [From idea to plan](concepts/idea-to-plan.md): How a plan is filled in, looked up and cut into small tasks, and what is left for you to answer.
- [Explore the ontology](guides/explorer.md): Walk through what thopus knows in 3D, see what a change may break, and propose one.
- [Diagrams](concepts/diagrams.md): Your app drawn in C4, crow's foot, BPMN, UML and more, from what thopus knows.
- [How agents are guided](concepts/how-agents-are-guided.md): What an agent is told, who reviews it, which instruction wins, and what thopus learns.
- [Why Kubernetes](concepts/where-it-runs.md): Why agents run on a cluster, what runs where, and what leaves it.
- [Start small, then grow](concepts/model.md): How an idea becomes parts, how an app grows, and one repository or many.
- [How a change gets built](concepts/change.md): One issue from label to merge, step by step, with who acts and where you can step in.
- [Who does the work](concepts/crews.md): Who does each job, what needs your approval, and what stops a Crew.
- [Your repositories](concepts/scaffolding.md): What thopus writes into a repository once, and which files keep following.
- [From merge to production](concepts/releases.md): When a change goes live, and how you approve production.
- [What an agent can't do](concepts/fence.md): What an agent can reach, change and spend, and how to check it yourself.

## Configure

[Configuration](concepts/configure-it.md) says where to set what. The other pages take one subject each.

- [Configuration](concepts/configure-it.md): Where to set what in the UI, and what wins when two settings disagree.
- [Approvals](guides/approvals.md): Choose which changes, specs and apps wait for you, by example.
- [Models](guides/models.md): Change an agent's model, add an agent, and use a model that you host.
- [Cost](operate/cost.md): Limit what a day may cost, and see what you spent.
- [Your coding rules](guides/better-results.md): Tell agents how you want the code written, and give them your terms and MCP servers.
- [Schedules](guides/schedules.md): File an issue on a timer, and choose when releases go out.
- [Test environments](guides/test-environments.md): Lend agents a browser, a database or a machine for their tests.
- [Measure your crew](guides/benchmarks.md): Compare two agents on the same work, and judge merged work by your criteria.
- [Your own AI](guides/external-agents.md): Let the AI you already use, such as Claude Code on your subscription, plan your apps. No model key.
- [Your own AI in a crew](guides/your-ai-in-a-crew.md): Let the Claude Code on your laptop take an issue, and thopus review it.
- [Write a template](guides/template-authoring.md): Start new repositories from your own stack and rules.
- [Shared templates](guides/shared-templates.md): What happens when no installed template fits, and the public list of templates.

## Connect and ship

thopus works without any of these: the chart brings a Git host, Gitea. Choose [another one](guides/github.md#compare-the-three) before you describe your first app, because an app doesn't move later.

- [What you can plug in](concepts/sockets.md): The places where thopus takes what you already have, and what fits each.
- [GitHub or GitLab](guides/github.md): Keep your code, issues and CI in GitHub, GitLab or a Gitea of your own.
- [Requests from GitHub, Linear and Jira](guides/requests.md): Turn what your users ask for into planned work, and answer them once it ships.
- [Slack and Matrix](guides/matrix.md): Read your project's news in chat, and approve from your phone.
- [Release and deploy an app](guides/deploys.md): Ship each version to GitHub, GitLab, a cluster or AWS, and approve production.
- [Deploy to AWS](guides/aws.md): Ship each release to your AWS account as CloudFormation stacks.
- [Call AWS from a cluster](guides/aws-from-cluster.md): Let a part in your cluster call a function on AWS, without a key.
- [Alerts](guides/alerts.md): Let Alertmanager or Sentry file a bug that waits for you or a triager.

## Install and operate

Put thopus where your team can reach it, and keep it running. Not sure where? Start with [Where can I run it?](install/where.md)

### Install

One command each: the [quickstart](getting-started/quickstart.md) for your own machine, or a [production install](getting-started/dedicated.md) for a team.

- [Where can I run it?](install/where.md): On your own machine, on a cluster someone else runs, or on one that you rent. What each asks of you.
- [Requirements](install/requirements.md): What the cluster needs, what the install reaches, and who you trust by running it.
- [Your responsibility](install/responsibility.md): What stays yours when agents work for you, from the bill to the code, and what you can do about each.
- [Production install](getting-started/dedicated.md): A team install with TLS, single sign-on, two operators and backups.
- [Upgrade and roll back](install/update.md): Move to a new release with one command, see what it does to work that is going on, or go back.
- [Uninstall](install/remove.md): Remove thopus with one command, and choose whether your repositories go with it.

### Operate

[Day to day](getting-started/operations.md) says what to look at and what is normal. The other pages are one job each.

- [Day to day](getting-started/operations.md): What to look at each week, what is normal, and where each job is described.
- [Access and single sign-on](operate/access.md): Let people sign in to the UI and Gitea with one account, and decide who may act.
- [Backup and restore](operate/backup.md): Copy an install while it runs, and what to have ready to bring it back.

## Reference

Facts to look up. For what is proven and what is not, start with [Feature status](reference/status.md). For what a word means, the [Glossary](concepts/glossary.md) is quicker.

- [Feature status](reference/status.md): Which features have run for real, which with scripted agents, and which only in tests.
- [Conditions and reasons](reference/conditions.md): Each reason in the status of an object, what it means and what to do.
- [Issue labels](reference/labels.md): What each label on an issue starts, and who sets it.
- [Templates](reference/templates.md): What each template gives an app, and which of them go together.
- [Glossary](concepts/glossary.md): Every kind and every word of ours, in a sentence or two.

### Commands

The options of each command, as it prints them. You run [quickstart.sh](reference/commands/quickstart.md), [thopus](reference/commands/thopus.md) and [thopus-session](reference/commands/thopus-session.md) yourself. The chart runs the operator, and an agent runs thopus-env.

- [thopus](reference/commands/thopus.md): Take Tasks with an agent outside the cluster.
- [thopus-session](reference/commands/thopus-session.md): Register work in a devcontainer, adopt a repository, or write a report.
- [thopus-env](reference/commands/thopus-env.md): Run commands and tests in a leased test environment.
- [operator](reference/commands/operator.md): The controller manager's flags.
- [quickstart.sh](reference/commands/quickstart.md): The quickstart script's options and variables.

## Help

When something does not work, look for what you see in [Troubleshooting](help/troubleshooting.md) first. To work on thopus itself, begin with [From an issue to a merge](../CONTRIBUTING.md).

- [Troubleshooting](help/troubleshooting.md): Find what you see, why it happens, and what to do.
- [Questions and support](help/support.md): Short answers, what to send with a report, and how to report a security problem.
- [Logo and name](help/logo.md): Download the logo, and see how to use it and how to write the name.

### Contribute

Work on thopus itself: from an issue to a merged pull request, and how the code, the tests and these docs are put together.

- [From an issue to a merge](../CONTRIBUTING.md): Pick an issue, make the change, check it, and open the pull request.
- [Development environment](dev/development.md): Set up Linux, WSL or macOS, with every download in one folder of the checkout.
- [Project structure](dev/structure.md): What each folder of the repository holds.
- [API types and controllers](dev/api-and-controllers.md): Add or change a kind, a reconciler or a log line.
- [The ontology engine](dev/ontology.md): The typed files of a Problem's context, and the questions the engine answers about them.
- [Tests](dev/testenv.md): What each tier of the tests covers, and how to run it.
- [Template tests](dev/templates-tested.md): The evidence behind each template, and which check to run after a change.
- [Releases](dev/releases.md): When a release is cut and which number it gets, how to cut and check one, and what to do when it fails.
- [What only a maintainer runs](dev/maintainer.md): The Kind cluster, a real GitHub organization, and the scripts for GitHub issues.
- [Checks by hand](dev/manual-checks.md): Run the checks that need a person's own account, cluster or machine, and hand in the evidence.
- [Evidence](dev/evidence.md): What shows that a change works, and where a picture goes.
- [Writing style](dev/writing.md): The page shapes, words and evidence these docs use.
- [Build the docs site](site/README.md): Preview an edit, add a page, and see how a release publishes the docs.

## Advanced: Kubernetes

For people who know Kubernetes, at your own risk. thopus needs none of this from you: the UI and the installers do the same. Here is how to do it with commands and files.

- [Check a cluster](advanced/check-cluster.md): See whether a cluster has what thopus needs, and test that its network plugin enforces policies.
- [Install with Helm](getting-started.md): Install the chart, check it with a scripted agent, and connect a model.
- [Try an install with the stand-in](getting-started/stand-in.md): Take an idea to a release on a new install, without a model key.
- [More for a production install](advanced/production.md): Secrets by hand, a database server, nodes for agents alone, signed images and your own registry.
- [Build an app by hand](getting-started/first-app.md): Write the Unit, the Crew and the issue yourself, and read the pull request that comes back.
- [Day to day with kubectl](advanced/day-to-day.md): Look around, make an app from a file, give one person rights, remove a project and drain a node.
- [Upgrade with Helm](install/upgrade.md): Move to a new release, change a setting, go back, or cross a release that breaks the API.
- [Uninstall by hand](install/uninstall.md): What helm uninstall removes, what it leaves, and how to remove the rest.

### Configure from files

What the UI sets, as files, and what belongs to the cluster: templates, scorers and test environments.

- [Approval rules](advanced/rules.md): Hold a change, a file or a spec for a person, for an app or for one part.
- [Crews](advanced/crew.md): Name a triager, a spec writer or a verifier, and set routes, limits and schedules.
- [Agents and models](advanced/agents.md): Set the chart's models, add an agent, and use a model server, a price or a key of your own.
- [Benchmarks and Scorers](advanced/benchmarks.md): Compare agents from a file, and judge merged work by your own sentences.
- [Templates and rules](advanced/templates.md): Add your own templates, a Standard, a Domain or a licence, and install a shared template.
- [Test environments, by file](advanced/test-environments.md): Add a database, a GPU, a Mac or real phones for the tests.
- [Your own Claude Code, by hand](advanced/outside-agent.md): Register an agent outside the cluster and write its files yourself.

### Connect and ship from files

Git hosts, chat, requests, alerts and places to deploy to, as objects and Secrets.

- [Git hosts](advanced/git-hosts.md): Connect GitHub, GitLab or a Gitea of your own, keep the templates there, and disconnect.
- [Chat by hand](advanced/chat.md): Turn chat on, run a Matrix homeserver, and make a Chat from a file.
- [Requests](advanced/requests.md): Connect Linear, Jira or GitHub issues as a source of requests.
- [Connect an alert tool](advanced/alerts.md): Connect Alertmanager, Sentry or your own tool.
- [Bring your own repository, by hand](advanced/adopt.md): Put a crew on a repository that you already have.
- [Deploys](advanced/deploys.md): Environments from files, back to an earlier version, and Argo CD.
- [AWS](advanced/aws.md): Make a target and an AWS app from files, and say what the app promises.
- [AWS from a cluster](advanced/cluster-to-aws.md): Name the issuer of the cluster, and who calls which function.

### Look after the cluster

The jobs that touch the cluster itself.

- [The built-in Gitea](operate/gitea.md): Reach the chart's Gitea from outside the cluster, and replace its password and token.
- [Monitoring](operate/monitoring.md): The factory's own metrics for Prometheus, with a Grafana dashboard and alerts.
- [Restore a backup](advanced/restore.md): Bring a backup back on a new cluster, and try it before you need it.
- [Troubleshooting with kubectl](advanced/troubleshooting.md): The commands behind Troubleshooting, and what goes wrong in the cluster itself.
