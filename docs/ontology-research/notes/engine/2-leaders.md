# 2. Leaders other than Palantir, and whether to adopt one

As of 2026-12-25. Marks: [read] page, file or source code opened and it says this; [snippet] seen only in search results; [ran] I ran it here; [inference] mine. Numbers in () point to Sources.

**Verdict.** No product fits as it is. The two closest are both Apache-2.0 and both new: **OpenSysML** (a Go library that runs in process, with edges that carry behaviour) and **Apache HugeGraph Ontogeny** (YAML in Git, with governed actions and a React console). Build a small core of our own, copy their models, and first spend one time-boxed spike trying to prove that OpenSysML makes our core unnecessary.

## What we should take (ranked)

1. **A link type is a full type, not a line.** In KerML, the base language of SysML v2, an *Interaction* is both an association and a behaviour: it has ends, and it has steps (`login then authorize`) (1) [read]. TypeDB relations own attributes, join more than two things and take part in other relations (2) [read]. This is the owner's "edges carry behaviour", already specified.
2. **Actions are the only way to write.** Ontogeny runs each write through parameters, rules, policy, effects, audit (3) [read]. nano-onto adds `plan`, `why` and `replay`, simulated before anything is written (4) [read].
3. **YAML in Git, changed by pull request; tables and graph are compiled from it** (3) [read]. thopus already stores knowledge as files, so this is a small step [inference].
4. **Derive what can be derived; write by hand only what can't.** Scryer was launched in March 2026 as a visual C4 model that agents could read and modify (5) [read]. It now builds its map from packaging, imports and test results: "Nobody writes the map, so it cannot drift" (6) [read]. For us: "What we build" and its state are derived; Why, What happens and rules are authored [inference].
5. **A person checks the ontology, cheaply and early.** On 109 data units, human-verified ontologies helped every solver by 8.2 to 13.2 points; agent-built ones gave no significant gain, and imprecise ones misled (7) [read]. Our planner drafts ours, so this is our main risk [inference].
6. **Provenance and time on every edge.** DataHub's lineage edge has created/updated time and actor, a properties map and the query behind it (8) [read]. Graphiti gives facts validity windows and invalidates old ones instead of deleting them (9) [read].
7. **Every edge reads as a sentence.** Ossie requires a `verbalizes` pattern: `"{Store} ships to {Store:destination} in {NrDays}"` (10) [read]. That gives the UI readable edges without prose pages [inference].
8. **Layers are a view on types, not a wall.** ArchiMate 4 (April 2026 [snippet]) replaced "layer" with "domain", since "layer" was misread as a strict hierarchy, and moved behaviour into a shared Common Domain (11) [read]. Keep the 3D stack, let links skip planes, and test whether "What happens" is a plane or runs through all of them [inference].
9. **AI proposes, a person applies.** Fabric's ontology agent is "proposal-first" (12) [read]; Unity Ontology lets agents save drafts only (13) [read].
10. **Export, don't adopt, the standards.** Converters already map Ossie ontologies to and from OWL and SHACL (14) [read]. One exporter to Ossie gives interoperability without making RDF our model [inference].

## What to avoid

- **RDF/OWL as the core.** A 2026 paper argues it formalised truth but left out conditions, operations and coverage (15) [read]. Those are what we need.
- **A database as the source of truth.** TypeDB lists embedding as "planned" (2) [read]; TerminusDB is an HTTP server (16) [read].
- **Betting on an embedded graph database.** Kuzu was archived in October 2025; forks continue [snippet]. A map of a few hundred things needs only an in-memory index [inference].
- **LLM-extracted graphs as truth.** GraphRAG's own README warns indexing is expensive and that the code is a demonstration (18) [read].

## Open questions

- Would an ontology improve *software building*? OntologyBench tests data questions. I found no controlled test for coding agents.
- Can current models write our format reliably? For SysML v2 the only solid numbers are old and poor.
- Who does the human check, if the user won't read much? The check has to be visual and take seconds.
- Who is behind Ontogeny? I couldn't read its commit history.

