# Requirements and trust

What a cluster needs before you install thopus, what the install reaches and
may do once it runs, and who you trust by running it. Read it before you pick
a cluster.

## The cluster

[Compatibility](../reference/compatibility.md) has the versions in one table.

| You need | Why |
| --- | --- |
| Kubernetes 1.30 or later | The chart's admission policies need it. |
| Nodes with an `amd64` processor | The published images are `linux/amd64` only. |
| About 4 CPUs and 8 GiB of memory free | The release requests about 2.1 CPU and 3.4 GiB, the CI pods of each project 1.1 CPU more, and an agent that writes code 1 CPU. |
| A default StorageClass, or one you name | For Gitea's volume (`gitea.persistence.storageClassName`), and for each agent sandbox's 1 GiB checkpoint volume (`checkpointStorageClass`; `none` makes none). Gitea keeps every repository, package, image and CI log on one volume, of **1 GiB** by default. Set `gitea.persistence.size` before you install for anything but a trial; the production profile uses 50 GiB. Many StorageClasses can't make a volume larger later. |
| A network plugin that enforces NetworkPolicies | The fences around agents and CI jobs are NetworkPolicies. On a plugin that ignores them there is no fence. |
| Cluster DNS in `kube-system`, labelled `k8s-app=kube-dns` | The fences let only that DNS through. If yours runs elsewhere, set `clusterDNS`. |
| [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) | Each agent runs in one of its Sandboxes. [Install with Helm](../getting-started.md#1-install-the-factory) installs it first. |
| The right to create CRDs, ClusterRoles and admission policies | The chart installs all three. `cluster-admin` has it. |

A [Kind](https://kind.sigs.k8s.io) cluster on your own machine, Kind v0.23 or
later, is enough to try thopus.

If the cluster enforces Pod Security `baseline` or stricter on namespace
`gitea`, the `image` runner's pod is refused, because it builds images with
seccomp and AppArmor off. Set `runners.image.enabled=false`. That runner serves
the checks of the templates only, so your projects lose nothing.

A project has CI runners for its checks and its releases, but none that builds
container images. A release job with `runs-on: image` waits until you register a
runner with that label for the project's organization in Gitea.

With no more than 4 CPUs, let the CI runners ask for less, as the quickstart does,
or a CI job can wait for room forever. Set `resources.requests` of `runners.go`,
`runners.go-release` and `runners.image` to `cpu: 100m` and `memory: 128Mi`. On a
node with two CPUs, turn a runner off too.

## Your machine

- `kubectl` and `helm` 3.8 or later, pointing at the cluster;
- `git`, for a clone with the sample files and the scripts;
- `jq` and `curl`;
- a Claude subscription and the `claude` command, or an Anthropic API key, for
  the agents. The [quickstart](../getting-started/quickstart.md) needs
  neither.

## What the cluster reaches

Let the nodes and the pods reach these over HTTPS:

| Address | Who | For |
| --- | --- | --- |
| `ghcr.io` | nodes | the chart's images |
| `registry.k8s.io` | nodes | Agent Sandbox |
| `docker.io` | nodes | Gitea's image |
| `api.anthropic.com` | the model proxy | Claude, unless your Agents use [another model](../guides/models.md) |
| `proxy.golang.org` | the operator | checking that a released Go module can be found; `goProxy: "off"` stops it |
| the public internet, port 443 | agents and CI jobs | packages a project depends on |

To pull the images from a registry of your own, see [Verify the release and
use your own registry](verify.md#use-your-own-registry).

## What the factory trusts

**One install is one trust domain.** Run it for people you would hand your
model credential to.

Anyone who can create a Project or a Problem in the cluster can have the
factory run code, and that includes everyone who can open the UI. The code
runs in an agent's sandbox, and in a CI job on a runner pod of the project's
own.

**Give it a cluster of its own.** Don't install it on a cluster that also runs
your production services, or anybody else's workloads. "A production install"
in these pages means something else: a factory that a team relies on, on a
cluster set aside for it.

What keeps the parts away from each other, in short ([The
fence](../concepts/fence.md) has all of it):

- **The model credential stays out of the sandboxes.** The model proxy, in the
  release's namespace, holds the shared credential and adds it to the agents'
  requests. The agent's code never sees it.
- **An agent's sandbox** reaches DNS, the Git host, the model proxy, the test
  environments of its project and public HTTPS. Nothing can connect to it.
- **A CI job** runs in a pod of the project's own that runs that one job and is
  then replaced. It reaches DNS, the Git host and public HTTPS. The token that
  registers the runner is out of the job's reach.

What is still shared:

- **The node.** Sandboxes and CI pods of different projects can land on the
  same node, and share its kernel. To keep agents on
  nodes of their own, set `agentSandboxes.placement`.
- **The operator's rights.** Its ClusterRole can read, make and delete Secrets
  and pods in every namespace. Whoever can run a command in the operator's
  pod has those rights.
- **The UI's rights, with sign-in on.** Its pod may then act as any user of the
  cluster ([Access and single sign-on](../operate/access.md#what-the-ui-may-do)).

## Next

- [Install with Helm](../getting-started.md), or
  [a production install](../getting-started/dedicated.md) with sign-in, TLS
  and network storage.
- [Verify the release](verify.md) before you install it.
