# What is thopus

thopus is a Kubernetes operator that plans, builds and releases apps with AI agents.
You describe the app. Agents plan it, write the code and review each other's
changes, on your own cluster.

![How thopus works, from left to right. You ask for an app that checks the facts in a YouTube video. In your Kubernetes cluster the planner maps it and writes issues with checklists. An implementer builds an issue, and a reviewer judges the change. thopus merges it and releases it. What breaks comes back as a proposed issue, which waits until you or a triager accept it.](../drawings/the-loop.svg "By default the agent is Claude Code and the Git host is Gitea.")

Unless you say otherwise, thopus merges an agent's change only after another agent
approved it. A deploy that fails, or an [alert](../guides/alerts.md) from a tool that you connect,
comes back as a *proposed* issue. Agents start on it once you accept it, or your triager
does: an agent that sorts issues.

## A real change

![Pull request 2 of orders-cli in Gitea, "Total an order", merged](../images/merged-pull-request.webp "The top of the page in Gitea. A real run, thopus 0.3.0, and the only one with real models that is published. c4admin is the account that thopus merges with.")

*Total an order* asked for a command that prints what an order costs. One agent wrote
232 lines, and another checked them against its five points. About four minutes
after the issue was ready, thopus merged them.

## What it can build

![What thopus can build today, nine kinds of app. A web page or browser game, a service, a command, a worker, a job, a function on AWS, a Kubernetes operator and a VS Code extension each show the languages and tools they start with. The ninth, a phone app, is grey: for that one you bring your own template.](../drawings/shelf.svg)

A new part starts from a template, as code that runs, with tests and checks. Its
repository is plain Git. Delete the app in thopus, and the repository stays.

## When to use thopus

| It fits when | It doesn't fit when |
| --- | --- |
| You have a Kubernetes cluster to spare | The only cluster you have runs production |
| You want the agents, the code and the keys on machines you run | The people who share it don't trust each other |
| Your apps have tests, or can get them | You want one agent for a task now and then |
| You already deploy with a tool such as Argo CD or AWS CloudFormation | You need something that runs your app: thopus hands over the release |

The model's provider still sees the code that agents work on, unless you [host the
model](../guides/models.md#a-model-you-host). thopus is before 1.0:
[Feature status](../reference/status.md) says what has run and what was only tested.

## Next steps

- [Quickstart](../getting-started/quickstart.md): run it on your own machine, without
  a key.
- [The ontology](how-thopus-understands.md): how a request becomes goals, rules and parts.
- [How agents are guided](how-agents-are-guided.md): how an agent knows what to do.