## Comparison

"Files" means the model lives as text in Git. "?" means I didn't verify it.

| Product | Model | Edges: data / behaviour / time | Layers, scopes | Read/write API | Versioning, governance | UX | Agents | Licence | Today | Main weakness for us |
|---|---|---|---|---|---|---|---|---|---|---|
| **OpenSysML** (SysML v2) (20) | Parts, connections, actions, states, requirements | Yes / yes, runs state machines / simulated clock, no history | Packages, views | **In-process Go**, TS client; edits source | Files | VS Code diagram | MCP | Apache-2.0 | v0.14.1, 22 Dec 2026; 85 stars | Pre-1.0; SysML's size; no approvals |
| **Ontogeny** (3) | Objects, links, actions, functions, policies | **No own properties** / on actions / audit | Packages; semantic + kinetic | HTTP, MCP, CLI | Files, PRs, eval gates | React canvas, editable | MCP, approvals | Apache-2.0 | 0.3.0; 151 stars for whole repo | Python server; plain links |
| **nano-onto** (4) | Objects, links, actions, causal values | No own properties shown / rules on actions / replay | ? | Python library, MCP | File, checked migrations | Web console | MCP | MIT | First public 24 Nov 2026; 0.2.0 | Weeks old; one YAML file |
| **Fabric IQ ontology** (12) | Entities, relationships, metrics, rules | None in the how-to / rules are prose / no | Namespaces, inheritance | REST, MCP | Named versions, permissions | Canvas, dashboards | MCP, own agent | Proprietary | Preview; old version retires 31 Jan 2027 | Cloud only, being rebuilt |
| **Power BI models** (21) | Tables, relationships, measures | No / filter direction / no | Perspectives | MCP read/write (local one is GA) | TMDL files | **Best cross-filtering** | MCP | Proprietary | Very mature | Tables, not things and actions |
| **Unity Ontology** (13) | Domains, pages, classes, relationships | Cardinality / no / no | Flat domains | REST, MCP | Draft, published | ? | Drafts only | Apache-2.0 | Prototype, Dec 2026 | Data catalog |
| **Apache Ossie** (10) | Concepts, n-ary relationships, rules | Values as roles / constraints, derivations / no | Ontology is one of 4 spec layers | None (a format) | Files | None | `ai_context` | Apache-2.0 | 0.3.0.dev0, no stable release | Format only, moving |
| **TypeDB** (2) | Entities, relations, attributes | **Yes, n-ary, nested** / functions / no | Type inheritance | Server | Schema only | Studio | ? | MPL-2.0 | 3.15.0 | Server, not files |
| **TopBraid EDG** (22) | RDF, SHACL | Yes, RDF 1.2 reifiers / rules / ? | Asset collections | Server | **Strong workflows** | Forms, explorer | ? | Proprietary | 9.x, 2026 | Heavy, closed |
| **Stardog** (23) | RDF, OWL | SPARQL* / reasoning / ? | Named graphs | Server | ? | Voicebox chat | MCP, read-only | Closed, free tier | 12.1.4, Sep 2026 | Needs RDF skills |
| **GraphDB** (24) | RDF, OWL, SHACL | ? / reasoning / ? | Named graphs ? | Server | ? | Workbench | MCP [snippet] | Closed engine | Majority sold to Oakley, Aug 2026 | Free licence bars for-profit services |
| **metaphactory** (25) | OWL + SHACL [snippet] | ? | ? | Server | Git optional [snippet] | **Live multi-user canvas** | Built-in assistant | Proprietary ? | 6.0, Jul 2026 | Closed |
| **Protégé** | OWL | Axioms only | Imports | Desktop, plugins | Files | Expert tool | ? | Open source | 5.6.9 [snippet] | No actions, for experts |
| **LinkML** (26) | Classes, slots | Yes, by making the link a class / no / no | Imports | Python library | Files | None | ? | Apache-2.0 | 1.12.2, Dec 2026 | Schema only |
| **Neo4j** (27) | Property graph | Yes / no / no | None built in ? | Server | ? | Graph explorer | ? | GPLv3 or commercial | Very mature | GPL server, weak types |
| **TerminusDB** (16) | Typed documents | ? | ? | HTTP server | **Branch, merge, time travel** | ? | ? | Apache-2.0 [snippet] | v12; new maintainer since 2025 | Small, Prolog and Rust |
| **RelationalAI** (28) | Concepts, relationships, rules | ? / rules [snippet] | ? | Inside Snowflake | ? | ? | MCP [snippet] | Closed ? | 2.6.0, Dec 2026 | Snowflake only |
| **Cube, dbt MetricFlow** | Metrics, joins | No / no / time as a dimension | Views | Server or CLI | Files | None | ? | Apache-2.0, MIT parts | Mature | Metrics, no actions |
| **Backstage** (29) | Kinds, relations | **Only `type` and `targetRef`** | Domains, systems | Backend server | Files | Portal | MCP [snippet] | Apache-2.0 | Very active | Bare edges, goes stale |
| **DataHub** (8) | Entities, aspects | **Yes, with actor, time, query** / no / yes | Domains | Server | Change history ? | Lineage view | MCP reads and writes [snippet] | Apache-2.0 | 1.9, Dec 2026 | Data catalog, many services |
| **OpenMetadata** | Data assets | ? | Domains ? | Server | ? | Lineage | ? | Python package: Collate Community License | 2.1.2, Dec 2026 | Licence changed from what many assume |
| **Structurizr** (30) | C4 | Name/value properties, perspectives / ordered dynamic views / no | Fixed C4 levels | CLI, MCP | Files | Diagrams | MCP | Apache-2.0 | ? | C4, software only |
| **Capella** (31) | Arcadia method | Functional exchanges ? | **Proven perspectives: need, system, logical, physical** | Eclipse plugins | Files ? | Rich diagrams | ? | Open source | 7.1.0, Jul 2026 [snippet] | Desktop, heavy |
| **Graphiti / Zep** (9) | Episodes, entities, facts | Text facts / no / **validity windows** | Groups ? | Python library | History kept | None (Zep: cloud) | MCP | Apache-2.0 | 1.0.1, Dec 2026 | LLM decides the facts |
| **GraphRAG** (18) | Extracted entities | Text / no / no | Communities | Python | None | None | Retrieval | MIT | 3.3.0, Oct 2026 | Not a model anyone steers |

