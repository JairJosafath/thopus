# Uninstall

`helm uninstall` alone removes the operator and the UI, and keeps your repositories,
your projects, their Secrets and the agents' running sandboxes. This page says what
stays, and how to remove the rest.

> **Status:** written from the chart and the operator's code and tests; nobody has run
> an uninstall from start to end on a real cluster as a test.
> [What the levels mean](../reference/status.md)

There are two ways. Pick one before you start, because the order matters:

- [Remove the factory and keep your data](#remove-the-factory-and-keep-your-data),
  to stop it for now or to install it again later.
- [Remove everything](#remove-everything), with your repositories and projects.

> [!IMPORTANT]
> To remove everything, delete the projects **first**, while the operator still
> runs. Only the operator can finish some deletions. Without it, a project's
> namespace stays in `Terminating`
> ([how to free it](#a-namespace-stays-in-terminating)).

## What you need

- `kubectl` and `helm`, pointing at the cluster, with the rights that the install
  needed.
- To back up first: a clone of the repository, `jq`, and bash 4 or later.

## What goes and what stays

`helm uninstall` alone does this:

| Part | What |
| --- | --- |
| **Goes** | The operator, the UI, the model proxy, Gitea's pod and the shared CI runners, with their Services, Ingresses, settings, roles and admission policies. Nobody can reach Gitea until you install again. |
| **Stays: your data** | Gitea's volume (`gitea/gitea-data`), with every repository, issue and package. The projects' namespaces, with all their Problems, Units, Crews and Tasks. |
| **Stays: definitions** | The CRDs of `factory.thopus.io`. Your objects exist only as long as these do. |
| **Stays: Secrets** | `claude-credentials` and the others you made, Gitea's admin password, and the projects' Git tokens. |
| **Stays: running pods** | Agents' sandboxes and the projects' CI runners. Nothing looks after them any more. |
| **Stays: namespaces** | `thopus-system` and `gitea`. |
| **Stays: installed apart** | Agent Sandbox. |
| **Stays: what the factory shipped** | Your apps, wherever they were deployed, and their Argo CD Applications. |

With the chart's own chat homeserver, its volume stays too
(`data-thopus-matrix-0` in `thopus-system`). With `goCache.storageClass` set,
the shared runner's cache goes.

## Remove the factory and keep your data

1. [Back up](../operate/backup.md#back-up). The data stays, and a copy
   elsewhere costs little.

2. Pause the work, and wait until no Task runs
   ([Pause the work first](upgrade.md#pause-the-work-first)). An agent that is
   still working would go on without anyone to read its result.

3. Save your settings and the version you have, to install the same again:

   ```bash
   helm -n thopus-system get values thopus -o yaml > values.yaml
   helm -n thopus-system list --filter '^thopus$'
   ```

   The version stands under `CHART`, as in `thopus-0.33.2`.

4. Uninstall:

   ```bash
   helm -n thopus-system uninstall thopus --wait --timeout 10m
   ```

**See that it worked.** Helm lists what it kept. The operator is gone and your
data is there:

```bash
kubectl -n thopus-system get deployments
kubectl -n gitea get pvc gitea-data
kubectl get problems,units -A
```

**To undo it,** install again under the same release name, in the same
namespace, with the same settings. Helm takes the kept objects back, and Gitea
starts on its old volume. Under another name, Helm refuses, because the kept
objects belong to `thopus`. Set `VERSION` to the release from step 3, and
upgrade afterwards:

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

Then resume what you paused.

## Remove everything

> [!CAUTION]
> This deletes every repository in the chart's Gitea, with its issues, pull
> requests and packages, and every project. Only a backup brings them back.
> Check that `kubectl config current-context` names the cluster you mean.

### 1. Back up

[Back up](../operate/backup.md#back-up), or clone the repositories you want to
keep.

### 2. Delete the projects, while the operator runs

List them:

```bash
kubectl get projects.factory.thopus.io -A
```

If Argo CD deployed apps for a project, list its Applications. The operator
doesn't delete them:

```bash
kubectl get applications.argoproj.io -A -l factory.thopus.io/unit
```

To keep an app running, leave its Application alone. Deleting one makes Argo CD
**delete the app it deployed** too.

For each project, delete its work first and then its namespace, here `webshop`.
**Everything in that namespace goes,** also what you put there yourself:

```bash
kubectl -n webshop delete --all \
  problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io
kubectl delete namespace webshop
```

The first command lets the operator clean up outside the cluster: the accounts
it made for the project's planners on the Git host, and the access it gave to
outside agents. It also hands back rented test machines. That can take up to 15
minutes, and up to a day for a rented Mac, which can't be returned sooner.

Go on when no project is left:

```bash
kubectl get projects.factory.thopus.io -A
```

### 3. Uninstall the release

```bash
helm -n thopus-system uninstall thopus --wait --timeout 10m
```

### 4. Delete Gitea's data

**This is where the repositories go:**

```bash
kubectl delete namespace gitea
```

With a database server of your own (`gitea.database`), drop its database too.

### 5. Delete the Secrets and the definitions

**Deleting the CRDs deletes every object of `factory.thopus.io`** in the whole
cluster:

```bash
kubectl delete namespace thopus-system
kubectl get crd -o name | grep '\.factory\.thopus\.io$' | xargs kubectl delete
```

### 6. Remove Agent Sandbox, if nothing else uses it

It may serve other software on the cluster. Look first:

```bash
kubectl get sandboxes.agents.x-k8s.io -A
```

**Deleting it deletes every Sandbox in the cluster,** whoever made it. If the list is
empty, delete it at the version that the
[install](../getting-started.md#1-install-the-factory) used:

```bash
kubectl delete -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
```

### 7. Clean up outside the cluster

Only what you used:

- the Claude token or API key: revoke it with Anthropic;
- the clients for the UI and Gitea at your sign-in provider;
- the DNS records of the UI and Gitea;
- on GitHub, GitLab or a Gitea of your own: the repositories, the webhooks to
  the operator, the operator's token, and the agents' GitHub App or project
  access tokens;
- the Slack app and its channels, the Linear key and the Jira token;
- volumes whose StorageClass keeps them after a delete:
  `kubectl get pv | grep Released`;
- rented test machines that are still in your cloud account.

And in the cluster, what you added by hand from these pages:

- the right for Prometheus: `kubectl delete clusterrolebinding prometheus-reads-thopus`;
- the policy `thopus-signed-images`, a `clusterpolicy` with Kyverno or a
  `clusterimagepolicy` with the policy-controller.

### See that it worked

Each of these finds nothing:

```bash
kubectl get crd | grep factory.thopus.io
kubectl get namespaces | grep -E '^(thopus-system|gitea|webshop) '
kubectl get clusterroles,clusterrolebindings,validatingadmissionpolicies -o name | grep thopus
```

## When it doesn't work

### A namespace stays in Terminating

The operator went before the project did. Some objects wait for it to finish
their deletion: the CI runners' pods, Problems, Units that an outside agent had
access to, and rented test environments.

If the operator is still there but stopped, start it, and the namespace goes by
itself. If you have uninstalled it, take the marks that wait for it off by hand.

**Do this only for a namespace that you are deleting.** It skips the cleanup
outside the cluster: look for rented test machines in your cloud account, and
for accounts whose names you don't know on the Git host.

```bash
NS=webshop
for object in $(kubectl -n "$NS" get pods,problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io -o name); do
  kubectl -n "$NS" patch "$object" --type merge -p '{"metadata":{"finalizers":null}}'
done
```

If `kubectl` says that the server doesn't have one of these kinds, leave it out
and run it again.

A CRD that stays in `Terminating` waits for the same objects. Run this for each
namespace that still has some:

```bash
kubectl get problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io -A
```

If something else stays that this page doesn't name, please
[report it](../help/support.md).

## Next steps

- [Install with Helm](../getting-started.md) to start again on an empty cluster.
- [Back up and restore](../operate/backup.md#restore-onto-a-new-cluster) to bring a
  backup back.
