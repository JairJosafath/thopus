# The UI overhaul, from the Figma design system

GitHub epic #484; this plan was written with its first wave, #485, on
2026-12-06.

## Goal

The UI in `ui/` speaks one design language: the Figma file
[*thopus UI overhaul*](https://www.figma.com/design/YWcc3thYValtHY0qSbMQ2E/thopus-UI-overhaul)
(file key `YWcc3thYValtHY0qSbMQ2E`). Its Foundations page (2:3) gives the
tokens in Light and Dark and the type scale; its Components page (2:4) gives
the parts every screen is built from; its Screens page restyles the shell and
each area, denser and calmer.

What does not change: behaviour and names come from
[docs/design.md](../design.md) (*The UI: areas and object pages*) and
[ui/README.md](../../ui/README.md). Figma's working names map to the app's:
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
| 3 | #489 | Problems: the New problem form and the Problem page | #486 |
| 3 | #490 | Work: the board and Releases | #486 |
| 3 | #491 | The Task page timeline | #486 |
| 3 | #493 | Story | #486 |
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
  `docs/screenshots/ui-overhaul/`, named `<issue>-before-<view>.png` and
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
(kanban), Crews `AgentIcon` (bot), Factory `ServerIcon` in Figma, still
`PulseIcon` (activity) until the shell (#486) changes it, Releases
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

## Steps after wave 1

Each wave's issue says what it builds; this plan keeps the order and the
rules above. A wave that adds a part more than one area uses puts it in
`kit.tsx` with a table test and a row in the kit table here.