**Open source Palantir clones.** Several "OpenFoundry" repositories exist, mostly copies of each other [snippet]. The one I read says its Ontology Layer "has not been implemented yet" (32) [read]. foundry-ontology-open is a small MIT Python demo with an OWL export (33) [read]. Helix Foundry (Apache-2.0, 2.8k stars) turns company data into a graph [read]; I found no actions in it. None is credible as a base [inference]. Palantir's own `@osdk/maker` (Apache-2.0, 0.103.0, 17 Dec 2026) defines objects, links and actions in TypeScript (34) [read].

## The true leaders for our case, and one idea from each

1. **OpenSysML / SysML v2.** Steal: *an interaction is a link and a behaviour at once.*
   I wrote a small webshop model and ran it through the Go API [ran]. One connection held `perMinute`, `strength`, a constraint, a provenance tag and a two-state life cycle. It validated without errors, the state machine ran draft to live, and a "reorder under 5 s" requirement was judged against a part. First parse 0.84 s, repeat of the same file 60 microseconds. The binary was 87 MB.
2. **Ontogeny.** Steal: *one gate for every write, the same for people and agents.* In its source code a link has only source, target, cardinality and join (35) [read], so it is weak exactly where the owner wants strength.
3. **Microsoft (Fabric IQ and Power BI).** Steal: *one semantic model, many linked views.* Its model can be plain files that agents edit locally (21) [read].
4. **DataHub, with Graphiti for time.** Steal: *every edge knows who said it, when, from what, and until when.*
5. **Scryer.** Alpha, 126 stars, and not a product leader. It's here because it had our problem (agents, code, a map) and changed its mind. Steal: *status comes from evidence, never from a claim.* Its licence is FSL, not open source yet: take ideas, not code.

