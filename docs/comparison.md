# thopus next to Warp's software factory

How thopus differs from Warp's hosted software factory, what each has and lacks,
with a source for every claim. For what thopus is by itself, read
[What thopus is](concepts/what-is-thopus.md).

Last checked: 2026-12-09 (#609), both columns: thopus's against main at
9b2ad09, each cell with the file or page on main it comes from, and Warp's
from the pages under [Sources](#sources), read that day. What it says of
Teams in thopus's column is from 2026-12-23. Recheck at each
minor release ([ROADMAP.md](../ROADMAP.md)). A cell about Warp says only
what Warp's own pages, or the coverage linked under Sources, say; a cell
about thopus names its source on main.

## What a software factory is

The term now means an automated development loop: agents carry a change
through triage, spec, implementation, review, verification, shipping and
monitoring, and a person steps in only where a person should decide. Warp's
chief executive describes the path there as "agents in the cloud, then agents
in the cloud on a timer, then a full loop".

thopus runs that loop, and one stage before it: it builds the repositories
themselves from a model of the software and pinned templates, and keeps them
current. [What is thopus](concepts/what-is-thopus.md) explains it from the
start, [README.md](../README.md#how-it-works) draws the loop, and
[design.md](design.md) is the specification.

## The short answer

- **Pick thopus** when the code, the model credentials and the agents must
  stay on machines you run, when you want to read and change every part of
  the factory, or when you are starting new software and want it scaffolded
  to a standard and kept there.
- **Pick Warp** when your code is on GitHub, you want a first agent pull
  request this afternoon without running a cluster, and a hosted service is
  fine, or an Enterprise plan for agents on your own machines.

## Side by side

| | thopus | Warp (Oz, `oz-for-oss`, Warp Factories) |
| --- | --- | --- |
| What it is | a Kubernetes operator, a web UI with a home for each role (the idea owner, the approver, the operator) and a Helm chart you install; it runs on Kubernetes only since the no-cluster mode was removed (#545) ([design.md](design.md#the-ui-areas-and-object-pages), [plans/done/no-cluster.md](plans/done/no-cluster.md)) | a hosted agent platform (Oz), GitHub Actions workflows that call it (`oz-for-oss`), and a managed factory on top (Warp Factories) |
| Source | all of it in this repository, under the Apache License 2.0 ([LICENSE](../LICENSE)) | the Warp client is open source under the AGPL; the factory's workflows (`oz-for-oss`) and skills are public; Oz and Warp Factories are a service |
| Availability | install the release ([releases](https://github.com/JairJosafath/thopus/releases/latest), [quickstart.md](getting-started/quickstart.md)) | Oz: every Warp user, free or paid. Warp Factories: closed beta with early access on request, as reported in August; its pricing page now lists plans from Free to Enterprise |
| Where agents run | in sandboxes on your Kubernetes cluster ([Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox)): each run is a pod, which the scheduler places on any node with room; or outside it, where an Agent with `harness: external` (a teammate's own agent, a cloud session, a person) takes the Task through the Git host, not yet walked on a real cluster (#371) ([design.md](design.md#agents-and-tasks), [external-agents.md](external-agents.md)) | in Warp-hosted cloud environments (Docker containers), or self-hosted: on the pricing page, cloud agents on your own infrastructure, Docker or Kubernetes, are an Enterprise feature; the workflow steps run on GitHub's runners |
| Where the model key lives | in a Secret only the model proxy reads; it never enters a sandbox, and the proxy gives each upstream only its own key ([design.md](design.md#the-fence)) | a `WARP_API_KEY` secret in the repository; zero-data-retention agreements with the model providers for Warp's own inference; your own model keys stored on your device for small teams, or your own model through Bedrock or Vertex AI on Enterprise |
| Git host | GitHub: an organization on github.com or a GitHub Enterprise Server, CI on GitHub Actions ([github.md](github.md)); or the Gitea the chart installs, or GitLab (`GitProvider` is `gitea`, `gitlab` or `github`, [gitprovider_types.go](../api/v1beta1/gitprovider_types.go)). **The run against a real GitHub organization is still to come (#362)** | GitHub |
| Loop: triage, spec, implement, review | yes, each an Agent a Crew names ([crew_types.go](../api/v1beta1/crew_types.go)) | yes, each a label-triggered job |
| Loop: verify | a verifier Agent runs the change against each acceptance criterion before the merge; with none, the reviewer's approval merges ([crew_types.go](../api/v1beta1/crew_types.go)) | listed as a stage of Warp Factories; the GitHub guide suggests checking the change against its specs before review |
| Loop: ship | releases, and deploys through GitHub or GitLab releases, CloudFormation or Argo CD, with your approval ([deploys.md](getting-started/deploys.md)) | named as a stage by Warp's chief executive; not described in the public workflows |
| Loop: monitor | a failed or degraded deploy files a bug, and so does an alert from Alertmanager, Sentry or any tool that posts JSON, counted on its issue when it fires again and folded past a daily limit ([alerts.md](alerts.md)) | listed as a stage of Warp Factories; the guide watches runs in the Oz web app |
| Who merges | the factory, once CI, the reviewer and the verifier pass; a person approves specs and deploys, and the changes a Crew's `approval` rules hold for one: by path, label and size, with documentation on CI alone if you say so. The triager labels an issue `risk/high` for those rules, and the reviewer can hold a change for you that no rule names, never let one past a rule; the approver decides each in the UI's *Decisions* ([plans/done/approval-rules.md](plans/done/approval-rules.md)) | a person merges each pull request in the documented workflow ("the human makes the final call"); Warp's chief executive describes setup as choosing where people check in |
| New software | a Problem's idea in plain words: a planner Agent sizes the solution to it (one Unit for a one-line idea, several with Domains and Crews for a webshop), takes your preferences, and splits, merges and moves Units as the idea grows; or a Problem and its Units written by hand. The operator scaffolds each Unit from pinned templates, with CI, a devcontainer and agent guides; Units of one stack may share a repository, each in a folder (`spec.layout`: `monorepo` by default, or `multirepo`) ([design.md](design.md#problems-an-idea-in-plain-words), [plans/done/ontology.md](plans/done/ontology.md)) | starts from a GitHub repository that exists |
| Existing software | `spec.adopt` takes over a repository as it is, with no template: its own check command and CI, `thopus-session adopt` to propose the model, and a page that walks it ([adopt.md](adopt.md)), on GitHub in place or on the factory's own Git host | built for it, on GitHub in place |
| Keeping repositories to a standard | Standards: a version bump arrives in every Unit as a pull request the operator opens and merges ([design.md](design.md#standards-and-the-catalog)) | skills shared across repositories |
| Agent harness | Claude Code and OpenAI's Codex CLI, picked per Agent on one image, with an approach per role (`default`, or `lean`, which narrows Claude Code's tools and context to the role); a scripted stand-in for demos and tests; and `external`, an agent the factory doesn't run. A Benchmark compares harnesses, approaches and models on the same goals ([agent_types.go](../api/v1beta1/agent_types.go), [plans/done/harness-choice.md](plans/done/harness-choice.md)). **Codex is experimental until a real run is recorded; OpenCode and the Gemini CLI: not yet** | Warp Agent, Claude Code, Codex: "any agent or harness" |
| Models | Claude's and OpenAI's, and a model you host (Ollama, vLLM, LiteLLM) as an upstream of the model proxy; no key enters a sandbox whatever the vendor, and a cost is worked out from tokens where you give a model a price ([models](guides/models.md), [plans/harnesses.md](plans/harnesses.md)) | any, per Warp, open-weight ones included; the Warp Agent routes tasks across models |
| The fence | no service account token and no model key in the sandbox, egress limited by NetworkPolicy, protected paths the agent's credential can't change, issue text handled as data ([design.md](design.md#the-fence)) | isolated cloud sandboxes |
| Requests come from | Gitea issues, GitHub issues, Linear and Jira items for a Problem ([Linear](requests-linear.md), [Jira](requests-jira.md)), a Matrix room or a Slack channel. **Teams: decided against for now** (2026-12-23), for the reason under *Chat* ([plans/teams.md](plans/teams.md)); reopened when Teams' socket mode leaves preview | GitHub (labels, comments, `@warp-agent`), Slack and Linear, schedules, CI and webhooks; Warp's chief executive also names Jira and Teams |
| Chat | Matrix or [Slack](chat-slack.md): a room per kind of work, a thread per decision (a Chat's host is `matrix` or `slack`, [chat_types.go](../api/v1beta1/chat_types.go)). **Teams: decided against for now** (2026-12-23): the way in Microsoft supports for production needs a public HTTPS endpoint, which would be the first path from the internet into `thopus-chat`, a process that acts as people. Reopened when Teams' socket mode, which needs no public address, leaves preview ([plans/teams.md](plans/teams.md)) | Slack; a Warp post of 2026-10-07 is titled as bringing Factories to Microsoft Teams |
| Work on a timer | a Crew's `schedules`: a cron expression and a goal file an issue the loop works ([plans/done/crew-schedules.md](plans/done/crew-schedules.md)) | yes: `oz schedule --cron`, or in the web app |
| Numbers | the operator's *Cost & performance* in the UI: merged, share with no person's code, time per stage, cost per merged Task by size, Agent and model; the same as Prometheus series, with a Grafana dashboard and alerts the chart installs ([monitoring.md](monitoring.md)) | cost, throughput and code quality in the factory app |
| Comparing configurations | Benchmarks run the same goals under two to four Agent setups and report each one's approval rate, rounds, minutes, cost and tokens with a 95% interval; Scorers judge finished work against criteria you write ([design.md](design.md#measuring-the-factory)) | evaluation and benchmark tools in Warp Factories; Oz's page links Benchmarks and Scorers |
| First run | one command (`quickstart.sh` from the release) to a local Kind cluster where a token-free stand-in runs the whole loop; real agents and your own cluster take the guide ([quickstart.md](getting-started/quickstart.md)) | `oz agent run` from the Warp client; the GitHub factory takes three workflow files and an API key |
| Price | the software is free of charge; you pay your cluster and your model use ([LICENSE](../LICENSE)) | usage-based, AI use and compute; plans from Free ($0) and Build ($20 a month) to Business ($50 a seat) and Enterprise; up to $10,000 of credits were reported for early access |

## Where thopus is behind

Each has an issue under #46, and the order is in
[plans/open-source-launch.md](plans/open-source-launch.md):

1. GitHub is built (#57) and passes its contracts on a fake GitHub, but no
   one has run it against a real organization yet (#362).
2. Beyond Claude Code it runs only Codex, and that one experimental until a
   real run is recorded; OpenCode and the Gemini CLI wait for theirs
   ([plans/harnesses.md](plans/harnesses.md), steps 6 and 7; #58 closed with
   them left to a person's recording).
3. The one-command first run is a local demo, not yet your own code.
4. Requests and chat reach it from fewer places: Slack, Linear and Jira are
   in (#61), and none of the three is yet checked against the real service
   (#227, #254, #368, #370). Teams is decided against for now
   ([plans/teams.md](plans/teams.md)).
5. It publishes no numbers about itself (#66). Warp runs its open-source
   repository with its own factory in public and quotes the share of pull
   requests its agents write.

## Where thopus leads

1. **It is yours.** Every part, the agents' sandboxes, the orchestration
   and the Git host included, runs where you install it, on any plan,
   because there is no plan; and the code that decides what an agent may
   do is in this repository to read.
2. **The fence is part of the design,** not a setting: what an agent can
   reach, change and spend is enforced by the cluster
   ([design.md](design.md#the-fence)).
3. **It builds, not only maintains.** A model and a catalog of templates
   give repositories that pass their own checks on the first commit, and
   Standards keep every one of them current.
4. **It merges.** The default is a change that lands with no person once
   the checks, the reviewer and the verifier agree, with honest evidence
   rules for what agents report.
5. **It measures with intervals.** A Benchmark says "no clear difference"
   when the data doesn't separate two setups.

## What we couldn't verify

- Whether Warp's orchestration itself can be self-hosted. The pricing page
  offers self-hosted cloud agents, on Docker or Kubernetes, on Enterprise;
  we found no way to run Oz's control plane yourself.
- Warp Factories' features beyond its pages: we have not used it. Posts
  titled as bringing Factories to Microsoft Teams and Azure DevOps
  (2026-10-07), as defining factories as code (2026-12-02) and as scoring
  a factory with an LLM judge (2026-12-08) are on Warp's blog; we read their
  titles only, so the table claims nothing from them but the Teams title.
- The pricing page's monthly and yearly prices: the page shows two sets
  without saying which is which.

A correction is welcome as an issue, with the source.

## Sources

Read on 2026-12-09:

- Warp, [Introducing Oz: the orchestration platform for cloud agents](https://www.warp.dev/blog/oz-orchestration-platform-cloud-agents) (2026-02-10)
- Warp's documentation, [Set up your software factory](https://docs.warp.dev/guides/agent-workflows/set-up-a-software-factory/)
- Warp, [Warp is now open-source](https://www.warp.dev/blog/warp-is-now-open-source) (2026-04-28)
- Warp, [Oz](https://www.warp.dev/oz) and [pricing](https://www.warp.dev/pricing)
- It's FOSS, [Warp Factories launched](https://itsfoss.com/news/warp-factories-launched/) (2026-08-20)
- swyx, [Warp CEO Zach Lloyd on why software factories are the next phase of coding](https://swyx.substack.com/p/software-factories) (2026-07-01)
