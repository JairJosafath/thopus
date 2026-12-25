# Palantir Foundry Ontology: the semantic layer

Read from Palantir's public docs on 2026-12-24. Every claim is followed by its page. `B` = `https://www.palantir.com/docs/foundry`.
**[INFERENCE]** marks my reading, not a docs statement. Quotes are exact. Action/function, governance and AI pages were out of scope and only touched where they bear on the semantic model.

## 1. Why have an ontology (Palantir's reasons)

- Definition: "an operational layer for the organization" sitting on datasets, virtual tables and models, connecting them "to their real-world counterparts". It holds "semantic elements (objects, properties, links) and kinetic elements (actions, functions, dynamic security)". B/ontology/overview/
- "Far beyond data cataloging or schema design solutions": rich metadata plus granular security and governance for all changes. B/ontology/overview/
- "The Ontology represents the decisions in an enterprise, not simply the data." A decision = Data + Logic + Action + Security. B/ontology/why-ontology/
- Nouns and verbs: data elements are "the nouns", actions "the verbs". Semantics alone are "valuable, but ultimately limited" unless executed decisions sync back to operational systems. B/ontology/why-ontology/
- Closing the action loop "is what distinguishes an operational system from an analytical system". B/ontology/why-ontology/
- Captures decision data: when a decision was made, atop which data version, through which application ("decision lineage"), usable for learning and agent memory. B/ontology/why-ontology/
- For agents: same objects, logic and policies as humans; "go beyond the data-centric limitations of retrieval-augmented generation"; AI usage "remains anchored in the reality of the enterprise". B/ontology/why-ontology/
- For models: interpretability (results are properties of real-world concepts), economies of scale (one forecast reused), connectivity ("single source of truth ... not just in terms of data, but also in terms of logic"). B/ontology/models/
- These are vendor claims; the "why" page's evidence is a fictional worked example (Onyx Incorporated). [INFERENCE on weight]

## 2. The concepts at a glance

"An Ontology is a categorization of the world." Object type = entity or event; property = characteristic; link type = relationship between two object types; action type = how an object type can be modified. B/ontology/core-concepts/

| Dataset | Ontology |
| --- | --- |
| Dataset | Object type |
| Row | Object |
| Column | Property |
| Field | Property value |
| Join | Link type |

(table from B/ontology/core-concepts/)

- An ontology is an artifact storing object types, link types, action types, interfaces, shared properties and object type groups; mapped 1:1 with a space; private to one organization or shared. Links across ontologies are not supported. B/ontologies/ontologies-overview/ , B/object-link-types/link-types-overview/
- Several teams should share one ontology: "Working with other teams is not a reason to create a second ontology." B/ontologies/ontologies-overview/
- Data types are "inspired by similar concepts in RDF, OWL and XSD". B/object-link-types/type-reference/ The pages read describe no OWL-style reasoner or inference. [INFERENCE from absence]

## 3. Object types

Fields (B/object-link-types/object-type-metadata/ unless noted):

| Field | Meaning | Must be set to save? |
| --- | --- | --- |
| ID | unique id used by app config; lowercase, digits, dashes; not editable after creation | yes |
| RID | auto-generated platform id | auto |
| Display name | shown to users | yes |
| Plural display name | shown for many | yes |
| API name | name in code; default inferred from display name | yes |
| Backing datasource | source of values | yes, unless created without one (action-populated) |
| Primary key (property) | unique identity | yes |
| Title key (property) | display name of each object | yes |
| Description | explanatory text shown to users | **no** (not on the mandatory list) |
| Aliases | "Additional terms that will find this object type when users search" | no |
| Icon | picture and colour | not listed as mandatory |
| Groups | labels | no |
| Visibility | prominent / normal (default) / hidden | default |
| Status | default experimental | default |
| Index status | success / failed / not started | system |
| Writeback | whether user edits are enabled | - |