Nearly made it: TypeDB (edge model), Capella (planes from need to physical), nano-onto (small action engine, about 3,200 lines).

## Should we build at all?

**The strongest honest case against:**

1. *The software exists.* OpenSysML is Go, Apache-2.0, runs in process, stores text files, edits them through an API, and has a TypeScript client and an MCP server. It implements a formal OMG standard. That covers most of the wish list, apart from the UI, approvals and history.
2. *The benefit isn't proven.* Agent-drafted ontologies gave no significant gain (7). In a separate test on one small app, the format of the architecture spec barely mattered to a strong model (0.17 points spread for Sonnet), while having any architecture guidance mattered a lot (5.08 against 8.42) (36) [read; three runs per cell, no significance test]. Plain notes may be enough for the agents.
3. *Structured memory hasn't clearly won.* One study found no significant accuracy difference between Graphiti and the simpler mem0, with much slower loading (180 against 24 minutes) (37) [read].
4. *We'd own it all:* schema, migrations, editor, visuals and docs.

**Why I would still build a small core** [inference, except where cited]:

- SysML v2 describes engineered systems. "Any domain", for people who aren't engineers, means hiding almost all of it. Users and agents would still meet its syntax in files and errors.
- Agents were weak at it: 62% at best on a 2025 benchmark of 17 models (38) [read]. Newer models may be better.
- OpenSysML is pre-1.0. It agrees with the reference tool on 557 of 957 files and claims no certification (20) [read].
- Its gaps are our core: who may do what, approvals, provenance and change over time.
- The enforced part has a clearer payoff than the descriptive part. In nano-onto's own test, one small model (Qwen3-8B) broke prompt-only rules in 43% of episodes, and in none when code enforced them (4) [read; author's own benchmark, 27 requests].

**So:**

- **Build:** the type system (things, links, actions, rules, layers), validation, the action gate and the edge record. One Go package with a TypeScript twin generated from the same schema.
- **Don't build:** a database, a query language, a reasoner, a new interchange standard, a text-to-graph extractor.
- **Spike first,** with a stop rule: model the webshop in our format and in OpenSysML, let the planner write both, and compare valid output, tokens and how fast a person spots a planted mistake. If OpenSysML wins on two of three, adopt it behind our contract.
- **Prove value early:** run the same build tasks with today's notes, an unchecked ontology and a checked one. If the checked one doesn't win, the engine is a UI feature and should be sized like one.

## Which approaches failed, and why

| Approach | What happened | Why |
|---|---|---|
| Semantic Web in companies | Became scientific infrastructure, not the promised reasoning (15) [read] | No conditions, no operations, no declared coverage |
| Whole-system model-driven engineering | Rare; success is narrow and bottom-up (19) [read] | Gains of 20 to 30% often didn't pay for training and change |
| Automatic inference in the database | TypeDB 3 replaced rules with functions that run only when called (39) [read] | Stated reason: more abstraction and flexibility |
| Hand-kept catalogs | Backstage officials estimated 10% average adoption, reported in 2023 (17) [read] | YAML nobody updates, say rival vendors [snippet] |
| Agent-kept architecture maps | Scryer dropped them (5, 6) [read] | Drift |
| Fully automatic ontologies | At most 0.59 of 1; repairs didn't carry over to new questions (7) [read] | Weak grounding in real data |
| Strict layers | ArchiMate renamed them (11) [read] | Read as a hierarchy |

