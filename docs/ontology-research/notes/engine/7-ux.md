# 7. The explorer's UX

Marks: [read] opened, page says this. [snippet] search result only. [inference] my conclusion. [measured] I ran it here: a throwaway spike on the three existing ontologies, in `engine/spike/` (`gen3.py`, `run*.cjs`; best pictures `d0.png`, `d1.png`; bad one `s1.png`). Three samples, one layout method: treat numbers as direction, not proof.

## What we should take
1. **One shared selection across every view.** This, not 3D, is the "Power BI" part. Never one view alone: main view plus one companion.
2. **Draw all relations, reveal on demand.** The old map showed at most 35 of the 215 connections in its own data (16%) [measured].
3. **An edge is a thing.** Click it, inspect it, filter by it, propose a change to it.
4. **Stack is home; one key flattens it.** Same positions, animated. Evidence for 3D is mixed, so flat must be equal, not a fallback.
5. **Planes may never overlap on screen.** Camera limits follow from a formula, not taste.
6. **On selection, unrelated boxes shrink to dots.** Best cure found for lines crossing the wrong box.
7. **One lens at a time** recolours everything (build, health, trust, time). No permanent rainbow.
8. **Edits are proposals**: ghosted on the map, listed as actions, accepted later.
9. **Holes is a view**, computed from the graph.
10. **Prototype in plain SVG with our own projection.** No three.js, no CSS 3D.

## What to avoid
- Free orbit, perspective, tilted text, fog, shadows, glow, particles.
- Bundling edges by nearness: it suggests links that don't exist.
- Drawing all cross-plane lines at rest: a hairball.
- Encoding six facts on one line. Permanent flow animation.
- A dashboard builder. Users get saved views, not a widget canvas.
- A chat box as the only way to ask.

## Open questions
- Does the stack beat flat for **our** users on a normal screen? Nobody has shown it. Test below.
- Are four layers right? The UX takes N, but 5+ folds planes on a laptop.
- What does "strength" of an edge mean for a planned system? If we can't name the source, don't draw it.
- Do instances (one real Match) ever appear, or only types? This proposal assumes types plus example values.

---

## 1. Critique of the current map
From `real/index.html` and its data.
- **It computes the cross-layer lines and throws them away.** `related()` returns them as `e`; `draw()` never uses it. The one thing layers exist for is missing.
- **The depth is painted on.** Four grey trapezoids; nothing is stacked, nothing turns.
- **Selection says almost nothing.** Pick Match: 4 of 4 goals and 7 of 9 actions go black. Two-hop goals look the same as direct links.
- **It hides what it knows.** One-to-many, reads or changes, who acts: absent from the picture. Rules, properties and states are sentences under it.
- **It cannot be asked anything.** No search, filter, path, compare, history, saved state, second view, or link to a selection. An edge cannot be clicked.
- **It cannot be steered**, and shows no hole, doubt or build progress.
- **Phones** get a 900 px sideways scroll.

## 2. What makes a tool more than a picture

| Tool | Take | Source |
| --- | --- | --- |
| Power BI | A pick in one visual filters or highlights the others by default. Filter removes; highlight dims the rest | [read] learn.microsoft.com/power-bi/explore-reports/end-user-interactions (2026-06-18) |
| | Drillthrough to a page filtered to one item; bookmarks step through as a story | [read] .../create-reports/desktop-drillthrough; .../desktop-bookmarks |
| | Warning: Q&A typed questions go away in February 2027, Copilot instead | [read] .../natural-language/q-and-a-intro |
| Tableau | Highlight colours chosen marks, dims all others; a story is a sequence that stays interactive | [read] help.tableau.com highlight actions; stories |
| Palantir Object Explorer | Search and filter to a set, chart it, act on the whole set, save it | [read] palantir.com/docs/foundry/object-explorer/overview |
| Palantir Vertex | Edges get colour, width, line type, labels and **badges counting events**; same graph, several saved styles. A record can *become* the edge; selecting it shows its properties | [read] .../vertex/graphs-display-options; .../vertex/explore-object-relationships |
| | Time window with + Compare | [read] .../vertex/use-time-selection |
| | Scenario: a sandbox built from actions, merged by an action (beta) | [read] .../ontology/overview-ontology-scenario |
| Neo4j Bloom | Perspective = a business view; search takes near-natural graph patterns, saved phrases, commands | [read] neo4j.com/docs/bloom-user-guide, Perspectives; Search bar |
| Kumu | Focus on X "out 2", with direction in or out | [read] docs.kumu.io/guides/focus |
| Linkurious | Timeline on nodes **and edges**; out-of-range ones fade | [read] doc.linkurious.com, Timeline |
| Obsidian | Local graph with a depth slider; orphan toggle | [read] obsidian-help repo, Graph view |
| Structurizr | Named perspectives on elements **and relationships** | [read] docs.structurizr.com/dsl/language |
| Figma, Linear | Branch, review, merge; durable shareable filtered views | [read] Figma "Guide to branching"; linear.app/docs/custom-views |