- Mandatory list, aliases, ID rules: B/object-link-types/create-object-type/ (Troubleshooting > Mandatory object type fields). ID immutable: B/object-link-types/edit-object-type/
- The metadata reference page omits aliases, though the create page has them. Doc gap.
- At least one property is required, because a primary key is. B/object-link-types/create-object-type/
- API name rules: PascalCase, alphanumeric, 1-100 chars, unique across object types. Reserved words: ontology, object, property, link, relation, rid, primaryKey, typeId, ontologyObject. The same page contradicts itself: Naming guidelines say alphanumeric only; the later checklist also allows underscores (and for properties says "valid Unicode"). B/object-link-types/create-object-type/
- A datasource backs only one object type (error `DatasetAndBranchAlreadyRegistered`). B/object-link-types/create-object-type/
- Missing description is not blocked, but the cleanup tool flags it ("Description missing"), for object types only, not their properties. B/ontology-manager/cleanup/

## 4. Properties

Fields (B/object-link-types/property-metadata/): ID, display name, description, RID, status, API name, keys (title/primary), base type, value formatting, conditional formatting, type classes, render hints, visibility. Optional extras elsewhere: required toggle, edit-only toggle, value type, shared property association, reducer.
Must be set to save: property ID, display name, API name, backing column (unless populated only by actions). B/object-link-types/create-object-type/

- API name: camelCase, unique within the object type, 1-100 chars. B/object-link-types/create-object-type/
- Base types: String, Integer, Short, Date, Timestamp, Boolean, Byte, Long, Float, Double, Decimal, Vector, Array, Struct, Media Reference, Time Series, Geotemporal Series, Attachment, Geopoint, Geoshape, Marking, Cipher. B/object-link-types/properties-overview/
- Primary key: unique, should be deterministic. Non-deterministic keys lose edits and links, since edits attach to the key. B/object-link-types/create-object-type/ Floats, arrays, structs, geo types and time series can't be keys; dates and Long "discouraged". B/object-link-types/properties-overview/
- Required property: rejects null (and by default empty arrays). Checked **at indexing** and **at action apply time**, not when the ontology is saved: "the ontology modification itself will succeed if the column backing a required property contains null values". With several datasources, a required value can still be absent when the object has no row in that source. B/object-link-types/required-properties/
- Edit-only property: no backing column; lets you model a property "before the backing column exists". B/object-link-types/edit-only-properties/
- Mandatory control property: base type holding markings/organizations/classifications, for per-object access control. B/object-link-types/mandatory-control-properties/
- Property reducer (Beta): shows one value of an array (e.g. latest) and lets an array satisfy a scalar interface property. B/object-link-types/property-reducers/

### Shared properties
- Name, description, RID, base type, value formatting, type classes, render hints, visibility, usage. Metadata is shared, "the underlying object data is not". B/object-link-types/shared-property-metadata/ , B/object-link-types/shared-property-overview/
- While attached, inherited metadata can't be edited locally (type classes are unioned); the local ID and API name stay. B/object-link-types/use-shared-property/
- Deleting one reverts users to regular properties. B/object-link-types/edit-shared-property/

### Value types
- "semantic wrappers around a field type that include metadata and constraints". Users "define and consume meaning directly from the value type, rather than relying on ... column names or property descriptions". Example: Email with a regex, reused everywhere. B/object-link-types/value-types-overview/
- Fields: name, description, API name, base type, optional constraint with a failure message, optional example value. B/object-link-types/create-value-type/
- Constraints: enum; range (also string length, array size); regex; RID; UUID; array uniqueness; nested element constraint; per-struct-field. B/object-link-types/value-type-constraints/
- Enforced in Builder pipelines, at indexing (bad values: "that object type will fail to index") and at action validation (submission blocked with the message). B/object-link-types/use-value-type/
- Versioned. Name/description/API name mutable; base type and constraints immutable per version. Non-breaking versions propagate automatically; for breaking changes with consumers, deprecate and create a new one. B/object-link-types/value-types-versions/
- Belong to a space, not the ontology; not available for the Default ontology. B/object-link-types/value-types-overview/

### Structs
- One property, several named and typed fields; at least one field; no nesting; a field can't be an array (the property can be an array of structs). B/object-link-types/structs-overview/
- Struct fields have display name, description, aliases. B/object-link-types/struct-shared-properties/
- Main fields (Beta) separate the core value from metadata such as source or confidence. B/object-link-types/struct-main-fields/ Recommended for AI output: value + reasoning + source + confidence together. B/ontology/ontology-structural-guidance/

