# UI v2: a home per role, intent first

GitHub epic #566. Written 2026-12-08 from main at f44aacc, after v0.33.0, from a design
discussion the owner ran in an orchestration session. Decisions marked
**(owner)** are the owner's; **(call)** is this plan's, with its reason.
The research behind it: [docs/ux-research/](../../ux-research/) (the audit of
today's UI, and the research note on UX for complex systems). The
discussion and sketches: the Figma file's page *UX v2 · Intent first*
([thopus UI overhaul](https://www.figma.com/design/YWcc3thYValtHY0qSbMQ2E/thopus-UI-overhaul),
page `143:8`), sections 01–09.

## Why

The overhaul ([ui-overhaul.md](ui-overhaul.md)) made the UI
consistent and accessible. It kept the information architecture, which
mirrors the custom resources: a page per kind, every condition shown, every
allowed write offered somewhere. The owner: "a whole lot of UI going on
without intent." The audit found, among ten findings:

- three different counts of what waits on a person (`model/needs.ts`,
  `model/loop.ts`, a Problem's `status.needsYou`);
- the approver's daily decisions spread over 5 pages and 1 external site,
  and no page where one is decided;
- the Problem page at 22 buttons, 37 links, 14 fields and 6 tabs;
- Kubernetes words (kinds, conditions, `kubectl` lines, `spec.` fields) on
  every page;
- nothing that says "your app is live, here is what changed."

## Decisions

1. **(owner) D1. Kubernetes is the engine, not the UI.** It shows only in
   Advanced mode or advanced settings: kinds, conditions, namespaces,
   Secrets, `kubectl` lines.
2. **(owner) D2. Three users, each first class:** the idea owner, the
   approver and the factory operator.
3. **(owner) D3. People navigate by role** and find there what they need.
4. **(owner) D4. Ask is an option, never the main way in.** ⌘K is a layer in
   every role; every answer lands on a page.
5. **(owner) D5. Start from v0.33's model:** Problem → Units → open context.
   No C4; the Figma *Screens* page predates v0.33 and is not the baseline.
6. **(owner) D6. No access rules yet.** Anyone switches to any role and
   turns Advanced on. Rules come later.
7. **(call) The homes.** Idea owner: *My apps* (each Problem as an app with
   a status sentence and its next step), an app's page as its story, and
   *Shipped*. Approver: *Decisions*, one queue of every kind of decision
   with its evidence and one primary action. Operator: *Health*
   (exceptions only), *Agents & models*, *Cost & performance*, *Settings*,
   and *Advanced ▸ Kubernetes*. The sketches are section 07 of the Figma
   page. Why: each home answers its role's top job (audit §1), and one
   person can hold several roles.
8. **(call) Words.** A Problem is an *app*, a Unit a *part* of it, the open
   context *what thopus knows*; *Needs you* becomes *Decisions*. One table,
   `ui/src/model/words.ts`, holds them, so a later rename is one change.
   Kind names stay in Advanced. Why: principle P2 (the user's model, not
   the implementation's).
9. **(call) Role and Advanced are browser preferences,** like theme and
   density: `localStorage`, applied before the first paint, no server
   state, nothing enforced (the CRDs are the truth; D6). The first visit
   asks which role, once; the switcher sits at the top of the sidebar.
10. **(call) Decide in place where the cluster allows it.** With actions off
    (the default), a decision's pane says in words where it is done and
    links there (the Git host, chat); it never shows `kubectl` outside
    Advanced. A spec or a held change is approved by a person, so the UI
    approves one only with actions on and an OIDC sign-in, writing the
    Task's `factory.thopus.io/approve-spec` or `spec-changes` annotation as
    chat does, impersonating that person (step 8). Why: design.md
    *Spec* requires a person, not the operator's user, and only OIDC names
    one.
11. **(call) The old areas leave the navigation last** (step 10), once a
    home serves each of their jobs; their addresses redirect.
12. **(call) Ask is search for now.** ⌘K ranks by role and uses the words
    above; a question answered in words needs a model behind the UI and is
    a later plan.

Principles every step is reviewed against (research note §6): one job and
one primary action per screen; no Kubernetes words outside Advanced; no
control without a job; status as a sentence before a chart; the evidence
next to the decision; production looks different from routine; a healthy
idle factory shows almost nothing.

## Steps

A step starts once everything it needs has merged. Each is one issue.

| Wave | Step | What | Needs |
| --- | --- | --- | --- |
| 1 | 1 (#567) | Shell: roles, role navigation, Advanced mode, `words.ts` | nothing |
| 1 | 2 (#568) | One list of decisions: `model/decisions.ts` replaces the three counts | nothing |
| 2 | 3 (#569) | Approver home: *Decisions*, queue and evidence pane | 1, 2 |
| 2 | 4 (#570) | Idea owner home: *My apps* and the app page as a story | 1, 2 |
| 2 | 5 (#571) | Operator home: *Health*, *Agents & models*, *Cost & performance* | 1 |
| 3 | 6 (#572) | Kubernetes only in Advanced: the sweep of every other page | 3, 4, 5 |
| 3 | 7 (#573) | *Shipped*: what is live and what changed | 4 |
| 3 | 8 (#574) | Decide in place: approve a spec or held change with OIDC | 3 |
| 3 | 9 (#575) | ⌘K by role, in product words | 1 |
| 4 | 10 (#576) | Retire Overview, Loop and Work from the navigation; evidence | all |

## Done when

- Each role lands on its home, and the 7-step story (Figma section 07)
  walks through the homes without a `kubectl` line or a kind name with
  Advanced off.
- One count of what waits on a person, the same everywhere.
- Every decision kind opens with its evidence and one primary action.
- `make check` and `cd ui && npm run test:e2e` pass, the axe test included,
  in both themes, both densities and on a phone.
- Each step saves before and after screenshots of the views it changed
  under [`docs/screenshots/ui-v2/`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-v2), named `<issue>-before-<view>.png` and
  `<issue>-after-<view>.png`, and its pull request walks the part of the
  story it changed (a cognitive walkthrough, principle P12).

## For a person

Not a builder's task: a 3–5 person test of the story per role, with one
ease question per step (SEQ), once step 10 is merged.

## Step 10 and how the plan ended (#576)

Done 2026-12-09. Overview, Loop and Work left the navigation; each job they
did has a home (decision 11):

| Old area | Its job | Where it is now | Its address |
| --- | --- | --- | --- |
| Overview | how one project is doing, what waits on you | each role's home: *My apps*, *Decisions*, *Health* | `area=overview` opens no area, so the page lands on the role's home (without a role: *Decisions* while something waits, else the apps) |
| Loop | one project's cycle from an idea to a release | the app page's story (#570), *Decisions* for the two review points | `area=loop` (any stage) opens the apps |
| Work | what the factory is doing | *Agents & models*, *Cost & performance* (#571) | as before (#571) |

**(call) Overview goes to the role's home, not to one area.** Its job was
"how is it going and what waits on me", which each home answers for its role;
one fixed target would send two of the three roles to a page that isn't
theirs. Without a role the shell's own pick applies. **(call) Loop goes to
the apps**, the list the app pages open from, as a stage's items are now the
app page's rounds and decisions; a stage `tab=` is dropped, as no page has
stages. Removed with them: the Overview and Loop components and styles,
`model/overview.ts`, `model/loop.ts`, `model/loopRail.ts`, `model/needlook.ts`,
the kit's Stage tile and the Overview's headline numbers. A breadcrumb's
*Project* step opens the Project's page, as on the other object pages.

The 7-step story (Figma section 07; the backbone of the research note, §5),
walked with Advanced off. Each step's screenshots are
[`docs/screenshots/ui-v2/576-story-<step>.png`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-v2), `-dark` and `-phone`:

1. **Capture an idea**: the idea owner's *My apps*, *New idea* opens
   *Describe an app*.
2. **Shape the app**: the planner's question waits in the approver's
   *Decisions*, with *Answer* (and on the owner's app page, pinned above the
   prompt field).
3. **Approve the spec**: *Decisions*, the spec's summary, pull request and
   issue, and *Approve spec* (in place with OIDC, #574).
4. **Follow the build**: the owner's app page, its story, parts and rounds.
5. **Review a change**: *Decisions*, a reviewer's suggestion, *Take* or *Skip*.
6. **Approve the release**: *Decisions*, the production deploy with its error
   bar and *Release to production*.
7. **Live, and iterate**: the owner's *Shipped*, what is live and what
   changed, and *Ask for a change*.

Every role's home is [`576-home-<role>.png`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-v2), `-dark-compact` and `-phone`.

**Done when**, as it stands:

- Each role lands on its home, and the story walks through the homes with no
  `kubectl` line or kind name with Advanced off: `test/words.e2e.mjs` (#572)
  walks every area, tab and object page per role, and `test/shell.e2e.mjs`
  checks the landing and the old addresses.
- One count: `model/decisions.ts`, `decisions.test.ts` "one count everywhere".
- Every decision kind opens with its evidence and one primary action:
  `Decisions.test.ts`, `decisionView.test.ts`, `test/decisions.e2e.mjs`.
- `make check` and `npm run test:e2e` pass, axe included: every page in both
  themes, and each role's home in both themes, both densities and on a phone
  (`test/a11y.e2e.mjs`, #576). The e2e output is
  `docs/screenshots/ui-v2/576-e2e.txt`; `make check`'s is in the pull request
  of #576.
- Before and after screenshots per step: [`docs/screenshots/ui-v2/`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/ui-v2).

**Left for people** (not a builder's task): the 3–5 person test of the story
per role with one SEQ question per step. It has not been run.
