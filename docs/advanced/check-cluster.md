# Check a cluster

For people who know Kubernetes, at your own risk. Before you install thopus, check that your cluster
has what it needs, and that its network plugin really enforces policies. The list of what it
needs is in [Requirements](../install/requirements.md).

## What you need

`kubectl`, pointing at the cluster, and the right to make a namespace.

## See what it is

| Run | You want to see |
| --- | --- |
| `kubectl version` | server v1.30 or later |
| `kubectl get nodes -L kubernetes.io/arch` | `amd64` or `arm64` |
| `kubectl get storageclass` | one marked `(default)` |
| `kubectl auth can-i '*' '*' --all-namespaces` | `yes` |

## Test the network plugin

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

## Test the fence

On an install that runs. This tries the cluster's API and a public site from a pod with the sandbox's label:

```bash
kubectl -n webshop run fence-check --rm -i --quiet --restart=Never \
  --image=busybox:1.36 --labels=factory.thopus.io/agent-sandbox=true -- sh -c '
    sleep 5
    for host in "$KUBERNETES_SERVICE_HOST" example.com; do
      nc -z -w 5 "$host" 443 && echo "$host reached" || echo "$host refused"
    done'
```

| Cluster's API | `example.com` | It means |
| --- | --- | --- |
| `refused` | `reached` | The rules are enforced |
| `reached` | `reached` | Run no agents yet: nothing enforces the rules, or the API is outside the closed ranges |
| `refused` | `refused` | No way out, or the name service doesn't answer |

## Close another range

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

## A small or a strict cluster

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

## Next steps

- [Install with Helm](../getting-started.md), or [with one command](../getting-started/dedicated.md).