### Derived properties
- Computed at query time from linked objects; read-only, not stored. Three ways: aggregate, select, expression. B/ontology/derived-properties/
- Ontology-defined is **Beta**, max 3 link hops, no arithmetic; runtime-defined (Workshop, Insight, OSDK) is generally available and supports expressions. B/ontology/derived-properties/
- Can't be a primary key, required, or have a value type applied directly. Security is inherited from every object used, so two users can see different values. B/ontology/derived-properties/

## 5. Descriptive metadata that applications read

- **Display name vs API name**: display name is for people; API name is "used when referring to the object type programmatically in code". ID is for application config, RID for the platform. B/object-link-types/object-type-metadata/
- **Render hints**: disable formatting, identifier, keywords, long text, low cardinality, selectable, sortable, searchable, leading wildcards, regex. Not cosmetic only: several control indexing and what can be queried. B/object-link-types/metadata-render-hints/
- **Type classes**: free kind+name pairs read by particular apps (hubble, timeseries, vertex, geo...). Many are deprecated; supported configuration is moving to a Capabilities page. B/object-link-types/metadata-typeclasses/ [INFERENCE: untyped string tags are being replaced by typed features.]
- **Visibility**: "display metadata, not an access control". Hidden types never appear in Object Explorer, but AIP Analyst can still search them. Advice: few prominent properties; hide foreign keys and technical ids. B/object-link-types/metadata-visibility/
- **Object type groups**: classification labels for search/explore; managed resources since May 2024, replacing tags. B/object-link-types/type-groups/

### Statuses (B/object-link-types/metadata-statuses/)
| Status | Meaning |
| --- | --- |
| experimental (default) | may change or break |
| active | in use; can't be deleted, API name can't change (nor the primary key: B/object-link-types/edit-properties/) |
| deprecated | will be deleted; carries reason, deadline, and optional replacement |
| example | notional, for training |
| promoted (object types only) | core, vetted; only an Ontology Owner applies it, others need a proposal; sets visibility to prominent |

- Status is enforced, not advisory: an experimental object type can't have an active link type (`ConflictBetweenLinkTypeStatusAndObjectTypeStatus`), and downgrades cascade to links and properties.

## 6. Link types

- Fields: ID, RID, status, the two object types, cardinality, key, and **per side**: display name, plural display name, API name, visibility; plus type classes. B/object-link-types/link-type-metadata/
- The fields list has **no description**, though the anti-patterns page says to "Add descriptions to all Ontology elements". B/object-link-types/link-type-metadata/ vs B/ontology/ontology-anti-patterns/ (May be a docs omission; interface link constraints do have descriptions.)
- Bidirectional: one link type, two independently named sides (`flight.assignedAircraft`, `aircraft.flights`). Never define a reverse link type. Several distinct link types between the same pair are fine, as are self-links. B/object-link-types/link-types-overview/

| Backing | Cardinality | Holds |
| --- | --- | --- |
| Foreign key property → other type's primary key | one-to-one, one-to-many | nothing beyond the relationship |
| Join table dataset (can be auto-generated) | many-to-many | pairs of primary keys; needed for editable many-to-many |
| Backing object type | built on two many-to-one links to a middle object type | metadata on the relationship (role, dates, status) |

(B/object-link-types/create-link-type/)

- "the one-to-one cardinality is not enforced"; it is only an indicator of intent. B/object-link-types/create-link-type/
- Enforced on save: join column type must equal the primary key's type; the "one" side must map to a primary key. B/object-link-types/edit-link-types/

## 7. Interfaces

- "describes the shape of an object type and its capabilities"; abstract, no datasets, can't be instantiated. Made of interface properties, link type constraints, action type constraints and metadata. An object type can implement many; an interface can extend many. B/interfaces/interface-overview/
- Metadata: RID, icon, display name, description, API name, status, searchable. B/interfaces/interface-metadata/ Only display and API name are needed; description is optional. B/interfaces/create-interface/
- Each property is required or optional. Implementing = an explicit **mapping** from local properties to interface properties; names need not match. B/interfaces/implement-interface/
- Link constraint: target (interface or object type), cardinality ONE/MANY, required flag, description, API name. B/interfaces/interface-link-types-overview/
- Action constraint (**Beta**): name, description, API name, parameter constraints, required flag. It doesn't define behaviour; the docs say to use the description for "semantic requirements that the constraint model does not enforce". B/interfaces/interface-action-type-constraints/
- Payoff: new implementing types work in existing workflows "without additional refactors". B/interfaces/interface-overview/
- Limits: searchable interfaces max 90 implementing types, non-searchable 5,000; platform support is partial (e.g. not TypeScript v1 or Python functions). B/interfaces/interface-overview/
- Adding a required member breaks implementers, which must change in the same update; or (Beta) publish a schema migration with a deadline that extends by 7 days until adopted. B/interfaces/edit-interface-definition/ , B/interfaces/upgrade-interface-implementation/

