# What is thopus

Ada types one sentence about her shop. Agents on her own cluster plan it, build it
and judge each other's work, and thopus ships it. She steps in where she wants to.

![All of thopus on one page. Ada asks for a shop, in a browser, a chat, a tracker or a file. In her Kubernetes cluster a planner draws the map and files the first issues. One agent writes, the checks run, another agent judges, each agent in its own sandbox, and the operator merges. A release goes to staging and waits for Ada before production. Her taste, coding rules, yes and limits come in from below. What breaks comes back as an issue.](../drawings/one-page.svg "All of thopus. The rest of these docs zooms in on one corner at a time.")

## One true change

*Total an order*, said the issue: read an order, print what it costs. An agent wrote
232 lines, the checks ran, and a second agent went through the five points of the
checklist. Then thopus merged it: about four minutes, from the label to the merge.

![The merged pull request on Gitea](../images/real-pull-request.webp "The agent says how it met each of the five points. c4admin is the account that thopus merges with. A real run, thopus 0.3.0, and the only one with real models that we have published.")

An agent can't merge, not even its own work. Only the operator can, thopus's own
program, and only what was judged.

## What can it build?

![What thopus can build today, nine kinds of app on one shelf. A web page, a service, a command, a worker, a job, a function on AWS, a Kubernetes operator and a VS Code extension each show the languages and tools they start with. The ninth, a phone app, is grey: for that one you bring your own template.](../drawings/shelf.svg "Each starts as code that runs, with tests and checks. Grey is a kind without a template yet.")

## Your code outlives it

Delete the app in thopus, and the repositories stay. They're plain Git, and
each holds its own tests, checks and CI.

## Is it for you?

- **Yes, if** you have a Kubernetes cluster to spare, and want the agents, the code
  and the keys on machines you run. The model's provider still sees the code that
  agents work on.
- **Not on the cluster that runs your production,** and not shared with people you
  don't trust.
- **Not a place to run your app.** It hands each release to what does, such as Argo CD
  or AWS.
- **Not a promise that the code is right.** That rests on your tests and your issues.
- **Something else fits better** when you have one repository and a task now and then
  (a coding agent on its own), or want no cluster at all (a hosted factory, such as
  Warp's). thopus is free, you run it, and it merges by itself. It's also before
  1.0, and [has proven less](../reference/status.md).

## Next steps

- [Quickstart](../getting-started/quickstart.md): watch it run on your own machine,
  without a key.
- [The ontology](how-thopus-understands.md): how one sentence becomes a map.
- [How agents are guided](how-agents-are-guided.md): and the map one line of code.
