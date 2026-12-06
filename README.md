# thopus

[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge)](https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus)
[![Release](https://img.shields.io/github/v/release/JairJosafath/thopus)](https://github.com/JairJosafath/thopus/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**The open software factory you run yourself.** Describe your software as a
small [C4](https://c4model.com)-style model; thopus scaffolds a ready-to-code
repository for every application from pinned templates, and Crews of AI
agents build them from issues: triage, spec, implement, review, verify,
merge, release, deploy and monitor, with a person only where a person should
decide.

- **Yours end to end.** The agents, the Git host, CI and the model keys stay
  on your cluster. Every part is in this repository, under Apache 2.0.
- **Builds, not only maintains.** A model and a catalog of templates give
  repositories that pass their own checks on the first commit; Standards
  keep every one of them current.
- **Safe by construction.** What an agent can reach, change and spend is
  enforced by the cluster and the Git host, not by the agent's good will
  ([the fence](#security-model-the-fence)).
- **Two ways to run it.** A Kubernetes operator installed from a Helm chart,
  or the `thopus` CLI inside Claude Code with no cluster at all.

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh   # a local Kind cluster where a token-free stand-in runs the whole loop
```

## Contents

[What it does](#what-it-does) ·
[How it works](#how-it-works) ·
[Two ways to run it](#two-ways-to-run-it) ·
[Quickstart](#quickstart) ·
[Templates and Standards](#templates-and-standards) ·
[Integrations](#integrations) ·
[Chat](#chat) ·
[Security model](#security-model-the-fence) ·
[How it compares](#how-it-compares) ·
[Status](#status) ·
[Documentation](#documentation) ·
[Contributing](#contributing)

## What it does

| Area | What thopus does | Read more |
| --- | --- | --- |
| **Model** | The software is custom resources (`factory.thopus.io/v1beta1`): Project, Person, SoftwareSystem, Container, DataStore, Relationship, plus the catalog and the work. kubectl, GitOps, the UI, chat and agents all write the same objects; CEL rules and admission policies guard them. | [design.md](docs/design.md) |
| **Plan from an idea** | A Brief takes an app idea in plain words; a planner Agent proposes the model, a Crew per Container and the first issues, and follow-up prompts or tracker items move it on. | [design.md](docs/design.md) |
| **Scaffold once** | Each Container gets its own repository, rendered once from pinned template layers (Framework, Standard, Compute, Deployment, Connectors, Domains) into one commit with CI, a devcontainer and agent guides. Two layers writing one path fail the Container. | [templates.md](docs/templates.md) |
| **Keep current** | Bumping a Standard's pinned ref opens an update pull request in every Container on it, which merges once CI passes. | [design.md](docs/design.md) |
| **Adopt** | A repository you already have takes a Crew as it is, with its own check command and CI; every change waits for your approval until you say otherwise. | [adopt.md](docs/adopt.md) |
| **Build from issues** | A Crew names its Agents per role (triager, spec writer, implementer, reviewer, verifier). Ready issues become Tasks; each runs in a sandbox pod, rounds repeat until CI and the reviewer pass, and the operator merges. Approval rules say which changes wait for a person, by path, label and size. | [first-app.md](docs/getting-started/first-app.md) |
| **Release and deploy** | A Crew cuts releases on a cadence and publishes packages; DeployTargets ship them through GitHub or GitLab releases, Argo CD or AWS CloudFormation, with tiers and your approval. | [deploys.md](docs/getting-started/deploys.md) |
| **Monitor** | A degraded or failed deploy files a bug, and so does an alert from Alertmanager, Sentry or any tool that posts JSON. | [alerts.md](docs/alerts.md) |
| **Measure** | The UI's numbers (merged, time per stage, cost per Task), Prometheus metrics with a Grafana dashboard, Benchmarks that compare Agent setups with confidence intervals, and Scorers that judge finished work against your criteria. | [monitoring.md](docs/monitoring.md) |
| **Test environments** | Runs and CI lease named environments: a pod in the cluster, an EC2 Linux, GPU or Mac host, or AWS Device Farm phones. | [design.md](docs/design.md) |
| **See and steer** | A web UI (needs-you list, the loop, Briefs, the C4 story, the work board, factory health), and a Matrix or Slack room per kind of work where each decision is a thread you answer. | [ui/README.md](ui/README.md), [chat-slack.md](docs/chat-slack.md) |

## How it works

[![How thopus works: describe the model, scaffold once, one repository per Container, then a Crew builds from issues through triage, spec, implement, CI, review, merge, release and monitor, inside the fence](docs/images/thopus-loop.png)](docs/images/thopus-loop.svg)

1. **Describe.** You, an agent or a Brief's planner write the model. Each
   Container picks a Framework, a Standard, a Compute and a Deployment from
   the catalog; a DataStore picks a Connector, such as Postgres.
2. **Scaffold once.** The operator creates the repository, renders the
   templates and pushes one commit. After that it only reports; a
   Relationship added later shows `Applied=False`.
3. **Build from issues.** A Crew polls its Container's ready issues and
   starts a Task for each, up to its `parallel` limit. The implementer works
   in a sandbox, the repository's CI checks the pull request, the reviewer
   and verifier judge it, and the operator merges.
4. **Ship and watch.** Releases go to the tool that owns each place an app
   runs, and what goes wrong there comes back as an issue.

Each stage is off until a Crew names its Agent:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
spec:
  containerRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: triager}         # sorts status/proposed issues
  specWriter: {name: implementer}  # writes specs for status/needs-spec issues
  specApproval: Person             # or Reviewer, for a factory nobody watches
  verifier: {name: reviewer}       # runs each change against its criteria
```

The design is in [docs/design.md](docs/design.md); where code goes is in
[docs/architecture.md](docs/architecture.md).

## Two ways to run it

| | On Kubernetes | No cluster, in Claude Code |
| --- | --- | --- |
| What runs | the operator, the UI, the chat bot and the model proxy, from the Helm chart; optionally Gitea and its CI runners | the `thopus` binary as an MCP server in a Claude Code session, on a laptop or on the web |
| Who works | Agents in sandbox pods, many at once, behind the fence | the session is the lead; Claude Code subagents play the roles |
| Who merges | the operator, once CI, the reviewer and the verifier pass and your approval rules allow | you, with `thopus merge` or on the host's pages |
| State | custom resources in the cluster | branches, labels and markers on the Git host |
| Also has | releases, deploys, alerts, schedules, chat, Benchmarks, test environments | `thopus plan`, `thopus update`; `thopus export` and `import` move a project to a cluster and back |
| Guide | [getting-started.md](docs/getting-started.md) | [no-cluster.md](docs/no-cluster.md) |

### On Kubernetes

[![What runs where: you write the model; in your cluster the operator, UI, chat bot and model proxy run in thopus-system, Gitea optionally in its own namespace, and each project's namespace holds the model, the agent sandboxes behind the fence and CI and test pods; outside are the Git host, model APIs, deploy targets and request and alert sources](docs/images/where-it-runs.png)](docs/images/where-it-runs.svg)

Agentic work is distributed work, and the cluster already does what it
needs: every agent run, CI job and test environment is a pod the scheduler
places on any node with room; capacity is slots per node
(`agentSandboxes.perNode`), so a node added adds agents; a run interrupted
by a drain resumes from its checkpoint; NetworkPolicies keep agents in. It
installs on Kubernetes 1.30 or later. One install is one cluster and one
trust domain; the chart's Gitea is a single pod on one volume
([what each part's loss costs](docs/getting-started/operations.md#when-a-node-goes-away)).

### No cluster: thopus in Claude Code

[![The no-cluster loop: in a Claude Code session the lead asks the thopus MCP server what is next and starts a subagent per role; thopus talks to the Git host, where all state lives; subagents push; you merge](docs/images/no-cluster.png)](docs/images/no-cluster.svg)

The `thopus` binary runs the same Crew and Task engine the operator runs,
one tick per call, against GitHub, GitLab, Gitea or Forgejo. `thopus init`
writes the model, `thopus scaffold` makes the repositories, `thopus agents`
writes the lead's playbook, the role subagents and `.mcp.json`, and the
session takes it from there. What it gives up next to a cluster (no
sandbox, no fence, no scheduler) is listed by `thopus status`. Get it from
the [latest release](https://github.com/JairJosafath/thopus/releases/latest)
(`thopus-<os>-<arch>` for Linux or macOS, with `SHA256SUMS`) or with
`go install github.com/JairJosafath/thopus/cmd/thopus@<tag>`.

## Quickstart

With Docker running, on Linux, macOS or WSL:

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh            # up; --status shows the work, --down removes it all
```

It creates a Kind cluster of its own, installs Agent Sandbox and the
release's chart from GHCR (the operator, the UI, Gitea and its CI runners;
the packages are public, no login), and gives the stand-in Agent a Brief, so
the whole loop runs with no model and no token: a plan, a scaffolded
repository, an issue, a change, CI, a review and a merge. Then it opens the
UI on <http://localhost:8080>. It needs about 4 CPUs and 8 GiB free, uses a
kubeconfig of its own, and downloads `kind`, `kubectl` and `helm` only when
they aren't on your `PATH`, checked against pinned checksums.
[docs/getting-started/quickstart.md](docs/getting-started/quickstart.md)
says what it did and what to look at.

Next:

- [docs/getting-started.md](docs/getting-started.md): the chart on a cluster
  of your own and the agents' token, then
  [your first app](docs/getting-started/first-app.md),
  [Briefs](docs/getting-started/briefs.md),
  [agents and models](docs/getting-started/agents.md) and
  [releases and deploys](docs/getting-started/deploys.md). [dist/chart/README.md](dist/chart/README.md) has every value.
- [docs/github.md](docs/github.md): the factory on your GitHub organization.
- [docs/adopt.md](docs/adopt.md): a Crew on a repository you already have.
- [docs/no-cluster.md](docs/no-cluster.md): no cluster, in Claude Code.

## Templates and Standards

The catalog is in [templates/](templates); each template is pinned by tag
([templates/versions.txt](templates/versions.txt)) and its CI comes for
Gitea Actions, GitHub Actions and GitLab CI.
[docs/templates.md](docs/templates.md) says what each one gives an app, and
[docs/template-authoring.md](docs/template-authoring.md) how to write your
own.

| Layer | Templates |
| --- | --- |
| **Standard**: the coding rules, checks and protected paths a Container follows, and keeps following | `go-standard`, `go-operator-standard`, `python-standard`, `ts-standard`, `aws-standard` (CDK Nag, backups, alarms) |
| **Framework**: the language and app skeleton | Go: `go-cli`, `go-kubebuilder` · Python: `python-fastapi`, `python-cli` · TypeScript: `react-vite`, `node-cli`, `vscode-extension` · AWS CDK: `aws-lambda-ts`, `aws-lambda-go`, `aws-lambda-py`, `aws-fargate-ts`, `aws-ec2-ts`, `aws-queue-ts`, `aws-schedule-ts`, `aws-event-ts`, `aws-static-site-ts` |
| **Deployment**: how it ships | `k8s-manifests` (Kubernetes via Argo CD), `gitea-release` (built artifacts on a tagged release, which CloudFormation and release targets ship) |
| **Connector**: how it reaches a DataStore | `postgres`, `dynamodb`, `rds` (Aurora Serverless v2) |
| **Compute** and **Domain** | `small` (resource sizing); `webshop-domain` (domain guides for agents) |

`hello*` are the end-to-end fixtures, and `factory-self` is the Standard
thopus develops itself under.

## Integrations

| Kind | Supported | Notes |
| --- | --- | --- |
| Git host | Gitea or Forgejo (in the chart, or your own), GitHub (github.com and Enterprise Server, token or GitHub App), GitLab (gitlab.com and self-managed) | [github.md](docs/github.md) |
| CI | Gitea Actions (runners in the chart), GitHub Actions, GitLab CI | written by each template |
| Agent harness | Claude Code; OpenAI Codex CLI (experimental); a scripted stand-in for demos and tests; an external agent such as a teammate's own Claude Code | [harness-authoring.md](docs/harness-authoring.md), [external-agents.md](docs/external-agents.md) |
| Models | Anthropic by default; OpenAI, Gemini or a model you host (Ollama, vLLM, LiteLLM) as named upstreams of the model proxy | [dist/chart/README.md](dist/chart/README.md) |
| Deploy targets | GitHub releases, GitLab releases, Argo CD, AWS CloudFormation (CDK) | [deploys.md](docs/getting-started/deploys.md) |
| Requests | issues on the Git host, Linear, Jira Cloud | [requests-linear.md](docs/requests-linear.md), [requests-jira.md](docs/requests-jira.md) |
| Alerts | Alertmanager, Sentry, any JSON webhook | [alerts.md](docs/alerts.md) |
| Chat | Matrix (an in-cluster homeserver or yours), Slack | [chat-slack.md](docs/chat-slack.md) |
| Test environments | a pod in the cluster; AWS EC2 Linux, GPU or Mac hosts; AWS Device Farm | [design.md](docs/design.md) |
| Observability | Prometheus metrics, a Grafana dashboard and alert rules from the chart | [monitoring.md](docs/monitoring.md) |

## Chat

A `Chat` gives a project a Matrix Space or private Slack channels, a room
per kind of work, where each item that needs a decision is a thread the bot
edits as it moves ([docs/chat-slack.md](docs/chat-slack.md),
[dist/chart/README.md](dist/chart/README.md#chat)):

| Room | Posts | You can |
| --- | --- | --- |
| `updates` | merges, releases, deploys and Brief rounds, batched per `digestMinutes` | read |
| `general` | answers | `status`, `brief <idea>`, `prompt <brief>: <text>`, `pause <brief>`, `resume <brief>`, `help` |
| `triage` | each triage decision; a parked issue's question as a thread | answer in the thread |
| `specs` | a thread per spec waiting for approval | `approve`, or `changes: <text>` |
| `reviews` | a thread per deploy or change waiting for you, and each review's verdict | `approve <version>` for a deploy; `approve`, or `changes: <text>`, for a change |
| `alerts` | failed deploys and Tasks, a red base, an unhealthy factory part | `retry` on a failed Container |

Chat enforces nothing: each command is one request the UI could make, sent
as you, so the cluster's RBAC decides.

## Security model: the fence

Quality and safety come from what the platform enforces, not from trusting
the agent ([design.md](docs/design.md#the-fence)):

- **No cluster credentials in a sandbox.** Agent pods hold no
  ServiceAccount token; a run's result leaves through the pod's
  termination message.
- **No model key in a sandbox.** The model proxy swaps the key in; the
  agent never sees it.
- **Egress is fenced.** A NetworkPolicy per project lets agent pods reach
  DNS, the project's Git host, the model proxy, its test environments and
  public HTTPS only, never private address ranges.
- **The Git host decides what lands.** An agent's credential writes to its
  Container's repository alone (a bot user on Gitea, a GitHub App token on
  GitHub); main takes no pushes; only the operator merges, and only the
  reviewed commit. CI files, agent guides and the Standard's protected paths
  change only with a person's approval. Every run has a deadline.
- **The CRDs are the truth.** The UI and chat enforce nothing: rules live in
  CEL, four admission policies and the operator, and chat commands run as
  you, under your RBAC.
- **Releases are signed.** Every image, the chart and the binaries'
  `SHA256SUMS` are signed keyless with cosign, and every image carries an
  SBOM ([SECURITY.md](SECURITY.md), [docs/openssf.md](docs/openssf.md)).

## How it compares

[docs/comparison.md](docs/comparison.md) puts thopus next to Warp's
software factory row by row. In short: pick thopus to run the factory
yourself, keep code and keys on your machines, build new software from a
model as well as maintain what exists, and cover the loop from triage to
monitoring; it also says where thopus is behind.

## Status

thopus is pre-1.0 and released often; the latest release is on the
[releases page](https://github.com/JairJosafath/thopus/releases/latest), and
[ROADMAP.md](ROADMAP.md) has the release train and what 1.0 means. The loop
runs end to end on Gitea, and every release runs it on a Kind cluster of
three nodes with one drained under a Task. Not yet proven against the real
services: a GitHub organization (#362), GitLab pipelines (#369), Slack,
Linear and Jira, a recorded Codex run, and a person's walk of the no-cluster
mode in Claude Code (#297). Tests run against fakes of each, and
[docs/comparison.md](docs/comparison.md#where-thopus-is-behind) keeps the list.

## Documentation

| Read | For |
| --- | --- |
| [docs/getting-started.md](docs/getting-started.md) and [its pages](docs/getting-started/) | installing the release, your first app, Briefs, agents, deploys, operations, troubleshooting |
| [docs/no-cluster.md](docs/no-cluster.md) | thopus in Claude Code, with no cluster |
| [docs/design.md](docs/design.md) | the spec: what the factory does and why |
| [docs/architecture.md](docs/architecture.md) | the code layers, the ports and where state lives |
| [docs/templates.md](docs/templates.md), [docs/template-authoring.md](docs/template-authoring.md) | the catalog, and writing your own template |
| [docs/github.md](docs/github.md), [docs/adopt.md](docs/adopt.md), [docs/external-agents.md](docs/external-agents.md) | GitHub, existing repositories, agents outside the cluster |
| [docs/alerts.md](docs/alerts.md), [docs/monitoring.md](docs/monitoring.md) | alerts from your apps, and watching the factory |
| [docs/chat-slack.md](docs/chat-slack.md), [docs/requests-linear.md](docs/requests-linear.md), [docs/requests-jira.md](docs/requests-jira.md) | Slack, Linear and Jira |
| [docs/harness-authoring.md](docs/harness-authoring.md) | adding an agent harness |
| [dist/chart/README.md](dist/chart/README.md), [ui/README.md](ui/README.md) | the Helm chart's values, and the UI |
| [docs/results.md](docs/results.md), [docs/results-v3.md](docs/results-v3.md), [docs/design-history.md](docs/design-history.md) | earlier results and the design as it grew |

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) takes you from an issue to a merged pull
request, and [AGENTS.md](AGENTS.md) holds the rules for people and agents
alike: the layering, the generated files and that the design doc is the
spec. `./dev setup --lite` downloads Go, Node and the other tools into
`.dev/` with no Docker and no cluster, and `make check` is the gate
([DEVELOPMENT.md](DEVELOPMENT.md)). Ask for something or report a problem
with an [issue form](https://github.com/JairJosafath/thopus/issues/new/choose);
a vulnerability goes to [SECURITY.md](SECURITY.md).
[GOVERNANCE.md](GOVERNANCE.md) says who decides what, and the
[Code of Conduct](CODE_OF_CONDUCT.md) applies everywhere.

thopus began as C4 Factory and keeps its history: most issue numbers in the
docs from before 2026-11 are from that project's private archive, so they
are not links.

## License

thopus is licensed under the [Apache License 2.0](LICENSE). The applications
it scaffolds are yours and carry the license their Project names
(`spec.license`), or none.