Gephi: not checked.

**Research.** Overview first, zoom and filter, details on demand; plus relate, history, extract [read, Shneiderman 1996, cs.umd.edu/~ben/papers/Shneiderman1996eyes.pdf]. Coordinating overview with detail gave a 30-80% speedup over detail only [read, North & Shneiderman 2000, cs.umd.edu/users/ben/papers/North2000Snapa.pdf]. Against "overview first": van Ham & Perer argue whole-graph overviews are often unneeded and start from a search plus its context [read as summary, dig.cmu.edu/publications/2009-doigraphs.html]. At 20-60 types, overview works; above about 100, open on a search or a goal [inference].

## 3. Jobs and views

| Job | View |
| --- | --- |
| Understand in 60 seconds | **Stack** with a 5-step Tour |
| See impact | **Trace** |
| Question it | Ask bar, answered *in* the views; **Grid** |
| Find holes | **Holes** |
| Steer; compare versions | **Changes** |
| Follow the build | Stack or Grid with the Build lens |
| Know one item fully | **Item** page (drill through) |

## 4. Does 3D help?
**Against**
- Munzner: abstract data, networks above all, needs very careful justification for 3D; things hide each other, perspective distorts, tilted text reads far worse [read, cs.ubc.ca/~tmm/courses/547-17/slides/rules-artery.pdf].
- The 2019 survey found no study showing 3D graph gains without stereo, motion or depth cues [read, McGee et al., arxiv.org/pdf/1902.06815].
- VisLink (2D planes in 3D, joined by edges) is our closest ancestor; its authors say it was not evaluated [read, Collins & Carpendale 2007, TU Wien copy].

**For, partly**
- Same survey: stacked planes separate in-layer from between-layer links and suit path tasks.
- The one direct comparison (22 people, six tasks, VR headset): no overall winner. Shortest path across small networks: error 0.41 in 2D, 0.18 in 2.5D, but not significant. Finding the best-connected layer in large networks: 2.5D worst (0.45 against 0.18). People struggled to see **on which layer an edge ends** [read, Feyer et al. 2023, arxiv.org/pdf/2307.10674].

**So** [inference]: use the stack to explain and to follow links across layers. Use flat, Grid and Trace to count, compare and read. A headset result does not prove a laptop one.

**Test before believing it:** 8 people, 6 questions, Stack against Flat, swapped order. If Stack is not better at "what does this goal reach?", Flat becomes the default.

**Camera.** VisLink found free navigation disorients; it uses animated presets and lets a chosen plane fly forward to flat 2D [read]. Ours:
- Parallel projection. Text always upright.
- Yaw -20 to 20 degrees, tilt 0 (flat) to 75. Presets: Stack, Flat, One layer.
- At tilt 50 with gap 230, planes overlapped and the one above washed out the *selected* box (`s1.png`) [measured]. Rule: `gap >= (W*|sin yaw| + D*cos yaw) * cos tilt + 26`. Tilting widens the gap by itself.
- On an 860x680 canvas four full planes needed about 790 px [measured]. So the plane being used opens; others fold to strips (accordion).

**Morph.** Animate tilt and gap over 600 ms; x positions never change. Planes become bands. Animated transitions can improve graphical perception [read, Heer & Robertson 2007, idl.uw.edu/papers/animated-transitions]. Reduced motion: cut, no tween.

## 5. Edges

**The wrong-box lie**, on an 860x680 canvas, over every possible selection, after optimising positions and trying curved routes [measured]:

| Ontology | Selected lines still crossing an unrelated box | With unrelated boxes shrunk to dots |
| --- | --- | --- |
| Fact checker | 10 of 116 | 1 |
| Vulnerability | 52 of 156 | 13 |
| Live sports | 32 of 158 | 6 |

Curving is not enough; shrinking does most of the work. What remains, in order:
1. Order boxes in each plane so cross-lines run near vertical. Compute once, store, never reshuffle.
2. On selection, unrelated boxes become 8 px dots, small grey label, same place.
3. Try 9 bows, take the one with fewest hits.
4. White halo; line stops at the box edge with a **port dot**. No port dot, no connection.
5. Passing through a plane draws a hollow **ring** there: "passes, does not touch".
6. Selected lines draw over all planes, under related boxes.

