# Project structure

Where things live. Read [../architecture.md](../architecture.md) for which way
dependencies may point.

```
cmd/main.go                        Manager entry (registers controllers, Session feature flags)
cmd/thopus-session/                     Session client CLI, run in devcontainers
cmd/thopus-agent/                       Task runner, run in agent sandboxes; its subcommand context asks a Problem's context a question for an agent (internal/contextcli, #807)
cmd/thopus-explorer/                Answers the UI's explorer: one question as JSON on stdin, one answer on stdout; ui/server.mjs runs it, in the UI image (#818)
cmd/thopus-env/                     thopus-env: runs an agent's commands in a leased test environment (run), and serves them there (serve); in the agent image
cmd/model-proxy/                   Model proxy: keeps the Claude token out of sandboxes, a second binary in the operator image
cmd/thopus-chat/                    thopus-chat: posts in each Chat's rooms (Matrix or Slack) and runs its people's commands as them, a third binary in the operator image
cmd/thopus/                         thopus, the client of an agent outside the cluster (docs/guides/external-agents.md): next, claim, heartbeat, release and done, also as thopus mcp's tools over stdio (mcp.go, #310); connect and disconnect, and the credential helper of its clones (connect.go, #962); wires the host adapters onto internal/outside (#268); thopus templates lists, installs and checks shared templates (templates.go, #816)
api/v1beta1/*_types.go             CRD schemas for every kind (+kubebuilder markers), the one version served and stored; the operator imports it
api/v1beta1/shared_types.go        Refs, Unit types, condition names and labels
api/*/zz_generated.*               Auto-generated (DO NOT EDIT)
internal/controller/*              Reconcilers: read resources, call rules, write status
internal/model/                    Pure business rules: choices, bundles, relationships, roll-up, staleness
internal/fenceprobe/                What the pods of the operator's check of the fence run (/manager fence-probe): one listens, two dial it (#778)
internal/scaffold/                 Pure rendering: layers, conflicts, devcontainer, identity, commit trailers; a Standard's update rendered and planned (standardplan.go), and the commit trailers that say which version its files are at (update.go)
internal/ports/                    The interfaces of the swappable parts, with fake/ (their fakes) and contract/ (the suites each adapter passes)
internal/adapters/gitea/           The Gitea adapter: the Git host ports over REST (+ go-git through adapters/git)
internal/adapters/packages/        What the host adapters share of publishing a release's packages: npm tarballs, wheels and sdists read and sent to an npm registry and a Python index
internal/adapters/linear/          The Linear adapter: request intake (ports.IssueTracker) over Linear's GraphQL API, for one team and one label; lineartest/ is its fake Linear
internal/adapters/jira/            The Jira Cloud adapter: request intake (ports.IssueTracker) over the REST API version 3, for one project and one label; jiratest/ is its fake Jira Cloud
internal/adapters/matrix/          The Matrix adapter: the ChatHost port over the client-server API; matrixtest/ is its fake homeserver, and make test-synapse runs it on a real one
internal/adapters/slack/           The Slack adapter: the ChatHost port over the Web API and Socket Mode; slacktest/ is its fake workspace
internal/adapters/hosttest/        What the adapters' TestErrorsAreShort tests share: a host that fails, and what an error may repeat of its answer
internal/adapters/sitting/         What the adapters' TestSitting tests share: they call a real host, and run only when a manual sitting (hack/manual/, through hack/lib/manual-go.sh) names one
internal/adapters/github/          The GitHub adapter: the release copy, a Problem's requests, a GitHub App's tokens, and the Git host ports as docs/plans/done/github-host.md adds them (GitHost, Issues, AgentAccess, CI, Events and the Registry, so far); githubtest/ is its fake GitHub, REST and Git over HTTP
internal/adapters/gitlab/          The GitLab adapter: the Git host ports, GitLab CI, the registries, and the gitlab member of the Deployer; gitlabtest/ is its fake GitLab
internal/adapters/argocd/          The argoCD member of the Deployer: one Argo CD Application per Unit
internal/adapters/cloudformation/  The cloudFormation member of the Deployer: a CDK assembly shipped as CloudFormation stacks
internal/adapters/sharedlist/      Reads a list of shared templates from its https address, for the thopus binary and the operator (#816)
internal/adapters/git/             Plain Git over HTTPS with go-git, which the host adapters and template fetches share
internal/adapters/localenv/        The local TestEnvironment provider: a fenced pod per lease, with client-go
internal/adapters/awsenv/          The aws TestEnvironment provider: a fenced EC2 machine per lease (a Mac's on a kept host; one that runs a CI job in ci.go), and the deviceFarm one's test runs, with the AWS SDK
internal/taskfacts/                What the factory's numbers read of a Task: the one mapping from the API's Task to model.TaskMetricFacts, for the operator's metrics and thopus-session report
internal/modelfacts/               What the scaffold works out of the objects a caller read: resolve, layers, render, license and the one branch rule, for the Unit reconciler (#268); the story as a plan's objects and back, for the Problem reconciler (story.go, #293); no controller-runtime, no client-go
internal/templatelist/              The list of shared templates: its format, the entries an install makes, what a person accepts of them, and what a project uses (#816)
internal/outside/                  The thopus binary's client on ports: the Crews, Units and GitProviders read from what kubectl get -o yaml printed, the one host the credential goes to, and the operator's offers to the account listed and answered (#310, #311); a person's connections and their file, the plan's check and the claimed clone (#962); no controller-runtime, no client-go, no adapter
internal/engine/                   The operator's Crew and Task loops, on the ports (#332): the Crew tick on ports.TaskStore, the operator's adapter in internal/controller/crew_tasks.go (#332), and the Task tick on ports.Workers too, the operator's Sandboxes in internal/controller/task_workers.go and the Task reconcile on the tick in internal/controller/task_tick.go, a turn's offer, end and restart, a run suspended, resumed or paused in place, and the round's pull request, its checks run again, a failure, an approved change's branch updated with main and its merge, through the operator's host in internal/controller/task_host.go, the merge's operator-only parts in internal/controller/task_merge.go (engine.Merger), a Task's own ends, the Standard change and a pull request put up for a person, the filing of a proposal in internal/controller/task_change.go (engine.Proposer), and a wait, every step the engine's, what each says in the status the reconciler's after the tick, and the Plan, Triage and Score Tasks' reconciles on the same tick in internal/controller/task_kinds.go, what their runs decide kept through TaskInput.Outcome (#336); no Kubernetes, no API types, no net/http
internal/ontology/                 The ontology engine: a library on its own that reads a Problem's context as one graph and answers questions about it; every layer, kind, field and check is in schema.go (ontology.md, #807); internal/model/context_reading.go is the operator's use of it, context_slice.go what a Unit's agents get; plan.go and proposal.go work out a change, page.go edits a file's text (#808)
internal/contextcli/               The subcommand context, for each program that offers it: a question about a Problem's context answered as text (ontology.md, #807); the program's name and the folder it may read are parameters (#962)
internal/method/                   The operator's work order to an external Agent (#308): its text, rendered from the model
internal/explorer/                 What the UI's explorer asks of a Problem's status.context, answered by internal/ontology (#818)
internal/drawing/                  Strict diagrams (#811, docs/notations): the page, its checks, SVG and the seal; layout/, table/ and icons/ are shared, c4/, erd/, bpmn/, uml/, dmn/, register/, kubernetes/ and aws/ are one notation each, easy/ is the plain view, logos/ the products' logos, view/ goes from an ontology to every diagram, example/ is the deposit example
internal/sessionclient/            The Session client's logic: register, heartbeat, delete
internal/chatbot/                  thopus-chat's logic: news to threads, posts and the updates digest; commands sent impersonating the person; its state ConfigMap
internal/agentrunner/              The Task runner's logic: clone, run the agent, check, push, report; expert.go looks a question up with two sessions, and pages.go opens its sources (#810)
internal/prover/                   Runs the commands of a proof: for hack/prove in a container, for thopus-agent in its sandbox as another user (#814)
internal/modelproxy/               The model proxy's handler: drop the client's credential, add the Secret's, forward unbuffered; the list of model servers, and which addresses they may have
internal/oci/                      Images in OCI registries: push a layout archive as a stream, resolve a tag, copy by digest
internal/oci/ocitest/              Test archives: the OCI layout tar of a two-platform index with an attestation
internal/buildinfo/                What a build stamps into the binary: the release Version (-ldflags -X)
features/src/thopus-session/            The thopus-session devcontainer feature, embedded by the operator
config/crd/bases/*                 Generated CRDs (DO NOT EDIT)
config/rbac/role.yaml              Generated RBAC (DO NOT EDIT)
config/policy/                     ValidatingAdmissionPolicies: Project name equals namespace; a Chat's people name only themselves; the chat annotations are a person's own; `settings_*.yaml` bound the UI's settings grant, and say who changes an approval rule
config/chat/                       thopus-chat's ServiceAccount and RBAC (reads, its ConfigMap, impersonate), by hand: no markers
config/gitea/                      Gitea for the test environment
config/samples/                    The samples: webshop/, first-app/, problem/, adopt/ and the GitHub and GitLab overlays (edit these)
config/runner/                     The Gitea CI runner for Unit repositories
config/ui/                         The UI's Deployment and RBAC: reads, and the Problem writes
config/metrics-server/             metrics-server for Kind (CPU and memory for the UI and kubectl top)
config/agent-sandbox/              Agent Sandbox for Kind, without leader election
config/argocd/, prometheus/        Argo CD for Kind, and the ServiceMonitor
config/default/, manager/          The kustomization `make deploy` applies, and the operator's Deployment
config/model-proxy/, network-policy/The model proxy's Deployment, and the NetworkPolicies
dist/chart/                        The Helm chart: generated by `make chart` (its CRDs and manager role by `make manifests` too), except templates/ui/, templates/gitprovider/, templates/catalog/, templates/chat/, templates/profile/, files/, templates/manager/manager.yaml and values.yaml
deploy/dedicated/                  What a user runs against their own cluster for one team in production: the chart's profile (values.yaml), a customer's example values, and install.sh, the install and upgrade, which asks for what the file lacks and prints the setup link, and uninstall.sh (#938), each with its shell test; backup.sh and restore.sh of any install (#615), with lib.sh, which they share, and backup_test.sh (docs/getting-started/dedicated.md)
templates/<name>/                  Template repositories, pushed and tagged into Gitea by the seed job
templates/versions.txt             The tag each template is released at
hack/testenv.mk                    Make targets for the Kind test environment
hack/dev/                          The project shell's environment and zsh setup, for ./dev
hack/seed/                         The seed job image and manifests; push-templates.sh, which pushes the templates as tags of one repository, project-catalog.sh, which applies the catalog of catalog.projects, and starter.sh, which sets up one project made in the UI
hack/session/                      The Session client image and the test Session pod
hack/toolchain-base/               The minimal toolchain (Node, uv, bash, git, make) for the e2e hello-world Unit and Python
hack/toolchain-go/                 The Go, Node and uv toolchain, with a warm Go build cache and the kubebuilder operator tools, for Go, TypeScript and Python Units
hack/runner/, hack/agent/          The CI runner and agent images, built on the toolchain
hack/check-images.sh               Release's check of the images it built, on each platform, before it publishes them
hack/env-browser/                  The browser test environment's image: Playwright's, with a virtual display
hack/env-android/                  The android test environment's image: the Android SDK, an emulator and its AVD, JDK 17, and android-emulator, which boots it
hack/env-godot/                    The godot test environment's image: the Godot engine, its renderers' libraries and a virtual display
hack/gh-runner/                    Self-hosted GitHub Actions runners for this repository (make gh-runner RUNNERS=N)
hack/render/                       Renders templates locally, the way the operator scaffolds
hack/prove/                        Proves a draft template: it renders, builds, passes its check, and fails it for planted mistakes (#814)
shared-templates/                  The public list of shared templates (list.yaml), and the command that proves its entries (#816)
hack/parts/                        Says for each part of a plan what is installed, missing and to be made (#814)
hack/baseline/                     Runs the planner on the same eleven ideas and scores the plans, to compare one step with the next (#820); its README.md, ideas and saved results
hack/reader/                       Has the planning round's fresh reader read examples with known mistakes and counts what it finds (#809); its README.md, examples and saved results
hack/on-github.sh                  What the jobs of the On GitHub workflow do between a rendered workflow's own steps (docs/dev/testenv.md)
hack/cut-release.sh                What the workflow Cut a release checks and does: the owner's button that tags main and starts Release (docs/dev/releases.md)
hack/release-to-test.sh            Which published release On GitHub and Quickstart ask for, on a release's bump too (docs/dev/releases.md)
hack/job-action/                   Makes a job of a rendered GitHub workflow an action, so GitHub's runner runs the file's own steps
hack/github-standin/               The fake GitHub of the adapter's tests as an Enterprise Server for one job, so a release run makes no release
hack/gta/                          The Go packages a change affects, selected by digitalocean/gta: what make test and make check test, vet and lint
hack/synapse-local.sh, hack/synapse/  The throwaway Synapses of make test-synapse, and the pins of their Python packages
hack/real-model.sh                 The pinned Ollama, model and Claude Code of make test-real-model
hack/check.sh                      make check's steps, each run only when the change can have broken it, and the block that says what ran
test/chart/                        The chart against envtest: its upgrade-only hooks (make test)
test/gitea/                        The chart's Gitea against a local Gitea and a fake OpenID Connect issuer: its single sign-on (make test-gitea)
test/realmodel/                    thopus-agent with the real, pinned Claude Code on a real model that Ollama serves (make test-real-model, #601), and the tests of what it judges a run by (make test)
docs/examples/webshop/             The docs' example, its ontology in context/, and its test, which reads it with the engine and holds the diagrams and the UI's data on the pages to it (#867)
test/experts/                      A trial of the experts on a real model and the real web, for a person (its README.md, #810); make test holds its questions and its judging
test/compat/                       The compatibility guard: each served version against the last release's CRDs in baseline/ (make test)
test/crds/                         Pinned third-party CRDs for envtest (Agent Sandbox, Argo CD)
test/invalid/                      YAML that validation must refuse
test/e2e/                          End-to-end tests against the Kind cluster (make e2e)
test/e2e/testdata/apps/            The e2e fixture project: one hello-world Unit, Agents and Tasks
test/e2e/standin/                  The guard that keeps the e2e fixture's Agents on the stand-in (runs in make test)
ui/                                The UI: React, and a proxy that passes reads and a short list of writes
docs/                              Design, architecture, guides and plans
docs/screenshots/                  Evidence as text, and the few pictures that an open plan shows; a new picture goes in its pull request (docs/dev/evidence.md)
docs/guides/                       Task guides of the docs site; docs/getting-started/ has the first steps, the production install and the day to day
docs/images/logo/                  The logo: every file to download, and logo.yaml, the one source they and the banners, the favicons and the mark in the UI are made from (its README.md, #879)
docs/site/                         The program that builds the docs site: a Go module of its own, which make doesn't reach (its README.md)
docs/site/nav/                     The site's navigation, which gives every guide its place
Makefile                           Build, test, cluster and deploy commands
dev                                The development environment in .dev/ (docs/dev/development.md)
PROJECT                            Kubebuilder metadata, auto-generated (DO NOT EDIT)
```

The project uses the **single-group layout**: one group, `factory`, with domain
`thopus.io`. Do not convert it to multi-group.
