# 4. Edges in depth

Marks: [read] = I opened the page and it says this. [snippet] = only seen in search results. [inference] = my conclusion. [run] = I ran it here on our own files. All dates checked 2026-12-25.

## What we should take (ranked)

1. **An edge is an identity plus dated facts about it.** The link itself (kind, from, to) never changes. Everything that moves (accepted or not, strength, condition, measured rate, "seen running") is a dated fact pointing at the link. One mechanism then covers properties, time, evidence and live data. [inference; tested in the small script below]
2. **Behaviour on an edge means exactly four things: values, a condition, an impact rule, a measured flow.** An edge never *does* anything. If someone performs it, needs permission for it, or it takes time, it is an action.
3. **Store what people decide and what machines saw. Compute everything else.** On/off, confirmed/missing, stale, suspect and health are never written.
4. **Legal edges come from a table of (verb, from layer, to layer), not from distance.** Our main build edge, part *performs* action, already skips "What exists" in today's layer order. ArchiMate 4 (April 2026) dropped the word "layer" because people read a strict hierarchy into it.
5. **Eleven verbs are enough:** 5 in-plane, 6 cross-plane. Only two may be *written* across a skipped layer: `performs` and `constrains`. Every other long edge is *derived* and drawn as such.
6. **Derived edges are where the intelligence is.** From our three weak examples, one rule already gave 4, 5 and 4 part-to-part dependencies, 4 cases of a part writing data another part owns, and two dependency loops, none of which the ontologies stated. [run]
7. **Compare planned edges with observed edges**: confirmed, missing, unexpected. This is a proven 1995 idea and is what a factory needs most.
8. **Two clocks, but only pay for one.** The change log gives "when did we know" for free; "when was it true" is optional per fact.
9. **Separate scope from lens.** Scope changes what is *true* (production, test lab, a what-if). Lens changes what is *shown*. Mixing them is the usual mess.
10. **Links to links: only for rules and evidence, one level deep.** Three or more participants: make it a thing with roles.

## What to avoid

