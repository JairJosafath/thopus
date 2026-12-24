# thopus

[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge)](https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus)
[![Release](https://img.shields.io/github/v/release/JairJosafath/thopus)](https://github.com/JairJosafath/thopus/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**The open software factory you run yourself:** the open source
alternative to Warp's factory ([how they compare](docs/comparison.md)).

Describe the problem your
software solves and the Units that solve it; thopus scaffolds a ready-to-code
repository for every Unit from pinned templates, and Crews of AI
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
- **Runs on Kubernetes.** An operator installed from a Helm chart; a
  person's own agent can still fill a Crew's spot from outside the cluster
  ([external agents](docs/external-agents.md)).

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh   # a local Kind cluster where a token-free stand-in runs the whole loop
```

## Contents

[What it does](#what-it-does) ·
[How it works](#how-it-works) ·
[Where it runs](#where-it-runs) ·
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
| **Model** | The software is custom resources (`factory.thopus.io/v1beta1`): Project, Problem and Unit, plus the catalog and the work. kubectl, GitOps, the UI, chat and agents all write the same objects; CEL rules and admission policies guard them. | [design.md](docs/design.md) |
| **Plan from an idea** | A Problem takes an app idea in plain words; a planner Agent proposes its Units, a Crew per Unit and the first issues, and follow-up prompts or tracker items move it on. | [problems.md](docs/getting-started/problems.md) |
| **Scaffold once** | Each Unit gets a folder of its Problem's repository, or a repository of its own (`spec.layout`), rendered once from pinned template layers (Framework, Standard, Compute, Deployment, Connectors, Domains) into one commit with CI, a devcontainer and agent guides. Two layers writing one path fail the Unit. | [templates.md](docs/templates.md) |
| **Keep current** | Bumping a Standard's pinned ref opens an update pull request in every Unit on it, which merges once CI passes. | [scaffolding.md](docs/concepts/scaffolding.md#standards-keep-following) |
| **Adopt** | A repository you already have takes a Crew as it is, with its own check command and CI; every change waits for your approval until you say otherwise. | [adopt.md](docs/adopt.md) |
| **Build from issues** | A Crew names its Agents per role (triager, spec writer, implementer, reviewer, verifier). Ready issues become Tasks; each runs in a sandbox pod, rounds repeat until CI and the reviewer pass, and the operator merges. Approval rules say which changes wait for a person, by path, label and size. | [first-app.md](docs/getting-started/first-app.md) |
| **Release and deploy** | A Crew cuts releases on a cadence and publishes packages; DeployTargets ship them through GitHub or GitLab releases, Argo CD or AWS CloudFormation, with tiers and your approval. | [deploys.md](docs/getting-started/deploys.md) |
| **Monitor** | A degraded or failed deploy files a bug, and so does an alert from Alertmanager, Sentry or any tool that posts JSON. | [alerts.md](docs/alerts.md) |
| **Measure** | The UI's numbers (merged, time per stage, cost per Task), Prometheus metrics with a Grafana dashboard, Benchmarks that compare Agent setups with confidence intervals, and Scorers that judge finished work against your criteria. | [monitoring.md](docs/monitoring.md), [benchmarks.md](docs/guides/benchmarks.md) |
| **Test environments** | Runs and CI lease named environments: a pod in the cluster, an EC2 Linux, GPU or Mac host, or AWS Device Farm phones. | [test-environments.md](docs/guides/test-environments.md) |
| **See and steer** | A web UI (needs-you list, the loop, Problems and their Units, the work board, factory health), and a Matrix or Slack room per kind of work where each decision is a thread you answer. | [ui.md](docs/guides/ui.md), [matrix.md](docs/guides/matrix.md), [chat-slack.md](docs/chat-slack.md) |

## How it works

[![How thopus works: describe the model, scaffold once, one repository per Unit, then a Crew builds from issues through triage, spec, implement, CI, review, merge, release and monitor, inside the fence](docs/images/thopus-loop.png)](docs/images/thopus-loop.svg)

1. **Describe.** You, an agent or a Problem's planner write the model: a
   Problem and its Units. Each Unit picks a Framework, a Standard, a Compute
   and a Deployment from the catalog, and names the Connectors it uses, such
   as Postgres.
2. **Scaffold once.** The operator creates the repository, renders the
   templates and pushes one commit. After that it only reports; a
   Connector added later shows `Applied=False`.
3. **Build from issues.** A Crew polls its Unit's ready issues and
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
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: triager}         # sorts status/proposed issues
  specWriter: {name: implementer}  # writes specs for status/needs-spec issues
  specApproval: Person             # or Reviewer, for a factory nobody watches
  verifier: {name: reviewer}       # runs each change against its criteria
```

The design is in [docs/design.md](docs/design.md); where code goes is in
[docs/architecture.md](docs/architecture.md).

## Where it runs

[![What runs where: you write the model; in your cluster the operator, UI, chat bot and model proxy run in thopus-system, Gitea optionally in its own namespace, and each project's namespace holds the model, the agent sandboxes behind the fence and CI and test pods; outside are the Git host, model APIs, deploy targets and request and alert sources](docs/images/where-it-runs.png)](docs/images/where-it-runs.svg)

Agentic work is distributed work, and the cluster already does what it
needs: every agent run, CI job and test environment is a pod the scheduler
places on any node with room; capacity is slots per node
(`agentSandboxes.perNode`), so a node added adds agents; a run interrupted
by a drain resumes from its checkpoint; NetworkPolicies keep agents in. It
installs on Kubernetes 1.30 or later. One install is one cluster and one
trust domain; the chart's Gitea is a single pod on one volume
([what each part's loss costs](docs/operate/node-loss.md)).

## Quickstart

With Docker running, on Linux, macOS or WSL:

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh            # up; --status shows the work, --down removes it all
bash quickstart.sh --key      # the same with real agents, on a Claude token or API key
```

It creates a Kind cluster of its own, installs Agent Sandbox and the
release's chart from GHCR (the operator, the UI, Gitea and its CI runners;
the packages are public, no login), and gives the stand-in Agent a Problem, so
the whole loop runs with no model and no token: a plan, a scaffolded
repository, an issue, a change, CI, a review and a merge. It opens the UI on
<http://localhost:8080> and ends when the change is merged, with the time it
took. On GitHub's hosted runner (4 CPUs, 15 GiB) it went from the command
to a merged change in 3 minutes 53 seconds: the cluster at 45 s, the chart
at 2m25s, the plan at 3m06s
([the measured run](https://github.com/JairJosafath/thopus/actions/runs/48406822181),
thopus 0.33.1; the *Quickstart* workflow measures it again every week and for
each release, in its job summary). Your machine's time differs with its
CPUs, disk and network. With `--key` it asks for a Claude token or an
Anthropic API key and the chart's real agents do the same; the key goes to
the model proxy only, never into an agent's sandbox. It needs about 4 CPUs and 8 GiB free, uses a
kubeconfig of its own, and downloads `kind`, `kubectl` and `helm` only when
they aren't on your `PATH`, checked against pinned checksums.
[docs/getting-started/quickstart.md](docs/getting-started/quickstart.md)
says what it did and what to look at.

Next:

- [docs/getting-started.md](docs/getting-started.md): the chart on a cluster
  of your own and the agents' token, then
  [your first app](docs/getting-started/first-app.md),
  [Problems](docs/getting-started/problems.md),
  [agents and models](docs/guides/models.md) and
  [releases and deploys](docs/getting-started/deploys.md). [dist/chart/README.md](dist/chart/README.md) has every value.
- [docs/github.md](docs/github.md): the factory on your GitHub organization.
- [docs/adopt.md](docs/adopt.md): a Crew on a repository you already have.

## Templates and Standards

The catalog is in [templates/](templates); each template is pinned by tag
([templates/versions.txt](templates/versions.txt)) and its CI comes for
Gitea Actions, GitHub Actions and GitLab CI.
[docs/templates.md](docs/templates.md) says what each one gives an app, and
[docs/template-authoring.md](docs/template-authoring.md) how to write your
own.

| Layer | Templates |
| --- | --- |
| **Standard**: the coding rules, checks and protected paths a Unit follows, and keeps following | `go-standard`, `go-operator-standard`, `python-standard`, `ts-standard`, `aws-standard` (CDK Nag, backups, alarms) |
| **Framework**: the language and app skeleton | Go: `go-cli`, `go-kubebuilder` · Python: `python-fastapi`, `python-cli` · TypeScript: `react-vite`, `node-cli`, `vscode-extension` · AWS CDK: `aws-lambda-ts`, `aws-lambda-go`, `aws-lambda-py`, `aws-fargate-ts`, `aws-ec2-ts`, `aws-queue-ts`, `aws-schedule-ts`, `aws-event-ts`, `aws-static-site-ts` |
| **Deployment**: how it ships | `k8s-manifests` (Kubernetes via Argo CD), `gitea-release` (built artifacts on a tagged release, which CloudFormation and release targets ship) |
| **Connector**: how it reaches a data store | `postgres`, `dynamodb`, `rds` (Aurora Serverless v2) |
| **Compute** and **Domain** | `small` (resource sizing); `webshop-domain` (domain guides for agents) |

`hello*` are the end-to-end fixtures, and `factory-self` is the Standard
thopus develops itself under.

## Integrations

| Kind | Supported | Notes |
| --- | --- | --- |
| Git host | Gitea or Forgejo (in the chart, or your own), GitHub (github.com and Enterprise Server, token or GitHub App), GitLab (gitlab.com and self-managed) | [github.md](docs/github.md), [gitlab.md](docs/guides/gitlab.md) |
| CI | Gitea Actions (runners in the chart), GitHub Actions, GitLab CI | written by each template |
| Agent harness | Claude Code; OpenAI Codex CLI (experimental); a scripted stand-in for demos and tests; an external agent such as a teammate's own Claude Code | [external-agents.md](docs/external-agents.md) |
| Models | Anthropic by default; OpenAI, Gemini or a model you host (Ollama, vLLM, LiteLLM) as named upstreams of the model proxy | [models.md](docs/guides/models.md) |
| Deploy targets | GitHub releases, GitLab releases, Argo CD, AWS CloudFormation (CDK) | [deploys.md](docs/getting-started/deploys.md), [aws.md](docs/guides/aws.md) |
| Requests | issues on the Git host, Linear, Jira Cloud | [requests-linear.md](docs/requests-linear.md), [requests-jira.md](docs/requests-jira.md) |
| Alerts | Alertmanager, Sentry, any JSON webhook | [alerts.md](docs/alerts.md) |
| Chat | Matrix (an in-cluster homeserver or yours), Slack | [matrix.md](docs/guides/matrix.md), [chat-slack.md](docs/chat-slack.md) |
| Test environments | a pod in the cluster; AWS EC2 Linux, GPU or Mac hosts; AWS Device Farm | [test-environments.md](docs/guides/test-environments.md) |
| Observability | Prometheus metrics, a Grafana dashboard and alert rules from the chart | [monitoring.md](docs/monitoring.md) |

## Chat

A `Chat` gives a project a Matrix Space or private Slack channels, a room
per kind of work, where each item that needs a decision is a thread the bot
edits as it moves ([on Matrix](docs/guides/matrix.md),
[on Slack](docs/chat-slack.md)):

| Room | Posts | You can |
| --- | --- | --- |
| `updates` | merges, releases, deploys and Problem rounds, batched per `digestMinutes` | read |
| `general` | answers | `status`, `problem <idea>`, `prompt <problem>: <text>`, `pause <problem>`, `resume <problem>`, `help` |
| `triage` | each triage decision; a parked issue's question as a thread | answer in the thread |
| `specs` | a thread per spec waiting for approval | `approve`, or `changes: <text>` |
| `reviews` | a thread per deploy or change waiting for you, and each review's verdict | `approve <version>` for a deploy; `approve`, or `changes: <text>`, for a change |
| `alerts` | failed deploys and Tasks, a red base, an unhealthy factory part | `retry` on a failed Unit |

Chat enforces nothing: each command is one request the UI could make, sent
as you, so the cluster's RBAC decides.

## Security model: the fence

Quality and safety come from what the platform enforces, not from trusting
the agent ([The fence](docs/concepts/fence.md)):

- **No cluster credentials in a sandbox.** Agent pods hold no
  ServiceAccount token; a run's result leaves through the pod's
  termination message.
- **No model key in a sandbox.** The model proxy swaps the key in; the
  agent never sees it.
- **Egress is fenced.** A NetworkPolicy per project lets agent pods reach
  DNS, the project's Git host, the model proxy, its test environments and
  public HTTPS only, never private address ranges.
- **The Git host decides what lands.** An agent's credential writes to its
  Unit's repository alone (a bot user on Gitea, a GitHub App token on
  GitHub); main takes no pushes; only the operator merges, and only the
  reviewed commit. CI files and the Standard's other protected paths change
  only through a Standard change, which an agent reviews; agent guides only by
  a person or an update of the Standard. Every run has a deadline.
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
Linear and Jira, a recorded Codex run, and a person's walk of an external
Agent on a cluster (#371). Tests run against fakes of each, and
[docs/comparison.md](docs/comparison.md#where-thopus-is-behind) keeps the list.

## Documentation

**<https://jairjosafath.github.io/thopus/>** has the docs of the release you
run, with a version menu and search. Its sections are made of the guides
below, which you can read here too; the site opens with the first release that
publishes it.

| Section | Read |
| --- | --- |
| Get started | the [quickstart](docs/getting-started/quickstart.md), [set up with an AI agent](docs/getting-started/ai-agent.md), [your first Problem](docs/getting-started/problems.md), [your first app](docs/getting-started/first-app.md) |
| Install | [what you need](docs/install/requirements.md), [with Helm](docs/getting-started.md), [the model credential](docs/install/credentials.md), [for production](docs/getting-started/dedicated.md), [verify](docs/install/verify.md), [upgrade](docs/install/upgrade.md), [uninstall](docs/install/uninstall.md) |
| Concepts | [what thopus is](docs/concepts/what-is-thopus.md), [the model](docs/concepts/model.md), [scaffolding](docs/concepts/scaffolding.md), [Crews](docs/concepts/crews.md), [the fence](docs/concepts/fence.md), [releases](docs/concepts/releases.md), [glossary](docs/concepts/glossary.md), [how thopus compares](docs/comparison.md), and in the repository [the design](docs/design.md), the spec of what the factory does and why |
| Guides | [the UI](docs/guides/ui.md), [adopt a repository](docs/adopt.md), [releases](docs/getting-started/releases.md) and [deploys](docs/getting-started/deploys.md), [AWS](docs/guides/aws.md), [models](docs/guides/models.md), [test environments](docs/guides/test-environments.md), [benchmarks](docs/guides/benchmarks.md), [agents outside the cluster](docs/external-agents.md), [GitHub](docs/github.md), [GitLab](docs/guides/gitlab.md), [Linear](docs/requests-linear.md), [Jira](docs/requests-jira.md), [Matrix](docs/guides/matrix.md), [Slack](docs/chat-slack.md), [alerts](docs/alerts.md), [write a template](docs/template-authoring.md) |
| Operate | [sign-in](docs/operate/access.md), [Gitea's address](docs/operate/gitea.md), [backups](docs/operate/backup.md), [node loss](docs/operate/node-loss.md), [costs](docs/operate/cost.md), [monitoring](docs/monitoring.md) |
| Reference | [compatibility](docs/reference/compatibility.md), [the templates](docs/templates.md), [the chart's values](dist/chart/README.md), the commands [`thopus`](docs/reference/commands/thopus.md) and [`thopus-session`](docs/reference/commands/thopus-session.md), [the UI](ui/README.md) |
| Help | [troubleshooting](docs/getting-started/troubleshooting.md), [questions](docs/help/faq.md), [support](docs/help/support.md) |
| Contribute | [from an issue to a merge](CONTRIBUTING.md), [development environment](DEVELOPMENT.md), [architecture](docs/architecture.md), [write the docs](docs/site/README.md) |

Earlier results and the design as it grew: [docs/results.md](docs/results.md),
[docs/results-v3.md](docs/results-v3.md),
[docs/design-history.md](docs/design-history.md).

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
