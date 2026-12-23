# Install with Helm

This page installs thopus on a Kubernetes cluster from its published chart:
the operator, the UI, a Gitea with CI runners, and one project. It takes four
commands. On a fresh cluster, most of the time goes into pulling images.

- Only want to see it work? The [quickstart](getting-started/quickstart.md) does
  it all with one command, on a throw-away cluster on your machine.
- Installing for a team, with sign-in, TLS and network storage? Use
  [a production install](getting-started/dedicated.md).

You need:

- a Kubernetes 1.30 or later cluster of its own, with amd64 nodes, a network
  plugin that enforces NetworkPolicies (without one there is no fence around the
  agents), and about 4 CPUs and 8 GiB of memory free
  ([all requirements](install/requirements.md));
- `kubectl` and `helm` 3.8 or later, pointing at it, and `git`, `jq` and `curl`;
- for the agents, a Claude subscription and the `claude` command, or an API key.

The commands use the release `0.33.2`. For a later one, change `VERSION`. Run
them in a clone of the repository at that release's tag, so that the sample files
of the next pages match it:

```bash
VERSION=0.33.2
git clone https://github.com/JairJosafath/thopus && cd thopus && git checkout "v$VERSION"
```

The chart and its images are public and need no login. You can
[check their signatures](install/verify.md) before you install them, or pull them
from [a registry of your own](install/verify.md#use-your-own-registry).

## What the factory trusts

One install is one trust domain: anyone who can create a Problem in the cluster,
the UI's users included, can have the factory run code. So give it a cluster of
its own, for people you would hand your model token to, and not one that also
runs your production services.
[Requirements and trust](install/requirements.md#what-the-factory-trusts) says
what separates the parts, and what they still share.

## 1. Install the factory

**1. Agent Sandbox.** The operator runs each agent in one of its Sandboxes, and
doesn't start without it:

```bash
kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
```

The second command turns off a check between replicas that makes the single
replica stop on a busy cluster. Run it again after every `kubectl apply` of
`sandbox.yaml`.

**2. The namespaces.** The release goes in `thopus-system`, and Gitea in `gitea`:

```bash
for ns in thopus-system gitea; do
  kubectl create namespace $ns --dry-run=client -o yaml | kubectl apply -f -
done
```

**3. The release.** `gitea.projects` lists your projects. This one is called
`webshop`, as in the next pages. `gitea.persistence.size` is the volume for every
repository, package, image and CI log. The default is 1 GiB, and many
StorageClasses can't make a volume larger later: for anything but a trial, add
`--set gitea.persistence.size=20Gi` to the command.

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --wait --timeout 10m \
  --set gitea.createNamespace=false \
  --set 'gitea.projects={webshop}'
```

**4. See that it worked.** Every pod is `Running`, except `seed-...`, a
one-time job that fills Gitea with the templates and your projects, which is
`Completed`, and the project has its GitProvider, its catalog and its Agents:

```bash
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get gitprovider,secret,c4catalog,agents
```

Then open the UI on <http://localhost:8080>:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

If something is missing, see
[Troubleshooting](getting-started/troubleshooting.md#the-install).

The release requests about 2.1 CPU and 3.4 GiB of memory. On four
CPUs or fewer, [turn something down](install/requirements.md#the-cluster).

### What you have now

- **A project** `webshop`: a namespace of that name, with an organization in
  Gitea, a token for it in Secret `gitea-credentials`, and CI runners of its own.
- **A [catalog](concepts/model.md#the-catalog)** in it: Frameworks, Standards,
  Compute, Deployments and Connectors that your software is made from, each at a
  fixed version of its template. `kubectl -n webshop get c4catalog` lists them.
- **[Agents](concepts/crews.md#three-words)** in it: `planner`, `designer`,
  `implementer` and `reviewer`, which need the credential of the next section,
  and `stand-in`, which follows a script and needs none.

To leave the catalog or the Agents out, set `catalog.enabled` or
`agents.enabled` to `false`. For a second project, add its name to
`gitea.projects` and [apply the change](install/upgrade.md#change-a-setting).

To take it all off again, see [Uninstall](install/uninstall.md).

**See the whole loop, without a token.** Give the factory
[the stand-in's Problem](getting-started/quickstart.md#without-a-token): three
commands, from this clone.

## 2. The agents' token

The Agents need a Claude token or an Anthropic API key, stored once in Secret
`claude-credentials` in `thopus-system`.
[Give the agents a model credential](install/credentials.md) has the commands,
the check, and how to give one project its own.

## Next

- [Give the agents a model credential](install/credentials.md), if you haven't.
- [Your first Problem](getting-started/problems.md): an app from plain words. Or
  [your first app](getting-started/first-app.md): the same objects by hand.
- What the words mean: [What thopus is](concepts/what-is-thopus.md).
- [The web UI](guides/ui.md), and [the models the agents use](guides/models.md).
- Your GitHub organization or GitLab group in place of the Gitea it installs:
  [GitHub](github.md), [GitLab](guides/gitlab.md).
- A repository you already have: [Adopt a repository](adopt.md).
- A project's chat: [on Matrix](guides/matrix.md) or [on Slack](chat-slack.md).
- Requests from [Linear](requests-linear.md) or [Jira](requests-jira.md), and
  [alerts from your apps](alerts.md).
- [Releases and deploys](getting-started/deploys.md): where a finished app goes.
- Upgrades, sign-in and backups: [Operate the
  factory](getting-started/operations.md).
- All settings: [the chart's values](../dist/chart/values.yaml).