- **Edges that run code** (triggers, scripts on arrows). Two places would then hold behaviour. Actions already have a performer, a rule and permissions.
- **Letting a model silently close a fact.** Graphiti has an LLM compare new edges with related ones, then ends the older one, always preferring newer information [read, [paper](https://arxiv.org/pdf/2501.13956)]. For us a contradiction should be a proposal, not an edit. [inference]
- **General hypergraph or full reification.** Costs below.
- **Centrality scores on the stack.** Our models have about 25 nodes; ranks would be noise dressed as insight. [inference]
- **Suspect flags on every change.** Jama raises them only for fields an admin picks [read, [Jama](https://help.jamasoftware.com/ah/en/manage-content/coverage-and-traceability/relationships/clear-suspect-links.html)].
- **Trusting cardinality as enforced.** Palantir says its one-to-one cardinality is an indicator and "is not enforced" [read, [create a link type](https://www.palantir.com/docs/foundry/object-link-types/create-link-type/)]. We should enforce or not claim it.

## Open questions

1. Does the engine hold only the model ("Verdict judges Claim") or also live instances ("verdict 812 judges claim 77")? The schema fits both. I'd start with the model plus summary signals: volume and privacy change completely with instances.
2. Is a rule a fifth layer, or a node pinned to what it constrains? I assume pinned.
3. Should "What exists" and "What happens" swap or merge visually? Whatever order is chosen, some core edge skips.
4. Who may write observed facts, and how do we stop an agent marking its own edge "seen"? Needs a trust rule.

---

## Detail

### A. Our first edges, measured [run]

| Ontology | In-plane | Cross-plane | Part-to-part implied | Writes into another part's data |
|---|---|---|---|---|
| Fact checker | 10 | 55 | 4 | 1 group: Review console writes Statement, Verdict |
| Live sports | 14 | 68 | 5 | 2: Competition manager writes Match; Results writes Match, Match Event |
| Vulnerability response | 11 | 71 | 4 | 1: Decision writes Finding |

About 85% of edges already cross planes, but they are hidden as id lists inside actions and parts, with no identity, so nothing can be attached to them. In-plane edges exist only between things: goals, actions and parts have none. Two loops nobody saw: in the vulnerability case Findings intake and Context each read the other's data; in the fact checker, side panel, claim checker and transcript service depend on each other in a ring.

### B. Relationships as first-class entities

| Form | Gives | Costs |
|---|---|---|
| Property-graph edge | Type, direction, properties [read, [Neo4j](https://neo4j.com/docs/getting-started/appendix/graphdb-concepts/)] | An edge cannot be the endpoint of another edge [read, [Jakubowski et al. 2026](https://arxiv.org/pdf/2610.33499)]. Neo4j's advice for more than two ends is an intermediate node [read, [modelling designs](https://neo4j.com/docs/getting-started/data-modeling/modeling-designs/)] |
| RDF 1.2 reifier | Statements about a statement, even one not claimed true; several reifiers per statement | Still a Candidate Recommendation Draft, 16 Nov 2026; its data model is "atemporal" [both read, [RDF 1.2](https://www.w3.org/TR/rdf12-concepts/)]. Checking reifiers by shape is in SHACL 1.2, a Working Draft of 17 Dec 2026 [read, [SHACL](https://www.w3.org/TR/shacl12-core/)] |
| TypeDB relation | Many named roles; relations can play roles in relations [read, [TypeDB](https://typedb.com/docs/use-cases/hypergraph/index.md)] | A different database and query language; drawing is harder: no two-ended line [inference] |
| Association class or object-backed link | Palantir's answer: a middle object type backs the link and carries extra properties [read, same Palantir page] | You first create the middle type plus two link types [read, same page]: three definitions for one idea |
| Wikidata qualifiers | Property-value pairs on a statement, such as "as of" | Qualifiers must not modify other qualifiers, because meaning becomes ambiguous [read, [Help:Qualifiers](https://www.wikidata.org/wiki/Help:Qualifiers)] |

Query cost: in an October 2026 benchmark, standard reification was slower than RDF-star on every engine, by median factors of 1.02 to 3.94; named graphs ranged from faster to slower by engine [read, [SPARQLcirc](https://arxiv.org/pdf/2611.00128)]. A 2023 study instead found standard reification and named graphs performed well [read, [abstract](https://ebooks.iospress.nl/pdf/doi/10.3233/SSW230008)]. So the engine matters more than the form, and at our size neither matters. The real cost is modelling and explaining. [inference]

Take the *idea* of the RDF 1.2 reifier (a stable handle you attach facts to, where a link can exist without being asserted true), and store it as plain records.

### C. Time

- Graphiti keeps four timestamps per edge: when the system created and expired it, and when the fact began and stopped being true [read, [paper](https://arxiv.org/pdf/2501.13956), and current [`edges.py`](https://raw.githubusercontent.com/getzep/graphiti/main/graphiti_core/edges.py), whose docstring warns readers not to confuse `expired_at` with `invalid_at`].
- Fowler: if you can avoid bitemporal history, that is usually preferable, as it complicates a system significantly; retroactive corrections force it, and educating users is among the hardest parts [read, [Bitemporal History](https://www.martinfowler.com/articles/bitemporal-history.html)].
- We do need it occasionally: the vulnerability example's goal "Defensible, replayable decisions" asks "what did we know when we lowered this?" So keep an append-only log, and show users one time slider; "as known then" is a switch for audits. [inference]
- Expiry differs by source. Observed facts carry a shelf life and go **stale**. Decided facts don't age; they become **suspect** when an endpoint changes. PTC marks downstream traces suspect automatically and requires clearing by hand [read, [PTC](https://support.ptc.com/help/rvs/r13.5.0.0/en/IntegrityHelp/int-user/client_docs_managing_suspect_trace_relationships.html)].

### D. Multilayer network theory

What it says [read, [Kivelä et al. 2014](https://arxiv.org/pdf/1309.7233)]: nodes live in layers; a layer combines "aspects" (such as relation type and time). Edges are intra-layer or inter-layer. A network where each node sits in only one layer is "layer-disjoint" and equivalent to a node-coloured network.

**That is us, and it matters:** a goal never reappears in the parts layer. Much of the famous mathematics is for multiplex networks, where the same node repeats in every layer. The paper states most diagnostics it reviews were defined for multiplex, single-aspect cases. So borrow the vocabulary, not the measures. [last two sentences: read, then inference]

Worth using [inference]:
- **The block matrix** (their supra-adjacency): layers by layers, counting edges per cell. An empty or thin cell is a scope hole. A good clickable heat map.
- **Spread:** how evenly a node's edges cover the planes. The literature's participation coefficient separates true cross-system nodes from local hubs [read, [2025 review](https://arxiv.org/html/2511.23371v2)].
- **Cross-plane reach:** what a change touches.
- **Scope and time as further aspects:** there the *same* edge does repeat, so comparing copies is valid.

Aggregating layers can discard valuable information and distort properties, and the inter-layer edges disappear [read, Kivelä]. Against the stack: some layers can be merged with little loss, some cannot [read, [reducibility](https://arxiv.org/abs/1405.0425)]. If two of our planes always change together, merge them.

### E. Behaviour: what "an edge has behaviour" means

| Source idea | What we take |
|---|---|
| Statecharts: a transition has an event and a condition, and may contain actions [read, [SCXML](https://www.w3.org/TR/scxml/)] | The condition. Leave its actions out |
| Petri nets: arcs join places and transitions; happening lives in the transition [read, [Scholarpedia](http://www.scholarpedia.org/article/Petri_net), second half inference] | Our actions are the transitions; `reads` and `changes` are the arcs |
| iStar contributions: make, help, hurt, break [read, [iStar 2.0](https://arxiv.org/pdf/1605.07767)] | Direction and strength on `serves` and `influences` |
| iStar and-/or-refinement; KAOS goal conflicts and obstacles [read, iStar and [KAOS](https://www.objectiver.com/fileadmin/download/documents/KaosTutorial.pdf)] | `refines` with all/any; "hurts" for conflicts |
| Causal loops: polarity and delay; Richardson argued the usual polarity definitions are inadequate [snippet] | A sign only. No simulation |
| Kiali: edge colour is request health, speed is response time, graph can be replayed [read, [Kiali](https://kiali.io/docs/features/topology/)] | Measured flow, shown as motion |
| Reflexion models: convergence, divergence, absence [read, [RMTool](https://www.cs.ubc.ca/~murphy/software/rmtool/reflexion-graph.html)] | Confirmed, unexpected, missing |

Caution: i* is one of the most influential goal languages, yet a 2025 study calls it complex, with low industry adoption, and poorly understood by novices [read, [study](https://arxiv.org/html/2511.06110v1)]. Take two words from it, not its notation.

**Edge, action or thing? Ask in order:**
1. Does somebody do it, or does it need permission or take time? **Action.**
2. Does it have three or more participants, its own life cycle, or do people talk about it by name? **Thing** (Dispute, Exception, Match). Keep a derived shortcut edge.
3. Otherwise **edge**.

### F. Context

- Named graphs look like the answer, but W3C notes "no agreed formal semantics exists" for RDF datasets [read, [note](https://www.w3.org/TR/rdf11-datasets/)]. Define ours tightly.
- Palantir describes a Scenario as a "fork" or "branch" of the data produced by applying actions [read, [Scenarios, legacy page](https://www.palantir.com/docs/foundry/workshop/scenarios-overview/)].
- Rule for us: an edge's **meaning** never varies by context. Its facts may (scope), its appearance may (lens). If the meaning differs, it is two edges. [inference]

### G. Stored against derived

Palantir computes derived properties through up to three link hops, and a derived property cannot take its value from another derived property [read, [docs](https://www.palantir.com/docs/foundry/object-link-types/derived-properties/)]. Good limits to copy: they keep every answer explainable. ArchiMate separates certainly valid derivations from potential ones [snippet; spec is login-gated]. We need the same honesty: a derived edge shows its path.

### H. The typed set

**In-plane** (change rules: peers, cycles checked)

| Plane | Verb | Carries |
|---|---|---|
| Why | `refines` | all / any |
| Why | `influences` | helps or hurts, strength |
| Happens | `leads to` | condition, delay |
| Exists | `relates` + a domain verb ("judges") | cardinality, condition, any domain properties |
| Build | `uses` | contract, measured calls and errors |

**Cross-plane** (change rules: coverage and ownership checked)

| Verb | From, to | May skip? |
|---|---|---|
| `serves` | action, goal | Adjacent |
| `reads`, `changes` | action, thing | Adjacent |
| `owns` | part, thing | Adjacent; exactly one owner |
| `performs` | part, action | **Yes, written.** Work and data are both direct duties of a part; routing through data would lose who does what |
| `constrains` | rule, any node or link | **Yes, written.** A rule such as "never store raw video" binds a part directly |

**Derived, may skip, never written:**
- part *answers for* goal = performs, then serves
- goal *depends on* thing = serves, then reads/changes
- part A *uses* part B = A performs an action that reads or changes what B owns

If someone wants to write "part serves goal", the engine asks *through which action?* That question is the missing scope.

They do need different types and rules: in-plane edges explain how one layer works, so check cycles and order. Cross-plane edges justify one layer by another, so check for holes, double owners and orphans.

### I. THE PROPOSAL

```ts
type LinkKind = {                       // the ontology's grammar
  verb: string; inverse: string
  allowed: [fromLayer: Layer, toLayer: Layer][]
  many: '1-1' | '1-n' | 'n-1' | 'n-n'   // enforced, or reported as a hole
  props?: Record<string, PropType>
  impact?: 'from' | 'to' | 'both'       // which end turns suspect when the other changes
  derive?: { path: string[], maxHops: 3 } // present = nobody may write it
}
type Link  = { id: Id; kind: string; from: Id; to: Id }   // `to` may be a link only for `constrains`
type Fact  = {                          // append-only; about a node or a link
  about: Id; field: string; value: Json
  basis: 'decided' | 'observed'         // person or agent, versus machine
  scope?: Id                            // absent = true everywhere
  from: Time; until?: Time              // when it is true
  recorded: Time; by: Id; because?: Id[] // when we learned it, who, evidence
  goodFor?: Duration                    // observed only; then stale
}
type Scope = { id: Id; parent?: Id }    // production, test lab, what-if
type Lens  = { id: Id; kinds: string[]; fields: string[]; colour?: string; width?: string; motion?: string }

// the read call; `known` defaults to now
look(link, { scope, at, known }) => {
  standing: 'proposed' | 'accepted' | 'rejected'
  presence: 'planned' | 'confirmed' | 'missing' | 'unexpected'   // plan compared with observation
  backing:  'claimed' | 'backed' | 'refuted'                     // for serves/influences, never "seen"
  on: true | false | 'unknown'                                   // the condition (field `when`)
  trust: 'fresh' | 'stale' | 'suspect'
  props, why: FactId[]                                           // always explains itself
}
```

Conditions are small declarative tests over the two ends' facts (`control.state = confirmed`). No code, no side effects. Unknown stays unknown, never "on". The nearer scope wins, then the newest fact. Writes go through actions that append facts, so an agent can *propose* a link and a person can accept it.

**Worked example.** Computed by `engine/scratch4/edges_demo.py`. Edges come from our ontologies; dates, numbers and scopes are invented. 1 March = planned; 1 June = running.

| Edge | Direction | Context | 1 March | 1 June |
|---|---|---|---|---|
| Claim checker **performs** Verify claim | Cross, skips | Everyday | planned | confirmed, 42 of 42 tests |
| | | Election week | planned | same |
| Verify claim **serves** Honest verdicts | Cross | Everyday | claimed | backed: 91% cite a primary source |
| | | Election week | claimed | backed: only 78% |
| Verdict **judges** Claim | In-plane | Everyday | planned | confirmed |
| | | Election week | planned | confirmed, **suspect**: claim edited after review |
| Statement **shows** Verdict | In-plane | Everyday | planned | confirmed, always on |
| | | Election week | planned, unknown | **off**: needs a reviewed verdict |
| Control **blocks** Path | In-plane | Production | planned, off: only claimed | confirmed, on; control ends 1 Sept |
| | | Test lab | planned, off | still planned, off |
| Decide priority **changes** Finding | Cross | Production | planned | confirmed, 310 a day |
| | | Test lab | planned | confirmed, 4 a day |
| Decision part **uses** Findings intake (derived) | In-plane | Production | planned | confirmed |
| | | Test lab | planned | **missing**: no call seen |
| Rule "fresh evidence only" **constrains** *Control blocks Path* | Link on link | Production | no evidence, holds it off | met |
| | | Test lab | holds it off | holds it off |

Second clock: on 12 June we learn the control was off from 3 June. Asked about 5 June *as known then*, the edge is on. Asked *as known now*, it is off. That is the audit answer the vulnerability system promises.

**Left out:** code on edges; general links to links; hyperedges; simulation; probabilities; edge inheritance; per-edge permissions; centrality; history diffs between scopes; automatic contradiction closing.

**Strongest argument against it:** a generic `Fact` table is entity-attribute-value storage under a nicer name. It moves type safety from the schema into the engine, makes "show me this edge now" a computation, and invites facts nobody maintains. A plain typed edge with six fields, versioned in Git, would give perhaps 80% of the value: it lacks scopes, live signals and "as known then". My answer: enforce fields through `LinkKind.props`, cache the current view, and expose only `look()`. But if version one has no live signals, **ship the plain edge with a stable id first** and add facts later; the id is the one choice that is costly to retrofit. [inference; the 80% is a guess]

A second risk: most value depends on observed facts. If the factory never feeds test and runtime results back, every edge stays "planned" and this is again a nicer drawing.

### Sources on layers
ArchiMate 4 was released on 27 April [2026] [read, [Open Group](https://www.opengroup.org/The-Open-Group-Announces-ArchiMate%C2%AE-4-Specification); the page omits the year]. It replaces "layer" with "domain", since the layered structure was misread as strict hierarchy, and adds multiplicity to relationships [read, [Alfabet/Bizzdesign, Aug 2026](https://alfabet.com/blog/archimate-4-changes), a vendor].
