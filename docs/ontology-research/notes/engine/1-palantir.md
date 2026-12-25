# Palantir's Ontology as the reference for our engine

Read 2026-12-25. `B/` = https://www.palantir.com/docs/foundry/ . `C/` = https://community.palantir.com/t/ (forum, not official). OSDK types were read from the npm packages `@osdk/api`, `@osdk/client`, `@osdk/react` 2.107.0 and `@osdk/maker` 0.103.0 (published 2026-12-17, Apache-2.0).
**[read]** = page opened and says this. **[inference]** = mine. Adds to the four older `palantir-*.md` notes. Nearly all of it is Palantir describing its own product; screenshots read only as alt text.

## What we should take (ranked)

1. **One guarded way to write: named actions, for every caller.** UI, agents and operator call the same verb, can ask "would this be allowed?" first, and get back per-rule results plus the edits.
2. **A sandbox the reader can't tell from the real thing (scenario).** Same client, same queries, same actions; list what changed; find conflicts; merge through one guarded action. Best steering primitive for planner agents: propose a plan as a fork, not as text.
3. **An unloaded query as the shared currency (object set).** Every view takes one in and gives one out (selection, filter). That, not chart quality, is what makes linked views possible.
4. **Typed code generated from the model**, with the model also definable in TypeScript. Palantir's own newest path is code-first.
5. **Edges styled from data**: colour, width, label, badge for events on the edge, visible only while the event runs. Vertex already does this in 2D.
6. **Time as a control over the whole view**: cursor, range, playback, everything restyles.
7. **Paths as a query with a plan**: typed steps, direction, repeat, skip, filter on link data, preview before running, warn when the answer is cut short.
8. **Generated defaults first**: every type gets a usable page and explorer with no configuration.
9. **"What breaks if I change this?" as a first-class graph** over types, actions, rules and consumers.
10. **A throwaway local engine with seed data for tests and preview.** Palantir ships one.

## What to avoid

- **Making edges second-class.** This is Palantir's real weakness for us: a link has no identity, value, state or time of its own (section 2). Copied as is, the owner's main wish becomes a workaround.
- **Copying the service split.** Funnel, object databases, set service and metadata service exist for scale and source sync.
- **String tags that change behaviour** (type classes such as `vertex:link_primary_direction`). Untyped, scattered, many deprecated.
- **Expecting layers or 3D from Palantir.** I found neither for the ontology (section 6). Those parts are our own design and need their own proof.
- **Several overlapping graph tools.** Vertex, Machinery, Workflow Lineage, Autopilot, Data Lineage and Solution Designer each draw their own graph. Use one graph with several lenses.
- **History as an opt-in.** Theirs is off until enabled, misses pipeline changes, and is deleted when switched off.

## Open questions

1. Is every edge a record with its own id (my recommendation), or only those that carry data? A mix forces queries to handle two shapes.
2. Do scenarios need branch-like definitions too? Palantir separates them: branches change types, scenarios change data. An idea being shaped changes both at once.
3. Is "as it was on date X" required? Palantir's scenarios explicitly can't do it. An append-only change log would give it to us cheaply if chosen from day one.

---

## 1. The parts of the engine, and which we need

The backend is several services with three jobs: manage definitions and sources, answer queries, orchestrate writes. [read] B/object-backend/overview/

| Palantir part | Job [read, same page] | Embedded engine [inference] |
|---|---|---|
| Ontology Metadata Service | defines object, link and action types | **Need**: the type registry, versioned in Git |
| Object databases | store and index objects | **Need, tiny**: one store, indexes in memory |
| Object Set Service | search, filter, aggregate, load; saved sets static or dynamic | **Need**: a query module |
| Actions | apply edits under conditions; optional log | **Need**: the only writer |
| Object Data Funnel | merges sources and user edits into the index | **Mostly drop**; keep small one-way importers |
| Functions | logic used by apps and actions | **Need**: registered functions in process |
| (inside the clients) subscriptions, cache | push changes, keep views in step | **Need**: change events from the action module |

The stated reason for splitting indexing from querying is horizontal scaling. [read] same page

**Strongest evidence for the embedded shape:** SuperRepo (Beta since August 2026) starts a "local embedded Ontology server" with a fresh database filled from TypeScript seed files. Actions and functions run against it, and so can integration tests. It is "an approximation" of the real behaviour, and its data is thrown away on restart. [read] B/superrepo/core-concepts/ , B/superrepo/advanced-workflows/ , B/announcements/2026-08/

