# thopus UI

A view of a thopus project, drawn live from the custom resources.
Milestone 6 in [the MVP plan](../docs/plans/done/mvp-v1.md): someone who has
never used kubectl can read the story in a browser. It reads everything and,
with actions off, changes only three things: it creates a Problem from an app
idea, adds a follow-up prompt to one ([docs/plans/done/brief.md](../docs/plans/done/brief.md)),
and pauses or resumes one or its running Tasks ([docs/plans/done/upgrade-in-place.md](../docs/plans/done/upgrade-in-place.md)).
With actions on it takes a few more (_Actions_ below). design.md's _The UI:
areas and object pages_ says what it shows and why.

**The shell** ([docs/plans/done/ui-shell.md](../docs/plans/done/ui-shell.md),
restyled after the Figma file in [docs/plans/done/ui-overhaul.md](../docs/plans/done/ui-overhaul.md)).
A sidebar holds the project switcher, _Search or jump_ (⌘K or Ctrl+K, or /
when not typing: any area, project or object the page watches, by kind, name
and namespace, and what the page can do there, in groups: Areas, Projects,
Objects and Actions; in a project's area it searches that project, and Tab
widens it to all; an action opens its form or the page that confirms it,
never writing itself) and the areas in groups: _Decisions_, with a count of what
waits, and _Overview_; _Build_: Loop, Apps; _Operate_: Health, Agents & models,
Cost & performance; and at the
bottom About, Settings and the version running. Its button at the foot folds
it to a rail of icons, remembered in this browser; below 768px it is a drawer
behind the top bar's menu button, and _Search or jump_ moves to the top bar.
The sticky top bar says where you are (the project, or _All projects_ for an
area across projects, then the area and an object's full page), shows a
_Demo data_ chip in demo mode (its popover says what that means and leaves
it), how fresh the page is, the area's action (_New app_ in the areas of
one project, opening the _Describe an app_ form in a modal) and the theme: System,
Light or Dark, kept in `localStorage` and applied as `data-theme` on `<html>`
before the first paint. _Settings_ (a modal) also sets the density
(`data-density`), how the sidebar opens and Advanced mode. The dialogs, the drawer, tabs,
menus and the palette are one set of primitives in
[src/components/ui/](src/components/ui/).

**Roles** (UI v2, step 1, #567; the plan is `docs/plans/ui-v2-roles.md`,
epic #566). At the top of the sidebar, under the project, a role switcher picks
_Idea owner_, _Approver_ or _Operator_ ([src/model/roles.ts](src/model/roles.ts)).
Each role has its own sidebar list and lands on its first place, its home,
mapped onto today's areas until the homes are built: the idea owner's _My apps_
(the Problems area, drawn as _My apps_ for that role, below), the approver's _Decisions_ (#569); the operator's _Health_,
_Agents & models_ and _Cost & performance_ are areas of their own (#571). About and Settings stay for all; the other areas
stay reachable by address and Search or jump, and the breadcrumb and the page's
title use the role's word for the place. The role is kept in `localStorage`
(`thopus.role`) and put on `<html>` as `data-role` before the first paint;
the first visit asks which role in a row above the area (_Not now_ keeps
today's areas and stops asking). Anyone picks any role (D6). **Advanced mode**,
_Settings_' last switch, per browser and open to anyone (`thopus.advanced`,
`data-advanced` on `<html>`, and `useAdvanced()` in
[src/lib/prefs.ts](src/lib/prefs.ts) for later steps), is where Kubernetes
shows: with it on, the operator's sidebar (and today's areas, before a role is
picked) gains _Advanced ▸ Kubernetes_ (`area=kubernetes`), the project's custom
resources by kind, each opening its object page; opened by address with it
off, the area says it is part of Advanced mode and turns it on. Search or jump
lists it only with Advanced on. **Words**: [src/model/words.ts](src/model/words.ts)
is one table from kind and field to the product's words (a Problem is an
_app_, a Unit a _part_, a Problem's open context _what thopus knows_, _Needs
you_ is _Decisions_); the shell uses it now, and every later step asks it
rather than naming a kind outside Advanced. **Kubernetes only in Advanced** (UI v2, step 6, #572):
with Advanced off, no page says a kind name without a word, a condition's type
or reason, a `spec.` or `status.` field, a namespace, a pod, a node, a Secret's
kind or a `kubectl` line. Object pages head with a name, a status sentence and
what to do; the lifecycle stepper and the conditions tab (_Resources_) are
Advanced's, and so are the pages of kinds without a word (a Standard, a
Compute, ...): a link to one opens a page that says what it is and turns
Advanced on. Sentences the operator writes read in the product's words through
`plain` in `words.ts` (`usePlain()` and `<Said>` in the components). The
_Problems_ area is _Apps_, and the top bar's action _New app_.
[test/words.e2e.mjs](test/words.e2e.mjs) walks every area and object page of
the demo, each tab and fold, in each role with Advanced off, and fails on any
of those words.

