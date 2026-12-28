# The UI overhaul, from the Figma design system

GitHub epic #484; this plan was written with its first wave, #485, on
2026-12-06, and closed with its last, #496, the same day. Every wave but
Story's (#493, on hold: the ontology plan replaces the Story area) is built.

## Goal

The UI in `ui/` speaks one design language: the Figma file
[*thopus UI overhaul*](https://www.figma.com/design/YWcc3thYValtHY0qSbMQ2E/thopus-UI-overhaul)
(file key `YWcc3thYValtHY0qSbMQ2E`). Its Foundations page (2:3) gives the
tokens in Light and Dark and the type scale; its Components page (2:4) gives
the parts every screen is built from; its Screens page restyles the shell and
each area, denser and calmer.

What does not change: behaviour and names come from
[docs/design.md](../../design.md) (*The UI: areas and object pages*) and
[ui/README.md](../../../ui/README.md). Figma's working names map to the app's:
*Inbox* is *Needs you*, *Architecture* is *Story*, *Cluster* is *Factory*,
*Run detail* is the Task page. The UI still reads the resources and enforces
nothing, demo mode works, both themes and both densities stay, the layout
falls to one column on a phone, and the keyboard paths work. What the design
shows that the resources don't hold is left out, and the pull request that
leaves it out says so.

## Waves

An issue starts once everything it needs has merged.

| Wave | Issue | What | Needs |
| --- | --- | --- | --- |
| 1 | #485 | Tokens, type scale and primitives (this plan's first step) | nothing |
| 2 | #486 | The shell, the drawer and the object page header | #485 |
| 3 | #487 | Needs you: queue, review pane, all clear | #486 |
| 3 | #488 | Loop: the phase rail (Stage tiles) | #486 |
| 3 | #489 | Problems: the new-problem form and the Problem page (a brief in Figma's working names) | #486 |
| 3 | #490 | Work: the board and Releases | #486 |
| 3 | #491 | The Task page timeline | #486 |
| 3 | #493 | Story (on hold: [ontology.md](ontology.md) replaces the Story area) | #486 |
| 3 | #494 | The Search or jump palette | #486 |
| 4 | #492 | The Factory dashboard (Metric cards) | #490 |
| 5 | #495 | The Dashboard screen: an Overview area, or Work's head | #488 #490 #492 |
| 6 | #496 | The UX review's last findings, theme parity and the evidence | all the rest |

## Done when

- Every area and object page is drawn from the kit below and the tokens, in
  both themes, at both densities, and on a phone.
- `make check` and `cd ui && npm run test:e2e` pass, the axe test included.
- Each wave saves before and after screenshots of the views it changed, from
  `npm run screenshot:views`, in both themes, under
  [`docs/screenshots/ui-overhaul/`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-overhaul), named `<issue>-before-<view>.png` and
  `<issue>-after-<view>.png`.
- The UX Review page's *Verified* findings are built; the *Open* ones are
  decided and the pull request says how.

## Wave 1 (#485): what is there to build on

### Tokens: `ui/src/theme.css`

Three layers, so there is one system:

1. **Primitives**, `--neutral-0` to `--neutral-1000`, `--blue-*`, `--green-*`,
   `--amber-*`, `--red-*`, `--violet-*`, `--teal-*`: Figma's *Primitives*
   collection, one value each. Components never use them.
2. **Semantic tokens**: Figma's *Color* collection, named as in Figma with the
   slash a dash (`bg/surface` is `--bg-surface`). Light on `:root`, Dark in the
   two dark blocks (the media query for System and `[data-theme='dark']`),
   which hold the same declarations; `prefs.test.ts` checks they agree.
3. **App-only tokens** Figma does not draw yet: the C4 fills (`--c4-*`,
   `--on-c4*`), the diagram's `--canvas`, `--canvas-dot`, `--edge`,
   `--edge-active` and `--boundary*`, the demo mark (`--demo*`), `--overlay`.
   Story (#493) may move them onto primitives.

Plus `--space-0` to `--space-64`, `--radius-none` to `--radius-full`,
`--shadow-xs` to `--shadow-lg`, and `--focus-ring` (a 2px gap in
`--bg-surface`, then 2px of `--border-focus`, as Figma's Focus states draw
it): use `box-shadow: var(--focus-ring)` on a part that draws its own ring.

**The old names are gone, not aliased.** Every use was renamed:

| Old | New |
| --- | --- |
| `--bg` | `--bg-canvas` |
| `--surface` | `--bg-surface` |
| `--surface-2` | `--bg-sunken`; in a hover or selected rule, `--bg-hover` |
| `--border` | `--border-default` |
| `--border-strong` | `--border-strong` |
| `--text`, `--select` | `--text-primary` |
| `--text-2` | `--text-secondary` |
| `--text-3` | `--text-muted` |
| `--link` | `--accent-fg` |
| `--ok`, `--ok-bg` | `--status-ok-fg`, `--status-ok-bg` |
| `--progress`, `--progress-bg` | `--status-progress-fg`, `--status-progress-bg` |
| `--waiting`, `--waiting-bg`, `--warn` | `--status-waiting-fg`, `--status-waiting-bg`, `--status-waiting-fg` |
| `--error`, `--error-bg` | `--status-error-fg`, `--status-error-bg` |
| `--unknown`, `--unknown-bg` | `--status-neutral-fg`, `--status-neutral-bg` |
| `--agent`, `--agent-bg`, `--human`, `--human-bg` | `--actor-agent-fg`, `--actor-agent-bg`, `--actor-human-fg`, `--actor-human-bg` |

**The Foundations and the app agree.** `ui/src/tokens.test.ts` resolves each
semantic token in Light and in Dark and compares it with this table, copied
from the Figma variables:

| Figma variable | Light | Dark |
| --- | --- | --- |
| bg/canvas | neutral/50 `#f6f7f9` | neutral/950 `#0e1013` |
| bg/surface | neutral/0 `#ffffff` | neutral/900 `#15181d` |
| bg/raised | neutral/0 `#ffffff` | neutral/850 `#1c2027` |
| bg/sunken | neutral/100 `#edeff3` | neutral/1000 `#08090b` |
| bg/hover | neutral/100 `#edeff3` | neutral/850 `#1c2027` |
| bg/selected | neutral/200 `#dde1e7` | neutral/800 `#262b33` |
| border/subtle | neutral/100 `#edeff3` | neutral/850 `#1c2027` |
| border/default | neutral/200 `#dde1e7` | neutral/800 `#262b33` |
| border/strong | neutral/300 `#c4cad3` | neutral/700 `#3a414c` |
| border/input | neutral/500 `#737d8c` | neutral/500 `#737d8c` |
| border/focus | accent/fg | accent/fg |
| text/primary | neutral/900 `#15181d` | neutral/50 `#f6f7f9` |
| text/secondary | neutral/600 `#555e6c` | neutral/300 `#c4cad3` |
| text/muted | neutral/550 `#5f6876` | neutral/450 `#8a94a2` |
| text/inverse | neutral/0 `#ffffff` | neutral/950 `#0e1013` |
| action/primary-bg | neutral/900 `#15181d` | neutral/50 `#f6f7f9` |
| action/primary-fg | neutral/0 `#ffffff` | neutral/950 `#0e1013` |
| accent/fg | blue/700 `#1d4ed8` | blue/400 `#6ea8ff` |
| accent/bg | blue/50 `#eaf2ff` | blue/950 `#142238` |
| status/ok-fg, -bg | green/800 `#166534`, green/50 `#e7f8ee` | green/400 `#4ade80`, green/950 `#10261a` |
| status/progress-fg, -bg | blue/700 `#1d4ed8`, blue/50 `#eaf2ff` | blue/400 `#6ea8ff`, blue/950 `#142238` |
| status/waiting-fg, -bg | amber/700 `#a15c07`, amber/50 `#fef5dc` | amber/400 `#fbbf24`, amber/950 `#2a2010` |
| status/error-fg, -bg | red/700 `#b91c1c`, red/50 `#fdecec` | red/400 `#f87171`, red/950 `#2c1517` |
| status/neutral-fg, -bg | neutral/600 `#555e6c`, neutral/100 `#edeff3` | neutral/400 `#9aa3b0`, neutral/850 `#1c2027` |
| actor/agent-fg, -bg | violet/700 `#6d28d9`, violet/50 `#f1ecff` | violet/300 `#c4b5fd`, violet/950 `#211a38` |
| actor/human-fg, -bg | teal/700 `#0f766e`, teal/50 `#ddf8f3` | teal/300 `#5eead4`, teal/950 `#0f2624` |

Spacing: 0, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 64. Radius: none 0, xs 4,
sm 6, md 8, lg 12, xl 16, full 999.

### Type scale

Each Figma text style is a `font` shorthand token, `--type-<style>`, with a
`--type-<style>-tracking` where it has letter spacing, and a `.type-<style>`
class in `ui/src/base.css`. In CSS write `font: var(--type-caption)`; in
markup, `className="type-caption"`.

| Figma style | Token / class | Inter weight, size/line | Tracking |
| --- | --- | --- | --- |
| Display | `display` | 600 32/40 | -2% |
| Title/L | `title-l` | 600 22/30 | -1.5% |
| Title/M | `title-m` | 600 17/24 | -1% |
| Title/S | `title-s` | 600 14/20 | -0.5% |
| Body/M, Body/M Strong | `body-m`, `body-m-strong` | 400 / 500 14/20 | |
| Body/S, Body/S Strong | `body-s`, `body-s-strong` | 400 / 500 13/18 | |
| Caption | `caption` | 500 12/16 | |
| Overline | `overline` | 600 11/14, upper case | +6% |
| Metric | `metric` | 600 28/32, tabular figures | -2% |
| Mono/M, Mono/S, Mono/S Strong | `mono-m`, `mono-s`, `mono-s-strong` | JetBrains Mono 400 13/20, 400 / 500 12/16 | |

The app ships Inter and, from this wave, JetBrains Mono
(`@fontsource-variable/jetbrains-mono`), so Mono looks the same on every
device.

### The kit: `ui/src/components/ui/kit.tsx`

The Components page's parts, styled by `ui/src/components/ui/kit.css`
(loaded once by `main.tsx`), their class names and pure helpers in
`kitClasses.ts`. Each has a table test in `kit.test.ts`.

| Part | Use | Variants and states |
| --- | --- | --- |
| `Button` | `<Button variant="secondary" size="s" icon={<PlusIcon />} loading={sending}>Add</Button>` | `primary` (one per view: the area's main action), `secondary` (everything else), `ghost` (toolbars and rows), `danger` (only to stop or reject); sizes `m`, `s`; hover, focus-visible, disabled, loading (a spinner in the icon's place, disabled and `aria-busy`) |
| `ButtonLink`, `buttonClass()` | a link that looks like a button | as Button |
| `Badge` | `<Badge tone={info.tone}>{info.label}</Badge>` | `ok`, `progress`, `waiting`, `error`, `neutral` (the model's `unknown`), `agent`, `human`, each with Figma's glyph (check, play, clock, alert, pause, bot, user); `href` makes it a link; `glyph={false}` drops the glyph |
| `TabLabel`, `Count` | `<Tabs>` items take `count`; `Count` after any label | nothing shown for 0 |
| `Kbd` | `<Kbd>⌘K</Kbd>`, `hidden` for a decorative one | |
| `ActorChip`, `ActorAvatar` | who acts: an Agent (a rounded square, bot) or a person (a circle, user) | `size` for the avatar |
| `MetricCard`, `Sparkline` | a number with its label, delta (`ok`, `error`, `neutral`), sparkline, range, comparison and a sentence | the sparkline is an image with a label |
| `StageTile` | a Loop stage: its step, count and detail | `default`, `person`, `alert`, `selected`; with `onSelect` a pressed-state button with hover and focus |

`.tone-dot` draws a status as a dot in a row (`tone-ok`, ... on the row).

Tabs follow Figma's Tab in both tab bars (`ui/Tabs.tsx` and the area tabs in
`app.css`): muted, hover in the secondary colour over a strong line,
selected in the primary colour over a 2px line, focus with the ring.

### Icons: `ui/src/components/icons.tsx`

Figma's `Icon/*` set (Lucide, ISC) on a 16px grid with a 1.5 stroke, copied
path for path; each component says which Figma icon it is. New ones:
`DashboardIcon`, `ServerIcon`, `RocketIcon`, `PullRequestIcon`, `PauseIcon`,
`PlayIcon`, `TerminalIcon`, `FileTextIcon`, `MessageIcon`, `ShieldCheckIcon`,
`EyeIcon`, `CodeIcon`, `FilterIcon`, `MoreIcon`, `CpuIcon`, `CoinsIcon`,
`LoaderIcon`, `AlertIcon`, `ArrowUpIcon`, `ChevronRightIcon`. The nav's
icons are Figma's: Needs you `InboxIcon` (inbox), Loop `LoopIcon` (loop),
Problems `ProblemIcon` (lightbulb), Story `StoryIcon` (network), Work `BoardIcon`
(kanban), Crews `AgentIcon` (bot), Factory `ServerIcon` (server, from #486), Releases
`RocketIcon`, Settings `SettingsIcon`. Icons Figma has no glyph for (theme,
panels, the logo, question) stay on a 24px grid, stroked to match.

### Decisions, and why

1. **Rename every use instead of aliasing the old names.** The issue allows
   either; aliases would leave two names for one colour, and later waves
   would not know which to write. A script renamed 432 uses.
2. **`--surface-2` became `--bg-sunken`, or `--bg-hover` in hover rules.**
   It was "a well inside a surface" (code, chips, notes), which is what
   Figma's bg/sunken is; in Dark that well is now darker than the surface,
   as Figma draws it, not lighter.
3. **The Primary button is the inverted text colour, not C4 blue.** That is
   Figma's action/primary; blue stays for links, progress and the diagram.
4. **Badges are one size.** Figma has one; `PhaseBadge`'s `size` is gone.
   The dot gave way to the tone's glyph, so a badge does not rely on colour
   alone.
5. **Loading shows the spinner in the icon's place**, as the UX review's
   R-003 says ("spinner replaces the leading icon"); the Components page still
   draws both. One glyph, the label unchanged, so the button keeps its width.
6. **`WarningIcon` is Figma's alert** (a circle), the triangle is gone: Figma
   has one alert glyph.
7. **Metric card and Stage tile have no call sites yet.** The Factory's
   header stats are not metric cards (no series, no delta); the Factory
   dashboard (#492) and the Loop's phase rail (#488) adopt them.
8. **The UX review's findings that wave 1 builds** (all *Verified*): R-001
   text/muted on neutral/450 and neutral/550; border/input; R-003's states
   on every part and the focus ring; Badge glyphs in place of the dot; the
   Light status/ok-fg green/800 and accent blue/700; the shadow tokens; the
   Stage tile's step in Caption, sentence case, text/secondary, and its
   112px minimum width (R-019). The ones on the shell (the top bar's action
   as a Secondary S button, the breadcrumb, the sidebar's order) are #486's.
9. **Nav item, Board card, Inbox item, Run row, Timeline event, Composer,
   Banner, Toast, Menu, Text field, Tooltip, Step, Sidebar and Top bar** are
   Components-page parts that belong to one area or the shell; the wave that
   restyles that area builds them, from these tokens.

## Wave 2 (#486): the shell, the drawer and the object header

Built after Figma's `Sidebar` (9:287), `Sidebar rail`, `Top bar` (9:428),
`Nav item`, `Step`, `Menu` and `Confirm dialog`, and the screens 01 Inbox,
03 Run detail and 10 (the Problem page, a brief in Figma's working names).

### What is there to build on

- **The sidebar** (`Shell.tsx`, `shell.css`): 240px on bg/surface, 12px in.
  The project switcher on top (thopus's mark, Figma's Logo: a "t" on
  action/primary; the project in Body/S Strong over `thopus · <namespace>` in
  Caption), then *Search or jump* as Figma's sidebar search (bg/canvas,
  border/input, the shortcut in a Kbd), then the Nav items in their groups
  (Overline labels), About and Settings at the bottom, and the foot: a dot and
  the short version line in Mono/S (`versionSummary` in `model/versions.ts`)
  beside the fold button. Folded, it is Figma's 56px rail of 36px icons.
- **Nav item** is the `.nav-link` class, not a kit part: only the sidebar
  uses it. 32px, Body/S Strong in text/secondary, a 16px icon, a count in
  Caption; Hover on bg/hover, Active (`aria-current`) on bg/selected in
  text/primary, Focus with the ring.
- **The top bar**: bg/canvas, 56px, 24px in. The breadcrumb (`crumbScope` in
  `model/areas.ts` picks its first segment), then the demo chip, freshness
  (Figma's "● Live" in Caption), the area's action as a Secondary S button,
  the theme and the account.
- **The drawer**: a 48px bar on bg/surface (the label in Caption, *Open full
  page* as a Ghost S button, close), the page on bg/canvas, 24px in.
- **Modals, menus and popovers** take Figma's surfaces: bg/raised on
  border/default; a dialog radius lg with the large shadow, a menu radius md,
  4px in, with the medium shadow and radius-sm items (Body/S Strong over a
  Caption). The palette is left to #494.
- **The object header** (`ObjectHeader.tsx`, `objects.css`) sits on the page,
  not in a card: the parents as Body/S links split by "/", the kind in an
  Overline, the name in Title/L with its phase badge, the lifecycle as
  Figma's Steps (done: a check; current: a dot in its tone, Body/S Strong;
  the rest a muted dot; a short line between two; the side exits after a
  dashed rule), the moves in Caption, then *What you do now* as a well
  (amber when it is the person's) with the actions. Tabs carry their count as
  a `Count`, not "(n)".

### Decisions, and why

1. **Search or jump lives in the sidebar**, as Figma draws it and the UX
   review's R-002 verified (9:296); on a phone, where the sidebar hides, it is
   an icon in the top bar. The issue lists it under the top bar too; one
   control per screen width keeps one tab stop.
2. **The breadcrumb's first segment is the scope** (R-013 and R-044):
   the project for Loop, Problems and Story, *All projects* for Needs you,
   Work and Factory, nothing for About. The sidebar groups (*Build*,
   *Operate*) left the breadcrumb: they are not places. The project segment
   is text, not a link: a project has no page of its own in the shell. The
   area is a link on an object's full page (R-025).
3. **Figma's Dashboard, Crews and Releases nav items are left out**: the
   app has no such areas yet (Crews and Releases are Work's tabs); Figma's
   brief item is the app's Problems. R-011's names are the app's already; R-052
   is the owner's.
4. **The fold button moved to the sidebar's foot**, beside the versions:
   Figma draws no brand row to hold it, and the foot keeps it in one place in
   both widths.
5. **The version line is short** ("1.4.0 · in sync", "UI dev" before a
   Project reports the operator), as Figma's foot; the whole line stays in the
   tooltip and for screen readers, and the skew warning stays.
6. **The project button's name is what it shows**, plus "Project:" and
   ". Switch project" for screen readers, so axe's label-in-name rule holds
   (WCAG 2.5.3); folded, its text stays visually hidden.
7. **Factory's nav icon is Figma's server.**
8. **The actions stay in *What you do now***, not at the header's right as
   Figma's Pause: some kinds' actions are forms (a Standard's ref bump), and
   they are the person's step the block describes.
9. **The Status tab says *Conditions* when that is all it holds** (R-027);
   a Unit's, which also holds its checks and operations, stays *Status*. Its
   `otab=` is `status` either way, so links keep working. *Activity* keeps
   its name: it holds a kind's timeline, rounds or runs, and #489 and #491
   can name it per kind.
10. **The object's name is Title/L in Inter**, not mono, as Figma's object
    pages; the top bar keeps it in mono beside its kind on a full page.

## Wave 3 (#491): the Task page's Activity as a timeline

Built after Figma's 03 Run detail (14:779) and its Timeline event (9:285).

### What is there to build on

- **The timeline** (`objects/taskEvents.ts`, pure; drawn by
  `objects/TaskActivity.tsx`, styled in `objects/task.css`): the Task's
  `status.history` steps and its agent runs, oldest first, as Figma's
  Timeline events: an icon on a line, the label in Caption in the type's
  colour and the time in Mono/S, then the text in Body/M and a Mono/S block.
  The newest 20 show, the rest behind *Show n earlier events*, as Figma's
  "5 earlier events".
- **Beside it, the cards**: Checks (state, commit, link), Review (verdict, the
  criteria left open, and the verification when the Task names a verifier)
  and Evidence (branch, pull request with its size, follow-ups). Under 820px
  of page width, in the drawer or on a phone, they fall under the timeline.
- **The header's facts line** (in `ObjectHeader`'s `meta`, which #489 added
  too; the Task's own `.task-meta` lays it out): the implementer
  as an `ActorChip`, the round of maxRounds, and when the Task started.
- `ObjectHeader` takes `childrenTab={null}` for a page that draws its
  children itself, and `tabCounts`; both are additive, every other page keeps
  its defaults.

### Decisions, and why

1. **Event types map to what a Task records.** Tool call is an agent run;
   Question a step that waits on a person (AwaitingApproval, or Blocked on a
   Standard change); Result the merge (or a Benchmark run approved, not
   merged); Error a failure or a round not accepted (`NextRound`). Every other
   step is an app-only *Step* with a muted dot, or a clock when it only waits
   for a slot, the agent, the budget or an environment.
2. **Thought and Human message are left out**: the Task keeps no live agent
   thoughts and no steering messages. The agents' own words (the review, the
   implementer's account, the feedback) stay in Overview, as they are not
   timed. So the composer, *Following · Jump to latest* and the Plan card
   are left out too: the UI does not steer a run, the page is not a live
   stream, and a Task has no plan steps.
3. **A run takes the place of the step that started it** when the Task did
   not record its runs, so a run is not said twice; a step that says more (a
   round not accepted) stays, before the run. A recorded run sits where it
   ended.
4. **The running run shows its elapsed time** ("running · 4:12"), as the UX
   review's finding on 03 asks; the stream's *Following* pill is not built
   (decision 2).
5. **A verifier that has not run is status text** with a clock, not a link
   (the UX review's finding on Evidence).
6. **Pause and Stop are not on the page**: the UI's writes are a Problem's
   (docs/design.md), so the Stop confirmation finding has nothing to apply to.
7. **Usage stays in Overview**: its round, cost, tokens and handoffs are
   there already; a second copy beside the timeline would say it twice.
8. **The Task page's own CSS is `objects/task.css`**, not `objects.css`, so
   the Problem page's wave (#489) and this one don't edit one file.

## Wave 3 (#487): Needs you as a queue, a review pane and all clear

Built after Figma's 01 Inbox (11:2), its *Inbox item* (7:198), 01c and 01d
(the pane for other kinds), 12 Inbox — all clear (35:2992) and the UX Review's
findings on them. Code: `ui/src/components/Needs.tsx`, `needs.css`, and the
presentation helpers in `ui/src/model/needlook.ts`; `model/needs.ts`, which
makes the items, is unchanged.

### What is there to build on

- **The queue**: a group per project (Body/M Strong title, its count in
  Caption, still folding), each a bordered list on bg/surface, radius lg, of
  Inbox item rows: 12/16 in, a 32px kind icon on its tone's background
  (radius md), the kind in Overline, the name in Body/M Strong and what waits,
  then the reason in Mono/S and since when, and the chip (a `Badge`) at the
  end. Selected is bg/selected with a 2px accent/fg bar (R-012); hover is
  bg/hover; focus is an inset ring.
- **The queue is a listbox per project**: rows are `option`s with
  `aria-selected`, one tab stop (the selected row), the keys on the queue.
  Each group is its own listbox so the fold button stays outside it.
- **The pane**: a sticky card on bg/surface, 20px in: the chip and *Open the
  <Kind>* on top, the name and what waits in Title/M, kind, namespace and
  since in Body/S, then *Why* and *Where it is done* under Overline labels.
- **All clear**: a card with a 56px check on status/ok-bg, *Nothing waits on
  you* in Title/M, what runs, and *Open Work* (Secondary) and *New problem*
  (Primary).

### Decisions, and why

1. **The chips and the kind icon are read from what the item says waits**
   (`needLook`): *Failed* or *Degraded* (error), *Approval*, *Blocked*,
   *Question* for a Problem, else *Waiting*. Figma's kinds (Spec review,
   Question, Deploy approval, Failed) are Task and deploy waits the items
   don't all name; R-015's point, a chip that says the kind of wait rather
   than "Needs you", holds.
2. **The kind chips stay as the filter; Figma's tabs (Waiting on you,
   Running, Blocked, Failed, Done) are left out.** Needs you lists only what
   waits; Running and Done are Work's, and Blocked and Failed are already
   chips on the rows.
3. **Rows hold no buttons** (the issue): Figma's row buttons (*Approve
   spec*, *Retry*, *Answer*) live in the pane, and only where the UI can do
   them: the Standard's take and keep with actions on. The rest stay a link
   or a `kubectl` line, as before; the UI adds no new write here.
4. **No approve, retry, request-changes form or undo toast** (R-004, R-014,
   R-054's per-kind hints): the items carry no spec, acceptance criteria or
   retry the UI can send; those are the Task page's (#491). The hint row says
   only the keys that work: J K move, ↵ open.
5. **Figma's Goal, Acceptance criteria and Touches are left out of the
   pane**: status doesn't hold them for an item. The pane says why in the
   condition's words.
6. **Below 1024px the pane is not drawn and a row opens the object page**:
   the issue asks this of a phone; between 768 and 1024px the pane would be
   too narrow beside the queue to read. Every item's place is an object page
   (Problem, Unit, Task and Crew all have one), and the Unit page has the
   Standard's take and keep.
7. **Selection is announced by a polite live region** ("Selected Task
   tickets-4: failed") as well as by `aria-selected`, since a listbox per
   project crosses listboxes when the keys move between groups. A row's
   accessible name is its text (WCAG 2.5.3); tests tell rows apart by
   `data-need`.
8. **In a row, the reason and the meta are text/secondary on the selected
   fill**: the amber reason and text/muted fall under 4.5:1 on bg/selected in
   Light (axe). The pane keeps the amber reason on bg/surface.
9. **Recently cleared is left out of all clear**: it needs history the
   resources don't keep. All clear says what runs instead: the Tasks holding
   an agent slot and the Crews in phase Working.
10. **New problem in all clear goes to the project's Problems and opens the
    form there**: Needs you reads no project's story, and the form needs the
    project's Problems to suggest a name nobody holds.
11. **The design's top-bar and all-clear action is the app's *New
    problem*** (#508 made the Problem the kind an idea becomes).

## Wave 3, Loop (#488): the phase rail

Built after Figma's 09 Loop (33:2556) and the UX Review's findings on it,
R-019 to R-023, all *Verified*.

### What is there

- **The rail** (`Loop.tsx`, `loop.css`): the ten stages as the kit's
  `StageTile`s in three phases, as Figma groups them
  (`PHASES` in `model/loopRail.ts`): *Plan* (Idea, Triage, Spec, Spec
  review), *Build* (Implement, Code review, Verify) and *Ship* (Product
  review, Ship, Monitor), an Overline over each and a chevron between two.
  A tile shows the stage's short name, its count and, where the count alone
  does not say it, a line: *waits on you* at a person's stage with items,
  *failing · n healthy* or *n healthy* at Monitor. Under the rail, the way
  back is a caption: "A bug found at Monitor goes back in at Idea. Dashed
  stages wait on a person; red means something in the stage failed."
- **States** (`stageTone`): a stage with a failing item is Alert; a stage
  that waits on a person is Person, drawn dashed with a person's icon (the
  kit's new optional `icon`); the selected one is Selected, its step in
  text/primary. A tile is a button pressed while selected; `tab=` keeps the
  stage and the default stays the first review point with items.
- **The selected stage**: a card headed "4 · Reviewing the spec" in
  Title/S, a *waits on a person* badge at a person's stage, the count, and
  *Open in Work* (Ghost S) where the items are Tasks; the stage's sentence;
  then its items as Inbox-item rows: the kind's icon, the title linked to
  the object's page, the kind, name and where it is in Body/S, links out.
- **Widths** (R-019): tiles are at least 112px and grow to share the rail.
  Where the ten don't fit (1440 with the sidebar open, as Figma's own frame),
  the rail scrolls with a snap per phase and its right edge fades while more
  is off to the right; the selected tile scrolls into view. Where the rail
  is under 720px (a 1024 screen with the sidebar open), the phases stack, a
  row each. On a phone (under 768px) a scrolling chip row stands in for the
  rail, as the issue says, the selected chip in view.

### Decisions, and why

1. **No *Where time goes* card.** `model/factory.ts` sums time per Work
   stage (queued, slot, implementing, CI, reviewing, verifying, awaiting
   approval, blocked) over Implement and Spec Tasks. That covers four of the
   ten Loop stages, not Idea, Triage, Product review, Ship or Monitor, and
   as totals, not the median Figma draws. Drawn as Figma's bars it would
   say what the resources don't; Work's *Time & tokens* already shows the
   totals. R-020 and R-021 go with it.
2. **No *Now / 7 days / 30 days* range.** The resources hold the stages
   now, not their history.
3. **Review** (R-023) on each item at a person's stage, a Secondary S
   button: it opens the item's page over *Needs you*, where *What you do
   now* holds its action (approve the spec's pull request, the `kubectl
   patch` that approves a version). The title still opens the page over the
   Loop. When #487's review pane is keyed by the address, the button already
   names the item.
4. **A tile's name is the stage's short name** ("Spec review"), sentence
   case in Caption (R-022); the card's head has its number and full name.
   Long names wrap rather than shrink below 112px.
5. **The selected tile's step is text/primary.** The kit's Selected keeps a
   Person or Alert step's colour, which on bg/selected falls to 4.16:1 in
   Light (axe found it once the Loop joined `a11y.e2e.mjs`). The Loop sets it
   in `loop.css`; the kit's variants are unchanged.
6. **The Monitor tile's count stays the failing deploys**, as `loop.ts`
   counts it; the healthy ones are its line.
7. **The kit's `StageTile` gained an optional `icon`**, drawn before the
   step, with a table test; existing variants are unchanged.
8. **`scripts/views.mjs` shoots the Loop**, so this and later waves have
   its before and after.

## Wave 3 (#494): Search or jump

The palette after Figma's *11 Command palette* (38:3473) and its states
(*11b*, 45:5576), with the UX review's R-042 and R-043, both *Verified*.
Code: `ui/src/components/ui/CommandPalette.tsx`, its rules in `ui.css`,
the entries in `ui/src/model/search.ts`.

### Decisions, and why

1. **Four groups: Areas, Projects, Objects, Actions.** Figma draws three; the
   app also finds projects, so they keep a group of their own between Areas
   and Objects. A group with nothing found is left out. The listbox holds
   its options in `role="group"`s labelled by the group's heading.
2. **A row is an icon, a title, a description and a status**, as Figma's:
   an object's name, then its kind, display name and namespace, then its
   phase as its page's badge says it (`lifecycleOf`). An object that has not
   reported a phase, or a kind without phases, has no badge.
3. **The query is marked in the title and the description** (R-043), where
   a word of it appears as written; letters matched only in order are not
   marked, since marking scattered letters reads as noise.
4. **In a project's area it searches that project** (Figma's scope chip,
   *webshop*); Tab, or the chip, widens it to all projects and back, and
   the empty state offers *Search all projects (Tab)* (R-043). Areas and
   projects always show. Across projects (Needs you, Work, Factory) there is
   no scope and Tab moves the focus as in any dialog.
5. **Actions are only what the page can do here.** *New problem* (Figma
   names it after the kind's old name; #508 named the kind Problem) in a project's areas, opening
   the same form as the top bar. With the UI server's actions on, each write
   a page offers for an item that waits on a person: *Approve the deploy*,
   *Retry the scaffold*, *Answer the Standard's files left out*, *Re-run the
   release*. Picking one opens that object's page, where the button asks for
   its confirmation: the palette never writes.
6. **No ⌘↵ *approve selected*.** R-042 removes the bare-letter shortcuts
   (the app never had them) and proposes ⌘↵ for the selected object's
   primary action. A direct write from the palette would skip the page's
   confirmation, which the issue keeps, so Enter opens the page instead and
   the footer shows ↑↓, ↵, esc, Tab (when scoped) and *open anywhere ⌘K*.
7. **Loading shows three skeleton rows** under what is found and a line
   saying objects come in as the watch catches up (Figma's *Loading*), while
   the factory's lists (or the open project's) have neither loaded nor
   failed. Areas show at once.
8. **The selected row's description is Text/Secondary**, not Muted: muted
   text on the selected fill is 4.3:1 in Light, under AA. The list itself
   scrolls, so axe's scrollable-region rule sees its options.
9. **On a phone the title sits over its description** and the foot's key
   hints are hidden: a phone has no keyboard to use them with.
10. **Figma's Area descriptions** (*Board filtered to "pay" · 3 Tasks*)
    are left out: the areas don't filter by a query. An area keeps its
    *about* line.

## Wave 3 (#489): Problems, the new-problem form and the Problem page

Built after the Screens page's frames 05 and 10 (and 05b and 10b, their
refused and paused states), which use the working name for a Problem. The
issue predates #508 and names that old kind and its files; main calls it
Problem, so this wave restyles `Problems.tsx`, `problems/`, `problems.css`
and `objects/ProblemPage.tsx`, with main's fields and writes. The writes are
the ones there were: create, add a prompt, pause or resume, pause or resume
runs, and the settings and one-click answers.

### What is there to build on

- **`ObjectHeader` takes four optional props**, none changing a page that
  doesn't pass them: `meta` (a Mono/S line of facts under the name),
  `headActions` (controls at the head's right, under it in a narrow page),
  `banner` (under the head) and `tabLabels` (a kind's own name for a tab;
  `otab=` keeps the id). `.object-main` is now an inline-size container, so
  parts lay out by the page's width, which the drawer narrows.
- **`Modal` has a `wide` size** (960px) for a form with an aside.
- **The composer** (`.composer`, `.composer-input`, `.composer-foot`,
  `.composer-hint` in `problems.css`) is Figma's Composer: a field with its
  button in its foot, the helper under it; `problems/keys.ts`'s `isSendKey`
  is ⌘↵ or Ctrl+↵.
- **Timeline events** (`.events`, `.event-<tone>`) draw a Problem's rounds:
  a 24px mark in its tone (agent, ok, waiting, error) on a rail.
- **`.select-chip`** is Figma's selector: a native select with its chevron.

### Decisions, and why

1. **New problem stays a modal**, now wide: the shell opens it from every
   project area's top bar, and the Problems grid already lists the
   Problems, so Figma's *Recent* list is left out. Its *Try* chips are
   left out too: they are made-up ideas, not anything the resources hold.
2. **Figma's Standard selector is left out**: a Problem names no Standard;
   its planner picks Standards for its Units. The autopilot selector stays,
   with a visible label and its chevron (R-032), and parallel is a field.
3. ***How it will run* has four step cards**, the person's dashed with their
   icon, as the Loop draws the stages that wait on a person: Plan, You steer,
   Build and review, You decide. They say what a Problem does, not Figma's
   spec-approval wording, which is not how a Problem runs.
4. **The submit is *Create problem***, Primary with the arrow-up, off until
   the idea and a name have text (R-031); a refusal shows the API server's
   message as is under the composer (05b).
5. **One Pause menu** while the Problem runs (R-006, verified): *Pause*
   (running Tasks finish) and *Pause runs* (stops them at their next tool
   call), each with its hint. **Paused, a banner** (10b) with the `Paused`
   condition's words, *Resume*, and *Pause runs* or *Resume runs*; the menu
   goes, so there is one Resume. This takes the Problem's actions out of
   *What you do now*, unlike wave 2's decision 8: Figma puts Pause at the
   head, and these are buttons, not forms.
6. **The planner's question is a callout** with the prompt field in it;
   *Answer* is Primary, off until there is text, with "Starts round N ·
   ⌘↵ sends" under it (R-026). While nothing is asked, a *Steer it* card
   holds the same field with a Secondary *Add*. A paused Problem's helper
   says its next round takes the prompt once it is resumed.
7. **The tabs are Overview, Conditions, Rounds, Related** (R-027): Activity
   is named Rounds for a Problem; Status was Conditions already.
8. **Overview is two columns at 960px of page**, the side one 300 to 380px:
   at 1440 the full page, not the drawer, which stays one column. Main: the
   callout, the rounds, what the planner made of it, Steer it, the idea and
   the settings. Side: what it made (each Unit with its phase badge), its
   prompts (*next round* as a Progress badge) and *Repository & cost*.
9. **Rounds show no time**: `status.history` keeps none per round. Figma's
   *Thinking* and *Ran a command* events are agent activity the Problem does
   not hold; each round is one event, marked by how it ended. Figma's
   *$0.10 of $5.00 / day* is left out too: a Problem has no budget; the
   planner Agent is named and linked instead of a model.
10. **R-024 is not this wave's**: the Steps are the shared `ObjectHeader`'s,
    and *Needs your input* stays a phase of a Problem, as `model/lifecycle.ts`
    has it.

## Steps after wave 1

Each wave's issue says what it builds; this plan keeps the order and the
rules above. A wave that adds a part more than one area uses puts it in
`kit.tsx` with a table test and a row in the kit table here.

## Wave 3 (#490): Work's board and Releases

Built after Figma's `04 Work board` (15:1075), `Board card` (7:114) and
`07 Releases` (17:1876), with the UX review's findings on them.

### What is there to build on

- **The head** (`Factory.tsx`): the Overline, "The factory" in Title/L with its
  health badge, a Body/S line, then the four headline numbers as `MetricCard`s
  in `.work-metrics`, one row that wraps. No sparklines or deltas: the Tasks
  give no series per period; "n waiting" on Agent slots is the card's delta,
  neutral.
- **The board** (`factory/TaskBoard.tsx`, its pure parts in `factory/board.ts`
  with a table test): one row of 280px columns (240px on a phone) in a region
  that scrolls sideways, *Tasks by stage*, which takes the focus so the arrows
  scroll it. Each column has Figma's head (a 16px icon, the stage in Body/S
  Strong, the count in Caption); a stage that waits on a person (*Awaiting
  approval*) is dashed in the human tone with "you", as Figma's *Review spec*.
- **Board card**: the Task's name in Mono/S muted with who acts now (an agent's
  bot, a person's user glyph) at the right, its issue or goal in Body/S Strong
  on at most two lines, one status `Badge` (`cardStatus`) and one meta line
  (`cardMeta`: the round, CI and the review's verdict, how long), the project,
  and the mini timeline. A Task waiting on a person, or failed, is drawn in
  its tone's border.
- **The cue for off-screen stages**: when columns sit more than half out of
  view (`overflowOf`), a fade at that edge and a button above the board name
  each hidden stage with its count ("Verifying 1 · Done 8"); it scrolls the
  nearest one into view. One on each side when scrolled to the middle.
- **Releases** (`factory/Releases.tsx`, the cells in `model/releases.ts` with
  a table test): a table on bg/surface, Overline heads on bg/sunken. A row per
  Crew's last release: the Unit and the tag, the Crew; when it was tagged and
  at which commit; the CI runs and, when any release publishes, publishing, as
  badges with their links; then a column per deploy target the Units ship to
  (`releaseTargets`), each cell what runs there (`deployCell`): the health or
  phase as a badge, the version it runs and the next, and the bug the monitor
  filed. On a phone the table falls to one card per release, each cell a
  labelled line.
- **Needs a look, Crews and Time & tokens** take the tokens: the type scale,
  spacing and radii; Crew cards drop their coloured left edge for a border in
  their tone.
- `scripts/views.mjs` also shoots Work's other tabs (`work-crews`,
  `work-releases`, `work-time`), in both themes.

### Decisions, and why

1. **The columns stay the app's nine stages**, not Figma's Spec, Review spec,
   Implement, Review code, Verify and Ship: those are the Loop's names for a
   Task's life before #508; the board shows `COLUMNS` from `model/factory.ts`,
   which the resources' phases fill.
2. **The cue sits in its own row above the board**, not over its bottom right
   as Figma draws *More stages*: the Done column makes the board tall, which
   would push a bottom cue out of view, and over the top it would cover a
   column's head. The fade stays at the edge, as Figma and R-019 draw it.
3. **Partly visible counts as shown** when more than half the column is in
   view: its head and cards can be read.
4. **One status per card.** CI and the verdict moved from pills into the meta
   line as words; the badge says the one thing to know (Running, CI failed,
   Needs you, Agent back 12:38, Merged...). The meta line and the project are
   cut short with an ellipsis, the whole in their title (R-034).
5. **Releases' columns are deploy targets, by name**, not Figma's fixed dev,
   staging and production: targets are the user's, in each Unit's
   `spec.deploy`. Absence is said in words (R-039): *Not a target*, *Not yet*,
   *Waits for staging*.
6. **No action on Releases.** Figma's *Approve deploy* and *Run now* are
   writes; a version waiting for a person links to its Unit's page, where the
   approval is. R-035 (one approval dialog) and R-040 (Run now's confirm) are
   for the waves that build those writes.
7. **Left out, as the resources don't hold them**: Figma's per-card cost, the
   board's Crew, Agent and *Waiting on me* filters (filters, not data, but no
   issue asks for them yet), the app tabs over Releases, the release notes,
   *Built* as a separate time from *Tagged*, the *Monitor* panel and the
   *Release schedule* panel.
8. **Work's top-bar action is the shell's** (R-033, #486): nothing here.

## Wave 4 (#492): the Factory dashboard

Built after Figma's `08 Cluster` (18:2062) and the UX review's R-041
(*Verified*: a worst-state header chip, thresholds, each sparkline its own
series). Code: `ui/src/components/factory/Health.tsx` and `health.css`, the
slots panel in `factory/Slots.tsx`, the rules in `ui/src/model/factoryHealth.ts`
(table test `factoryHealth.test.ts`; the cards' empty state in
`factory/Health.test.ts`). Work's head, board and Releases (#490) are untouched.

### What is there

- **The head**: "What runs the factory" in Title/L, then the nodes, the
  sample rate and when it was checked in Body/S; at the right a `Badge` with
  the worst thing the health says (`healthHeadline`): "1 failing · gitea
  down" (error), "2 warnings · node-a memory pressure" (waiting), else "All
  parts healthy". A failing node or part outranks the warnings.
- **The last hour as Metric cards**: CPU, Memory, Agent slots and API server.
  CPU and Memory: the share now, the fullest node as the delta where there is
  more than one, the hour's own series from `/factory/health` (the nodes, the
  fullest node dashed, CI's and the agents' CPU) with the 85% warning as a
  dotted line, the range, and "now x of y · peak node n%". The API server: the
  latest response, its stalls as the delta and as red marks, a dotted line at
  the stall threshold when the hour reached it.
- **A chart without data is an empty state, not a flat line**: under two
  points with a value, a dashed box says why (no samples yet, no figures in
  the samples, or metrics-server not installed).
- **Nodes** as Figma's table: the name in Mono with what it can allocate, the
  status (Ready, Not ready, each pressure condition), CPU and memory as bars
  with a tick at 85% and the share. On a phone each node is a card.
- **Components**: a card per part with its health as a `Badge` (Ready,
  Degraded, Down, Not installed, Unknown), what it does, its pods ready,
  restarts and usage; a degraded or down part in its tone's border.
- **Agent slots**: who holds one and who waits, longest waiter first, as
  bordered lists.

### Decisions, and why

1. **Thresholds are R-041's**: 85% is a warning, 95% failing (`usageTone`), on
   the bars, the deltas and the header chip. The old bars turned amber at 70%.
2. **A delta past the warning starts with ▲**, so the tone is not all that
   says it (R-010).
3. **The fourth card is the API server, not Figma's Model proxy**: the health
   holds no proxy requests or errors; it does hold the API server's response
   time, which the dashboard already drew.
4. **The Agent slots card has no chart**: the server samples no history of
   slots, so it draws none rather than a placeholder; the queue's count and
   its longest wait are the delta.
5. **Left out, as the health doesn't hold them**: the nodes' *Agent
   sandboxes* and *Pods* columns (a pod's node is not in `/factory/health`),
   and "no Prometheus needed" in the head.
6. **"Now" is the latest sample**, the chart's last point, as before (#141);
   before the first sample, the nodes as they are.
7. **The kit's `MetricCard` gained an optional `chart`** drawn in the
   sparkline's place, and its delta a `waiting` tone, each with a table row in
   `kit.test.ts`: the kit's sparkline spaces points evenly and scales to the
   series' own range, while these charts need time, gaps and a fixed 0–100%.
8. **Components keep their cards**, not Figma's one-line chips: the issue
   asks for a card per part with its health, and the pods, restarts and usage
   were already there.

## Wave 5 (#495): the Dashboard as the project's Overview

Built after Figma's `02 Dashboard` (13:384) and `02b Dashboard — Light`
(18:2360), with the UX review's findings on them, all *Verified*: R-007,
R-008, R-009, R-010, R-016, R-017, R-018 and R-046. Code:
`ui/src/components/Overview.tsx` and `overview.css`, the pure parts in
`ui/src/model/overview.ts` (table test `overview.test.ts`), the component
test in `components/areas.test.ts`, the e2e path in `test/shell.e2e.mjs`,
and the axe page in `test/a11y.e2e.mjs`.

### What is there

- **An area, `area=overview`**, of one project, second in the sidebar under
  *Needs you* (Figma's *Dashboard* item, R-011), with Figma's dashboard icon.
  The page opens on it when nothing waits on a person, and switching
  project from an area of every project goes there.
- **The head**: "How <project> is doing" in Title/L, then the namespace, its
  Crews and Agents.
- **Waiting on you** (R-009), first and full width: the project's items from
  `needs.ts`, the oldest four, each in its Needs you look (`needItem.tsx`,
  shared with Needs you's queue) and its age; *and n more in Needs you*; *Open
  Needs you*. An item opens its page over Needs you, where the review pane
  and *What you do now* are. Amber-bordered while anything waits.
- **The headline numbers**: Work's own Metric cards (`HeadlineMetrics`, now
  exported from `Factory.tsx` and used by Work's head too), for the project's
  Tasks.
- **The loop, now** (R-008): the Loop's `LoopRail`, exported from `Loop.tsx`,
  with `overview.css` laying each phase out as a column of short stage rows, as
  Figma's 02 draws them, so all ten show at a glance and a failing Monitor is
  never scrolled off. The tiles keep their states (person dashed, alert red).
  A stage opens the Loop on it (`tab=`).
- **Agent slots** (R-017): a meter of the slots busy across the factory,
  status/progress on status/neutral (amber when full), then how many of the
  project's Tasks wait for one and the longest wait, linking to Factory.
- **Runs** (R-016): the project's Tasks holding a slot, longest in their stage
  first, then those waiting for one; each row its name in Mono/S, what it works
  on filling the row (the whole in its title), the board's status badge
  (`cardStatus`) and how long it has been in its stage. No dot, no actor column.
- On a phone everything is one column: the Metric cards stack, the phases
  stack, and a run's name sits over its title.

### Decisions, and why

1. **An Overview area, not Work's head.** Work is every project's and answers
   what the factory is doing; Figma's dashboard is one project's ("webshop ·
   3 crews"), and its loop is the Loop's, which is one project's. So it sits
   with the project's areas. It is named *Overview*, as the issue's option
   says, not Figma's *Dashboard*: the Factory area is a dashboard too.
2. **It replaces Story as where a quiet factory opens.** The ontology plan
   ([ontology.md](ontology.md), *The UI* and step 7) removes the Story area
   for the Problem page, so Story can't stay the landing; and a person coming
   back wants the project's state before its parts. Needs you still comes first
   when anything waits.
3. **"Now", not 7, 30 or 90 days.** The resources keep no history per
   period, so Figma's range tabs, deltas against the prior period, sparklines
   and min/max are left out (R-010 asked for honest series; with none, there
   is no chart).
4. **Work's four numbers, not Figma's Autonomy, PR cycle time, Cost per PR and
   Runs.** The Tasks don't say whether a person pushed code (Autonomy), and
   a Task's cost is in Work's *Time & tokens*, not per pull request. Active,
   slots, merged and lead time are what `factoryStats` reads, and reusing the
   cards keeps one definition of each.
5. **The slots are the factory's.** Every project shares them, so the meter
   says the factory's busy slots and the line says this project's waiters;
   the Metric card counts the project's running Tasks against the limit.
6. **A stage opens the Loop on it**, not Work filtered to it, as Figma's
   caption says: Work has no filter by stage, and the Loop's stage card lists
   the stage's items, Tasks or not.
7. **Live runs is *Runs***: the page is not a live stream, and the Task keeps
   no tokens or cost per run as Figma's rows draw them.
8. **The stage rows are the Loop's StageTile**, restyled by `overview.css`,
   not Figma's separate Stage node: R-048 aligned their states, and one
   component keeps the Loop and the Overview from drifting (R-008).

## Wave 6 (#496): the UX review's last findings, contrast, parity and the evidence

### The UX Review page, finding by finding

Every card on Figma's *UX Review* page (42:4) is *Verified*. What each one
came to in the app:

| Finding | Where it is | In the app |
| --- | --- | --- |
| R-001 text/muted, R-002 border/input, R-003 states, R-046 Light margins | all | Built in #485; `contrast.test.ts` (below) now checks every pair |
| R-007 top-bar action Secondary S, R-011 nav names, R-013 and R-044's scope crumb, R-025 crumb links | shell | Built in #486 |
| R-012 selected row, R-015 kind chips, R-049 Inbox kinds and Badge glyphs | 01 Inbox | Built in #485 and #487 |
| R-004 approve with undo, R-014 Request changes, R-054 per-kind hints, R-050 Question pane, R-051 Failed pane | 01 Inbox | **Not taken** (#487, decision 4): the UI does not approve, retry or answer from Needs you; the items carry no spec or retry it could send. The hint row says only the keys that work. |
| R-008, R-009, R-010, R-016, R-017, R-018 (Dashboard's) | 02 Dashboard | Built in #495; R-010's series are left out, as the resources keep no history |
| R-019 to R-023 | 09 Loop | Built in #488 |
| R-006 Pause menu, R-026 Answer, R-027 tabs | 10 Problem | Built in #489 |
| **R-024** line stepper, *Needs input* as a badge on Planning | 10 Problem | **Built here** (decision 2) |
| R-028 elapsed time, R-029 verifier as status text | 03 Task | Built in #491; R-028's *Following* pill and R-030's queued message are not, as the UI does not steer a run (#491, decision 2) |
| R-005 Stop confirmation | 03 Task | **Not taken**: the UI has no Stop (#491, decision 6) |
| R-031, R-032 | 05 New problem | Built in #489 |
| R-033 Work's action | 04 Work | Built in #486 |
| R-034 one id per card, truncation | 04 Work | Built in #490 |
| R-035 one deploy approval dialog, R-040 Run now confirm | 06, 07 | **Not taken**: the UI writes neither (#490, decision 6); they belong to the wave that builds those writes |
| R-039 absence in words | 07 Releases | Built in #490 |
| R-036 Discard undo, R-037 Proposed neutral and edge labels, R-038 zoom | 06 Story | **Not taken**: Story is on hold (#493) |
| R-041 worst-state header, thresholds | 08 Factory | Built in #492 |
| R-042, R-043 | 11 Palette | Built in #494 |
| **R-044** states: Live, Reconnecting, Offline since | 12 / shell | **Built here** (decision 3); skeleton rows, the server's message and truncation were already the app's, permission-denied has no case (the UI holds no per-person rights) |
| R-045 *Recently cleared* | 12 All clear | **Not taken**: the resources keep no history of cleared items (#487) |
| R-048 one Stage component | Components | Built in #495 (the Overview reuses the Loop's tile) |
| **R-018** gaps and radii on the scale | all | **Built here** (decision 4): 32 off-scale values snapped, `scale.test.ts` keeps them there |
| R-053 shadows on overlays | all | Built in #485 and #486: menu and popover `--shadow-md`, dialog, drawer and palette `--shadow-lg`; checked again here |
| R-052 IA naming | Flows | The owner's decision; the app follows docs/design.md's names |

### Contrast: `ui/src/contrast.test.ts`

Resolves theme.css in Light and in Dark and checks the audit's pairs and the
rest the CSS draws: the three text colours on canvas, surface, raised, sunken
and hover; primary and secondary on bg/selected; action/primary;
accent/fg on every surface and on accent/bg; each status fg on its bg, on the
surface and on the canvas; both actors; the demo mark; the C4 fills' text.
Text needs 4.5:1, and 3:1 for border/input and the focus ring on every
surface, the selected row's accent bar and the diagram's edges (WCAG 1.4.11).
All 130 pass; the lowest is text/muted on bg/sunken in Light, 4.89:1, as the
audit's *After fixes* says. The axe test in `npm run test:e2e` checks the
rendered pages in both themes on top.

### Light parity at 1440, 1024 and 390

`npm run screenshot:views` gained `--width` and now draws a page of each
object kind besides the Tasks, every view in both themes. Going through them
found two things, both at 390:

- **The drawer left a strip of the area beside it** (`min(760px, 94vw)`):
  on a phone it is now the full width.
- **Long values ran out of their card**: an image (`ghcr.io/...`), a template
  URL, a model id. Fact values now break anywhere, the model chip wraps, and
  an object page's label column is 112px on a phone instead of 180px.

Nothing differed between the themes beyond the colours.

### Decisions, and why

1. **The findings the app can't act on stay out, named above**, rather than
   drawn as controls that do nothing: the UI's writes are a Problem's
   (docs/design.md), so approvals, retries, Stop and Discard wait for the
   waves that add those writes.
2. **R-024: a side state on a step, not a step.** A lifecycle can name
   *sides*, phases that hold the object on one of its path's steps; a
   Problem's NeedsInput sits on Planning. The path marks Planning current with
   a Waiting badge saying *Needs your input*, and the side exits keep only the
   real ones (Failed, Hand-written). `lifecycleOf` still reports NeedsInput as
   the current phase, so the header's badge and *What you do now* are
   unchanged. Unlike #489's decision 10 this needs no change to the phase:
   it is how the stepper draws it.
3. **R-044: Offline after a minute.** The pill says *Reconnecting…* for a
   short loss, then *Offline since 14:02* in status/error, so a page that has
   been stale a while does not pass for a live one. The source keeps when the
   loss began (`Connection.lostAt`); `model/connection.ts` picks the words.
4. **R-018 in the code: snap and bind.** The Figma file snapped 129 values;
   the app had 32 off the scale (10, 14, 18, 9, 7, 5, 3, 1px gaps; 10, 9, 5,
   3, 2px radii). Each became the nearest step as Figma's card says (10 to
   12, 14 to 12, radius 10 to md 8, 3 to xs 4), written as the token.
   Paddings and margins are left: R-018 names gaps and radii, and snapping
   every padding would move every view for no finding.
5. **The evidence is quantized** to 256 colours, so 126 pictures take 7.5 MB
   instead of 20; UI screenshots lose nothing visible.

### Evidence

[`docs/screenshots/ui-overhaul/496-*`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-overhaul): for each area, Work's tabs, a page of
each object kind and a Task, before and after at 1440 in both themes, and
after at 1024 (Light) and 390 (both themes). The Problem page shows
*loyalty-points* after (it needs input, so R-024 shows) and *stock* before.
`make check` and `npm run test:e2e` (the axe test included) pass.

