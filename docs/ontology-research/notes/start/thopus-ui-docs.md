# thopus: how a person meets the ontology (UI + user docs). Commit c4f5c6f. Read-only.
[V] = verified by reading/running; [I] = inference. UI paths are under ui/src/.
Not done: UI not run (node_modules absent); phone/dark not reviewed. contextGraph() was run on the demo fixture from a scratch copy.

## 1. What a person sees
- App page tab "What thopus knows" (Advanced off): components/objects/AppPage.tsx:46-51,142-155. Advanced on: ProblemPage tab "Context": ObjectHeader.tsx:30-34, ProblemPage.tsx:125-133. Same component.
- Nodes: one per context file in Problem.status.context, plus one per Unit those files name or link to: model/contextGraph.ts:71-103,109. Six colour tones by kind, kinds are any word (contextGraph.ts:59-60).
- Edges: `links` = solid with `as` word; `units` = dashed, ONLY when that file has no link to the same Unit: contextGraph.ts:80-103.
- Every edge is DECLARED in the note's front matter by the planner agent; the UI infers no edges. Only the node TYPE (file or Part) is inferred: contextGraph.ts:77-80.
- Source: status.context, form only "never its text", first 100 files, 20 links, 20 units: api/v1beta1/problem_types.go:745-787,1402-1414; internal/model/opencontext.go:293-328.
- Written only when a round is merged: recordContextGraph has one caller, internal/controller/problem_apply.go:747.
- Selecting a node: lights direct edges, shows words, side panel "Links to / Linked from / Named by", Unit -> its page: ContextGraph.tsx:78-139. Selection is in the address (node=), so deep-linkable: ProblemPage.tsx:79-82, links.ts:9-12. Text list below: ContextGraph.tsx:283-311.
- Screenshot docs/guides/images/what-thopus-knows.webp matches the code.
- "Parts of your app"/Units tab: by repository: folder, type, phase, Uses, Used by, Connectors, sessions working now, "N files name it" -> graph: ProblemUnits.tsx:56-136, model/units.ts:67-109. `uses` is declared (spec.uses); "Used by" is computed from own Units only (units.ts:74-79), so another app's use is not shown.
- Unit page: "The context that names it" list -> graph node; slice path as plain text, not a link: UnitPage.tsx:358-405.

## 2. What a person can do
- Create: idea, name, autopilot, layout, parallel only: components/problems/NewProblem.tsx:47-57, k8s/problems.ts ProblemOptions/problemManifest. No Domains or preferences. No YAML editor. No Unit form.
- Edit: prompts (append), pause, autopilot, parallel, dailyBudget, releases, request answers: k8s/problems.ts:46-145. No editing of notes, links, Domains, preferences (kubectl only: docs/guides/better-results.md:72-112).
- Remove a note: no round can. "A round adds or rewrites context and removes none": docs/design.md:1829-1856; docs/plans/done/open-context.md:43. User page only says the planner can rewrite: docs/concepts/how-thopus-understands.md:44-46. A hand edit in Git shows/reaches slices only after the next round [I from problem_apply.go:720-765].
- Search: palette indexes CRD objects only (model/search.ts:63-87), not notes. No filter, zoom, query or path in the graph (ContextGraph.tsx whole file).
- Navigation: term -> parts yes; part -> notes yes; part -> repository/phase/sessions yes. Term -> text NO (Git, and the link opens the repository root though labelled "Its context/ in Git": ContextGraph.tsx:144,180-184). Term -> code, issues, tasks, agents: NO.
- Task page shows a run's context as tokens, not which notes it read: TaskActivity.tsx:138,157-162.

## 3. Can the graph say something untrue? Yes
A. [V, in the demo data] Selecting a Part says "its agents get the context files that name it" (ContextGraph.tsx:90-94) above a "Named by" list that also has files that only LINK to it (ContextGraph.tsx:100-107; nodeLinks contextGraph.ts:207-216). Agents get files by `units`, not links: opencontext.go:245-287.
   Demo: customer links to storefront ("browses") with no units (demo/fixture.ts:1662-1668). Run result: storefront "Named by" = customer, cart, todays-prices, cart-api-first; slice's own files = cart, todays-prices, cart-api-first. customer isn't one step away from those either, so storefront's agents never get it.
