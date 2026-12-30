# Uninstall

`helm uninstall` removes the operator and the UI, and keeps your repositories, projects and
Secrets. To remove everything, delete the projects **first**, while the operator still runs.
Feature status: [Not tested](../reference/status.md).

## With one command

[`after v0.34.1`](../reference/status.md). In a clone of this repository, it says what goes, what can't
be made again and what stays. Then it asks, and does nothing without the word it names:

```bash
deploy/dedicated/uninstall.sh
```

This keeps your projects, repositories and Secrets. `install.sh` with the same file and version brings thopus back.

> [!CAUTION]
> `--delete-data` deletes the projects, repositories and Secrets too. [Back up](../operate/backup.md#back-up) first; a backup holds no Secrets.

```bash
deploy/dedicated/uninstall.sh --delete-data
```

It leaves [Agent Sandbox](#4-remove-agent-sandbox) and [what is outside the cluster](#5-clean-up-outside-the-cluster).
The rest of this page is the same by hand.

## What goes and what stays

| `helm uninstall` | What |
| --- | --- |
| Removes | operator, UI, model proxy, Gitea's pod, shared runners, their Services, roles and policies |
| Keeps your data | the volume `gitea/gitea-data`, the projects' namespaces with their objects |
| Keeps definitions and Secrets | the CRDs, `claude-credentials`, the UI's password in `thopus-ui-account`, Gitea's admin password, the projects' tokens |
| Keeps running | agents' sandboxes and projects' CI runners, which nothing looks after |
| Keeps elsewhere | `thopus-system`, `gitea`, Agent Sandbox, your deployed apps, the chat homeserver's volume |
| Removes, with `goCache.storageClass` set | the shared runner's Go cache volume |

## Remove the factory and keep your data

[Back up](../operate/backup.md#back-up), [pause the work](upgrade.md#pause-the-work-first) and
wait until no Task runs. Save your settings and version. This replaces `values.yaml`:

```bash
helm -n thopus-system get values thopus -o yaml > values.new && mv values.new values.yaml
helm -n thopus-system list --filter '^thopus$'
```

Write down the version under `CHART`, such as `0.33.2`. Go on only when `values.yaml` holds your
settings:

```bash
helm -n thopus-system uninstall thopus --wait --timeout 10m
```

To undo it, install the same version with the same settings, **under the same release name and
namespace**. First set `VERSION` to the one you wrote down, such as `VERSION=0.33.2`:

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${VERSION:?set it first}" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

Then resume what you paused.

## Remove everything

> [!CAUTION]
> This deletes every repository, issue and package in the chart's Gitea, and every project. Only a backup brings them back. Check `kubectl config current-context`.

### 1. Back up

[Back up](../operate/backup.md#back-up), or clone what you want to keep.

### 2. Delete the projects, while the operator runs

```bash
kubectl get projects.factory.thopus.io -A
kubectl get applications.argoproj.io -A -l factory.thopus.io/unit
```

The second lists apps that Argo CD deployed. thopus leaves them; deleting an Application deletes
its app.

Do this for **each** project, here `webshop`:

> [!CAUTION]
> Everything in the project's namespace goes, what you put there too.

```bash
kubectl -n webshop delete --all \
  problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io &&
  kubectl delete namespace webshop
```

The operator cleans up outside: planners' accounts, outside agents' access and rented machines.
That takes up to 15 minutes, a day for a rented Mac. Go on only when
`kubectl get projects.factory.thopus.io -A` lists nothing.

### 3. Uninstall, then delete the data

```bash
helm -n thopus-system uninstall thopus --wait --timeout 10m
```

> [!CAUTION]
> The repositories go with namespace `gitea`, and every thopus object in the cluster goes with the CRDs.

```bash
kubectl delete namespace gitea
```

```bash
kubectl delete namespace thopus-system
kubectl get crd -o name | grep '\.factory\.thopus\.io$' | xargs kubectl delete
```

With `gitea.database`, drop that database too.

### 4. Remove Agent Sandbox

> [!CAUTION]
> Deleting it deletes every Sandbox in the cluster, whoever made it.

```bash
kubectl get sandboxes.agents.x-k8s.io -A
```

Delete it **only if the list is empty**:

```bash
kubectl delete -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
```

### 5. Clean up outside the cluster

| Where | What |
| --- | --- |
| Anthropic, your sign-in provider, DNS | revoke the key, delete the clients and records |
| GitHub, GitLab or your own Gitea | repositories, webhooks, tokens, the agents' app |
| Slack, Linear, Jira, your cloud | apps, keys, rented machines, `Released` volumes |
| The cluster | `clusterrolebinding prometheus-reads-thopus`, policy `thopus-signed-images` |

### See that it worked

Each prints nothing:

```bash
kubectl get crd | grep factory.thopus.io
kubectl get namespaces | grep -E '^(thopus-system|gitea|webshop) '
kubectl get clusterroles,clusterrolebindings,validatingadmissionpolicies -o name | grep thopus
```

## When it doesn't work

### A namespace stays in Terminating

The operator went before the project. If it is only stopped, start it.

> [!WARNING]
> Removing the finalizers by hand skips the cleanup outside the cluster: check your cloud and Git host afterwards. Only for a namespace you are deleting.

```bash
NS=webshop
for kind in pods problems.factory.thopus.io units.factory.thopus.io testenvironments.factory.thopus.io; do
  for object in $(kubectl -n "$NS" get "$kind" -o name); do
    kubectl -n "$NS" patch "$object" --type merge -p '{"metadata":{"finalizers":null}}'
  done
done
```

An error that a kind doesn't exist is harmless. A CRD stuck in `Terminating` waits for its objects
in another namespace: `kubectl get units.factory.thopus.io -A` shows where, and the same for
`problems` and `testenvironments`. Run the loop for each.
