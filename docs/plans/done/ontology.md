# The ontology engine replaces C4

Step 3 of [open-and-hosted.md](../open-and-hosted.md). Written 2026-12-06 from
a design discussion the owner ran in an orchestration session; what the
owner decided is marked **(owner)**, what this plan chose for them is marked
**(call)** with its reason, so either can be changed before a step is
filed. Epic #498 holds the steps (#499 to #505).

**Status (2026-12-07):** step 1 is built (#508): Unit and Problem replace
the C4 kinds on main. Steps 2 (#512) and 3 (#511) are merged.
Step 4 is built (#502): `PLANNER.md` starts lean, and the stand-in plans
the first-app idea as one Unit and the webshop's as three.
Step 6 (#504) is built: `spec.layout` places a round's new Units and
refuses a plan that breaks it, the stated preferences reach the planner in
`model/preferences.yaml`, and a learned one waits in
`status.preferenceProposals` and under `needsYou` until a prompt says yes.
Step 5 (#503) is built: split, merge and move are planned in
`plan/reshape.yaml`, gated by the autopilot and carried out by issues; its
choices are in [reshape.md](../reshape.md).
Step 7 (#505) is built, the last: the Story area is gone, and the Problem
page has a Units tab (its Units by repository, with what each uses) and a
Context tab (its open context as a graph), in both themes; its choices are
under *The UI* below. The plan is done.

## Why

C4 describes software, and only in one shape: a system holds Containers and
every Container is its own repository, whatever the idea. The owner's words
for what replaces it: the ontology "allows the context generation around a
problem that needs a solution to be dynamic to the scale of the problem and
how the solution is preferred to be crafted. It should do a simple setup for
solving simple problems, more complex setups for complex problems. It should
be able to adapt lean methodologies and iterate over time and grow."

So the ontology is the context thopus builds around one problem:

- **sized to the problem:** a one-line idea gets one unit and one agent; a
  webshop gets several units, Domains, Crews and test environments;
- **shaped by preferences:** how the person likes a solution built (stack,
  repository layout, method, pull request size);
- **lean:** it starts with the smallest setup that can work and grows,
  reshaping what exists when the problem shows more of itself.

## Goals

1. The C4 kinds (SoftwareSystem, Container, DataStore, Relationship,
   Person) are gone from main, the API, the operator, the no-cluster path,
   the templates, the samples, the UI and the docs.
2. **The atomic units work whatever the context looks like (owner).** Task,
   Crew, Session, Agent and Benchmark know only the Unit they work on. They
   never read the Problem's context, its other units' links or its
   preferences; what an agent needs of the context reaches it as files.
3. A Problem's setup fits the problem: a simple idea gets one unit, a
   complex one more, and the planner can grow and reshape it later.
4. Several units can share a repository (#270). **Monorepo is the default
   (owner);** multirepo is a preference.
5. Preferences are stated by the person and learned by thopus; a learned
   one becomes a rule only after the person says yes **(owner)**.

## Non-goals

- Describing a whole company. The engine is built so that new kinds of
  context can appear later, but this plan only covers what a software
  problem needs.
- Agents acting on non-software things. Context is read, not acted on;
  Tasks still change code by pull request.
- Learning from the product's real users (analytics, experiments). The
  first version learns from thopus's own signals; product signals are a
  later kind of context **(call: nothing in thopus collects them today)**.
- A migration. Nobody runs thopus, so the C4 kinds are deleted, not
  converted, and every sample is rewritten **(owner: "we don't have to
  worry about migrations")**.

## Anti-goals

The engine has failed, even if it works, when:

- the simple case got harder: a one-line idea takes more objects, files or
  prompts than `config/samples/first-app` takes today;
- a work kind's controller reads a Problem, a context file or a
  preference;
- the operator rewrites a repository outside a reviewed pull request.

## Approaches considered

| | How | Trade-off |
| --- | --- | --- |
| A. New kinds, one cut-over | Problem and Unit written fresh, everything moved in one pull request | clean end, but a huge unreviewable change, and Unit re-earns every rule Container enforces |
| B. Side by side, then retire | Unit beside Container, work kinds take either, C4 deleted last | each step green, but two models and every rule twice for weeks |
| C. Grow Container into Unit | evolve the Container in place step by step | one model throughout, but the first steps still look like C4 |

**Chosen: a clean target, built as a short stack of green pull requests
(owner: "the quickest and best one, we don't care about the old way").**
The target is designed fresh, as in A; the Container's internals (scaffold
once, layers, Standard bumps, adoption, checks, operations, deploys) move
into the Unit rather than being rewritten, which is what C keeps; there is
never a time with two models, which is what B costs.

## The design

### The fixed core

What thopus acts on is fixed and checked by CRD schemas, CEL and the
operator, as every kind is today.

| Kind | Replaces | What it is |
| --- | --- | --- |
| Project | itself | Unchanged as the namespace's home: its networks, CI runner pools, caches, shared secrets, catalog adoption and license. It loses its story counts and gains `spec.preferences`, the namespace's default preferences **(call: Project's job is infrastructure, not C4)** |
| Problem | Brief, SoftwareSystem | What units are for: `spec.domainRefs` (from SoftwareSystem), `spec.layout` and `spec.preferences` (below), and optionally `spec.idea`. With an idea it runs a planner exactly as the Brief does: rounds, prompts, requests, autopilot, releases and pause, in its repository `problem-<name>`, which also holds the context. Without one it is written by hand, as a SoftwareSystem is today, and has no planner, no repository and no context |
| Unit | Container, DataStore, the functional Relationships | One piece of work agents build, with its catalog sides or Bundle, checks, operations, deploys and crew, as the Container has them, plus where it lives and what it uses (below). `spec.problemRef` is required |

**Every Unit has a Problem; not every Problem has a planner (call).** A
hand-written Problem with one hand-written Unit is the first-app sample,
two objects where C4 needed five. Deleting a Problem deletes its Units,
and with them their Crews, Tasks and Sessions, as deleting a SoftwareSystem
does today; repositories are kept, as they are today, and so is the
planner's repository **(call: one rule for both ways of writing a
Problem, the one C4 already had)**.

Person, SoftwareSystem, Container, DataStore and Relationship are deleted.
Domain, Framework, Standard, Compute, Deployment, Connector, Bundle,
GitProvider, Agent, DeployTarget, Scorer, Crew, Task, Session, Benchmark,
TestEnvironment, AlertSource and Chat stay, with every `containerRef`
renamed `unitRef` and every Container name in a status or a string field
renamed to the Unit's.

**A Unit's place.** `spec.place: {repository, path}`. `repository` is the
Git repository's name; `path` is a folder in it, empty for the repository's
root. With the monorepo preference the planner gives every unit of a
Problem the repository `<problem>` and a path `<unit>`; with multirepo,
the repository `<unit>` and an empty path **(call: the place is on the
Unit, so a Problem can mix both and a reshape is a change of place)**.
Two units may not overlap: one's path may not hold another's (the operator
fails the later one, naming both, as it does for overlapping layers).

**What a Unit uses.** The Relationships that change behaviour today become
Unit fields; the ones that were story only become context.

- `spec.connectorRefs`: the Connectors the Unit is scaffolded with, which
  is what a Container-to-DataStore Relationship did. A data store is a
  Connector a unit names, or a Unit of its own when thopus builds it
  **(call)**. One added after the scaffold shows `Applied=False`,
  `AddedAfterScaffold`, as today.
- `spec.uses: [{unit, bundles}]`: another Unit whose releases this one
  installs. It feeds the planner's `uses:` issues, `bundles: true` bump
  issues, and read access to the used unit's repository.

**Scaffold once, per unit.** A Unit at a repository's root is scaffolded
into a new repository, as a Container is. A Unit in a folder is scaffolded
into its folder: the first unit of a repository creates it, and each later
unit's scaffold is a pull request the operator opens and merges, since main
is protected by then **(call: the operator still writes only at creation,
and nothing reaches a protected main outside a pull request)**. The files
at a shared repository's root, CI's workflow that runs each unit's check
on changes under its path and `.thopus.yaml` naming the units, are a
repository layer the operator owns and updates in the same pull request.

**One stack per repository (call).** Units that share a repository name
the same Standard and Deployment (CEL on the Unit can't see its siblings,
so the operator fails the later one, `StackDiffers`, naming both). The
Standard renders once, at the repository's root, as a repository layer:
its `AGENTS.md`, `Makefile`, `.claude/` and linter configs, where agent
harnesses look for them. Each unit's Framework, Compute and Connectors
render under its path. So the planner's monorepo default means one
repository per stack in a Problem: the webshop's Python units share one,
its TypeScript storefront has its own. This is what #270 asked for (one
Standard, one check, one deploy), and it keeps Standards from having to
learn paths; Standards that render per path are a later step if a problem
needs mixed stacks in one repository.

**Work in a shared repository.**

- Each unit's issues carry the label `unit/<name>`; its Crew takes only
  those.
- The fence: an agent working a unit may change only files under its path,
  besides the Standard's protected paths as today; a change outside fails
  the Task as a protected path does.
- Releases are tagged `<path>/vX.Y.Z`, Go's convention for a module in a
  folder; a root unit keeps `vX.Y.Z`. Images stay named per unit.
- Git events map a repository and the paths a change touches to the units
  they belong to, where today a repository name is a Container's name.
- One agent bot per unit stays.

The Crew's release source and deploy already write into a folder of a
shared repository (`crew_release_source.go`, `container_deploy.go`'s
`folderOverlaps`); the builder starts from there.

### The open context

Everything that is not acted on is open: any kind, any link, written by the
planner and read by agents.

- It lives in the Problem's repository under `context/`, one Markdown file
  per thing, with front matter:

  ```markdown
  ---
  kind: Concept          # any word; thopus knows none of them
  name: cart
  links:
    - {to: stock, as: reserves}
    - {to: orders-api, as: built-by}
  units: [orders-api, storefront]
  ---
  A customer's cart holds items until checkout; it reserves stock ...
  ```

- `kind` is open: Concept, Actor, ExternalSystem, Decision, Lesson,
  Regulation, Experiment, or a word a problem needs. The operator checks
  form only: the front matter parses, names are unique, links name a
  context file or a unit, and `units` name units of this Problem. It
  checks nothing about a kind **(owner: a fixed core and an open rest)**.
- The planner writes context in its plan (`plan/context/`), and the
  operator applies it like the rest of a round.
- Decisions and Lessons are how the Problem learns: the planner records
  what it chose and why, and what went wrong where (a task that failed
  twice in the same place, a reviewer's repeated finding), and reads them
  next round.
- **How an agent sees it.** An agent gets its unit's slice: the context
  files that name the Unit in `units`, and what they link to one step away
  **(call: the slice an agent needs, not the whole graph)**. The Problem
  controller computes each slice when it applies a round and writes it to
  the planner's workspace on the Problem repository's main, which the
  operator writes today as the Brief's workspace, at
  `slices/<unit>.md`; it records `status.context: {repository, path}` on
  the Unit **(call: the slice is made where the context is read, so work
  kinds never parse it)**. The Task controller reads only that field of
  its Unit, grants the agent read access to that repository, and points
  the agent at the file, as it grants read access to used units'
  repositories today. What `c4Context` adds to a Task today becomes the
  Unit, its `uses` and that path.
- Domains seed context: a Domain's Markdown still reaches each unit under
  `docs/agents/domain/<name>/`, and the planner may write Concepts from it.

### Fitting the setup to the problem

The planner sizes the setup; nothing in the operator does.

- **Start lean.** The first round makes one unit unless the idea names
  separate deployables, users or stacks that need more. It adds Domains,
  test environments and `uses` only when the idea or a later round shows a
  need. `PLANNER.md` says this and gives the two reference sizes: the
  first-app sample (one unit) and the webshop (several).
- **Grow.** Later rounds add units, context and links as prompts, requests
  and lessons show more of the problem.
- **Reshape (owner: the ontology can reshape what exists).** A round may
  propose, in `plan/reshape.yaml`, to split a unit, merge two, or move one
  to a new place (a folder to its own repository, or back). Each is carried
  out by agents through pull requests, never by the operator writing code.
  Identity decides the mechanism **(call)**:
  - **Move keeps the Unit.** Its name, labels, bot, Crew, images, deploys
    and release line stay; only `spec.place` changes, which CEL allows
    only while `spec.reshape` names the round that asked for it. The
    operator makes the new place (a repository, or a folder by pull
    request), an issue on the unit has an agent copy the code there and
    remove it from the old place, and the Unit's `status.place` follows
    once both have merged. The tag prefix follows the path; the version
    line goes on.
  - **Split keeps the Unit for one part** and makes a new Unit for the
    other, which adopts its place once an issue on the old unit has moved
    that code there (the Container's adoption, moved to the Unit).
  - **Merge keeps one Unit** and deletes the other once an issue has
    moved its code in, the only deletion a round may make.
- **Who decides (call).** The Problem's autopilot gates a reshape: `Ask`
  (the default) puts it in `status.needsYou` with the planner's reason,
  `On` goes ahead, `Off` reshapes only when a prompt asks.

### Preferences

Preferences live in the CRDs, which are the truth, and reach the planner
as `model/preferences.yaml` in its workspace **(call: nothing thopus acts
on lives in a file anyone can push to)**.

- **Stated.** `spec.layout: monorepo | multirepo` on the Problem, default
  `monorepo` **(owner)**, typed because the planner must follow it: a plan
  whose new units' places break it fails the round. `spec.preferences` is
  a list of plain sentences the planner follows: stacks, "MVP first",
  test-first, pull request size **(call: only what thopus acts on is
  typed)**. The Project's `spec.preferences` and `spec.layout` are the
  namespace's defaults, used where a Problem sets none.
- **Learned (owner).** Each round the planner may propose preferences it
  inferred from what the person accepted, rejected and re-prompted, in
  `plan/preferences.yaml`, each with its evidence. They wait in
  `status.needsYou` whatever the autopilot. The person answers in a prompt,
  as for suggestions today; a yes adds the sentence to
  `status.learnedPreferences`, which the planner reads beside the stated
  ones, and the person may copy it into the spec to make it their own. A
  refused one is not proposed again for the same evidence. Learned
  preferences are sentences only; `layout` changes only when the person
  changes it.

### The UI

The Story area's System context and Containers diagrams are deleted. The
Problem page shows its units grouped by repository, their `uses`, and the
context as a graph whose nodes are its open kinds, with a unit's page
linking to the context that names it. It is built with the UI overhaul's
tokens and primitives (#484), after the overhaul lands; #493 is on hold
for it.

Built in step 7 (#505), with these choices:

- **The graph comes from the Problem's status (call: the UI reads only the
  resources).** The context lives in Git, which the UI never reads, so the
  Problem controller records its form in `status.context` when it merges a
  round: each file's kind, name, first 20 links and first 20 Units, never
  its text, the first 100 files by name, and `status.contextFiles` counts
  them all. Agents still read the files; the status is only what the UI
  draws. An API change, so this step refreshed the compatibility baseline.
- **Two tabs on the Problem page, not a new area (call).** *Units* and
  *Context* sit between Overview and Conditions; the Story area and its
  address go, and an old `area=story` link opens *Problems*, a project's
  objects without a page open its *Overview*.
- **Units by repository.** A panel per repository (`spec.place`, else the
  Unit's own name), the one holding the most units first; in it, the Unit at
  the root first, then by folder. Each Unit says its folder, type and phase,
  what it uses (another Problem's Unit said so), what of the Problem uses it,
  its Connectors, who works on it now (Active Sessions; nothing claimed when
  Sessions can't be read) and how many context files name it, which opens
  the Context tab on it. The Story's side panel of who's working went with
  the area: Overview and Work show the runs.
- **The graph's layout (call).** Columns, the Units first, then a block per
  kind, the kind with the most files first, small kinds stacked in one
  column; a column holds as many nodes as the Units' column, a third of the
  files, at least 4 and at most 8. Each block orders its nodes by the mean
  row of what they share an edge with before them, so links run short. A
  kind takes the next of six tones (the overhaul's accent, agent, human, ok,
  waiting and neutral pairs) in column order, so neighbouring kinds differ
  in both themes; a Unit is drawn neutral. A link is a solid edge, a Unit a
  file names without a link a dashed one.
- **Selecting a node** (a button; `node=` in the address, so a link opens
  it) lights its edges with their words and lists its links beside the graph
  on the full page, under it in the drawer. Words show only on the selected
  node's edges: drawn all at once they cover each other. The same context is
  a list under the graph, for a reader who doesn't see it.
- **A Unit's page** lists the context files that name it, each opening its
  node, and says which slice its agents read.

### Without a cluster

`model/model.yaml` holds the Problem and its Units, not C4 kinds;
`context/` and `slices/` are files in the project repository as they are
in a Problem's. `thopus plan` applies rounds the way the operator does, and
`thopus export` prints Problems and Units.

## Steps

Each step is a pull request that passes `make check` on its own, stacked on
the one before, and changes [docs/design.md](../../design.md) and the docs for
its part. Protected paths a step changes are named in its pull request.

| Step | Needs | Done when |
| --- | --- | --- |
| 1. Unit and Problem replace Container, SoftwareSystem and Brief; DataStore, Relationship and Person go | | the kinds are in the API with `kubebuilder create api`; every work kind names `unitRef`; template inputs are `{{ .Problem }}`, `{{ .Unit }}` and `{{ .Path }}`; every Unit is at a repository's root, as Containers were; the webshop and first-app samples, the no-cluster path and the UI's object pages are rewritten, and the Story area's diagrams give way to a plain list of Problems and their Units until step 7; no file outside `docs/plans/done/` and the changelog names a C4 kind |
| 2. Units share a repository (#270) | 1 | a Unit's `place` takes a path; units in one repository share a stack; later units scaffold by pull request; the repository layer, the fence by path, `unit/<name>` labels, path-prefixed tags and Git events by path work, tested at the Gitea tier; the webshop's Python units share one repository |
| 3. The open context | 1 | the planner writes `context/`, the operator checks its form and applies it, and a Task's context holds its unit's slice; a test shows a context kind thopus never saw reaching an agent |
| 4. Fit the setup to the problem | 3 | `PLANNER.md` starts lean; the stand-in planner turns the first-app idea into one unit and the webshop idea into several |
| 5. Reshape | 2, 3 | split, merge and move are planned, gated by the autopilot and carried out by issues and adoption; a test splits a one-unit webshop into two units without the operator writing code |
| 6. Preferences | 3 | stated preferences reach the planner, `layout` sets new units' places and a plan that breaks it fails, and a learned preference waits for a yes before it joins `status.learnedPreferences` |
| 7. The Problem page | 2, 3, and #484 | the Story area is gone, the Problem page shows units and context in both themes, the axe test is green, and #493 is closed |

Steps 2 and 3 can run in parallel after step 1; step 1 is the large one,
and its builder may split it further if each part stays green.

## How we know it worked

- The anti-goals hold: first-app needs no more objects than today, and a
  test fails if a work kind's controller imports or reads a Problem, a
  context file or a preference.
- The stand-in runs, at the tiers agents may run: a one-line idea becomes
  one unit; the webshop becomes several units, its Python ones in one
  repository; a one-unit webshop is reshaped into two.
- Done when, from [open-and-hosted.md](../open-and-hosted.md): the C4 kinds
  are gone from main, the webshop is built through the engine, and several
  units share a repository.

## Left to the builders

Field names beyond those above, the CEL rules, how each Git host's CI runs
a check by path, the reshape file's exact form, and the UI's graph layout.