## 2. Links, and what a Palantir link can't do

Three storage kinds: foreign key, join table, or a **backing object type** in the middle. [read] B/object-link-types/create-link-type/
As code [read: `@osdk/maker` README]:

```ts
const aircraftToFlightsLink = defineLink({
  apiName: "aircraftToFlights",
  many:   { object: aircraft, metadata: {...}, linkToIntermediary: aircraftToManifestLink },
  toMany: { object: flight,   metadata: {...}, linkToIntermediary: flightsToManifestLink },
  intermediaryObjectType: manifest,   // pilot, first mate, ... live here
});
```

So data on one relationship costs one object type plus **three** link types. Guidance: use this when the relationship has dates, roles or status, and let each workflow show either the direct or the detailed view. [read] B/ontology/ontology-structural-guidance/

| Wanted from an edge | Palantir | Status |
|---|---|---|
| Properties | only through a backing object | [read] create-link-type |
| Own identity | loading links yields `{source, target, linkType}`, nothing else | [read] `@osdk/api` ObjectSetLinks |
| Changed by an action | rules on links take only object references: create or delete, and only many-to-many. Otherwise edit the foreign key or the backing object | [read] B/action-types/rules/ |
| Valid from/to, history | not a link feature; put dates on the backing object | [inference] absent from the metadata list, B/object-link-types/link-type-metadata/ |
| State, condition, strength, flow | not a link feature | [inference] same |
| Cardinality enforced | one-to-one is only an indicator | [read] create-link-type |
| Meaning of direction | both sides named; arrow direction is a type class read by Vertex | [read] B/vertex/graphs-display-options/ |
| More than two ends | exactly two sides | [read] create-link-type |
| Live updates on links | experimental, named `NOT_SUPPORTED_YET`; reports ADDED or REMOVED | [read] `@osdk/api` subscribeToLinks |
| Traversal returns the edge | returns the far objects only (a semi-join) | [read] B/ontologies/oss-limitations/ |

Users feel it. A 2024 request asked for real edges with properties; the asker had faked them with Entity and Relationship types and called it "very cumbersome". [read] C/1045 . Another user reported in January 2026 that computed values on object-backed edges fail in Vertex unless loaded elsewhere first. [read] C/5887

**For the counter-argument:** a backing object is honest modelling. If a relationship has a life of its own it often deserves a name ("Staffing", "Booking"), and it then gets actions, logs, rules and pages free.
**Recommendation [inference]:** keep that benefit without the cost. Give every link a stable id and make a link type able to declare properties, states and actions like an object type. Allow a link to be promoted to a thing when it needs links of its own.

## 3. Interfaces, actions, functions, derived properties, object sets

Definitions are in the older notes. New or design-relevant here:

- **Interfaces describe links too**: target, ONE/MANY, required or not. An interface target means "anything that is a Facility links to anything that is an Alert". [read] B/interfaces/interface-link-types-overview/ . This is the closest native tool to our layers: an interface per layer, with permitted links between them [inference].
- **Derived properties can describe an edge end from its neighbours** (count, average, collect), computed at query time, up to 3 hops if defined in the ontology (Beta). Above about 10,000 objects per query, latency may call for stored copies. [read] B/ontology/derived-properties/ , B/ontology/ontology-structural-guidance/ . We are far below that: derive freely [inference].
- **An action's guard can depend on context**: rules may be looser inside a scenario than on live data. [read] B/ontology/overview-ontology-scenario/ . Good for agents: experiment freely, merge strictly.
- **A function that edits must declare what it touches**: `Edits.Object<Employee> | Edits.Link<Employee, "assignedTickets">`. [read] B/functions/typescript-v2-ontology-edits/ . Such declarations let a tool draw which verb touches which thing [inference].

## 4. The read/write API

Real code, all from B/ontology-sdk/typescript-osdk/ unless marked. [read]

