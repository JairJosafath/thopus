# Questions and answers

Short answers to what people ask before and after they install thopus, with the
page that has the rest.

## Before you install

### Do I need a Claude account to try it?

No. The [quickstart](../getting-started/quickstart.md) runs the whole loop with
a stand-in agent that follows a script. For real work, the agents need a Claude
token or an Anthropic API key, or [another model](../guides/models.md).

### What are a Problem, a Unit and a Crew?

A Problem is what you want solved, in your words. A Unit is one application that
solves part of it. A Crew is the group of agents that works on a Unit.
[The model](../concepts/model.md) and [Crews](../concepts/crews.md) explain them,
and the [glossary](../concepts/glossary.md) has every other word.

### What does it cost?

The software is free, under the Apache License 2.0. You pay for your cluster
and for the model your agents use.
[See what the install costs](../operate/cost.md) reports both.

### Can I run it on the cluster I already have?

Only if everybody who can use the factory may also run code on that cluster.
Anyone who can create a Problem can have it run code. So give it a cluster of
its own, away from your production services. "A production install" in these
pages means a factory that a team relies on, on such a cluster
([what you trust](../install/requirements.md#what-the-factory-trusts)).

### Can it run on ARM nodes?

Not with the published images, which are for `amd64` only.

### Can I use GitHub or GitLab instead of Gitea?

Yes. A project's Git host is a GitProvider of type `gitea`, `github` or `gitlab`.
[GitHub](../github.md) and [GitLab](../guides/gitlab.md) each have a guide. Both
pass their tests against a stand-in; nobody has recorded a run against the real
one yet.

### Can it work on a repository I already have?

Yes, it can [adopt it](../adopt.md) and leaves what is in it alone.

### Is it highly available?

No. The agents spread over your nodes, but the chart's Gitea is one pod. With
network storage it starts again on another node
([When a node goes away](../operate/node-loss.md)).

### Can it run without access to the internet?

Not as it is. Agents need their model, and builds fetch packages. You can take
the images [from your own registry](../install/verify.md#use-your-own-registry),
and use [a model you host](../guides/models.md#a-model-you-host). A cluster with
no way out at all hasn't been tested.

## Safety

### Can an agent read my model token?

Not the shared one. It stays in the model proxy, which adds it to the agents'
requests. A project with a [credential of its
own](../install/credentials.md#give-one-project-its-own-credential) is
different: that one is in the sandbox.

### Does it merge code by itself?

Yes, once CI and the reviewing agent pass, unless you say that a person has to
approve. You can start small and
[let it merge only what you are sure of](../getting-started/approvals.md).

### How do I stop everything at once?

Stop the operator. It starts nothing new while it is down. An agent that is
already working goes on until its run ends:

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

To start again, set `--replicas` back to `1`, or to the number you had. For one project,
[pause its Problem](../install/upgrade.md#pause-the-work-first) instead.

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

### Can I delete a repository that the factory made?

You can, but the Unit doesn't make it again: a Unit is made once. Delete the
Unit too, and describe it again if you want a new one.

### Does uninstalling delete my repositories?

No. `helm uninstall` keeps Gitea's volume and your projects
([What goes and what stays](../install/uninstall.md#what-goes-and-what-stays)).

## Not answered?

[Get help or report a problem](support.md).
