# Install with Helm

Put thopus on a Kubernetes cluster of your own: the operator, the web UI, a Gitea
with CI runners, and one project, `webshop`. A scripted agent then merges a
change, which proves that the parts work together, and after that you connect a
model.

Step 1 took the quickstart's script, which does the same, 1 minute and 40 seconds
on a GitHub-hosted machine with thopus 0.33.1. On your cluster it depends mostly on
how fast the nodes pull the images.

- Only want to see it work? The [quickstart](getting-started/quickstart.md) does
  it with one command, on a throw-away cluster on your machine.
- Installing for a team, with sign-in, TLS and network storage? Use
  [a production install](getting-started/dedicated.md).
- Will you keep this install? Some choices can't be changed later:
  [decide them first](getting-started/dedicated.md#decide-before-you-install).

## What you need

- A cluster of its own with Kubernetes 1.30 or later, `amd64` nodes, about 4 CPUs
  and 8 GiB of memory free, and a network plugin that enforces NetworkPolicies.
  Without that plugin there is no fence around the agents, and thopus doesn't
  notice: [check it first](install/requirements.md#check-the-network-plugin).
- `kubectl` and `helm` 3.8 or later, pointing at the cluster, and `git`.
- For [step 2](#2-the-agents-token), a Claude subscription and the `claude`
  command, or an Anthropic API key. Step 1 needs neither.

The commands use the release `0.33.2`. For a later one, change `VERSION`. Run
them in a clone of the repository at that release's tag, so that the sample files
match it:

```bash
VERSION=0.33.2
git clone https://github.com/JairJosafath/thopus && cd thopus && git checkout "v$VERSION"
```

The chart and its images are public and need no login. You can
[check their signatures](install/verify.md) before you install them, or pull them
from [a registry of your own](install/verify.md#use-your-own-registry).

## What the factory trusts

One install is one trust domain: anyone who can create a Problem in the cluster,
the UI's users included, can have the factory run code. Don't use a cluster that
also runs your production services.
[Requirements and trust](install/requirements.md#what-the-factory-trusts) says
what the parts still share.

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

**3. The release.** `gitea.projects` lists your projects.

> [!IMPORTANT]
> Every repository, package, image and CI log goes on one volume of 1 GiB, and
> many StorageClasses can't make a volume larger later. For anything but a trial,
> add `--set gitea.persistence.size=20Gi` to the command.

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --wait --timeout 10m \
  --set gitea.createNamespace=false \
  --set 'gitea.projects={webshop}'
```

Helm waits until everything runs. What it prints then ends with these lines, among
the commands for Gitea's admin password (example output):

```console
Gitea runs in namespace gitea at http://gitea.gitea.svc.cluster.local:3000, seeded
with the tagged templates.

Project webshop: organization webshop in Gitea, GitProvider gitea in namespace webshop.
```

The release requests about 2.1 CPU and 3.4 GiB of memory. On four
CPUs or fewer, [turn something down](install/requirements.md#a-small-or-a-strict-cluster).

### See that it worked

```bash
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get gitprovider,secret,c4catalog,agents
```

| Namespace | What you want to see |
| --- | --- |
| `thopus-system` | Four pods, `Running`: one `thopus-controller-manager`, which is the operator, one `thopus-ui`, and two `c4-model-proxy`, which will hold the model credential. |
| `gitea` | `gitea`, `gitea-runner-base`, `gitea-runner-go` and `gitea-runner-image`, `Running`; and `seed-1`, `Completed`: a one-time job that filled Gitea with the templates and your project. |
| `webshop` | GitProvider `gitea`, with `Available` under `AGENTS`; Secret `gitea-credentials`, the project's token for Gitea; five Agents; and the [catalog](concepts/model.md#the-catalog), such as Framework `go-cli` and Standard `go-standard`: what your software is made from, each at a fixed version of its template. |

(`c4` in a name is left from what the project was called before.)

Four of the [Agents](concepts/crews.md#three-words), `planner`, `designer`,
`implementer` and `reviewer`, need the credential of step 2. The fifth,
`stand-in`, follows a script and needs none.

Then open the UI on <http://localhost:8080>:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

It asks what you come to thopus for: choose *Not now*. The page **Apps** then opens, with
one card, *Describe an app*, and no app beside it yet.

### Watch a first change merge

Give the factory a Problem, an app described in a sentence, that names `stand-in`
for every job. It costs nothing, and it uses the operator, Gitea, CI and the
sandboxes as a real one does. In a second terminal, in the clone:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get tasks --watch
```

The plan takes a minute or so. Then a Task such as `stand-in-demo-1` appears: one
issue being worked on. Its `PHASE` goes from `Implementing` to `Checking`, while CI
runs, to `Reviewing` and to `Merged`. Stop the command with Ctrl+C.

Look at the pull request in Gitea, which you can read without signing in:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

It is at <http://localhost:3000/webshop/stand-in-demo/pulls?state=closed>. The
stand-in writes no real code: it adds the line `Round 1 of the stand-in agent.` to
a file `STAND-IN.md`. What you have proved is all that happened around that line: a
scaffolded repository, an issue, a branch, a check, a review and a merge.

The Crew, the group of agents on the app, goes on to release it as `v0.1.0`.
[Without a token](getting-started/quickstart.md#without-a-token) follows that, and
says how to remove the Problem.

## 2. The agents' token

The other four Agents need a Claude token or an Anthropic API key, stored once
for all projects. For a Claude subscription, make a long-lived token. Run this on
its own, and copy what it prints:

```bash
claude setup-token
```

Store it, by pasting it at the prompt. It isn't shown:

```bash
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
unset CLAUDE_TOKEN
```

With an API key, write `ANTHROPIC_API_KEY` in place of `CLAUDE_CODE_OAUTH_TOKEN`.
There is nothing to restart. Then
[check that it arrived](install/credentials.md#see-that-it-worked).

From here on, a Problem that doesn't say which Agents to use takes these four, and
spends from that account.

## When it doesn't work

- **`helm install` times out.** Gitea's image is still being pulled, or the seed
  failed. `kubectl -n gitea get pods` and
  `kubectl -n gitea logs -l app.kubernetes.io/name=seed` say which.
- **The Task stays in `Checking`.** `kubectl -n webshop get pods` lists the
  project's CI runners, `ci-gitea-...`. If one is `Pending`, no node has room for it:
  [turn something down](install/requirements.md#a-small-or-a-strict-cluster).

[Troubleshooting](getting-started/troubleshooting.md#the-install) has the rest.

To take thopus off again, see [Uninstall](install/uninstall.md): `helm uninstall`
alone keeps your repositories and projects, and other things too.

## Next steps

- [Build your first app](getting-started/problems.md) from a few sentences, now that
  the agents have a model. On v0.33.0 to v0.33.2, [change one setting of the
  project](getting-started/problems.md#on-v0332-or-older) before you do.
- [Change a setting](install/upgrade.md#change-a-setting) to add a second project
  (`gitea.projects`), or to leave out the catalog (`catalog.enabled`) or the Agents
  (`agents.enabled`).
- [Choose a Git host](guides/git-hosts.md) if your code should be on GitHub or GitLab
  and not in the Gitea you installed.
- [Access and single sign-on](operate/access.md) before you give the UI a host name.