B. [V] A link that is also in `units` draws solid only (contextGraph.ts:98-102), so solid means either "agents get it" or "they don't". The docs' drawing uses dashed for every delivery (docs/drawings/knows-map.yaml: "Dashed: that part's agents get the note") and omits the file->part links the UI draws. Same page shows both (how-thopus-understands.md:16-20 and :57-59).
C. [V, ran it] A link to a file past the first 100 becomes a node "Part" with "A part of this app" and a page link to a Unit that doesn't exist: contextGraph.ts:77-80. The code comment says it has no node (contextGraph.ts:172); the test titled "drops the edges to them" asserts 1 edge (contextGraph.test.ts:67-74). Needs >100 notes: rare.
D. [V] Same for a Unit that was merged away: design.md allows the name to stay (design.md:1829-1856); unitHref doesn't check existence (ProblemPage.tsx:83).
E. [V] A Unit that no note names has no node (contextGraph.test.ts:38): the part whose agents know nothing is the one not shown. Mitigated: its Unit page says so (UnitPage.tsx:385-391). `uses` between Units is not in the graph either.
F. [V] No "as of round N" on the graph. Incoming link words come before the source name, so "customer fills cart" reads "fills customer" (ContextGraph.tsx:76-84,113-116; visible in the screenshot).

## 4. Docs
- One page, how-thopus-understands.md: parts strict / notes open, one real file example (:27-41), who gets what (:48-55), Domain vs notes (:61-69), notes only with an idea (:71-73). Slice arithmetic "seven of nine" checked against fixture: right.
- Followed through to one line of code in how-agents-are-guided.md:9-70; it labels its example as made up (:7).
- What to write: idea example in getting-started/problems.md:59-75; prompt examples steer.md:23-28. Domain: better-results.md:89-111 shows the YAML, no example of the Markdown inside; templates/webshop-domain/README.md (with a real glossary of terms) is the copyable one but that section doesn't link it.
- Page doesn't say: whether a person may edit a note by hand, that notes can't be removed by asking, the 100/20 limits, how an app gets a Domain (planner picks: internal/model/planner.md:133-140).
- guides/ui.md:38-42 "Check what it understood about your app": UI shows names and links, no statement you could check.
- reference/status.md rates features by evidence but has no row for notes/ontology; a release run with stand-ins "says nothing about what a model writes" (status.md levels table).

## 5. Vocabulary
| Thing | Docs | UI, Advanced off | UI, Advanced on | API/code |
| whole | ontology | never says "ontology" | - | - |
| the notes | notes | "What thopus knows" tab; "context files" in text | Context | status.context, context/ |
| part | part | part; form still says "unit" (NewProblem.tsx:177,182,223) | Unit | Unit |
| subject guide | Domain | "industry template" (model/words.ts:44) | Domain | Domain |
- words.ts:3 defines open context = "what thopus knows"; docs define ontology = "what thopus knows" = parts AND notes (how-thopus-understands.md:3-4). So the tab counts 9, the docs' word covers 13.
- Unit page heading "The context that names it" also with Advanced off (UnitPage.tsx:371-373).
- Glossary has Ontology, Note, Slice, Domain (glossary.md:47-49,118-119,134,150) but not "context", the word the UI prints.

## 6. Tried to disprove
- "UI invents relations": false, none inferred. - "No accessible path": false, list + buttons + Escape. - "Status truncation hidden": false, count and badge (ContextGraph.tsx:174-188). - "Empty state misleads": hand-written says "thopus knows nothing of it" (ContextGraph.tsx:152), though its Units and `uses` are declared; true only of notes.
- UX audit rated the tab "none" for primary action and empty for daily jobs, "explainability": docs/ux-research/02-thopus-ui-audit.md:163 (older UI).
