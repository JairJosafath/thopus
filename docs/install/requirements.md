# Requirements and trust

thopus needs a Kubernetes cluster of its own: version 1.30 or later, `amd64`
nodes, about 4 CPUs and 8 GiB of memory free, and a network plugin that enforces
NetworkPolicies. thopus can't tell when the last one is missing, and then
nothing limits what an agent reaches. [Check the network
plugin](#check-the-network-plugin) tests it in about a minute.

## The cluster

| You need | Why |
| --- | --- |
| Kubernetes 1.30 or later | The chart's admission policies need it. |
| Nodes with an `amd64` processor | The published images are `linux/amd64` only. |
| About 4 CPUs and 8 GiB of memory free | The release requests about 2.1 CPU and 3.4 GiB, the CI pods of each project 1.1 CPU more, and an agent that writes code 1 CPU and 2 GiB. |
| A network plugin that enforces NetworkPolicies, such as Calico or Cilium | The fences around agents and CI jobs are NetworkPolicies. |
| Cluster DNS in `kube-system`, labelled `k8s-app=kube-dns` | The fences let only that DNS through. If yours runs elsewhere, set `clusterDNS`. |
| A default StorageClass | For Gitea's volume, and 1 GiB for each agent's checkpoint, from which an interrupted run goes on. To use another class, set `gitea.persistence.storageClassName` and `checkpointStorageClass` (`none` makes no checkpoint volumes). |
| [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) | Each agent runs in one of its Sandboxes. [Install with Helm](../getting-started.md#1-install-the-factory) installs it first. |
| The right to create CRDs, ClusterRoles and admission policies | The chart installs all three. `cluster-admin` has it. |

> [!IMPORTANT]
> Gitea keeps every repository, package, image and CI log on one volume of
> **1 GiB**, and many StorageClasses can't make a volume larger later. For
> anything but a trial, set `gitea.persistence.size` before you install. The
> production profile uses 50 GiB. [Decide before you
> install](../getting-started/dedicated.md#decide-before-you-install) lists the other
> choices that are hard to change.

A [Kind](https://kind.sigs.k8s.io) cluster on your own machine is enough to try
thopus, with Kind v0.24 or later: the network plugin of an older one [ignores
NetworkPolicies](https://github.com/kubernetes-sigs/kind/releases/tag/v0.24.0). The
[quickstart](../getting-started/quickstart.md) brings v0.30.0.
[Compatibility](../reference/compatibility.md) has every version in one table.

### Check your cluster

| Run | You want to see |
| --- | --- |
| `kubectl version` | a server version of v1.30 or later |
| `kubectl get nodes -L kubernetes.io/arch` | `amd64` in the last column |
| `kubectl get storageclass` | one with `(default)` behind its name |
| `kubectl -n kube-system get pods -l k8s-app=kube-dns` | at least one pod, `Running` |
| `kubectl auth can-i '*' '*' --all-namespaces` | `yes` |
| `kubectl describe nodes \| grep -A 8 '^Allocated'` | room for 4 CPUs and 8 GiB more |

### Check the network plugin

This starts a web server and asks it for a page twice, the second time under a
policy that forbids it:

```bash
kubectl create namespace fence-check
kubectl -n fence-check create deployment web --image=nginx --port=80
kubectl -n fence-check expose deployment web
kubectl -n fence-check wait deployment/web --for=condition=Available --timeout=3m
WEB=$(kubectl -n fence-check get service web -o jsonpath='{.spec.clusterIP}')
ask() {
  kubectl -n fence-check run ask --rm -i --quiet --restart=Never --image=busybox:1.36 -- \
    sh -c "sleep 5; wget -q -T 5 -O /dev/null http://$WEB && echo reached || echo refused"
}
ask
kubectl -n fence-check apply -f - <<'POLICY'
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: nothing-out
spec:
  podSelector: {}
  policyTypes: [Egress]
POLICY
ask
kubectl delete namespace fence-check
```

It must print `reached`, and then `refused`. If it prints `reached` twice, your
plugin ignores policies: don't run agents on this cluster. `refused` twice means
that the first request didn't get through either, so the test says nothing.

### A small or a strict cluster

- **4 CPUs or fewer.** Let the CI runners ask for less, or a CI job can wait for
  room forever. Set `resources.requests` of `runners.go`, `runners.go-release`
  and `runners.image` to `cpu: 100m` and `memory: 128Mi`, as the quickstart does.
  On two CPUs, turn a runner off too.
- **Pod Security `baseline` or stricter on namespace `gitea`.** It refuses the
  `image` runner's pod, which builds images with seccomp and AppArmor off. Set
  `runners.image.enabled=false`. That runner serves the checks of the templates
  only, so your projects lose nothing.
- **Release jobs that build container images.** A project has CI runners for its
  checks and its releases, and none for `runs-on: image`. Such a job waits until
  you [register a runner that builds images](../operate/gitea.md#build-container-images).

## Your machine

- `kubectl` and `helm` 3.8 or later, pointing at the cluster;
- `git`, for a clone with the sample files and the scripts;
- `jq` and `curl`;
- for the agents, a Claude subscription and the `claude` command, or an Anthropic
  API key. The [quickstart](../getting-started/quickstart.md) needs neither.

## What the cluster reaches

Let the nodes and the pods reach these over HTTPS:

| Address | Who | For |
| --- | --- | --- |
| `ghcr.io` | nodes | the chart's images; or [your own registry](verify.md#use-your-own-registry) |
| `registry.k8s.io` | nodes | Agent Sandbox |
| `docker.io` | nodes | Gitea's image |
| `api.anthropic.com` | the model proxy | Claude, unless your Agents use [another model](../guides/models.md) |
| `proxy.golang.org` | the operator | checking that a released Go module can be found; `goProxy: "off"` stops it |
| the public internet, port 443 | agents and CI jobs | packages a project depends on |

## What the factory trusts

**One install is one trust domain.** Whoever can create a Project or a Problem in
the cluster can have the factory run code, and that includes everyone who can
open the UI. So run it for people you would hand your model credential to.

**Give it a cluster of its own,** and not one that also runs your production
services or anybody else's workloads. "A production install" in these pages means
a factory that a team relies on, on a cluster set aside for it.

[The fence](../concepts/fence.md) says what keeps an agent, a CI job and the model
credential apart. What they still share:

- **The node.** Sandboxes and CI pods of different projects can land on the same
  node, and share its kernel. `agentSandboxes.placement` keeps agents on nodes of
  their own.
- **The operator's rights.** Its ClusterRole can read, make and delete Secrets and
  pods in every namespace. Whoever can run a command in the operator's pod has
  those rights.
- **The UI's rights, with sign-in on.** Its pod may then act as any user of the
  cluster ([Access and single sign-on](../operate/access.md#what-the-ui-may-do)).

## Next steps

- [Install with Helm](../getting-started.md) if the checks passed.
- [A production install](../getting-started/dedicated.md) if a team will rely on
  it: sign-in, TLS and network storage.
- [Risks of agents that merge code](../concepts/risks.md) before you decide who
  may use it.