## 8. Object sets

- An unordered collection of objects of one type; filter, traverse links ("Search Around"), aggregate. B/functions/api-object-sets/ (Interface-based sets span several types: B/interfaces/interface-overview/)
- Static (list of primary keys) or dynamic (saved filters, membership updates); temporary (24 h, creator only) or permanent. B/object-backend/overview/
- [INFERENCE] A dynamic object set is how a named business concept such as "tenured employees" is expressed without a new object type; the docs use that example for object sets (B/object-link-types/object-types-overview/) but don't state it as modelling advice.

## 9. How meaning is tied to real data

The docs repeat the same sentence on object types, properties and links: "Rather than being an abstract data model, the Foundry Ontology maps each ontological concept to an organization's actual data, enabling this data asset to power real-world applications." B/object-link-types/object-types-overview/ , B/object-link-types/properties-overview/ , B/object-link-types/link-types-overview/

Mechanisms:
1. Object type → datasource, property → column, link → key or join table. Missing mapping blocks save. B/object-link-types/create-object-type/
2. The Funnel service indexes datasources and user edits into object databases and keeps them current. B/object-backend/overview/
3. Alternatively, no datasource: actions create every object. A primary key and an object security policy are still needed. B/object-link-types/create-object-type/
4. Code consumes generated names: API names become SDK calls. B/object-link-types/link-type-metadata/ , B/superrepo/core-concepts/
5. Usage metrics: reads, writes, active users, which apps, last 30 days. B/ontology-manager/view-usage/

[INFERENCE] What stops it being mere documentation: instances are served through it, applications and code break when it changes, and mismatch with data stops the index. Descriptions, aliases, link meaning and names are *not* checked by any of this; only humans, linters and drills check those.

## 10. What is validated, and when

| When | What | On failure | Source |
| --- | --- | --- | --- |
| Save in Ontology Manager | mandatory fields, id/API-name rules, uniqueness, status consistency, key types, interface required mappings | errors block save; warnings don't, though destructive edits require typing the entity's name | B/ontology-manager/save-changes/ , B/object-link-types/create-object-type/ , B/interfaces/implement-interface/ |
| Save, breaking schema change | datasource, primary key, property type, edited property removed | blocked until a migration is chosen | B/object-edits/schema-migrations/ |
| Concurrent save | another user saved first | must merge, resolve conflicts | B/ontology-manager/save-changes/ |
| Indexing | duplicate/empty primary key, type mismatch, null in required, value type constraint, NaN, size limits (50 MB object) | batch: job fails; streaming: bad records are **dropped** | B/object-indexing/data-restrictions/ |
| Action submit | required, value type | action refused | B/object-link-types/required-properties/ , B/object-link-types/use-value-type/ |
| Review | proposal, "analogous to a Pull Request", per-resource approve/reject | not merged | B/ontologies/review-ontology-proposals/ |
| Ongoing | cleanup flags: past deprecation date, trashed or stale datasource, missing description, test/deprecated names | advisory queue | B/ontology-manager/cleanup/ |
| CI (SuperRepo, Beta) | custom ontology linters written by owners | up to the team | B/superrepo/core-concepts/ |

- Exceptions: Iceberg duplicates may corrupt indexed data rather than fail at first (B/object-indexing/data-restrictions/); 1:1 cardinality is unenforced (section 6).
- No built-in check that names, descriptions or granularity are good was found; that is left to guidance and drills.
- Definition as code: SuperRepo's Ontology-as-code (**Beta**) defines types in TypeScript (`defineLink({...})`), generates SDK bindings, and "acts as the source of truth for your entities". B/superrepo/core-concepts/ , B/superrepo/tutorial-develop-with-a-superrepo/ JSON export/import also exists, but its schema should not be depended on. B/ontology-manager/export-import/
- Every saved change is in a history with author and time, and one object type can be restored to an earlier version. B/ontology-manager/restore-changes/

