# Requirements

thopus needs a Kubernetes cluster of its own, with a network plugin that enforces
NetworkPolicies. One install is one trust domain: whoever can create an app can run code on it.

![One cluster is one trust domain. You and your team create apps, so everyone who does can run code there. Inside the cluster, thopus, the model key, the agents and CI share the nodes. Production belongs in another cluster.](../drawings/one-trust.svg)

## The cluster

| You need | Why |
| --- | --- |
| Kubernetes 1.30 or later | the chart's admission policies |
| `amd64` or `arm64` nodes, about 4 CPUs and 8 GiB free | the release requests 2.1 CPU and 3.4 GiB, a project's CI pods 1.1 CPU more, an agent that writes code 1 CPU and 2 GiB |
| A NetworkPolicy plugin, such as Calico or Cilium | the fences around agents and CI jobs |
| Cluster DNS in `kube-system`, labelled `k8s-app=kube-dns` | the fences let only that DNS through; else set `clusterDNS` |
| A default StorageClass | Gitea's volume and 1 GiB per agent's checkpoint; else set `gitea.persistence.storageClassName` and `checkpointStorageClass` (`none` for no checkpoints) |
| The right to create CRDs, ClusterRoles and admission policies | the chart installs all three |

On your machine: `kubectl`, `helm` 3.8 or later, `git`, `jq` and `curl`.

## Versions

| Part | Version |
| --- | --- |
| [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) | v1.0.4, with the patch in [Install with Helm](../getting-started.md#1-install-the-factory) |
| Kubernetes | 1.30 or later; tests run against 1.37 |
| Kind, on your machine | v0.24 or later: older ones ignore NetworkPolicies |
| thopus releases | only the newest gets fixes ([SECURITY.md](../../SECURITY.md)) |
| API `factory.thopus.io` | `v1beta1`; an upgrade keeps your objects valid, except across an [API break](upgrade.md#cross-an-api-break) ([rules](../design.md#compatibility)) |

What each connection was tested against is in [Feature status](../reference/status.md).

## Check your cluster

| Run | You want to see |
| --- | --- |
| `kubectl version` | server v1.30 or later |
| `kubectl get nodes -L kubernetes.io/arch` | `amd64` or `arm64` |
| `kubectl get storageclass` | one marked `(default)` |
| `kubectl auth can-i '*' '*' --all-namespaces` | `yes` |

## Common questions

| Question | Answer |
| --- | --- |
| ARM nodes? | Yes, from 0.34.1, though no whole run on them is on record. Only the [Android emulator](../guides/test-environments.md) needs `amd64`: Google makes none for ARM Linux. |
| Highly available? | No. Gitea is one pod; on network storage it starts on another node ([node loss](../getting-started/operations.md#when-a-node-goes-away)). |
| Without internet? | Not as it is. Agents need a model and builds fetch packages. [Your registry](../getting-started/dedicated.md#use-your-own-registry) and [your model](../guides/models.md#a-model-you-host) help; thopus was never tested without internet. |

### Check the network plugin

Once installed, thopus [checks it by itself](../concepts/fence.md#how-thopus-checks-it). To know
before, ask a web server for a page, then again under a policy that forbids it:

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

| It prints | Meaning |
| --- | --- |
| `reached`, then `refused` | good |
| `reached` twice | policies are ignored: don't run agents here |
| `refused` twice | this proves nothing: the web server didn't answer without a policy either. Run it again |

On Amazon EKS the VPC CNI ignores policies until you set `enableNetworkPolicy` to `"true"` on its
add-on ([AWS's steps](https://docs.aws.amazon.com/eks/latest/userguide/cni-network-policy-configure.html)).
Leave its enforcing mode at `standard`: `strict` also blocks each pod that no policy selects, thopus's
own among them. This is from AWS's documentation; [no install on EKS is on
record](../reference/status.md#installing-and-operating).

#### Close another range

Agents, CI jobs and test environments never reach `10.0.0.0/8`, `172.16.0.0/12`,
`192.168.0.0/16` and `169.254.0.0/16`. `closedRanges` in the chart's values adds more:

```yaml {filename="values.yaml"}
closedRanges:
  - 100.64.0.0/10 # the default; your list replaces it, so keep it
  - 198.18.0.0/15
```

The cluster's DNS, the model proxy and a Git host in the cluster stay reachable: they have
rules of their own.

> [!IMPORTANT]
> `100.64.0.0/10` is closed since this value exists. If your Git host or a registry is
> **outside** the cluster at such an address, as with Tailscale, agents can't reach it any
> more. Set `closedRanges: []` to open that range again.

The chart takes only blocks without public sites. To close a public range of your own, deny
TCP port 443 **to that range** with a rule of your network plugin, for the pods with each
label below. One more NetworkPolicy doesn't help: those only allow more.

| Plugin | The rule |
| --- | --- |
| [Cilium](https://docs.cilium.io/en/stable/security/policy/deny/) | `egressDeny` |
| [Calico](https://docs.tigera.io/calico/latest/reference/resources/globalnetworkpolicy) | The action `Deny`, **with an `order` below 1000**. Otherwise thopus's own rule comes first, and yours does nothing |

```text
factory.thopus.io/agent-sandbox=true
factory.thopus.io/ci-runner=true
app.kubernetes.io/component=test-environment
```

### A small or a strict cluster

| Case | What to do |
| --- | --- |
| 4 CPUs or fewer | lower the runners' requests: save the file below and add `-f values.yaml` to the `helm install` command; on 2 CPUs turn a runner off too |
| Pod Security `baseline` or stricter on `gitea` | set `runners.image.enabled=false`; it only builds images for the templates' checks |
| A release builds a container image | [register an image runner](../operate/gitea.md#build-container-images) |

```yaml {filename="values.yaml"}
runners:
  go:
    resources:
      requests: {cpu: 100m, memory: 128Mi}
  go-release:
    resources:
      requests: {cpu: 100m, memory: 128Mi}
  image:
    resources:
      requests: {cpu: 100m, memory: 128Mi}
```

## What the cluster reaches

All over HTTPS.

| Address | For |
| --- | --- |
| `ghcr.io`, `registry.k8s.io`, `docker.io` | images of thopus, Agent Sandbox and Gitea |
| `api.anthropic.com` | Claude, from the model proxy |
| `proxy.golang.org` | the operator checks released Go modules; `goProxy: "off"` stops it |
| the public internet, port 443 | agents and CI jobs fetch packages |

## What the factory trusts

Run it for people you would hand your model credential to. What projects still share:

| Shared | Detail |
| --- | --- |
| The node's kernel | sandboxes and CI pods of different projects can share it. `agentSandboxes.placement` keeps agents on nodes of their own, away from Gitea, but not one project from another |
| The operator's rights | it can read, make and delete Secrets and pods in every namespace, so can whoever runs commands in its pod |
| The UI's rights, with sign-in on | its pod may [act as any user](../operate/access.md#what-the-ui-may-do) |

More in [The fence](../concepts/fence.md) and [Risks](../concepts/fence.md#risks-and-what-is-left-to-you).

## Next steps

- [Install with Helm](../getting-started.md), or [a production install](../getting-started/dedicated.md)
  for a team.