**The idea owner's home** (UI v2, step 4, #570). With the Idea owner role, the
Problems area is _My apps_ ([src/components/MyApps.tsx](src/components/MyApps.tsx)):
a card per app with its status sentence, what it does now, what that means and
what comes next, from [src/model/story.ts](src/model/story.ts); the decision of
its app that waits on the owner first, from the one list of decisions; and one
cost line (what its planning and its work's agent runs cost so far). Its one
primary action is _New idea_, the _Describe an app_ form; the top bar then has
no _New app_. With Advanced off, a Problem's page is its **app page**
([src/components/objects/AppPage.tsx](src/components/objects/AppPage.tsx)):
the head says the sentence, the next step and the cost, with _Pause_ or
_Resume_; the first tab, _Story_, pins the next decision (the planner's question
first, answered right there; a request with Accept and Decline when actions are
on; else a link to where it is decided, with _All N decisions_) above one
prompt field that answers the planner and asks for a change alike, then the
story so far: its rounds in words and the idea. Six controls at most on that
tab. _Parts of your app_ (`otab=units`), _What thopus knows_ (`otab=context`)
and _Settings_ (autopilot, parallel and publishing) are tabs of their own. The
app page takes a `shipped` slot between what waits and the story so far, for
_Shipped_ (#573). The breadcrumb and the drawer say _App_ (and _Part_) where
they said _Problem_ (and _Unit_). With Advanced on, the Problem's full page
shows instead.

**The idea owner's home** (UI v2, step 4, #570). With the Idea owner role, the
Problems area is _My apps_ ([src/components/MyApps.tsx](src/components/MyApps.tsx)):
a card per app with its status sentence, what it does now, what that means and
what comes next, from [src/model/story.ts](src/model/story.ts); the decision of
its app that waits on the owner first, from the one list of decisions; and one
cost line (what its planning and its work's agent runs cost so far). Its one
primary action is _New idea_, the _Describe an app_ form; the top bar then has
no _New problem_. With Advanced off, a Problem's page is its **app page**
([src/components/objects/AppPage.tsx](src/components/objects/AppPage.tsx)):
the head says the sentence, the next step and the cost, with _Pause_ or
_Resume_; the first tab, _Story_, pins the next decision (the planner's question
first, answered right there; a request with Accept and Decline when actions are
on; else a link to where it is decided, with _All N decisions_) above one
prompt field that answers the planner and asks for a change alike, then the
story so far: its rounds in words and the idea. Six controls at most on that
tab. _Parts of your app_ (`otab=units`), _What thopus knows_ (`otab=context`)
and _Settings_ (autopilot, parallel and publishing) are tabs of their own. The
app page takes a `shipped` slot between what waits and the story so far, for
_Shipped_ (#573). The breadcrumb and the drawer say _App_ (and _Part_) where
they said _Problem_ (and _Unit_). With Advanced on, the Problem's full page
shows instead.

**Search or jump by role** (UI v2, step 9, #575). With a role chosen, the
palette lists _Places_: the role's own places first, then every other role's,
then today's areas no place opens (Overview, Loop, About); a place is
also found by its area's old name (_needs_ finds _Decisions_, _work_ finds _Agents & models_). Its groups
come in the role's order (the idea owner's apps and parts, the approver's
actions and what waits on a person, the operator's crews, agents and tasks;
the projects last), and among the entries a query finds, the role's own win a
tie of kind of match ([src/model/search.ts](src/model/search.ts)). Outside
Advanced an object is named in `words.ts`'s words (_App checkout_, _Part
orders-api_) and a kind without a word (a Standard, a Compute, ...) is not
found; with Advanced on, kinds and the Kubernetes area are. Every entry lands
on a page the navigation also reaches (D4); answering a question in words is
a later plan (decision 12).

Each area fits its summary on a wide screen, in a grid of two or three
columns that falls to one on a phone; what is more sits in a tab, a fold or
the drawer. An area's tab, and the stage the Loop shows, are the address's
`tab=`, changed without a history entry so Back still closes the drawer; an
object page's tab is `otab=`. What folds (a Decisions group) is remembered in
this browser.

Without a role the page opens on _Decisions_ when it has items, else on the project's
_Overview_ ([docs/plans/done/ui-overhaul.md](../docs/plans/done/ui-overhaul.md), wave 5,
#495):

- **Decisions**, the approver's home (UI v2, step 3, #569;
  [src/components/Decisions.tsx](src/components/Decisions.tsx) and
  [src/model/decisionView.ts](src/model/decisionView.ts)), which replaced
  _Needs you_ (`area=needs` opens it), across all projects, as a queue and a
  pane. The queue is grouped per app (each group folds, remembered in this
  browser), with a chip per kind of decision (Questions, Specs, Held changes,
  Deploys, Suggestions, Failed issues, Preferences, Reshapes, Requests, Other
  questions, To fix) and its count to show only those: what waits on a
  person, read only from status, one row per decision in
  [src/model/decisions.ts](src/model/decisions.ts) (#568), the list the
  Overview strip, the Loop and a Problem card count too: a
  Problem's question and each entry of its `status.needsYou` (a failed
  issue, a learned preference, a reshape, a request), its reviewer
  suggestions (and failed issues with autopilot Off), a Task whose spec or
  change waits for a person's approval, a Unit that failed to scaffold or
  whose Standard update pull request waits, one whose Standard waits to come
  into the repository it adopted (or whose Standard is missing, unpinned, has no
  template at its path or fails to render), or one whose deploy waits for a
  person's approval, failed or runs degraded (with the `kubectl patch` line
  that approves the version waiting), a Task blocked or failed (until a
  newer Task or a round answers it), a Crew that left a release to a person or
  whose release run failed. A row says what waits in product words and since
  when, with a chip of its kind (_Production_ for a production deploy, whose
  row and pane carry an error bar). The pane beside it (a region named
  _Decide:_ and the title) shows the evidence the resources hold (fields,
  lists such as a spec's acceptance criteria, links out), then **one primary
  action** named for what it does and at most one secondary, which link to
  where it is done today (the Git host's pull request, or the page in the UI
  where a prompt or, with actions on, a button does it), and says so in
  words. With actions on and a person signed in with OIDC, a spec or a held
  change is decided in place (#574): _Approve spec_ or _Approve change_
  writes their approval of the commit it waits at, _Ask for changes_ opens a
  box for their words, both as them ([src/k8s/tasks.ts](src/k8s/tasks.ts));
  with OIDC and nobody signed in the pane links to the Git host and asks
  them to sign in. The Standard's files left out
  keep their take and keep buttons with actions on. Advanced mode adds the
  resource, the condition's reason and message and the `kubectl` line to
  copy; without it none shows. Rows hold no buttons. ↑/↓ or j/k move the
  selection (the address's `tab=`), which a screen reader hears, and Enter
  opens the decision's page; below 1024px, a phone included, a row opens the
  pane as a page of its own, which Back or _All decisions_ leaves. With
  nothing waiting it says _Nothing waits on you_, how much work runs, and
  offers _See the work in progress_ and _New app_.
- **Overview** of one project, after Figma's 02 Dashboard: _How <project> is
  doing_, then, first and full width, _Waiting on you_: what in the project
  waits on a person, the oldest four as a strip (each with its look from Needs
  you and its age, opening its page over _Decisions_), the rest counted, and
  _Open Decisions_; with nothing waiting it says so. Then Work's headline
  numbers as Metric cards for the project's Tasks (its _Agent slots_ card
  counts the project's running Tasks against the factory's limit); _The loop,
  now_, the Loop's rail with each phase a column of short stage rows, a stage
  opening the Loop on it; _Agent slots_, a meter of the slots busy across the
  factory (every project shares them) with the project's Tasks waiting for
  one and the longest wait, linking to Factory; and _Runs_, the project's
  Tasks holding a slot (the one longest in its stage first) or waiting for
  one, each a row with its name, what it works on, its status and how long,
  opening its page ([src/model/overview.ts](src/model/overview.ts)). Read
  only, and as things are now: no 7, 30 or 90 days, as the resources keep no
  history.
- **Loop** of one project: its software-development cycle drawn from the
  resources alone ([src/model/loop.ts](src/model/loop.ts)), read only. A rail
  of ten stage tiles in three phases, _Plan_, _Build_ and _Ship_
  ([src/model/loopRail.ts](src/model/loopRail.ts)), each with its count, the
  way back from Monitor to Idea as a caption under it, and below it the items
  of the stage a tile selects (`tab=`; it opens on the first review that waits
  on a person and has items, else the first stage with any), linked to their
  object pages or out to the Git host; an item at a person's stage has a
  _Review_ button that opens its page over _Decisions_. Where the rail does
  not fit it scrolls a phase at a time, its right edge fading; a narrow one
  stacks the phases; on a phone a row of chips, one per stage, stands in for
  it. The stages: _Idea or bug_ (Problems Pending or
  Planning), _Triage_, _Spec_ (Tasks by `spec.kind` and phase), _Reviewing the
  spec_ (a Spec Task `AwaitingApproval`; person), _Implement_, _Reviewing the
  code_, _Verify_ (Implement Tasks by phase), _Reviewing the product_ (deploys
  waiting for approval, the same logic as _Decisions_; person), _Ship_ (Crews
  whose release run is Waiting or Running, deploys on their way) and _Monitor_
  (degraded or failed deploys with the bug the monitor filed, and how many are
  healthy). The two stages that wait on a person are drawn with a person's
  icon and a dashed border; a stage with a failing deploy is drawn red.
- **Apps** (once _Problems_) of one project, a grid of cards: a _Describe an app_ card whose _New app_ opens the form that creates a Problem
  (the idea in a composer with its autopilot mode and _Create problem_, ⌘↵ or
  Ctrl+↵ sending it; a name suggested from the idea; optionally how many issues
  each of its crews works on at once; and beside them _How it will run_, the
  stages a Problem goes through, the person's drawn dashed), and a card per
  Problem with its name, phase, idea, what it waits for, its round and cost and
  its latest round in a line, which opens the Problem's page in the drawer.
  The page ([docs/plans/done/ui-overhaul.md](../docs/plans/done/ui-overhaul.md), wave 3,
  #489) says its round, cost and autopilot under its name and has one _Pause_
  menu whose items say what each stops: _Pause_ sets `spec.paused` (running
  Tasks finish), _Pause runs_ sets `spec.pauseRuns` with it. While paused, a
  banner under the head shows its `Paused` condition (which Tasks still run,
  or that nothing does) with _Resume_ (unsetting `spec.pauseRuns` too when its
  runs are paused) and _Pause runs_ or _Resume runs_. Overview is two columns
  on a wide page, one in the drawer and on a phone. The main one: the
  planner's question as a callout with the prompt field to answer it (a
  Primary _Answer_, off until there is text), what else needs you, its rounds
  as a timeline, newest first, the planner's latest choices, its issues, each
  app's releases (on or off, the latest tag linking to its Gitea release, and
  where it was published, linking to the GitHub release, and how many issues
  its crew works on at once) and its requests, the prompt field to steer it
  while nothing is asked, what it is and its settings. The side one: what it
  made (each Unit with its phase), its prompts (those not yet planned marked
  _next round_) and its repository and cost. Its tabs are Overview, Units,
  Context, Conditions, Rounds and Related
  ([docs/plans/done/ontology.md](../docs/plans/done/ontology.md), _The UI_,
  #505; they replaced the Story area). _Units_ groups its Units by the
  repository they live in ([src/model/units.ts](src/model/units.ts)), each with
  its folder, display name, name, type and phase, the Units it uses and that
  use it, its Connectors (one added after the scaffold marked so), its Active
  Sessions and how many context files name it, which opens _Context_ on it.
  _Context_ draws its open context as a graph from `status.context`
  ([src/model/contextGraph.ts](src/model/contextGraph.ts)): a node per context
  file, in its kind's tone whatever word the kind is, and per Unit the files
  name or link to, in columns, the Units first; a solid edge per link and a
  dashed one per Unit a file names. A node is a button: selecting it (`node=`
  in the address) lights its edges with their words and lists its links
  beside the graph, under it in the drawer; a Unit's opens its page, whose
  _The context that names it_ links back. Under the graph, the same context
  as a list. The forms check none of the CRD's rules:
  submit is enabled for any non-empty input, and the API server's message
  shows as is when it refuses. Only shown in a namespace with a Project.
- **Health** (the operator's home, #571), across all projects: a sentence
  first ("4 things are stuck. 2 agents are working, no slot is free; 1 waits
  for one."), then each stuck thing with its one fix in words, worst first:
  a refused credential (an agent's model key, a release's token), capacity (a
  machine not ready, short of memory or disk, an API stall, a long queue for
  the slots), the Git host, the CI runners, a failed or degraded deploy, an
  agent whose model is unavailable, any other part of the factory down or
  restarting ([src/model/operatorHealth.ts](src/model/operatorHealth.ts));
  then everything healthy in one line; the agent slots, drawn once with one
  number ("2 of 3 in use") and who works and waits; and, folded, the last
  hour as Metric cards (CPU and memory of all machines together and of the
  fullest, the API server's response), each chart the server's own samples,
  or words saying why there are none. With Advanced mode on, each item adds
  what the cluster said, and the fold adds each node's usage and a card per
  component with its pods; without it no node, pod or namespace is named.
- **Agents & models**: a sentence (how many agents in how many crews run how
  many models, and how many work now), then tabs: _Agents_ (each agent's
  model, program, crews and runs now), _Crews_ (each with its agents, the
  Task it works on and its ready and waiting issues), _Work in progress_ (the
  board: Tasks by stage, each with its timeline) and _Releases_ (each Crew's
  last release with its runs, then a column per deploy target its Unit ships
  to). Each Task, Agent and Crew opens its page.
- **Cost & performance**: a sentence (what merged, the median lead time,
  what the agent runs used in tokens and dollars), then how well it works,
  where the time goes across Tasks, what the runs used by harness, model and
  approach, and _Context per role_ ([docs/plans/done/harness-choice.md](../docs/plans/done/harness-choice.md), step 10).
- **About**: the versions running, and links to the running release's design
  and release notes, and to the repository.

**Object pages.** Problem, Unit, Crew, Task, Project, Session, Standard, Compute, Deployment, Bundle, Domain,
GitProvider, DeployTarget, Benchmark, TestEnvironment and Agent each have
a page, which opens in a drawer over the area it was opened from (Esc, × or
Back closes it; _Open full page_ adds `full=1` for the page at full width), with the same header
([src/components/ObjectHeader.tsx](src/components/ObjectHeader.tsx)): kind,
name and a breadcrumb to what it belongs to; the kind's lifecycle as a stepper
([src/model/lifecycle.ts](src/model/lifecycle.ts)), side exits such as Failed
or Blocked off the path; what a person does now, as an action the UI takes or
the exact next step (a link, or a `kubectl` line with a copy button). Its
sections follow as tabs, as the kind has them (`otab=`; another object opens
on its first): _Overview_ (the kind's own sections), _Status_ (conditions),
_Activity_ (timeline, rounds and runs) and _Related_ (children and links out).
The Task page adds its rounds,
checks, review and agent runs (each with its approach, and its context: its
first turn and about how much of it was the harness's own), and the test environments its run holds a lease
of, those its runs leased, and why its run waits for one; the Crew page its slots, Tasks, routes by label, schedules, the schedules its Standard proposes and last release;
the Agent page its harness, approach, model,
image and limits, the Tasks it runs and its runs' first turns by role; the
Benchmark page each variant's quality, minutes, cost and tokens with their
95% intervals and a table per role of first turn, overhead and tokens;
the Unit page, for a Unit with a Standard, when CI runs its full
check (`spec.checks`), what its repository runs now and `ChecksApplied` when
False, with a choice that sets it when actions are on; and where it ships:
each `spec.deploy` entry's target, the version running and wanted, phase,
health and URL, and for a version waiting for approval the `kubectl patch`
line, or with actions on an Approve button. The DeployTarget page shows its
tool and where (the `github` repository or the `gitlab` project), tier, approval, `Ready` and the
Units that ship to it, and of its credentials the Secret's name only; the
Project page lists its DeployTargets. The Project page also lists its
TestEnvironments ([docs/plans/done/test-environments.md](../docs/plans/done/test-environments.md)),
each with `Ready`, its live leases against `limits.maxLeases` and who holds
each (a Task, or the CI runner a remote machine runs one job for), today's
spend against `limits.budgetUSDPerDay`, how long a lease lasts, a remote
member's `CredentialsValid` and `CI` in words when they are False, and a
`deviceFarm` member's test runs (`status.testRuns`: result or state, Task,
outcome); a TestEnvironment's page adds what it has (a `local` member's
image, devices, runtime class, placement and resources; an `aws` member's
region, account, instance type, AMI, subnet and an EC2 Mac's
`mac.keepHostHours`; a `deviceFarm` member's project and device pool), of a
remote member's credentials the Secret's name only, its test runs, its CI
(a local pool, an `aws` member's machine per job and its `CI` condition) and
how a run uses it (`env/<name>`, `thopus-env run <name> -- ...`, or
`thopus-env test <name> ...` for Device Farm).

**Versions.** The foot of the sidebar shows the UI's version (stamped by its
build, `dev` otherwise) beside a dot: _in sync_ when the operator's (from
Project status, `status.factory`) is the same, both when they differ, with a
warning. Its tooltip and screen readers get the whole line, the chart's and the
CRD API version too; _About_ lists them all, with what the page reads and the
writes it can make.

Everything updates as the resources change: the browser lists each kind, then
watches it. The area on screen and the object open over it watch their kinds;
the work of every project (Tasks, Crews, Units, Sessions, Agents, Problems)
is watched on every area, for the Decisions count and search.

## Run it

From the repository root, with the Kind cluster from `make cluster` running:

| Command           | What it does                                                                                                          |
| ----------------- | --------------------------------------------------------------------------------------------------------------------- |
| `make ui-dev`     | Vite dev server with live reload on <http://localhost:5173>, reading the cluster through a `kubectl proxy` it starts. |
| `make ui-serve`   | Builds `dist/` and serves it with `server.mjs` on <http://localhost:8080>, also through a `kubectl proxy`.            |
| `make ui`         | Builds the image `thopus/ui:dev`, loads it into Kind, applies [config/ui](../config/ui) and waits for the rollout.    |
| `make ui-forward` | Forwards the in-cluster UI to <http://localhost:8080>.                                                                |
| `make ui-test`    | Typecheck, lint and all tests.                                                                                        |

Without make: `npm ci`, then `kubectl proxy --port 8001` in one terminal and
`npm run dev` in another.

**Demo mode:** add `?demo=1` to the address (for example
<http://localhost:5173/?demo=1>) to see a built-in version of the webshop story
with every state: units Pending, Scaffolding, Ready and Failed, agent and
human Sessions, a Stale one, a Connector added after scaffolding, and Crews
working on issues, paused and waiting for their Unit; and Problems Planned,
needing input and Planning, and one written by hand. A Problem created or a prompt added there stays in the
page's memory, and one the CRD would refuse is refused there too, by the limits
in `src/demo/limits.ts` that a test checks against `config/crd/bases/`. It
needs no cluster and is clearly labelled as demo data.

**The address** says what is on screen, so any page can be bookmarked or
shared and Back works: `area=needs|overview|loop|problems|work|factory|about`; an
object's page, `ns=<namespace>&kind=<Kind>&name=<name>`, its tab `otab=`, and
on a Problem's Context tab the node selected, `node=unit:<name>` or
`node=file:<name>`; and for a project's areas `project=<namespace>`.
`?demo=1&area=agents&tab=work` shows the work in progress with every state.
The Factory and Work areas' addresses open the homes that replaced them
(#571): `area=factory` is Health, `area=work&tab=time` Cost & performance,
and Work's other tabs Agents & models'. Links from before the areas still
work: `view=factory` opens the work in progress (with
`task=<namespace>/<name>`, that Task's page), and `view=`, `system=` or `project=` alone, and `area=story`,
open Problems (the Story area and its system context and container views are
gone: a Problem's page shows its units and context); the page rewrites the
address to the area's.

## Read-only but for three writes

The UI enforces nothing; the rules live in the CRDs and the operator. It reads
every thopus kind and writes only three things: it creates a Problem, it
appends a prompt to one, and it pauses or resumes one or its running Tasks.
Three layers keep it that way:

1. The browser sends GET requests to `/k8s/...` and `/k8s-watch`, plus the three
   writes ([src/k8s/problems.ts](src/k8s/problems.ts)).
2. [server.mjs](server.mjs) passes on only GET under `/apis/factory.thopus.io/`,
   and these writes:
   - `POST .../namespaces/<ns>/problems`, `Content-Type: application/json`: a
     Problem, only into a namespace that holds a Project. Only its `name` (or
     `generateName`) and `spec` go upstream: no labels, annotations or owners.
   - `PATCH .../namespaces/<ns>/problems/<name>`, `Content-Type:
application/json-patch+json`: a patch whose one operation is `add` at
     `/spec/prompts/-`. When the Problem has no prompts yet, the server sends the
     equivalent `add /spec/prompts`, guarded by a `test` of the
     resourceVersion it read; a Problem that changed in between is answered
     with `409 Conflict`, and the same request again goes through.
   - the same `PATCH`, an `add` of `true` or `false` at `/spec/paused`, at
     `/spec/pauseRuns`, or both in one patch: pause or resume a Problem or its
     running Tasks. The page sends both when it pauses the running Tasks, as the
     CRD takes `pauseRuns` only with `paused`, and when it resumes a Problem whose
     running Tasks are paused.

   A write whose `Origin` names another host is refused. Everything else is
   answered with 405 (other methods), 403 (other paths or bodies) or 415
   (another content type). It drops the browser's own headers (cookies,
   `Authorization`, impersonation) and adds its own credentials. Whether a
   Problem or prompt is valid (lengths, names, append-only prompts) is the CRD's
   to say; the page shows its answer.

3. In the cluster, the ServiceAccount's reader ClusterRole allows only `get`,
   `list` and `watch` on the `factory.thopus.io` resources (Problems included), plus
   `get` and `list` on nodes and their `metrics.k8s.io` figures for the health
   summary below, cluster-wide. Pods and theirs it may read only where the
   factory runs: a RoleBinding in each component's namespace, and one the
   operator makes in each project namespace (`--ui-service-account`). A separate ClusterRole, `thopus-ui-problem-writer`, grants only
   `create` and `patch` on `problems`. No Secrets, no other writes.

### Actions: `ui.actions.enabled`

With the chart's `ui.actions.enabled` (off by default; design.md, _UI
actions_), the server's action table (`ACTIONS` in [server.mjs](server.mjs))
takes more writes, each one method, path, content type and body shape:

| Kind      | Request              | Fields                                                                                                                                                                                                                                                                                                                                                                                                            |
| --------- | -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Problem   | `POST`, JSON         | a new Problem, as above                                                                                                                                                                                                                                                                                                                                                                                           |
| Problem   | `PATCH`, JSON patch  | `add` at `/spec/prompts/-` alone, as above; or `add` of any of `/spec/paused`, `/spec/pauseRuns`, `/spec/autopilot`, `/spec/parallel`, `/spec/releases`; `/spec/releases` only after a `test` of `/metadata/resourceVersion`, and a Problem changed since that version is refused with `409 Conflict`                                                                                                             |
| Problem   | `PATCH`, JSON patch  | a `test` of one whole `/spec/requestSources/N` entry as the page read it (the server compares it with the stored Problem, and a `409 Conflict` answers a stale page), then `add` or `remove` of that entry's `accepted` and `declined` alone: a list of 1 to 200 different positive integers; no other field, no entry added, removed or moved                                                                    |
| Crew      | `PATCH`, JSON patch  | `add` of any of `/spec/paused`, `/spec/pauseRuns`, `/spec/parallel`, `/spec/tagReleases`, `/spec/prepareReleases`, `/spec/publishReleases` (or `remove` of it), `/spec/publishReleases` only after a `test` of `/metadata/resourceVersion`, and a Crew changed since that version is refused with `409 Conflict`                                                                                                  |
| Crew      | `PATCH`, merge patch | one annotation alone: `factory.thopus.io/rerun-release`, or `factory.thopus.io/run-schedule`                                                                                                                                                                                                                                                                                                                      |
| Crew      | `PATCH`, JSON patch  | one `add` at `/spec/schedules/-` alone, of an object of `name`, `cron`, `timeZone` and `goal`, each a string: a Standard's proposal, taken. For a Crew with no schedules the server sends `add` of the list instead, after a `test` of the `resourceVersion` it read, and answers a Crew that changed in between with `409 Conflict`: the same request again goes through. No schedule is set, changed or removed |
| Unit      | `PATCH`, merge patch | one annotation alone: `factory.thopus.io/retry`, or the answer to its Standard's bump, `factory.thopus.io/standard-take` or `factory.thopus.io/standard-keep`                                                                                                                                                                                                                                                     |
| Unit      | `PATCH`, JSON patch  | `add` at `/spec/checks`                                                                                                                                                                                                                                                                                                                                                                                           |
| Unit      | `PATCH`, JSON patch  | the approval of a deploy: a `test` of `/spec/deploy/N/target` (a string), optionally a `test` of `/spec/deploy/N/approved` as it was, then its one write, `add` of a string at `/spec/deploy/N/approved`, the same N; the tests refuse a list reordered since the page read it, and an approval made since                                                                                                        |
| Task      | `POST`, JSON         | `spec.kind: Implement` with `unitRef`, `agentRef`, `reviewerRef`, `goal`; only its name and spec go upstream                                                                                                                                                                                                                                                                                                      |
| Benchmark | `POST`, JSON         | only `unitRef`, `base` (40 lowercase hex: a commit, never a branch), `goals` (each exactly a `goal` string or an `issue` integer), `variants` (each a `name`, an `implementerRef` and an optional `reviewerRef` and `verifierRef`, each exactly `{ name }`), `repetitions` and `parallel` (integers) and `budgetUSD` (an integer, required); only its name and spec go upstream                                   |
| Standard  | `PATCH`, JSON patch  | `add` at `/spec/template/ref`                                                                                                                                                                                                                                                                                                                                                                                     |

The server checks each body's shape and the JSON type of each value, not the
values: limits and enums are the CRD's, and the API server's refusal comes
back as-is. The chart sets `UI_ACTIONS` from the values:

- over port-forward (`ui.allowedHosts` empty), `service-account`: the UI's
  ServiceAccount makes the writes, bound to ClusterRole
  `thopus-ui-actions` (`create` on problems, tasks and benchmarks, `patch` on problems,
  crews, units and standards) in place of the problem writer;
- with `ui.auth.oidc`, `oidc`: each write is made as the person signed in
  (below), and the ServiceAccount has no write binding, only `impersonate`
  on users and groups; `ui.auth.oidc.actionGroups` binds
  `thopus-ui-actions` to those groups, prefixed;
- with `ui.allowedHosts` and no `ui.auth.oidc`, the chart refuses to render.

`GET /ui/session` tells the page whether actions are on, the mode (`off`,
`service-account` or `oidc`), who is signed in and the writes the table takes;
never a token. With `oidc` it also names `/ui/login` and `/ui/logout`. `UI_ACTIONS` unset is off, as with `npm run dev`; set it to
`service-account` to try the actions against a `kubectl proxy`.

### Sign-in: `ui.auth.oidc`

With `UI_ACTIONS=oidc`, [oidc.mjs](oidc.mjs) signs a person in at the issuer
the chart names (`OIDC_*` from `ui.auth.oidc`), with only Node's standard
library:

- `GET /ui/login?return=/path` reads the issuer's discovery and sends the
  browser there: an authorization code with PKCE (`S256`), a `state` and a
  `nonce`. The sign-in in flight (`state`, `nonce`, PKCE verifier, the path
  to return to) lives only in its own short-lived `__Host-c4ui_login_<id>`
  cookie, named by its `state` and sealed (AES-256-GCM) with a key the process
  makes at start. The server keeps nothing for it, so no flood of sign-ins can
  push one out, and two tabs signing in at once each keep their own (a browser
  keeps its newest five, and the return path is printable ASCII under 512
  characters or `/`, so their cookies stay a few kilobytes); a restart ends the
  sign-ins in flight;
- `GET /ui/callback` exchanges the code (client secret by HTTP Basic), checks
  the ID token with `node:crypto` against the issuer's JWKS (RS256 or ES256;
  `iss`, `aud`, `azp`, `exp`, `nbf`, `nonce`; ES256 on P-256 only), and requires `email_verified`
  when the username claim is `email`. The person is then `usernamePrefix` +
  that claim and `groupsPrefix` + each group, never a `system:` name; the
  session holds only those and the token's expiry, in memory, behind
  `__Host-c4ui_session` (`HttpOnly`, `Secure`, `SameSite=Lax`). A restart, or the
  ID token's expiry, signs everyone out;
- `POST /ui/logout` ends the session.

Every write then carries `Impersonate-User` and `Impersonate-Group` (one
header per group) with the UI's own credentials; reads, the ones a write makes
first included, carry none. A write with no session answers 401, "Sign in to
act".

The page asks `GET /ui/session` once: with `oidc` its top bar shows a **Sign
in** link to `/ui/login` (returning to the page) while nobody is signed in,
else who it acts as and **Sign out**; a write refused with 401 shows the same
link under its message.

### The factory's health

`GET /factory/health` is answered by [health.mjs](health.mjs), not proxied: the
server lists nodes, the pods of the components' and the Projects' namespaces,
and metrics-server's figures itself and sends only a
summary (component states, restarts, CPU and memory, agent slots and sandboxes,
the last hour), never a pod spec. It samples every 15 seconds in the background
(`FACTORY_SAMPLE_SECONDS`; 0 turns it off) and keeps an hour in memory, timing
its own API calls as the API server's response time. Components are found by
namespace and labels; `FACTORY_COMPONENTS` (a JSON list of `{key, name,
namespace, selector, optional}`) replaces the built-in list. Without
metrics-server (`make metrics-server`) the view shows states but no figures.

A sample's CPU and memory are the cluster's: every node's usage added up, with
what those nodes could allocate together at that moment, and the fullest
node's name and its share of its own CPU and of its own memory. A node
metrics-server has no figures for is in none of them, nor is a node that
reports nothing to allocate. The last hour's CPU and memory charts draw
shares, 0 to 100%, each point against its own sample, so a node that joined
or left since moves no earlier point; a sample with nothing to draw against
breaks the line. Their lines:

- **nodes**: the nodes' usage together over what they could allocate together.
- **fullest node**: the fullest node's share of itself, so one full node among
  idle ones shows as full. After the figures of now the summary gives the
  hour's peak, as in "· peak worker-b 95%": the node that was fullest at any
  moment within the hour, and how full it was then, not how full it is now. Of
  two equally full, in one sample or at different moments of the hour, it is
  the first by name. The line is dashed, in the chart and in the legend. Where
  it would lie on **nodes** for the whole hour, as it does on one node, the
  chart draws one line.
- **CI** and **agents** (CPU only): what the runner's pods and the agent
  sandboxes used on whichever node, over the same sample's allocatable.

`server.mjs` has no dependencies. Its upstream is `K8S_API` if set (for example
`http://127.0.0.1:8001` for a `kubectl proxy`), otherwise the in-cluster API with
the Pod's ServiceAccount token and CA. It listens on `PORT` (default 8080) and
answers `/healthz`. It answers nothing else unless the request's `Host` is
`localhost`, `127.0.0.1`, `[::1]` or a name in `UI_ALLOWED_HOSTS` (comma-separated,
for an Ingress; the chart's `ui.allowedHosts`): a page on another site that
rebinds its name to this address (DNS rebinding) sends a matching `Origin`, but
its own name in `Host`, and gets 421. The Vite dev server mounts the same handler, so `npm run dev`
behaves the same way.

`GIT_PUBLIC_URLS` (the chart sets it from `gitea.externalURL`, #121) holds
comma-separated `in-cluster=public` pairs of `scheme://host[:port]`, such as
`http://gitea.gitea.svc.cluster.local:3000=https://git.example.com`. `GET
ui/session` lists them as `gitLinks`, and the page shows every address in an
object's `status` that starts with an in-cluster one at the public one
(`src/lib/gitLinks.ts`): repositories, issues and pull requests open from any
machine instead of through a port-forward.

### One connection for all watches

A page watches about a dozen kinds, and browsers open at most six HTTP/1.1
connections per host: with one request per watch, some watches would wait
forever and those kinds would silently stop updating. So the watchers share a
`WatchMux` ([src/k8s/mux.ts](src/k8s/mux.ts)): watches started together go out
as one `GET /k8s-watch?w=<path>&rv=<resourceVersion>&...`, for which `server.mjs`
opens the individual watches upstream and streams their events back over one
response, each line tagged with its watch. Listing, resourceVersions,
reconnecting with backoff and relisting on 410 Gone stay in the browser, per
kind ([src/k8s/watch.ts](src/k8s/watch.ts)). `/k8s/<path>?watch=1` still works for
a single watch.

## Code

```
server.mjs              static files + gateway to the Kubernetes API (/k8s, /k8s-watch): GETs and the action table's writes
health.mjs              the factory's health summary and last hour (/factory/health)
src/k8s/types.ts        the CRD shapes, mirroring api/v1beta1
src/k8s/watch.ts        list-then-watch: NDJSON events, reconnect with backoff, relist on 410
src/k8s/mux.ts          many watches over one connection
src/k8s/sources.ts      one watcher per kind, combined into a story snapshot
src/k8s/health.ts       polls /factory/health while an operator home or Overview is open
src/k8s/problems.ts       the three writes: create a Problem, add a prompt, pause or resume it or its running Tasks; a name from the idea
src/model/units.ts      a Problem's Units by repository, what each uses, and who works on each
src/model/contextGraph.ts  a Problem's open context as a graph, laid out in columns
src/model/describe.ts   plain-language wording for phases, conditions and times
src/model/factory.ts    the work: stages, timelines, stats, the board and the agent slots
src/model/operatorHealth.ts  the operator's homes: Health's sentence, stuck list and healthy line, the slots' one number, the agents' and cost sentences
src/model/decisions.ts  the one list of what waits on a person, from status, in product words
src/model/decisionView.ts  Decisions' view: one primary action per kind, where it is done, groups by app
src/model/needs.ts      the Overview strip's items: a view of decisions.ts
src/model/lifecycle.ts  each kind's lifecycle and next step, for the object pages
src/model/problem.ts      a Problem for display: phase, what it waits for, planned and waiting prompts
src/model/deploys.ts    a DeployTarget's member, tier, approval and Ready; a Unit's deploys and the approve patch
src/model/testenvs.ts   a TestEnvironment's member, Ready, CredentialsValid, CI, leases against its limits, spend against its budget, test runs; a Task's leases
src/demo/               the demo fixture; in demo mode the Problem writes stay in memory,
                        refused by the CRD's limits (limits.ts) as the API server would
src/components/         the shell (Shell.tsx), the areas; problems/ the Problem page's parts;
                        objects/ holds the object pages, ObjectHeader.tsx their header
```

Everything under `src/k8s` and `src/model` is plain TypeScript without React, so
it is tested directly.

## Tests

```
npm test            # vitest (src/**/*.test.ts), then node --test for the server and the ANSI converter
npm run test:e2e    # builds, then drives Chromium against server.mjs and a fake API: live updates, 410 recovery
npm run typecheck   # tsc -b
npm run lint        # eslint
npm run format      # prettier
npm run check       # typecheck, lint, format check and npm test
```

`test:e2e` needs Chromium (see below) but no cluster: the fake API pushes watch
events and the test checks that the page follows. The UI workflow runs it after
`npm run check`; `make check` (`make ui-test`) doesn't, so run it for a change to
the pages, the demo fixture or `server.mjs`, and for an update of the packages
(a newer axe-core brings new accessibility rules, #109).

## Screenshots

Three scripts, used for the whole project's evidence in `docs/screenshots/`. They
need Chromium once: `npx playwright install chromium-headless-shell`.

Chromium also needs a few system libraries a minimal Linux lacks (libnspr4,
libnss3, libasound2). `sudo npx playwright install-deps chromium` installs them;
without root (a headless agent), the scripts fetch them themselves: on the first
launch that fails for a missing library, `scripts/browser.mjs` downloads the
packages with `apt-get download`, unpacks them into
`$XDG_CACHE_HOME/thopus/chromium-libs` (`.dev/cache/` in the project shell) and
launches again with `LD_LIBRARY_PATH` set. Where it can't (no `apt-get`, or a
library it doesn't know), it exits saying which libraries are missing and the
command that installs them.

### A web page: `scripts/screenshot.mjs`

```
node scripts/screenshot.mjs <url> <out.png> [--width 1440] [--height 900] [--full]
    [--wait-for <css>] [--delay <ms>] [--dark] [--scale 2] [--hover <css>] [--click <css>]
```

`--full` captures the whole page, `--dark` emulates a dark colour scheme,
`--wait-for` waits for a selector, `--hover`/`--click` interact first. Pages that
keep connections open never become "network idle", so the script waits for
`load`, the selector and fonts, then `--delay` (300 ms by default).

```
node scripts/screenshot.mjs 'http://localhost:8080/?area=problems&ns=webshop&kind=Problem&name=webshop&otab=units&full=1' ../docs/screenshots/ui-units.png --full --wait-for .repo-unit
node scripts/screenshot.mjs 'http://localhost:8080/?demo=1&ns=webshop&kind=Problem&name=webshop&otab=context&full=1' demo-dark.png --full --dark --wait-for .ctx-node
node scripts/screenshot.mjs http://localhost:3000/webshop/orders-api gitea-repo.png
```

### Every view, before and after: `scripts/views.mjs`

Screenshots every view of the built UI in demo mode and live, against the
end-to-end test's fake API (`test/fakeApi.mjs`) serving the demo fixture, at a
fixed clock, so two runs of the same UI give the same pictures: the
areas, Agents & models' tabs past the first, a page of each object kind and each Task's
page, in the light and the dark theme, and in light each also with every
`<details>` open. A change that should look the same compares its after with its before:

```
npm run screenshot:views -- /tmp/before
# ... change ...
npm run screenshot:views -- /tmp/after --compare /tmp/before
```

`--compare` exits 1 naming the pictures that differ; `--only <prefix>` limits
the run; `--width <px>` sets the window's width (1440 by default), adding
`-<px>` to each name, so a laptop (1024) and a phone (390) sit beside them.

### What ships: `THOPUS_UI_SHOTS`

The end-to-end tests save the pictures in `docs/screenshots/` that show what
ships: each area (`ui-shell-*.png`), each object page (`ui-object-*.png`),
_Decisions_ (`ui-decisions*.png`), the version line with and without a skew, the actions' dialogs and
the refused reads. Set `THOPUS_UI_SHOTS` to the directory:

```
THOPUS_UI_SHOTS=$PWD/../docs/screenshots npm run test:e2e
```

### Terminal output: `scripts/term-shot.mjs`

Renders a text file as a terminal window, keeping ANSI colours and bold, and
captures it full length.

```
node scripts/term-shot.mjs <input.txt|-> <out.png> [--title "make test"] [--width 1100]
    [--no-wrap] [--font-size 13] [--scale 2] [--html out.html]
```

Long lines wrap at `--width`; `--no-wrap` widens the image to the longest line
instead, which suits tables. Use `-` to read stdin. Many tools drop colours when
their output is not a terminal; force them on (`FORCE_COLOR=1`, `--color=always`)
or record a terminal with `script`:

```
make test 2>&1 | tee /tmp/make-test.txt
node ui/scripts/term-shot.mjs /tmp/make-test.txt docs/screenshots/make-test.png --title "make test"

kubectl get units,sessions -n webshop | node ui/scripts/term-shot.mjs - docs/screenshots/kubectl-get.png --title "kubectl get" --no-wrap

script -qc "make e2e" /tmp/e2e.txt >/dev/null
node ui/scripts/term-shot.mjs /tmp/e2e.txt docs/screenshots/e2e.png --title "make e2e"
```