## 11. Modelling guidance

### Principles, in priority order (B/ontology/ontology-best-practices/)
1. Domain-driven design: "Model the real world, not the source data."
2. Don't repeat yourself: rule of three.
3. Open for extension, closed for modification: extend core types by linked types or interfaces.
4. Composition over deep hierarchies.
"These principles are guides, not laws." Prefer incremental improvement, but "Naming quality, semantic clarity, and security design are hard to fix later. Cut corners on implementation details, not on these."

### What deserves an object type
- A "semantically meaningful real-world concept", not a table, API response or spreadsheet tab. One type = one distinct entity. B/ontology/ontology-best-practices/
- Identify entities with stakeholders *before* looking at schemas; one CSV of orders holds Order, Customer, Product. B/ontology/ontology-best-practices/
- "Separate identity from observation": the entity and a measurement/event about it are likely different types. B/ontology/ontology-best-practices/
- A relationship with its own metadata becomes a type (object-backed link). B/ontology/ontology-structural-guidance/
- Properties: "Would someone ever need to see, search, or filter by this?" Also "Document why each property exists and who uses it." B/ontology/ontology-anti-patterns/
- Links must answer "a clear domain question"; not exist merely because of a shared foreign key. B/ontology/ontology-structural-guidance/
- Store each fact once; derive the rest. B/ontology/ontology-structural-guidance/
- No numeric cap on object types or properties is given as design advice. Nearest: a 150-property Asset as a bad example, and "More than 10 action types for a single object type" as a sprawl indicator. B/ontology/ontology-anti-patterns/

### Eight anti-patterns (B/ontology/ontology-anti-patterns/)
| Name | Problem | Fix |
| --- | --- | --- |
| System Silos | one type per source system | one type, merge upstream |
| Kitchen Sink | technical columns as properties | curate |
| Department Silos | one Customer per department | shared type + links |
| God Object | one type for many entities; signs: many nulls, meanings vary by a `type` field, "What kind of X is this?" | split; interfaces |
| Golden Hammer | one tool for everything | match tool to job |
| Action Sprawl | an action per field | business operations |
| Time Machine | versions as objects | one object + history/amendments |
| Misnomer | vague names: Item, value, type, "related to" | specific, qualified names |

Misnomer's cost, quoted: "Documentation becomes essential rather than supplementary, and falls out of date quickly."

### Naming (B/ontology/ontology-structural-guidance/)
Object types: singular concrete nouns a domain expert recognizes. Properties: self-evident, no type encoding. Links: read naturally from each direction. One date convention. Qualify ambiguous terms (`monetaryValue`, not `value`). Agree conventions before building. Goal: "human readability and agent navigability".

### Validating the design (B/ontology/ontology-design-validation/)
- "Structural correctness does not guarantee operational usability"; "Real business questions are the best acceptance tests".
- Drill: unseen questions, general-purpose tools only, participants who didn't build it. Record correctness, time, hesitation, search terms tried, help needed.
- Don't derive questions from the existing model (that only tests known coverage); keep questions it can't answer.
- Symptom → cause table: no starting type found = unclear names/aliases/descriptions; two types chosen for one concept = duplicates; manual joins = missing link; only builders succeed = hidden conventions.
- Then run the same questions with an agent, without giving it the path. "People succeed, but AI struggles" → "business logic or domain knowledge that participants supplied from experience but that the Ontology does not make explicit".
- "Over time, the question set becomes an evaluation suite for the Ontology."

## 12. Maturity and gaps

- Beta on the pages read: ontology-defined derived properties, struct main fields, property reducers, interface action constraints, interface schema migrations, direct datasources, SuperRepo/Ontology-as-code.
- Object Storage v1 is documented as unavailable after 2026-06-30 (B/ontologies/oss-limitations/), yet many edit pages still describe v1 behaviour. Prefer the v2 statements.
- Not found: a field for synonyms-to-avoid, a rule/invariant attached to an object type in prose or logic (beyond value types, required and action criteria), or a description-quality check. Aliases are documented on object types and struct/shared properties, not on link types.
- Not found: a public full schema of ontology entities in these docs; the as-code reference is in Palantir's open source repository, which I did not read.
- 404: B/functions/api-names/, so detailed API name rules come from the create pages.
- Not read: Gotham, Marketplace and Gaia pages, object views.
