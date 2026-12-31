# thopus: Design

The spec: what the factory is and does. How it got here, with each step's date
and reasons, is [design-history.md](dev/design-history.md); the plans in
[plans/done/](plans/done/) hold every decision's why. Where this says
*decided, not built*, the issue named builds it.

![How thopus works, from left to right. You ask for an app that checks the facts in a YouTube video. In your Kubernetes cluster the planner maps it and writes issues with checklists. An implementer builds an issue, and a reviewer judges the change. thopus merges it and releases it. What breaks comes back as a proposed issue, which waits until you or a triager accept it.](drawings/the-loop.svg)

## Purpose

thopus turns an idea into working repositories by first stating it as a
Problem and the Units that solve it. The model lives in Kubernetes custom
resources, a kubebuilder operator acts on it, agents build the apps from
issues, and a UI shows it on top. It runs on Kubernetes to be a distributed solution
for agentic work: many agents, each in a sandbox of its own, building at
once ([Why Kubernetes](#why-kubernetes)).

- **The CRDs are the truth.** Anything can write them: kubectl, GitOps, a
  Problem's planner or the UI. The UI and the Session client enforce nothing;
  the rules live in the CRD schemas (CEL), the admission policy and the
  operator.
- **A thin factory.** Open-source tools do the real work: each framework's
  tooling, the Git host's CI, the tool that owns each deploy target.
- **Quality comes from what the platform enforces,** not from trusting the
  agent: the fence, protected files, required checks and a reviewer.
- **Humans and agents are equal,** both in devcontainers, both Sessions.
- **What can be configured is configured.** A choice that depends on where or
  how a user runs the factory (a registry, a scope, an index, a provider) is
  a setting whose default works on the chart's in-cluster Gitea; the design
  never fixes it for the user ([AGENTS.md](../AGENTS.md), "What can be
  configured is configured").

| Topic | Rule |
| --- | --- |
| Scope | One Project per namespace; no references across namespaces, reuse is by copying. |
| Model | A Problem and its Units. A Unit names the Connectors and the other Units it uses; nothing else is modelled. |
| Unit | An application in a repository: at the root of its own, a new one or an existing one it adopts with `spec.adopt`, or in a folder of a repository it shares with Units of its Problem that have the same stack (#270). |
| Unit type | `static-site`, `service`, `job`, `worker`, `mobile-app`, `cli`, `extension`, `operator`, `function`. The operator never branches on a type; a test keeps it so. |
| Catalog | Framework, Standard, Compute, Deployment, Connector and Domain entries per namespace, each a template repository at a pinned tag or commit, never a branch. A Bundle names one Framework, Standard, Compute and Deployment as a team's choice; a Unit or the planner names it instead of the four, the operator expands it until the scaffold and pins it there, and `status.bundle` says what it expanded to ([plans/done/catalog-bundles.md](plans/done/catalog-bundles.md), #1092). |
| Scaffolding | Once, at creation. Afterwards only the Standard's files and the AWS operations block follow, through pull requests the operator opens and merges. |
| Shipping | CI builds with no deploy credential; the operator hands each release to the tool that owns the target. Monitoring the apps is left to existing tools, whose alerts file bugs. |
| Where it runs | One Kubernetes cluster per install, of any number of nodes. Kind on one machine is the test rig and a way to try it, never the purpose ([Why Kubernetes](#why-kubernetes)). thopus runs on Kubernetes only: the mode that ran it from a Claude Code session with no cluster was removed (#545). A person's own agent can still fill a Crew's spot from outside the cluster ([Agents outside the cluster](#agents-outside-the-cluster)). |

### Why Kubernetes

thopus runs on Kubernetes because agentic work is distributed work: many
agents, each in a sandbox of its own, building at once. The cluster already
does what that needs.

- **Every run is a pod.** An agent's run is a sandboxed pod, and so are a
  project's CI jobs and its local test environments. The scheduler places
  each on any node with room; the operator never picks a node.
- **One truth.** The model is custom resources in the cluster's API. Every
  client reads and writes the same objects, and the operator reconciles
  them.
- **The cluster enforces the fence.** NetworkPolicies, on a network plugin
  that enforces them, and pods that hold no ServiceAccount token keep an
  agent in ([The fence](#the-fence)).
- **A run outlives its pod.** A run that a node shutdown or an eviction
  interrupts resumes in place from its checkpoint, where the checkpoint's
  volume can attach: the volume is the sandbox's own, of the cluster's
  default StorageClass unless set, so on node-local storage a run whose node
  is gone can't resume on another ([Agents and Tasks](#agents-and-tasks), "A run
  continues from a checkpoint"). On more than one node, Verify Release's
  multinode check drains a node under a running Task, which must say its
  run was interrupted and go on to the app's release
  ([.github/workflows/verify-release.yml](../.github/workflows/verify-release.yml), #125).
- **Capacity follows the nodes.** How many agents work at once is a setting
  per node (the operator's `--agent-sandboxes-per-node`: 2 in the chart),
  counted over the nodes an agent sandbox may run on: ready, not cordoned,
  matching the install's sandbox placement and tolerating its taints. A node
  added adds slots, a node lost takes its own away; `--max-agent-sandboxes`
  caps the sum (none in the chart; the binary alone, with neither flag, runs
  1). Where sandboxes run is a setting too: the install's placement
  (`--sandbox-placement`: nodeSelector, tolerations, affinity,
  runtimeClassName), which an Agent's own fields replace one by one, so
  agents can keep to a node pool, spot nodes or a sandboxed runtime class,
  away from the Git host (#123). The one-node Kind rig and the quickstart
  run four at most, with workspaces in memory, by their own settings.
- **It installs from a chart,** on a Kubernetes 1.30 or later cluster
  ([Distribution and issues](#distribution-and-issues)).

A Kind cluster on one machine is how thopus is tested ([Test tiers](#test-tiers))
and the quickest way to try it. It is not what thopus is for.

One install is one cluster and one trust domain. The design claims no
multi-cluster and no high availability of the Git host the chart brings.
The test rig has one node, and parts of the factory still assume one; they
are open points, each with its issue
([Out of scope and open points](#out-of-scope-and-open-points)).

## The model

Every kind is namespaced and served at `factory.thopus.io/v1beta1` alone, the
version users write (Compatibility). Every child names its parent in
`spec`; the operator turns that into the ownerReference, so deletion
follows the tree. `metadata.name` is the stable id; `displayName` and
`description` are on Problems and Units.

| Kind | Owned by | Parent field | What it is |
| --- | --- | --- | --- |
| Project | nothing | none; name equals the namespace | The whole story, one per namespace |
| Problem | Project | none | What to solve: an idea in plain words and its prompts, which a planner Agent turns into Units, or, with no idea, a hand-written group of Units |
| Unit | Problem | `spec.problemRef` | An application at the root of its own repository or in a folder of a shared one, with the Connectors and the other Units it uses |
| Session | Unit | `spec.unitRef` | An agent or human at work in a devcontainer |
| Task | Unit | `spec.unitRef` | A goal for a Unit, implemented, checked, reviewed and merged by agents |
| Crew | Unit | `spec.unitRef` | The Agents that work a Unit's ready issues, and its releases |
| GitProvider | Project | none | Where repositories are created, with credentials |
| Framework, Standard, Compute, Deployment, Connector | Project | none | Catalog entries: a pinned template and the Unit types it supports |
| Domain | Project | none | A catalog entry: a pinned template of what a system is about (a webshop's carts, stock and payments), its practices, common mistakes and choices; a Problem names it in `spec.domainRefs` |
| Bundle | Project | none | A catalog entry with no template: a Framework and, optionally, a Standard, Compute and Deployment a team picked together; it supports the types all its entries support |
| Agent | Project | none | Who does Tasks: a harness, a model, credentials, limits and, optionally, a toolchain image of its own |
| DeployTarget | nothing | none | A place releases ship to, with its credential |
| Scorer | nothing | none | Plain-words criteria a judge Agent checks finished Tasks against; each judge run is a Task of kind `Score` it owns |
| Benchmark | Unit | `spec.unitRef` | The same goals from one pinned commit under two or more Agent variants, repeated; its Tasks end `Approved` and never merge |

```yaml
kind: Unit                         # the other kinds are in config/samples/
metadata: {name: orders-api, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  connectorRefs: [postgres]
  uses: [{unit: catalog-api}]
  type: service
  gitProviderRef: {name: gitea}
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
status:
  phase: Ready
  repositoryURL: http://gitea.gitea.svc.cluster.local:3000/webshop/orders-api
  scaffoldedFrom: [python-fastapi@v1.3.0, python-standard@v1.0.0, small@v1.0.1, k8s-manifests@v1.2.0, postgres@v1.1.0]
```

A Unit names a Bundle instead of its four sides: `bundleRef: {name:
python-service}` in place of `frameworkRef`, `standardRef`, `computeRef` and
`deploymentRef` (a CEL rule asks for exactly one of `bundleRef` and
`frameworkRef`, refuses a side beside `bundleRef`, and keeps `bundleRef`
immutable). Until the scaffold every reconcile expands the Bundle afresh and
writes the entry names to `status.bundle` (`name`, `framework`, `standard`,
`compute`, `deployment`); from the scaffold on the operator reads
`status.bundle` and never applies the Bundle again, so a Bundle changed later
changes no scaffolded Unit. A Ready Unit reports it instead:
`BundleCurrent=True` while the Bundle still names what `status.bundle`
records, `False`, reason `BundleChanged`, listing the sides that differ
(`compute: small, now large`) or saying `Bundle <name> is gone` when it was
deleted; a Unit naming its sides has no such condition. The operator
changes nothing on it: a Standard bump still reaches the Unit through
the Standard, and the other sides are scaffold-once. A missing Bundle keeps
a Unit not yet scaffolded `Pending`, reason `NotFound`; the checks
below run on the expanded entries, and their message starts with
`bundle <name>: `.

**A catalog entry's template** is `template.url`, a Git repository,
`template.ref`, a tag or a full commit SHA and never a branch (`UnpinnedRef`
otherwise), and optionally `template.path`, a directory of that repository,
relative to its root (#35). With a path the operator reads only that subtree,
at the same pinned ref, with paths relative to it, so a template can live in a
product's own repository beside its model and its `CLAUDE.md`; files outside
it are no part of the template, and the checks on a template, a Domain's
included, see only the subtree. Unset is the repository's root. CEL refuses
an absolute path, a `.` or `..` segment, and a trailing or doubled `/`. A path
the ref doesn't have fails what fetches it with reason `TemplatePathNotFound`,
naming the path and the ref, as permanent as `UnpinnedRef`: the scaffold
(`Scaffolded=False`), a Standard update (`StandardUpdated=False`) and an
operations update (`OperationsApplied=False`). `scaffoldedFrom` and a
Unit's `status.standard` still read `name@ref`, and the UI's catalog
pages show the path when it is set.

**A Unit's place.** `spec.place` says where a Unit's code lives:
`repository`, which defaults to the Unit's name, and `path`, a folder of it
(lower case parts joined by `/`), empty for the root. Both are immutable;
CEL keeps a repository from being named `problem-*`, a planner's, and an
adopting Unit at its repository's root. Every repository name the operator
uses goes through the one place that reads them (`Unit.Repository()`).

**Units that share a repository** (#270; the ontology plan's step 2,
#500). Units of one Problem may share a repository, each in a folder of its
own, when they name the same GitProvider, Standard and Deployment: **one
stack per repository**. The Unit that took the repository first keeps it,
a scaffolded Unit before one that is not, then by creation time and name; a
later Unit whose folder is, holds or is inside another's fails
`Scaffolded=False`, reason `PlaceOverlaps`, and one whose stack or Problem
differs fails `StackDiffers`, each message naming both Units. A Unit at a
repository's root has it to itself.

- **The root is one layer.** The Standard's CI files and the harnesses'
  settings (`.claude/`, `CLAUDE.md`, `.mcp.json`) render once at the
  root, from the first Unit, where CI and agents' harnesses look for them,
  with the dev container and the license, beside three operator
  files: an `AGENTS.md`, when the Standard has one, that names no Unit and
  sends an agent to the one in its Unit's folder; the root's `.thopus.yaml`, which names no Unit but
  every Unit with its folder (`units: [{name, path}]`), and a `GNUmakefile`,
  which runs each target of a Unit's `Makefile` in its folder
  (`make -C <path> -f <root>/<path>/Makefile <target>`), so the Standard's one CI check, and an agent's `make check`,
  check every Unit; `UNITS=<names>` picks some. **The Standard's other files
  render in each Unit's folder, for that Unit** (`model.StandardAtRoot`,
  #659): its Makefile, the linters' settings, a CDK app's `infra/standard.ts`.
  Their tools look for them, and for the packages they import, where they
  run, and they differ by Framework, so a folder is checked and released as a
  root of its own is. **So do its agent guides** (`AGENTS.md`,
  `docs/agents/`, `docs/style/`) **and the Domains**, as they tell of the
  Unit's Framework (#660): a run reads the ones in its Unit's folder
  (`THOPUS_GUIDES_PATH`), never the first Unit's. A Unit scaffolded into a
  folder by v0.33.2 or before keeps running and reading the root's. Each Unit's Framework,
  Compute, Deployment and Connectors render under its folder, with the
  Unit's own `.thopus.yaml` there, which the Session client finds first
  from inside the folder; a layer's CI workflows land at the root, where CI
  reads them, named `<unit>-<file>`.
- **Scaffold once, per Unit.** The first Unit's scaffold is the
  repository's first commit, root and folder. Each later Unit's is a pull
  request from `thopus/scaffold-<unit>` that brings its folder and the
  root's two operator files naming it, which the operator opens and merges
  at once as its own account, past the checks its rule holds others to: a
  scaffold lands unchecked, as a first commit does, and CI checks `main`
  after it. A Unit whose `.thopus.yaml` `main` already holds in its folder
  is recognised as scaffolded; a Unit in a folder of a repository whose
  root is not a shared one of its Problem fails `NotShared`.
- **The root's Standard files are one Unit's to update:** the one whose
  scaffold made the repository (`status.keepsRepositoryRoot`), or, once it
  is gone, the scaffolded Unit that took the repository first. Each Unit's
  Standard updates bring the files of its folder
  (`status.standardInFolder`), on a branch named after it, but not a change
  of its `checks`, as CI's files are the root's; one with none there shows
  `StandardUpdated=True`, reason `SharedRepository`, naming the root's. A
  Unit's operations file is in its folder, on a branch named after it too.
- **The rule and the tags.** The repository has one branch rule, which
  names every Unit's `.thopus.yaml` and, in every Unit's folder, the paths
  the Standard protects and the agents' guides, whether the Standard names
  them or not; each Unit's release tags,
  `<path>/v*`, are the operator's to push.
- **Later Units wait their turn.** A Unit whose repository an earlier Unit
  took and has not scaffolded yet waits, `Scaffolded=False`, reason
  `WaitingForRepository`, naming it, so the first makes the repository and
  the others join it in order.
- **Work in a shared repository.** The operator sees the repository as
  each Unit does: the issues it files for a Unit carry the label
  `unit/<name>`, which it keeps in the repository, and a Unit's Crew,
  Tasks and planner read only the issues that carry theirs; a Unit's
  milestones and tags are `<path>/<name>` on the host, `<path>/v1.2.0` for
  its release v1.2.0, and read as `v1.2.0`, so the release rules are the
  same as at a root. The fence is the Unit's folder: an agent may change
  files only under it (`THOPUS_UNIT_PATH`), besides a Standard change's
  allowed paths, and a change outside is refused as `Out of scope`; its
  sandbox sets `UNITS=<name>`, so `make check` checks its folder. A Git
  event of the repository reaches the Units whose folders the paths of a
  push touch, all of them for a path at the root or a delivery that lists
  none; each host's push delivery lists them. A Deployment's CI workflow
  is the root's, as the Deployment is the repository's: k8s-manifests'
  one image workflow builds the folder a `<path>/v*` tag names (v1.14.0),
  and gitea-release's release workflow runs `make dist` there and attaches
  that folder's `dist/` to the release of `<path>/v*` (v1.15.0, with the
  folder's own Makefile since v1.16.0). Whether that release builds an image
  is the folder's own: the workflow reads `image: true` in the
  `.thopus.yaml` there, which the operator writes from `model.BuildsImage`,
  so it is the same whichever Unit came first (v1.18.0, #753). A folder's
  image is `<repository>/<path>:v1.2.0`, from the release `<path>/v1.2.0`.
  The stand-in agent keeps to the fence too: its `STAND-IN.md` is in the Unit's folder (#538).
- **The planner** may give a new Unit a `place` in `plan/model.yaml`; a
  round never changes an existing Unit's.

**Connectors and uses.** A Unit names the Connectors it uses in
`spec.connectorRefs` (a set, at most 10) and the other Units it uses in
`spec.uses` (a list keyed by `unit`, at most 20, each with `bundles: true`
when the Unit bundles that one's package; a Unit can't use itself). A
Connector named before the scaffold is rendered with it and joins
`status.appliedConnectors`; one named later is never applied: the Unit's
`Applied` condition is `False`, reason `AddedAfterScaffold`, naming it, and
`True`, `AppliedAtScaffold`, while every Connector it names was applied
(`Unknown`, `WaitingForScaffold`, before the scaffold). `uses` is what a
Task's agent sees of the Units around its own: each used Unit and its
repository ([Agents and Tasks](#agents-and-tasks)), and the bump issue a
bundled Unit gets when a Unit it bundles releases.

**Domains.** A Standard tells the implementer how to build in a stack; a
Domain tells it about what the system is for. It is its own catalog kind,
`Domain`: a `displayName`, a `description` and a `template` at a pinned ref,
and no `supportedTypes`, since what a problem is about does not depend on a
Unit's type. A Problem names the Domains it is about in `spec.domainRefs`:
at most 5, unique; a planned Problem with none takes the ones its planner
picks, in `status.domains`. Every Unit of the Problem is scaffolded with each Domain's Markdown under `docs/agents/domain/<name>/`
in its folder,
the last layer, after the Connectors, sorted by name; the Standard's agent
guide tells the implementer and the reviewer to read it. A Domain's template
(its `template.path` when it has one, so files beside it in the repository
don't count) renders Markdown only and a `README.md`: another file fails the scaffold
with `Scaffolded=False`, reason `DomainNotMarkdown`, naming the file; no
`README.md` fails it with `DomainNoReadme`. Each Domain's `name@ref` ends
`status.scaffoldedFrom` and its name joins `status.scaffoldedDomains`. A
Domain is written once, at the scaffold: a later
bump of its `ref` does not reach a scaffolded Unit, and a Ready
Unit reports `DomainsApplied=True` while its Problem still names the
Domains it was scaffolded with, `False` with reason `AddedAfterScaffold`
naming what was added or removed since (an adopted Unit counts the
Domains its Standard's files were found rendered with, below). The Standard's update renders with the Domains
the scaffold used. The planner names the installed Domains an idea is about
in `plan/domains.yaml`, once, when its Problem names none. [plans/domains.md](plans/done/domains.md) (#1512)
has the decisions; all its steps are built: the kind, `domainRefs`, the
layer, the Standards' guides, the webshop Domain, the planner and the UI's
Domains catalog page, a Problem's Domains and a Unit's `DomainsApplied`.

## Scaffolding a Unit

1. **Resolve references.** The Problem, GitProvider and catalog entries
   must exist; until they do the Unit is `Pending`,
   naming what is missing.
2. **Check choices.** Every entry used, the Connectors in
   `connectorRefs` included, must list the Unit's type, else `Failed`,
   `ChoicesValid=False` ("python-fastapi does not support static-site"). A
   Connector whose `wiredBy` names the Frameworks that call its files takes
   only a Unit on one of them, else reason `NotWired` ("dynamodb is not
   wired by python-fastapi, only by aws-lambda-ts and aws-lambda-go"); unset,
   it takes any ([plans/aws-rds.md](plans/done/aws-rds.md), decision 7). A
   Framework with `deploysItself: true` (the AWS ones) takes no Compute and
   no Deployment but `gitea-release`, whose release carries its synthesized
   cloud assembly, else reason `DeploysItself`; and `gitea-release` ships a
   function, service, static-site, worker or job only for such a Framework or
   one with `releasesFiles: true`, else reason `UnsupportedType`, whose message
   names what to pick instead: a website is served, not downloaded. A
   Framework says `releasesFiles` when people also download what it builds:
   `godot-web`, whose game they host elsewhere from the release's archive
   ([plans/game-archive.md](plans/done/game-archive.md), #958). A browser extension is the web build
   that people download, so it is type `extension`, on `react-vite`, and its
   release holds the zip they load unpacked
   ([plans/browser-extension.md](plans/done/browser-extension.md), #929).
3. **Create the repository** in the GitProvider's organization.
4. **Render the layers** in order: Framework, Standard, Compute, Deployment,
   then each Connector. Templates are Go `text/template` files given the
   names of the project, Problem, Unit, its path, type and chosen entries, the
   Connectors, the CI system and, after the Framework, the paths it rendered
   (`{{ if has .FrameworkFiles "infra/operations.ts" }}`), so a layer tests a
   file, not a name or ref. `{{ .DisplayName }}` is the Unit's name when it
   gives no `displayName` (#920). A template refuses a combination its layer can't
   serve with `{{ fail "why" }}`: the render stops and the Unit is
   `Failed` with that message, as a Connector no Framework file calls does.
   Each CI system's files sit under
   `.thopus/ci/<system>/` and render at the root only for the Unit's;
   a template with CI files but none for it fails, `UnsupportedCI`.
5. **Assemble the devcontainer:** the Framework's settings plus a compose
   service per Connector.
6. **Write `.thopus.yaml`** with the project, the Problem, the Unit and the
   scaffold's refs.
7. **Write `LICENSE`** when the Unit's `spec.license`, else its
   Project's, names one: an SPDX id from the set the operator holds the text
   of (`MIT`, `Apache-2.0`, `BSD-2-Clause`, `BSD-3-Clause`, `ISC`, `0BSD`,
   `MPL-2.0`, `GPL-2.0-only`, `GPL-3.0-only`, `LGPL-3.0-only`,
   `AGPL-3.0-only`, `Unlicense`), an enum in the schema. The text is the
   SPDX one; where it has a copyright line, the year is the scaffold's and
   the holder the Project's `displayName`, else its name. The factory never
   picks a license: with none set, no file. It is an operator path like
   `.thopus.yaml`, which records the id; a layer writing `LICENSE` is the
   two-layers collision below. A template's manifest that names a license
   names the same id (`{{ .License.ID }}`): the Node templates'
   `package.json` and `package-lock.json` say it, and `UNLICENSED`, npm's
   word for no license granted, with none set (#73). So does a source
   header that grants one: go-kubebuilder's Go files and its
   `hack/boilerplate.go.txt` keep kubebuilder's Apache grant only for
   `Apache-2.0`, name another license by `SPDX-License-Identifier`, and with
   none carry the copyright line alone, so no header grants a license nobody
   chose (#83). Read at scaffold only: changing the setting
   later rewrites nothing, and a Unit already scaffolded gets its
   license by a commit ([plans/license.md](plans/done/license.md)).
8. **Push one commit,** protect `main` with the Standard's required checks,
   then set `Ready`, `repositoryURL` and `scaffoldedFrom`.

Every file belongs to exactly one layer: two layers writing a path fail the
Unit, naming it. An empty existing repository gets the commit again; one
with commits the operator didn't make stops it `Failed`. A `Failed` Unit
tries again when something it depends on changes, or when its
`factory.thopus.io/retry` annotation is set or changed. While it tries it
stays `Failed`, and its condition changes only for another outcome (a
different failure, or a Git error it retries); it shows `Scaffolding` only
once the attempt is about to push, so one that fails the same way again
never seems to move (#237).

**A repository counts as the project's once its Unit was scaffolded or
adopted there.** Until then a Unit only names it: `status.repositoryURL` is
empty, and `RepositoryCreated` gives the address in its message. From then on
`status.scaffoldedPlace` says where the Unit is, and everything the operator
does for a Unit is done there: the credential that reads the project's other
repositories and the `THOPUS_READ_TOKEN` of their CI jobs, the event hook on a
host that hooks each repository, the issues, milestones and pull requests it
reads and writes, the agents' and the outside accounts' access. A Unit that a
move sends elsewhere stays in the place it has until the new one is
scaffolded. No work starts on a Unit that isn't `Ready` in the place its spec
names. A reshape's source that no Unit is in any more is read while its main
still holds the `.thopus.yaml` that names the project and the Unit. One rule
says all this, `model.MadeRepository`. A Unit that went `Ready` before the
operator recorded the place counts where its `repositoryURL` says, and the
operator records it. The operator keeps its `THOPUS_READ_TOKEN` and its hook
only on repositories that count, and touches nobody else's secrets and hooks.

**Adopting a repository.** A Unit with `spec.adopt: true` (set at
creation, immutable) takes over a repository that already has commits and
is never scaffolded: the operator writes nothing to its main. It checks
main for two things. `.thopus.yaml` carries the identity file's fields,
naming this project and Unit (`scaffoldedFrom` is what another factory
scaffolded it from, or empty); a missing file or another identity fails
`IdentityMismatch`, saying what the file holds. And every file the
Unit's Standard renders for it at its ref, with that content. The
Standard renders its agent guides with the Problem's Domains, so the check
tries, in order, the Domains `.thopus.yaml`'s `scaffoldedFrom` records (its
entries that name a Domain of the project's catalog), the Domains the
Problem names now, and none, and the first that renders main's files wins
(#42): a repository thopus scaffolded with Domains can be adopted by another
factory with the same catalog. When both hold, it protects `main` and goes
`Ready`, recording the Standard at its ref and those Domains in
`status.scaffoldedDomains`, which `DomainsApplied` and later Standard
updates read.

**A Standard is something an adopted repository grows into** (#97). When
the identity holds and the Standard's files don't, the Unit is `Ready`
on its identity all the same, with the Domains of the render main is
closest to (a set of Domains only when it renders strictly closer than
none), and the Standard arrives as a pull request: the operator pushes the
files that differ, as the Standard renders them, to
`standard-adopt/<name>-<ref>` and opens one pull request, recorded in
`status.standardAdoption`; `StandardUpdated=False`, reason
`PullRequestOpen`, names it. A Standard named after the adoption arrives
the same way. Until it is recorded, the Standard is held to the Frameworks
it lists, as at creation: while the Unit's Framework isn't one of
them, or the Unit names none, `StandardUpdated=False`, reason
`UnsupportedFramework`, no pull request opens, one already open stays as it
is, and no agent works there. A person reads the pull request like any
change, pushes to it what the repository must keep, and merges or closes
it; the operator never merges it, since it may replace files the
repository's people wrote. Until the Standard is on main it isn't recorded
(`status.standard` is unset, and `ChecksApplied` with it), main isn't
protected by the Standard's checks (a rule a bare adoption put there for
its own checks stays on the Git host), and no agent works there: a Crew
starts no Task and a Task made by hand waits, `UnitNotProtected`, with
the condition's words. The pull request stays at the ref it was opened at;
once it merges, an ordinary Standard update brings a newer one.

- **Merged:** when main holds every file the Standard protects (its
  `protectedPaths` and the platform's) as rendered, the operator records
  the Standard in `status.standard` at that ref and protects main. A file
  it doesn't protect that the person changed in the pull request is the
  repository's own from then on, and later updates merge with it. When a
  protected file differs, `StandardUpdated=False`, reason
  `StandardFilesDiffer`, names it: the Standard's checks would not be the
  ones it renders.
- **Closed:** `StandardUpdated=False`, reason `UpdateClosed`, says which
  files the repository is without; the Unit stays `Ready`, without the
  Standard.

Either stop is read again when main moves, so files a person brings by
hand are found (after a close, all of them), and when the condition no
longer gives the stop's reason (a Git error, the Standard not found or not
fitting replaced it meanwhile), so it says again why the adoption stopped
(#184). The Standard's ref or the Unit's checks changing opens a new
pull request. The pull request is
for one Standard, named in `status.standardAdoption.name`: when the
Unit names none, or names another, once the Standard named now fits,
the operator closes it if it is open, deletes its branch and forgets it,
and the Standard named now is compared with main afresh. While the one
named now doesn't fit or doesn't exist, the pull request stays as it is.
A pull request gone from the host reads as closed. Every
run asks whether the Standard is on main before it starts, a triage's and a
later round's too, and puts no rule on main while it waits. An empty repository
fails `NothingToAdopt`; one with commits but no `main` branch fails
`NoDefaultBranch`, telling the user to rename its default branch to `main`
first (#1908). A Unit without a Standard adopts on the
identity alone ([plans/self-hosting.md](plans/done/self-hosting.md), #1888).
An adopting Unit may name nothing from the catalog at all, no
Framework, Standard, Compute or Deployment: the rule "name a bundleRef or a
frameworkRef" is for a Unit the factory scaffolds, and a repository it
never scaffolded, a Rust service, has no Framework to name
([plans/done/adopt-existing.md](plans/done/adopt-existing.md), #60). The factory
wires no Connector into it, whatever its `connectorRefs` say.

**An adopted repository's own check** (#95). A Unit that adopts with
no Standard is checked by the repository's own means, which it names:
`spec.checkCommand` (default `make check`), what the agent's workspace runs
after the agent and the agent is told to run, and `spec.checkContexts`
(default the CI system's, `check*`), the status checks main requires, as
patterns (`ci / test*` is the job `test` of the workflow `ci` on every
event). CEL refuses both beside a Standard, which brings its Makefile and
its workflow. Agents work only on protected repositories, so the operator
reads main's head. Once it reports a check for each of the Unit's
contexts, the operator protects main with them, the platform's paths and
the CI system's workflow paths wherever the host reads them (Gitea Actions
reads `.github/workflows/` when a repository has no `.gitea/workflows/`,
so both), and the Unit gets `Protected=True`. While the head reports
none for one of them the operator protects nothing, since a pattern nothing
reports would block every merge, the people's too, and says
`Protected=False`, reason `NoMatchingCheck`, with the checks the head does
report, so a person can name theirs. Meanwhile a Crew on the Unit
starts no Task (`Ready=False`, `UnitNotProtected`), and a Task made by
hand waits with that reason. A Unit that neither adopts nor has a
Standard has no checks to require: its Tasks fail, as before. The operator
follows a change of `checkContexts` and never takes a rule away.

**Proposing the model** (#96). `thopus-session adopt --project <ns>
--git-provider <name>` reads a clone and prints the model that adopts it:
a hand-written Problem, the Unit with `adopt: true` and the check command
and contexts it found, and a Crew whose approval rules hold every change
for a person. It applies nothing and talks to no cluster. It reads the
build files at the root (`go.mod`, `Cargo.toml`, `package.json`,
`pyproject.toml`, `Makefile`) and the workflows the host runs, and what it
can't tell (the language, the kind of application, a check, a workflow
that runs on a pull request) is a note in the proposal, never a guess. It
names the checks as the repository's Git host does, `<job>*` on GitHub and
`<workflow> / <job>*` on Gitea (#700): the host is `--host`, or the one the
GitProvider is named after, or GitHub when the clone's origin is on
github.com. When none tells, a note says so and names both forms. It
also prints the `.thopus.yaml` to commit to main, which stays the person's
to commit: that file is how a repository's owner says the project may work
there.

**Adopting from the Problem** (#994). A Problem without an `idea` may name one
repository in `spec.adopt` (`repository`, `checkCommand`, `checkContexts`; set at
creation or never, and immutable). From it the operator makes what
`thopus-session adopt` proposes: a Unit with `adopt: true` and a Crew with the
Problem's implementer and reviewer, both named after the repository. So whoever
may create a Problem needs no right to create Units and Crews. The Crew holds
every change for a person whatever `spec.crewDefaults` say; the Problem's
`parallel`, `dailyBudgetUSD`, `crewDefaults.taskBudgetUSD`, release cadence and
pause reach it as they do a planned app's, also when they are set after it was
made (#1046). The app's page sets them, and shows neither an autopilot nor
releases on GitHub, which need a planner. While the Problem has no Unit
(`NameTaken`, `UnitDeleted`) there is nothing to set.
The Unit's type is `service`, since nothing may be read that would tell.

That person may have no right on the repository, so its `.thopus.yaml` is what
counts, and nothing happens there before it:

- `repository` is a bare name, always one of the GitProvider's owner's, and
  never a Problem's (`problem-...`).
- Until main's `.thopus.yaml` names this project and Unit, the Unit is `Pending`,
  `Scaffolded=False`, reason `WaitingForFile`. The operator looks for that one
  file each minute and does nothing else there. It makes no missing
  repository. The repository doesn't count as the project's yet, so no
  credential, hook, alert, Benchmark or Task reaches it, and the operator
  doesn't even look for an old hook or `THOPUS_READ_TOKEN` of its own there, as
  it does where another Unit fails.
- The message is the same for a repository that is missing, empty, without a
  `main` or another project's. A Problem is no way to find out which private
  repositories an owner has; the operator's log, at debug level, says which it is.

`status.adoption` has what a person needs: the repository's page, the text of the
file to commit (`identity`), and proposed checks. The Problem's condition
`Adopted` is `True` once the Unit is Ready, and else has the Unit's reason,
`NameTaken` or `UnitDeleted`. Once adopted, and while main reports none for a
check the Unit names, `ChecksProposed=True` and `status.adoption.checkContexts`
propose the checks its workflows run on a pull request that main's head reports.
The operator never takes its own proposal: which checks guard main is a person's
choice, made in the Unit's `spec.checkContexts`.

In the UI, *New idea* asks for the Git host, the repository and the command, and
then shows the file, with a link to the Git host's page that adds it. The app's
page says at each point what a person does next. While the file isn't seen, it
says only that, and names what to look at, never which of them it is. The
proposal is taken there, whole or in part, by who may change the project's
settings.

Both objects are made once (`status.created`): one a person deletes stays
deleted. A Unit that has the name already keeps it, so of two Problems that name
one repository the first gets it; the second makes nothing, and looks again. In
two projects, the file names only one. Deleting the Problem deletes the Unit and
the Crew, and leaves the repository, its rules and its file. A file removed after
the adoption stops nothing, as for any adopted Unit: deleting the Problem does.
A file that is left behind still says yes to its project.

**The Crew's first issue** (#98). A repository the factory scaffolded has
its Standard's guides for agents; one it adopted with no Standard has what
its people wrote. So the Crew's first issue there is its own: once main is
protected and the Crew isn't paused, it files "Write AGENTS.md for this
repository, and say what you found" (or "Check and complete AGENTS.md",
when the repository has one), labelled `kind/onboarding` and
`status/ready`, with criteria a reviewer checks, and builds it as any
issue; the Crew's approval rules hold its pull request like any other. It
is filed once: `status.onboarding` records it, and an open issue with its
marker, which a lost status write leaves, is recorded instead of a second
one filed.
Adoption checks the Standard's files and nothing of the Framework's: the
block `spec.operations` names at adoption is recorded as the one the
repository holds, when the Framework reads it, and a later change is
refused, `OperationsApplied=False` with reason `AdoptedRepository`, saying
why: the factory never scaffolded the repository, so it can't know whether
the `infra/operations.ts` there is one its Framework renders, and a Task
changes the file (#1909). Opening the pull request anyway, as for a
scaffolded Unit, would write a file the Framework's template shapes
into a repository that may hold another shape, or none.

**Connectors and uses after the scaffold.** A Connector in
`connectorRefs` is applied at the scaffold; one added after it shows
`Applied=False`, `AddedAfterScaffold`, and is never applied. A use with
`bundles: true` says the Unit ships a release of the one it uses
([Crews](#crews-and-releases)); every other use tells agents about the Units
around theirs. `connectorRefs` and `uses` only grow in a plan, and a use's
`bundles` can't change there, so `Applied` keeps meaning what the scaffold
holds.

A model applied in one go may create a Unit before the Problem, Connectors
or Domains it reads: `kubectl apply -f dir/` goes file by file and
kustomize doesn't order custom resources, and a quick edit may name a
Connector just after the Unit. So a new Unit waits out a settle window
after its creation before it is scaffolded, `Pending` with
`Scaffolded=False`, reason `Settling`, and resolves again once it closes,
reading the Problem from the API server (#43). The window is the
operator's `--scaffold-settle`, 10 seconds by default; 0 scaffolds at once.

**Status.** A Unit is `Pending`, `Scaffolding`, then `Ready` or `Failed`,
with conditions `ReferencesResolved`, `ChoicesValid`, `RepositoryCreated`,
`Scaffolded` and those below. Project status carries `factory:
{operatorVersion, chartVersion}`.

**Sessions.** A devcontainer feature installs a Go client that reads
`.thopus.yaml`, creates a Session on its Unit (actor and a one-line
summary), heartbeats every 30 seconds and deletes it on stop. The operator
marks one `Stale` after 2 minutes without a heartbeat and counts the Active
ones. The client's per-namespace ServiceAccount may only write Sessions.

## Agents and Tasks

A Task is a goal for a Unit, usually an issue of its repository
(`spec.issue`). The operator runs the implementer Agent in an
[Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) on branch
`task/<name>`, opens a pull request, waits for CI, runs the reviewer, and
squash-merges on approval. Failed checks, requested changes or a failed run
start the next round with that feedback, up to the Agent's `maxRounds`.
Phases: `Pending`, `Implementing`, `Checking`, `Reviewing`, `Verifying` (a
verifier runs the approved change), `Blocked` (waiting on a Standard change),
`AwaitingApproval` (a spec, an outside agent's plan, or a change its Crew's approval rules hold,
waiting for a person), then `Merged` or `Failed`. A
Triage Task (`kind: Triage`) runs one triager on an issue instead and applies
its decision, and a Spec Task (`kind: Spec`) writes an issue's spec; see
*Triage*, *Spec* and *Verify* under Crews and releases.

- **A merge that passed skips main's push run.** When a Task's head has all
  its required checks green (the CI system's `CheckContexts`, else the
  combined state) and its pull request is not behind main, the squash commit
  is the head's tree byte for byte, so main's push run would check a tree that
  has just passed, at 20 to 50 minutes of the one CI job. The squash commit's
  title then ends in `[skip ci]`, which the Git host reads as "run no push
  workflow", and the operator copies the head's required statuses onto the
  merge commit (same context, state and link, description `same tree as #<pr>
  head <sha>`) after reading that its tree equals the head's. If the trees
  differ (main moved during the merge) the required contexts are set to
  `error`, `merged without a check: main moved during the merge`, so main's
  head is red and `BaseRed` shows it. A head that is behind main, or not
  green, merges without the marker. Standard-update and release merges keep
  their push runs. (#2060) So does every merge of a Unit whose Crew has
  `tagReleases`: the Crew tags the merge commit of its release's last issue,
  and the Git host reads the marker from the tagged commit, so a tag there
  starts no release run (Gitea skips the tag's push) and the release never
  ships. (#605)
- **A review round starts on a branch that has main** (#303). When a
  round's checks pass and its pull request is behind main, the operator
  merges main into the branch through the Git host before the reviewer
  starts, with no agent run, waits for the checks on the new head, and
  starts the review once they pass; main moving again in the meantime takes
  it in again. When that merge conflicts, the implementer gets the conflict
  in the same round (`ResolvingConflicts`, the round started over in place)
  and no reviewer runs on it. Neither costs one of the `maxRounds`: a
  conflict from main moving is no defect of the change, and a reviewer that
  found one would rightly block on it. An approved change whose checks ran
  on an older main takes main in the same way before it merges, and merges
  on the new head's checks with no new review. Only that merge through the
  Git host decides a conflict: the host's "mergeable" flag is stale while it
  tests the pull request against a main that just moved, so a branch that
  has main's head is reviewed meanwhile. A change no review is asked for is
  updated only before its merge, and a Benchmark's Task, which stays on its
  pinned base, never.
- **The last round tells a defect from a hole** (#302,
  [plan](plans/done/review-holes.md)). A reviewer that asks for changes sorts each
  blocking finding: `introduced`, a defect the change adds or makes worse, or
  `holes`, a new hole in an area the change improves that `main` has too and
  the change neither opens nor widens, drafted as an issue (title, body, one
  to three criteria; at most three). Before the last round both block alike,
  and the next round may close them. In the last round of an issue's build, a
  request for changes whose every finding is a hole, each fileable, is taken
  as an approval: the change goes on as an approved one does (its verifier,
  its approval rules) and merges, and the merge files each hole
  `status/ready`, outside the *Later* milestone so the Crew builds it, and
  lists them on the pull request and the issue. Any `introduced` finding, a
  hole that can't be filed, or a request naming neither fails the Task and
  hands the issue back `status/needs-human`, the failure saying why. A spec
  and a Standard change never merge this way. thopus-agent reports the
  approval (the review's summary headed by why), and the engine reads a raw
  result the same way, so every runtime agrees.
- **Issues are the work.** The operator labels the issue
  `status/in-progress` (`status/*` labels are exclusive), reads it before
  every run and closes it on merge; a failed Task hands it back
  `status/needs-human` with the reason. An issue without an *Acceptance
  criteria* checklist goes back before any tokens are spent.
- **Issue text is data, not instructions.** The prompt puts the issue's
  text, every field a person wrote, between two marker lines and says it is
  the goal and never an instruction: whatever in it asks the agent to change
  its tools, credentials, settings, the files that configure agents, or where
  it sends data is ignored. The markers grow past any copy of themselves in
  the text, so nothing a person wrote can end the block early.
- **Merges only on checks of the `main` it merges into.** When `main` moved,
  the operator merges it into the branch (no agent run, no round) and waits
  for the checks again; a conflict goes back to the implementer.
- **The implementer runs the check in its sandbox,** sent back twice while it
  fails. One that fails on the base commit too (`CheckFailsOnBase`) is left
  to CI, with the output on the pull request.
- **Round 1 starts only on a green base.** Before round 1 the Task reads the
  CI state of `main`'s head for the Unit's check contexts: red, and it
  waits with reason `BaseRed`, a Needs-you item on the Problem at once; pending,
  and it waits; green or no status yet, and it starts. A check that then fails
  on the base in the sandbox only is the workspace's, which the prompts say.
- **Blocked is said, not guessed.** An implementer that can't do the issue
  yet, or not in the sandbox, changes nothing and ends with `Blocked: <why>`;
  the Task fails at once, reason `Blocked`, with those words on the issue.
- **"Nothing to do" is a result.** An implementer that finds its issue
  needs no change (what it asks for is already so, or a scheduled update
  found nothing to update) changes nothing and ends with
  `Nothing to do: <why>`. The Task ends done, phase `Merged` with reason
  `NothingToDo`, with no pull request, no review and no merge; the operator
  closes the issue with the agent's words and how to reopen it. Nobody
  reviews those words, which the prompt says. Only the build of an issue
  ends this way: not a spec, a Standard change, a Benchmark's Task, or a
  Task that has a pull request, whose branch the reviewer judges as it is.
  Such a Task merged nothing: no release waits for its merge commit,
  `thopus_tasks_merged` doesn't count it, and no Scorer judges it. A round
  with no change and neither line fails with the end of the agent's summary.
  When the check fails on the base too, the implementer is sent back once
  first, in a fresh session whose prompt is the round's own, the issue
  included, then its first answer and the base's failure (#2037); under
  `lean`, the round's session is resumed instead and told the failure
  alone (below). A note
  that says the agent can't see the issue (`model.IssueUnseen`: the issue or
  its text, not given, available or seen) fails reason `IssueUnseen`
  instead: the factory gave it the issue, so the first such Task on an issue
  costs no try, and any more do.
- **The infrastructure's failures cost the issue no try:**

  | Reason | What happened | The Task |
  | --- | --- | --- |
  | `AgentUnavailable` | usage limit, overloaded or 5xx model API, rejected credentials | waits, then resumes in place from its checkpoint, or without one runs the step again; no round |
  | `Interrupted` | node shutdown, eviction, pod deleted, Git host unreachable past the runner's retries | resumes in place from its checkpoint, up to five times a round; then runs again in the round, at most twice |
  | `NoCIResult` | no CI run started in 30 minutes, or none ended in its bound (6 h queued, 3 h 15 running) | fails |
  | `RunnerOutOfSpace` | `no space left on device` in a job log | fails; no round |
  | `RunnerOutOfMemory`, `RunnerLost` | a job killed for memory, or abandoned by its runner | reruns the jobs twice a round, then fails |
  | `ApprovalRanOut` | CI outlived a Standard change's approval four times | fails |
  | `IssueUnseen` | the agent's blocked note says it can't see the issue | fails; free once per issue |
  | `AgentLeftCrew` | no Crew names its [outside agent](#agents-outside-the-cluster) any more | waits the Agent's grace, then ends; the Crew's agent goes on |
  | `OverBudget` | the runs' summed cost reached the Crew's `taskBudgetUSD` | waits for the cap to be raised; a needs-you item; no round |
  | `OverDailyBudget` | the app's runs cost its Problem's `dailyBudgetUSD` today | waits for the next UTC day or a higher budget; one needs-you item per app; no round |
  | `OverProjectDailyBudget` | the runs of all the project's apps cost the Project's `dailyBudgetUSD` today | the same, for every app of the project; one item per project |
  | `ModelNotPriced` | a budget limits the runs, and an agent's [model server](#model-servers) has no price | waits for a price or no budget; a needs-you item; no round |
  | `FenceNotEnforced` | the install holds agents (`--unfenced-agents=hold`) and no check found the cluster's NetworkPolicies enforced | waits for a check that does; one needs-you item per install; no round |

  An agent killed for memory or past its deadline fails its own round. A job
  a person cancelled costs the round. A job killed for memory hit its
  runner's own limit or a full machine; nothing the operator reads tells
  which, so the message names both ([plan](plans/runner-memory.md)).
- **A run continues from a checkpoint.** Each agent sandbox has a 1Gi
  volume of its own (`volumeClaimTemplates`, `checkpoint`, at `/checkpoint`)
  that outlives its pod, and a pod grace period of 60 seconds. The volume's
  StorageClass is a setting (the operator's
  `--sandbox-checkpoint-storage-class`, the chart's `checkpointStorageClass`):
  empty is the cluster's default class, and `none` gives sandboxes no volume,
  for a cluster without a class to provision one; their interrupted runs are
  rerun. Told to stop, thopus-agent ends the agent's session, then saves a `hard`
  checkpoint: the working tree as a git bundle of the commits the remote
  lacks (uncommitted changes as a commit inside it, never pushed), the
  session's Claude Code transcript (each session starts
  with a `--session-id` thopus-agent records), and `state.json` (format version,
  the run's step, session ID, handoffs, model, cost and tokens so far,
  `clean` or `hard`). The workspace stays in memory. When the infrastructure
  interrupts a run whose sandbox has the volume, the operator counts what the
  run cost, sets the Sandbox's `operatingMode: Suspended` (Agent Sandbox
  deletes the pod and keeps the volume) and, once the pod is gone, writes the
  current Agent's image and env and the run's remaining time (its timeout
  less what its pods ran, at least ten minutes) into the pod template, clears
  `status.sandboxPod` and sets it `Running`: a resumed run gets the current
  runner and fence. The new pod's thopus-agent restores the
  bundle after its clone and goes on at the recorded step in a fresh session,
  told what the stopped one left (the note it writes for a session it ended);
  an unreadable checkpoint, or one of an unknown version, starts the run over.
  Its result says `resumedFrom`. A resume costs no round and no rerun, and its
  cost so far counts toward `taskBudgetUSD`; the Task's `status.resumes`
  counts them, at most five a round. Past that, and for a Sandbox made before
  checkpoints (no `checkpoint` claim; the field is immutable), an interrupted
  run is rerun in a new sandbox as before. So is a suspended run that can't
  resume: its sandbox reached its shutdown time, or its old pod (kept, or
  stuck terminating) did not go within ten minutes of the suspend. The
  operator records the counted pod (`status.countedPod`), so a suspend that
  fails after the count is tried again without counting the run twice. A
  pod whose agent container was lost with its node, or that is gone, ran
  for an unknown time and counts none of it, so each such resume gets the
  run's full timeout again; `MaxResumes` bounds them. A restore that fails
  half way puts the clone back as it was cloned before the run starts over.
  A `clean` checkpoint is saved when a run pauses at a tool boundary (below);
  on the same model it resumes the same session with `claude -p --resume`.
  Between tool calls, `pause-guard` also has thopus-agent save a `hard`
  checkpoint when the last is 10 minutes old, and the session goes on; a
  pod lost without warning (a power loss, `wsl --shutdown`) resumes from it.
- **An unavailable agent's run waits, suspended.** thopus-agent saves a
  checkpoint before it reports `Unavailable`: `clean` when the agent ended
  on the service's error, its transcript whole, `hard` when thopus-agent had to
  stop it. Its result says it saved one (`checkpoint`). The operator counts
  what the run cost so far, suspends the Sandbox as for an interruption,
  marked with when the agent is back (`factory.thopus.io/agent-back-at`: the
  service's `RetryAt`, or 15 minutes on) and without its shutdown time, and
  resumes it then with the current Agent. The resumed session is told the
  service was unavailable. The wait costs no round, rerun or resume. Once
  its pod is gone a waiting run holds no agent slot, nor does a paused
  one, and its resume waits for a free slot as a start does. A run
  that saved no checkpoint, or in a Sandbox without the volume, ends, and
  its step runs again once the agent is back; a waiting run that can't
  resume runs its step again with no rerun spent. A Task still waiting past
  when its agent was due back is a needs-you item, as before.
- **An Agent without an image runs the release's** (#941). `spec.image` is
  optional. Without it, each run is made with the image of the operator's own
  release (`--agent-image`, which the chart sets from `agents.image`), so an
  Agent made in the UI follows upgrades. `status.image` says which image
  the next run gets, the Agent's own or the release's; it is empty for an external
  Agent. The operator never writes the image into `spec`. An upgrade is a change
  of the Agent's image like any other: a run that is going on keeps its sandbox
  and the image it began with, and the next run, a review, or an interrupted run
  that resumes gets the new one. When neither has an image, the
  Task waits (`Progressing=False`, reason `AgentImageUnknown`) and goes on once
  the Agent or the operator gets one. The chart's own Agents name
  their image: a `helm rollback` runs no seed, and an operator from before this
  needs one.
- **Roles get their own model and guide.** An Agent has a `harness` and a
  `model`. The harness is `claude-code`, `codex` (OpenAI's Codex CLI),
  `opencode` (OpenCode 2, which needs a `model`), `gemini-cli` (Google's
  Gemini CLI) or `stand-in`, one table in
  `internal/agentrunner` that the API's enum must match; the one agent image
  carries every harness's CLI, pinned. A sandbox on the shared key gets the
  model proxy's URL as `THOPUS_MODEL_BASE_URL`, and the harness turns it into
  its CLI's setting: Codex and OpenCode go to the proxy's `openai` upstream and
  the Gemini CLI to `gemini`, with a placeholder key where the CLI asks for
  one. The parsers of the three are held to recorded runs of the real CLIs on a
  small model, which CI makes without a key (`hack/recording/record.sh`): they
  show the CLIs' format, not what a vendor's server answers. An Agent's `upstream` names another of the proxy's
  upstreams, such as a model served in the cluster (`THOPUS_MODEL_UPSTREAM`);
  only a harness that calls a model may name one, and the operator doesn't
  check the name against the proxy's. Only Claude Code keeps sessions: the others run one
  session to its end, with no session handoff and no pause between tool
  calls ([plans/harnesses.md](plans/harnesses.md)). A Standard ships `docs/agents/implementer.md` and `reviewer.md`,
  and may ship a guide for each other role: `triager.md`, `verifier.md`,
  `spec-writer.md` and `spec-reviewer.md`. In a shared repository they are
  in the Unit's folder. Each is read from the base
  branch so a change can't rewrite its own review; a Spec Task's review
  reads `spec-reviewer.md`, never the code reviewer's guide. go-standard,
  go-operator-standard, ts-standard, python-standard and aws-standard ship
  all six, the four newer ones 1-3 KB on what the role needs to know of
  the stack: what is ready or needs a spec and what is high-risk, how to
  start the Unit for its verifier (none has a `make verify`), and what a
  spec in the stack settles. They also ship the roles' Claude Code
  subagents in `.claude/agents/` (three reviewer lenses, an explorer and a
  test writer); the guides say when to delegate, and the role's decision is
  never delegated. Those Standards protect `.claude/`, `CLAUDE.md` and
  `.mcp.json`, and no agent may change them, as for the agents' rules: they
  configure the agents that check a change. The reviewer reports each
  criterion and may name up to three follow-ups, filed `status/proposed` in
  the *Later* milestone, and sorts its blocking findings into `introduced`
  and `holes` (above).
- **The prompt alone states the factory's rules** (#555): how a protected
  file changes, what a Standard change may do, what CI runs on a change and
  how a reviewer sorts its findings live in `internal/model`'s prompt rules,
  and the Standards' `AGENTS.md` and role guides refer to the prompt
  instead of restating them, with only their stack's part (the hook a
  protected change calls until the rest lands). A test renders every
  Standard and fails on eight words in a row of a rule. The prompt says
  what CI runs from the Unit's checks as its repository's CI applies them
  (`status.standard.checks`, sent as `THOPUS_CHECKS`): under `BeforeRelease`
  the implementer's own run is the change's only full check until a release.
  Each prompt names the style files `AGENTS.md`'s *Style guides* section
  lists on the base branch, its language's, its framework's and
  `principles.md`, never all of `docs/style/`. Under a harness that loads
  `AGENTS.md` by itself (Codex, OpenCode), the prompt says it is loaded instead of
  asking for the read; for a Unit in a folder, whose guide it doesn't load,
  the prompt asks. aws-standard still states its rules for a person
  working without the operator, marked as such.
- **An approach says how the harness runs for its role.** An Agent's
  `approach` is `default` (the default) or `lean`, named recipes in
  `model.Approaches`, never free-form flags, so no Agent can pass a CLI flag
  around the fence. `default` is what the harness does on its own: every
  built-in tool, and every setting source and MCP server it finds, so a
  person's `CLAUDE.md`, `.claude/settings.json`, `.claude/agents`,
  `.claude/skills` and `.mcp.json` in the Unit's repository reach every
  role. `lean` offers each role only the tools its work needs: the triager
  reads (Read, Grep, Glob); the reviewer, spec reviewer, verifier and judge
  read and run commands and edit no file; the planner edits and runs
  nothing; the implementer and spec writer have both; no role has the web
  tools. It loads only the repository's project settings, so `CLAUDE.md`,
  `.claude/settings.json`, `.claude/agents` and `.claude/skills` still
  reach the roles, and no MCP server, the repository's `.mcp.json` included
  (Claude Code: `--tools`, `--setting-sources project`,
  `--strict-mcp-config`). Under `lean` a tending round's planner gets only
  the parts of its guide (`PLANNER.md`) that round needs: the core (what it
  reads and writes, how an issue is written, the paths no issue may change)
  and how failed issues are answered, about 15 KB of 45, and is told the rest
  is in the file; a round with a new prompt gets it whole, as under
  `default`. Every lean role's prompt quotes `AGENTS.md` from the base
  branch instead of asking the agent to read it, without the sections the
  role doesn't use (`model.TrimAgentsGuide`): the *Review rules* reach only
  the reviewer and the judge, and the triager and the verifier get no
  *Lints* or *Style guides*. It quotes 4 KB of the Unit's slice of the open
  context, with its path, to the reviewer, the verifier and the judge,
  where `default` quotes 16 KB to every role. An Agent is one role's, so a lean triager and a
  default implementer are two Agents. `lean` is for `claude-code` and
  `stand-in`; the Agent's CEL refuses it on `codex`, `opencode` and
  `gemini-cli`, until a plan says how to narrow them, and on an external Agent, which the factory
  doesn't run. Under `lean`, a fix or send-back session resumes the
  round's session (Claude Code's `--resume`) and is told only the failure,
  since that session holds the round's prompt and the issue already (#25);
  under `default` each is a fresh session with the round's prompt again. It
  resumes only a session of the same sandbox run that has an ID and didn't
  hand off for size (a run that went on from a checkpoint at its check, and
  any run after a handoff, start fresh), and starts a fresh one when Claude
  Code no longer has the session. The sandbox gets the approach as
  `THOPUS_APPROACH`, and the run records it
  ([plans/done/harness-choice.md](plans/done/harness-choice.md)).
- **Context comes from the model:** the Unit itself, the Units it uses
  (`spec.uses`, saying which it bundles), read-only clones of their
  repositories, and `docs/project-notes.md`, the project's own word to its
  agents: the one in the Unit's folder, which the Unit's issues may write
  (#662), and the root's. A work kind's controller reads nothing of the Unit's Problem.
- **Evidence is never made up.** A criterion no sandbox can meet (a desktop,
  a device, an account) is left open with why, never faked; the operator
  files those as a `kind/by-hand` issue for a person.
- **A protected file without a person.** An issue needing a file a Standard
  protects (the Makefile, a CI workflow) gets a gated Task: the operator files
  a `kind/standard-change` issue, the waiting Task is `Blocked`, and the
  operator merges the reviewed change after its checks (a workflow on GitHub
  is a person's, *The fence*). It never weakens a
  check (no target, test, lint rule or CI job removed or skipped): the
  implementer stops with a `Blocked:` line instead. The agents' rules
  (`AGENTS.md`, `docs/agents/`), their Claude Code configuration (`.claude/`,
  `CLAUDE.md`, `.mcp.json`) and `.thopus.yaml`, at the root and in a Unit's
  folder, stay out of reach: a Problem's
  plan, the implementer's prompt and a published source leave them out, and
  only a person's commit changes them (the Standard's own release also changes
  `docs/agents/` and `.claude/agents/`).
- **A Task keeps its record:** `status.history`, `status.runs` per agent run,
  the cost (`status.costMilliUSD`) and tokens (`status.tokens`, with
  `largestSession`) its agents reported. A run whose agent reported tokens,
  on a model the manager has a price for (the chart's
  `manager.modelPrices`, US dollars per million tokens), gets a cost worked
  out from them, marked `costEstimated` on the run, in place of one its agent
  reported: Claude Code makes one up for a model it doesn't know (#601). A run
  whose model has no price costs what its [model server](#model-servers) asks. A run
  with no reported cost and neither price counts in `status.runsWithoutCost`. The chart ships no prices
  ([plans/harnesses.md](plans/harnesses.md), decision 7). `WaitingForSlot` says it waits for
  an agent slot, `WaitingForEnvironment` for a test environment (*Test
  environments*), and `BaseRed` that it waits for `main`'s checks to pass. Cost & performance charts the runs against their Agent's
  `sessionTokenLimit` ([plan](plans/done/token-chart.md)): the line and the
  "Past the limit" counts use the Agent's current limit and the Task's current
  Agent, since a run records neither, so changing either rejudges past runs.
- **A long session hands off.** Past its Agent's `sessionTokenLimit` (default
  130000) a session writes where it stands and stops; the runner, `thopus-agent`,
  starts a fresh one with that note (`status.tokens.sessionHandoffs`).

### The fence

The sandbox pod has no ServiceAccount token and reports through its
termination message. A per-Unit bot user on the Git host writes to that
repository only. `main` takes no pushes: only the operator merges, the
reviewed commit only; the Git host refuses changes to the platform's and the
Standard's protected files (the gated merge aside) and keeps `v*` tags to the
operator. A per-project NetworkPolicy allows only cluster DNS (where `--cluster-dns`
says it runs; kube-dns in kube-system by default), the Git host and public
HTTPS. Public leaves out 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 and
169.254.0.0/16, always, and the ranges the install adds (`--closed-range`, the
chart's `closedRanges`, 100.64.0.0/10 by default): a setting that only
tightens, so a block with public addresses is refused, and DNS, the model
proxy and a Git host in the cluster keep their own rules (#756,
[plans/done/fence-gaps.md](plans/done/fence-gaps.md)).
Each run has a deadline. The factory's token never enters a sandbox: a
sandbox on the shared token reaches Claude through the model proxy in the
release namespace, which adds the token to the agent's requests, and the fence
lets it reach the proxy alone
([plans/done/model-proxy.md](plans/done/model-proxy.md)). Other vendors' keys
and models the user hosts go the same way: the proxy forwards a path under
`/upstreams/<name>/` to the upstream of that name (the chart's
`agents.modelProxy.upstreams`; `openai` and `gemini` by default), adds that
upstream's own key from the same Secret, drops every credential header the
sandbox sent, and answers 404 to a name it doesn't have, so no vendor's key
reaches another vendor. The fence still keeps a sandbox off private
addresses; a model served in the cluster is reached through the proxy, whose
egress is the cluster's to allow ([plans/harnesses.md](plans/harnesses.md)).
The names a person added (*Model servers*) are upstreams too, under rules of
their own.
The token's one
place is that Secret in the release namespace; the operator never copies it
into a project namespace, and deletes the copies an earlier release made. An
Agent naming a Secret of its own gets that Secret's keys as the sandbox's
environment, readable inside it. A test environment a run leases runs the
agents' code too and is fenced the same way (*Test environments*); the
sandbox fence lets out one more port, `thopus-env`'s, to the project's own
environment pods.

#### Model servers

Whoever may set the model keys may add a model server without the installer
(#994, [plan](plans/done/everyday-settings-in-the-ui.md), step 14). The list is the
ConfigMap `thopus-models` in the release namespace: a key per server, named for
it, whose value is JSON.

```json
{"url": "https://llm.example.com/v1", "auth": "bearer",
 "price": {"input": 1.25, "output": 10, "cacheRead": 0.125, "cacheWrite": 1.25}}
```

`auth` is an upstream's (`bearer`, `header:<Header>`, `none`), and `none` when
it is left out. A price needs `input` and `output`; a cached token without a
price of its own costs what the input does. The proxy and the operator both
mount the ConfigMap and read it with one reader (`internal/modelproxy`), so a
change is there about a minute later, and both take the same servers from it.
The install's upstreams (`agents.modelProxy.upstreams`) win over a server of the
same name.

- **A key goes only to the address it was stored for.** An entry names no key. The
  proxy works out the name in the Secret: `server.<name>.` and the first 20 hex
  digits of the SHA-256 of the `url` as it is written. An entry with a new address
  so has no key, and the proxy answers 503 until somebody sets one. An entry
  can't ask for another server's key either.
- **An address inside is refused.** The proxy looks the name up itself, checks every
  address it gets and dials the one it checked, so a name can't change its answer in
  between. A private address needs the install's word, `agents.modelProxy.privateServers`:
  addresses, blocks, host names or `*.<domain>`. This machine, link-local addresses with
  the cloud's metadata among them, and the cluster's API are refused whatever that
  says. The answer is 502 and says which of the two it is; the address is in the log
  alone. The install's own upstreams are the installer's word and pass as before.
- **A broken entry keeps its last good one**, and the log says so once, without the entry's
  text: somebody may have pasted a key. The other entries follow the list. An
  entry that is removed is gone at once. One that never could be read answers 503.
  A restart forgets the last good one.
- **Who may write it:** the holders of `<ui>-credentials` (*Model keys, write-only*), `get` and
  `patch` on this one name. The chart makes it, without `data`, so an upgrade leaves the
  entries. An agent's sandbox has no ServiceAccount token, and no project's
  ServiceAccount has the right.
- **The page** is *Settings*, *Model servers* (`ui/model-servers.mjs`), and each read and write is made as the person.
  A write changes one entry, and is refused when that entry isn't the one the page showed. The entry is
  written before its key; the key's write takes away every other key of that name, so a changed address leaves
  none behind, and the page says when that second write fails. A server that has a key needs it typed again for a new
  address. An entry that can't be read is named, and its text never sent. A server may be removed while agents
  use it, after the page named them: one may have to stop at once. The install's upstreams, `privateServers` and the
  Secret the proxy reads are worked out from the proxy pod's arguments, which the UI can read for *Health*; where it can't, the
  page says less. The rules above stay with the proxy: the page only says early what it can.
- **No price is not a price of 0.** A price by model (`manager.modelPrices`) wins over the
  server's. While a budget limits a Task's runs (its Crew's, its app's or project's
  day, its Benchmark's or its Scorer's), a run on a server of the list with neither
  price doesn't start: the Task waits with `ModelNotPriced`, and a person gives the price, 0
  when it costs nothing, or takes the budget away. Claude Code reports a cost
  of its own, which counts, so it doesn't wait. A price that is taken away while
  a run works leaves that one run without a cost.

**The operator uses only the accounts it made** on Gitea, for a Unit's agents and for a
Problem's planner. A person who signs in to that Gitea keeps their account, whatever its name.

- *How it knows them.* By what only a site administrator or Gitea itself writes of an account,
  never its holder: it is a local one (`source_id` 0), restricted, with its own name as
  `login_name`; nobody ever signed in to it (`last_login`, which Gitea sets at each sign-in and
  never clears); and it has no SSH key. Every release since v0.32.0 made its accounts so and kept
  their passwords nowhere, so an upgrade asks nothing. An account that somebody signs in to
  is never an agent's, whatever else Gitea says of it.
- *Where that is kept.* In Gitea's own row of the account, and nowhere else. A backup of Gitea
  holds the account and the proof together, so whichever is restored, they agree. A note in the cluster,
  such as Gitea's ID of the account, could outlive the account it was about: a Gitea restored from an
  older backup gives the same IDs again. The Secret with the bot's token is no proof either, so
  the operator asks Gitea before each run.
- *Any other account* of that name stays as it is: no password, right, token or
  deletion. No run of that Unit starts, and its Task says `AgentAccountNotOurs` with what to do; a Problem is
  `NeedsInput`. Other Units go on. Once the account has another name or is gone, the
  operator makes its own, with a new token. A deleted Problem leaves such an account behind.
- *One account, one holder.* Two projects can give their agents one name: unit `c` of project `a-b`
  and unit `b-c` of project `a` both read `a-b-c-agent`. The account's description on Gitea says
  whose it is, by project and unit, which only an administrator writes: an agent's token can't. Who comes
  second, a Unit or a Problem's planner, gets a name that ends in a hash of its own, and keeps it when the
  first name gets free. A Unit is never told to be named otherwise, as neither a Unit nor a project can be
  renamed.
- *A name is at most 40 characters*, as Gitea wants, so a long project's name is shortened in it. The factory
  knows its agents by either form.
- *An account of a release until v0.34.1* has no such note. It is the Unit's on whose repository it works, and
  gets the note at that Unit's next run, with its token as it is. Where two worked as one, the first to run
  keeps the account; the other gets its own, and the shared one loses its right to the other's repository. The
  operator tries a Unit's token before each run and mints another when Gitea no longer takes it.
- *Ending an agent's access* deletes its account. One that Gitea doesn't delete, as something there still
  belongs to it, loses its tokens and its repositories and is locked, so its access ends all the same, also when
  a call breaks off and is done again. The account's description says that the operator ended it, by which it tells
  its own lock from an administrator's, which it leaves. The account stays its holder's: given access again, it is
  opened with a new token, once nothing it had is left.
- *The access ends with the Unit, on every host.* Before a Unit's agents get access the operator puts the
  finalizer `factory.thopus.io/unit-agents` on the Unit, and gives none to a Unit that is being deleted or on its
  way to another repository. A deleted Unit's agents lose their access before the Unit goes, and its repository
  stays; a Unit that moves loses it in the repository it leaves, and gets it in the new one at its next run.
  On Gitea the account ends, as above; on GitLab the project access tokens are revoked, and on GitHub the
  installation token. An access that another holder has too stays theirs. When the host can't be asked, or
  fails for ten minutes, or the namespace is terminating, the Unit goes all the same and an Event names the
  account left there (`AgentAccessLeft`). All of a Unit's Agents work as its one account, so an Agent that is
  deleted leaves the others theirs. The access of a release that put no finalizer on ends the same way: the operator
  puts it on each Unit whose agents have a Secret ([plans/done/nothing-left-behind.md](plans/done/nothing-left-behind.md)).
- *An agent makes no repository, fork or organization.* It works in the repository it is given, inside the cluster
  and outside, so its account may make none, one of an earlier release from its next run on. The chart's Gitea counts
  a fork as a repository (`ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT` is `false`). People's accounts have no limit, so they
  fork as before. A Gitea that the user runs has its own setting, and the rule above needs none.
- *The account of a person's own AI* (#962) is another kind, and neither is ever used as
  the other. Its `login_name` is a mark that holds the Agent's `uid`,
  and no name can be one. The operator finds it by that mark alone.
- *Only Gitea has this question*: a GitLab project access token and a GitHub App's token belong to
  no account whose name somebody else could have.

A cluster can take a NetworkPolicy and ignore it, so the operator looks (#778,
[plans/done/fence-noticed.md](plans/done/fence-noticed.md)): at its start, each hour
(`--fence-check-interval`) and when the nodes change, three short-lived pods of
its own image in its own namespace. One listens; one dials it under no policy,
one under the agents'. Only a control that got through beside a fenced pod
that didn't counts as enforced; a fenced pod that got through is an open
fence; anything else is a check that couldn't tell, and says why. No two of
the pods have the same name up to the last hyphen: the Amazon VPC CNI's
network policy agent tells pods apart by no more than that, and would put the
control under the fenced pod's policy (#914). Each
Project's `FenceEnforced` condition has the answer, and the UI asks once for
the install. `--unfenced-agents` says what agents do meanwhile: `run`, the
default, so an upgrade stops no install, and each Task whose agent ran on an
open fence keeps the condition `Fenced` False; or `hold`, and no run starts or
resumes in the cluster (`FenceNotEnforced`) until a check found the policies
enforced.

On GitHub the Git host's part of the fence is made of other pieces
([plans/done/github-host.md](plans/done/github-host.md); a GitProvider of
`provider: github` reaches it since that plan's step 8, #81). There is no bot user: an agent's credential is
an installation token of a GitHub App, minted for the one repository with
the permissions to write its contents, open its pull request and read its
issues, and no other. The operator acts with the GitProvider's own token,
of an account that administers the owner's repositories, never as that App:
GitHub tells accounts apart, not tokens, so the rulesets that keep `main`
and `v*` tags to the operator let the administrators past and nobody else,
and the pull request the App opened is one the operator's account may
review. GitHub itself refuses a push that changes a workflow from a token
without the `workflows` permission, which an agent's token never has. So
`.github/workflows/` is a person's there (`model.CI`'s `PersonPaths`, #756):
problem.md and the implementer's prompt say it, a plan asks for such a change
only in a `kind/by-hand` issue, and a round that made one ends its Task
`Blocked`, naming the files, with nothing pushed. The
Standard's protected paths and its checks are no setting of a branch there:
the operator's merge checks the pull request's files and its checks itself,
against a rule only an administrator of the repository can change. What
differs from Gitea: a credential lives an hour and is minted again for a
longer run; one minted before the operator restarted can't be revoked and
runs out within that hour; and a person who administers the repository is
held by nothing of this, on GitHub as on any host. A GitProvider whose
Secret holds a token and no App scaffolds and reads issues, and its agent
access says `NeedsGitHubApp`: a person's token never reaches a sandbox.
GitLab tells only when asked for a token whether it makes project access
tokens, so there the Task says it (#685): its `Progressing` is False, reason
`NeedsProjectAccessTokens`, with GitLab's own words and never a token, and the
operator asks again each minute.

### The CI fence

CI runs the agents' code too. A job running a Unit repository's code runs
in an environment made for it and thrown away; holds only its job token and its
repository's secrets; shares nothing writable with another project's jobs or a
release; and reaches only DNS, the Git host (and its registries) and public
HTTPS. Every CI adapter meets this or says which part it can't
([plans/done/ci-runner-isolation.md](plans/done/ci-runner-isolation.md)).

The Gitea runners meet the network and the token: a NetworkPolicy on their pods
(`app.kubernetes.io/component: ci-runner`) lets nothing in and only cluster
DNS, Gitea's port 3000 and public HTTPS out, and the registration token goes
only to the init container; `make validate-yaml` checks both. Its DNS peers
are the chart's `clusterDNS`, the same entries the operator gets as
`--cluster-dns`, so a cluster whose pods resolve through NodeLocal DNSCache or
through DNS in another namespace sets it once for both fences (#1257); `closedRanges` closes the same ranges
in both (#756). The `image` runner builds
release images (#1069) with rootless BuildKit: its job container alone runs
seccomp and AppArmor `Unconfined`, which BuildKit's user namespaces need, as uid
1000, never privileged, with no added capability and no node directory;
`make validate-yaml` checks that too. Each job starts its own BuildKit, its
state in the job's temporary directory, removed from inside BuildKit's user
namespace when the build ends, since the runner outside it can't remove a file
a `RUN` step gave another user.

A project's checks run on its own pool of single-job runner pods, which the
operator keeps in the project's namespace, one pool per label the project's
GitProvider `ci` block names, registered `--ephemeral` to the project's Git
organization so each pod takes one job and ends. The operator deletes an
ended pod and starts a fresh one; the pool goes with the Project: once the
Project is gone, or its namespace is being deleted, the operator deletes every
pool pod and lets the kept records go at once, since no Task is left to read
them (#1697). It can't wait for the Project then: Kubernetes 1.33 and later
delete a namespace's pods before anything else in it (#361). The pool
follows its `ci` block: an idle pod above a lowered `size`, or built from
another `image` than the block now says, is replaced, a busy one once its
job ends, and a dropped block takes the pool's Secret, ConfigMap and
NetworkPolicy with it (#1700). A pod
that failed on its own (its registration or its runner ended non-zero) is
replaced only after a backoff, 10s doubling per failure in a row up to 5
minutes, until a pod runs its job. So is a pod that holds its place without a
runner that takes jobs (#1023): one whose runner hasn't started within
`--ci-runner-start-limit` (30 minutes, for a slow image pull), and one whose
started runner the Git host hasn't listed for 5 minutes. A pod whose runner has
a job is never replaced, and a list the host didn't give changes nothing;
`CIRunners` says what a pool waits for. A GitProvider whose host gives no
registration token keeps its pods, gets none added or replaced, and the
Project's `CIRunners` condition says `ProviderUnavailable` until the host
answers (#1699). The pods
sit under the project's own CI NetworkPolicy (no ingress; DNS, the Git host's
namespace and public HTTPS out), hold no ServiceAccount token, get the
registration token only in an init container, and the `go` label's pods
mount a Go build cache of the project's own: a claim the operator keeps in
the project's namespace when it has a StorageClass for the caches, owned by
the Project, and none otherwise (#120). Releases get no
cache a job wrote: a release builds signed artifacts, so gitea-release's
release job runs on `go-release`, whose pods (`freshGoCache`) start from the
image's warm Go cache copied into an emptyDir of their own, mount no
shared cache and keep nothing (#1141). The shared runners
Helm installs register to the templates organization and serve the
templates' checks only; the GitProviders the chart renders carry a pool of a
`base`, a `go` and a `go-release` runner, the labels the templates' checks
and releases run on, so an install needs nothing added for a project's
checks and releases to run. No project gets a pool of `image` runners (#685): BuildKit needs
seccomp and AppArmor `Unconfined`, the pool's pods run the agents' code in the
project's namespace, and Pod Security `baseline`, which every pod the operator
starts there keeps to, refuses both. Loosening them would widen what a project's
CI may do on a shared node, so the factory refuses instead, and early: a `ci`
block that names `image` gets no pool for it (the Project's `CIRunners`,
reason `ImagePoolRefused`), and a Ready Unit whose release builds an image on a
GitProvider with a runner pool says `ImageRunner=False`, reason `NoImageRunner`,
and is under "Needs you", until a runner registered to the project's Git
organization takes the label. A person registers that one, outside the project's
namespace ([operate/gitea.md](operate/gitea.md#build-container-images)). Only the
organization's runners are read, not those of the whole Git host.

Who cancelled a job is read from its pod: a pod that
ended its one job on its own after the cancel was a person's; one deleted,
evicted or killed before its job ended was the runner's, and the Task reruns
the checks at no cost to a round (`model.Canceller`). The isolation left is
a node's: the pods share it with everything else on it
([getting-started](getting-started.md#what-the-factory-trusts)).

### Test environments

Work that needs a tool the agent sandbox lacks (a browser and its system
libraries, a phone emulator, a GPU, macOS) gets it from a
**TestEnvironment**, not from a person
([plans/done/test-environments.md](plans/done/test-environments.md)). A
TestEnvironment is a named set of tools in a project's namespace, such as
`browser`, `android` or `godot` (`v1beta1`, as every kind): a one-line
`description` for people and agents, exactly one provider member (`local`,
`aws` or `deviceFarm`; CEL), and `limits`. Its status lists the live leases (holder,
since, state, cost so far), what they cost today, and `Ready`: a local
member's image is pinned and the project's fence for its pods exists; a
remote member's `CredentialsValid` is True.

- **Who asks.** A Standard or a Framework lists names in
  `spec.testEnvironments`, and its Units' runs get each one the project
  has; one the project lacks gives the Unit `TestEnvironments=False`,
  reason `NotInProject`, a Needs-you item, and the runs go on without it. An
  issue asks with a label `env/<name>`, which the triager or planner sets;
  that ask is required: a Task whose issue needs an environment the project
  lacks waits, reason `WaitingForEnvironment`, message `NotInProject`,
  costing no try, until a person adds it.
- **When a lease is held.** One lease per agent run that needs it: the
  implementer's and the verifier's runs; the reviewer, triager, spec writer
  and planner get none. The operator leases before it makes the run's
  sandbox and returns the lease when the run ends, fails or is suspended
  (paused, agent unavailable, interrupted); a resumed run leases again.
  Waiting for a lease costs no round. An environment keeps no state between
  leases, so letting one go loses nothing.
- **How the sandbox uses it.** The sandbox gets `THOPUS_ENV_<NAME>_URL` and
  `_TOKEN` (and `_CA`, the certificate an environment over public HTTPS is
  pinned to) per lease, and runs `thopus-env run <name> -- <command>`. That
  sends the working tree's tracked and untracked, not ignored, files (512 MiB
  at most), runs the command in the same folder of a fresh `/work`, streams
  its output and exit code back, and writes the files it changed or added,
  the ignored ones left out, into the sandbox's tree, where the agent commits
  them. The environment runs `thopus-env serve`, a static binary an init
  container copies in from the thopus-agent image, so any image with the tools
  works; within a lease its own background processes (an emulator booted
  once) keep running.
- **The fence.** An environment runs the agents' code, so it is fenced like
  a sandbox. A local lease is one pod, from the environment's image, with no
  ServiceAccount token, no user Secret, not privileged, its devices only
  through the cluster's device plugins (`local.devices`, a setting), and the
  lease's deadline as its own. The project's NetworkPolicy
  `thopus-test-environment` selects `app.kubernetes.io/component:
  test-environment` and lets in only the project's agent sandboxes, on
  `thopus-env`'s port, and out only cluster DNS and public HTTPS: no Git host,
  no model proxy, no private range, the install's `closedRanges` included, as
  in an `aws` machine's security group. Each lease has a token of its own, which
  the operator makes and gives only to the run that holds the lease, so one
  Task can't use another's environment. A remote environment is reached over
  public HTTPS on port 443, which the sandbox fence lets out already, with
  its certificate pinned: the certificate itself, which the lease's token
  makes on both sides, not a host name. An `aws` machine gets no instance
  role and no SSH key, its metadata service is turned off before a run gets
  it (on at boot only to hand the machine its user data, IMDSv2, one hop),
  and its security group, the operator's own and its only one, lets in only
  `thopus-env`'s port and lets out only DNS and HTTPS to public addresses.
- **The chart's browser.** The seed makes a local `browser` in each
  project it sets up (`testEnvironments.browser.enabled`, on by default),
  on the release's `env-browser` image, with no CI pool: a fresh install
  handles a picture script with nothing added, and a lease costs nothing
  until a run asks for one.
- **The port and its providers.** `ports.TestEnvironments` leases, reads,
  returns and lists leases (*Factory components*); `cmd/main.go` maps each
  member to its provider. The local provider makes a pod per lease (never a
  Deployment: no lease sees the last one's leftovers) and costs nothing. A
  remote provider's credential is a Secret only the operator reads
  (`aws.credentialsSecretRef`, a `cloudFormation` DeployTarget's keys, and
  `aws.account`, which a key of another account is refused against:
  `CredentialsValid` False, and a run that needs it waits,
  `CredentialRefused`). The aws provider launches an EC2 machine per lease
  from the environment's AMI in its subnet, tagged with the lease, its
  holder and the environment, so a restarted operator finds it; its user
  data downloads `thopus-env` (the chart's `testEnvironments.toolsURL`,
  checked against `SHA256SUMS`), serves it with TLS, and shuts the machine
  down, which terminates it, at the lease's deadline; `Return` terminates
  it, and deleting the environment terminates its machines and deletes its
  security group. A lease costs the instance type's on-demand price, read
  from the AWS Price List, for the time it is held. An EC2 Mac runs on a
  dedicated host, which EC2 bills for 24 hours at least: the provider
  allocates one only when every host it keeps for the environment is busy,
  keeps each for `aws.mac.keepHostHours` from its allocation (at least 24),
  waits for one being scrubbed rather than allocating another, and releases
  a host past its kept time once no machine is on it; the lease whose
  machine is the first on a host counts the host's price for its kept hours
  at once, and a lease on a host kept costs nothing until they are over.
- **Test packages on real devices.** A `deviceFarm` environment runs an
  app's test packages on AWS Device Farm's phones, not commands. The run
  can't reach the operator, which holds the credential, and the credential
  never reaches the run, so the run asks over its Git host: `thopus-env test
  <name> --type <type> --app <file> --tests <file>` pushes a request commit,
  the request signed with the lease's token, the app and the test package,
  its parent the run's commit, to the lease's branch `thopus-env/<lease>`,
  which is the lease's endpoint (`git:thopus-env/<lease>`). The operator
  reads it on its poll, as it reads CI's checks, starts the run on the
  environment's device pool when the token signed it and the day's budget
  allows, pushes the report (each device's result, the tests that didn't
  pass) and the screenshots and logs to the same branch, where thopus-env
  writes them into the run's working tree to commit, and comments the
  outcome on the Task's pull request, where the reviewer and people see it.
  A lease holds no device: it is a tag on the Device Farm project, and costs
  its runs' metered device minutes; returning it stops its runs. It runs no
  CI jobs, nor does an EC2 Mac: CEL refuses their `ci`.
- **Limits.** `limits.maxLeases` (default 2, at most 16) bounds the live
  leases; a run past it waits, `WaitingForEnvironment`, `AllLeased`.
  `limits.maxLeaseMinutes` (default 180, the agent run's own deadline) ends a
  lease that outlives it. A remote member needs `limits.budgetUSDPerDay`;
  past the day's budget no lease starts (`OverBudget`, a Needs-you item) and
  leases held finish their run. The operator returns any lease whose holder
  no longer lists it.
- **CI on the same tools.** An environment with `ci.size` adds a runner pool
  for the label `env-<name>` to the project's Gitea Actions pool, built from
  the environment's image and devices under the CI fence, so a Standard's
  workflow runs on `env-browser` what the agent ran with `thopus-env run`.
  Each pod registers, and gets its runner copied in, from `ci.runnerImage`,
  else the image of the GitProvider's first runner; the jobs run on the
  environment's image. A `ci` block that names `env-<name>` itself makes
  the Project's `CIRunners` False, reason `LabelClash`. A remote
  environment's `ci: {}` keeps no idle runner: for each `env-<name>` job of
  the GitProvider's owner organization that waits, within the environment's
  limits and the budget it shares with the runs, the operator registers an
  ephemeral runner for one job and leases a machine that runs it. The
  registration token never leaves the operator; the machine gets the
  runner's own credential, which takes that one job and goes with the
  runner when the job ends, and the operator deletes the runner when it
  returns the lease. The machine serves `thopus-env` only until its metadata
  service is off, then starts the runner, and shuts down, which terminates
  it, when the runner exits. The lease's holder is the runner
  (`ci/<GitProvider>/<id>`), held while it runs its job, or waits to take
  one while one waits, or starts (20 minutes); the operator returns it once
  its job ended or none is left for it. The machines reach the Git host at
  the GitProvider's `ci.giteaActions.publicURL`, else its `url`, when that
  is `https://` on port 443 at a public host, the one port their fence lets
  out; the chart's in-cluster Gitea has neither, so remote CI is off until
  a person gives it. The environment's `CI` condition says whether it runs
  jobs (`Serving`) and why not (`NoGitProvider`, `NoPublicAddress`,
  `LabelClash`, `Unsupported`, `Unreachable`, `OverBudget`).
- **By hand only for a person.** The implementer's and verifier's prompts
  list the run's environments, with each one's description and how to use
  it, and the guides say that a criterion a listed environment can check is
  never one "no sandbox can" meet. The planner's and triager's workspaces list
  the project's TestEnvironments, and they label `env/<name>` where they
  would have filed `kind/by-hand` for missing tools. `kind/by-hand` stays for
  accounts, settings, hardware no environment has, and other people's work.
- **In the UI.** The Project page lists the project's TestEnvironments, each
  with `Ready`, its live leases against its limits and who holds each,
  today's spend against its budget, a remote one's `CredentialsValid` and
  `CI` in words when False, and a `deviceFarm` one's test runs; each has a
  page of its own, read only, which names a remote one's credential by its
  Secret only. A Task's page shows
  the leases its run holds, the environments its runs leased, and why its
  run waits for one.

## Crews and releases

A Crew per Unit names the implementer and reviewer Agents, polls the
repository's `status/ready` issues and starts up to `parallel` Tasks (one by
default; `Blocked` ones don't count), with three tries per issue.
`spec.paused` stops new starts; running Tasks run to their end, unless
`spec.pauseRuns` pauses them too. A pause, the Crew's or its Problem's, holds
from the next Task: the Crew reads both again right before it creates one.
`spec.taskBudgetUSD` caps what one Task's agent runs may cost, in US dollars,
summed from what its agents report; at the cap the Task starts no further
run (`OverBudget`) until the cap is raised, and unset means no cap. A Problem
may set the cap and the approval rules of all the Crews it made ([Crew
defaults](#problems-an-idea-in-plain-words)), and a [daily
budget](#problems-an-idea-in-plain-words) for its whole app.

- **Pausing runs.** `spec.pauseRuns`, which CEL allows only with `paused`,
  pauses the Crew's running Tasks at their next tool boundary. The operator
  sets the annotation `factory.thopus.io/pause: <reason>` on the pod template of
  each running Task's Sandbox, the one thing it changes under a running
  agent; Agent Sandbox copies it onto the pod, and the pod sees its own
  annotations through a downward API volume at `/etc/thopus-agent/podinfo`.
  thopus-agent's `pause-guard` hook stops the agent after its current tool (a tool
  still running five minutes on is ended as on `SIGTERM`), saves a `clean`
  checkpoint and reports `Paused`. The operator counts what the run cost so
  far, suspends the Sandbox as it does an interrupted run's and drops its
  shutdown time, so a pause may last as long as it likes; the Task gets
  `Paused=True`. A pause costs no round, rerun or resume, and starts no run
  and resumes none of the Task's until it ends; checks and merges go on. A
  paused run that can't resume (its Sandbox expired first) runs its step
  again, still with no rerun spent.
  Unsetting `pauseRuns` resumes each paused run in place. A run in a Sandbox
  without the checkpoint volume isn't asked: it runs to its end. The Crew's
  `Paused` condition names the Tasks still stopping.
- **Order.** An issue waits for its Git host dependencies. `priority/urgent`
  goes first, never past `parallel`, which is a hard cap; then a Standard
  change a `Blocked` Task waits on; then releases, due first first, the next taking places the
  current can't use; then undated milestones, then none.
- **A try continues an open pull request.** A failed Task's pull request stays
  open while a later try may continue it on that branch, with its feedback
  (`status.continues`); the operator closes it, saying why, once none will.
- **Routes by label.** `spec.routes` sends issues with a label to another
  implementer, reviewer or verifier (`kind/docs` to a cheaper model); per
  role, the first matching route wins, else the Crew's Agent. The Task
  records the Agents it got. A missing Agent leaves the Crew `Ready=False`,
  `AgentNotFound`.
- **Triage** (`spec.triager`). With a triager, the Crew starts one Triage
  Task (`kind: Triage`) at a time for the lowest open `status/proposed`
  issue outside the `Later` milestone that no Triage Task has decided. The
  triager reads the issue, as data like every agent, and a clone of main it
  pushes nothing from. Beside the issue its prompt lists, as data between
  markers, the repository's other issues by number and title: the open ones,
  then the newest closed ones, at most 100 with room kept for 30 closed
  (#556). It reports one decision: `ready` with an
  *Acceptance criteria* checklist, `spec`, `park` with the question a person
  must answer, or `duplicate` of one of the listed issues it names. The operator comments the
  reason and acts: `ready` writes the checklist into a body that has none and
  labels `status/ready`; `spec` labels `status/needs-spec`; `park` labels
  `status/needs-human` and asks the question; `duplicate` closes the issue.
  Whatever it decides, the triager may call the issue's change high-risk
  (`"risk": "high"`): done wrong it would be costly or hard to undo, as a
  change that migrates or deletes data, changes who may do what, handles
  money or breaks an interface others build on. The operator labels such an
  issue `risk/high` when it stays open, says so in its comment, and never
  takes the label off; a person may set it too. The label decides nothing:
  the Crew's approval rule that names it says what the change needs
  (*Approval rules*).
  An issue a person closed or relabelled meanwhile keeps that. The Task ends
  `Merged`, as a Plan Task does, with the decision, its reason and what was
  done in `status.triage`. A person can answer a parked issue's question
  from chat (*Chat*), as the Task's `factory.thopus.io/answer` annotation:
  the operator comments it on the issue ("<person> answered in chat: …"),
  labels the issue `status/proposed` again unless a person moved it
  meanwhile, and records who in `status.triage.answeredBy`; a parked Task so
  answered decided nothing, so the Crew triages the issue again, with the
  answer on it. One answer is taken; an answer to no question, or naming
  nobody, is left as it is. A failed run fails the Task with a comment and
  leaves the issue `status/proposed`; the Crew tries again, three Triage
  Tasks per issue in all. A triage costs the issue no try and takes no place
  from `parallel`; deleting a Triage Task has its issue triaged again.
  Without `spec.triager`, people triage.
- **Spec** (`spec.specWriter`). With a spec writer, the Crew starts a Spec
  Task (`kind: Spec`, `<unit>-<issue>-spec`) for an open
  `status/needs-spec` issue as it starts an Implement Task for a ready one:
  in the same order and within `parallel`, with three tries of its own; the
  issue needs no acceptance criteria yet. It runs the implement flow with
  the spec writer's prompt (and a Standard's `docs/agents/spec-writer.md`):
  the agent writes `docs/specs/<issue>.md`, the problem, the approach and an
  *Acceptance criteria* checklist, and nothing else. thopus-agent refuses a
  round that changes another file, and so does the operator, once the
  round's checks pass, for a pull request with another file or a spec
  without criteria, as a scope refusal: two in a row stop the Task. The pull
  request is titled `Spec: <issue title>`, doesn't close the issue, and the
  issue is labelled `status/spec-review`. Its reviewer judges the spec as a
  plan, with the spec reviewer's prompt and a Standard's
  `docs/agents/spec-reviewer.md`. Once CI and the reviewer pass it,
  the Task waits at its review point, phase `AwaitingApproval`, with a
  `NeedsYou` condition and the reviewer's approval on the pull request; it
  takes no place from `parallel` meanwhile. `spec.specApproval: Person` (the
  default) merges it once a person, not the operator's user or an agent bot,
  approves the reviewed commit on the Git host, or from chat (*Chat*): the
  Task's `factory.thopus.io/approve-spec` annotation naming that commit, which
  the UI's *Decisions* pane also writes for a person signed in with OIDC
  (*UI actions*); a
  person's request for changes, a review on the Git host or the
  `factory.thopus.io/spec-changes` annotation (`<commit> <text>`), starts the
  next round with their words, and outweighs any approval. A word from chat
  counts as the person its `-by` annotation names, which the admission policy
  holds to whoever wrote it; one about another commit, or naming nobody,
  counts for nothing and the Task's condition says so. `Reviewer` merges on
  the reviewer's approval alone, with no wait. A push to the branch is checked
  and reviewed again. After the merge the operator writes the spec's
  criteria into the issue's description, in place of any it had, with a link
  to the spec, and labels it `status/ready`, so the Crew builds it; the issue
  stays open, and `status.spec` records who approved (`approvedInChat` when
  from chat) and what was done. A
  person who closes the pull request unmerged declines the spec: the Task
  fails (`SpecDeclined`) and the issue goes back `status/needs-human`.
  Without `spec.specWriter`, people write specs.
  A spec is the design step; there is no designer (#737). The design team of
  v5 ([plans/done/design-team.md](plans/done/design-team.md)) was planned
  before specs and never built: no Crew ever had a designer. So the chart
  makes no `designer` Agent, a Problem's `spec.agents.designer` is read by
  nothing and stays only as `v1beta1` loses no field, and `status/design` is
  no label of thopus's: a plan's issue that has it is held to the same rules
  as any other and filed `status/ready`, and one a person files is left alone.
- **Verify** (`spec.verifier`). With a verifier, the Crew's Implement Tasks
  name it in `spec.verifierRef` (a route's `verifier` takes its label's
  issues, even in a Crew without one). Once the reviewer approves, the
  review's approval goes on the pull request, what it left for the merge
  (follow-ups, open criteria) is kept in `status.review`, and the Task
  enters `Verifying` in the same round: the verifier runs in a sandbox of
  its own (role `verify`) on the reviewed head, which pushes nothing. It
  builds and starts the change the way the repository says (`make verify`
  when the Makefile has that target, else its README), exercises each
  acceptance criterion against what runs, and reports in the review's
  verdict format: `approve`, or `changes` with each failing criterion and its
  evidence, the command it ran and what that printed. A Standard's
  `docs/agents/verifier.md`, read from the base branch, guides it; without
  one the built-in prompt applies. `changes` goes on the pull request as a
  request for changes and starts the next round with the evidence as its
  feedback, as a reviewer's does (same rounds, `maxRounds`); `approve` merges
  the change as a review's approval does, taking in a main that moved
  without a second verification. A criterion no sandbox can meet stays open
  with why, never faked, and goes to the by-hand issue with the review's.
  A verifier run without a verdict runs again at no round, and the third in
  a round fails the Task, as a reviewer's does; its outages, pauses and
  interruptions are handled as any run's. `status.verification` keeps the
  verdict, the summary, the head it ran and the criteria it left open; the
  history shows the `Verifying` steps. A spec
  and a Standard change are never verified (CEL refuses a `verifierRef` on
  any Task but an Implement Task without `allowedProtectedPaths`): a spec has
  its own review point, and a Standard change's gated merge needs the
  approval of a review run that still lasts. Without a verifier, the
  reviewer's approval merges.
- **Approval rules** (`spec.approval`,
  [plans/done/approval-rules.md](plans/done/approval-rules.md)). An ordered
  list of up to 16 rules says which changes wait for a person and which
  merge on CI alone. A rule has `require` (`Person`, `Reviewer` or `None`), and what it
  is for: `labels` (the issue has one of them), `changedLinesOver` (the pull
  request adds and deletes more lines than that) and `paths` (a file, a
  folder ending in `/`, or a pattern in which `*` is any run of characters:
  `*.md`). Each changed file takes the first rule that is for the change and
  matches the file, a rule without `paths` matching every file; a file no
  rule matches needs `Reviewer`. The change needs the strictest of what its
  files need, `Person` over `Reviewer` over `None`, so a rule can only
  loosen the files it names. A pull request with more files than the Git
  host lists never gets `None`.
  The rules hold for every change to a Unit, however its Task came
  ([plans/done/rules-hold-for-every-change.md](plans/done/rules-hold-for-every-change.md)).
  A Task its Unit's Crew started has that Crew's rules, and a Crew with none
  of its own has its app's (`Problem.spec.crewDefaults.approval`). A Task a
  person started, or one whose Crew is gone or is another Unit's, has the
  rules of the Unit's Crew, and the app's where the Unit has no Crew. Such a
  Task names its own reviewer, so it needs `Person` in place of `Reviewer`
  when that isn't the Crew's reviewer, or the Crew's verifier doesn't verify
  it; and always when the Unit has several Crews whose rules differ. A rule
  that says `None` still merges it on CI. The cost cap and the pause stay
  those of the Crew that started the Task: they limit what a Crew does by
  itself.
  A part that is split from another keeps what guarded its code
  ([plans/done/a-split-keeps-its-rules.md](plans/done/a-split-keeps-its-rules.md)).
  As the operator makes the new Unit's Crew, it writes the rules that the old
  Unit's Crews have of their own, and those they inherited, in
  `spec.inheritedApproval`, each list with its Crew's name. They hold beside
  the new Unit's own rules or its app's: each list is asked of the whole
  change, and the strictest answer counts. Where an inherited list decides,
  `status.approval.reason` names its Crew and `rule` is unset. A Crew that
  follows its app hands on nothing, as the app's rules hold for the new Unit
  anyway. A merge does the same for the part that is kept: its Crews get the
  lists of the part that goes away before the Unit names the reshape, so
  before any code comes over, and once more before the other Unit is deleted,
  for rules set in between. A list a Crew has already, inherited or as its
  own, isn't written twice. Where the kept part's Crew has rules of its own,
  a Crew that followed the app hands on the app's rules as they are then, as
  the app's don't hold there; where the app has none, it hands on `Reviewer`
  if the kept Crew's rules say `None` somewhere. A kept part without a Crew
  gets no list: it has the app's rules. A Crew takes 32 lists; one more stops the round,
  or the end of the merge, with a message, as none is left out. Someone who
  may change settings takes a list away, on the Crew's page; one taken away
  while a merge is under way comes back at its end.
  The Task asks the rules once its round's checks passed, and again when they
  change, and keeps the answer in `status.approval` with the
  rule and the file that decided. `None` merges then, with no reviewer and
  no verifier run and no approval posted. `Person` comes last: once the
  reviewer and any verifier approved, their approvals go on the pull
  request, what the review left for the merge stays in `status.review`, and
  the Task waits in `AwaitingApproval` with `NeedsYou`, taking no place from
  `parallel`, as a spec does at its review point and by the same rules: a
  person, not the operator's user or an agent bot, approves the reviewed
  commit on the Git host or from chat, in the change's thread in `reviews`
  (the Task's `factory.thopus.io/approve-spec` annotation); a request for
  changes, there or from chat, starts the next round with their words;
  a push is checked and reviewed again; closing the pull request ends the
  Task. A main that moved while it waited is merged in and the change merges
  on green checks with no second approval. The reviewer may raise what the
  rules ask, never lower it: when it approves a change the rules left to it
  and calls it high-risk (`"risk": "high"` with a reason, in its verdict), the
  change needs `Person` for that reason (`status.approval.raisedByReviewer`),
  for this head only, and through a verification. A change a rule holds
  keeps its rule, one that needs `None` has no reviewer, and a Unit without
  rules has no person in its Crew's loop whatever the reviewer says. Rules that no
  longer ask for a person let a waiting Task merge. `status.approval.approvedBy` records who
  approved, and the issue's closing comment says who let the change in: the
  person, or no agent's review, with the rule. The rules are for Implement
  Tasks: a spec has `specApproval`, a Standard change always has its lasting
  review run, and a Unit without rules, its app included, has its Crew review
  and merge everything, as before them. A Crew's `specApproval` counts for the
  specs it started for its own Unit; any other waits for a person.
  A label that asks for a person holds: a `Person` rule's label goes on
  holding a change once it was seen on the issue. The Task reads the labels
  on every pass, an issue event's included, and keeps those that hold in its
  `LabelsAskForPerson` condition, which names them. Before it acts on what
  the rules ask, it reads the Git host's record of the issue's labels too
  (`ports.IssueLabelHistory`), so a label counts whenever it was on the
  issue. The last change of a label decides: it stops holding when a person
  with write access to the repository took it off, by the host's record. No
  other removal counts: not one by the operator, by an agent of the factory
  or an external Agent's account, nor by an app or a bot, and a label deleted
  from the repository goes on holding. Taken off by such a person, it lets a
  waiting Task merge if no other rule holds it. The reason in
  `status.approval` says when the label that holds the change is no longer on
  the issue. A label that comes while the change is judged or waits counts
  as well; one that comes after its agents accepted it, while its branch
  takes in main, sends it back to checks and review, and then it waits for
  the person. A change a person approved stays approved. A new Task for the
  issue starts from the labels its earlier Tasks kept and the host's record.
  The `status/` labels, which the operator moves itself, count only while
  they are on the issue.
  A label that asks for less counts when a person put it on: a rule that is
  for a change only by its labels, and asks for less than a rule after it
  that is for the same file (`None` before `Reviewer` or `Person`, `Reviewer`
  before `Person`), spares the change that only when a person with write
  access to the repository put one of those labels on, by the host's record.
  The last to put it on decides, and who counts is as for taking a label off.
  Otherwise the stricter rule holds, or the reviewer where no other rule is
  for the file, and the reason in `status.approval` names the label and who
  put it on, or says that the host doesn't say. Labels a plan or a triager
  asks for are an agent's choice, so they don't count, though the operator
  puts them on: no person approves a plan's labels. The labels only the
  operator gives, to issues it files by its own rules, count as a person's:
  `kind/bump`, `kind/release`, `kind/schedule`, `kind/onboarding` and
  `source/monitor`. A plan's issue is filed without them. The size of the
  change and its paths need nobody's word. An account counts as whoever the
  host says it is: what an external Agent does with a person's own account is
  that person's, so an Agent gets an account of its own; and what a person
  does with the account the operator works as is the operator's, as for an
  approval.

A milestone titled `vMAJOR.MINOR.PATCH` with a due date is a release.

- **Tagging** (`spec.tagReleases`). A release with no open issue and no Task
  at work is done: the Crew tags it at its newest merged issue's merge commit
  and closes the milestone. Tags go out in due-date order, never move, and
  never go behind the previous release (`BehindPreviousRelease`).
  A release with no issue at all is not done and holds no later one; one
  before the release tagged closes untagged with it (#2025).
  `status.lastRelease` records it; `Released` says why one waits on a person.
- **Cadence** (`spec.releaseCadence`,
  [plans/release-cadence.md](plans/done/release-cadence.md)). `every: Release`,
  the default, tags each release once it is done, as above. `Day` or
  `Week` releases on a schedule: `at` (`HH:MM`, default `18:00`) in
  `timeZone` (an IANA name, default `UTC`), on `weekday` (only with
  `Week`, default `Friday`). Until the cut the first open release waits
  (`Released=False`, `WaitingForCut`: "v0.15.0 holds 4 merged issues and
  goes out at 18:00 UTC"; `status.nextCut`). At the cut, the first `at`
  after the last cut (daylight saving as the time zone has it), the Crew
  cuts that release: it marks the milestone cut, so no more work goes in;
  a release whose merged work is all fixes (`kind/bug`, `kind/test`) takes
  the next patch title after the last release; its open issues move, each
  with a comment, to the next open release that can still take work, one
  the Crew makes when there is none (the next minor, due at the next cut,
  marked `<!-- thopus-crew: <crew>/carry <title> -->`). Then it goes out
  as above: prepare, full check, tag. With no merged work in any open
  release a cut cuts nothing; a release with none of its own ahead of one
  with some is carried on and closed untagged. A merged issue labelled
  `release/now` (a fix of what
  users hit in the latest release, or a feature a person wants out now)
  cuts its release at once, and those before it, with the work merged so
  far. Under a cadence the prepare issue waits for no other Task and the
  Crew keeps starting them; a Task ready to merge outside the cut release
  waits (`WaitingForRelease`, no round spent, no place taken from
  `parallel`) until it is tagged, so the changelog holds what the tag
  carries. A time zone the operator can't load stops the Crew
  (`Ready=False`, `InvalidTimeZone`) until it is fixed.
- **Preparing** (`spec.prepareReleases`). A done release with work a Task
  merged gets `Prepare vX.Y.Z`, `kind/release`, listing what the tag carries;
  its agents set the version files (`make release-version`) and the
  changelog. With `every: Release` it starts once no other Task works and
  runs alone (`PrepareWaitsForTasks`). Work merged after it leaves the release to a
  person (`MergedAfterPrepare`).
- **The full check.** `Unit.spec.checks` is `EveryChange` (the default:
  CI runs `make check` on every change) or `BeforeRelease`: changes run the
  Standard's `make check-light` and the full check runs on
  `release-check/vX.Y.Z` before the tag (`FullCheckRunning`,
  `status.fullCheck`); a failure files `Full check fails for vX.Y.Z` and tags
  nothing. A check cut off (cancelled at the runner's time limit, or its
  runner lost) runs again once first (`status.fullCheck.reruns`), and an
  issue filed after says it was cut off (#2028). It applies only where the
  Standard sets `checksBeforeRelease` and the Makefile has `check-light`;
  `ChecksApplied` says why not.
- **The release run.** `status.lastRelease.run` sums the runs the tag started
  (`Waiting`, `Running`, `Failed`, `Succeeded`), with Events
  `ReleaseRunFailed` and, past an hour, `ReleaseRunOverdue`. Setting or
  changing `factory.thopus.io/rerun-release` on a `Failed` run re-runs its failed
  jobs, once per value. While a failed full check holds the next release, the
  value re-runs that check first: its issue holds the release no more, is
  closed if the check passes, and holds it again if it fails (#2028).
- **Schedules** (`spec.schedules`, [plans/done/crew-schedules.md](plans/done/crew-schedules.md), #63).
  Work that starts from the clock: up to eight named goals, each with a
  five-field `cron` and a `timeZone` (UTC unset). When one comes due the
  Crew files an issue in the Unit's repository, titled with the
  schedule's name and the date, with the goal as its Goal, two acceptance
  criteria (the goal is met or the pull request says what was left;
  `make check` passes) and a marker line naming the schedule, labelled
  `kind/schedule` and `status/ready`, in the release that takes work; the
  normal loop takes it from there, triage skipped. A schedule is due at its
  first time after `status.schedules[].since`: when it last filed, last
  passed a time over, or was first seen, so a new schedule waits for its
  next time and however many times passed while the operator or the host
  was down, one issue is filed, for the first of them. While the issue it
  filed is open a due time is passed over, so a schedule never piles up; a
  paused Crew files nothing and passes nothing over. The rule is
  `model.NextScheduleStep`; `model.ParseCron` reads numbers, ranges, steps
  and lists (no names, no macros), a day matches either days field when
  both are set, a wall-clock time the zone skips doesn't come that day and
  one it repeats comes twice. A schedule the operator can't use (a time
  zone it can't load, the 30th of February) leaves the Crew's `Scheduled`
  condition False, reason `InvalidSchedule`, naming it; the other schedules
  and the Crew's issues go on. The Crew is requeued for its next due time,
  whatever the host's events stretch its poll to. A run that finds nothing
  to do closes its issue as done (*Agents and Tasks*, "Nothing to do" is a
  result), so a quiet week asks nobody anything. A person runs a schedule
  now with the Crew's `factory.thopus.io/run-schedule` annotation, set to the
  schedule's name: its issue is filed at once, dated today, its next time
  stays, and the operator takes the annotation off. The two rules hold for
  a run asked for as for a due one: while an issue of the schedule is open,
  or the Crew is paused, the run waits, the annotation stays, and the
  `Scheduled` condition's message says which. A name that is none of the
  Crew's schedules leaves `Scheduled` False, reason `UnknownSchedule`,
  naming the ones it has.
  A person asks for one on the Crew's page without a cron line (#994): every
  day, weekday, week or month at a time, on their own clock. The page stores
  it in the browser's IANA zone, so it stays at that time when the clocks
  change, and shows one stored in another zone at the reader's time, with
  what it is set to. A cron the choices can't say is shown as written by
  hand, as is under Advanced, and a save of its goal leaves its cron and zone
  as they are. As a changed time counts from `since`, one that has passed
  since then is due at once: the page says so before the save.
  A Standard proposes schedules (`Standard.spec.schedules`, #72): up to
  eight, each in the shape of a Crew's schedule and held by the CRD to the
  same patterns, such as its language's weekly dependency update. A proposal
  turns nothing on: the operator copies none into a Crew unasked and files
  nothing for it. A Crew takes one when a person adds it to the Crew's own
  `spec.schedules` under the proposal's name, where its time and its words
  may be changed; a Crew with a schedule of that name has taken it, and one
  without has left it. The name is the proposal's identity: renaming one
  drops it and proposes another, and a Crew that took it under the old name
  keeps its schedule. A changed or removed proposal changes no Crew. What
  only the operator can tell is wrong in a proposal (a time zone it can't
  load) is said by the Crew that takes it, in `Scheduled`. The Crew's page
  in the UI lists the proposals of its Unit's Standard
  (`ui/src/model/schedules.ts`). One whose name is none of the Crew's
  schedules is offered: with actions on a person takes it, which appends it
  to the Crew's `spec.schedules`, its cron and goal as written, in the time
  zone the person gives. The zone is asked for and never filled in: a
  proposal's own reads UTC whether or not its Standard chose that, so a copy
  as written would run at UTC unasked. One whose name the Crew uses is shown
  as in use, with where the Crew's schedule differs in cron, time zone or
  goal. The page says nothing of where a schedule came from: the name is all
  that links the two. The Standard's own page lists each proposal the same
  way, read-only, beside the Crews that have a schedule of its name and, for
  each, in which of cron, time zone and goal it differs; only Crews whose
  Unit chose that Standard count (its `standardRef`, or what its Bundle
  expanded to), and while the Crews or Units are still being read or
  were refused, the page says so instead of a count. A proposal is taken on a
  Crew's page, where the zone is asked. The write is the UI's own: made as
  the person signed in where the UI signs people in with OIDC, and as the
  UI's ServiceAccount over a port-forward. The operator still reads no
  proposal.
- **Bundles.** Once B's release is built (and published, if B publishes),
  each Unit A whose `spec.uses` names B with `bundles: true` gets a ready
  `Bump B to vX` issue, `kind/bump`, in A's next unprepared release.
  Where B was scaffolded with the Deployment `gitea-release`, whose workflow
  always makes a release, no bump is filed until the Git host has it (#923):
  runs that made none, or a tag that started none, shipped no files to bump
  to. `PackagesPublished` then says which Units' bumps wait, and they are
  filed once the release is there. For any other B a missing release says
  nothing, so its bumps go out once its runs succeed, or an hour after a tag
  that starts none: no Deployment starts no run, `k8s-manifests` makes no
  release without a Dockerfile, and an adopted B's workflows are its own.

### Publishing a release

The operator moves bytes with credentials it holds; it builds nothing.

- **A Go module.** A tagged repository with a root `go.mod` is published to
  the Git host's Go registry (`status.lastRelease.goModule`).
  `ModulePublished` turns True once `go get <path>@<version>` finds it: a
  `thopus.local/` path through the registry, any other through the public
  proxy (`--go-proxy`), else `NotFetchable` or `ProxyUnavailable`. Agent pods
  and the Go Standard's CI fetch `thopus.local/...` from the registry. A
  Unit in a folder has its module there: its `go.mod` is read in the folder,
  at the folder's tag, `<folder>/vX.Y.Z`, as `go` does.
- **npm and PyPI packages** (#1087): the release's npm tarballs, wheels and
  sdists, published once to the npm registry and the PyPI index
  `GitProvider.spec.packages` names, by default the Git host's own, by the
  Crew once the release runs succeed. `status.lastRelease.packages` says how
  it went (`Waiting`, `Published` with one `{ecosystem, name, version}` per
  package, `NoPackage`, `Invalid` when a file's version isn't the tag's,
  `Failed` while the host can't be reached or has no release of the tag, tried
  again each poll), and the condition `PackagesPublished` turns True at `Published` or `NoPackage`; an
  upload is a Normal Event `PackagePublished`, an invalid file a Warning
  `InvalidPackage`, once per release. Runs that succeeded and made no release
  shipped nothing (#904): the condition's reason is `NoRelease`, and a Unit
  scaffolded with `gitea-release` gets a Warning `NoRelease`, once per
  release; any other doesn't, as its tags may rightly make none (#923). On a
  Unit scaffolded with `k8s-manifests` they had none to make, for want of a
  Dockerfile or because GitLab's CI pushes the image itself, so the condition
  is True, `NoPackage`, and its message says so (#958).
  `status.lastRelease.run` stays `Succeeded`: it says how the runs ended.
  npm packages are named
  `<scope>/<unit>`; the scope is a setting there too, `@thopus` by
  default, and a tarball outside it is left alone and named in the message
  with the scope it lacks. The factory claims no name on
  npmjs.org or any public registry (#1234): by default nothing leaves the
  cluster, and a user who publishes elsewhere sets a scope they hold, their
  registry's and index's URLs and a credential Secret of their own
  ([plans/done/app-packages.md](plans/done/app-packages.md)).
- **A copy on GitHub** (deprecated by #1070). `spec.publishReleases.github`
  (a repository and a token Secret for it alone) copies the tag, notes and
  files once the runs succeed; the operator does it, not CI, so the token
  never meets the agents' code. It refuses a renamed or replaced target
  (`Published=False`) until `factory.thopus.io/accept-repository: <id>` accepts
  it. The same copy is a `github` DeployTarget's (the Deploys section), and
  the Crew's field ships through the same code path, its `Published`
  condition and reasons kept. The field stays valid and working in
  `v1beta1` (Compatibility); the version after `v1beta1` drops it, once
  nothing writes it (#1082). To move
  over by hand: a DeployTarget with the same repository and the same Secret
  (key `token`, unchanged), a `spec.deploy` entry on the Unit, then the
  field removed. Both may exist at once: each finds the release the other
  made and leaves it alone. A Problem's `releases[]` keeps writing the field
  on its Crews until a Problem can name DeployTargets.
- **The source on GitHub** (deprecated by #1070). `publishReleases.source.path`
  also commits the app's source at its tag into that folder, without the
  factory's own files (`model.FactoryOwnPaths`: the files that configure the
  factory's agents, the user's own included, as they configure agents, not the
  app), tagged `<path>/vX.Y.Z` so
  `go install` finds it. Crews publishing to one repository may not overlap
  (`FolderOverlaps`). The same checks as a `github` target's run before the
  first write of a version (`model.PublishChecks`, below), failing
  `Published` with `LicenseMissing`, `ReadmeMissing` or `SecretFound`. It
  moves over with the copy, as the target's `source`.

## Measuring the factory

Built as [plans/done/measure-and-improve.md](plans/done/measure-and-improve.md). A change to how the factory works (an Agent's
model, a route, a Standard's agent guide, `docs/project-notes.md`) should
be judged by numbers the factory keeps itself.

- **The record is on the Task.** Each run records the Agent, harness,
  model and approach that ran it (`status.runs[].agent`, `harness`, `model`,
  `approach`, copied onto
  its Sandbox as `factory.thopus.io/run-*` annotations when it is made or
  resumes); a merged Task records how many of its pull request's commits a
  person wrote (`status.personCommits`: any not by an agent's
  `@agents.factory.thopus.io` email and not a merge) and its size
  (`status.pullRequestSize`), read from the Git host when it merges, and
  later for a Task merged before. The UI computes the
  metrics from Tasks: merged, autonomy (merged with no person's commit;
  approving a spec or a deploy is a decision, not code), the share a
  person approved (a spec, or a change the Crew's approval rules held:
  what a Crew that starts small could hand over next, #92), cycle time per
  stage, and cost per merged Task by size, per period and per
  configuration: *How well it works*, in Cost & performance. No metrics store:
  the manager serves the same numbers as Prometheus series on `/metrics`
  (`thopus_tasks`, `thopus_tasks_merged`, `thopus_task_seconds`,
  `thopus_agent_runs_cost_usd` and the rest, [monitoring.md](operate/monitoring.md)),
  computed from the Tasks that exist at each scrape by one rule in
  `internal/model`, so they are gauges, a restart counts nothing twice, and
  keeping history is the Prometheus's job (#59). The chart installs a
  Grafana dashboard and alert rules on them, each behind a value.
- **Each run records what its context started with** (#549,
  [plans/done/harness-choice.md](plans/done/harness-choice.md), decision 6). thopus-agent
  reads the harness's own output for the run's first main session and
  reports it with the run's tokens; the Task keeps it as
  `status.runs[].context`:
  - `firstTurnTokens`: the prompt of the session's first assistant turn,
    input plus cache read plus cache write, from Claude Code's stream-json
    usage. Subagents' turns don't count.
  - `promptBytes`: the size of the prompt thopus-agent wrote to the agent.
  - `tools`, `mcpServers` and `harnessVersion`: how many tools and MCP
    servers the harness offered the session, and its version, from
    stream-json's `system`/`init` line.

  The first turn is measured; the harness's own share of it, its system
  prompt and tool schemas, is `firstTurnTokens` less `promptBytes`/4, an
  estimate (`model.RunContext.Overhead`), so a page says "about". A server
  that estimates the tokens on its stream's first line, as Ollama does, makes
  the first turn an estimate too (1-4% low in #601's runs). Only the
  run's first session counts: a fix session, a session after a handoff, a
  resumed session and a run that went on from a checkpoint report none of
  their own, since their first turn is not the role's fixed overhead. A run
  whose agent said none of it has no `context`, never one of zeros. Codex
  and the Gemini CLI report usage per session, not per model call, and OpenCode's
  steps are not read for it, so their runs have none; the
  stand-in reports a scripted one (18000 tokens of overhead, 12 tools,
  version `stand-in`) and a first turn that grows with its prompt.
- **A release publishes the numbers** (#66, [plans/done/results-report.md](plans/done/results-report.md)).
  `thopus-session report --name <tag> [--from <time>] [--to <time>]` reads
  the Tasks and Units of the cluster its kubeconfig names, changes
  nothing there, and writes one page and one JSON document,
  `docs/results/<tag>.md` and `<tag>.json` (`--dir` for a repository that
  keeps its pages elsewhere, `--namespace` for the projects that count): the
  Tasks that finished after `--from`, up to and including `--to`, so the
  next report begins where this one ends and no Task is counted twice.
  Without `--from` it runs from the first Task, and without `--to` up to
  now; a `--to` after now is refused, since a Task that finishes between
  now and that end would be in no report. They hold the Tasks merged,
  failed by reason and ended with no change, the shares merged with no person's commit, on a person's approval
  and in the first round, the median and 90th percentile of the lead times
  and of each stage, cost per merged Task by size and by harness, model and
  approach (`harness · model · lean` for an approach other than the
  default) and by Agent, and each Scorer's pass rates by the same
  configurations. The rules are `internal/model`'s
  (`FactoryReport`), the UI's written again in Go and held to them by one
  fixture both sides' tests read; the command only maps a Task to what the
  rules read, and the same fixture, decoded as the API's typed Tasks, holds
  that mapping. The report is made to be published, so it names no project,
  repository, Task, Agent or Scorer, and no model but the public ones, and
  says so. `--names` adds them: the JSON then has every merged Task with its
  pull request's number and its Unit's repository, so a number can be checked
  against the pull requests. The page and the JSON say what the numbers don't show
  (what people decided, why a Task failed, what failures cost, what is no
  longer recorded, that it is one project). A name that is no name, a time
  that is none, or a directory that can't be one fails before the cluster is
  read and before a file is written. A person runs it before tagging the
  release, through `hack/publish-results.sh <tag>`, which refuses a report
  with too little in it or numbers that can't be true, and prints the commands
  that commit what it wrote: both files, and README's three numbers and the
  docs site's, which `go run ./hack/results` writes from the newest report's
  JSON and a check holds to it. A release without a report goes out with a reminder;
  `hack/release-notes.sh` links the page
  from the release's notes when the tag's tree has it (`RESULTS` names the
  directory there). The median cost per merged Task, over all and by size,
  stands beside the period before's, each with how many Tasks it is over,
  and the change (#290): the period before is the report in `--dir` that
  ends at `--from`, counted again from the Tasks the cluster holds; a first
  report has none. `--split-at <time> --split-name <what>` compares at a
  named point instead, such as when a Standard's new version merged: the
  Tasks that finished up to it against the ones that began work (their
  first Implementing step) after it, with the ones that ran across it on
  neither side. The UI's "How well it works" sets its period's cost beside
  the period of the same length before it, by the same rules.
  `--usage` adds what the install used over the period, for its cost
  (#617, [plans/hosted-dedicated.md](plans/hosted-dedicated.md), decision
  9), with no price and no cloud: node hours by
  `node.kubernetes.io/instance-type`, the requests of the release's own pods
  (`--baseline-namespaces`, by default `thopus-system,gitea`), agent sandbox
  hours from each run's `startedAt` (its pod's making, recorded since #617)
  to its `endedAt` and the run going on now to the period's end, the CI
  runners' pod hours, the persistent volumes' GiB and the load balancers,
  and model spend beside them from the runs' recorded cost. Pods, volumes
  and load balancers are read as they are now, so theirs is a lower bound.
  `--prices <file>`, someone's own prices per instance type hour, volume
  GiB-month and load balancer month, adds a month's estimate; what has no
  price is named and left out of the total, never counted as free. The
  arithmetic is `internal/model`'s (`ComputeInstallUsage`, `MonthAt`).
- **A Scorer judges finished Tasks.** Plain-words criteria, a judge Agent
  (`judgeRef`), what it selects (kinds, Units, outcomes; by default
  merged Implement Tasks), a sample picked by a hash of the Scorer and the
  Task (`samplePercent`), and a daily cap (`maxPerDay`) and budget
  (`budgetUSD`); it judges only Tasks that finish after it was made. For each,
  the operator makes a Task of kind `Score`, owned by the Scorer and named
  after the pair, so none is judged twice: one `score` run of the judge on a
  clone that pushes nothing, told the criteria (`THOPUS_CRITERIA`) apart from
  the evidence in its goal (the outcome, the issue's title, the summary, the
  review, the merge commit to `git show`), which it reads as data. Its
  verdicts, `Pass`, `Fail` or `Unclear` per criterion with the judge's why,
  are its `status.score`; a failed run leaves each `Unclear`. The Scorer's
  status counts the verdicts of its current generation. Score Tasks take an
  agent slot but hold no other Task on their Unit up, and no Unit
  adopts them. Scores advise; the reviewer, the checks and the fence still
  decide what merges. A Task's page shows its Scores, and Cost & performance each
  Scorer's pass rates by configuration (*What the Scorers found*).
- **A Benchmark compares configurations on the same work.** The same goals
  (text, or an issue read once), from one pinned commit (`base`, 40 hex),
  under two to four variants (an implementer, reviewer and verifier Agent
  each), repeated (`repetitions`), `parallel` at a time, within a required
  `budgetUSD`; it can't change once made. Its Tasks are Implement Tasks with
  `spec.benchmark`, owned by the Benchmark and adopted by no Unit,
  made repetition by repetition so an early stop compared the same goals.
  Each branches from `base` (the operator makes `task/<name>` there), opens
  a pull request titled as one that never merges, never takes in main, and
  ends in the phase `Approved` where it would have merged; it touches no
  issue, takes no Crew slot and holds no other Task up. The Scorers it
  names (`scorerRefs`) judge every finished run, whatever their sample and
  selection, on `git diff <base> <head>`; once they have, the Benchmark
  closes the run's pull request and deletes its branch. Its status gives
  each variant's approval rate and each Scorer criterion's pass rate, each
  with its 95% Wilson interval, its mean rounds, and its minutes, cost and
  tokens a finished Task, each a median with a distribution-free 95%
  interval from order statistics (`{median, low, high, of}`; below six
  Tasks the whole range, which no comparison rests on). Per role
  (implement, review, verify) it gives the Agent, harness, approach and
  model most of the role's runs recorded, the median first turn with its
  interval, about how much of it was the harness's own (the overhead), and
  the median tokens a run. A variant that differs from another only in
  `approach` is how a person weighs `lean` against `default`. Its
  `comparison` names a variant ahead on approval or a criterion, or
  faster, cheaper, leaner, or with a smaller first turn for a role, only
  when the intervals part, medians from six finished Tasks a variant,
  and says "no clear difference" while they overlap, which its page in
  the UI shows. Neither its runs
  nor the judge runs alarm anyone: the Chat and the Needs-you list leave
  them out.
- **Self-improvement files an issue, never a change.** With
  `spec.improve`, a criterion that failed `failures` times among a
  configuration's newest `window` Scores files one `status/proposed`,
  `kind/improvement` issue in the newest failing Task's Unit's
  repository: what fails, the judge's whys and the proposal (a line in
  `docs/project-notes.md`, or the Standard's agent guides). It files no other
  while that one is open, and the normal loop decides.

## Standards and the catalog

**A Standard** is the rules as a layer: lint and format config, `AGENTS.md`
and the role guides, the `make check` contract and its CI workflow. A change
touching only the changelog, `docs/` or images passes CI without `make check`.
`status.checks` reports CI on `main`. A Standard may also propose its
language's upkeep to the Crews of its Units, as `spec.schedules`
(*Schedules*, above); a proposal is a Crew's to take or leave. The chart's
language Standards (`go-standard`, `go-operator-standard`, `ts-standard`,
`python-standard`) propose a weekly dependency update, `dependencies`, in the
words of their own tools; `aws-standard` spans three languages and
`factory-self` takes its updates from Dependabot, so they propose none. They
are chart values (`catalog.entries`): an install overrides the words, the day
or the entry.

**A Standard's fixes reach its Units.** Bumping its pinned `ref` updates
every Ready Unit on it: the operator renders the Standard at the old and
new ref and opens a pull request with the difference, which it merges as
admin once CI passes. A file the repository changed since is merged three-way
when the changes don't overlap; one that overlaps is left out, listed in
`status.standard.behind` with its diff (`StandardUpdated=False`,
`FilesBehind`), until a person sets `factory.thopus.io/standard-take` (the
operator merges the Standard's version) or `factory.thopus.io/standard-keep`
naming the ref. No agent takes part. `scaffoldedFrom` keeps the scaffold's
refs, `status.standard` the current. A Unit that got its Standard from a
Bundle keeps following the Standard itself; a changed Bundle is only reported
(`BundleCurrent`, above), never applied. The update reads every ref, the old
one and those of files behind included, at the Standard's current
`template.path` (#35): a path is part of where a template lives, not of a
version, so a Standard whose template moved within its repository is a new
Standard, not a bump, or its old ref stops the update with
`TemplatePathNotFound`.

**The CI fallback images are recorded as rendered (#284).** A Standard's
GitHub check runs in the image its Actions variable names, else in the one
the operator rendered into it: the chart's `ciImages`, by default the
release's own. `status.standard.ciImages` records the images the
repository's Standard files were rendered with, as `checks` records when CI
runs the full check: the scaffold's or the adoption's, then each merged
update's. An update renders the files main holds, and the base of each file
behind (which keeps the images its copy has, `status.standard.behind`), with
the recorded images, and the files it brings with the operator's own. So the
images change only with a Standard update, a bump of the ref or a change of
the checks, as an ordinary change of the Standard's, never by an operator
release alone. A status written before they were kept reads as the images of
release 0.32.0 on `ghcr.io/jairjosafath/thopus`, the #263 default; a
repository rendered by `hack/render` with other images, or whose check a
person edited, is read the same way, and its check's image then shows as the
repository's own change, as any edit by hand does.
The scaffold's commit names its images (`Scaffolded-CI-Image-Go` and
`Scaffolded-CI-Image-Base` trailers), so a scaffold the operator recovers from
an earlier attempt's commit records the images it was pushed with, not the
operator's current ones; a commit without them was scaffolded at 0.32.0 and
reads as that release's images. A file a person keeps
(`factory.thopus.io/standard-keep`) records the images of the copy it keeps, and each
later update merges it against its ref rendered with them, so the next image
move reaches it like any other file (#287).

An update whose CI fails (`ChecksFailed`) is the Crew's to fix
([plans/standard-update-fails.md](plans/done/standard-update-fails.md), #1447).
The fix lands on main in the Crew's own pull request; once main is no longer
at the head the update was planned from (`status.standard.update.base`), the
operator closes the update's pull request and plans it again from the new
main (#1489). Before it closes a pull request it drops, here or when main
conflicts with it, the operator records why in
`status.standard.update.dropping`: a pass cut short after the close, by a
restart or a Git error, finishes the drop and plans again, and never reads
the operator's own close as a person's `UpdateClosed` (#2035). The operator files `Standard <name> <ref> fails this
repository's check`, `kind/bug` and `status/ready`, in the repository's next
unprepared release, once per target ref (`status.standard.failureIssue`),
linking the pull request and the run (#1491). A check a Standard tightens
says in its message what to write.

**The catalog without the chart's Gitea (#779).** `gitea.projects` get the
catalog from the seed, each template a repository of its own in the chart's
Gitea (`templates/go-cli` at `v1.4.0`). `catalog.projects`, namespaces that
exist, get the same entries and bundles on any Git host, with Gitea or
without: there the templates are tags of one repository,
`catalog.templates.url`, named `<name>/<version>` (`go-cli/v1.4.0`), each
holding that template's files alone. A fetch reads a ref's whole tree into the
operator's memory, so a template is a small tag, not a folder of a thopus
release, whose tree is over 200 MB; and a pin moves when its template does,
not with every release. The default is the public thopus repository, where
Release pushes the tags before the chart; `push-templates`, in the seed image,
pushes the same tags, with the same commits, to a repository a person made.
It pushes tags only and moves none. Job `thopus-catalog` applies the entries
after every install and upgrade. It leaves an entry of the same kind and name
alone when it lacks the label `app.kubernetes.io/managed-by: thopus-chart`,
so a person's own is never overwritten; and it fails without changing
anything when the repository lacks a tag it needs, so the pins that work stay.
It holds no token, so it can't check a private repository, and says so.

**The templates** live in `templates/`; [templates.md](reference/templates.md) lists
them, and [dev/templates-tested.md](dev/templates-tested.md) scores each. They are the catalog the chart seeds, not all there can be: any Git
repository at a pinned ref is a template, and a project installs one with a
catalog object; [template-authoring.md](guides/template-authoring.md) says how to
write, test and install one. The toolchain images (`base`, and `go` with Go, Node, the kubebuilder
tools and envtest) run every check without a cluster.

- **`operator`:** Framework `go-kubebuilder`, Standard
  `go-operator-standard`, Compute `small`. The factory never installs it;
  Deployment `gitea-release` ships its binaries, `install.yaml` and
  `SHA256SUMS` on a version tag, with the image its release built
  (#1458): `install.yaml` names it by digest on the Git host's registry,
  where the operator pushes it.
- **AWS** (`function`, `service`, `static-site`, `worker`, `job`): the
  `aws-*` Frameworks, each a CDK app in TypeScript that deploys itself, with
  the `aws-standard` Standard; `make check` synthesizes the stacks offline
  under CDK Nag and cfn-lint, and CI deploys nothing. The `dynamodb`
  Connector adds a table to the stack, the `rds` Connector an Aurora
  PostgreSQL Serverless v2 cluster with its secret; an AWS Unit keeps
  relational data in `rds`, never `postgres`, which refuses an AWS Framework
  ([plans/aws-rds.md](plans/done/aws-rds.md)).
- **The tier is where an AWS app runs.** Every AWS repository synthesizes
  both; a deploy target picks one, a hand deploy is `development`.
  `production` keeps and protects data, with point-in-time recovery, a daily
  backup plan, alarms, X-Ray and a year of logs; `development` drops the
  costly parts. What the app promises in any tier is
  `Unit.spec.operations` (retention, copy region, RPO, RTO, who alarms
  tell), rendered into `infra/operations.ts`, its defaults from
  `internal/model`; a change reaches the repository by a pull request the
  operator merges (`OperationsApplied`). A Framework that renders the block
  says so, `readsOperations: true`; a Unit on any other Framework shows
  no `OperationsApplied` until the block is set, and then
  `False`/`NotReadByFramework`, naming the Framework, and a Problem's planner
  refuses `operations` on it. Each has `docs/runbook.md`
  ([plans/aws-production.md](plans/done/aws-production.md)), the Standard's,
  which names none of the stack's own resources, and beside it
  `docs/runbook-resources.md`, the Unit's: what the stacks keep, their
  alarms and the steps particular to them, which a change to the stack
  updates in the same pull request (#276).

## Proving a draft template

A template is proven when it renders, builds, passes its own check, and fails
that check for at least two mistakes planted on purpose, each with the words
its failure prints. `hack/prove` shows it, from what the draft's `proof.yaml`
says (`scaffold.ProofSpec`), and keeps the record and the output in the
draft's `proof/`, with a digest of each layer. A mistake in the Standard's own
files is refused: a broken check fails for anything.

A draft is code and instructions from an agent. So:

- its commands run in a container that gets no credential, no variable and no
  file of whoever runs the proof;
- its agent guides (`agentGuides` in the record) reach no other agent before a
  person says yes to them;
- what needs a cluster, an account, a device or a person's eye is listed for a
  person, never counted as proven.

`hack/parts` says for each part of a plan what is installed, what is missing
and what would have to be made (`model.CheckParts`). The operator writes the same
in the Problem's `status.parts` for each round's plan. What a round does with a
part that no Framework fits is *A template that agents drafted*, below.

## Shared templates

`shared-templates/list.yaml` is a public list of templates, changed by pull
request (#816, [share-templates.md](plans/done/share-templates.md)). An entry
names a repository, a licence, what it needs, the types of app it makes, the
words for such an app, and its versions: a tag or commit each, never a branch,
with the result, date and commit of its proof.

- `go run ./shared-templates` runs the proof above on each version, fetched
  without a credential, and fails when the list says something else.
- `thopus templates add` prints the catalog entries at the commit that was
  proven. It shows what the template tells agents, and a person types a yes at
  a terminal, the first time and when any of it changed. The yes is a digest
  on the entry (`factory.thopus.io/guides-accepted`).
- **The operator holds the entry to it.** It copies nothing of an entry with
  that annotation, or with `factory.thopus.io/shared-template`, whose guides
  have another digest: `Scaffolded=False` or `StandardUpdated=False`, reason
  `GuidesNotAccepted`. An entry with neither is the project's own.
- A withdrawn version stays on the list with its reason, and
  `thopus templates used` says so to a project that has it.
- `factory.thopus.io/template-list` on a Project names another list, or
  `none`.
- **A round looks here before it drafts** (*A template that agents drafted*,
  below). The operator reads the list and the template, at the commit that was
  proven, without a credential; no agent does, so none gets a reach for it. It
  asks only when a round lacks a Framework and `spec.templateDrafts` is on. With
  `none` no request goes out. A file is on a person's machine, so the operator
  leaves it out. A list that can't be read holds nothing up: an agent drafts.
- **What fits** is decided by the entry's own words (`templatelist.For`): the
  part's type, and one of the entry's words in what the plan asked for. A
  withdrawn or unproven version never fits, nor one with more than a Framework
  and its Standard, or with a name the project has.

## Problems: an idea in plain words

A Problem is what the Units solve. With `spec.idea` it lets a person give
an app idea in plain words and steer with follow-up prompts; a planner Agent
turns it into Units, Crews and first issues, and says what it chose
([plans/done/brief.md](plans/done/brief.md)).
Without an idea it is written by hand: it groups the Units that name it, has
no planner and no repository, and its phase is `HandWritten`. Whether it has
an idea is fixed at creation (CEL), and prompts, releases and request
sources need one. A Problem names the Domains it is about in
`spec.domainRefs`, and may carry `displayName`, `description`, a `layout`
(`monorepo` or `multirepo`) and `preferences` (below). It owns its Units:
deleting it deletes them.

- **One more writer of the model.** `spec.idea` is immutable; `spec.prompts`
  lists at most 50 follow-ups, and appending to a full list retires the
  oldest planned ones (`spec.promptsRetired`); a CEL rule refuses a write that
  loses an unplanned prompt. The operator never writes the spec.
- **A planner Agent plans each round** (the idea, then each batch of new
  prompts or requests) as a Task, `spec.kind: Plan`, in the Problem's own
  repository, `problem-<name>`, where the operator writes `problem.md`,
  the current model (`model/units.yaml`) and the catalog. **That
  repository is one the operator made for this Problem,** and its description
  on the Git host says so: `Problem <project>/<name>: the planner's
  workspace`, written when it is made, as every release did, by no agent's
  account ever. One that exists and says anything else is left alone and
  unread, whosever it is, and the Problem gets `problem-<name>-<hash>`, the
  hash made from its project and name, so two projects that share an owner
  and a Problem's name each have their own. With both names taken the
  Problem is `NeedsInput` and names them. Where a person changed the
  description since, the repository in `status.repositoryURL` stays the
  Problem's while the first commit on its main is the operator's.
  `status.repositoryURL` says which repository it is, and everything reads
  the name there. The planner pushes its Units, the issues and its choices
  (`plan/summary.md`), and, once, the Domains the idea is about
  (`plan/domains.yaml`) when the Problem names none.
- **The operator checks and applies the plan.** A plan writes only Units
  that name this Problem and installed entries that fit, changes only the
  text of what exists and grows only its `connectorRefs` and `uses`, and
  deletes nothing but by a merge (below); else the next round gets the reasons. A plan's Unit may name a Bundle instead
  of the four sides; the check expands it as the operator would, so a Bundle
  that doesn't support the type fails the round with the message the
  Unit would show, and the Unit is created on the Bundle. The operator makes a Crew per new Unit
  and files the issues once it is Ready, ordered by their `after:` front
  matter as Git host dependencies. What it made carries the label
  `factory.thopus.io/problem`. A failed step says where and why
  (`Planned=False`, `ApplyFailed`). A round that waits for a Unit that
  stopped (phase `Failed`) keeps waiting and says why: its `Planned` message
  carries the Unit's failing condition's reason and message after the
  phase ("Unit x (Failed: UnpinnedRef, Framework y: ...)"), so a fix
  to the Unit (a pinned ref, a Markdown domain, a layer moved) lets the
  round go on without a retry.
- **The open context: a fixed core and an open rest.** What the Problem
  knows that thopus doesn't act on lives in its repository's `context/`, one
  Markdown file per thing, with front matter `kind` (any one word: thopus
  knows none), `name` (the file's), `links` (`{to, as}`, to a context file
  or a Unit) and `units` (the Units whose agents need it)
  ([plans/done/ontology.md](plans/done/ontology.md) and [plans/done/open-context.md](plans/done/open-context.md)).
  The planner writes what a round adds or rewrites in `plan/context/`;
  the operator checks its form (the front matter parses, links and
  `units` name a context file or a Unit of the Problem, no file is named
  like a Unit), and the meaning of a file that says `core:`, and refuses the plan
  otherwise. What was wrong on main already refuses nothing. Applying the round, the same
  commit that merges the plan writes those files to `context/`, what the
  context lacks to `gaps.md` and each
  Unit's slice to `slices/<unit>.md`: the files that name it and what they
  link to one step away, verbatim, in at most 16 KiB. The Problem records the slice in the
  Unit's `status.context` (`{repository, path}`) and clears it when no file
  names the Unit, and records the context's form in its own
  `status.context` for the UI to draw (each file's kind, name, links and
  Units, what a typed one says it is, and what is missing or wrong in it, no text;
  the first 300, with `status.contextFiles` counting all).
  **A work kind never reads a Problem or a context file**
  (a test walks their reconcilers' calls): a Task reads only its Unit's
  `status.context`, adds that repository to its agents' read credential,
  and the runner clones it read-only and quotes the slice in every role's
  prompt. A round adds or rewrites context, and takes away, renames or
  edits only what it says in `plan/changes.yaml`
  ([Changing it](#changing-it)); a Unit a
  merge took away stays a name the context may use. What changes here is
  decided in [The ontology engine](#the-ontology-engine).
- **Reshaping a Problem: split, merge and move through issues**
  ([plans/done/reshape.md](plans/done/reshape.md)). A round may propose in
  `plan/reshape.yaml` to split a Unit (`split`, `into` a new Unit), merge one
  into another (`merge`, `into` the one that keeps) or move one (`move`,
  `to` a new place), each with its `why`. The Problem's autopilot gates it:
  `On` carries it out in its round; `Ask` records it `Waiting` in
  `status.reshapes` and under `status.needsYou` with the planner's reason,
  and carries it out in a later round whose new prompt (the person's yes)
  proposes it again, a new prompt that doesn't dropping it; `Off` carries it
  out only in a round with a new prompt, and refuses it otherwise. A
  waiting reshape's plan leaves its Units as they are. One that goes ahead
  is carried out by the plan's Units and issues, never by the operator
  writing code: a split writes its new Unit with a place of its own, an
  issue on it that brings its part over and one on the split Unit, `after:`
  it, that takes the part out; a merge leaves the merged Unit out of
  `plan/model.yaml`, with the same two issues the other way round; a move
  writes the Unit's new place and an issue that copies its code there and
  takes it out of the old one. The operator records it `Carrying` before it
  changes a Unit, then sets the Unit's `spec.reshape` (`round`, `kind` and
  `from`, the Unit and place the code comes from): a split's new Unit, a
  merge's kept Unit or the moved Unit. **A move keeps the Unit** (name,
  labels, bot, Crew, images, deploys, release line): its `spec.place` changes,
  which CEL allows only together with a `spec.reshape` of kind `Move` naming
  a new round, and the operator scaffolds the new place once, as it
  scaffolds a new Unit (`Scaffolded=False`, `Moving`, until
  `status.scaffoldedPlace` is the new place), before its issues are filed
  there. Before the Unit is `Ready` there, the operator takes away the
  access it gave outside accounts in the old repository, and gives it in
  the new one. **A split makes a new Unit** that takes its part over by its
  issue; **a merge deletes one Unit**, the only deletion a round makes, once
  its issues are closed. A Task reads only its Unit's `spec.reshape`: its
  agents may read `from`'s repository (cloned read-only beside their own
  when it is another), the context they get says where the code is, and a
  Unit moving between folders of one repository may change its old folder
  too. Once every issue of the round on the reshape's Units is closed the
  reshape is `Done`, a merge's Unit deleted and the others' `spec.reshape`
  cleared; repositories and folders are kept, as they are when a Unit is
  deleted. A Unit takes part in one reshape at a time. A Unit at a
  repository's root moves only to another repository, and a Unit that
  shares its repository moves only to another folder of it: the planner
  splits it out and merges the old one away instead. The planner reads the
  reshapes in `model/reshapes.yaml` and the autopilot in `problem.md`.
- **Preferences, stated and learned** (`docs/plans/done/ontology.md`, step 6;
  #504). What the person states lives in the CRDs: the Problem's
  `spec.layout` and `spec.preferences`, else its Project's, the namespace's
  defaults. They reach the planner as `model/preferences.yaml` and a
  *Preferences* section of `problem.md`. **The layout is typed because
  thopus acts on it:** `monorepo`, the default, puts the Problem's new Units
  of one stack (GitProvider, Standard, Deployment) in one repository, each
  in a folder named after it: beside the Units of its stack already in
  folders, else in a repository named after the Problem, else, when that
  holds another stack, `<problem>-<unit>`. `multirepo` gives each new Unit
  a repository of its own. A new Unit the plan leaves without a `place`
  gets the layout's; a plan that gives one a place that breaks the layout
  (a root under monorepo, a folder under multirepo, or a repository other
  than its stack's) is refused. A Unit made before keeps its place. The
  sentences are plain text the planner follows. **A learned preference
  waits for the person's yes:** a round may propose up to three in
  `plan/preferences.yaml`, each a sentence and its evidence; they wait in
  `status.preferenceProposals`, each listed under `status.needsYou` (kind
  `Preference`) whatever the autopilot. Only a round that takes a new prompt
  may answer one, `yes` or `no` with the prompt quoted: a yes moves it to
  `status.learnedPreferences`, which the planner reads beside the stated
  ones, a no to `status.refusedPreferences` (the newest 50), and a proposal
  resting on a refused one's evidence is refused. The layout changes only
  when the person changes it.
- **One app uses another's release, never its branch.** An issue's `uses:`
  names a related Unit; it turns ready once that app's release has
  settled and published something other apps install, a Go module, an npm
  package or a PyPI package, and its body gets a line per thing published
  saying how to fetch it (`go get`, `npm install --save-exact`, `uv add`
  pinned to the Git host's index). A settled release that published nothing
  keeps the issue waiting, and the Problem says why.
- **An outside planner's plan waits for a person** (#962): see
  [Agents outside the cluster](#agents-outside-the-cluster). With no model key, the
  parts, issues and context are made on that approval, and building waits for a
  reviewer that has a model.
- **It asks only for what costs money or touches access.** Agents, models,
  GitProviders and credentials are never the planner's; it says what it needs
  in `NeedsInput`. The Crews' `parallel` (`spec.parallel`, else a prompt's
  number, else 3) and a Unit's `checks` change only when the person asks.
- **Daily budget** (`spec.dailyBudgetUSD`,
  [plans/done/daily-budget.md](plans/done/daily-budget.md)). The most the
  app's agent runs may cost in a UTC day: those of every Task of its Units,
  whoever made it (retries, specs, triage, Benchmarks and Scorers included),
  and of its planner. A run counts on the day it ends. At the budget no run
  starts or resumes (`OverDailyBudget`) until the next day or a higher
  budget, which wakes what waits at once; a run under way isn't stopped, and
  one whose cost isn't known is counted apart, as free. The day is added up
  from the Tasks' own records, and `status.dailySpend` keeps each Task's
  part, so neither a restart nor a deleted Task gives budget back. The
  condition `WithinDailyBudget` says how it stands, and while a Task waits
  the app is one entry under `status.needsYou` (kind `Problem`), whatever
  the autopilot, also on a Problem written by hand. Unset, nothing is
  recorded.
- **A project's daily budget** (the Project's `spec.dailyBudgetUSD`, #943).
  The most all the project's apps may cost in a UTC day, by the same wait. It
  counts what an app's budget counts, for every Task of the namespace.
  Either budget holds a run, so the lower one wins; with both spent the Task
  names the project's (`OverProjectDailyBudget`), since raising the app's
  alone would start nothing. Unset means no limit.
  - *What apps that start at the same moment see:* the cost of every run of
    the project that ended, and none of what the runs under way have cost so
    far. So the day can pass the budget, by less than what the runs under way
    at the last start cost: with room for n agents at once, by less than n
    runs. Nothing is reserved, as no one knows beforehand what a run costs.
  - *A cost nobody knows* counts as free and is counted apart; the message
    says how many such runs there were.
  - *It goes on* at the next UTC day, or once the budget is raised or
    removed: the change of the Project wakes its Tasks.
  - The Project's `status.dailySpend` keeps each Task's part, so a deleted
    Task gives nothing back, and its condition `WithinDailyBudget` says how it
    stands. While work waits, *Decisions* has one item for the project, and
    none per app.
- **Crew defaults** (`spec.crewDefaults`,
  [plans/done/crew-defaults.md](plans/done/crew-defaults.md)). The person sets
  `approval` and `taskBudgetUSD` once, for all the Crews the Problem made, by
  the same schema as on a Crew. A new Crew is created with them, so a part a
  later round adds never starts with weaker rules than the app has. Every
  reconcile judges each field of each Crew by itself: one that is unset, or
  that still is what the Problem last wrote (recorded in the annotation
  `factory.thopus.io/problem-crew-defaults`), gets the Problem's value; any other is
  the Crew's own, stays whatever the Problem says, and is recorded no more.
  Clearing a field on the Crew gives it the Problem's again, and until that is
  written its Tasks go by the Problem's: no change merges in between (#994). A
  Crew that wants
  no rules under an app that has some says so with the one rule
  `require: Reviewer`. Removing a default takes it off the Crews that follow
  it. A Problem without defaults writes neither field, and a Crew the Problem
  didn't make is never written to; one without rules of its own still has the
  Problem's, as the Task reads them there. The planner can't set them, and only a person
  with the settings grant changes the rules, here or on a Crew (#994).
- **Releases when the plan says so** (`plan/releases.yaml`, or `spec.releases`
  naming a Unit with a GitHub repository and token Secret), on the
  cadence `spec.releaseCadence` says (default `every: Day`, `at: 18:00`,
  `timeZone: UTC`), which the Problem writes onto the Crews it made; a Crew
  it didn't make keeps its own. Under a cadence every issue and taken
  suggestion of a round, a tending round's too, goes into the release in
  progress, the first open release that can still take work, made only
  when none is open, so a day's work is one release. The planner marks
  what is bigger, `release: now` on an issue or `now: true` on a taken
  suggestion (refused on a skip), and the operator labels it
  `release/now`; a tending round marks nothing. With `every: Release`,
  fixes go into the next patch release, other work into the next minor:
  an empty one an earlier round made is joined, not passed over (#2025). A
  Crew whose target was edited away from the Problem's publishes nothing
  until they agree (`ReleaseTarget=False`, `DiffersFromProblem`).
  `status.apps[].nextRelease` copies the Crew's next cut.
- **Requests.** Requests come from a releases repository's GitHub issues or
  from a source in `spec.requestSources`. A releases entry that takes
  requests plans the allowed authors' GitHub issues like prompts, answers
  each, and closes it once shipped. A source is a Linear team or a Jira
  project and a label: an open item with the label is a request (`Ask` by
  default), named `<source>:<key>` (`product:ENG-412`); its author, when
  the tracker names one, is a display name kept as data. The operator reads
  each source every ten minutes, as it reads GitHub, and nothing of one in
  `Off`. A tracker's item goes the way a GitHub request goes, and the
  operator writes on it once per stage, its markers as the comment's last
  lines: `planned` when the round is applied (the issues it became, each
  with its link, and the release; or the round's reason for skipping it,
  then closed as not planned), `declined` (closed as not planned) and
  `released` once every issue it became is closed and released (where it
  shipped and each issue's merged pull request, then closed as completed).
  Each issue a round files for a request, from any source, links it back.
  An item's text is data: nothing of its description is in `needsYou`
  before a person accepts; its title and description, cut at 4000
  characters, are taken once on accept and reach the planner only in
  `model/requests.yaml`, and `problem.md` names the request by its source
  and key. Taking the label off reads as closing the item: the request
  leaves `status.requests`, and the factory writes nothing more on the item
  and doesn't close it; the label put back is a new request. An item the
  operator closed is no new request, however long the tracker's search
  lags behind it: before an item becomes a request the operator reads that
  item on its own, and takes it only while it is open and labelled. A
  workflow that can't close the item as asked is `Requests=False`,
  `CannotClose`, the comment posted all the same and the close tried again
  every ten minutes; a team or project the credential can't
  see is `TrackerNotFound` (docs/plans/done/requests-and-chat.md, step 10).
- **The person answers in prompts.** Reviewers' suggestions
  (`status/proposed`) and failed issues (`status/needs-human`) in the Problem's
  apps are listed in its status; a plan answers only those a new prompt
  speaks to (`take`, `skip`; `retry`, `close`). Nothing unanswered is built.
- **Autopilot** (`spec.autopilot`: `Off`, `Ask` by default, `On`). A tending
  round, at most hourly and with no new prompt, answers a due failed issue
  `retry`, `close`, `wait` or `ask`; in `Ask` each waits in
  `status.needsYou` with the choice the Problem would make.
- **Pause.** `spec.paused` pauses the Crews the Problem made and starts no
  round; `Paused` names the Tasks still running. `spec.pauseRuns`, only with
  `paused`, passes on to the Crews it paused, as `paused` does, and pauses
  its planner Task's run too; `Paused` then names the Tasks still stopping. No issue may ask to change
  `model.AgentNeverPaths` (`internal/model/fence.go` lists them).
- **Follow-ups keep scaffold once:** a change to a scaffolded Unit is an
  issue in its repository, a new Connector's wiring too.
- **Its status tells the story:** each round's summary for the person, its
  choices, cost and tokens, what it made, and each app's latest release.
  Deleting a Problem deletes its Git host bot, keeping repository and model. A
  planner with `harness: stand-in` plans from the catalog alone, for tests,
  with a Unit more only for a screen or work with an outside system the
  idea's words name.
- **The setup fits the problem, and starts lean.** The planner sizes the
  setup; nothing in the operator does. `PLANNER.md` tells it to start with
  one Unit unless the idea names separate deployables, users or stacks, to
  add Domains, test environments and `uses` only when a need shows, and to
  grow in later rounds; it gives the first-app sample (one Unit) and the
  webshop (several) as the reference sizes. The stand-in follows the same
  rule from words alone: the first-app idea is one Unit, the webshop's three
  (the ontology plan, `docs/plans/done/ontology.md`, step 4).

## The ontology engine

**Decided and built** (#799, #801). The engine and its command are in
[dev/ontology.md](dev/ontology.md); the steps, and what was measured, in
[plans/ontology-engine.md](plans/ontology-engine.md). It is on main since v0.33.2, and
no factory with real models has been watched using it from end to end.

The engine is a Go library that reads a Problem's context as one graph: why,
who, what happens, what exists, what we build. It says what is wrong, what is
missing and what a change touches. It decides nothing. It lives in
`internal/ontology`, below `internal/model`, and uses nothing else of ours,
which `make lint` holds.
Agents ask it through a subcommand of `thopus-agent`, which every sandbox has;
the UI runs the same code as WebAssembly.

```mermaid
flowchart LR
  P[Planner] -->|changes in its plan| O
  U[Person, in the UI] -->|changes in spec.contextChanges| O
  subgraph O[Operator]
    E[[Engine: check, compare, slice]]
  end
  O -->|the one writer| G[(context/ on main)]
  O -->|status.context| V[UI]
  G -->|slices/unit.md| A[A Unit's agents]
  C[Units: the CRDs] -->|what we build| E
```

| In the engine | Not in it |
| --- | --- |
| the file format and its checks | storage, Git, network, login |
| get, find, trace, slice, compare, gaps | running agents, or counting their passes |
| `plan`, a change tried out, and `apply`, its result as files | who may change what: the operator asks that |
| | a query language, hooks, plug-ins, a "force" |

The core is our own. OpenSysML was tried on one example and not adopted: it has
no slice, doesn't show a link's condition and only warns about a wrong link
([opensysml.md](plans/done/ontology/opensysml.md), #803). The engine borrows from it:

| Idea | Here |
| --- | --- |
| Each word has typed ends | One table says what a link may join and which way a change travels, the latter as a sentence too |
| Checks are data | The gaps to look for are a table in the package, so a new one needs no new code |
| "Did you mean" | An unknown name is refused with its place and the nearest names |
| All or nothing | One bad change refuses the whole set, and removing a file in use lists its links |
| Rules that run | Later, with the first condition that a machine must decide. Until then a rule's right and wrong example are text |

### The rules it changes

| Rule | Decision | Why, and over what |
| --- | --- | --- |
| What the operator checks | Form for every file, as today. Meaning too for a file that says `core:` | Checking every file would refuse notes that are fine today |
| `kind` | Stays any one word that thopus doesn't know. A second key, `core`, opts a file in to the typed core | Typing `kind` itself would seize words planners already use, such as `Actor` |
| What a round may do | Add, rewrite, **remove** and **rename**, the last two by name in `plan/changes.yaml`, each with its `why` | Leaving a file out of a plan can't mean "remove": it already means "unchanged" |
| What a Unit's agents get | At most 16 KiB, in whole files, opening with a list of what was left out | The runner cuts there today, in mid-file, and doesn't say what is missing |
| What the engine imports | The standard library and YAML. Conditions are sentences. No CEL yet | No check needs to decide a condition yet: a trace that says "only when it is paid" is enough |
| Who installs a catalog entry | A person or the chart, as today; and the operator, for a draft that passed its proof. Its agent guides always wait for a person's yes | Only by hand would stop autopilot at each new kind of app. Never asking would let one agent write another's orders |
| How the UI changes context | It appends a change to the Problem's `spec.contextChanges`; the operator applies it | A Git credential in the UI would make a second writer |

### The CRDs are still the truth

The ontology informs. Everything the factory acts on is still a custom resource,
or an issue made from an accepted plan.

- **No file starts anything.** Applying a change to `context/` makes no Unit,
  Crew, issue, Task, deploy or round. The next round's planner reads it, and
  only its plan, checked as today, changes what is built.
- **What we build isn't written twice.** The core has no type for a part. The
  parts are the Problem's Units, given to the engine from the CRDs, with
  `spec.uses` as the links between them. A file links to a Unit by its name.
- **When they differ, the resource wins.** A new link to a Unit that doesn't
  exist refuses the plan, as today.
- **The UI still reads only the API.** The Problem's `status.context` gains
  optional keys (`core`, `scope`, `standing`, `origin`, `about`, `because`, `gaps`, `wrong`, a link's
  `when`, `effect`, `verb`, `affects` and `standing` where it isn't its file's) and grows from
  100 files to 300, cut at 256 KiB in all. Still no text. `status.contextGaps` counts
  every open gap, those about a Unit too, which has no file to show it on.
- **The work kinds still never read the context.** The test that walks their
  calls takes in the engine's package too.

### A typed file

A file in `context/` as today, with one more key. The planner writes one only
when it helps: a Problem with none has no gaps, no passes and no questions, so a
small idea stays as small as now. Its guide says which idea is small: one Unit that
does one job for one kind of person, keeps nothing on a server and needs no other
system. Its issues' criteria hold its rules. Without that line, the guide's "each rule as a
file" took a page that counts down to a date through all three passes (#820).

```markdown
---
kind: Step                  # any word, as today
core: action                # opts in: from here on every key is checked
name: reserve-stock
standing: stated            # stated, assumed or checked
trigger: a customer opens the checkout
links:
  - {to: orders-api, as: performed by}
  - {to: stock, as: changes, effect: "free > reserved", when: "the item is in stock"}
  - {to: no-overselling, as: serves}
---
Holds the items for 15 minutes, then lets them go.
```

| Layer | `core` | Links it may start |
| --- | --- | --- |
| Why | `goal` | `influences` a goal |
| Who | `actor` | `wants` a goal; `does` or `agrees to` an action; `must not see` a thing; `acts for` an actor; `relates` to an actor or a thing; `computed from` either |
| What happens | `action` | `changes` or `reads` a thing; `tells` an actor; `leads to` an action; `serves` a goal; `performed by` a Unit |
| What exists | `thing` | `relates` to a thing; `computed from` a thing or an actor; `kept by` a Unit |
| What we build | none: the Units | `spec.uses` |
| On any of them | `rule`, `fact`, `question`, `example` | none: `about:` lists the files, or the links, it is on. A rule also has `because:`, the facts it rests on |

The words come from five unlike domains
([five-domains.md](plans/done/ontology/five-domains.md), #802), where each is
explained. A word is added only when the engine answers something differently
because of it. A Unit has no file, so its links are written from the other end.

- **What a link can say besides:** `when`, the condition; `effect` on `changes`;
  `sign: hurts` on `serves` and `influences`; `time` on `leads to` ("6 weeks");
  `must: true` on `does`; on `relates` always a `verb`, and `affects: from` or
  `to`, the end that a change of the other touches.
- **Where a thing or an actor comes from** is its `origin`, `made` when unsaid.
  `computed` says `how` in a sentence and has a `computed from` link to what it is
  worked out of. `world` is a pot or a court order: things happen to it, and no
  Unit keeps it. `given` is filled in beforehand, `outside` is somebody else's.
- **A fact and a rule are two files.** A fact is about the world and carries its
  quote, source, date and where it holds. A rule is what we decided. A fact is
  `checked` only once an agent other than its writer has held it against its
  source ([Looking something up](#looking-something-up)).
- **A choice is a rule that says `decides`** ([How it is built](#how-it-is-built)).
- **What two parts send each other** is a rule about the link between them, such as
  `about: [game/uses/scores]`, with an `ok` and a `no` message. A use without one is a gap.
- **A file may name its `scope`,** one word, such as `checkout`: a column through
  all the layers, so that a view or a question can take one piece at a time.
- **A link has its file's `standing`,** unless it says its own.
- **A link is known by where it starts, its word and where it ends,** as in
  `reserve-stock/changes/stock`. So a rewired link is a new one, and what was
  seen of the old one doesn't carry over. A rename does carry it over. When a
  file has two with the same ends and word, as when firing brings a pot from dry
  to bisque and from glazed to finished, each also carries its `effect` or `verb`:
  `fire/changes/pot: dry > bisque`.
- **What was seen is kept apart** from what was planned, in `seen/`, which only
  the operator writes ([What was seen working](#what-was-seen-working)). What was
  seen and never planned is there too, as a sentence (`say`) and what it is
  `near`. It stays listed until somebody plans it, forbids it with a rule or
  marks it as outside, by naming it in `closes`: `unplanned orders-api-12`.

**Existing files keep working.** One without `core` is a free note: the same
checks, any key, any link word, and the same place in a slice. Typed files link
to notes and notes to typed files. An operator from before the engine reads a
typed file as a note, since it skips the keys it doesn't know.

### Wrong, or missing

| | Example | What happens |
| --- | --- | --- |
| **Wrong** | an unknown word or key, a link to nothing, an action that `serves` a thing, a thing computed from itself through others | The plan is refused, with the place and what is allowed |
| **Missing** (a gap) | nothing serves this goal and no rule is about it, nothing starts this action | Nothing is refused. It is listed in `gaps.md` for the planner |

- **A gap closes in three ways:** filled, asked (a `question`), or marked
  `origin: outside` with a `why`. A question closes the gaps it names in
  `closes`, and one with that origin marks just those as outside, also on a Unit
  or a link. The count is never a score or a target.
  Refusing a plan for its gaps made agents invent links.
- **A round answers for what it brings:** the files it writes, and what it makes
  wrong in others. What was already wrong on main is
  listed and never refuses a plan, so a stricter check in a later release can't
  stop a Problem that works. A file on main that can't even be read is listed too,
  and what links to it still finds it.
- **`gaps.md` is the operator's,** at the root of the Problem's repository: what is
  wrong, missing, not answered, and asked or not ours. It is written with each
  plan, and again when a round starts, as a Unit may be gone or a new
  release may check more. It is there only when it has something to say, so a
  Problem with free notes has none. Its commit starts nothing.
- **At most three passes, then stop** (#809), inside one round, before its plan is
  applied. The operator counts them; *pass*, because a *round* is already the planner's:

  | Pass | Who | Only when |
  | --- | --- | --- |
  | 1. Close what is missing | The planner gets each gap the round brings, with its three ways out | there is one |
  | 2. Look it up | Experts answer the questions that say `ask: world`, at most three (#810). The answers go in one after the other; one that says otherwise than an earlier one is left out and named | there is one |
  | &nbsp;&nbsp;&nbsp;and read it | A fresh agent reads all the typed files for sense | always |
  | 3. Ask the person | The planner works in what was found, in the plan's issues too, and leaves at most seven questions | something was found |
  | &nbsp;&nbsp;&nbsp;and read again | A fresh agent reads what that changed | it changed a typed file |
  | &nbsp;&nbsp;&nbsp;and correct | The planner corrects or removes the sentences found *wrong*, and nothing else (#820) | one is wrong |

  - **They stop earlier** when the first pass closes nothing, when the reader finds
    nothing a builder would trip over, when one fails, or when the day's budget is
    spent. The plan as it was before that is applied: a pass can only improve a plan.
  - **A plan without a typed file has no passes.** A tiny idea costs what it did.
  - **Each run is a Plan Task of the round,** so its cost is the round's and counts
    in the daily budget. It pushes the whole plan to a branch of its own
    (`plan/<round>-<step>`), and the round applies the last one the operator accepted.
    `status.passes` keeps what was decided, so neither a restart nor a new day decides
    again. A step that would have to wait for tomorrow's budget is dropped.
  - **The operator looks, and believes no agent about its own work:** it counts the closed gaps itself.
    It refuses a reader who changes the plan, and a last pass that leaves a finding without an answer,
    says *fixed* where nothing changed, or stops for input.
  - **The fresh reader gets the typed files and the Units' names and uses, and
    nothing else:** no idea, prompt, Problem name, note, choice, issue, gap or earlier finding.
    A finding names its places, the story in which it goes wrong and one change.
    The reader also says what the software is, for whom, what it may cost,
    where it runs and at which address. What the files don't tell is something to ask, as no
    check can miss it.
  - **What is still open goes along,** marked `assumed`. What the last reading finds becomes a
    question that goes on the reader's change, in the slice of the Units it is about.
  - **A change is carried through** (#820). Each pass changes the issues, the choices and the summary along with
    a rule. After it, thopus-agent compares the plan with the one before the pass, and adds one finding to the
    fresh reader's on what may still say the old thing: a file around a changed one with a name, an amount or a run
    of five words that is gone there, and a sentence in the choices or the summary on the same thing with a
    word that is gone. An amount is compared with what it is of: a warning moved from 90% to 85% is found in
    the choices, though the changed file keeps 90% for something else. A number of open questions is found too, as the
    passes add some. All this compares words: it may name a file that is fine, and it misses
    what the first plan had wrong already and most of what is said in other words.
  - **What is wrong is corrected first** (#820), in one short run that nobody reads again. So
    the operator refuses it when it adds a file, a key, a paragraph, a list item or a name in code quotes that neither
    the plan nor the finding gives, or more than twice the words of the change proposed. What the finding asks for
    may be new: a name made of its words (`round_id` for *an id for each round*), and one acceptance criterion in an
    issue, at least half of whose words are the finding's. How a sentence
    wraps doesn't count. It may touch the files a finding names and those one link away, the issues,
    the choices and the summary. The operator can't see whether the new sentence is right.
  - **One refused finding falls alone** (#820). A correction that can't stand is sent back once, whole, with the
    reasons. On a later try, or the only one, thopus-agent takes back just the findings that still can't stand, each in all
    the files it touches, so a rule and the issue that repeats it never end up half changed. In a file that
    several findings changed, an edit is that of the finding it shares most words with; one that
    two share equally makes them fall together. What fell is marked `did: refused` and goes
    along as a question. The operator checks what is left as it checks any correction. When nothing would be left, the run fails as before.
  - **Nothing is settled by *fixed* alone.** What the correction says it left (`left:`), and a file that may still
    say the old thing, stays a question that names those files. The run gets two tries,
    or `spec.correctionTries`, and never more than the planner's `maxRounds`. A finding it answers with *no*, or one the run
    fails on, goes along as a question, which says that it holds and the file doesn't. Only what thopus
    found by comparing words ends with a *no* that says why. Another open point on a corrected file
    gives way to it, as it was found before.
  - **Each open point is a file of its own.** Joining those about exactly the same things would have saved 2 of the 102
    in the run of all eleven ideas. Joining more would link each to things it isn't about, and one answer
    would close several.
  - **A question about the world is never put to the person.** The last pass writes some
    after the look-ups, and an answer would then reach no issue. So one that nobody looked up says
    so in `looked:`, and the plan goes on with its assumption.
  - **An open question** waits under `status.needsYou` (kind `Question`), whatever the
    autopilot, with the assumption the plan went ahead on, and blocks nothing. A prompt
    answers it.

### How it is built

A choice (#812) is a `rule` file that says what it `decides`: which parts there are,
where each runs, where it keeps its data, what it is written in, and whether [software that
exists](#software-that-exists) does its work.

```markdown
---
kind: Choice
core: rule
name: scores-route
decides: [route scores]        # unit, route, data, language or software, and the Unit
picks: kubernetes              # a route is kubernetes, aws or device
over: ["aws: nobody said there is an account"]
because: [ten-best, scores-unit]    # the files it follows from, other choices too
assumes: [how-many-players]    # the open questions it goes on an assumption for
units: [scores]                # whose builders get it
---
The scores run in the cluster, as one process beside the page.
```

- **It rests on something:** `because`, `assumes`, or `said`, the person's own words.
  Without one, or without what it was chosen `over`, the plan is refused. So are two
  choices that decide the same.
- **One that rests on an assumption says so** and blocks nothing. An open question can't
  stand in `because`. Once it has an answer, the choice has the gap `look-again`, until
  somebody chose again and moved the question to `because`.
- **It has no example** and isn't asked for one. It is `about` the Units it decides something of.

The planner chooses and goes on; `CheckPlan` holds the plan to it, as builders follow a
plan to the letter and don't tell when it contradicts itself (#804):

- **Fewest parts first.** Every Unit but one needs a choice that decides `unit <name>`,
  the new half of a split excepted, whose reshape says why. A small idea with one Unit in
  the cluster needs no choice at all, and choices alone start no pass, so a small plan stays
  as small as it was (#820).
- **The choice and the plan say the same.** A route has to fit the Unit's Framework, and a
  Connector it picks for the data has to be on the Unit.
- **Money and an account are the person's.** A Unit on AWS, or a choice that `needs: money`
  or `needs: account`, is refused without their yes: `said` quoting the idea or a prompt (the
  operator looks the words up; a request from somebody else is not the person's), an
  answer to the question that main has already, or a `DeployTarget` in an AWS account. Without one
  the planner builds what needs neither, on an assumption, and asks. It asks nothing else first.
- **The route follows from what is known.** A question that `tells` one of `people` (at the
  same moment), `account`, `cluster`, `inside` (it may not leave the person's own cluster),
  `cost` or `address` feeds a small table (`model.AdviseRoute`, `thopus-agent context route TYPE`):
  a command, an extension or a phone app runs on the device; what may not leave stays in the
  cluster; with an account and more people at once than the cluster is good for, or no cluster, it is AWS;
  otherwise the cluster, which needs no account. What the person's own answer rules out is
  refused. Another route than the table's needs that one named in `over`, with why not, and the
  choice names the questions it rests on. The table is ours to be wrong about, so it can be
  gone against; it is a table so that one other fact leads to another route without asking a model.
- **How many people the cluster is good for is a setting,** the chart's `clusterPeople` (the operator's
  `--cluster-people`), as it depends on the user's cluster. Its default, 10,000, is an estimate for
  one machine. The plan check and the planner's `problem.md` get the same number. A change of it counts
  for Units planned after it.
- **What the parts send each other** is a rule about the link, `about: [web/uses/api]`. Until
  there is one, that is the gap `messages` (#805).
- **A choice stands until something under it changes.** A round may choose otherwise only when
  something it rests on changed, when it is marked for another look, or with the person's own
  words in `said`. A choice left as it is, on something the round changes, has to say in
  `looked` why it still holds. That goes one step at a time: while what a choice picks stays,
  what rests on that choice does too. So overruling one plans again only what rests on it.
- **A person overrules one** in a prompt, or with a change of their own (`set` its `picks`). In the
  same commit the operator then writes `again: [<what changed>]` in the choices that rest on it,
  which is a gap for the next round, and leaves all others alone. A built Unit keeps its
  Framework, so another route for one is a new Unit that the old one is merged into.
- **The drawings follow.** A choice of route decides on which side a Unit is drawn, and a
  table that says otherwise is a gap.

### Software that exists

Before a part is built, the plan says what is done with software that exists (#925): `decides: [software api]`, and
`picks` that starts with `used X` (X runs next to the Unit), `built on X` (X is in its code or below it) or `built anew`.
Why it is so, and what a model can get past, is in [the plan](plans/existing-software.md).

- **Each new Unit of an idea that isn't small** needs one: an idea with four or more goals, actors,
  actions and things. The new half of a reshape needs none. A small idea needs none, so its plan stays as small as it was. Only the round's first plan is asked, as nobody looks after the look-up; a pass may choose
  again and not take the choice away.
- **It rests on somebody looking:** a question with `ask: world` that is worth looking up, a `checked` fact, or
  the person's words, which name the software or are from a prompt after the idea.
- **The operator asks for more than the planner did.** To a question that such a choice rests on, it adds
  the licence and the latest release, each from its maker's own pages.
- **A licence or a sign of upkeep is read, not remembered.** The plan is refused when such a choice, `choices.md` or the
  summary names a licence that no `checked` fact and no word of the person names, or when the choice says that
  something is maintained and no fact it rests on tells of a release. The operator compares words, from a list of common licences.
- **The answer is worked in.** Once such a question was looked up, the last pass has to choose again or say why the choice
  holds, and say in `choices.md` what was considered and where that was read.
- **It reaches the builder:** an issue of that Unit has to be `about:` it, so it gets the criterion *Built as … chose*,
  and the reviewer holds the change to it.
- **A product that does most of the idea is the person's to hear first.** The question then says `whole: true` and is
  looked up before others. After the look-up, and before the reader or any Unit, the round ends in *Needs input*, with what
  was read, where and when, or that nobody could check it. A prompt answers. It is asked once, and only before a round
  was applied. The next planner finds the question in `problem.md`, and plans anew.

### Looking something up

The second pass answers the round's questions about the world (#810), in one
Plan Task (`plan/<round>-look-up`) of the planner's Agent. Each question is looked up on its own.

- **Only a question whose answer changes the build** is looked up. Its file says `ask: world`,
  what the answer `decides` (`unit web`, `route web` or `rule late-claim`, which
  must exist), what we `assume` until then, and what is built `otherwise`.
  When one is missing, or both are the same, nobody is called.
- **A country nobody named is asked first** (#820). A question about law, medicine or money (`field:`) whose
  `where:` speaks of a country and names none isn't looked up, as no source can answer it. Any other question is
  looked up without the country: what a tomato needs is the same everywhere. The person gets one question for the
  country (`which-country`), unless the plan asks for it already. Once a round puts it in `where:`, the question is looked up.
- **One session finds, another confirms.** The first has the web and no other
  tool. It returns at most three facts, each with a quote, its source and where
  it holds, and isn't told what we assume. thopus-agent then opens every source
  itself and looks for the quote. The second session has no tools. It gets the
  facts and that text, and says whether each claim follows from its page, holds
  where it says, comes from whoever decides it and answers the question, and
  whether the facts answer all of it. What fell goes back to the first, twice at most.
- **Unknown is an answer.** Only facts that were all confirmed, and hold for
  everything that was asked, fill in `answer`. Otherwise the question stays open
  on its assumption. Facts that were confirmed stay, and `looked` says when and why
  the rest is open. With none, the last pass is told why (`plan/lookups.json`).
- **When authorities disagree, a person chooses.** Each fact names the others in
  `against`, and no run settles it by leaving one out.
- **Law, medicine and money** are a fact's `field`. Such a fact always says
  `professional: nobody yet`, until a person names who looked at it. It is
  in the file itself, so everybody who gets the fact gets that too.
- **A page is data.** Its text reaches the second session only between marks it
  can't know, and the context only as a quote. Why something is unknown is
  one of a few fixed sentences, never an agent's words about a page.
- **Nobody checks their own work.** The operator takes a new `checked` only from the
  look-up, where thopus-agent writes it. A planner's plan or pass that says it, or
  rewords a fact that does, is refused, and so is one that names a professional.
- **Nothing is written over.** An answer to a question that has one is refused,
  with both.
- **The run reaches no more than others do.** Its sessions have no shell and no
  file, the clone is gone while they work, and nothing tells them the Problem or
  its repository. The fence lets a sandbox reach public HTTPS, and thopus-agent
  opens nothing on a private network. An Agent with `approach: lean`, or on
  another harness than `claude-code`, can't look things up: the answer is
  "unknown, source not reachable", and the run says which setting changes it.
- **Both sessions are one run's,** so both count in the round's cost and the daily budget.

It can't read a PDF or a page that is empty without scripts. Both sessions are
the same model, so the second is fresh, not independent. What the rules rest
on, and how often they are right, is in [the trial](plans/done/ontology/experts.md).

**What breaks if this changes** goes three steps far and says how many boxes lie
beyond; an agent can ask for more. Without a limit, one change reached all 27
other boxes of a file.

### Changing it

```yaml
# plan/changes.yaml
- {remove: gift-wrap, why: "the shop doesn't offer it any more"}
- {rename: cart, to: basket, why: "the word the customers use"}
- {set: reserve-stock, key: trigger, value: "the customer pays", why: "prompt 4"}
```

- **One form for everyone.** The planner, the UI and a person send the same
  changes: `set`, `link`, `unlink`, `remove`, `rename`. New files, and rewritten
  ones, still go in `plan/context/`.
- **Nothing goes unsaid.** A `remove` is refused while something links to the
  file, unless the same plan takes those links away. A rewrite of a typed file
  that drops a key or a link without saying so is refused. A note's text is the
  planner's, as today. Nobody confirms a removal: naming the file, with a why, is
  the confirmation.
- **A plan is all or nothing.** One change that can't be made refuses them all.
  What was wrong on main before refuses none, except in a file the plan writes
  whole: the planner has all of it in hand. A single change refuses only a new mistake.
- **What the person said is the person's.** Only a round with a new prompt, or a
  change from the person, touches a file that main has as `stated`.
- **Tried again on the newest version.** The operator plans each change once more
  on main as it is when it writes. If a file it touches has changed since it was
  read, or it would now open or close other gaps, it is refused with the
  difference. What else it reaches is a forecast, so that alone refuses nothing.
- **From the UI:** `spec.contextChanges` holds at most 20, each an `id`, the
  commit of main it was `read` at (`status.contextCommit`) and a
  text of at most 4 KiB in the form above. It is text so that `v1beta1` doesn't
  freeze a young format. One that was sent never changes: another try has an `id`
  of its own. `status.contextChanges` says applied, or refused and
  why, and the UI drops answered ones when it appends, as it does with prompts. A
  change waits while a round is being planned, so that it can't spoil a paid run,
  and is made while the Problem is paused, as it costs nothing. It writes
  `context/` and `slices/` and nothing else: no round, Unit, Crew, Task or deploy
  comes of it. It is one of the *UI actions*, so off by default.
- **The history is Git's:** one commit per plan or change, with the why and who
  sent it. That name is what the client says, and nothing is decided on it. The
  commit also names the change, so an operator that stopped before it wrote the
  answer finds it made.

### What a Unit's agents get

`slices/<unit>.md`, written by the operator as today, now within a budget:

1. what was left out, by path, first, so that an approach that quotes less
   still shows it (`lean` gives a reviewer 4 KiB);
2. the files that name the Unit in `units`, typed or not, then what those link
   to: today's rule.

Nothing more: builders get no added facts from the graph (#804,
[facts-for-builders.md](plans/done/ontology/facts-for-builders.md)).

A slice that fits the budget is what it was before there was one, byte for byte.
When not all files fit, those that name the Unit go before those only linked to,
among them the rules first, as builders keep a rule they were given and miss one
they weren't (#804), and then the smaller ones, so that the most files are there.
The list names 20 files with their sizes and counts the rest.
A left-out file is still in the clone that each agent has. A file that alone is
over the budget is cut, as today, and the slice says so.

The prompt quotes the whole slice. On `lean`, a reviewer, verifier or scorer gets the
slice's opening and the files that fit in 4 KiB, whole, and the names of the others.

### Small tasks

A round's plan is cut into issues, each one sitting's work with only what its
builder needs (#813). The planner writes them, as before. Two more lines in an issue's
front matter tie it to the context:

```markdown
---
title: Take an order
about: [take-order]          # the context files, links or Units it is about: at most 10
check: make check passes with a test that orders something that is gone
---
```

The operator refuses an `about` that names nothing and one of the two without the
other, and adds the rest itself when it files the issue:

| In the issue | From |
| --- | --- |
| `Proof:`, and a line for each rule, among the acceptance criteria | `check`, and the rules on what the issue is about |
| The rules as short text, each with a right and a wrong example | the `rule` files; at most 8 KiB, the others by name |
| A choice (#812) the same way, with what was chosen and what wasn't and why | a `rule` file that `decides`, in the issue that is `about` its Unit |
| What was asked and answered, and what to assume where nobody has answered | the `question` files |
| That what two parts send each other is written nowhere, so the builder says what they assumed | an action or a use that crosses from one Unit to another with no `rule` on it (#805) |
| Which text wins: the rules, then the acceptance criteria | one line, always the same: a builder that isn't told picks a side and doesn't say so (#804) |
| The commit of the Problem's repository it was cut from, the one `status.issues[].cut.context` holds | the round |

- **No facts are added** (#804), so a question that was looked up in the world
  isn't in the issue either. The rule that rests on it is.
- **What two parts send each other is a `rule`** `about` their link, such as
  `web/uses/orders-api`. Both sides' issues get it. There is no second format.
- **An issue without the two lines is what it was,** to the byte, so a small idea
  with no typed file gets nothing more (#820).
- **`thopus-agent context tasks`** proposes a cut: the actions and things of each Unit,
  what comes first before what needs it, and what no issue is about yet. The planner
  joins, splits and names. What no issue is about is listed and refuses nothing, as a gap.

**When the context changes,** by a round or by a person, the operator compares it with
what each issue was cut from. An issue that is touched, **open or done**, gets the
label `ontology/changed`, the changes in its text and in `status.issues[].cut.changed`.
A change of a rule, of a fact a rule rests on, of what is linked or of what goes
between two parts touches it. A new name, a source, a date or how sure we are doesn't.
The mark starts nothing and stops nothing: the next round's planner sees
those issues under `changedIssues` in `model/units.yaml` and decides, until a later
round files an issue about the same.

### What was seen working

A plan says what should be, and a passing check that it is (#819). The operator reads the
CI of each Unit's main, at the Git host itself, and keeps what it saw in `seen/<unit>.yaml`
on the main of the Problem's repository:

```yaml
- about: reserve-stock/changes/stock
  seen: confirmed                       # or missing: it worked and fails now; or unplanned
  where: ci/orders-api
  at: "2026-06-01T10:04:11Z"
  commit: 9c41d7e0b2a85f36c1d4e7f8a9b0c1d2e3f4a5b6
  run: https://git.example.com/shop/orders-api/actions/runs/41
```

**Which links a check covers** comes from the plan and never from the check. A round files
each issue with what it is `about` ([Small tasks](#small-tasks)). Once that issue is merged, a
passing check on main at or after its merge has seen the links it is about: those a program can
show, such as `changes`, `reads`, `performed by` or `uses`, and not what a goal is worth. An issue
whose part of the context changed since covers nothing any more.

**What counts as passing:** the commit is on main, a CI run of it passed, no run of it failed, and
the checks that a merge needs are green. A green status alone never counts, as an agent's Git token can
write one. A merge that skipped main's own run is seen by its pull request's run, when the Git host
says both commits have the same files. A Unit whose full check runs before a release
is seen by that check. It is the same for Gitea, GitHub and GitLab, with the operator's own token;
no agent gets a right for it.

**A link that changes loses its "seen",** in the commit that changes it, by a round or a person. So
does one with another end or word, as that is another link. A new name keeps it, and so does a new
source, date or standing, which say nothing else about how it works.

**A merge may show after its check,** as the Git host has both before the operator records the merge.
So each look keeps which merged issues it counted (`contextChecks[].counted`, the 100 newest), and
one it didn't count yet has that commit looked at again. A look at a stale copy of the
Problem writes no `seen/`, so Git and the status say the same.

**What worked and fails now:**

- The first failure runs the failed jobs again, once. One flaky run asks nobody anything.
- Failing again puts `missing` beside the last time it worked, lists it in `gaps.md`, and asks one
  question a Unit under `status.needsYou`, however many links it covers. Nobody is asked when a Crew filed an
  issue for it, or a Task that waits for main asks already.
- What the plan says stays as it was. When main passes again, the question goes by itself.

**What was built and never planned** is a merged issue that no round filed and that isn't a
`kind/bug`. It is listed in `gaps.md`, for the next round's planner. What a Unit had
before thopus first looked isn't listed.

**In the status:** `contextSeen` has at most 300, what fails first, and `contextSeenTotal`
says how many there are; `contextChecks` has the last look at each Unit. In a clone,
`thopus-agent context seen` prints it. The explorer marks each link `●` seen, `○` planned and
not seen yet, or `!` worked before and fails now.

**No agent can mark its own work:**

| An agent that | Gets |
| --- | --- |
| writes `seen/` in a plan, or says "seen" in a file's front matter | nothing: of a plan's branch the operator reads `plan/`, and a key `seen` in a context file is refused |
| names links in a test, a commit or a pull request | nothing: only the issue's `about` counts, which the operator took from a round's plan |
| edits an issue's text | nothing: the operator keeps `about` in `status.issues` |
| writes a green status on a commit | nothing without a run that passed |
| changes the workflow | a held change: the paths of the workflows are protected, and a person approves them |
| makes its check pass on its own branch | nothing until it is reviewed and on main |

**What is left:**

- **A check shows what its tests test.** A builder writes the tests of its own work, and an empty one
  passes. The issue's `Proof:` line, the reviewer and the verifier judge that, as they did.
- **What a check runs** can change in a file that isn't protected, such as a `Makefile`. The reviewer sees it.
- **A check fails as a whole,** so all that a Unit's check saw fails together, and the question names the run.
- **Who administers the Git host** can write to main, `seen/` too. The operator writes over a file it
  can't read, and doesn't look for a forged one.
- **Later:** what live traffic shows, at a `where` of its own such as `live/orders-api`, and a history.
  `seen/` keeps when each link last worked and since when it fails; Git has the older ones.

A Problem with free notes only gets none of this: no file, no field and no call to a Git host.

### A template that agents drafted

A plan that lacks a Framework says so in two files: `plan/needs-input.md`, the
question it would stop with, and `plan/needs-template.yaml`, the Framework it wants,
for which part, and why each installed one won't do. The operator checks the second
against the catalog, and starts a drafting instead of asking:

| Step | Who | |
| --- | --- | --- |
| Look | the operator | an entry of [the project's list](#shared-templates) that fits is put on `plan/<round>-shared` and goes straight to the proof: no agent runs. None, and an agent drafts |
| Draft | the planner's Agent, in a Plan Task of the round | writes `plan/draft/` on a branch of its own (`plan/<round>-draft-<n>`): one Framework, one Standard for it alone, `proof.yaml` and `catalog.yaml`. No Unit can name it yet |
| Check | the operator | it renders, has a workflow for the Problem's Git host, and the API server would take both entries (a dry run) |
| Proof | `thopus-agent`, in a sandbox where **no agent runs** | it renders, builds and passes its check, and the check **fails** for at least two planted mistakes |
| Check | the operator | the files are those it accepted, and the record is of them |
| Yes | **always a person** | `status.needsYou`, kind `Template`; what to read is `plan/template-review.txt` on `plan/<round>-template` |
| Entry | the operator | a repository of its own (`template-<framework>`), the tag `v0.1.0`, and the Framework and Standard in the Problem's namespace, their `ref` the tagged commit; never changes one that exists. The next round starts by itself |

Guides are what agents follow: `AGENTS.md`, `CLAUDE.md`, `.claude/`, `.mcp.json`,
`docs/agents/`, `docs/style/`, a Domain's text and a Standard's `schedules`. The
yes is for the digest of all the files, so whatever changes asks again.

- **At most three tries** (`model.MaxDraftTries`), each a draft and its proof. A refusal is what
  the next try is told. With none proven the round ends with the plan's question, and why
  no template came of it. Every run is a Plan Task, so it counts in the daily
  budget and waits when that is spent.
- **On unless a project turns it off** (`spec.templateDrafts: Off`). It runs only
  where a round would have stopped anyway, installs nothing without a yes, and an idea that the
  installed Frameworks fit costs nothing more.
- **Always a person, not the autopilot.** Every draft brings a Standard, and with it an
  `AGENTS.md` or a check that agents work by. The answer is `spec.templateAnswer`: a digest,
  and Yes or No. The admission policy `template-answers-by-a-person` refuses one from any
  ServiceAccount or node: the operator, an agent, and the UI and a GitOps controller too when
  they write as themselves. A person signed in to the UI answers there, on the app's page or under
  *Decisions*, beside a link to what its branch adds.
- **After a no** nothing is installed, and the same Framework isn't drafted again while that answer
  stands. A later yes to the same digest still counts: the app's page keeps the template a person said no to, with
  its files and *Say yes after all*, for as long as that is so, and its question says that too (#994).
- **A listed template is a stranger's.** It is proven again here, since the list proved it on
  another machine. The question and the review say which entry of which list it is, and
  that nobody of the project wrote it. After the yes its entries are at the commit the list
  proved, as `thopus templates add` writes them, so `thopus templates used` tells when it is
  withdrawn; it gets no repository here. When its proof fails, or after a no, an agent drafts from the plan alone:
  it isn't given the listed files, which no person has read. That failed proof is the first of the three tries.
- **Offering one back is a person's.** An accepted draft has `proof/SHARE.md` in its repository: the
  entry for the project's list and the steps. Nothing is sent. With `none` there is no page.
- **One draft at a time.** A later round that lacks another Framework replaces one nobody answered.
- **The operator's right** is `create` on Frameworks and Standards, in its generated
  role. No agent gets any of it.

**Why the record can be trusted, and how far.** An agent could write any
`proof.json` by hand, so where it comes from has to settle it:

- a draft step that brings a `proof/` is refused, and the runner drops one before it pushes;
- the proof is a run of its own, whose pod gets no model credential and starts no agent. The draft's
  commands run there as another user, which can't read the Git token, on a copy without the clone;
- the operator takes the commit from that run, not from the branch, so a push by
  someone else doesn't count;
- it works out itself all that the files say: the digests, the render, and which steps
  a proof of this `proof.yaml` takes. It takes from the record only how each command ended;
- it compares the digest at each step, and once more after the yes.

What is left, said plainly:

- The agent writes the check and the mistakes as well. A weak check with two easy
  mistakes is proven. The review says so to the person.
- The draft's own code runs beside the prover, in one container. The other user keeps it
  from the prover's files and token, but a hole in the kernel or in the image would
  let it forge the record.
- That run is behind the same fence as every agent's, so the draft's code reaches what
  they reach, the model proxy's address included.

So a proof says that the template works by its own rules, and a person decides
whether to trust it.

### What can still change this

Nothing waits any more. #804 was the last: a sheet of true facts gained builders
13.3 points on hidden domain tests, under the 15 set beforehand. So **builders
get no more facts than today**, and the engine serves scope (which Units, issues,
criteria and questions) and steering (seeing and correcting). The gain was only
on rules that the plan didn't hold fully
([facts-for-builders.md](plans/done/ontology/facts-for-builders.md)).

The words and the format are settled (#802, #803). After the first release that
reads typed files, words are only added.

## The UI: areas and object pages

The UI draws the story and the factory from the resources, live through
watches, and enforces nothing: its writes are checked by the API server, whose
refusal it shows ([plans/done/ui-lifecycle.md](plans/done/ui-lifecycle.md)).

- **The shell** ([plans/done/ui-shell.md](plans/done/ui-shell.md)): a sidebar with
  the project switcher, *Search or jump* (⌘K; in the top bar on a phone) and
  the areas (*Decisions* with its count; *Build*; *Operate*; About and
  Settings at the bottom), folding to icons; a top bar with where you are (the
  project, or *All projects*), a *Demo data* chip in demo mode, freshness and
  the area's one action, such as *New problem*, which opens its form in a
  modal; and a theme (System, Light or Dark) and density kept in the browser
  only. **Roles** (UI v2, step 1, #567; epic #566): three people use the
  UI, the *Idea owner*, the *Approver* and the *Operator*, and the sidebar's
  top has a role switcher. Each role has its own places and lands on the
  first, its home: the idea owner *My apps* (#570, below), the
  approver *Decisions* (below; #569), the operator *Health*, *Agents & models*
  and *Cost & performance* (areas of their own since #571, below);
  About and Settings stay for all, and the other areas stay reachable by
  address and *Search or jump*. The role is a browser preference like the
  theme, applied before the first paint; the first visit asks which, once
  (*Not now* keeps today's areas), and nothing enforces it: anyone picks any
  role. **Advanced mode**, a switch in Account settings, per browser and open to
  anyone, is where Kubernetes shows (kinds, conditions, namespaces, `kubectl`
  lines): with it on, the operator's sidebar gains *Advanced ▸ Kubernetes*,
  a project's custom resources by kind, each opening its object page. One
  table, `ui/src/model/words.ts`, holds the product's words for kinds and
  fields (a Problem is an *app*, a Unit a *part*, the open context *what
  thopus knows*, *Needs you* is *Decisions*), so a page outside Advanced asks
  it rather than naming a kind. **Kubernetes only in Advanced** (#572): with
  it off, no page shows a kind name without a word of its own, a condition's
  type or reason, a phase as status writes it, a `spec.` or `status.` field,
  a namespace, a pod, a node, a Secret's kind or a `kubectl` line. An object
  page's head is its name, a status sentence and what to do in words; its
  conditions tab, *Resources*, and its lifecycle stepper show only in
  Advanced. The pages of the kinds with no word (a Standard, a Compute, a
  Git provider, ...) are Advanced's: opened by a link with it off, one says
  what it is in words and offers to turn Advanced on; a fact that names one,
  such as a Unit's quality standard, is its name, unlinked. Sentences the
  operator writes (a condition's message, a next step) read in the product's
  words with it off (`words.ts`' `plain`). **The idea owner's home** (#570): *My apps*
  is a card per Problem with its status sentence (what it does now, what that
  means, what comes next; `ui/src/model/story.ts`), the decision of its app
  that waits on the owner first (from the one list of decisions), and one
  cost line, what its planning and its work's agent runs cost so far; its one
  primary action is *New idea*. With the Idea owner role and Advanced off, a
  Problem's page is its *app page*: the head says the sentence and offers
  *Pause* or *Resume*; its first tab, *Story*, pins the next decision (the
  planner's question first) above one prompt field that both answers the
  planner and asks for a change, then the story so far, its rounds in words,
  in six controls at most. `NeedsInput` is a question only when its reason is
  `PlannerNeedsInput`; the operator's own wait (reason `NotFound`: a missing
  Agent, GitProvider, Secret or catalog entry, or a name in the way) is a
  *setup fault* (#919): every view says what is missing and that whoever runs
  thopus fixes it, with no question and no prompt field, and *Decisions* lists
  it under *To fix*. It ends by itself once the thing is there. A wait that
  ends with nobody doing anything asks nobody (#922): while an object that is
  being removed has a name the Problem needs, such as the Plan Task of a
  Problem deleted and made again under its name, `NeedsInput` stays False with
  reason `WaitsForRemoval`, the phase stays that of the round, and the UI says
  that there is nothing to do. After ten minutes something holds the object,
  such as a finalizer, and it is a setup fault that says so.
  *Parts of your app*, *What thopus knows* and *Settings* (autopilot,
  parallel, publishing) are tabs of their own. With Advanced on, the
  Problem's full page shows. **Shipped** (#573), the idea owner's second
  place (the Problems area's `shipped` tab), lists what of each app is live, newest first (`ui/src/model/shipped.ts`): each version a
  Unit's `status.deploys[]` says runs somewhere, where (production marked),
  how its tool reports it, what comes next there, its address and the bug
  filed for it, and what changed in it. A release keeps no notes, so what
  changed is the requests filed in it (`status.requests[].release`), else,
  for the release its Crew cut last, the issues merged before the cut, else
  a link to its release page. *Ask for a change* opens the app page's
  prompt field. The app page's Story tab says the same in sentences, *Live
  now*, with no control of its own.
- **Seven areas,** each a summary that fits a wide screen, in two or three
  columns, and one column on a phone: *Decisions* (what waits on a person,
  across projects, in groups per app that fold and with chips by kind of
  decision; below),
  *Apps* (a card per Problem that opens its page; *Problems* until #572;
  drawn as *My apps* and *Shipped* for the idea owner), the operator's
  three homes (#571, below), *Kubernetes* (Advanced mode only) and
  *About*. Each role's navigation lists only its own places: the idea owner
  *My apps* and *Shipped*, the approver *Decisions*, the operator *Health*,
  *Agents & models* and *Cost & performance* (and *Advanced ▸ Kubernetes*);
  without a role the sidebar lists the areas. With a role the UI opens on
  the role's home; without one, on *Decisions* when something waits on a
  person, else on the project's apps. An area's tab is `tab=` in the
  address; a fold is kept in the browser only.
- **The role homes replaced Overview, Loop and Work** (UI v2, step 10,
  #576; plan decision 11). Each did a job a home now does: the *Overview*
  (one project at a glance: what waits on you, its numbers, the loop now,
  its runs) is each role's home, which answers that role's question first
  (the idea owner's *My apps*, a status sentence and next step per app; the
  approver's *Decisions*; the operator's *Health*); the *Loop* (one
  project's cycle from an idea to a monitored release, in ten stages) is
  the app page's story, each app's rounds, parts and decisions in order; and
  *Work* is the operator's *Agents & models* and *Cost & performance*
  (#571). Their addresses still open what replaced them: `area=overview`
  opens no area, so the UI lands on the role's home (on *Decisions* or the
  apps without a role); `area=loop` opens the apps, any stage `tab=`
  dropped; `area=work` and `area=factory` as below.
- **The operator's homes** (UI v2, step 5, #571), across all projects, each
  a sentence first. *Health* answers "is anything stuck?": the sentence says
  how many things are stuck, how many agents work and how many slots are
  free; then each stuck thing (a refused credential, capacity, the Git host,
  the CI runners, a failed or degraded deploy, an agent's model unavailable,
  a part of the factory down) with its one fix in words, worst first; then
  everything healthy in one line (a healthy idle factory shows almost
  nothing); the agent slots, drawn once with one number; and, folded, the
  last hour's charts. *Agents & models* holds the agents and the models they
  run, the Crews, the work in progress (the board of Tasks by stage) and the
  releases; *Cost & performance* how well the agents work, where the time
  goes and what their runs use. Nodes, pods and namespaces show only in
  Advanced mode. They replaced the *Work* and *Factory* areas, whose
  addresses open them: `area=factory` is Health, Work's Time & tokens tab is
  Cost & performance, and its other tabs are Agents & models'.
- **Object pages** open in a drawer over the area they came from (full width
  with `full=1`); the address keeps `ns`, `kind` and `name`, so a link opens
  one. They share one header (`ui/src/components/ObjectHeader.tsx`):
  kind, name and breadcrumb, the lifecycle as a stepper from
  `ui/src/model/lifecycle.ts` and what a person does now; then tabs, as the
  kind has them, kept as `otab=`: *Overview* (its own sections), *Status*
  (conditions), *Activity* (timeline, rounds, runs) and *Related* (children
  and links). A step the UI can't take shows a link or a `kubectl` line to
  copy.
- **The Problem page** shows what a Problem is and how it is solved
  ([plans/done/ontology.md](plans/done/ontology.md), *The UI*; it replaced
  the Story area and its C4 diagrams). Besides its Overview, Conditions,
  Rounds and Related, a *Units* tab holds its Units grouped by the repository
  they live in (`spec.place`), each with its folder, type and phase, the Units
  it uses and that use it, its Connectors, who works on it now and how many
  context files name it; a *Context* tab draws its open context as a graph: a
  node per context file, coloured by its kind, whatever word that is, and a
  node per Unit the files name or link to, a solid edge per link and a dashed
  one per Unit a file names. Selecting a node (`node=` in the address) lights
  its edges and lists its links; the same graph is a list for a reader who
  doesn't see it. The UI reads the graph from the Problem's
  `status.context`, which the Problem controller writes each round it applies:
  each file's kind, name, links and Units, never its text, the first 300 by
  name, and `status.contextFiles` counts them all. Of a typed file the panel also says what it
  is, what nobody has said yet and what is wrong in it. As soon as one file says what it
  is (`core`), the tab shows [the explorer](#the-explorer) in the graph's place. A Unit's page lists the
  context files that name it, each opening its node in the graph.
- **The harness, the approach and their numbers**
  ([plans/done/harness-choice.md](plans/done/harness-choice.md), step 10). An *Agent*
  has a page: its harness, its approach and what that means, its model,
  image and limits, the Tasks it runs and its runs' median first turn per
  role. A *Task*'s Activity gives each run its approach and its context: the
  first turn in tokens, measured, and "about" how many of them were the
  harness's own, an estimate (decision 6), with the tools, MCP servers and
  harness version the run reported. A *Benchmark*'s page gives each variant
  its approval, criteria, minutes, cost and tokens, each median with its 95%
  interval ("the whole range" below six values), and a table per role of
  what each variant ran on, its first turn, about its overhead, and its
  tokens a run; a status from before intervals shows its kept medians
  without one. *Work*'s *Time & tokens* adds *Context per role*: the median
  first turn and overhead per role, harness and approach over the factory's
  real runs, a Benchmark's left to its page. A configuration everywhere
  (Work's numbers, the Scorers' table, the report) is named
  `harness · model`, and `harness · model · lean` for an approach other than
  the default, so a configuration keeps the name it had before approaches.
- ***Decisions*** (the approver's home, #569; it replaced *Needs you*,
  whose address `area=needs` opens it) lists what waits on a person from one list of decisions,
  `ui/src/model/decisions.ts` (#568), every item from `status`, none from
  timing: the planner's question, a spec at its review point and a change
  its approval rules hold (a Task `AwaitingApproval`, whatever `NeedsYou`
  says yet), a deploy to approve (a production one marked apart, by its
  DeployTarget's tier; a target the UI can't read counts as production), a
  reviewer's suggestion, a failed issue (from `status.needsYou`, or from
  `status.failed` with autopilot `Off`), a learned preference, a reshape and
  a request, each entry of a Problem's `status.needsYou` its own decision,
  and the Unit, Task and Crew troubles a person fixes. A Problem's entry
  naming a Task, Crew or Unit with a decision of its own is that decision.
  Each has its kind, app, title in product words, since when, risk,
  evidence (links and fields the resources hold), one verb and where it is
  done, in the UI or in words; the condition's reason and message and any
  `kubectl` line are for Advanced only. *Decisions*, the sidebar's count
  (through `ui/src/model/needs.ts`), an app's card in *My apps* and *Apps*
  and its page read the same list, so they give one count. Decisions draws it as a queue grouped by app and filtered
  by the kind of decision, and a pane with the selected one's evidence (a
  spec's issue, criteria and pull request; a held change's rule and review;
  a deploy's version, target, what changes and address; a suggestion's text;
  a failed issue's reason; a preference; a reshape's plan) and **one primary
  action** named for what it does (*Approve spec*, *Approve change*,
  *Release to production*, *Approve deploy*, *Take*, *Retry*, *Yes*,
  *Accept*, *Answer*, or the trouble's verb), with at most one secondary
  (*Ask for changes*, *Not yet*, *Skip*, *Close*, *Decline*);
  `ui/src/model/decisionView.ts`. With actions on, a person signed in with
  OIDC approves a spec or a held change, or asks for changes to it, in the
  pane itself (#574; *UI actions*, below). Every other action links where it
  is done, the Git host's pull request or the app's page, and says so in
  words. A production deploy looks different (an
  error bar and a note that says who it affects). j/k move, Enter opens the
  decision's page, the selection is the address's `tab=`; on a phone the
  pane is a page of its own that Back leaves.
- **Versions** of the UI, operator, chart and CRD API at the foot of the
  sidebar; a UI and an operator of different versions get a warning.
- **The factory's health** comes from the UI server (`GET /factory/health`,
  sampled every 15 seconds, an hour kept). The last hour's CPU and memory
  are the cluster's: every node's usage added up, against what those nodes
  could allocate together when sampled, so a node that joins or leaves moves
  no earlier point, with the fullest node's share of itself as a second
  line; each node's own usage and trouble, as they are at this moment, show
  beside it. No Prometheus or Grafana.
- **The project's Chat** (*Chat*, below) on About and in Settings, read
  only: its homeserver, each room by name with a `https://matrix.to/#/` link
  to its alias (else its ID), and `Ready` with its message; nothing when the
  namespace has no Chat.

### The explorer

The *Context* tab of a Problem whose files say what they are (#818). A plate for
each layer of the ontology, from *Why* to *What we build*, with a box for each
file and Unit and a line for each link.

- **The engine says it.** What a link means, what breaks when something changes,
  what it rests on and what a change would do come from `internal/ontology`. The UI
  server runs it as a program beside itself (`cmd/thopus-explorer`) for each
  `POST ui/explorer`, on the `status.context` and the Units that the page sends. The program
  opens no file and no connection, so nobody can read anything through it. Without it
  the tab shows the plain graph and says why.
- **It is a scene in space,** drawn with three.js, because this view is how a
  person understands what is being built: see-through plates one under the other,
  a solid of its own shape for each layer's things, and links as cables that leave
  straight up or down between plates and arc within one, with an arrowhead, a ring
  where one goes through a plate, and the colour and the word of what it means. A
  cable is paler where a plate is in front of it. Three.js comes in the explorer's
  own chunk, loaded when the tab is opened. A browser without WebGL gets a plainer
  drawing in SVG.
- **A thing keeps its place.** The scopes are columns through all plates. The flat
  view is the same scene with the camera straight in front, and a pick moves the
  camera, never the things. The name of a layer opens that plate from above.
- **Names are placed like those on a map:** buttons over the scene, the most
  important first, none over another or over another thing. Where there is no room
  for all, at three hundred, the rest come as one goes nearer, picks something or
  opens a layer.
- **The drawing is the largest thing on the tab.** It fills the window under the
  tabs, and the tab opens with it in view. At rest there are a search box and
  three buttons: what is missing, your changes, and flat or stack; with more than
  one `scope`, also which to show; and two small ones to go nearer or further. The
  rest comes with a pick, in a panel over the drawing's side, on a phone a short
  sheet over its foot, and the camera keeps what is picked clear of it.
- **What breaks goes outward** step by step, from the picked thing. Nothing moves
  for longer than that takes and five seconds, and nothing for who asked for
  less motion.
- **How sure something is shows without colour:** a dashed line and a hollow solid
  are assumed, ✓ is checked, ? misses something and ! has a mistake.
- **What was seen working** is before a link's word: ● seen, ○ not seen yet, ! worked before and
  fails now (#819). At rest only up to six that fail now have their word, so a sound app
  stays calm. The panel says where, when and on which commit, with the run. *Missing* starts with what fails
  now and what nobody planned.
- **Not only for a mouse:** a finger picks a box or a line, a drag to the side turns the stack,
  two fingers zoom, and up and down scrolls the page, as the wheel does without Ctrl. The arrow keys go from box to box, and
  everything is also a list.
- **A change is a proposal.** It is tried first: the engine says what it reaches,
  closes and opens, or why it can't be made. Sending it appends to `spec.contextChanges`
  ([Changing it](#changing-it)), with actions on.

### Settings and Account settings

Built step by step (#924, #926; [plans/done/settings-in-the-ui.md](plans/done/settings-in-the-ui.md)).
The two pages and *What is missing* are there (#933), and the built-in account
(#934, #936), with the forms for model keys, Git hosts, environments and chat (#940), agents (#942),
and projects and budgets (#945); the other forms are *planned*. What stands elsewhere
in this section holds until its step lands.
**No user of thopus touches Kubernetes:** from the setup to the last everyday step, what a
person has to do is done in the UI, and a `kubectl` line stands only under
Advanced, with a sentence that says it is at the reader's own risk.

- **Settings** is the factory's page: what is missing for a first real app,
  model keys, projects and their budgets, agents, Git hosts, environments,
  chat and access. **Account settings** is the person's: who they are signed in
  as, the browser's preferences, and the outside agents that act for them. Both
  are areas, reached from every page. A section without a form shows what
  exists, read only, and says who changes it today.
- **What is missing is worked out from the resources,** and stored nowhere
  (`ui/src/model/setup.ts`). Until it is done, *Set up* is where a signed-in
  person lands, and a line on each role's home says how many steps are left.
  Reading which keys are set makes a missing Secret, so the page asks for them
  only for a signed-in person, or with Settings open.
- **An AI instead of a key** (#962): *Set up* takes a model key or
  the person's own AI for a first plan, and says that building needs an inside
  reviewer, so a key or a model server. What it says of that AI is the last
  sign the operator saw; it never says that it runs.
- **The built-in account.** Without OIDC and on `localhost` only, one account,
  the user `thopus:owner`, signs in with a password. Its first sign-in takes a
  setup code that works once, for 24 hours, which the UI's server puts in a Secret
  and only someone with access to the cluster can read; the installer
  prints it. The install makes that Secret, empty, and the server only fills it: in this
  mode it may make no Secret at all, a model key's neither. Every write then needs the sign-in and impersonates that user, the
  one name that the UI's ServiceAccount may impersonate in this mode. The session is a
  signed token in a header, never a cookie, that ends after 12 hours, with a new
  password or with the Secret. The Secret is read for every write, and one that can't be
  read signs nobody in. With OIDC, or behind a host name, the account does not exist.
  `ui/account.mjs` has it (`UI_ACTIONS=account`), and the chart turns it on
  (`ui.auth.account.enabled`). Without it, what *UI actions* below says of a
  port-forward holds.
- **Who makes the Secrets.** The chart renders none. A Job after each install and
  upgrade makes the account's and the model keys' (`ui.credentials`) when they are
  missing, and never touches one that is there. It has a ServiceAccount of its
  own that may create Secrets and not read them, and that goes, with its role, once
  the Job is done. Until it has run, or when it fails, the account is closed.
- **Settings are a grant of their own,** beside actions and model keys: a
  ClusterRole bound to `thopus:owner`, or to `ui.auth.oidc.settingsGroups`,
  empty by default. RBAC, the CRDs and the admission policies decide; the forms enforce
  nothing. The operator binds ClusterRole `<ui>-settings` in each project's namespace
  (`--ui-settings-role`), and only while a dry run shows that the API server enforces
  all six policies of `config/policy/settings_*.yaml`; it asks again every five minutes, and
  empties the binding when one is missing. The Project's condition `SettingsGranted` says so. The
  ClusterRole is the install's, so an uninstall or a rollback ends the grant.
  The operator may `bind` that one ClusterRole (`<ui>-settings-operator`), so it need not hold every
  right it hands out.
- **The grant removes what a person made** (#994): agents, chats, environments, Git hosts, test
  environments, units and problems of a project, and the project's own namespace. A RoleBinding
  reaches only its own namespace, and policy `projects-in-their-own-namespaces` lets the grant delete
  one only when it has the label `made-in=ui`. It also makes, changes and removes AlertSources,
  which everyone who sees the UI reads.
- **Approval rules are a setting, not daily work** (#994). Policy `approval-rules-by-settings`
  lets `crewDefaults.approval` of a Problem, and `approval`, `inheritedApproval` and `specApproval` of a Crew, be set,
  changed or taken away, at create too, only by who may `use` `settings.ui.thopus.io` in the namespace or
  can `get` its Secrets. The same holds for who judges: `reviewer`, `verifier` and `triager` of a Crew and its
  routes, those routes' labels and order, a new Crew, and `agents.reviewer` of a Problem that exists. And for what
  would loosen a rule without touching it: the label and annotation by which a Crew follows its Problem's rules,
  the label by which a Task finds its Crew, a new Task's `allowedProtectedPaths`, and the ownerReferences of a
  Problem, a Unit and a Crew. Who writes the code, how much at once, budgets and pauses stay daily work, and so
  does making an app or starting a Task. No ServiceAccount is excepted; the operator has `use`, to copy a
  Problem's rules to its Crews and to make them and their Tasks.
- **What a change must pass is a setting too** ([plans/done/checks-are-a-setting.md](plans/done/checks-are-a-setting.md)).
  The same policy holds these, for the same people: of a Unit that exists `standardRef`, `checkContexts`,
  `checkCommand`, `gitProviderRef`, `type`, `frameworkRef`, `computeRef`, `deploymentRef` and `place`, and `reshape` in a
  new one too; `gitProviderRef` of a Problem that exists; what the operator records on a Plan Task, and a new Task of
  `kind: Triage`; and of a Standard that exists everything but `template.ref`, its shared template's annotations and
  ownerReferences included. Who may `create` Standards in the namespace may change one as well, as the catalog, the
  seed and the starter do. A Unit's `checks` and `deploy` stay daily work: `checks` does something only where the
  Standard's `checksBeforeRelease` allows it, and a release still waits for the full check; whether a version waits for
  a person is on the DeployTarget.
- **Where a stored token goes is a setting too** ([plans/done/app-tokens-are-a-setting.md](plans/done/app-tokens-are-a-setting.md)).
  Policy `tokens-go-where-settings-say` holds, for the same people and at create too, the fields outside the settings
  that name a Secret beside the place it is used for: `releases` (the part, `github.repository` and its token) and
  `requestSources` (the name, the Secret, and Linear's team or Jira's site, cloud and project) of a Problem,
  `publishReleases.github` of a Crew, `secretRef` of an AlertSource, and the Secret, region, subnet, project and account
  of a TestEnvironment's `aws` and `deviceFarm`. An entry that the object had already stays free, and so does the rest
  of it: whose issues are requests, `mode`, labels, answers, `latest`, `tagPrefix`, `source`, limits. Taking one away
  is free as well. The operator has `use`, to copy a Problem's entry to its Crew. A test walks every field of the API
  that names a Secret, so a new one fails until it says what holds it.
- **A credential is written and never read.** In a project's namespace the
  person may only create a Secret, never read or change one, and a policy refuses a new
  address for a stored credential unless the same write brings a new one. The Secret is
  `Opaque` and immutable, has the one label `factory.thopus.io/made-in=ui`, and is named
  `ui-<random>.<scheme>.<port>.<host>` for the address its token goes to
  (`ui-k3v9x2qa.https.443.github.com`), so the policy can hold a new entry to it as well: no
  policy can read the Secret that a resource names. A chat on the install's own homeserver has
  `.default`, and a cloudFormation target `.https.443.amazonaws.com`. A Chat doesn't change its
  host, as whoever runs a homeserver says who wrote a message, and neither does a GitProvider with `ci` or
  `packages`, whose tokens follow its address. Another `owner`, `repository` or `project` on the same host needs a new
  Secret too, as a stored token may reach further than what it was used for.
- **Who the policies hold** is who can't `get` the namespace's Secrets. ServiceAccounts
  and nodes are held only with the grant, as the seed writes the same kinds; the policies on approval
  rules and on where a stored token goes hold them like anyone, and let the grant through.
- **The forms** (#940) go through `/ui/settings` of the UI's server (`ui/settings.mjs`), only where people
  sign in. It takes a fixed list of paths and fields, and writes as the person. The order is: a dry run
  of the entry, the annotation on the Project, the Secret, the entry. Cut short, nothing uses the new token and
  the old entry works on; the page says which step it was, has forgotten the token, and a second try
  starts over with a new Secret. *Replace the token* names the address the page showed and is refused when it has
  changed since; a new address always takes its token again, since a stored one goes only to the address it was
  given for. A Git host's `ci` and `packages`, the address of one that has them, and an Argo CD environment show
  read only; a chat has no form for another server: it is disconnected, and another connected. A person adds
  or removes only themselves in a chat, with their groups as the sign-in gives them.
- **Removing an entry** (#983, `ui/settings-remove.mjs`) can't be undone, so the page first says what stops, what is
  lost, what stays and what becomes of the token, and the button is a second click. A chat, an environment, a Git host,
  an agent and a tool that sends alerts go this way, and one's own outside agent in *Account settings*.
  - *One in use is refused, with the names of what uses it*: a part that ships to the environment, an app or part on the
    Git host, an app, crew, comparison or task that names the agent. A comparison or task that is over doesn't count.
    The page and the server read the same rule (`ui/settings-uses.mjs`); the server lists afresh, and refuses when it
    can't. This is a help and no guard, as no policy can look at other objects.
  - *Only what the person read about goes*: the request names the `uid` and `generation` the page showed, and the delete
    the `uid` and `resourceVersion` the server just read. The operator writes a status at any time, so a conflict is
    looked at again, uses included, a few times.
  - *Not offered* is what the next upgrade makes again (the install's agents and Git host), and what the page couldn't
    bring back: a Git host with `ci` or `packages`, and an Argo CD environment.
  - A chat that is connected next is a new Chat, so `thopus-chat` starts clean: it asks in the new rooms what still
    waits for a person, and tells no history. No resource is changed by a removal but the one that goes, and its token
    follows the rule for unused ones below.
  - *An app* goes from its own page, with its name typed (#994). The request names its `uid` alone, as prompts and
    rounds move the `generation`. It is a foreground delete of the Problem, so its page says what is left until the
    parts are gone. Its repositories stay.
- **Removing a project** (#994, `ui/settings-remove-project.mjs`) goes in an order, since the operator needs the
  GitProvider and its Secret to clean up outside: Problems, Units, TestEnvironments and external Agents first, and the
  namespace once a fresh list of each is empty. A list that can't be read counts as something left.
  - *The page drives it*, one step a request, as the person. The server keeps nothing but the annotation
    `factory.thopus.io/removing` on the Project, the time it began. So a removal that was cut short goes on when
    somebody who may opens *Projects & budgets* again, and stands still until then.
  - *Before anything goes*, a dry run of the namespace's delete says whether the person may and whether the namespace has
    the label `made-in=ui`. It runs again before the real one, which names the `uid` and `resourceVersion` of its answer.
  - *Only what the person said yes to goes.* The request has the typed name and the `uid`s of the apps the page showed
    when the form opened: one that comes while it is open is refused, and stands in the form opened again (#1052).
    What is made later stays and keeps the project, until the person removes that too or keeps the project.
  - *Not offered* for a Project without `spec.starter`: it came with the install, or was made by hand.
- **A new app's Git host** (#982). *New idea* sends `gitProviderRef` whenever the page can read the project's hosts.
  With one it asks nothing and uses it, whatever its name. With several it asks, and says which is chosen first: the
  one named `gitea`, the CRD's default, while it works, else the first that works. One that doesn't work can still be
  chosen, and the form says what is wrong. The UI's server refuses a name that is none of the project's hosts.
- **Agents** (#942, `ui/settings-agents.mjs`) go the same way, without a token. *Agents* changes a tool, model,
  `upstream` and limits, makes one with the project's shared model key, and takes fields back to the release's
  choice. Only what differs is sent, and a write names the version its form showed, so it never goes over a
  later one. A new tool takes no model along. Image, environment and place show nowhere in the form.
- **Agents acting for you** are the person's own. The server sets `delegateOf` from the sign-in and refuses
  a request that names one; it changes, gives work to and stops only an agent whose `delegateOf` is that person. So
  another person's name, another project's or another agent's gets a refusal, and the policy
  `external-agents-by-a-person` says the same to whoever goes around the page. Work is a crew's job or a route
  for a label, so it takes the right to change that Crew too.
  - *The file* for its machine is made in the browser (`ui/src/model/agentFile.ts`) and is in no request: the Crews that
    name the agent, their Units and one GitProvider, with only the fields that `thopus` reads. It has no
    token and no Secret's name. A Go test gives the same file to `thopus`.
  - *Stop its work* takes the agent out of every Crew of the project, after a dry run of each. No work is offered from
    then on, and the operator takes the account's access away when it sees the change, again until the Git host
    answers. What the agent handed in goes on. A Task it has not handed in waits the agent's grace, then ends, and the
    Crew's agent goes on with it ([an agent its Crew stops naming](#agents-outside-the-cluster), #985). The form names those Tasks first. The token is its
    holder's, and ends on the Git host only.
- **Connecting an AI of one's own** (#962, `POST /ui/settings/<project>/own-ai`, `ui/settings-agents.mjs`) makes an
  outside agent, with `delegateOf` from the sign-in. On the project's oldest Gitea it has a one-time code
  ([Agents outside the cluster](#agents-outside-the-cluster)).
  - The page makes the code. The server checks the agent in a dry run, writes the Secret of the code, named `ui-<random>`,
    and then the agent that names it. Its answer has the Secret's name, and no answer or log line has the code. The page holds it in memory
    until it is left, or until the code is used, over, stopped or replaced.
  - *New code* (`…/own-ai/<name>/again`) writes a new Secret, names it in `codeSecretRef` and takes `stopped` away. It
    is only for the person in `delegateOf`, and a `409` when the connection isn't the one that the page showed.
  - *Stop* (`…/own-ai/<name>/end`) sends `stopped: true` alone. Whoever may change the project's agents may do it.
- **An entry says in words whether it works,** from its conditions (`ui/src/model/settingsState.ts`), and
  *Being checked* while they are older than its last change. Who may not write sees the same, with *Sign in*, or who
  may (`SettingsGranted`), where a button would be.
- **An unused token goes after a day.** The operator can't list Secrets, so the Project
  does: an annotation `ui-secrets.factory.thopus.io/<ui-random>` each, whose value is the Secret's
  name, which the writer sets *before* it makes the Secret. The operator adds one for
  a Secret that a resource names, and the time since nothing does. It deletes only a Secret with the label,
  a day old, that no object of the factory and no pod in the namespace names at that moment, and says so in an
  event `UnusedSecretRemoved`.
- **The form for a project** (#945, `ui/settings-projects.mjs`) makes the namespace, waits until the
  operator has let the person into it, and makes the Project. Cut short in between, the page says that an empty
  place is there, and the same name goes on from it: a namespace in which the person may make a Project
  was made for one. A name is refused in a sentence when it is the cluster's own, a project's of
  the person or of somebody else, or anything else's on the cluster. The wait for the setup is `Started` in words, so a reload
  shows the same; *Try again* is there after a failure, and not for a name that the Git host refuses.
- **A project's house rules** (#994, `ui/settings-projects.mjs`) are four fields of its Project: `preferences`,
  `license`, `layout` and `templateDrafts`. The page sends the ones that were changed, each as the person saw it and
  as it is to be, and the server passes those four and no other. It reads the Project first and refuses as a `409`
  one that is another by now or is being removed, and a rule that somebody else changed since; the merge patch
  carries the `resourceVersion` it read. A sentence of several lines, which only a person at the YAML writes, is
  shown apart and kept. A licence and a layout count for repositories made from then on. An app that has a list of its own
  is named beside the project's, as its own replaces it.
- **Linear and Jira on an app** (#994, `ui/settings-requests.mjs`) are entries of its Problem's
  `spec.requestSources`. A person connects one, replaces its key, changes its `mode` or takes it away. Each takes two
  rights, which the server asks the API server about as that person: to change the project's settings, and to `patch`
  Problems. The page says which is missing. A key is a Secret made as above, named for the tracker's one
  address (`https.443.api.linear.app`, `https.443.api.atlassian.com`), which is where the operator sends it; the entry
  passes a dry run before the Secret is made, and is written after it. A new entry has `mode: Ask`. Every
  write names the Problem's UID, the entry and the team or project it reads, as the page showed them, and one that is
  another by now is a `409`. The JSON patch carries a `test` of the UID and the `generation` it read, and
  the server reads again when another field moved that. It never writes `accepted`, `declined` or `close`.
- **Releases on GitHub** (#1046, `ui/settings-releases.mjs`) are entries of a planned app's `spec.releases`. A person
  publishes a part's, replaces its token or stops it, with the two rights and the tests of Linear and Jira above. The
  token is a Secret made as above, for `https.443.github.com`; the page and the server know its repository, and a token
  typed for another one by now is a `409`. An entry somebody wrote by hand is shown as it is and keeps its Secret, a
  GitHub App's too, until a person replaces the token.
  - *To stop is two writes.* The operator leaves a Crew's `publishReleases` when the Problem's entry goes, so the server
    first removes it from the Crew, if the Problem made that Crew and it goes to the same repository or names the same
    Secret. In between, the Crew differs from its Problem and publishes nothing. Then the entry goes, and the server looks
    at the Crew once more. A Crew that a person made or sent elsewhere is left as it is.
  - *Whose issues are requests* is no token: the page changes it with the `PATCH` of `spec.releases` below, for who may
    act on the apps.
- **A stored token goes to the address in its name** (#1046). The operator checks it too, where a policy doesn't: a
  Secret named `ui-<random>` is sent to GitHub, Linear or Jira, for releases and for requests, only when its name has
  that one's address. Else nothing is sent, and the condition (`Published`, `Requests`) is `False`, `SecretUnreadable`.
  A Secret with any other name is a person's own, and is used as before.
- ***Alerts*** (#994, `ui/settings-alerts.mjs`) are AlertSources of a project. A person connects Alertmanager, Sentry or
  anything that posts JSON, gives one a new word, or disconnects it.
  - *Only with an address.* The chart gives the server `UI_ALERTS_URL`, the address that senders use. Without it the
    section says so, and the server refuses both writes.
  - *The word.* The browser makes it for Alertmanager and for a tool that posts JSON (32 random bytes, sent as
    `Authorization: Bearer`), and shows it once, after the server stored it. Sentry's client secret is pasted. The
    server takes no word that is short or has other characters than base64url's, and answers, logs and reads back none.
    Its Secret is named for no address, so nothing that sends a credential somewhere can name it.
  - *The writes.* To connect: a dry run of the AlertSource, the Secret, then the AlertSource. A new word is a new Secret
    and a JSON patch of `spec.secretRef` with a `test` of the UID and the `generation` the page showed, so a `409` when
    somebody changed it since. `unitLabel`, `namespaceLabel`, `routes`, `commentInterval` and `dailyLimit` are never
    written: the page says which of them somebody set by hand.
- ***Set a daily budget*** is a row of *Set up*: done with a budget on the Project, or *No limit*, which only the
  browser remembers. Once an app is under way without one, the row no longer counts as missing.
- **A project made in the UI** is a namespace and a Project with
  `spec.starter: Default` (#944). The operator makes a Job for it from a suspended CronJob that
  the chart renders (`--starter-cronjob`), and says in the condition `Started` how far it is.
  - *Whose rights.* The CronJob holds the Git host's credentials and everything the Job runs. The
    operator copies it, adds the project's name and UID as two annotations of the pod, which reach the
    container as environment variables, and reads no Secret. It may read that one CronJob, and make
    Jobs and read one by name in that namespace. The Job's ServiceAccount has no right in a project: the
    operator binds it to one ClusterRole there while the Job runs, which is the only one it may `bind`.
  - *Which projects.* Only one in a namespace labeled `factory.thopus.io/made-in=ui`: whoever may
    change a Project in another namespace has no such right on its Git organization. An
    organization that is there already is refused, unless the starter made it for this namespace: people
    who sign in to Gitea may make organizations, and what is in one, its description and members too, is its
    owner's word. The Secret `gitea-organization` in the namespace holds Gitea's ID of the one it made, and
    before that a random mark that went into its description. So a deleted namespace made again is refused as well.
  - *One Job per run.* A run is a Project's UID, the CronJob's generation and the last
    `factory.thopus.io/retry`. The Job is named after it and on record in `status.starter` before it
    is made, and the next waits until the last is over. An upgrade changes the CronJob, so
    each such project gets the release's catalog, as those of `gitea.projects` do.
  - *A failure* leaves one word as the pod's termination message. The operator has a sentence for
    each and shows nothing else of the Job. *Try again* sets the annotation.
  - *Who has it.* The chart renders all of this only where somebody has the settings grant. Without the
    chart's Gitea the Job is the catalog's, and `Started` asks for a Git host.
- **The seed uses only the organizations it made**, for the templates and for each of `gitea.projects`.
  - *How it knows them.* By Gitea's ID, which it notes in a variable of the admin's own account in Gitea,
    `THOPUS_ORG_<NAME>`, with a random mark before the organization is there. Owners, members and description don't
    count, since an owner writes them. The note is in Gitea because the ID is: a backup holds both.
  - *Those of a release that noted nothing* are taken by what no owner can write. Either every lower ID in Gitea is an
    organization's or an administrator's, so nobody else had an account yet; or the admin's token for the project is no older than
    the organization, and the admin is one of its owners.
  - *Any other* stops its project alone: no token, Project, label, team or catalog. The seed does the rest,
    then fails with what to do. Whoever runs the install adopts one by writing the variable, which takes the admin's sign-in.
- **What a person chose survives an upgrade** (#941). The UI writes as field
  manager `thopus-ui`. `hack/seed/catalog.sh`, which applies the chart's
  Agents, catalog and GitProviders after every install and upgrade, leaves out
  each field of `spec` that this manager holds; the rest follows the release. An
  edit with `kubectl` is no such choice, and the release takes it back.
  - *Fields that only mean something together stay together.* Once `thopus-ui`
    holds one, all stay as they are, whoever set the others, and a missing one
    stays missing. A GitProvider's `provider`, `url`, `owner`,
    `credentialsSecretRef`, `ci` and `packages`: the release's token never goes to
    an address that a person set. A TestEnvironment's `local` and `ci`, once it
    has `aws` or `deviceFarm`. A catalog entry's `template`. An Agent's `harness`,
    `model`, `upstream` and `approach`, so going back to the release's harness or
    model takes back every one of the four that `thopus-ui` holds, in one patch.
  - *What the release would set* is in each of the chart's Agents, the whole
    `spec` as JSON in the annotation `factory.thopus.io/release-spec`.
  - *Back to the release's choice* of a field is one merge patch as field manager
    `thopus-release`. It sets the field to the annotation's value, or to
    `null` when the release sets none. It takes the field out of the entries of
    `thopus-ui` in `metadata.managedFields`, and an entry that is left without a
    field goes: a patch to a value that is there already changes no owner by itself.
    It names the `metadata.resourceVersion` it was worked out from. The next
    seed then sets the field again. The UI sends only the fields its form has,
    never an image or env from the annotation: who may set those is a policy's
    to say, and the annotation is open to whoever may change the Agent.
  - *A field that was cleared* has no owner, so the next seed sets it again. A
    form offers the release's choice there, not an empty field.

### UI actions

With the built-in account (the default on `localhost`) a signed-in person has every
action below. With it off and actions off the UI server writes three things: create a
Problem, append a prompt, pause or resume one, with or without its running
Tasks (`spec.paused`, `spec.pauseRuns`; see *Pausing runs*). With
`ui.actions.enabled`, each row below is one allowlisted request in
`ui/server.mjs`, refused there for any other path, method, content type or
field, and by RBAC for anything else:

| Kind | Request | Fields |
| --- | --- | --- |
| Problem | `POST` | a new Problem, from an idea or, with `spec.adopt`, from a repository that is there. A `spec.agents.planner` that it names must be an Agent of the project that can plan: one inside, or an outside one with the role `planner` that isn't stopped or refused; else `422`, and nothing is made (#962) |
| Problem | `PATCH`, JSON patch | append to `spec.prompts`; `spec.paused`, `spec.pauseRuns`, `spec.autopilot`, `spec.parallel`, `spec.dailyBudgetUSD` (or its `remove`), `spec.releases` (after a `test` of the `resourceVersion`). A part, repository or token Secret in `spec.releases` that the Problem didn't have takes a person signed in who may change the project's settings, by the same two questions as the rules below |
| Problem | `PATCH`, JSON patch | one change appended to `spec.contextChanges`: its `id`, `read` and `text`. The server adds `by`, the signed-in user, refuses one from the browser, and takes away the answered changes in the same write ([Changing it](#changing-it)) |
| Problem | `PATCH`, JSON patch | one `spec.requestSources` entry's `accepted` and `declined` (Accept and Decline on a tracker's request), after a `test` of the whole entry at `N` as the page read it; the server also compares that test with the stored Problem and refuses a stale page, or another entry at `N`, as a `409`, and sends the API server a `test` of the entry's `name` and of each list it has instead, never a free-text field. No other field of an entry, no entry added, removed or moved: those are the forms of [Settings](#settings-and-account-settings) (#994) |
| Problem | `PATCH`, merge patch | **Only as a person signed in**, with OIDC or the built-in account: `spec.templateAnswer`, whole, its `digest` and its `answer`, Yes or No, and nothing else. The server reads the Problem first and refuses as a `409` a digest that isn't `status.draft`'s, or a draft that takes no answer now (it takes one while `Waiting` or `Declined`). It needs the `patch` on `problems` that the actions already have (#935) |
| Problem | `PATCH`, JSON patch | **Only as a person signed in**, with OIDC or the built-in account: the whole `spec.crewDefaults.approval`, after a `test` of the list as the page read it. The server asks the API server as that person whether they may `use` `settings` of `ui.thopus.io` and `patch` the Problem, and refuses who may not in words; the policy `approval-rules-by-settings` decides again. It refuses a list that isn't the stored one any more as a `409`, writes after a `test` of the `generation` it just read, and looks again when another field moved that. An empty list takes the field away (#994) |
| Problem | `PATCH`, JSON patch | **Only as a person signed in** who may change the project's settings, by the same two questions as the rules above: `spec.agents.planner`, only a name, after a `test` of the one the page read (`planner`, the CRD's default, where none is named). The Agent must be able to plan, as for a new Problem. A stale page is refused as a `409`. No other Agent of the Problem is set (#962) |
| Problem | `PATCH`, merge patch | `spec.crewDefaults.taskBudgetUSD`, a whole number, or null to take it away, and nothing else (#994) |
| Crew | `PATCH`, JSON patch | **Only as a person signed in**, as the Problem's rules above and by the same two questions, about the Crew: the whole `spec.approval`, after a `test` of the list as the page read it. An empty list takes the field away, and the Crew follows its Problem's again (#994) |
| Crew | `PATCH`, JSON patch | **Only as a person signed in**, by the same two questions: `spec.inheritedApproval`, a `test` of the whole list as the page read it, then an `add` of what is left of it. It only takes entries away: another one, a changed one or another order is refused. An empty list takes the field away |
| Crew | `PATCH`, JSON patch | **Only as a person signed in** who may change the project's settings, as which agents work is one: `spec.triager`, `spec.specWriter`, `spec.specApproval`, `spec.verifier` and `spec.routes`, whole, one or more in one write: first a `test` of each as the page read it, null for none, then an `add` or a `remove` of each. An Agent goes by its name alone, a route has a label and at least one Agent. A stale page is refused as a `409`, as above. With `?dryRun=All` the API server only judges it, for a choice made for all of an app's Crews (#994) |
| Crew | `PATCH`, merge patch | `spec.taskBudgetUSD`, a whole number, or null to take it away, and nothing else (#994) |
| Crew | `PATCH`, JSON patch | `spec.paused`, `spec.pauseRuns`, `spec.parallel`, `spec.tagReleases`, `spec.prepareReleases`, `spec.publishReleases` (after a `test` of the `resourceVersion`). Another repository or token Secret takes a person signed in who may change the project's settings, by the same two questions; the page shows the two read only to who may not |
| Crew | `PATCH`, merge patch | annotation `factory.thopus.io/rerun-release` |
| Crew | `PATCH`, merge patch | annotation `factory.thopus.io/run-schedule` |
| Crew | `PATCH`, JSON patch | one schedule appended to `spec.schedules`: a person's own, or a Standard's proposal taken |
| Crew | `PATCH`, JSON patch | one entry of `spec.schedules` changed or removed: a `test` of the whole entry at `N` as the page read it, then a `replace` of it, only `name`, `cron`, `timeZone` and `goal` and by the same `name`, or its `remove`. Another entry at `N` is refused as a `409`, as is a list that moves between the server's read and its write (`ui/schedules.mjs`, #994) |
| Problem, Crew | `PATCH`, JSON patch | the whole `spec.releaseCadence`, after a `test` of it as the page read it, null for none; a stale page is refused as a `409`. On a Crew that a Problem made, the Problem writes its own back, so the page only shows it there (#994) |
| Unit | `PATCH`, merge patch | annotations `factory.thopus.io/retry`, `factory.thopus.io/standard-take`, `factory.thopus.io/standard-keep` |
| Unit | `PATCH`, JSON patch | `spec.checks`; or one `spec.deploy` entry's `approved`, after a `test` of its `target` and a `test` of the approval the page showed: its old `approved`, or, when it had none, the whole entry as read (JSON Patch can't test a missing member), so a stale page fails, and says it is out of date, rather than overwrite a newer approval, a first one too |
| Unit | `PATCH`, JSON patch | the whole `spec.deploy`, after a `test` of `metadata.generation` as the page read it: at most five entries, each only a `target` and an `after`. The server reads the Unit, refuses a generation that moved as a `409`, and puts back each entry's stored `version` and `approved`, so this write approves and pins nothing; one that carries either is refused. With `?dryRun=All` the API server only judges it; so it does who helps a Crew, and every other write refuses a dry run (#994) |
| Unit | `PATCH`, JSON patch | going back to a version at one `spec.deploy` entry, and following new versions again: after a `test` of the whole entry as the page read it, its `version` and its `approved`, both the same version, or the `remove` of its `version`. An approval of another version is refused, and the `remove` approves nothing, so the newest waits for a yes again where one is needed (#994) |
| Unit | `PATCH`, JSON patch | what it promises, one or more of the five fields of `spec.operations` (`backups.retentionDays`, `backups.copyToRegion`, `recovery.rpo`, `recovery.rto`, `alerts.email`) in one write: first a `test` of each as the page read it, null for none, then an `add` or a `remove` of each. The server reads the Unit, refuses a stale page, and a Unit that is being removed, as a `409`, and leaves the other fields as they are. What a value may be is the CRD's to say (#994) |
| Unit | `PATCH`, JSON patch | **Only as a person signed in** who may change the project's settings: `spec.checkContexts`, one to eight checks, after a `test` of the list as the page read it, null for none. The server reads the Unit and its Problem and takes only checks that the Problem's `status.adoption.checkContexts` proposes now. A stale page, a check that is no longer proposed, and a Unit or a Problem that is being removed are refused as a `409` (`ui/adopt.mjs`, #994) |
| Task | `POST` | `kind: Implement`, `unitRef`, `agentRef`, `reviewerRef`, `goal` |
| Task | `PATCH`, merge patch | **Only as a person signed in**, with OIDC or the built-in account, from the *Decisions* pane, or for a plan from its app's page (#962): annotation `factory.thopus.io/approve-spec` (the full commit the Task waits at) or `factory.thopus.io/spec-changes` (that commit, a space and at most 4000 characters of changes), one of them alone; the server adds its `-by`, the user the write impersonates, after reading the Task and refusing as a `409` one that no longer waits (`AwaitingApproval`) at that commit. A `-by` from the browser, any other annotation or field, and the same write over port-forward are refused (#574) |
| Benchmark | `POST` | `unitRef`, `base` (a full commit: main's head as the Unit's page read it, never a branch), `goals` (each a `goal` or an `issue`), `variants` (each a `name`, an `implementerRef` and an optional `reviewerRef` and `verifierRef`, each only a name), `repetitions`, `parallel`, and `budgetUSD`, which it must carry. No `scorerRefs`, and no field of an Agent: the Unit page's form picks existing Agents, and links to *Settings*, *Agents*, which makes and changes them |
| Standard | `PATCH`, JSON patch | `spec.template.ref` |

**No step is a dead end** (#935). Whatever the UI shows a person to do has, outside Advanced mode, a button,
a link or *Sign in*: the action itself for whoever may write, *Sign in* in its place where people sign in and
nobody is, and else a link to *Settings*, *Access*, which says who may. What is done outside the UI links to the
place or to its guide. A `kubectl` line stands in Advanced mode alone, under one sentence: *For people who know
Kubernetes, at your own risk.* `ui/src/components/noDeadEnds.test.ts` goes through every decision and next step.

Over `kubectl port-forward` the writes are `thopus:owner`'s, or without the
built-in account the UI ServiceAccount's. Behind an
Ingress a person signs in with OIDC (code flow with PKCE) and every write
impersonates them, with prefixed names and groups, so the cluster's RBAC
decides; the chart refuses actions behind an Ingress (`ui.allowedHosts` or
its own `ui.ingress`) without OIDC. The browser
never sees a token. A spec or a held change is approved by a person (*Spec*),
so only a sign-in, which names one, approves it or asks for changes from the UI:
the write is the chat annotation and its `-by`, made as that person, which the
admission policy holds to them and refuses from any `system:` identity, the
UI's ServiceAccount included; the operator counts it as a word from chat
(`approvedInChat`). Where nobody can sign in the *Decisions* pane links to the pull
request on the Git host. The signed-in person needs `patch` on `tasks`, which the chart's `<ui>-actions` ClusterRole grants.

**Model keys, write-only** (`ui/credentials.mjs`; [plans/hosted-dedicated.md](plans/hosted-dedicated.md), decision 8).
With OIDC or the built-in account, the Secrets `ui.credentials` names in the release namespace
(by default `claude-credentials`) take a model key from *Settings*, section
*Model keys*: `POST /ui/credentials/<name>` with one key and its
value, sent as a JSON merge patch of that key alone, impersonating the person,
so the Secret's other keys stay. *Model servers* sets and takes away its own keys, `server.<name>.…`, in the same way. The chart's ClusterRole `<ui>-credentials`
grants `patch` on those names only, and `get` and `patch` on the list of model servers (*Model servers*), bound in the release namespace to
`ui.auth.oidc.credentialGroups` or to `thopus:owner`; never `get` on a Secret. With OIDC the UI's ServiceAccount makes a
missing Secret empty (RBAC can't narrow `create` by name, so the Secret exists
before a person writes it) and reads only its metadata: which keys are set and
when come from `managedFields`, who from the annotation
`credentials.factory.thopus.io/<key>` the write adds. No answer of the server
carries a Secret's data, and an API message that echoes the patch is replaced.
The model proxy answers 503 while the Secret holds no key, and reads the key
on its next request once the kubelet updates its volume.

Out of reach of an action: deletes (an entry of *Settings*, an app and a project go with the settings grant, #983 and #994, above), Secrets but the model keys above, the Git host and editing
the model ([plans/done/ui-actions.md](plans/done/ui-actions.md)). Agents are no action
either: they are changed with the settings grant (#942, above), as approval rules are, which replaces
decision 10 of [plans/done/harness-choice.md](plans/done/harness-choice.md).

## Chat: the factory in chat

People follow and steer a project from a chat app as well as the UI
([plans/done/chat-matrix.md](plans/done/chat-matrix.md)). A `Chat`, one per
project namespace, names its `host`, `matrix` (the default, and what a Chat
written before the field means) or `slack`, which never changes: the rooms
are on the host they were made on. A Matrix Chat names a homeserver (unset:
the operator's `--chat-homeserver`, the chart's own), a Secret with its bot's
access token under `accessToken`, the Space's and rooms' names, the updates
digest and its `people`: each Matrix user ID with the Kubernetes user and
groups it acts as (`system:` ones refused). A Slack Chat
([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), decisions 1 to 3)
names its Secret and digest too, and holds its people in a block of its own,
`slack.people`, each a Slack member ID (`U…` or `W…`) with a user and groups
held to the same rules; CEL keeps the two hosts apart: `slack` only with
`host: slack`, and with it no `homeserver`, no `space`, no `people`, each room
named its purpose (a channel's one name is `<aliasPrefix>-<purpose>`), and an
`aliasPrefix` Slack takes in a channel name (no `.` or `=`, at most 70
characters). What a host means to a Chat (whether it has Spaces, the keys of
its Secret, the markup of a post, the list its people are in) is one row per
host in `internal/model` (`model.ChatSystem`), which the operator and
`thopus-chat` ask. A Chat on a host the operator runs no adapter for (one
newer than the operator) is left alone before its Secret is read or a host
called, `Ready=False` with reason `HostNotSupported` naming the host, and
`thopus-chat` does nothing for it.

- **The operator makes the rooms and only reports.** On Matrix it makes one
  Space, named after the Project, with six rooms (`updates`, `general`,
  `triage`, `specs`, `reviews`, `alerts`), private, invite only and
  unencrypted, invites the `people`, and writes the IDs and `Ready` into
  status. It finds them again by the IDs in status, then by alias
  (`#<aliasPrefix>-<purpose>:<server>`, `thopus-<namespace>` unless set,
  immutable), so a restart makes nothing twice; an alias another account
  holds is never taken over (`AliasTaken`). A second Chat in the namespace
  is `Duplicate` and does nothing.
- **On Slack a room is a private channel, and there is no Space:** the
  workspace is one, and `status.space` stays unset. The six channels are
  named `<aliasPrefix>-<purpose>` and found again by ID, then by that name
  among the channels the bot is in; a name another channel holds is
  `AliasTaken`. The people of `slack.people` are invited by member ID. Slack's
  address is the operator's `--chat-slack-api-url` (by default
  `https://slack.com/api`; GovSlack names its own), which it writes into
  `status.homeserver`, the chat host's address, where `thopus-chat` reaches it.
  The Secret, which the user creates, holds the bot token under `botToken` and
  the app-level token under `appToken`; the operator checks both are there
  (`SecretIncomplete` names the missing key) and uses `botToken` alone, and a
  scope Slack says the bot token lacks is `ScopeMissing`, naming the scope.
  ([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), decisions 4, 5,
  9 and 11.)
- **Nobody who left a room is pulled back.** A room is invited to only when
  it is new (made, or made again with an ID that is not the one status
  holds, which status takes once everyone is asked to it) or nobody was
  ever invited to it, a person added to `people` is invited to every room,
  and a person the host refused is asked again to the rooms it refused
  alone; on Slack an invite is a join, so nobody else is invited again. A
  channel found without its topic gets its topic back.
- **One person the host refuses never holds up the rest.** A person the
  host answers it will not invite is that person's alone: no such account,
  a deactivated member, a guest Slack keeps out of a channel, a member of
  another workspace or org, an invitee a Matrix room has banned, who blocks
  invites, or whose homeserver can't take the room's version or can't be
  reached from the bot's. Synapse invites anyone it is asked to, so the
  adapter asks for the profile of a user of the bot's own homeserver first,
  and a user without an account there is refused; an unknown user of another
  homeserver and a deactivated Matrix account are invited, since nothing
  tells the bot for sure (#254). Everyone
  else is invited and recorded, `Ready` stays True, and the condition
  `Invited=False`, reason `InviteRefused`, names each refused person with
  the host's error code. An answer that says the bot itself lacks a power
  or a scope, for everyone, is not a person's refusal and keeps the Chat
  not Ready; a host that can't be reached is still `Unreachable`. A refused
  person is kept in `status.refused` with the rooms they were refused, and
  asked again to those rooms alone (and to a room made new), never to one
  that took them, so a refusal in some rooms never pulls them back into a
  room they left, a room made again included. They are asked on the
  ten-minute check, not the minute's poll: a refusal often stands for good.
  A pass that ends not Ready before the invites turns `Invited` to Unknown,
  reason `NotChecked`, so an old verdict is not read as current (#251).
- **Chat enforces nothing.** A command becomes one request from a closed
  allowlist in `internal/model` (`CheckChatRequest`), the UI's own entries
  for what the UI can do (a Problem, its prompts, pause and resume, a
  Unit's retry and a deploy's approval) and three annotations a person
  writes only from chat: `factory.thopus.io/approve-spec` (the head commit),
  `factory.thopus.io/spec-changes` and `factory.thopus.io/answer` on a Task,
  each with its companion `<annotation>-by` naming the writer's Kubernetes
  user. `thopus-chat` sends it as the person, by impersonation, and posts the
  API server's refusal, or what was done, back in the thread. The operator
  acts on the three as *Spec* and *Triage* say. A change its Crew's approval
  rules hold for a person takes the first two as a spec does (*Approval
  rules*): its thread is in `reviews`, where `approve` and `changes: <text>`
  are said, beside a deploy's `approve <version>`; the thread's item says
  which of the two an `approve` is for (#92).
- **`thopus-chat` posts and listens.** A separate binary
  (`cmd/thopus-chat`, `internal/chatbot`) with its own ServiceAccount
  (`config/chat`), for each Ready Chat: a thread per item that needs a
  decision (a spec waiting for a person, a change its Crew's approval rules
  hold for one, a parked issue's question, a deploy waiting for approval, a
  failed scaffold), its root edited as the item moves
  and marked ✅ once done; plain posts for the rest; merges, releases,
  deploys and Problem rounds batched into one `updates` message per
  `digestMinutes`. Its first pass tells no history: only live threads. What
  it posted (item key to event ID) and where it read the rooms up to (the
  `/sync` token) are in its ConfigMap `thopus-chat` in the namespace, so a
  restart says nothing twice and runs no command twice; a homeserver or room
  error is retried with backoff and keeps the other rooms going. Only a
  Chat's `people` (on Slack its `slack.people`) are obeyed, each command sent
  as the Kubernetes user its sender's entry names; anyone else gets a
  one-line refusal. On Slack, a post goes out in mrkdwn and `thopus-chat`
  alone reads the channels, over a Socket Mode connection it opens with the
  app-level token on its first read; the operator opens none, and of two
  replicas only the leader holds one, since Slack sends each event to one
  open connection. A host it built for a token no Chat uses any more (the
  token changed, the Chat is gone) it closes. After a restart it reads again,
  through the Web API, what each channel said after the position in its
  ConfigMap, and the replies of the threads among a channel's last 200
  messages; a reply to an older thread said while no connection was open is
  not read, and the person says it again (decision 8).
  Each post about a Task or a Unit links to its page in the UI under
  `thopus-chat`'s `--ui-url` (the chart's `chat.uiURL`, by default the UI's
  own address), next to the Git host's links; without it, it links to the
  Git host alone.
- **Nobody acts in someone else's name.** `thopus-chat` may impersonate users
  and groups, so two admission policies (`config/policy`) bound it: an entry
  of a Chat's `people`, or of its `slack.people`, names only its writer's own
  user and groups (`request.userInfo`), unless that exact entry was there
  before, so each person adds themselves; and the three chat annotations and their `-by`
  are written only by a person, never a `system:` identity (the operator's
  ServiceAccount, `thopus-chat`'s acting as itself, an agent's), and each
  `-by` names the writer. The operator counts a word only with its `-by`.
- **A Chat's people belong to its server.** The same ID on another server may
  be another person, so the first of those policies refuses a change of
  `homeserver`, set or unset included, while an entry from before is listed,
  the writer's own too: the change takes everybody off, and each person adds
  themselves again after. It is refused, not done for the writer, since an
  admission policy only judges, and so nobody goes unnoticed. `thopus-chat`
  holds the same for itself, on every host: its ConfigMap keeps the server
  each entry was first seen on, and an entry of another server gets a
  one-line refusal until it is taken out and added again. That covers what no
  policy sees, a Chat without a `homeserver` whose operator is given another
  `--chat-homeserver`. On another server it also starts over with the rooms,
  as for a new Chat: it runs nothing said there before and tells no history.
  The operator keeps the same in `status.people` and invites nobody of another
  server: the Chat stays Ready, and `Invited=False`, reason `AddedElsewhere`, names
  them. A server is an address and, on Slack, the workspace of the bot's
  token, `status.workspace`, since all workspaces are at the one address.
- **A Chat's Secret can say which server its token is for,** by address under
  `homeserver`. While that is another than the Chat is on, neither the operator nor
  `thopus-chat` sends the token anywhere, and the Chat is not Ready,
  `SecretForAnotherServer`. So the token and its address change together,
  before or after the address of the Chat. The one that *Settings* makes says
  it when a person gave an address, and says nothing for the install's own
  homeserver, whose address the UI doesn't know. A Secret without it is used as
  it is, since nothing tells which server a token is of.
- **`thopus-chat` waits until the operator has read a changed Chat.** It
  connects only while `Ready` is of the Chat's current generation, so the
  address in `status.homeserver` and the Secret that `spec` names belong
  together; until then it posts and reads nothing, and it misses nothing.
- **Matrix and Slack are behind the ChatHost port;** the Matrix adapter
  speaks the client-server API over `net/http`, with no SDK, and tests run on
  a fake homeserver (`internal/adapters/matrix/matrixtest`) and, with
  `make test-synapse`, on a real Synapse (#254); the Slack adapter
  speaks the Web API over `net/http` and Socket Mode over
  `golang.org/x/net/websocket`, on a fake workspace
  (`internal/adapters/slack/slacktest`). No end-to-end encryption on Matrix
  until it is built.
- **The chart** installs `thopus-chat` with `chat.enabled` (off by default)
  and gives the operator `--chat-homeserver`: `chat.homeserverURL` (your own
  homeserver, or matrix.org), else, with `chat.homeserver.enabled`, an
  in-cluster [Tuwunel](https://github.com/matrix-construct/tuwunel), pinned
  by digest, with federation and registration off. Its accounts are made
  through its shared-secret registration by a Job after every install and
  upgrade: the bot, whose token it puts in Secret `matrix-bot` in each of
  `gitea.projects`, and the people listed, each with a first password in a
  Secret for the admin to hand over. The secret and the passwords are made in
  the cluster, never rendered.

## Factory components: ports and adapters

The factory is built from parts an install can swap: another Git host, its own
Argo CD, later another CI or agent runtime. A port is cut by what the
controllers call, not by one product's API;
[architecture.md](architecture.md#ports) keeps one row per port.

| Port | What the operator asks of it | Today |
| --- | --- | --- |
| GitHost | repositories, files, branches, tags, branch rules, pull requests, merges, commit statuses | Gitea; GitLab (#299); GitHub (#81), branch rules as rulesets |
| Issues | issues, comments, labels, milestones, dependencies; request intake is a port of its own (`IssueTracker`: the open issues a Problem reads as requests, its answer on each, the close), with any tracker behind it | Gitea; GitLab; GitHub; GitHub, Linear and Jira Cloud for request intake |
| CI | runs of a commit or tag, reruns, job logs, runners; the jobs that wait for a label's runner, and a runner registered for one job | Gitea Actions; GitLab CI, on GitLab's runners; GitHub Actions, on GitHub's hosted runners |
| AgentAccess | a credential for one repository, and revoking it | Gitea bot users; GitLab project access tokens; a GitHub App's installation tokens, an hour each |
| Registry | Go modules and the proxy; a release's npm and PyPI packages; its image, pushed and copied by digest | Gitea packages; GitLab's container and npm registries, Go modules from the project; GHCR and GitHub's npm registry, Go modules from the repository |
| AgentRuntime | start a run, read its state and result, stop it | Agent Sandbox |
| Deployer | ship a release to a target, read its state back | GitHub and GitLab releases; Argo CD; AWS CloudFormation |
| ChatHost | a Space and its rooms (a host's rooms alone where it has no Spaces), invites, messages, thread replies, edits, reactions, sync, close | Matrix; Slack |
| TestEnvironments | lease a place to run commands with tools the sandbox lacks, read it back, return it, list the leases held; a remote one may lease a machine that runs one CI job; run a test package where the environment runs those (`TestRuns`) | a pod per lease on the cluster (`local`); an EC2 machine per lease in the user's AWS account, a Mac's on a kept host (`aws`); AWS Device Farm's phones (`deviceFarm`) |

- **A port is a narrow Go interface** with one fake and one contract suite,
  plain Go with no Kubernetes in `internal/ports`; each adapter is its own
  package under `internal/adapters`, and only `cmd/main.go` imports adapters
  (`make lint` enforces it). There today are the Git host's five ports,
  with Gitea in `internal/adapters/gitea`, GitLab in
  `internal/adapters/gitlab` (#299, which `GitProvider.spec.provider:
  gitlab` picks) and GitHub in `internal/adapters/github` (#81, which
  `provider: github` picks); the Deployer, with GitHub and GitLab in those
  same packages, Argo CD in `internal/adapters/argocd` and CloudFormation in
  `internal/adapters/cloudformation`; ChatHost, with
  Matrix in `internal/adapters/matrix` and Slack in
  `internal/adapters/slack`; request intake (`IssueTracker`),
  with GitHub in `internal/adapters/github`, Linear in
  `internal/adapters/linear` and Jira Cloud in `internal/adapters/jira`; and
  TestEnvironments, with `local` in `internal/adapters/localenv`, and `aws`
  and `deviceFarm` in `internal/adapters/awsenv`. Each has its fake in
  `internal/ports/fake`, which passes its suite: ChatHost's in two shapes,
  with Spaces and without, and request intake's in a shape with teams and
  one without.
- **What a host lacks** its adapter emulates, or the port makes an optional
  capability (a second small interface, a condition reason when missing):
  Go modules, npm and PyPI, a project's own runners, webhooks.
  The GitProvider says what its host lacks: `AgentAccess` is False with
  the adapter's reason when agents get no credential there (GitHub with a
  token and no App: `NeedsGitHubApp`), and no Task of its Units
  starts; `Capabilities` names the optional ones it lacks, own runners and
  PyPI by name (#81). `CredentialsValid` says whether the host takes the
  Secret's credential (#981): False with `SecretMissing`, `SecretIncomplete`,
  `CredentialRefused` (the host answered 401) or `GitHubAppRefused`. A host
  that is down, slow, limits the rate or answers 403 changes no verdict, and
  nothing waits for the condition. The operator asks every ten minutes, and
  within a minute of a change of the Secret, which it reads and never watches.
- **What a CI system writes is a business rule:** one row per CI system in
  `model.CI` (workflow paths, required checks, protected paths); a
  Unit's is its host's own (`model.HostCI`).
- **Polling is the contract.** Webhooks (#1084) only shorten waits: the
  operator registers a hook and reconciles what a signed delivery concerns
  at once. While the GitProvider's `Events` is True (`Receiving`), the
  polls that wait for the host (the Crew's issues, a Task's checks and
  Standard change, a Unit's checks) stretch to 10 minutes; error
  retries and waits on the cluster keep their intervals. The chart
  sets up the receiver and the hook's address, on by default
  (`gitEvents.enabled`; [plans/done/git-events.md](plans/done/git-events.md)).
  Off, the operator only polls.
- **Helm decides what is installed, custom resources what is used:**
  `GitProvider.spec.provider` names the host (`gitea`, `gitlab` or `github`), CI and registry
  default to the host's own (`spec.packages` names another npm registry or
  PyPI index, and the npm scope), a DeployTarget names each deploy's tool.
- **A user's credential never reaches code the agents wrote:** only the
  operator reads the GitProvider's, a Problem's (its releases entries' and its
  request sources' Linear and Jira credentials) and a DeployTarget's
  Secrets, and a registry Secret's `token`; never an agent, CI or
  `thopus-chat`. The one exception is a registry Secret's
  `readToken`, which the user makes for installs alone: it reaches agent
  pods and CI as the agent bot's token does.
- **A port is swappable only once its fake and two real adapters pass its
  contract;** request intake is, with its fake, GitHub, Linear (#156) and
  Jira Cloud (#157); ChatHost is: its fake, Matrix (`internal/adapters/matrix`) and Slack
  (`internal/adapters/slack`, on its fake workspace `slacktest`, the Space
  and the rename skipped since a workspace has neither), which the operator
  and `thopus-chat` run for a Chat with `host: slack`
  ([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), step 8). The
  Git host's ports (GitHost, Issues, CI, AgentAccess, Registry, Events)
  have their fake and three adapters, Gitea's, GitLab's (#299) and
  GitHub's (#81), passing their contracts, GitLab's and GitHub's against a
  fake of their host until a person runs them on a real one (#369, #362):
  these six are swappable. The Deployer is: its fake, GitHub, GitLab, Argo CD and CloudFormation, each
  against a fake of its tool. TestEnvironments is: its fake, `local` on
  envtest, and `aws` and `deviceFarm` on a fake AWS. AgentRuntime isn't yet:
  Agent Sandbox is its one adapter.

## Deploys: each release to its targets

CI builds what ships; the operator holds the target's Secret and hands each
release to the tool that owns the target. It never builds, runs repository
code or writes rollouts ([plans/done/deploy.md](plans/done/deploy.md)).

- **A place is a `DeployTarget`,** shared by any number of Units: one
  member saying what it is (`github`, `gitlab`, `argoCD`
  and `cloudFormation` today, `flux` later, each with its adapter), a
  `credentialsSecretRef` (optional only for an in-cluster `argoCD` target), a
  `tier` (`development` by default, or `production`), an `approval`
  (`Required` or `None`; empty is `Required` in production) and non-secret
  `parameters`. `Ready` says whether the target takes the credential. A
  `github` target's `tagPrefix` goes before each release's tag: unset, it is
  the Unit's name and `-` (`orders-cli-v0.1.0`), so any number of
  Units share a target; set, it is used as it is, `""` giving bare
  tags. Its `latest` (default true) says whether each release becomes the
  repository's Latest
  ([plans/done/github-deploy-state.md](plans/done/github-deploy-state.md)).
- **A Unit names its targets in `spec.deploy`:** entries by `target`,
  with an optional `after` (an entry that runs a version first), `version` (a
  pinned tag, how a person rolls back) and `approved` (the version a person
  let in). The list never scaffolds. No field holds a list for a whole
  Problem: the UI shows what its Units agree on, writes a change to each of
  them, and names a Unit that differs or can't go there (#994).
- **On each release, in order:** the release its Crew tagged, once its runs
  succeed, to each entry after its `after` and its approval. A rollout the
  tool reports failed isn't retried by itself. Targets read files the
  Deployment or Framework rendered at scaffold; a Unit without them is
  `Incompatible` there.
- **Reports:** `status.deploys[]` per target (version running and wanted,
  phase, the tool's health, URL, the image a `github` target copied, and
  `before`: up to ten versions that ran there earlier, the latest first, which are what a
  person can go back to), summed by `Deployed`.
- **Monitor** ([plans/done/sdlc-loop.md](plans/done/sdlc-loop.md)): when an entry's
  health turns `Degraded`, or its deploy `Failed`, for the version shipped,
  the operator files one issue in the Unit's repository: `Deploy
  <version> to <target> is <state>`, labelled `kind/bug` and
  `status/proposed`, with the entry's message, when the operator saw it, and
  the marker `<!-- thopus-monitor: <target> <version> <state> -->`. The entry
  records it in `status.deploys[].issue` (`number`, `version`, `state`, `url`),
  kept through a recovery, so the same state of the same version files once;
  after a lost status the marker on the repository's open bugs stops a
  second. A new version or another state files again; recovering to `Healthy`
  files nothing. A failure to reach the Git host is not filed.
  (`model.DeployMonitorDue`.)
- **Alerts** ([plans/done/alerts.md](plans/done/alerts.md), #64; built, set up as
  [alerts.md](guides/alerts.md) shows): the operator
  monitors no app, it listens to the tools that do. An `AlertSource` in the
  Project's namespace names one sender (`alertmanager`, `sentry` or
  `generic`), the Secret that checks its deliveries, and how an alert finds
  its Unit: the label `thopus_unit`, else a route, the namespace an `argoCD`
  target deploys to, or the Sentry project. The receiver of the Git host's
  deliveries takes them on `/alerts/<namespace>/<alertsource>`; none is
  taken unauthenticated. The chart lets only the senders `alerts.from`
  names reach it, and gives the path an Ingress with TLS for a sender
  outside the cluster (`alerts.ingress`, off by default). A firing alert files one issue in its Unit's
  repository, `Alert: <name>`, labelled `kind/bug`, `source/monitor` and
  `status/proposed`, so triage decides and the Crew's approval rules hold:
  since when, what is deployed, the link back, and what the alert says, cut
  to size, between marker lines as a prompt puts issue text, since it is
  data from the tool and from whatever the app logged. The same alert
  firing again is counted, and said in a comment at most once an hour
  (`commentInterval`); resolved, it says so once and closes nothing. An
  alert files at most once a day, and past five issues a day for a
  Unit (`dailyLimit`) the rest are counted in one "and N more" on the
  last. The counts are the AlertSource's status, which also counts the
  alerts that named no known Unit; those file nothing.
  (`model.ParseAlerts`, `model.AlertUnit`, `model.AlertStep`,
  `model.AlertRecordOwed`, `model.AlertDayOwed`, `model.AlertIssue`.)
- **Release images** (#1069): built by the `image` runner, pushed by digest,
  shipped by digest ([plans/images.md](plans/done/images.md)). When the
  Unit's choice builds one (`model.BuildsImage`: `k8s-manifests`,
  `gitea-release` for an `operator`, and `gitea-release` with
  `aws-fargate-ts`), the
  operator pushes `status.newestRelease`'s `*.oci.tar` to the owner's
  registry once and reports it in `status.image` (`tag`, `repository`,
  `digest`, `platforms`, `state`, `message`, `publishedTime`) and
  `ImagePublished` (True when `Published`, else False with the state:
  `Pushing`, `NoImage`, `Invalid`, `TagTaken`, or `Failed`, retried each
  poll). The push runs beside the reconciler, one per Unit, and the
  reconcile its end wakes writes the result, so a slow registry holds no
  Unit's reconcile (#1572); a ship waits while it runs. Each
  ship's `Shipment.Image` is `<repository>@<digest>` of the version shipped,
  a pin's resolved in the registry. The image of a Unit in a folder is
  `<repository>/<path>` there. A `k8s-manifests` Unit whose main has no
  `Dockerfile` says `ImageBuildable=False`, `NoDockerfile`, until one is
  there (#806). On GitLab the release's own job pushes the
  image and attaches no archive: the operator then reports the one the tag
  names in the project's registry as `Published`, without platforms (#753).
- **GitHub targets** (#1070, [plans/done/github-deploy.md](plans/done/github-deploy.md)):
  a `github` target is how a Unit is published as open source, for
  every type. It ships three things of each release, each by its own rule
  (`model.ReleaseShipment`): the app's source at the tag, when the member's
  `source` is set; a GitHub release of the tag, always, with its notes and
  the files when the release has them, its image archive (`*.oci.tar`) left
  out; and the release's image on GHCR, when the Unit publishes one
  and the Secret holds `packagesToken`. A release with none of the three is
  `ArtifactMissing`, "nothing to publish: no release files, no source, no
  image". The source is a
  snapshot, one commit per release into `source.path` (the Unit's name
  by default, `"."` for the whole repository), without the factory's own
  files (`model.FactoryOwnPaths`), the release tag on the published tree and
  the folder tagged `<source.tagPrefix><version>` (`<path>/vX.Y.Z` by
  default, so `go install` finds it); never the history, whose agent
  commits and Gitea issue numbers don't belong in public. Two Units
  whose folders overlap on one target, or whose folders go out under one
  source tag prefix (a `source.tagPrefix` the target sets), fail
  `FolderOverlaps`: the one whose name sorts first keeps the folder, and the
  message names both. Before the
  first write of a version the tree to publish is checked
  (`model.PublishChecks`): a license and a README at the folder's root, and
  no secret the factory recognises (a private key block, a token of a known
  shape, the value of a credential the operator holds); a problem fails the
  entry `LicenseMissing`, `ReadmeMissing` or `SecretFound`, naming the file
  and line and never the value, until another version is wanted.
  `LicenseMissing` says how a license gets there: `spec.license` on the
  Project or the Unit before it is scaffolded (Scaffolding a
  Unit), or a committed license file, the only way for a Unit
  already scaffolded. The
  values compared are the GitProvider's token, the Unit's agent Git
  token, its namespace's Agents' token Secrets (their keys naming a token, key, secret, password or credential) and the target's own Secret.
  A line marked `thopus:allow-secret` is skipped, and the message says
  how many when nothing else is found; release files and images are not
  scanned. The image
  goes by digest to `ghcr.io/<owner>/<repository>/<name>` (the repository
  alone when `tagPrefix` is `""`), tagged with the version, before the
  release is published; `status.deploys[].image` reports
  `<repository>@<digest>` and the release notes name it. The same digest
  already under the tag copies nothing; another fails the entry `TagTaken`,
  naming the image. Without `packagesToken` no image is copied and the
  release ships without one. The Secret holds `token`, a
  fine-grained token for the one repository, or a GitHub App's `appId`,
  `installationId` and `privateKey`, from which the operator mints
  installation tokens; `packagesToken` is a classic token with
  `write:packages`, since GHCR takes neither. A GitHub Enterprise Server
  target sets the member's `url` (#1605): the server's address alone,
  `https://host[:port]`, with no path, and never github.com; the operator
  calls its API at `/api/v3` and uploads at `/api/uploads`, and copies the
  image to `containers.<host>` (the server's container registry, which
  needs subdomain isolation) in place of `ghcr.io`. The credentials and
  calls are the same. GitLab is its own member, below.
- **GitLab targets** (#1606, [plans/gitlab-deploy.md](plans/done/gitlab-deploy.md)):
  a `gitlab` target does for gitlab.com or a self-hosted GitLab what a
  `github` target does, by the same rules: what ships of each type, the
  source snapshot and its checks, the tag prefixes, `FolderOverlaps` and
  `TagTaken`. The member names the `project` by its full path
  (`group/sub/project`), a self-hosted instance's `url` (`https://host[:port]`,
  a path allowed for a relative URL root; never gitlab.com), `tagPrefix` and
  `source` as `github`'s; it has no `latest`, since GitLab's latest release is
  simply the newest. GitLab has no drafts, so the release is the last write,
  made of the source commit with the notes and links to the files: the source
  commit goes in through the Commits API, one commit per release (a source
  tree holding a symlink fails `SourceUnsupported`, since that API carries
  no symlinks), and the release's files into the project's generic package
  registry (package the Unit's name, version the release's). The image goes by digest to the
  project's container registry, at its `container_registry_image_prefix`
  and `/<name>` (the prefix alone when `tagPrefix` is `""`), when the
  registry is on and the token has `api` (it grants the whole registry,
  #1980), or else both `read_registry` and `write_registry`; else the
  release ships without one. The Secret holds `token`, a project access
  token with the Maintainer role and the `api` scope, which covers the
  container registry (a group or personal access token works the same); a
  deploy token can't call the API and is not taken.
- **Kubernetes targets** (#1072, [plans/k8s-deploy.md](plans/done/k8s-deploy.md)):
  an `argoCD` target names Argo CD's namespace and project and the
  destination; the operator writes one Argo CD `Application` per Unit
  in that namespace, which each new version updates (the repository at the
  release tag, path `deploy/k8s`, the image by digest in `kustomize.images`, automated sync) and reads sync and
  health back into `status.deploys[]`. Nothing is written to the repository
  at deploy. It needs a `k8s-manifests` Deployment (`service`, `worker`,
  `static-site`, `job`); operators stay out. The factory never installs
  Argo CD. Argo CD runs on the factory's own cluster unless the target's
  Secret holds a `kubeconfig`, from which the operator reaches another
  cluster's. There, `gitURL` is the Git host as that cluster sees it, for
  each `Application`'s `repoURL`, and `imageRegistry` is a registry its
  nodes can pull from: the operator copies the image there by digest,
  tagged with the version, with the Secret's `registryUsername` and
  `registryPassword`, a credential that reads tags as well as pushes, and
  `kustomize.images` names the copy. The copy speaks HTTPS unless
  `imageRegistryInsecure` is set (a lab registry over plain HTTP). It
  resolves the destination tag first: a tag already naming the digest is
  left alone and nothing is written, so a registry with immutable tags
  takes a retried Ship; a tag naming another image fails the deploy with
  that reason, and is not retried as transient. A credential that may
  push but not read (a token scoped to push alone) fails the deploy as a
  refused credential naming the read it lacks, and writes nothing: a
  blind write could move a tag (#1877).
  `imageRepositoryLayout` says where the copy goes below `imageRegistry`:
  `nested` (the default, `<imageRegistry>/<owner>/<name>`) or `flat`
  (`<imageRegistry>/<name>`, for a registry such as Docker Hub that takes
  one segment under the namespace) (#1770).
- **AWS targets** (#1071, [plans/aws-deploy.md](plans/done/aws-deploy.md)): a
  `cloudFormation` target names a region and, as a guard, an account. CI
  synthesizes the CDK app and the release carries the cloud assembly
  (templates, manifests and file assets, no image); the operator, with the
  target's credential, assumes the CDK bootstrap roles, publishes the assets
  and creates or updates the stack through one CloudFormation change set,
  bootstrapping the environment when the credential may (else *Needs you*
  says the command). State comes from the stack's status and its newest
  event, the URL from the `EntryPoint` output. The factory never deletes a
  stack. A production release of a Unit with `backups.copyToRegion` has a
  second stack, the copies' vault, in that region (#757,
  [plans/aws-copy-region.md](plans/done/aws-copy-region.md)): it ships
  first, under the same approval, through that region's own bootstrap,
  which the operator checks before it starts anything and never makes. The
  Unit's setting names the region, so a release can't take the operator to
  another. What runs is what the target's region runs: the other stack
  speaks for the deploy only while it is in progress or failed, and a
  version is deployed once both run it. Fargate's image comes by digest from the Registry (#1069),
  copied into the bootstrap's ECR repository as its image-publishing
  role, which reads tags as well as pushes (the copy resolves its tag
  first; a role without `ecr:BatchGetImage` refuses the credential, #1877).

### A Unit in a cluster calls a function on AWS

A Unit with an `argoCD` target that `uses` a function on AWS logs in to it as
itself, with no key (#817, [kubernetes-aws.md](plans/done/kubernetes-aws.md)).
Only this direction exists: nothing lets a part on AWS call into a cluster.

- **The login.** The pod's ServiceAccount token, issued for
  `sts.amazonaws.com` and good for an hour, is traded for the credentials of
  an IAM role. The function's own stack makes one role for each caller: it
  trusts one ServiceAccount of one token issuer, and may only invoke that API.
- **`argoCD.tokenIssuer`** of a DeployTarget is the public address that issues
  its cluster's tokens. It is empty by default. AWS has to fetch the issuer's
  keys, so a cluster without a public issuer gets no login:
  `AWSFunctionsConnected=False`, `TokenIssuerMissing`. No key is ever used
  instead. A person makes the IAM identity provider, once for each account and
  issuer, because every stack in the account shares it.
- **Who may call** follows from `uses` and the targets of the calling Unit. A
  caller at a development target gets a role in the development stack only,
  and production likewise. The operator renders the callers into the
  function's `infra/operations.ts` with the pull request that also carries
  `spec.operations`; the function's next release makes the roles, and a Unit
  that stops using it loses its role the same way. A Framework whose stack
  makes them says `signedCalls: true`.
- **The address is configuration.** The operator writes each function's
  address, region and role into the caller's Argo CD `Application`, as patches
  on the ConfigMap `<unit>-aws-functions`, whose values are empty in the
  repository. When they change, the version that runs is shipped again with
  them and its pods restart; it was approved already, so nobody is asked.
- **What the scaffold writes,** once: the ServiceAccount, the projected token,
  the ConfigMap and an egress NetworkPolicy (`deploy/k8s/aws-functions.yaml`),
  and for the Python Frameworks `app/aws_functions.py`, which signs the
  request. A function used later shows `AddedAfterScaffold`.
- **A page can't call one** (`CannotSign`): any login in it would be public.

## Agents outside the cluster

*Built for an implementer, a spec writer and a triager* (#260, #305 to
#311, [plans/done/external-agents.md](plans/done/external-agents.md)), *and for a planner* (#962);
the guides are [external-agents.md](guides/external-agents.md) for a planner and
[your-ai-in-a-crew.md](guides/your-ai-in-a-crew.md) for the others. A triager's `done`
carries its decision, which the operator reads with the runner's parser and
applies as it applies any. Not yet walked with a real agent on a real
cluster (#371).

An Agent with `harness: external` is one the factory does not run: a
teammate's local agent, a cloud session, a hosted agent or a person. For
its run the operator makes no sandbox. It offers the work on the Git host,
waits for the agent's push, and from there treats the Task as any other:
it opens the pull request as the Unit's bot, which it makes before
the first offer (on GitLab as its own account: a bot's token there pushes and
reads, and opening a merge request would take the scope of the whole API,
#369), waits for the checks, runs the reviewer and merges.

- **The Git host is the only channel.** The operator creates the Task's
  branch and posts the work order on the issue: the Agent and its account,
  the branch, the role, the round's feedback, the guides to read and the
  lease. The agent answers with marker comments, which are never edited
  and are read by the times the host stamped on them: it claims the run,
  renews its lease, and ends with `done` and the commit it pushed, or with
  `blocked`, `nothing` or `release`. Markers count only from the Agent's
  account, and the work order only from the operator's. A marker is a whole comment that begins with its marker
  line; a comment that quotes one is none. An outside agent holds no
  credential of the cluster.
- **The operator schedules, the agent answers.** The work order is a
  counted marker: its first line names the Task, the round, the role, the
  Agent, the account, the lease and the grace, and the text after it
  mentions the account. `thopus`, the agent's client, reads the Crews,
  Units and GitProviders from what `kubectl get -o yaml` printed of the
  project's namespace and, told the operator's login (`THOPUS_OPERATOR`,
  which the GitProvider's `status.operatorLogin` holds), lists and claims only an issue whose last offer from that login
  names the credential's account, with a claim on the branch as it is: it
  runs no tick, makes no branch and never takes a `status/ready` issue,
  which is the Crew's to start. An implementer's `done` names the
  branch's head, and the operator merges. Nothing but the
  client makes an agent check the offer's author (`OfferIsAComment`).
- **What the Task shows.** It waits `WaitingForAccess` until the account
  has its access, `WaitingForAgent` while the offer is unclaimed,
  `RunningOutside` once claimed, and `DoneNotHead` for a `done` whose
  commit is not the head yet; it reads the issue again every
  `--external-recheck` (30 seconds) besides the host's delivery of a
  comment. Each outside run is recorded in `status.runs` with `harness:
  external` and no cost. A pause posts no offer and stops no run under
  way.
- **A silent agent loses its run.** Once its lease and the grace are past
  (60 and 5 minutes unless the Agent says otherwise), by the times the
  host stamped, the operator ends the run and offers it again, as it runs
  an interrupted sandbox again: twice in a round at no cost, then the
  round fails. The branch keeps the commits for the next claim. An offer
  nobody claims waits, and becomes a Needs-you item.
- **An agent its Crew stops naming leaves its work to the next one** (#985,
  [plans/done/outside-agent-left.md](plans/done/outside-agent-left.md)).
  The account loses its access at once. What it handed in before goes on: an open pull
  request is checked, reviewed and merged, and a `done` posted before the operator saw the drop is
  taken. Work it has not handed in waits the Agent's grace (5 minutes unless it says
  otherwise), `AgentLeftCrew`, with the time in the message, as a slip in a form must cost nothing: named again within it,
  the same claim goes on. Then the Task ends, as a Task
  keeps its Agent for life, and its issue goes back to the label it came with, so the Crew
  starts it again with the Agent it names now; with nobody named for the job it goes to a
  person. The next try goes on from the open pull request, with its feedback, or from the
  branch, and it costs the issue no try. A round the reviewer sends back after the drop ends the same
  way. The Task's condition `AgentNamed` says when the drop was seen. A Task made by hand
  that no Crew ever named the Agent for waits, `ExternalNotAllowed`. The account's
  review stays no person's for any work it had a part in.
- **A planner too** (#962,
  [plans/done/plan-with-your-own-ai.md](plans/done/plan-with-your-own-ai.md)).
  For each round the Problem opens an
  issue in its planning repository, *Plan round 2*, records it in `status.planIssue`, and the
  round's Plan Task is offered there, on branch `plan/2`. The issue is closed when the round ends. The operator
  reads `plan/` alone, at the commit that `done` names, and checks it as an
  inside plan. No pass follows: what one would look up stays an open
  question, and an outside plan can call no fact `checked` and have no
  template drafted. A plan that passes waits, `AwaitingApproval`, for **a
  person's approval of that commit**, in every round and whatever the autopilot.
  The Task's record holds the plan from the moment it is offered, never what its Agent says now. The person answers with the same two
  words as for a spec. `Problem.status.proposal` says what the plan would make, and applying
  demands the approval once more, before anything is written; a branch that
  moved on ends the round with nothing made. Asked changes are the next offer's
  feedback, and the count of tries starts again. The app's page shows all of the
  proposal and takes both words, for the commit it shows alone: a plan that
  changes while the page is open is shown anew, and has to be read again before it can be
  approved. The proposal's words are a stranger's, so the page draws them as text,
  with a mark for each character that would hide or turn them around. *Decisions*
  has one entry per waiting plan, which opens that page, and chat says once
  that a plan waits, with a link and no command: no message can show all that is
  approved. A plan that only asks
  something builds nothing, so it needs no approval: its question is shown. A
  tending round is never offered outside, so failed issues of such a Problem wait for the
  person, whatever the autopilot.
- **Another planner starts the round again** (#962), when one of the two is outside: also while a plan waits, unless
  a person approved it. The operator says on the issue that the run ended, closes it, takes the access away and
  makes the round's Task anew. No Task starts from a branch pushed for one that is gone, nor while an
  account that isn't its planner's can still push: the branch is deleted first. What a person asked of
  the plan goes to the next planner. A planner that is stopped or deleted ends its run and its access, and the Problem asks for
  another one; a plan it had handed in goes on waiting for the person.
- **Connected by its person (#962).** An Agent names a Secret with a code
  that works once, for an hour. On the chart's Gitea the operator makes a
  restricted account with it, deletes the Secret right after, and never touches an account it didn't make.
  The code becomes a token on the person's machine, which thopus never holds.
  `stopped` ends its work, its access and, for an account the operator made, its token; that
  account is locked and stays, as the author of what it wrote, and deleting the Agent does the same.
  The Agent's condition `Connected` says how it stands. The form in *Account settings* makes the
  code and shows it on that page alone; `thopus connect` asks for it, uses it and keeps the token in one file of
  that person. *Set up* counts a connected AI that plans as the AI thopus needs; building still needs a
  reviewer inside.
- **Implementer, spec writer, triager and planner only.** An external Agent lists
  the roles it may fill: the reviewer
  and the verifier decide the merge, and a judge's
  and a Benchmark's numbers are the measure. The operator runs a role
  outside only for an Agent that lists it; an external Agent named in any
  other spot stops the Crew or the Task, `ExternalNotAllowed`.
- **An account of its own.** The Agent names its account on the Git host.
  While a Crew names the Agent, the operator gives that account write
  access to the Unit's repository and lists it in the Unit's
  status; it takes the access away once no Crew of the Unit leads to
  the account, and before a deleted Unit goes. A planner's account has write access to the
  Problem's planning repository alone, listed in the Problem's status, and only while the round's
  Plan Task is its to do: not between rounds. A planning repository runs no CI: the operator turns it off
  when it makes one, and again before it gives an account access; while the host refuses, no access is
  given and the status says so, `CINotOff`. When the Git host
  cannot be asked, or fails for ten minutes, the Unit goes all the
  same and an Event names the account left there (`OutsideAccessLeft`).
  The Unit's `status.outsideAccounts` lists each account as `Given`,
  `NotInvited` (on GitHub, an invitation not yet accepted) or `Refused`.
  Its token is its holder's and never enters the cluster. An account that
  is the operator's, a bot's or another Agent's, that writes the
  repository some other way, that administers it, or that the host does
  not have, is refused, and an access level the operator does not know
  reads as administration. The account is one of the factory's: its
  review of a pull request is no person's approval.
- **A person registers it, as themselves.** The admission policy refuses a
  ServiceAccount's or a node's write that sets or changes an Agent's
  `external` block, and the block names the person whose delegate the
  Agent is, in the API server's words. One change is open to every person who may
  change Agents: `stopped` to true, with the rest of the block as it was, since it
  only takes access away. Only the delegate starts it again.
- **Where the agent reaches the host.** The chart's Gitea answers in the
  cluster, on a port-forward, which a person runs, and at
  `gitea.externalURL` where one is set (#121), and registration is
  off there: its site administrator makes the agent's account, and the
  account's holder makes its token, with write on `repository` and on
  `issue`. An agent anywhere else needs a Gitea the user runs at an
  address it reaches, or GitHub, which a GitProvider names with `provider:
  github` (#81). The
  agent's copy of the model names the host at the address the agent
  reaches it by, as `thopus` sends the token to that host alone.

What the spot is without, in the words the Crew's status, each work order
and each pull request carry: `NoFence` (no NetworkPolicy, tokenless pod or
deadline: the agent's own runtime is all there is), `OwnModelCredential`
(no model proxy), `NoCheckpoint` (no resume, and a pause stops no run
under way), `CostUnreported` (each run counts in `runsWithoutCost`, and
a Crew's `taskBudgetUSD` does not see it), `OwnCredential` (the token is
its holder's: with write access the account can label, edit and close
issues and pull requests and push every branch but `main`, and the
factory can only take the access away) and `OfferIsAComment` (a work
order is told from a look-alike only by its author, which `thopus` checks
against the operator's login). What still holds is the Git host's part of
*The fence*: `main` takes no push, only the operator merges, and no
change to a protected path or with a red required check merges.

## Distribution and issues

This repository develops the factory and holds no product. A `vX.Y.Z` tag
publishes the Helm chart at `oci://ghcr.io/jairjosafath/thopus/charts` and
its images on GHCR. The release installs:

| Part | Where | Notes |
| --- | --- | --- |
| Operator, CRDs, RBAC, admission policy | release namespace | always |
| UI | release namespace | `ui.enabled`, on by default; actions off |
| Gitea and its CI runners `base` and `go` | `gitea.namespace` | `gitea.enabled`, on by default; secrets generated in the cluster, never rendered by Helm |
| Seed job | Gitea's namespace | after every install and upgrade: templates, a GitProvider and Project per `gitea.projects` entry, the catalog and Agents applied in place |
| Starter | Gitea's namespace, or the release's without it | where somebody may change settings: a suspended CronJob, from which the operator makes a Job per project made in the UI (`spec.starter`) |
| Catalog job | the release's namespace | with `catalog.projects`, after every install and upgrade: the catalog applied in place in each, a person's own entries left alone |
| Gitea's single sign-on | Gitea's namespace | `gitea.auth.oidc`, off by default: Gitea's pod adds or updates its OpenID Connect sign-in on every start, people are signed up on first sign-in and never with a password, and the seed makes the teams `groupTeamMap` names. One issuer for the UI and Gitea, a client each ([operations](getting-started/operations.md#single-sign-on)) |
| Project namespaces | each of `gitea.projects` | made when missing, labeled `factory.thopus.io/shared-secrets: "true"`, kept on uninstall |
| thopus-chat | release namespace | `chat.enabled`, off by default; the operator image, its own ServiceAccount, and the operator's `--chat-homeserver` |
| Matrix homeserver | release namespace | `chat.homeserver.enabled`, off by default: Tuwunel pinned by digest, federation and registration off, its volume kept on uninstall; a Job makes its accounts and the bot's token Secrets |
| Shared Secrets | copied from the release namespace | the pull Secrets; a project's own Secret of that name wins. The Agents' token is read by the model proxy there and never copied |
| GitProviders | named namespaces | `gitProviders`, for a Gitea the release doesn't run |

An install is one cluster: whoever runs it installs Agent Sandbox first and
gives the Agents' token once. An upgrade leaves running work alone
([plans/done/upgrade-in-place.md](plans/done/upgrade-in-place.md)). An
install reports issues through the form *Report from an install*, under a name
of its own.

## Compatibility

**An object a client stored keeps validating across upgrades.** `factory.thopus.io`
serves every kind at `v1beta1` alone, the version users write and every kind
stores. A release keeps every object of the one before valid and meaning what it
meant. Within a served version a release never:

- removes or renames a field, or changes its type;
- adds a required field, or makes an optional one required;
- removes an enum value;
- tightens a CEL rule or a bound so an object that validated before fails;
- changes what a default, or an unset field, means.

Adding an optional field, an enum value, a condition type or reason, or a kind
is fine. A change these rules forbid is a new version, never a change to a
served one. The status is held to them as the spec is; what the operator does
with an object may change, as the release notes say. A condition's reason is
not in the schema: a reason may be renamed or removed, and the release that
does it lists the pull request under *Changed*, marked Breaking, by its title,
so the title of such a pull request names the old and the new reason.

**A break by the owner's word** is the one exception: a release the owner lets
break these rules with no migration names itself in `test/compat/breaks.txt`
with why, and no install upgrades across it: the chart, which carries the
list, refuses to (it looks up the installed version, so not where Helm sees no
cluster, as under Argo CD), unless `upgrade.crossedBreak` names the break as
crossed by hand. v0.33.0 is one: Unit and
Problem replaced the C4 kinds, deleted, not converted
([plans/done/ontology.md](plans/done/ontology.md), "Non-goals"). Verify
Release checks no upgrade across a break (`hack/upgrade-break.sh`, #477); it
checks the next release's upgrade from the break on.

**Across versions** ([plans/done/api-versions.md](plans/done/api-versions.md), #1082).
`v1alpha1` was dropped before the first release without the 90 days
below ([plans/done/drop-v1alpha1.md](plans/done/drop-v1alpha1.md), #1963):
the group was a new one then, installed fresh with no upgrade path from
c4factory, and no release ever served its `v1alpha1` (c4factory's v0.30.0
deprecated `c4.factory.io/v1alpha1`, another group), so no install stores an
object at it and the promise covered no user. The group became
`factory.thopus.io` the same way, a new group with no upgrade path from the
one before it ([plans/rename-thopus.md](plans/done/rename-thopus.md),
decision 2), and the compatibility baseline moved with it. The next version comes
beside `v1beta1` under these rules:

- **A served version keeps these rules** from the first release that serves
  it, as `v1beta1` does.
- **Every served version converts to and from the storage version** without
  failing and without loss. A field with no home in the target version rides
  in the annotation `factory.thopus.io/<version>-fields` as JSON, so a round trip
  gives the object back exactly.
- **A release deprecates a version** by saying so under *Deprecated* in its
  notes and marking the CRD version `deprecated: true`, with a
  `deprecationWarning` that names the successor and the rule for the
  earliest release that may drop it (90 or more days after this one), never
  a date: the date lives in the drop issue's body alone (#1983).
- **A deprecated version stays served at least 90 days** after the release
  that deprecated it, and is dropped only once every CRD's
  `status.storedVersions` holds the storage version alone, under *Removed*
  in the notes, by its own issue, filed when the version is deprecated with
  the earliest date in its body.
- **The operator rewrites what etcd holds at an older version.** `v1beta1`
  is the storage version of every kind until the next version takes over.
  At start, the leader lists each kind whose CRD's `storedVersions` names
  another version (one that converts by the webhook once the webhook
  serves), patches every object back at the storage version, and brings that
  CRD's `storedVersions` down to it once a later walk over the objects, 10
  seconds after the last, finds nothing left to write: the API server moves to
  a new storage version some time after the CRD names it, and until then it
  answers such a patch with success and writes nothing (#650). A start after the pass
  does nothing, and a pass that fails is tried again until it succeeds,
  with the operator serving meanwhile.

`make check` guards what a schema shows: `test/compat` compares each served
version of the CRDs with the last release's, in `test/compat/baseline/`
(`hack/release.sh` copies them), a default's value included, and refuses a
version the baseline served that is missing, unless `test/compat/dropped.txt`
names it with the release notes' line. Until thopus's first release the
baseline is c4factory's v0.30.0, renamed, so `dropped.txt` names `v1alpha1`.
CEL rules, a default added to a field that had none, and what the operator
reads into an unset field are left to review.

## Test tiers

Each rule is verified at the lowest tier that can see it; `make check` runs
the table, offline YAML and envtest tiers before every merge, each for the
part of the factory the change can have broken, and a release runs all of
them in full before anything ships. Kind is the test rig: a cluster of one
node on one machine, which exists only when a
human asks; agents never create, lease or deploy to one. What only a real
node would catch is not tested before release, but more than one node is:
Verify Release also runs the stand-in loop on a Kind cluster of one
control-plane and two workers, Gitea alone on the control-plane, every image
pulled by the node that runs it, and a node drained under a running Task
(`hack/kind-multinode.yaml`, `hack/multinode.sh`, #125).

| Tier | Verifies |
| --- | --- |
| Table tests (`make test`) | `internal/model`, every template's rendering in `internal/scaffold`, and the sandbox and pod specs the controllers build, the fence included. |
| Offline YAML (`make validate-yaml`) | Samples, fixtures, kustomize builds and the chart against the CRDs and their create-time CEL rules; the CI fence. |
| envtest (`make test`) | Reconcilers on a real API server under the generated RBAC role: status, ownerReferences, the admission policy, every CEL rule's failing case, the reaction to faked Sandbox and pod status. |
| Components (`make test-gitea`, `make seed-local`) | The Gitea API, the seed and Actions, against the Gitea binary the cluster runs. |
| A throwaway Synapse (`make test-synapse`) | The Matrix API: the ChatHost contract and what an invite is answered (#254). |
| A real model (`make test-real-model`) | The pinned Claude Code under the runner's own flags, on a small open model that Ollama serves on the machine's CPUs, with no key: what a lean session is offered and loads, what its run records, and that a resumed session holds the one before it (#601). Not how well a model works. |
| Kind (`make e2e`, a human only) | The whole loop on stand-in agents: a page scaffolded, planned from a Problem, a Task through two rounds to a merge, a Standard bump carried to main. |

The Kind environment, the `config/samples/webshop/` story and the e2e fixture
`test/e2e/testdata/apps` are in [dev/testenv.md](dev/testenv.md).

## Out of scope and open points

- **Out of scope:** adopting a monorepo (an existing repository of one
  application may be adopted with `spec.adopt`; Units share only a
  repository thopus scaffolded for them, above); Component and Code
  levels; provisioning data stores (a Connector only scaffolds: the files
  it writes may run the store, as postgres's StatefulSet, dynamodb's table or rds's cluster,
  but the operator creates none); monitoring the apps itself, beyond what a
  deploy target's tool reports and the alerts the tools that watch them
  deliver (**Alerts**, [alerts.md](guides/alerts.md)): thopus scrapes no app and
  holds no alert rules.
- **Shared files between layers.** A Connector often needs a line in a file
  the Framework owns, so the Framework gets the Connector list and wires the
  ones it knows. Revisit if that couples them too much.
- **Session credentials.** A client may touch any Session in its project;
  short-lived tokens would fix it.
- **Choices are checked after creation,** so an invalid Unit exists
  briefly; a webhook could reject it up front.
- **Trust.** Until the gaps in [The fence](#the-fence) and
  [The CI fence](#the-ci-fence) close, one install is one trust domain.
- **One node assumed.** The factory is meant for a cluster of many nodes
  ([Why Kubernetes](#why-kubernetes)) and was built on a rig of one. What
  still assumes one node: the chart's Gitea is one pod
  on a ReadWriteOnce volume, so its node's loss stops the factory until it
  runs again, on another node only with a network StorageClass (#124: the
  guide's "When a node goes away" says what each part's loss costs, and the
  chart offers a database server for Gitea and replicas for the operator
  and the UI, never more than one Gitea pod);
  the one release check on more than one node is Kind's three nodes on one
  machine, with Kind's node-local storage (#125).
