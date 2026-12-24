# Questions and answers

Short answers to what people ask before and after they install thopus, each with
the page that has the rest. If something doesn't work, start with
[Troubleshooting](../getting-started/troubleshooting.md).

## Before you install

### Do I need a Claude account to try it?

No. The [quickstart](../getting-started/quickstart.md) runs the whole loop with
a stand-in, a script that plays the agent. For real work, the agents need a
Claude token or an Anthropic API key, or [another
model](../guides/models.md).

### What are a Problem, a Unit and a Crew?

A Problem is what you want solved, in your words. A Unit is one app or service
that solves part of it. A Crew is the group of agents that works on a Unit. The
[glossary](../concepts/glossary.md) has every other word.

### What does it cost?

The software is free, under the Apache License 2.0. You pay for your cluster and
for the model. What a change costs depends on its size, the model and the number
of rounds, so we give no figure. Set `taskBudgetUSD` on the Crew before you
start, and [look at what was spent](../operate/cost.md) after some issues.

### Can I run it on the cluster I already have?

Only if everybody who can use the factory may also run code on that cluster,
because creating a Problem runs code. Give it a cluster of its own, away from
production ([what you trust](../install/requirements.md#what-the-factory-trusts)).

### Can I try it on my laptop?

Yes, on Linux, macOS or Windows with WSL, with Docker and an Intel or AMD
processor: the [quickstart](../getting-started/quickstart.md) makes a small
cluster there. The runs on record are on Linux; nobody has recorded one on macOS
or in WSL.

### Can it run on ARM nodes?

No. The published images are for `amd64` only.

### Can I use GitHub or GitLab instead of Gitea?

Yes: [choose a Git host](../guides/git-hosts.md) for each project. Both are
tested against an imitation of the service, and nobody has recorded a run against
the real one yet ([Feature status](../reference/status.md#git-hosts)).

### Can it work on a repository I already have?

Yes, it can [adopt it](../adopt.md), and leaves what is in it alone.

### Is it highly available?

No. Gitea is always one pod: with network storage it starts again on another
node. The operator is one pod by default. The [production
profile](../getting-started/dedicated.md) runs two, and the second takes over
within a minute ([When a node goes away](../operate/node-loss.md)).

### Can it run without access to the internet?

Not as it is. Agents need their model, and builds fetch packages. You can take
the images [from your own registry](../install/verify.md#use-your-own-registry)
and use [a model you host](../guides/models.md#a-model-you-host). A cluster with
no way out at all hasn't been tested.

### How is it different from Warp's factory, or from Copilot?

It runs on your cluster and it merges. [When to use
thopus](../concepts/what-is-thopus.md#when-to-use-thopus) says when it fits, and when
it doesn't.

## Safety

### Does it merge code by itself?

Yes, once CI and the reviewing agent pass, unless you say that a person has to
approve. [Require your approval](../getting-started/approvals.md) before
a Crew works on a repository that matters.

### Does my code leave my cluster?

What an agent reads goes to your model provider, as part of the prompts. An
agent can also reach any public site over HTTPS. [What leaves the
cluster](../concepts/where-it-runs.md#what-leaves-the-cluster) lists all of it.

### Does thopus send anything to its makers?

No. It has no usage tracking. The nodes do fetch its images from GitHub's
registry, `ghcr.io`.

### Can an agent read my model key?

Not the shared one. It stays in the model proxy, which adds it to the agents'
requests. A [credential that you give to one
project](../install/credentials.md#give-one-project-its-own-credential) is
different: that one is in the sandbox.

### How do I stop everything at once?

Stop the operator. It starts nothing new while it is down. An agent that is
already working goes on until its run ends:

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

To start again, set `--replicas` back to `1`, or to the number you had. For one
project, [pause its Problem](../install/upgrade.md#pause-the-work-first) instead.

## Day to day

### How do I add a project?

Add its name to `gitea.projects` in your settings file and apply it
([Change a setting](../install/upgrade.md#change-a-setting)).

### How do I remove a project?

First take its name out of `gitea.projects` and
[apply that](../install/upgrade.md#change-a-setting), or the next upgrade makes
it again. Then delete its work and its namespace, as in
[step 2 of Uninstall](../install/uninstall.md#2-delete-the-projects-while-the-operator-runs).
Its organization and repositories stay in Gitea until you delete them there.

### Where is Gitea's admin password?

In Secret `gitea-admin` in namespace `gitea`
([how to read and replace it](../operate/gitea.md#the-admin-password)).

### Why does an Agent's model go back after an upgrade?

The chart sets it. Set `agents.<role>.model` in your settings file, or make an
Agent of your own under another name.

### Can the agents use MCP servers?

Claude Code reads the repository's `.mcp.json`. That file is protected, so a
person puts it there and no agent can change it. An Agent with the approach
`lean` doesn't use it.

### Can I delete a repository that the factory made?

You can, but the Unit doesn't make it again: a Unit is made once. Delete the
Unit too, and describe it again if you want a new one.

### Does uninstalling delete my repositories?

No. `helm uninstall` keeps Gitea's volume and your projects
([What goes and what stays](../install/uninstall.md#what-goes-and-what-stays)).

## Not answered?

[Get help or report a problem](support.md).
