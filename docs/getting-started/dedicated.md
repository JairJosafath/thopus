# A production install for one team

The [guide](../getting-started.md)'s install is the quickstart's: one node,
no Ingress, the UI over port-forward. A team that runs thopus for real needs
the same chart with a few choices changed, and some values only that team can
give. [deploy/dedicated/](../../deploy/dedicated) holds both:

| File | What it holds |
| --- | --- |
| [values.yaml](../../deploy/dedicated/values.yaml) | the profile: the settings every production install for one team shares. Change it only to change them for every install. |
| [customer.example.yaml](../../deploy/dedicated/customer.example.yaml) | the values one install differs in: its hosts, its sign-in, its storage, its projects. Copy it and fill in your own. |

Neither file holds a Secret's data, only the names of Secrets you make in the
cluster before the install, so your copy of the customer's file can sit in
Git. The profile names no cloud: a choice that only one cloud has (a
StorageClass, an Ingress controller's annotations, a load balancer) goes in
the customer's file.

This is how the hosted service installs a customer's cluster
([hosted-dedicated.md](../plans/hosted-dedicated.md)), and it is open: any
team can install its own factory this way.

## What the profile sets

- **The UI behind an Ingress with TLS** (`ui.ingress`), at the customer's
  host. TLS always: the sign-in's session cookie is `Secure`.
- **Sign-in at the customer's OpenID Connect provider, and the UI's actions
  on** (`ui.auth.oidc`, `ui.actions.enabled`): every write the UI makes is
  made as the person signed in, so the cluster's RBAC decides
  ([UI actions behind an Ingress](operations.md#ui-actions-behind-an-ingress)).
  The UI stays one pod: a pod keeps its sign-ins in its memory, and the chart
  refuses more with sign-in on.
- **Gitea behind an Ingress with TLS** (`gitea.ingress`), at
  `gitea.externalURL` ([Gitea outside the cluster](operations.md#gitea-outside-the-cluster)),
  on a 50 GiB volume.
- **Single sign-on for Gitea at the same provider** (`gitea.auth.oidc`), as
  a client of its own: people sign in to the UI and Gitea with one account,
  are signed up in Gitea on first sign-in and join the teams their groups
  map to, and nobody signs up with a password
  ([Single sign-on](operations.md#single-sign-on)).
- **Two operators spread over nodes** (`manager.replicas: 2` and a topology
  spread): one leads, the other takes over within a minute when its node goes
  away ([When a node goes away](operations.md#when-a-node-goes-away)).
- **Gitea's namespace made before the install** (`gitea.createNamespace:
  false`), so the Secret of Gitea's client is in it when Gitea first starts.
- **What only you can give, required** (`requiredValues`): the chart refuses
  the install, naming each value, while one is empty. Without them the
  profile would install a UI nobody can reach and volumes on a class that
  loses its data with a node.

## The values you give

Each is in [customer.example.yaml](../../deploy/dedicated/customer.example.yaml);
the ones the chart requires are marked.

| Value | What it is |
| --- | --- |
| `ui.ingress.host` (required) | The host name the customer's people open the UI at, such as `factory.example.com`. Its DNS record points at the cluster's Ingress controller. |
| `ui.ingress.className` | The cluster's IngressClass; empty, its default class. |
| `ui.ingress.tlsSecretName`, `ui.ingress.annotations` | The certificate: a `kubernetes.io/tls` Secret you make, or cert-manager's through its annotation. Empty, the controller's default certificate. |
| `ui.auth.oidc.issuerURL` (required) | The customer's OpenID Connect provider, `https`, exactly as its ID tokens name it. |
| `ui.auth.oidc.clientID` (required) | The UI's client at that provider, registered with the redirect URL `https://<ui.ingress.host>/ui/callback`. Its secret goes in Secret `thopus-ui-oidc` (below). |
| `ui.auth.oidc.scopes` | `openid`, `email` and `profile` by default; add `groups` where the provider needs that scope to send the groups claim. |
| `ui.auth.oidc.actionGroups` (required) | The provider's groups whose people may take every action in the UI. Grant others with your own RoleBindings. |
| `gitea.externalURL` (required) | Where the customer's people and CI reach Gitea, `https://` and a host, such as `https://git.example.com`. |
| `gitea.auth.oidc.issuerURL` (required) | The same provider as the UI's. |
| `gitea.auth.oidc.clientID` (required) | Gitea's own client at that provider, not the UI's, registered with the redirect URL `https://<gitea.externalURL's host>/user/oauth2/sso/callback`. Its secret goes in Secret `thopus-gitea-oidc` in namespace `gitea` (below). |
| `gitea.auth.oidc.scopes`, `.groupsClaim` | As for the UI; `groups` is the claim by default. |
| `gitea.auth.oidc.groupTeamMap` | The provider's groups and the teams their people join, `{group: {organization: [team, ...]}}`, an organization being one of `gitea.projects`. The seed makes a team that is missing, with write on the organization's repositories. |
| `gitea.ingress.className`, `.tlsSecretName`, `.annotations` | As for the UI. Lift the controller's body size limit: an image push sends hundreds of MB in one request. |
| `gitea.persistence.storageClassName` (required) | A network StorageClass of the cluster (a cloud's block storage, Longhorn, Ceph) for Gitea's volume: every repository, package, image and CI log. A node-local class loses them with the node. |
| `gitea.projects` (required) | The customer's projects: for each, a namespace, a Gitea organization and a GitProvider. |
| `checkpointStorageClass` (required) | The StorageClass of the agent sandboxes' checkpoint volumes, a network class too, so an interrupted run resumes on another node. |

Any other value of [the chart](../../dist/chart/values.yaml) goes in the
same file, such as `gitea.database` for a database server of your own, or
`goCache.storageClass` for a `ReadWriteMany` class.

**A Git host other than the chart's Gitea**, such as GitHub: set
`gitea.enabled: false` and the GitProviders in `gitProviders`
([github.md](../github.md)), and give your own `requiredValues`, the
profile's list without its `gitea.` entries:

```yaml
gitea:
  enabled: false
requiredValues:
  - ui.ingress.host
  - ui.auth.oidc.issuerURL
  - ui.auth.oidc.clientID
  - ui.auth.oidc.actionGroups
  - checkpointStorageClass
```

## The install

You need what the [guide](../getting-started.md) needs, on a cluster with
nodes enough for the work, an Ingress controller and a network StorageClass,
and DNS records for the two hosts.

1. **Agent Sandbox and the namespaces**, as the guide's
   [section 1](../getting-started.md#1-install-the-factory) says, and Gitea's
   too: the profile has the chart leave it to you (`gitea.createNamespace:
   false`), since Gitea's client's Secret goes in it first.

   ```bash
   kubectl create namespace gitea
   ```

2. **The Secrets the values name**, made before the install:

   ```bash
   kubectl -n thopus-system create secret generic thopus-ui-oidc \
     --from-file=client-secret=./client-secret         # the UI client's secret, a file of mode 0600
   kubectl -n gitea create secret generic thopus-gitea-oidc \
     --from-file=client-secret=./gitea-client-secret   # Gitea's client's secret
   ```

   and `claude-credentials`, the agents' token
   ([section 2](../getting-started.md#2-the-agents-token)). The TLS Secrets
   too, unless cert-manager makes them.
3. **The release**, with the profile first and your file after it:

   ```bash
   VERSION=0.33.1
   helm upgrade --install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --wait --timeout 10m \
     -f deploy/dedicated/values.yaml -f customer.yaml
   ```

   Run it from a clone of this repository at the release's tag, so the
   profile matches the chart. The same command upgrades: your file in Git is
   what the install is, so never `--reuse-values`.
4. **Check** that the pods run, that each project's GitProvider is `Ready`,
   and that `https://<ui.ingress.host>/` and Gitea's **Sign in with sso**
   both sign you in.

To see what the install would make without a cluster:

```bash
helm template thopus dist/chart -n thopus-system \
  -f deploy/dedicated/values.yaml -f customer.yaml
```

## What it costs

The cost is the bill of the account the cluster runs in. What drives it,
over a period, is `thopus-session report --usage`, and with
`--prices` and your own prices
([deploy/dedicated/prices.example.yaml](../../deploy/dedicated/prices.example.yaml)
shows the form, with made-up numbers) a month's estimate to set beside the
bill: [What the install used, for its cost](operations.md#what-the-install-used-for-its-cost).

## Still to come

[hosted-dedicated.md](../plans/hosted-dedicated.md)'s next steps build on
this page: one command that makes the whole install and checks it (#612),
the model key set in
the UI (#614), backup and restore (#615) and the upgrade procedure (#616).
