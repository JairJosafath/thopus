# Requirements

thopus needs a Kubernetes cluster of its own, with a network plugin that enforces
NetworkPolicies. One install is one trust domain: whoever can create an app can run code on it.

![One cluster is one trust domain. You and your team create apps, so everyone who does can run code there. Inside the cluster, thopus, the model key, the agents and CI share the nodes. Production belongs in another cluster.](../drawings/one-trust.svg)

On your own machine, the [quickstart](../getting-started/quickstart.md) makes such a cluster for you. This page is for
whoever brings one. Not sure? [Where can I run it?](where.md)

## The cluster

| You need | Why |
| --- | --- |
| Kubernetes 1.30 or later | the chart's admission policies |
| `amd64` or `arm64` nodes, about 4 CPUs and 8 GiB free | the release requests 2.1 CPU and 3.4 GiB, a project's CI pods 1.1 CPU more, an agent that writes code 1 CPU and 2 GiB |
| A NetworkPolicy plugin, such as Calico or Cilium | the fences around agents and CI jobs |
| Cluster DNS in `kube-system`, labelled `k8s-app=kube-dns` | the fences let only that DNS through; else set `clusterDNS` |
| A default StorageClass | Gitea's volume and 1 GiB per agent's checkpoint; else set `gitea.persistence.storageClassName` and `checkpointStorageClass` (`none` for no checkpoints) |
| The right to create CRDs, ClusterRoles and admission policies | the chart installs all three |

The commands that check each of these are in [Check a cluster](../advanced/check-cluster.md).

### Check the network plugin

thopus checks it by itself after the install, and says in *Decisions* when your plugin ignores the
rules ([how](../concepts/fence.md#how-thopus-checks-it)). To know before,
[test it by hand](../advanced/check-cluster.md#test-the-network-plugin).

### A small or a strict cluster

On 4 CPUs or fewer, or with Pod Security `baseline` or stricter, [turn something
down](../advanced/check-cluster.md#a-small-or-a-strict-cluster).

## Versions

| Part | Version |
| --- | --- |
| [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) | v1.0.4. The installers bring it |
| Kubernetes | 1.30 or later; tests run against 1.37 |
| Kind, on your machine | v0.24 or later: older ones ignore NetworkPolicies |
| thopus releases | only the newest gets fixes ([SECURITY.md](../../SECURITY.md)) |
| API `factory.thopus.io` | `v1beta1`; an upgrade keeps your objects valid, except across an [API break](upgrade.md#cross-an-api-break) ([rules](../design.md#compatibility)) |

What each connection was tested against is in [Feature status](../reference/status.md).

## Common questions

| Question | Answer |
| --- | --- |
| ARM nodes? | Yes, from 0.34.1, though no whole run on them is on record. Only the [Android emulator](../guides/test-environments.md) needs `amd64`: Google makes none for ARM Linux. |
| Highly available? | No. Gitea is one pod; on network storage it starts on another node ([node loss](../getting-started/operations.md#when-a-node-goes-away)). |
| Without internet? | Not as it is. Agents need a model and builds fetch packages. [Your registry](../advanced/production.md#use-your-own-registry) and [your model](../guides/models.md#a-model-you-host) help; thopus was never tested without internet. |

## What the cluster reaches

All over HTTPS.

| Address | For |
| --- | --- |
| `ghcr.io`, `registry.k8s.io`, `docker.io` | images of thopus, Agent Sandbox and Gitea |
| `api.anthropic.com` | Claude, from the model proxy |
| `proxy.golang.org` | the operator checks released Go modules; `goProxy: "off"` stops it |
| the public internet, port 443 | agents and CI jobs fetch packages |

### Close another range

Agents, CI jobs and test environments never reach `10.0.0.0/8`, `172.16.0.0/12`,
`192.168.0.0/16`, `169.254.0.0/16` and, by default, `100.64.0.0/10`. `closedRanges` in your settings
[adds more, or opens the last one](../advanced/check-cluster.md#close-another-range).

## What the factory trusts

Run it for people you would hand your model credential to. What projects still share:

| Shared | Detail |
| --- | --- |
| The node's kernel | sandboxes and CI pods of different projects can share it. `agentSandboxes.placement` keeps agents on nodes of their own, away from Gitea, but not one project from another |
| The operator's rights | it can read, make and delete Secrets and pods in every namespace, so can whoever runs commands in its pod |
| The UI's rights, with sign-in on | its pod may [act as any user](../operate/access.md#what-the-ui-may-do) |

More in [The fence](../concepts/fence.md) and [Risks](../concepts/fence.md#risks-and-what-is-left-to-you).

## Next steps

- [A production install](../getting-started/dedicated.md), for a team.
- [Install with Helm](../getting-started.md), if you know Kubernetes and want to choose each part.
