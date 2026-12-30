# thopus Helm chart

This chart installs thopus on a cluster of your own:

- the operator, with its CRDs, its roles and its admission policy
- the web UI
- the model proxy, the only place that reads the agents' token
- a Gitea with the templates, and CI runners for `base`, `go` and `image`
- for each project you name: a namespace, its catalog and its Agents

It doesn't install [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox), which
runs the agents. You do that first.

[Install with Helm](../../docs/getting-started.md) is the full guide, up to a first merged
change. For a team, read [a production install](../../docs/getting-started/dedicated.md).

> [!WARNING]
> Anyone who can create an app, UI users included, can have the factory run code. Give thopus a
> cluster of its own, never one with production services
> ([what the factory trusts](../../docs/install/requirements.md#what-the-factory-trusts)).

You run thopus at your own responsibility: [what that means, and what you can do](https://github.com/JairJosafath/thopus/blob/main/docs/install/responsibility.md).

## What you need

- Kubernetes 1.30 or later on `amd64` or `arm64` nodes, with about 4 CPUs and 8 GiB of memory free
- a network plugin that enforces NetworkPolicies ([test it](../../docs/install/requirements.md#check-the-network-plugin))
- `kubectl`, and `helm` 3.8 or later

## Install

1. Agent Sandbox. The patch keeps its one replica from stopping on a busy cluster:

   ```bash
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
   kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
     -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
   ```

2. The chart, with a [release](https://github.com/JairJosafath/thopus/releases) for `VERSION`.
   Choose the size and the class of Gitea's volume now: they are hard to change later.

   ```bash
   helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version VERSION \
     -n thopus-system --create-namespace --wait --timeout 10m \
     --set 'gitea.projects={webshop}' --set gitea.persistence.size=20Gi
   ```

3. The agents' token. Make one with `claude setup-token`, and paste it at the prompt. Only the
   model proxy reads it, in `thopus-system`; no copy is made in `webshop`.

   ```bash
   printf 'Claude token: '; read -rs T; echo
   printf '%s' "$T" | kubectl -n thopus-system create secret generic claude-credentials \
     --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin --dry-run=client -o yaml |
     kubectl apply --server-side --force-conflicts -f -; unset T
   ```

4. The UI, on <http://localhost:8080>:

   ```bash
   kubectl -n thopus-system port-forward svc/thopus-ui 8080
   ```

   To change anything there you sign in. `helm install` printed the command that shows the link for
   the first time, when you choose a password.

To sign in to Gitea on <http://localhost:3000>, take the password of `c4admin`:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n gitea port-forward service/gitea 3000:3000
```

## Values

These are the ones most installs set. [values.yaml](values.yaml) explains every value, and the
[docs site](https://jairjosafath.github.io/thopus/) has them as a page, *Helm chart values*.

| Value | What it sets |
| --- | --- |
| `gitea.projects` | the projects: each gets a namespace, a Gitea organization, a catalog and Agents |
| `catalog.projects`, `catalog.templates.url` | the catalog for a project on [GitHub, GitLab or a Gitea of your own](../../docs/guides/github.md#the-catalog), and where its templates are |
| `gitea.persistence` | the size and StorageClass of the volume with every repository, image and CI log |
| `gitea.externalURL`, `gitea.ingress` | [Gitea's address](../../docs/operate/gitea.md) outside the cluster |
| `ui.ingress`, `ui.auth.oidc`, `ui.actions.enabled` | the UI's address, [sign-in](../../docs/operate/access.md) and more actions |
| `ui.auth.account.enabled` | the UI's own sign-in on `localhost`, on by default. It isn't there with `ui.auth.oidc` or a host name |
| `agentSandboxes` | [how many agents](../../docs/operate/cost.md#change-how-much-runs-at-once) work at once, and on which nodes |
| `agents.<role>.model` | [each Agent's model](../../docs/guides/models.md) |
| `checkpointStorageClass` | the class of the volumes that let a stopped run go on |
| `goCache.storageClass` | a Go build cache that outlives a run |
| `clusterDNS` | where your DNS runs, when it isn't `kube-dns` in `kube-system` |
| `fenceCheck` | whether thopus [checks the fence](../../docs/concepts/fence.md#how-thopus-checks-it), and whether agents wait for it |
| `closedRanges` | [more private ranges](../../docs/install/requirements.md#close-another-range) that agents and CI jobs can't reach |
| `runners.<label>` | a CI runner's size, and whether it runs |
| `manager.replicas`, `ui.replicas` | a second pod, for [when a node goes away](../../docs/getting-started/operations.md#when-a-node-goes-away) |
| `global.imagePullSecrets`, `manager.imagePullSecrets` | pull secrets for [a registry of your own](../../docs/getting-started/dedicated.md#use-your-own-registry) |
| `chat.enabled` | [Slack or Matrix](../../docs/guides/matrix.md) |
| `prometheus.dashboard`, `prometheus.rules` | [a dashboard and alerts](../../docs/operate/monitoring.md) on the factory itself |

### Git providers

`gitea.projects` uses the chart's Gitea. For [GitHub](../../docs/guides/github.md),
[GitLab](../../docs/guides/gitlab.md) or a Gitea of your own, set `gitea.enabled=false` and list
the host:

```yaml
gitProviders:
  - namespace: webshop          # must exist
    name: git
    provider: gitea             # or github, or gitlab
    url: https://git.example.com
    owner: webshop              # the organization or group that holds the repositories
    existingSecret: git-credentials
```

Make the namespace and the Secret before the install. The chart never holds the token:

```bash
printf 'Git token: '; read -rs T; echo
printf '%s' "$T" | kubectl -n webshop create secret generic git-credentials \
  --from-literal=username=thopus --from-file=token=/dev/stdin; unset T
```

`catalog.projects: [webshop]` gives that project the catalog, too. Its templates come from
`catalog.templates.url`, by default the public thopus repository, or
[a copy on your own host](../../docs/guides/github.md#keep-the-templates-on-your-own-host).

`packages` on an entry names an npm or PyPI registry of your own: see the comment above
`gitProviders` in [values.yaml](values.yaml). An upgrade changes a GitProvider in place, and
uninstalling leaves it.

### Git events

The Git host tells the operator about a push, an issue or a review, so it doesn't wait for the
next poll. With the chart's Gitea there is nothing to set. A host of your own needs:

- `gitEvents.url`: an address at which it reaches Service `thopus-git-events`
- `gitEvents.from`: the NetworkPolicy peers its deliveries come from
- in a Gitea's own `app.ini`, that address's host in `[webhook] ALLOWED_HOST_LIST`

```yaml
gitEvents:
  url: http://thopus-events.example.internal:8082
  from:
    - ipBlock: {cidr: 10.0.0.5/32}
```

Without them no delivery arrives, and the operator keeps polling. A GitProvider's condition
`Events` says `Receiving` after the first delivery.

### Alerts

Alertmanager, Sentry and other tools can send alerts to the same port. `alerts.from` lets a
sender in the cluster reach it, and `alerts.ingress` one outside. [Alerts](../../docs/guides/alerts.md)
has the steps.

## Images

The chart and its images on GHCR are public, signed and, from 0.34.1, for
`linux/amd64` and `linux/arm64` under one name and tag:
`ghcr.io/jairjosafath/thopus/<name>:X.Y.Z`, where the name is `operator`, `ui`, `seed`, `base`,
`go`, `agent-base`, `agent-go`, `gitea-runner-base`, `gitea-runner-go`, `gitea-runner-image`,
`env-browser`, `env-android` or `env-godot`. `env-android` is for
`linux/amd64` alone: Google makes no Android emulator for ARM Linux. See how to
[check the signatures](../../docs/getting-started/dedicated.md#check-the-signatures).

## Upgrade and uninstall

- [Upgrade](../../docs/install/upgrade.md): read the notes of each release in between, and back up first.
- [Uninstall](../../docs/install/uninstall.md): `helm uninstall` keeps the CRDs, the project
  namespaces and Gitea's volume.

Every kind is served at `v1beta1`. A release that stops serving a version comes 90 or more days
after the one that deprecates it ([compatibility](../../docs/design.md#compatibility)).

## Get help

See [troubleshooting](../../docs/help/troubleshooting.md) and [support](../../docs/help/support.md).
To change the chart itself, read [the maintainer's notes](../../docs/dev/maintainer.md).