```ts
// read: lazy set, filter, follow a link, combine
const reviews = client(Restaurant).where({ restaurantName: { $isNull: false } }).pivotTo("reviews");
const both = highlyReviewed.intersect(named);          // also union, subtract
const stats = await client(Restaurant).aggregate({
  $select: { $count: "unordered", "numberOfReviews:avg": "unordered" } });

// write: only through an action
const result = await client(addReview).applyAction(
  { restaurantId: "restaurantId", reviewRating: 5, reviewSummary: "It was great!" },
  { $returnEdits: true });    // or { $validateOnly: true }, from @osdk/api Actions.d.ts

// follow changes (B/ontology-sdk/typescript-subscriptions/)
const sub = client(Country).where({ population: { $gte: "1000000" } })
  .subscribe({ onChange: u => u.state /* ADDED_OR_UPDATED | DELETED */, onOutOfDate: () => {} });

// sandbox (B/ontology/osdk-scenario/)
const scenario = await createScenario(client);
await scenario(addReview).applyAction({ ... });         // main data untouched
await client(applyScenario).applyAction({ scenario });  // guarded merge
```

What is good:
- The write answer lists each submission criterion and parameter with its result, plus typed edits. An agent can read why it was refused. [read]
- React hooks share one cache; an action refreshes every view that holds an affected object, and expected results can be shown before confirmation. [read] B/ontology-sdk-react-applications/osdk-react/ , `@osdk/react` docs
- `onOutOfDate` admits a missed update and tells the client to reload. Copy this. [read]

What is weak:
- You can't subscribe to a set reached by following a link, and only one subscription per query may be active. [read] subscriptions page
- Loading links is still `experimental_asyncIterLinks`, may return stale keys, and truncates above 100,000 per page. [read] `@osdk/api` ObjectSet
- Scenario support: the docs still call it experimental and import it from `unstable-do-not-use`, while the current package exports it normally. Conflict and rebase calls remain beta. [read] Copy the idea, not the signature.

**Go gap [inference]:** the documented SDKs are TypeScript, Python and Java, others through OpenAPI (older notes). Our operator is Go and our UI TypeScript, so the contract must be language-neutral (schema plus JSON shapes) with generated Go and TypeScript, not a TypeScript library with ports.

## 5. Governance: only what matters here

- **Scenario and branch are different tools**: a branch is for builders changing the workflow, a scenario for users and agents changing data. Scenarios expire within 31 days unless renewed, rebase every 10 minutes, can't be nested, and lose access to a type whose schema changes. They "cannot provide a snapshot of your Ontology at a historical point in time". [read] B/ontology/overview-ontology-scenario/ , B/ontology/osdk-scenario/
- **A scenario can be an object**: owner, status Draft / In review / Approved / Rejected, reviewer, each transition an action with its own guard, approval and merge in one step. [read] B/ontology/persisted-scenario/ . A complete review flow built from the ontology's own parts.
- **History is thin**: starts when enabled, ignores source-side changes, permanently deleted when disabled. [read] B/object-edits/user-edit-history/
- **Usage** (reads, writes, users, 30 days) covers object types **and link types**. [read] B/ontology-manager/view-usage/ . For us: count which types and edges agents actually read, and prune the rest [inference].

## 6. The tools, and why they are more than pictures

- **Ontology Manager** (definitions). A type's page puts together metadata, properties, actions, a clickable link graph, dependents, data and usage; new links are created from the graph. [read] B/ontology-manager/overview/ . Type-level only and local; I found no whole-ontology map there.
- **Object Explorer** (find). Charts *are* the filters: one per prominent property by default, including properties of linked objects; click to keep or exclude. Pivot turns "these airports" into "their flights". Two sets can be compared in every chart. Actions run on the result. [read] B/object-explorer/explore-charts/ , /pivot-linked/ , /compare-object-sets/ . Insight now extends it with step-by-step analysis paths. [read] B/insight/overview/
- **Object Views** (one thing). A standard page for every type with no setup, plus custom ones, in full and panel size. [read] B/object-views/overview/
- **Vertex** (the graph). [read] B/vertex/graphs-display-options/ , /explore-object-relationships/ , /timeline/ , /embed-graph-workshop/
  - A "backing" object is folded into the edge; many can fold into one edge. Click the edge to see its properties.
  - Edge colour, width, label and arrows come from data; badges count linked events on the edge.
  - Time cursor and playback; things outside the range fade instead of disappearing.
  - Same graph, several saved styles ("carrier performance", "customer satisfaction").
  - Hand-drawn edges can exist without being links, clearly separate from the model. [read] B/vertex/diagrams/
  - Scenario results appear beside current values on the node. [read] B/vertex/scenarios-getting-started/ . The older model-chaining workflow is being sunset. [read] B/vertex/scenarios-overview/
