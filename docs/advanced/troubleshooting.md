# Troubleshooting with kubectl

For people who know Kubernetes, at your own risk. Start with *Health* in the UI and [Troubleshooting](../help/troubleshooting.md). Here are
the commands behind them, and what goes wrong in the cluster itself.

## Look here first

```bash
kubectl -n webshop get thopus
kubectl -n webshop describe problem webshop
kubectl -n webshop describe task NAME
kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=100
```

After the quickstart, first:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
kubectl get events -A --field-selector type=Warning --sort-by=.lastTimestamp
```

## The conditions that aren't True

```bash
kubectl -n webshop get unit orders-api -o json | jq -r \
  '.status.conditions[] | select(.status != "True") |
    "\(.type)  \(.reason)  \(.message)"'
```

[Conditions and reasons](../reference/conditions.md) has each reason.

## An app that waits

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

If the namespace needs a label:

```bash
kubectl label namespace webshop factory.thopus.io/shared-secrets=true
```

## A part that failed

Repair the cause, then retry:

```bash
kubectl -n webshop annotate unit orders-api factory.thopus.io/retry=$(date +%s) --overwrite
```

## Work that doesn't move

| You see | Why, and what to do |
| --- | --- |
| `Running`, pod `Pending` | No node has room, or no checkpoint volume: `kubectl -n webshop describe pod NAME` |
| `WaitingForSlot` | Add a node, or raise `agentSandboxes.perNode`; look at `agentSandboxes.max` too |
| Hours in one phase | `kubectl -n webshop logs POD`, or delete the Task and label its issue `status/ready` again |
| Model unreachable with unusual DNS | Set `clusterDNS` to yours |

## `kubectl apply` says "is invalid"

The end of the answer is the rule the object breaks.

| The answer says | What to do |
| --- | --- |
| `publishReleases needs tagReleases` | Set `tagReleases: true` |
| `prompts are append-only` | A merge patch replaces the list: [add your prompt at its end](../guides/steer.md#ask-for-a-change) |
| `requests need authors or teams unless mode is Off` | Set `authors` or `teams` in `releases[].requests` |
| `image must be pinned: a tag other than latest, or a digest` | Name a version of the TestEnvironment's image |
| `a Project must be named after its namespace` | Give the Project its namespace's name |
| `some validation rules were not checked` | Repair the line above, apply again |
| `Warning: ... missing the kubectl.kubernetes.io/last-applied-configuration annotation` | Harmless |

## The install

| You see | Why, and what to do |
| --- | --- |
| `namespaces "agent-sandbox-system" not found` | [Install Agent Sandbox first](../getting-started.md#1-install-the-factory) |
| `helm install` or `upgrade` times out | Image pull, or the seed failed: `kubectl -n gitea get pods`, `kubectl -n gitea logs -l app.kubernetes.io/name=seed`. Fix, `helm upgrade` |
| `ImagePullBackOff` | `kubectl describe pod`: no way to `ghcr.io`, a wrong `--version`, or a [pull secret](../getting-started/dedicated.md#use-your-own-registry). Delete the pod |
| `exec format error` | A release before 0.34.1 on an `arm64` node: its images are for `amd64` only |
| Operator restarts, naming kind `Sandbox` | Agent Sandbox is missing |
| Agent Sandbox restarts: `leader election lost` | Re-run the `kubectl patch` of [step 1](../getting-started.md#1-install-the-factory); each `apply` undoes it |
| Volume `Pending` | Set `gitea.persistence.storageClassName` and `checkpointStorageClass` |
| `image` runner refused, `PodSecurity` | Set `runners.image.enabled=false` ([strict cluster](../install/requirements.md#a-small-or-a-strict-cluster)) |
| `install.sh` names a missing Secret | Make it, run again ([production](../getting-started/dedicated.md#the-install)) |

## Upgrading and uninstalling

| You see | Why, and what to do |
| --- | --- |
| `install.sh` refuses the version | An API break, or older than installed ([upgrade](../install/upgrade.md)) |
| An Agent's model or image went back | The chart sets it: [change your settings](../install/upgrade.md#what-happens-to-work-that-is-going-on) |
| Namespace stuck `Terminating` | The operator went first: [free it](../install/uninstall.md#a-namespace-stays-in-terminating) |
| `helm install` won't import an existing resource | Use the earlier release name and namespace |

## The UI and sign-in

| You see | Why, and what to do |
| --- | --- |
| `Misdirected Request: this server does not answer for that host` | Add the name to `ui.ingress.host` or `ui.allowedHosts` |
| A devcontainer doesn't show as a Session | It couldn't download `thopus-session`: a port-forward's `localhost` is out of its reach. Set [`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl) |
| Signed in, an action is refused | Your account has no right to it. Check that your group is in `actionGroups`, and that your [provider sends the groups](../operate/access.md#providers) |
| Gitea doesn't start after sign-in setup | `kubectl -n gitea logs deployment/gitea -c setup`. The [provider must answer](../operate/access.md#sign-in-to-gitea-with-the-same-account) |

## CI and the built-in Gitea

| You see | Why, and what to do |
| --- | --- |
| A job waits for a runner | `kubectl -n webshop get pods -l factory.thopus.io/ci-runner`. None: see the operator's log. `Pending`: no room |
| CI can't fetch after giving Gitea an address | It isn't public ([what you need](../operate/gitea.md#what-you-need)) |
| An app's pod can't pull its image from Gitea | The DeployTarget lacks [`imageRegistry`](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry), or the node doesn't trust the address |
| GitProvider `Events` stays `Registered` after a push | Messages don't arrive; polling still works. `kubectl -n gitea get configmap gitea-env -o jsonpath='{.data.GITEA__webhook__ALLOWED_HOST_LIST}'` must print the host of the operator's `--git-events-url`. Own Gitea: [`gitEvents.url` and `gitEvents.from`](../../dist/chart/README.md#git-events) |
| Gitea's pod `Pending`, all stopped | [Its node or volume is gone](../getting-started/operations.md#when-a-node-goes-away) |
| Gitea's pod `ContainerCreating`, `Multi-Attach error` | The volume still hangs on the old node. Wait some minutes; if the node is gone for good, `kubectl delete node NODE` |

## Collect the facts

For [a report](../help/support.md#report-it). These change nothing. Replace `webshop` with your project:

```bash
helm -n thopus-system list
kubectl version
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get problems,units,crews,tasks
kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=200
kubectl -n webshop describe task NAME
```

Never paste the output of `kubectl get secret -o yaml` anywhere.
