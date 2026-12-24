# Install with Helm

This page installs thopus on a cluster of your own: the operator, the web UI, a Gitea with CI
runners, and one project, `webshop`. A scripted agent then merges a change, and after that you
give the agents a model.

![The install in four steps. First Agent Sandbox, then the Helm chart, then a first change by a scripted agent with no key, then your Claude token. The token goes into a Kubernetes Secret, which only the model proxy reads before it calls Claude. No agent gets it.](drawings/install-steps.svg)

Just looking? The [quickstart](getting-started/quickstart.md) makes a throw-away cluster with one
command. For a team, use [a production install](getting-started/dedicated.md).

## What you need

| You need | Note |
| --- | --- |
| A cluster of its own | Kubernetes 1.30 or later, `amd64` nodes, about 4 CPUs and 8 GiB of memory free ([requirements](install/requirements.md)) |
| A network plugin that enforces NetworkPolicies | Without it agents have no fence, and thopus doesn't notice: [test it first](install/requirements.md#check-the-network-plugin) |
| `kubectl`, `helm` 3.8 or later, `git` | pointing at the cluster |
| For [step 2](#2-the-agents-token) only | a Claude subscription and the `claude` command, or an Anthropic API key |

The commands use the release `0.33.2`. For a later one, change `VERSION`:

```bash
VERSION=0.33.2
git clone https://github.com/JairJosafath/thopus && cd thopus && git checkout "v$VERSION"
```

## Registry login and the pull secret

| The published chart and images | A registry of your own |
| --- | --- |
| need no login and no pull secret | [Verify and mirror](getting-started/dedicated.md#use-your-own-registry) |

## What the factory trusts

Anyone who can create an app, UI users included, can have the factory run code. Don't use the
cluster for production services ([more](install/requirements.md#what-the-factory-trusts)).

## 1. Install the factory

Agents run in [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox). The patch keeps
its one replica from stopping on a busy cluster. Repeat it after every `kubectl apply` of
`sandbox.yaml`.

```bash
kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
```

Then the namespaces of thopus and of Gitea:

```bash
for ns in thopus-system gitea; do
  kubectl create namespace $ns --dry-run=client -o yaml | kubectl apply -f -
done
```

> [!IMPORTANT]
> Gitea's volume holds every repository, image and CI log. It is 1 GiB, and many StorageClasses can't grow it later: except for a trial, add `--set gitea.persistence.size=20Gi`.
> Its class is fixed now too: on node-local storage a lost node can take every repository ([choose one](getting-started/operations.md#when-a-node-goes-away)).

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --wait --timeout 10m \
  --set gitea.createNamespace=false \
  --set 'gitea.projects={webshop}'
```

The release requests about 2.1 CPU and 3.4 GiB of memory. On four CPUs or fewer,
[turn something down](install/requirements.md#a-small-or-a-strict-cluster).

### See that it worked

```bash
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get gitprovider,secret,c4catalog,agents
```

| Namespace | What you see |
| --- | --- |
| `thopus-system` | four pods `Running`: the operator, the UI, two of the model proxy |
| `gitea` | Gitea and three runners `Running`, and the job `seed-1` `Completed` |
| `webshop` | GitProvider `gitea`, its Secret, the catalog, five Agents |

Open the UI on <http://localhost:8080>:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

### Watch a first change merge

The Agent `stand-in` follows a script and needs no key. In a second terminal, in the clone:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get tasks --watch
```

A Task such as `stand-in-demo-1` goes from `Implementing` through `Checking` and `Reviewing` to
`Merged`. The crew then releases `v0.1.0`. Its pull request is at
<http://localhost:3000/webshop/stand-in-demo/pulls?state=closed> after:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

The release's files take about half an hour: CI puts the program and its `SHA256SUMS` on the
Gitea release.

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get problem stand-in-demo -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

Deleting the Problem removes its Unit and Crew, when you have seen it. The repository stays:

```console
$ kubectl -n webshop delete problem stand-in-demo
```

## 2. The agents' token

The Agents `planner`, `designer`, `implementer` and `reviewer` do nothing until you store a
credential. Make a long-lived token, run on its own, and copy it:

```bash
claude setup-token
```

The agents' work is billed to that account, with [no limit in money](operate/cost.md) until you
set one. Paste it at this prompt, which hides it. For an API key, write `ANTHROPIC_API_KEY` in place of
`CLAUDE_CODE_OAUTH_TOKEN`.

```bash
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
unset CLAUDE_TOKEN
```

This prints the stored length, never the credential. `NotFound` or no output means that nothing
is stored. If the command above said `already exists`, use [Replace it](#replace-or-remove-it):

```bash
kubectl -n thopus-system get secret claude-credentials \
  -o go-template='{{range $k, $v := .data}}{{$k}} {{len $v}}{{"\n"}}{{end}}'
```

### Replace or remove it

> [!WARNING]
> Replacing writes the whole Secret: a key you added for [another model](guides/models.md) is lost unless you give it again.

For an API key, write `ANTHROPIC_API_KEY` here too.

```bash
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin --dry-run=client -o yaml | kubectl replace -f -
unset CLAUDE_TOKEN
```

To remove it, delete the Secret `claude-credentials` and revoke the token with Anthropic. For
one project on another account, see [Give one project its own credential](guides/models.md#give-one-project-its-own-credential).

## When it doesn't work

| What you see | Look at |
| --- | --- |
| `helm install` times out | `kubectl -n gitea get pods`, `kubectl -n gitea logs -l app.kubernetes.io/name=seed` |
| A Task stays in `Checking` | `kubectl -n webshop get pods`: a `Pending` CI pod needs [room](install/requirements.md#a-small-or-a-strict-cluster) |

## Next steps

- [Build your first app](getting-started/problems.md). On v0.33.0 to v0.33.2, [change one
  setting](getting-started/problems.md#on-v0332-or-older) first.
- [Choose a Git host](github.md#compare-the-three), if your code belongs on GitHub or GitLab.
- [Uninstall](install/uninstall.md): `helm uninstall` alone keeps your data.
