# Why Kubernetes

thopus runs on Kubernetes because many agents work at once, each in a pod of its own.
Kubernetes finds a node with room for every pod, and a run can outlive the node it
started on.

![What runs in your cluster. thopus starts a pod for each run, and the pods of agents, CI jobs and a test browser share three nodes. The agents reach the model through the model proxy, which holds the shared key and calls Claude outside the cluster. They reach the public web directly.](../drawings/one-cluster.svg)

By default, at most two agents run for each node of the cluster, and further runs wait
(`agentSandboxes.perNode` in the chart). More nodes mean more work at once. The
Quickstart instead allows four in all, on its one node.

## What runs where

| Namespace | What is in it | How long it runs |
| --- | --- | --- |
| `thopus-system` | thopus, the UI, the model proxy, and the chat bot if you turn it on | Always |
| `gitea` | The built-in Git host, unless you use another | Always |
| One for each project | Your apps, parts and crews as objects | Until you delete them |
| | A pod for each agent, CI job and test environment | As long as its work |

*Work in progress*, under *Agents & models*, shows which agents are at work.

## One set of rules

You need no Kubernetes to use thopus. It matters for one reason: an app, a part and a crew are objects in the cluster, so the
same rules hold, whoever writes them.

![Three ways to say what you want, and one door. You use the UI or chat, and the planner writes its plan. All of it goes through the Kubernetes API, which holds every write to the same rules. thopus acts on what passes.](../drawings/one-door.svg)

What you change in the UI or in chat is made [as you](../operate/access.md), with your rights and no more. If you do know
Kubernetes, you can keep the same objects in Git: [Advanced](../advanced/day-to-day.md).

## When a node goes away

An agent saves its progress on a volume. If its node goes away, the run continues from
there on another one.

![An agent's run outlives its node. The implementer works on node 2 and saves a checkpoint on a network volume. Node 2 goes away. The same run goes on from the checkpoint on node 3.](../drawings/run-moves.svg)

This needs storage that can move between nodes. Name such a class in the chart's values,
here one called `network-block`:

```yaml {filename="values.yaml"}
checkpointStorageClass: network-block
```

Kind and k3s keep a volume on one node by default. There, the run waits for that node or
starts again. If the node held the built-in Gitea, thopus stops, and your repositories
can be lost with it: [prepare for that](../getting-started/operations.md#when-a-node-goes-away).

A node drained while an agent works is [run with stand-ins](../reference/status.md) for
each minor release. That test keeps its storage on one node. Going on from another one,
or after a sudden failure, isn't tested.

## What leaves the cluster

| Goes to | What is in it | To avoid it |
| --- | --- | --- |
| The model's provider | The issue, the code an agent reads, the output of its commands | [Host the model](../guides/models.md#a-model-you-host) |
| Any public site | What an agent or a build fetches or sends | No setting |
| `proxy.golang.org` | Path and version of a Go module you released publicly | `goProxy: "off"` |
| Image registries | Requests for images | [Your own registry](../getting-started/dedicated.md#use-your-own-registry) |
| The Git host, chat, tracker and deploy targets you connect | The work, and messages about it | Connect none |

thopus sends no usage data to its makers.

## Next steps

- [What an agent can't do](fence.md): what its pod can reach.
- [Where can I run it?](../install/where.md) Your own machine will do.
- [Requirements](../install/requirements.md): whether your cluster fits.