## Sources

1 KerML 1.1 beta 2, section 7.4.10: raw.githubusercontent.com/Systems-Modeling/SysML-v2-Release/master/doc/1-Kernel_Modeling_Language.pdf
2 typedb.com/features; version and licence from files in github.com/typedb/typedb
3 apache.googlesource.com/hugegraph-ai/+/refs/heads/ontogeny/ontogeny/ (README, docs/en/architecture/02 and 07); stars: github.com/apache/hugegraph-ai
4 github.com/JayLZhou/nano-ontology (README, docs/ontology-reference.md, docs/causal.md, benchmark/README.md)
5 hnshowcase.com/post/47398427/scryer-visual-architecture-modeling-for-ai-agents
6 github.com/aklos/scryer (README)
7 arxiv.org/abs/2612.10226, OntologyBench, 7 Dec 2026
8 DataHub source: metadata-models/.../com/linkedin/dataset/Upstream.pdl
9 github.com/getzep/graphiti (README)
10 github.com/apache/ossie, ontology/ontology.md, 0.3.0.dev0
11 bizzdesign.com/blog/archimate-4-changes, 20 Aug 2026
12 learn.microsoft.com/en-us/fabric/iq/ontology/overview (16 Oct 2026) and /how-to-create-relationship-types (17 Nov 2026)
13 github.com/unitycatalog/unitycatalog, branch `ontology`, docs/usage/ontology.md
14 docs.datahub.com/docs/standards/apache-ossie
15 arxiv.org/abs/2609.14121, one author, position paper
16 TerminusDB 12 release post, github.com/dfrnt-labs/terminusdb-docs-static, Dec 2025
17 techtarget.com/searchitoperations/news/366558592, 7 Nov 2023
18 github.com/microsoft/graphrag (README)
19 infoq.com/articles/the-state-of-practice-in-model-driven-engineering
20 github.com/Open-MBEE/OpenSysML, client/opensysml/README.md, pkg.go.dev; my test: engine/scratch2/ostest/
21 learn.microsoft.com/en-us/power-bi/developer/mcp/mcp-servers-overview, 4 Dec 2026
22 topquadrant.com/release-note/9-2
23 atlan.com/know/ai-agent/knowledge-graph/what-is-stardog (a competitor)
24 beri.net/article/oakley-capital-graphwise-acquisition-graphdb-license-not-open-source (secondary)
25 metaphactory.com/metaphactory-6-0, 14 Jul 2026
26 PyPI `linkml`; link-as-class: biolink.github.io/biolink-model/understanding-the-model
27 github.com/neo4j/neo4j README (licence); edge claims are general knowledge
28 docs.relational.ai; PyPI `relationalai`
29 Backstage source: packages/catalog-model/src/entity/Entity.ts
30 docs.structurizr.com/dsl/language; licence file in github.com/structurizr/structurizr
31 eclipse.googlesource.com/gerrit/www.eclipse.org/capella, arcadia.html
32 github.com/smilebank7/OpenFoundry
33 github.com/cloudbadal007/foundry-ontology-open
34 github.com/palantir/osdk-ts, packages/maker/README.md; npm `@osdk/maker`
35 ontogeny/server/ontogeny/core/models.py, class `LinkSpec`
36 arxiv.org/html/2608.21747
37 arxiv.org/html/2601.07978v1 (its tables and text disagree in places)
38 arxiv.org/abs/2508.03215, SysMBench, Aug 2025; that it tests SysML is from a search result
39 typedb.com/docs/reference/typedb-2-vs-3/diff

Release dates for LinkML, Graphiti, GraphRAG, MetricFlow, DataHub, OpenMetadata and RelationalAI come from PyPI, read on 2026-12-25. Table cells without a mark for Cube, Protégé, Neo4j, Power BI's edges and Capella's tooling are partly general knowledge.
