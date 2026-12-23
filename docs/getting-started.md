# Getting started: your first app from the release

This guide takes a Kubernetes cluster from nothing to an app the factory
builds. This page installs the factory from the published release and gives
its agents a token; the [pages](#the-guides-pages) below go on from there:
[your first app](getting-started/first-app.md), a small Go command-line
program described as a Problem and one Unit, which a Crew of Claude Code
Agents turns from a Gitea issue into a merged pull request, or the same from
a [Problem with an idea](getting-started/problems.md), plain words about the
app: its example is the webshop, the application the factory is judged by,
whose planner Agent makes a Crew for each of its four Units and files their
first issues ([your own first Problem](getting-started/problems.md#your-own-first-problem)
in six steps). Nothing is built from this repository; every image and the chart
come from GHCR.

In a hurry? [hack/quickstart.sh](../hack/quickstart.sh) does section 1 and
the [quickstart](getting-started/quickstart.md)'s Problem without a token in
one command, on a Kind cluster of its own, and `--down` removes it again.
The rest of this guide says what it did and goes on from there.

A Kind cluster on one machine is how thopus is tested and the quickest way to
try it; it is not what thopus is for. thopus runs on Kubernetes because agentic
work is distributed work: an agent's run is a sandboxed pod, and so are a
project's CI jobs and its local test environments, and the scheduler places
each on any node with room. [design.md](design.md#why-kubernetes) says why,
and [When a node goes away](getting-started/operations.md#when-a-node-goes-away) what one node's loss
still costs (#124).

You need:

- a Kubernetes 1.30 or later cluster with about 4 CPUs and 8 GiB of memory
  free for the factory and two agents, with `kubectl` and `helm` 3.8 or later
  pointing at it (a Kind cluster on your machine, Kind v0.23 or later, is
  enough to try it);
- `jq` and `curl`, for the Gitea step;
- a Claude subscription or API account and the `claude` CLI, for the agents'
  token.

The chart and its images on GHCR are public, so `helm` and `kubectl` need no
login for them.

The commands use the release `0.33.2`; for a later one, change `VERSION`. Run
them from a clone of this repository at that release's tag, so the sample files
match the release. From the
release after `0.3.0`, the chart brings the catalog and the Agents, pinned to
its own template tags and agent image, and the samples make neither; `0.3.0`'s
samples still hold their own `catalog.yaml` and `agents.yaml`.

```bash
VERSION=0.33.2
git clone https://github.com/JairJosafath/thopus && cd thopus && git checkout "v$VERSION"
```

## What the factory trusts

One install is one trust domain: run it on a cluster you own, for people you
would hand the Claude token to, and never on a shared or production cluster.
Anyone who can create a Project or a Problem in the cluster, the UI's users
included, can have the factory run code: in an agent's sandbox, and in a CI
job, on a runner pod of the project's own. The sandbox holds no Claude token:
the model proxy in the release namespace adds it to the agent's requests, so
the agent's code never sees it
(c4factory #1075 closed that
gap). What the runners still share:

- **The Gitea CI runners share a node.** A project's checks run on its own
  pool of single-job runner pods in its namespace, each registered to the
  project's organization for one job and replaced after it, under a
  NetworkPolicy that keeps a job to DNS, Gitea and public HTTPS (on a network
  plugin that enforces them, which the agents' fence needs too), with the
  registration token out of a job's reach and a Go build cache of the
  project's own; the shared runners Helm installs serve the templates'
  checks only. The chart's GitProviders carry that pool (a `base` and a
  `go` runner, the labels the templates' checks run on), so a fresh install
  needs nothing added for a project's checks to run. What the pods still
  share is a node: its
  kernel, and the cache directories on its disk, which only the kubelet's
  mounts keep apart.

## 1. Install the factory

**Agent Sandbox.** The operator runs its agents in Sandboxes and won't start
without the `Sandbox` kind. Its controller runs one replica, which needs no
leader election: with it on, the controller exits with "leader election lost"
whenever a busy host slows the API server past its 10 s lease renewal, and
v1.0.4 has no flag for the lease's length, so the patch turns it off. On an
install made without the patch, run the patch alone; run it again after any
`kubectl apply` of `sandbox.yaml`.

```bash
kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
```

**Namespaces.** The release goes in `thopus-system` and Gitea in `gitea`.
Each project lives in a namespace of its own name, which the chart makes; this
guide's is `webshop`:

```bash
for ns in thopus-system gitea; do
  kubectl create namespace $ns --dry-run=client -o yaml | kubectl apply -f -
done
```

**The release.** `gitea.projects` lists the projects: for each one the chart
makes its namespace, labeled `factory.thopus.io/shared-secrets=true` so the
operator shares the agents' Secrets into it and its agents reach the model proxy,
and the seed
makes a Gitea organization, Secret `gitea-credentials` with its token
and GitProvider `gitea` with its pool of `base` and `go` runners, and the chart makes the catalog (the templates the seed
pushed, pinned to their tags: Frameworks `aws-ec2-ts`, `aws-event-ts`, `aws-fargate-ts`, `aws-lambda-go`, `aws-lambda-py`, `aws-lambda-ts`, `aws-queue-ts`, `aws-schedule-ts`, `aws-static-site-ts`, `go-cli`, `go-kubebuilder`, `node-cli`,
`python-cli`, `python-fastapi`, `react-vite` and `vscode-extension`, Standards `aws-standard`, `go-standard`,
`go-operator-standard`, `ts-standard` and `python-standard`, Compute `small`,
Deployments `k8s-manifests` and `gitea-release`, Connector `postgres`) and four
Agents on the release's `agent-go` image: `planner`, `designer` and `reviewer`
on Opus, `implementer` on Sonnet. The Agents read Secret `claude-credentials`,
which you make in step 2; the model proxy that hands them its token starts
without the Secret and answers 503 to every request until it exists, so the
install doesn't wait for it. A fifth, `stand-in`, needs no token: it plans from
the catalog and makes a scripted change, to show the loop
([without a token](getting-started/quickstart.md#without-a-token)). `catalog.enabled=false` and `agents.enabled=false`
leave them out ([the chart's README](../dist/chart/README.md#values)). On a fresh cluster Gitea's image may still be pulling
when the seed starts, so give `helm install` time:

```bash
helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --wait --timeout 10m \
  --set gitea.createNamespace=false \
  --set 'gitea.projects={webshop}'
```

The chart and its images on GHCR are public: `helm` pulls the chart and the
cluster pulls the images with no login and no pull secret. To pull them from
a registry of your own instead, see [the chart's README](../dist/chart/README.md#images-from-a-registry-of-your-own).
Check that everything runs and that the project has its GitProvider, catalog and
Agents:

```bash
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get gitprovider,secret,c4catalog,agents
```

The release requests about 2.1 CPU and 3.4 GiB of memory; on a two-CPU node
see [the chart's README](../dist/chart/README.md#install) for what to turn
down.

**Check what you installed.** Every image and the chart a release publishes
are signed by its *Release* workflow, keyless with cosign, and each image
carries a signed SPDX SBOM and build provenance (#51). Check the operator's
image against the workflow's identity on the release's tag:

```bash
cosign verify "ghcr.io/jairjosafath/thopus/operator:$VERSION" \
  --certificate-identity "https://github.com/JairJosafath/thopus/.github/workflows/release.yml@refs/tags/v$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

`hack/verify-signatures.sh "v$VERSION"`, in a checkout of a release that has it, checks every image, its
SBOM and the chart the same way; [the chart's README](../dist/chart/README.md#signed-images)
shows how to make the cluster refuse an image that doesn't pass. Releases
from before signing began carry no signature.

## 2. The agents' token

The agents run Claude Code, which signs in with a long-lived token. Make one
with `claude setup-token` and store it once in Secret `claude-credentials` in
the release's namespace, `thopus-system`; the model proxy in that
namespace reads it and adds it to the agents' requests, so a new token reaches
every project and never enters a sandbox. The Agents name the Secret and hold
no token. Run
`claude setup-token` on its own first, then the rest, and paste the token at
the prompt (it isn't echoed, and stays out of your shell history):

```bash
claude setup-token
```

```bash
read -rs -p 'Claude token: ' CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n thopus-system create secret generic claude-credentials \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
unset CLAUDE_TOKEN
kubectl -n thopus-system get secret claude-credentials -o go-template='{{len .data.CLAUDE_CODE_OAUTH_TOKEN}}{{"\n"}}'
```

The last line prints the stored token's length in base64, never the token;
`0` or an error means the paste didn't reach `read` (pasting both blocks at once does that): delete the
Secret and run the second block again.

With an API key instead, name the key `ANTHROPIC_API_KEY`; the proxy reads
`CLAUDE_CODE_OAUTH_TOKEN` first, then that key.

A project on a token of its own: make a Secret of another name in its
namespace and name it in its Agents' `credentialsSecretRef`. Every key of that
Secret becomes an environment variable in the agent's sandbox, readable
inside it, and the proxy plays no part. A `claude-credentials` made in a
project namespace is unused: an Agent naming the shared Secret's name goes
through the proxy. The operator never changes or deletes a Secret it didn't
copy, and each Project's condition `SecretsShared` says which pull secrets it
copies.

## The guide's pages

| Page | What it does |
| --- | --- |
| this page | the install (section 1) and the agents' token (section 2), which every other page starts from |
| [Quickstart](getting-started/quickstart.md) | the whole loop on the stand-in Agent, with no token: what `hack/quickstart.sh` runs |
| [Your first app](getting-started/first-app.md) | a model and a Crew by hand (sections 3 to 5), how much the factory merges on its own, work on a timer, and the full check in CI |
| [Problems](getting-started/problems.md) | an app from plain words, the webshop as the example, a Problem's releases, and requests from GitHub, Linear or Jira |
| [Agents](getting-started/agents.md) | Codex instead of Claude Code, a model you host, and a browser, a GPU machine, a Mac or real phones for tests |
| [Releases and deploys](getting-started/deploys.md) | releases on GitHub, shipping each release to GitHub or Argo CD, and what an app promises about its operations |
| [Operations](getting-started/operations.md) | upgrades, the UI's actions behind an Ingress, Gitea outside the cluster, and what one node's loss costs |
| [A production install for one team](getting-started/dedicated.md) | the chart with `deploy/dedicated`'s profile and your values: the UI and Gitea behind Ingresses with TLS, sign-in at your provider, two operators, network storage |
| [Troubleshooting](getting-started/troubleshooting.md) | what to check when the install or the first app goes wrong |

Chat has no page of its own here: a project's Chat on Matrix is the chart's
[Chat](../dist/chart/README.md#chat) section, and on Slack
[chat-slack.md](chat-slack.md).

## Next

- Your GitHub organization instead of the release's Gitea:
  [github.md](github.md) makes the agents' GitHub App and the GitProvider,
  and builds the [first app](getting-started/first-app.md) there.
- A repository you already have: [adopt.md](adopt.md) puts a Crew on it as
  it is, with its own check command and CI.
- The project's Chat on Slack instead of Matrix: [chat-slack.md](chat-slack.md)
  makes the Slack app and gives each token its scopes; requests from Linear
  or Jira: [requests-linear.md](requests-linear.md),
  [requests-jira.md](requests-jira.md).
- Alerts from the Alertmanager or Sentry that watch your apps:
  [alerts.md](alerts.md) files them as bugs in the Units' repositories.
- Your own project: add it to `gitea.projects` and `helm upgrade` with the
  same values ([Upgrading](getting-started/operations.md#upgrading)).
- [docs/design.md](design.md) explains the model, the catalog, Crews and
  Standards; [the chart's README](../dist/chart/README.md) lists its values.
- A problem with the release: [report it](https://github.com/JairJosafath/thopus/issues/new?template=user-report.yml).