- **Search Around V2** (GA November 2026): steps, "any type", link direction, loops, skips, filters on object-backed links, path preview, partial-result warnings. [read] B/vertex/saved-search-around-v2/ , B/announcements/2026-11/
- **Workshop** (compose). Widgets don't know each other; they share variables. A chart writes a *filter variable*, tables read it. Map selection is two-way. A lineage graph shows which widget drives which. [read] B/workshop/object-set-filter-variables/ , B/workshop-widgets/map/ , B/workshop/concepts-variables/ . **This is the Power BI mechanism.** Cost: events don't wait for dependent values to update, and Workshop can't force them to. [read] B/workshop/concepts-events/
- **Machinery** (process). Edges are state transitions with measures; edge thickness shows frequency; selecting an edge returns the objects that took it; deviations from the model are flagged. [read] B/machinery/analyze-and-monitor/
- **Autopilot** animates dotted lines on edges where work is running now. [read] B/autopilot/workbench-graph/
- **Workflow Lineage** (impact). One graph from data to apps; recolour it by permissions or failure rate; bulk fixes from the graph. Automatic expansion stops near 800 nodes, and links are hidden until you select a node. [read] B/workflow-lineage/getting-started/ . Users first needed to understand what they had, before building. [read] C/5575

**The pattern [inference]:** each is a tool because of the same five things: live instances, selection as output, actions in place, time, and a what-if copy.

### Layers and scopes
- "Layers" in Vertex and Map are **styling groups** of nodes, not levels of meaning. [read] graphs-display-options, B/map/layer-management/
- Scopes are flat: ontology = space, projects for permission, object type groups as labels for search. [read] B/object-link-types/type-groups/
- Nesting exists only locally: process containers in Machinery, groups in Solution Designer, and a `hierarchy.parent` type class for breadcrumbs. [read] B/machinery/draw-a-graph/ , B/solution-designer/diagrams/ , B/object-link-types/metadata-typeclasses/
- [inference] Nothing answers "why does this exist?" by moving up a level; goals would be just another object type.

### 3D
- 3D is used for things that are physically 3D: Vulcan shows CAD models and point clouds (announced September 2026), and Map has a 3D mode with altitude. [read] B/vulcan/overview/ , B/announcements/2026-09/ , B/object-link-types/metadata-typeclasses/ , B/map/application-styles/
- In a text search of about 500 pages I found no 3D view of an ontology or graph. [inference from absence]
- **Against our obvious choice:** a company with this much graph tooling chose flat canvases, folding, recolouring and filtering. Not proof that 3D fails, but the 3D stack should share selection with flat views, and every task must also work flat.

## 7. Using it with agents (new since the older notes)

- Agents and people share commands and selection: an app can pass its current selection to an agent, and an agent can operate the app the person is looking at. [read] B/cross-app-interactivity/overview/ .
- Actions carry a separate description for agents, yet the documented example puts "search first, then create" in a prose skill outside the ontology. [read] B/ontology-mcp/mcp-tools-and-agent-configuration/ . Better: a rule on the action that refuses duplicates and says so [inference].
- Autopilot's graph separates human from automated steps. [read] B/autopilot/workbench-graph/

## 8. What fits us, and what is enterprise weight [inference]

| Keep | Shrink | Drop |
|---|---|---|
| Typed things, links, actions; guards with human messages | Status: draft, active, retired | Row/column security, markings, organisations |
| Object sets, traversal, aggregation | Branch + scenario → one "proposal" fork | Funnel, streaming, Spark, materialisations |
| Validate, apply, returned edits, change events | Edit history + action log → one append-only log | Marketplace, release channels, multi-ontology migration |
| Scenario, diff, conflicts, guarded merge | Interfaces: layer and shape contracts only | Usage billing, migration deadlines |
| Generated Go and TypeScript, seed data | Importers one-way, for code and cluster facts | Low-code app builder (offer fixed linked views first) |

Enterprise-looking but worth keeping: impact analysis (agents change things fast) and conflict checks (several agents write at once).

**Most likely to be wrong:** that Palantir has no time or state on links. That rests on absence from the metadata list, SDK types and rules pages, not on a Palantir statement. Gotham, a separate product with its own Graph, was not read and may differ.

**Not covered:** Gotham, videos, screenshots, field evidence of how well these tools work.