**Bundling:** ordinary bundling can show connections not in the data [read, arxiv.org/pdf/2108.05467]. Only merge lines that share an endpoint and kind.

**Revealing.** At rest: in-plane links thin, and between planes one grey band per pair of planes with a count. Hover: direct lines. Select: they stay, labelled with their verb. Highlighting matters: without it, error rates were high even at 32 nodes; static and moving highlights worked equally well [read, Ware & Bobrow 2005, scholars.unh.edu/ccom/1014].

**Visual language**

| Fact | Drawn as |
| --- | --- |
| Kind | Colour, max 5, **plus the verb in words** |
| Direction | Filled arrow = changes; open arrow = reads |
| Strength | Width: 1.5, 2.5, 4 px. No source, no width |
| Certainty | Solid = confirmed; dashed = assumed or proposed |
| Condition or rule | Diamond "gate" mid-line: filled = holds, hollow = not now, red with ! = broken |
| State, events | Small count or icon beside the gate |
| Time | Not styled: it exists at this moment or it doesn't |
| Who said so | Inspector; Trust lens |
| Flow | Dashes moving along **the selected path only**, on Play, 5 s, then stop |

Reasons: paired line variables interfere, and transparency harms reading of colour [read, Guo et al. 2015, jeffhuang.com/papers/EdgeUncertainty_TVCG15.pdf]. Tapered lines beat plain arrows in the first study, but can't be used well when width carries data; animated dashes were read most correctly [read, Holten et al. 2011, pure.tue.nl/ws/files/3484069/Metis253959.pdf]. So: arrows always, motion on request.

**Edge inspector:** `Verify claim -changes-> Verdict`. When (condition), Must hold (rule), How many, State now, History, Who says so, What breaks without it, [Propose change]. Hit area 14 px; each edge is also a row in the inspector.

## 6. THE PROPOSAL

```
+----------------------------------------------------------------------+
| Live sports v7 | Ask or search...            (/) | Tour | Propose    |
| You see: things touching [Match x], 1 step  | Lens [None v] | Reset  |
+-----------+-------------------------------------+--------------------+
| FILTER    | [Stack] Trace Grid Holes Changes    | MATCH       thing  |
| Layer     |                                     | is played between..|
|  x Why  4 |   Why  /  o    [Goal]    o   /  <2> | states: o-o-*-o    |
|  x Happ 9 |           \                         |                    |
|  x Exist 9|   Happens /  o  [Verify]  o  / <7>  | LINKS (12)         |
|  x Build 4|               |   \                 | ^ serves       4   |
| Edge kind |   Exists  / o [MATCH]--[Team] / <5> | < changed by   7 > |
|  changes15|                |                    | v built in     1 > |
|  reads  21|   Build   /  [Live scoring]  o/ <1> |                    |
| State     |                                     | HOLES (1)          |
|  hole   3 |  Stack|Flat  tilt  turn  - +        | [Propose change]   |
+-----------+-------------------------------------+--------------------+
| Companion: Trace of Match        (or Grid / Holes)      [swap] [x]   |
| TIME  v1----v4------[v7]- - proposal   Compare with [v4 v]  Play     |
+----------------------------------------------------------------------+
```
Numbers are illustrative; `<7>` = links from the pick into that layer. Filter 200 px, inspector 300, companion 180, collapsible.

**Views (five plus the Item page)**
1. **Stack / Flat.** What is this, how do layers hang together?
2. **Trace.** What does this reach, what reaches it? Columns left to right from the pick, one step per column, expand by +. Two picks: paths between.
3. **Grid.** Any layer against any other; cells show the edge glyph. Empty rows are gaps. Not for paths: node-link was generally better on connection questions [read, Okoe et al. 2017, arxiv.org/pdf/1709.00293].
4. **Holes.** Sorted list: goal nobody serves, thing nobody creates, action with no part, rule nobody checks, assumption never confirmed. Each opens at its spot with a fix to propose.
5. **Changes.** Two versions: small Stacks side by side plus a list in words (+ added, - removed, ~ changed). Side by side was faster than animation, but animation gave fewer errors for spotting additions [read, Archambault et al. 2011, abstract at cronfa.swan.ac.uk cronfa13909]. Hence the list as well.
6. **Item page.** Everything about one thing or edge.

**Interaction rules, identical in every view**

