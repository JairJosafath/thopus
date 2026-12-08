# thopus UI audit: why it feels like "a lot of UI without intent"

Written 2026-12-08 from `docs/design.md` (*Purpose*, *Problems*, *The UI: areas
and object pages*, *UI actions*), `README.md`, `ui/README.md`, the plans
`ui-shell.md`, `ui-actions.md`, `ui-overhaul.md` and `ontology.md`, the code in
`ui/src/`, and the running UI (demo data, and live against the e2e fake API
with `UI_ACTIONS=service-account`). No code was changed.

**The short answer.** The UI is an accurate, careful *mirror of the custom
resources*: one area or page per kind, every condition, phase and field
drawn, every write the API allows offered somewhere. It was never organised
around what a person comes to do. The overhaul (#484) restyled it after Figma
but kept "behaviour and names from docs/design.md" (`ui-overhaul.md`, *Goal*)
and left the IA question (R-052) to the owner (`ui-overhaul.md:866`), so the
structure stayed the data model's. The result: the person's few real jobs
(say what you want, decide what waits on you, see it live) are scattered
across many areas and buried under the factory's internals.

Screenshots: [`screens/`](screens/) (list at the end).

---

## 1. Who and why

thopus's own words for its users: "Describe the problem your software solves
… Crews of AI agents build them … **with a person only where a person should
decide**" (`README.md`), and the UI is for "someone who has never used kubectl
[who] can read the story in a browser" (`ui/README.md`, intro). design.md
names three human touch points: giving an idea and prompts
(*Problems*), the decisions only a person makes (spec approval, changes held
by approval rules, deploy approval, suggestions, failed issues, learned
preferences, reshapes; *Problems*, *Autopilot*, *UI actions*), and running the
factory itself (Agents, credentials, slots, health; *Why Kubernetes*,
*Measuring the factory*).

### Personas

| Persona | Who | Source |
| --- | --- | --- |
| **P1 Idea owner** | Has an app idea, describes it in plain words, answers the planner, steers with prompts. Never uses kubectl. | design.md *Problems* ("lets a person give an app idea in plain words and steer"), ui/README intro |
| **P2 Approver / reviewer** | Often the same person as P1 (small team) or a tech lead. Approves specs, held changes and deploys; takes or skips reviewer suggestions; retries or closes failed issues; says yes/no to learned preferences and reshapes. | design.md *Problems* ("The person answers in prompts", "Autopilot", "Reshaping", "Preferences"), *UI actions* table, Loop's two person stages |
| **P3 Factory owner / operator** | Installed the chart; owns Agents, models, credentials, DeployTargets, the catalog; watches health, capacity and cost; tunes agent setups. | design.md *Why Kubernetes*, *Measuring the factory*, Factory area; README *Measure* |
| P4 Developer next to the agents *(inferred)* | Works in a Unit's repository in a Session; wants to see what agents are doing there and occasionally start a Task by hand. | design.md "Humans and agents are equal, both in devcontainers"; Unit page *Start a Task* |

### User stories, ranked by frequency × importance

1. **(P2, several times a day)** When something waits on me, I want one list
   of the decisions with enough context to decide, and to decide right there,
   so I can keep the factory moving in minutes.
2. **(P1, whenever asked)** When the planner asks me a question, I want to
   answer it where I'm told about it, so the round isn't blocked on me.
3. **(P1, weekly)** When I have an app idea, I want to describe it in plain
   words and hand it off, so I get working software without learning the
   factory.
4. **(P1, often)** When I want something changed or added to an app, I want
   one obvious place to say it, so the right app's crew picks it up.
5. **(P1/P2, after each release)** *(inferred: the spec ends at "Monitor")*
   When something has shipped, I want to open it and see what changed, so I
   can judge whether it does what I meant.
6. **(P2, when things break)** When something failed, I want to know whether
   it needs me and the one fix, so I don't have to hunt through conditions.
7. **(P3, daily glance)** When the factory is slow or stuck, I want to see
   what waits on capacity, credentials or infrastructure, so I can unblock it.
8. **(P1/P3, occasionally)** When I need to stop spending or stop a runaway,
   I want to pause a Problem or Crew, so nothing more runs.
9. **(P3, weekly/monthly)** When I tune agents and models, I want to compare
   outcome, time and cost per configuration, so I can choose the setup.
10. **(P3, rarely)** When an app's release, publishing, schedules or
    parallelism need changing, I want to set them, so the crew behaves as I
    want. *(configuration, not a daily job)*

---

## 2. The core loop (what a person walks most days)

| # | Step | Where it happens today | Hops |
| --- | --- | --- | --- |
| 1 | **Describe the idea** | Top bar *New problem* (any project area) → *Describe an app* modal → *Create problem*. Also from the Problems card, Needs you's all clear and the palette. | 2 |
| 2 | **Answer the planner** | Needs you row (no button) → pane *Open the Problem* → Problem drawer → Overview tab → callout composer → *Answer*. The Problem card says "Waits for your answer". | 4 |
| 3 | **Approve the spec** | Loop → *Spec review* tile → item *Review* → Task page → *What you do now* → *Open the spec #9* → leaves for the Git host to approve the pull request. Not listed in Needs you unless the Task's `NeedsYou` condition is set (`ui/src/model/needs.ts:346`); the demo's spec review is on the Loop but not in Needs you. | 5, then off-site |
| 4 | **Decide suggestions and failed issues** | Problem page → Overview → *Needs you* callout (*Retry / Close / Wait*) and, further down inside *What the planner made of it*, *Reviewer suggestions* (*Take / Skip*), with actions on. With actions off: write a prompt. Needs you shows at most one "has something only you can decide" row per Problem (`needs.ts:137-144`). | 3-4 |
| 5 | **Approve the deploy** | Needs you row → pane → *Open the Unit* → Unit page → scroll past *Act on it*, *What it is made from* (13 facts) to *Where it ships* → *Approve v0.2.0…* (actions on) or a 300-character `kubectl patch --type=json` line to copy (actions off). Also Work → Releases → "Approve v0.2.0 on its page". | 4 + scroll |
| 6 | **See it live** | No dedicated place. The per-target *Address* on the Unit page (in the demo, a GitHub release URL), or Work → Releases. | 4+ |

Six steps, six different areas or pages, two of them ending off-site. The one
area meant to collect the person's steps, *Needs you*, holds no buttons by
design ("Rows hold no buttons", `ui/README.md:63`; `ui-overhaul.md:400`).

---

## 3. UI inventory → job matrix

Jobs are the story numbers above (J1 … J10). Flags: **∅** no job (UI without
intent), **×3** same job reachable in three or more places, **leak**
(implementation concept shown), **no primary** (no single clear main action).
Counts are measured in the running UI (live, actions on, 1440 wide, inside
`<main>`; tabs and buttons visible on the first tab) unless marked *(demo)*.

### Shell

**Sidebar** (always visible): project switcher, *Search or jump* (Ctrl K), Needs
you (count), Overview, *Build*: Loop, Problems, Work, *Operate*: Factory,
About, Settings, version line, fold button. 11 controls.

| Control | Job | Flags |
| --- | --- | --- |
| Project switcher | navigation | Applies to Overview, Loop, Problems only; Needs you, Work, Factory ignore it and the crumb silently flips to *All projects* (`model/areas.ts` `inNamespace`). |
| Needs you (count) | J1, J2, J6 | Count is one of three different "waits on you" numbers (finding 1). |
| Overview | J1 glance, J7 | ×3 with Work's head and Factory (metrics, slots). |
| Loop | J1 (spec/product review), awareness | Ten engineering stages; overlaps Work board. |
| Problems | J2, J3, J4 | — |
| Work | J7, J9 | *Build* group but across projects; scope flips. |
| Factory | J7 | — |
| About | ∅ for daily jobs | Versions; fine at the bottom. |
| Settings | ∅ (cosmetic) | Theme ×2 (also top bar), density, sidebar + Chat diagnostics (homeserver URL, `M_NOT_FOUND` refused invites) for an operator. **leak** |
| Version line, fold | ∅ | — |

**Top bar**: breadcrumb (2-3 segments), *Demo data* chip, freshness /
"Namespace webshop", *New problem* (project areas only), theme toggle,
account. 5-6 controls.
- *New problem* is the one top-bar action on Overview, Loop and Problems,
  where the person's job is mostly reviewing (J1), not creating (J3). On Needs
  you, Work and Factory there is no top-bar action at all.
- "Namespace webshop" / "All namespaces" **leak**.
- On every object page the breadcrumb is drawn **twice** (top bar, then
  `Project webshop / Problem webshop / Unit orders-api` on the page).

**Palette** (Ctrl K): groups Areas (7), Projects, Objects (every watched
object of 15 kinds, with phase badges), Actions. Picking an action opens the
object page, never writes (`ui-overhaul.md`, #494 decision 5). Job: navigation.
Fine, but it is the fourth way to reach most things.

### Areas

| Screen | Blocks | Actions (buttons / links / fields) | Tabs | Primary action | Jobs | Flags |
| --- | --- | --- | --- | --- | --- | --- |
| **Needs you** | 4 (head + kind chips + key hints, project group, queue, review pane) | 5 / 1 / 0; rows are listbox options, pane has one link ("Open the Crew") or a `kubectl` line | 0 (4 filter chips) | **none**: "Rows hold no buttons"; the pane points elsewhere ("Where it is done: On its page") | J1, J2, J6 | Condition reasons in mono on every row (`WaitsForRelease`, `UnsupportedType`, `WaitingForApproval`) **leak**; filter by *kind* (Problem/Unit/Task/Crew) rather than by decision **leak**; misses spec reviews and per-item Problem decisions (finding 1) |
| **Overview** | 6 (head, Waiting on you strip, 4 metric cards, The loop now (10 stage rows), Agent slots meter, Runs) | 10 / 11 / 0 + 4 waiting tiles, 10 stage rows, 4 "Open …" links | 0 | none (top bar: *New problem*) | J1, J7 | ×3: waiting strip = Needs you; metric cards = Work's; stage rows = Loop's; slots = Factory's. "now, as the resources say it" **leak**. "Agent slots 1 / 1" card beside "2 of 1 busy" meter |
| **Loop** | 3 (rail of 10 tiles in 3 phases, caption, selected stage card) | 10 / 3 / 0 (10 tiles, Open in Work, item link, *Review*) | 10 stage tiles act as tabs | *Review* on an item at a person's stage | J1 (spec, product review), awareness | "2 wait on you" differs from Needs you's 5; stages are the operator's SDLC, not the person's |
| **Problems** | 1 head (3-line paragraph on what the page *can't* do) + grid of 1 *Describe an app* card + 6 Problem cards | 1 / 6 / 0 | 0 | *New problem* (×2 on screen: top bar and card) | J3, J2 entry | Head text "Those, and creating a problem, are the only changes this page can make" (`Problems.tsx:63`): the page explains its limits instead of its purpose; names in mono (`loyalty-points`) |
| **Work: head** (on every tab) | 3 (title "The factory" + health badge, 4 metric cards, *Needs a look* strip) | — | 4 (Board 19, Crews 3, Releases, Time & tokens) | none | J7 | The area is called *Work* but titled *The factory*, beside an area called *Factory*; *Needs a look* (5) ×3 with Needs you |
| Work: Board | 9 stage columns + overflow cue | 6 / 20 / 0 | — | none | J7 (P3/P4) | 9 board columns vs 10 Loop stages with other names (`ui-overhaul.md`, #490 decision 1); round "1/3", "CI running", agent glyphs |
| Work: Crews | 3 Crew cards | 7 / 4 / 0 | — | none | J7 | "Places 2 of 2 busy", model ids (`claude-sonnet-5-5`) **leak** |
| Work: Releases | 1 table (release, tagged, CI runs, published, a column per target) | 5 / 9 / 0 | — | none ("Approve v0.2.0 on its page" link) | J5, J1 (deploy) | Approval ×3 (Needs you, Releases, Unit page) |
| Work: Time & tokens | 4 (How well it works: 2 tables, Scorers table, Where the time goes, What agent runs use: chart + table) | 7 / 8 / 1 (7/30 days, agent select) | — | none | J9 | "spec.sessionTokenLimit on Agent claude-implementer" **leak**; a P3 analytics page inside the P1/P2 *Build* group |
| **Factory** | 5 (head + worst-state chip, 4 metric cards with charts, Nodes table, Components (8 cards), Agent slots) | 3 / 0 / 0 (task names clickable) | 0 | none (fine for a dashboard) | J7 | Agent slots ×3 (Overview, Work, Factory); nodes, pods, restarts, MiB: right for P3, invisible to P1 only because it's a separate area (good) |
| About | 1 | 0 / 10 / 0 | 0 | — | ∅ daily | — |

### Object pages (one header for all 15 kinds)

Every object page stacks, before any content (`ObjectHeader.tsx`): top-bar
crumb; page breadcrumb; kind overline (`UNIT · WEBSHOP`); name + phase badge;
meta line; **lifecycle stepper** with side exits (`model/lifecycle.ts`); a
sentence explaining the lifecycle; *What you do now*; tabs (Overview /
Status or Conditions / Activity / Related). That is **8 layers** of chrome; at
1440×900 a Task page shows its first content block at y≈470.

| Page | Blocks (Overview tab) | Actions (buttons / links / fields) | Tabs | Primary action | Jobs | Flags |
| --- | --- | --- | --- | --- | --- | --- |
| **Problem** (webshop, actions on) | 9: Needs you callout, Rounds, What the planner made of it (5 sub-sections: by itself, choices, issues, reviewer suggestions, releases), Steer it, The idea, Settings (autopilot, parallel, releases-published form), aside: What it made, Prompts, Repository & cost | **22 / 37 / 14**; page is **3300 px** tall | 6 (Overview, Units 4, Context 9, Conditions, Rounds, Related 6) | competing: *Retry/Close/Wait* (dark *Wait*), *Take/Skip* ×2, *Add* prompt, *Pause* menu, *Set parallel*, *Stop publishing*, *Publish its releases* | J2, J4, J1 (suggestions, failed), J8, J10 | Configuration form with *GitHub repository, Token Secret, Tag prefix, Latest on GitHub, Source folder, Requests from its GitHub issues, Authors, Teams* on the same page as the conversation **∅ for P1**; two composers (*Answer* and *Steer it*) for one job |
| Problem (loyalty-points, needs input, demo, actions off) | 8 | 12 / 4 / 2 | 6 | *Answer* (good) | J2 | "Needs your input" said 3 times in the header (badge, stepper badge, *What you do now*); Settings drawn disabled with "The UI changes these only with actions on (the chart's `ui.actions.enabled`); until then, set them on the Problem with kubectl" (`ProblemSettings.tsx:57`) **leak**, **∅** |
| Problem: Units tab | a panel per repository, a card per Unit (folder, type, phase, uses, used by, connectors, working now, context) | 11 / 37 / — | — | none | P3/P4 understanding | "Added after scaffolding, not applied", repository/folder layout, connectors **leak** for P1 |
| Problem: Context tab | graph of context files by kind + list | ~20 node buttons | — | none | ∅ for daily jobs (explainability) | open-context kinds (`Concept`, `ExternalSystem`, `Regulation`) |
| **Task** (spec awaiting approval) | 2: Rounds and agent runs (round, implements, reviews, used, handoffs), In the agents' words | 4 / 7 / 0 | 4 (Overview, Conditions, Activity, Related) | *Open the spec #9* link, off-site | J1 (spec approval) | 11-step stepper (Queued … Merged + Awaiting approval, Blocked, Failed, Approved); "up to its implementer's maxRounds" **leak** |
| **Unit** (orders-api, actions on) | 5: Act on it (*Start a Task*), What it is made from (13 facts: Framework, Standard, Compute, Deployment, License, Git provider, Domains, Scaffolded from 1-6 …), Where it ships (per target: Runs, Wanted, After, Approved, Address, Why), The context that names it | 6 / 22 / 2 | 4 (Overview, Status, Activity, Related 3) | **two** primary-styled buttons: *Start the Task* (top) and *Approve v0.2.0…* (below the fold, ~y 1650) | J5 (deploy), J4 (task), P3 | *What you do now* says "Work in its repository…" while a prod deploy waits on the person; "set approved to v0.2.0 in its spec.deploy entry (WaitingForApproval)" **leak**; with actions off the approval is a `kubectl patch --type=json` line **leak** |
| **Crew** (orders-api, actions on) | 5: What you do now (+*Pause runs*, *Pause crew*), Who works and how many at once (+*Issues at once* / *Save*), Work on a timer (2 schedules, *Run now* ×2), Schedules its Standard proposes (*Take flaky-tests* + time-zone field), Names this Crew uses | 10 / 23 / 9 | 4 (Overview, Conditions, Activity, Related 12) | none; the amber *What you do now* names a GitHub token failure but its buttons are *Pause runs / Pause crew* | J7, J8, J10 | cron strings (`0 6 * * 1`), "Secret orders-api-github: 401 Bad credentials", "kubectl edit crew orders-api -n webshop" (actions off) **leak** |
| Other kinds (Project, Session, Standard, Compute, Deployment, Bundle, Domain, GitProvider, DeployTarget, Benchmark, TestEnvironment) | 15 kinds in all have pages, reachable by palette, breadcrumbs and links | — | 2-4 | — | P3 | Each is a CRD kind with its own page: the catalog's internals are navigable from the person's pages via *What it is made from* links |

### Density summary

| Screen | Blocks | Buttons | Links | Fields | Tabs |
| --- | --- | --- | --- | --- | --- |
| Shell (sidebar + top bar) | 2 | ~11 | 2 | 0 | — |
| Needs you | 4 | 5 (+5 rows) | 1 | 0 | 4 chips |
| Overview | 6 | 10 | 11 | 0 | 0 |
| Loop | 3 | 10 | 3 | 0 | 10 tiles |
| Problems | 8 cards | 1 | 6 | 0 | 0 |
| Work (board) | 5 | 6 | 20 | 0 | 4 |
| Work (time & tokens) | 7 | 7 | 8 | 1 | 4 |
| Factory | 5 | 3 | 0 | 0 | 0 |
| Problem page (actions on) | 9 + 8 header layers | **22** | **37** | **14** | 6 |
| Task page | 2 + 8 header layers | 4 | 7 | 0 | 4 |
| Unit page (actions on) | 5 + 8 header layers | 6 | 22 | 2 | 4 |
| Crew page (actions on) | 5 + 8 header layers | 10 | 23 | 9 | 4 |
| Settings modal | 4 | 7 | 1 | 0 | 0 |

Totals: 7 areas, 4 Work tabs, 15 object kinds with pages, 6 Problem tabs,
≈ 25 distinct write controls with actions on. The person's daily decisions
(spec, held change, deploy, suggestion, failed issue, question) are **6
kinds**, spread over **5 pages and 1 external site**.

### Same job, many places

| Job | Places |
| --- | --- |
| See what waits on me | Needs you; Overview *Waiting on you*; Work *Needs a look*; Loop person tiles; Problem card "n waiting for you"; Problem page *Needs you* callout; every object's *What you do now* (7) |
| Agent slots | Overview card + meter; Work card; Factory card + panel (5 renderings, "1 / 1", "2 / 1", "2 of 1 busy") |
| Stages of work | Overview stage rows (10); Loop rail (10); Work board columns (9, different names); Task stepper (11) |
| Start something | *New problem* top bar / Problems card / all clear / palette; Problem *Answer*; Problem *Steer it*; Unit *Start a Task*; Crew *Run now* |
| Approve a deploy | Needs you pane → Unit; Work Releases → Unit; Loop *Product review* → Unit; palette action → Unit |

---

## 4. Top 10 findings, by impact

1. **There is no single source of "what waits on you".** Three models count
   it differently: `model/needs.ts` reads conditions (a Problem only with
   `NeedsInput`/`NeedsYou` True, a Task only with `NeedsYou` True,
   `needs.ts:137-144, 346`), `model/loop.ts` reads phases
   (`AwaitingApproval`, `loop.ts:206-218`), `model/problem.ts` reads
   `status.needsYou` (`problem.ts:176-187`). In the demo, Needs you says 5,
   the Loop "2 wait on you" (its spec review is not in Needs you), and the
   Problems grid shows "1 waiting for you" (webshop) and "2 waiting for you"
   (product-feedback) that Needs you never lists. The person cannot trust the
   inbox. *Direction:* one decision model feeding every surface; Needs you is
   the complete list, one row per decision.

2. **You can't decide where you're told to decide.** Needs you "Rows hold no
   buttons" and its pane says "Where it is done: On its page"
   (`ui/README.md:63`, `ui-overhaul.md:400`, R-004/R-014/R-050/R-051 "Not
   taken", `ui-overhaul.md` wave 6 table). A deploy approval is four hops and
   a scroll away, under *Start a Task* and 13 facts (screens/actions-unit-page.png);
   a spec approval leaves for Gitea. *Direction:* approve / answer / retry /
   take / skip inside the Needs you pane; object pages become the "more
   detail" view.

3. **Off by default, the UI shows controls it can't use.** With actions off
   (the default, design.md:1901) the Problem page draws its whole Settings
   card disabled with a note about `ui.actions.enabled` and kubectl
   (`ProblemSettings.tsx:57`), the Unit page offers a JSON `kubectl patch` to
   approve a deploy, Crew and Unit pages print `kubectl annotate/edit` lines
   (`kubectl` lines are built in 11 files under `ui/src/`), and the Problems head spends three lines
   on what the page *cannot* change (`Problems.tsx:63`). *Direction:* never
   render dead controls; either turn the person's decisions on by default
   over port-forward or show only what can be done here.

4. **The IA mirrors the data model, not the jobs, and nobody decided it.**
   Seven areas plus 15 object kinds (design.md:1826, ui/README object pages);
   scope flips silently between one project (Overview, Loop, Problems) and
   all projects (Needs you, Work, Factory) inside the same sidebar groups;
   "Work" is titled "The factory" next to an area named "Factory". The
   overhaul restyled after Figma but kept "behaviour and names from
   docs/design.md" (`ui-overhaul.md`, *Goal*) and left R-052 *IA naming* to
   the owner (`ui-overhaul.md:866`). *Direction:* three places for three
   personas: *Inbox* (decisions), *Apps* (per Problem: conversation, what
   shipped), *Factory* (operator: work, health, cost, catalog).

5. **The same thing is drawn in three to seven places, sometimes
   inconsistently.** What waits on you (7 places), agent slots (5, showing
   "1 / 1", "2 / 1" and "2 of 1 busy"), stages of work (Overview 10, Loop 10,
   board 9 with other names, Task stepper 11). Repetition is what reads as
   "a whole lot of buttons" with no clear home. *Direction:* each fact has one
   home; elsewhere link to it, don't redraw it.

6. **Object pages lead with machinery, and "What you do now" is often not
   the thing to do.** Eight header layers (double breadcrumb, kind overline,
   badge, meta, lifecycle stepper with side exits, a sentence about the
   lifecycle, *What you do now*, tabs Overview/Conditions/Activity/Related)
   come before content on every kind (`ObjectHeader.tsx`). The Unit's says
   "Work in its repository" while a prod deploy waits on the person; the
   Crew's names a revoked GitHub token but offers *Pause runs / Pause crew*;
   the needs-input Problem says "Needs your input" three times in its header.
   *Direction:* header = name, state in words, and the one decision as the
   primary button; steppers and conditions move to a details tab.

7. **The Problem page is a 3300-px kitchen sink.** Conversation (answer,
   steer, rounds), decisions (retry/close/wait, take/skip), reporting
   (planner choices, issues, releases, cost, tokens) and configuration (an
   8-field GitHub publishing form, autopilot, parallel) share one Overview
   tab: 22 buttons, 37 links, 14 fields, 6 tabs, two composers for one job
   (screens/actions-problem-page.png). *Direction:* split it into
   *Conversation* (ask/answer/decide), *What shipped*, and *Settings*.

8. **Implementation vocabulary is the UI's language.** Condition reasons in
   mono on every Needs you row; "Namespace webshop"; `UNIT · WEBSHOP`;
   Conditions tabs; "set approved to v0.2.0 in its spec.deploy entry
   (WaitingForApproval)"; "spec.sessionTokenLimit on Agent
   claude-implementer"; "Secret orders-api-github"; "Places 2 of 2 busy";
   "Scaffolded from 1-6"; "as the resources say it" (`Loop.tsx:76`); cron
   strings; model ids. Nearly every block opens with a paragraph explaining
   the mechanism ("Each Task moves left to right every round…", "A Crew picks
   up its Unit's ready issues…"): the UI needs a manual to be read. This is
   for a reader "who has never used kubectl". *Direction:* person-facing
   words by default (app, change, approval, release); kinds, reasons and
   fields behind a "details" disclosure for P3.

9. **Too many competing ways to ask for a change, none guided.** *New
   problem* (4 entry points), *Answer* and *Steer it* on the Problem, *Start a
   Task* on the Unit (bypassing the planner), *Run now* on a Crew,
   take/skip buttons, Git host issues and tracker requests. *New problem* is
   also the only top-bar action on Overview and Loop, where the job is
   reviewing. *Direction:* one "Ask for something" entry per app that routes
   to the planner; the top-bar action follows the area's real job.

10. **The loop has no payoff.** The spec's stages end at *Monitor*; there is
    no "your app is live, open it, here's what changed" moment. The only
    route is a per-target *Address* in *Where it ships* on the Unit page (in
    the demo, a GitHub release page), or the Releases table. Overview's
    numbers are factory metrics (active Tasks, slots, lead time), not
    outcomes the idea owner cares about. *Direction:* per app, a "Live now"
    card (link to the running app, version, what changed since last time,
    what's next) at the top of the app's page and in Overview.

---

## 5. Screenshots

`npm run screenshot:views` **did not run**: the repo pins Playwright 1.65.1,
which wants `chromium_headless_shell-1255`, and only revision 1243 is
installed (`/opt/pw-browsers`). Instead a scratch script (not committed, not in
the repo) used the repo's own `server.mjs`, `test/fakeApi.mjs` and
`test/fixture.mjs` at the same fixed clock, launching Chromium with
`executablePath: '/opt/pw-browsers/chromium'`, light theme, 1440 wide,
deviceScaleFactor 1, full page.

Demo mode (`?demo=1`, actions off), in `docs/ux-research/screens/`:
`needs-you.png`, `overview.png`, `loop.png`, `problems.png`,
`problem-page.png` (loyalty-points, needs input), `problem-page-drawer.png`,
`problem-units.png`, `problem-context.png`, `work-board.png`,
`work-crews.png`, `work-releases.png`, `work-time.png`, `task-page.png`
(spec awaiting approval), `unit-page.png`, `crew-page.png`, `factory.png`,
`about.png`, `palette.png`, `settings.png`, `new-problem.png`.

Live against the fake API with `UI_ACTIONS=service-account` (actions on):
`actions-needs-you.png`, `actions-problem-page.png` (webshop),
`actions-problem-needs-input.png`, `actions-unit-page.png`,
`actions-crew-page.png`.