| Act | Always means |
| --- | --- |
| Hover, focus | Preview direct links; nothing moves |
| **One click, on box, line, cell, row, bar** | **Select: highlight it in every view, open inspector. Never filters, never navigates** |
| Shift-click a second | Show paths between the two |
| Double-click, Enter | Focus: keep it and 1 step around; `+` `-` change steps |
| Click a filter count | Filter all views; adds a chip |
| Click layer name | Open that plane, fold the others |
| Esc | Undo last: focus, then selection, then filter |

The "You see" line states the current view in words. All of it lives in the URL, so a link is a saved view.

**Lenses:** None, Build (planned / building / done / failed), Health (holes, broken rules), Trust (confirmed / assumed / who), Change (since version). Each ships a legend that is also a filter.

**Ask.** `match out 2`, `goals without actions`, `path Goal > Part` run locally. Free questions go to an agent that must return **a selection plus one sentence**, never an essay.

**Steer.** Propose opens a draft. Edits appear as dashed ghosts; the bar counts "3 changes, 1 new hole". Edits are typed engine actions, so UI and agents write the same way. Submit; a person or rule accepts.

**Tour (60 seconds).** Five saved states, one sentence each: why; the main thing; what happens to it; what we build; what is still open. Generated from the graph; first run plays it.

**Phone.** No 3D. Layers are four stacked cards; tap an item for a full-height sheet with links grouped "up / same layer / down", each tappable: walking the graph by hand. Holes, Changes, Ask and approve work; drawing doesn't.

**Access.** Layers as headed lists of buttons in reading order; arrows move in plane, PageUp/PageDown between planes, L lists links. Live region: "Match: 12 links, 1 hole". Buttons for tilt and turn because WCAG 2.5.7 (AA) asks for a non-drag way [read, w3.org Understanding Dragging Movements]. Colour never alone. `prefers-reduced-motion` stops morph and flow.

**Leave out of the prototype:** free camera, VR, minimap, user-drawn layout, user dashboards, comments, live collaboration, instance data, real agent answers, dark-mode polish.

## 7. How to build it today
**Plain SVG plus a 10-line projection function in JS.**
- `u = x cos yaw - y sin yaw`; `v = (x sin yaw + y cos yaw) cos tilt + (layer - mid) * gap`. Boxes, lines, rings share it, so the morph is two numbers.
- Planes are parallel and don't overlap, so painting bottom to top is correct without a depth buffer.
- Real text, sharp zoom, native focus and clicks, no dependency.
- Cost per frame [measured, headless Chromium, rebuilding all SVG each frame]: 100 nodes 18 ms, 300 nodes/660 edges 27 ms, 600 nodes 105 ms. Curve routing in that loop raised 300 nodes to 66 ms, so route only at rest and update attributes in place. Past roughly 400 visible nodes, group, or use canvas with the same projection.

**Why not three.js?** 534 KB minified, 136 KB gzipped for a minimal scene, inlined [measured, 0.188.0]. Labels need CSS2DRenderer, which supports only 100% browser and display zoom [read, threejs.org/docs]. Choose it only for thousands of nodes or real camera flight.
**Why not CSS 3D?** Text tilts with its plane, and HTML has no line between two planes [inference].

**Libraries** (npm registry, 2026-12-25 [read]; fit is [inference])

| Library | Version, date | Licence | Fit |
| --- | --- | --- | --- |
| elkjs | 0.12.2, 2026-11 | EPL-2.0 or GPL-3.0+ | Later, layout per plane; check licence |
| @xyflow/react | 13.1.0, 2026-12 | MIT | Flat editing; nodes and edges keyboard-focusable by default [read] |
| cytoscape | 3.35.1, 2026-12 | MIT | 2D plus graph algorithms |
| sigma | 4.1.4, 2026-12 | MIT | Thousands of nodes, 2D |
| @antv/g6 (3D add-on 0.1.23) | 5.1.1, 2026-05 | MIT | Solids and 3D force layout, not planes |
| @react-three/fiber | 9.8.2, 2026-10 | MIT | Only if three.js wins |
| @deck.gl/core | 9.4.3, 2026-12 | MIT | Made for big data; overkill |
| Arena3Dweb (app) | 2023 paper | not checked | Up to 9 edge channels per pair, as curves [read, Crossref abstract, 10.1093/nargab/lqad053]; reference only |

The thopus UI today depends only on React 19 and fonts, so a dependency-free SVG component fits.

**Build order, one HTML file:** store (graph, selection, filters, lens, version); Stack with rings, dots, morph; inspector and chips; Trace and Grid; Holes, with the checks in `real/onto.py`; Changes with a faked older version; Tour, keyboard, phone.

**Done when:** every one of a sample's connections can be reached by click; one click changes at least three panels; "what does this goal reach?" is answered in under 10 seconds; the page works with keyboard only and at 390 px.
