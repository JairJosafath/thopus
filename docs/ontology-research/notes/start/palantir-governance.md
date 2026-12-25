# Palantir Foundry Ontology: governed, changed, served

Read 2026-12-24 from the live docs. Paths below are relative to `https://www.palantir.com/docs/foundry/`.
**[INFERENCE]** = mine, not a docs statement. **[COMMUNITY]** = forum post, not official docs. **[OSS]** = Palantir's open-source repo README.
Raw page text: `ontology/pages/gov/`.

## 0. Short answers

1. **Idea to live.** Two routes. (a) Unprotected resource: edit in Ontology Manager, "Review edits", Save; it is live, no second person. (b) Protected resource (or by choice): global branch → indexed preview on the branch → proposal → checks + per-resource approvals → merge → background reindex → live. A third, beta route is code: SuperRepo → semver tag → Marketplace product → install.
2. **Who approves.** Per resource, by policy: default = anyone with edit rights (often auto-satisfied by the author); protected + custom project policy = named eligible reviewers, N approvals, and whether contributors may approve their own change. Anyone who can *view* an approved proposal can press Merge.
3. **Breakage.** Hard blocks exist for a few cases (active status, user edits needing a migration, dangling references inside the ontology, conflicts, failing checks). Consumers outside those checks (Workshop apps, views, OSDK apps) are *warned about*, not protected: deletion "will break any views or applications referencing" it.
4. **Dependents** are known from the platform's own graph (Dependents section, Workflow Lineage, imports into projects, SDK resource lists) plus 30 days of measured usage. Both are advisory.
5. **Drift**: schema-vs-data drift is caught at every sync by type checks that fail the index job; staleness by monitors and cleanup flags. Whether the model still *means* the right thing is only tested by people (and agents) running business questions.
6. **Sharing**: ontology ↔ space is 1:1; private = one organization, shared = several. Reuse across ontologies is by migration or by versioned Marketplace package.

## 1. Change management

### 1.1 Direct save
- Edits are "stored locally in a work-in-progress state" until Save; the Review edits dialog lists errors (block) and warnings ("will not prevent you from saving"). Some destructive warnings require typing the entity's name. — ontology-manager/save-changes/
- If someone else saved meanwhile, Save is greyed out until you Update and resolve conflicts (keep latest or override). — same page. **[INFERENCE]** optimistic concurrency over one whole-ontology state.
- History: global History tab and per-resource History, each entry = one save, with author and time. — ontology-manager/restore-changes/
- Restore: documented for "a single object type"; it puts the old version into working state and must be saved. I found no documented whole-ontology restore. — same page
- Legacy proposals: "Proposals cannot be reverted automatically. To undo a proposal, you must undo the different changes within it." — ontologies/ontology-branches-legacy/ . For global branches: "You cannot currently revert a partially-failed merge." — global-branching/core-concepts/

### 1.2 Global Branching (formerly Foundry Branching; replaces ontology-only branches)
- GA the week of 2026-05-18. — announcements/2026-05/ . Legacy ontology branches "are being sunset"; not creatable where Global Branching is on. — ontologies/ontology-branches-legacy/
- One branch spans pipelines, ontology, functions, Workshop apps, AIP Logic, object views, Automate, OSDK apps etc. — global-branching/integrations/ . "Not all resource types are yet supported."
- Ontology resources may be created, modified *and deleted* on a branch without touching main (most other resources: creation/deletion on a branch does affect main). — global-branching/core-concepts/
- Branch only from main; one ontology per branch, fixed at creation. — ontologies/branching-ontology/ , global-branching/branch-security/
- "You can also run actions on branches without writing back edits to the main branch"; branch data edits never merge. Webhooks and notifications are off, and external-call functions fail, by default on branches. — global-branching/overview/ , action-types/branching-action-types/
- Any modification on a branch forces a full index of that type's data on the branch (no subset). — ontologies/indexing-on-branch/ **[INFERENCE]** previews cost real storage/compute; large types are costly to branch.
- Rebase: automatic until the branch has ontology changes, then manual. Conflicts per resource: use main / keep branch / custom edit. Known gap: if main replaced or removed a datasource, "choosing to keep your branch changes will lead to a merge failure". — ontologies/branching-ontology/
- Lifecycle: active → inactive after 35 days idle by default (de-indexed; builds fail) → branch data deleted after 7 more; archive is manual and restorable; merged is terminal. — global-branching/core-concepts/

### 1.3 Proposal, review, approval
- "An ontology proposal is analogous to a Pull Request in a version control system." Created automatically with the Global Branching proposal. — ontologies/review-ontology-proposals/
- Each changed ontology resource is its own **task**, approved or rejected separately, with comments, changelog by author/time, and an index "Preview status". — same page
- "A single rejection from any user during the review process will cause the resource's changes to be Rejected", blocking the whole proposal until *that* user re-reviews. — global-branching/core-concepts/
- Checks must all pass: conflicts/rebase, approvals, dependency cycles, function version targets. — global-branching/core-concepts/ , functions/branching-functions/
- Roles: creating a proposal needs branch Owner (or space admin). "Any user who can view a proposal can merge it, as long as resource-level approvals and checks are satisfied and the Do not merge setting is not applied." Stated as "by design". — global-branching/branch-security/
- Reviewers' list is for tracking, "not to restrict approvals": anyone with approval rights counts. — ontologies/branching-ontology/

### 1.4 Resource protection and policy
- Protection is per resource, turned on by the resource's owner; "Protected resources cannot be changed directly; instead, changes must be made on a branch and then approved". Projects can auto-protect new files. — global-branching/resource-protection-and-approval-policies/
- Policy is per project, set by project owners: **eligible reviewers, number of approvals, contributor approval allowed or not**. Policy changes re-evaluate open proposals. — same page
- Default policy: "The contributor's own permissions usually satisfy these policies automatically, so no action is required." — same page. **[INFERENCE]** out of the box there is no four-eyes rule.
- Works for object, action, link, interface and shared property types, only after moving to project permissions. Not supported on type groups. — ontologies/branching-ontology/
- Older role-based docs recommend a trusted "Ontology Governance Board" group holding Ontology Owner. — object-permissioning/ontology-permissions-legacy/
- "Identify what is essential... Lock those down"; "Extend rather than modify" is the design advice for core types. — ontology/ontology-best-practices/

### 1.5 Statuses
- Values: `active`, `experimental` (default for anything new), `deprecated`, `example`, plus `promoted` (object types only; "vetted by an ontology owner"; only an ontology-level Ontology Owner can apply, others via proposal). — object-link-types/metadata-statuses/
- Enforced for `active`: "It cannot be deleted" and its API name cannot change; the primary key of an active type also cannot change (object-link-types/edit-properties/). Must first move to experimental or deprecated. **[INFERENCE]** a two-step speed bump, not an approval gate.
- `deprecated` carries: reason, deadline, optional replacement resource. — metadata-statuses/
- Status is kept consistent across links: a link between types is demoted if either end or its foreign key is experimental/deprecated; contradictions are rejected with `ConflictBetweenLinkTypeStatusAnd...`. — same page
- Statuses are shown to app builders in Object Explorer, Object Views and Workshop. — same page

### 1.6 Breaking changes and migrations (object types)
- The formal "breaking schema change" list: change input datasource; primary key; property data type; ID of a property with user edits; delete a property/struct field *with user edits*; struct field type. Display-name, visibility etc., and deleting never-edited properties, are *not* breaking. — object-edits/schema-migrations/
- **[INFERENCE]** "breaking" here means "endangers stored user edits / index", not "breaks consumers": deleting an unedited property counts as non-breaking although it can break apps (edit-properties says so).
- "Ontology Manager will block the user from saving changes until they define a migration". Options: drop edits (property/struct/all), move edits, cast type (fixed list), backfill, revert migration. Max 500 at a time; none for primary keys. — same page
- Rollout is blue/green: a new schema version, a **replacement pipeline** builds in the background while the live one serves; cutover when hydrated. — object-indexing/funnel-batch-pipelines/
- Cast fails if any existing value does not fit; "the migration process cannot automatically clean or coerce these values". — object-indexing/data-restrictions/

### 1.7 Breaking changes to shared contracts
- **Interfaces**: "any change to an interface definition has the potential to break downstream applications and will necessarily break existing object implementations"; required additions must update all implementers in the same change, or make a new version of the interface. — interfaces/edit-interface-definition/
- **Interface schema migrations (beta)**: owner publishes the breaking change with a deadline (days after install or date). Implementers see an "Interface schema migration required" card with days left and a migration assistant. Policy at the deadline: *Extend deadline* by 7 days repeatedly "until every object type adopts the migration", or *Auto-implement* (only interface replacements). — interfaces/upgrade-interface-implementation/
  - Code version **[OSS]**: `schemaMigrations.transitions` with id, title, `gracePeriod` (7–180 days after install, or fixed deadline), instructions `addRequiredProperty`, `addRequiredActionTypeConstraint`, `addRequiredLinkTypeConstraint`, `replace`. A committed `ontology-schema-lock.json` lets the build detect incompatible changes; ending a transition needs explicit FINALIZE or DELETE. — https://github.com/palantir/osdk-ts/blob/main/packages/maker/README.md . (README says installs fail after a fixed deadline; the docs page describes 7-day extensions. I could not reconcile the two.)
- **Value types**: versioned; constraints immutable per version; non-breaking versions propagate automatically; for breaking with consumers, "deprecat[e] the current value type and creat[e] a new one". — object-link-types/value-types-versions/
- **Functions**: semver, immutable versions, publisher picks the number; compatibility checks warn (dropped/reordered/required inputs, type changes) and are "not exhaustive". Consumers may pin or use ranges (`>=1.2.3 <2.0.0`). — functions/functions-versioning/
- **OSDK**: apps use a generated, versioned SDK over a chosen subset; the schema must "remain compatible with its bundled SDK". — developer-console/branching-integration/

### 1.8 Knowing the dependents
- Object type Overview has *Dependents* and *Usage* sections. — ontology-manager/overview/
- Workflow Lineage: graph over datasets, objects, actions, functions, interfaces, apps, models, across ontologies; per-property usage counts; "for a specific column in an object, view all usages downstream including dependent actions and Workshop applications". Bulk-upgrades function consumers with green/grey/yellow (breaking)/red states, "all or nothing" or "partial"; bulk delete opens a proposal and shows the affected link types. — workflow-lineage/overview/ , workflow-lineage/refactor-and-understand-workflows/
- Usage: reads, writes, active users over 30 days, by user and application, "enabling Ontology users to quickly understand the implications of making a breaking change". Off unless an admin enables it. — ontology-manager/view-usage/
- Explicit declarations: a function repo must *import* the types it uses into its project (functions/ontology-imports/); an OSDK app lists its resources (developer-console/application-restrictions/). **[INFERENCE]** dependents are known because consumers must declare or be built in the platform; external code behind an unrestricted token is visible only through measured usage.
- Reference integrity inside the ontology is enforced: "Property is still referenced in an action type and therefore cannot be deleted before removing it". **[COMMUNITY]** https://community.palantir.com/t/3850 (the message does not name the action; users were sent to Workflow Builder/Lineage).
- When it goes wrong: deletion "will break any views or applications referencing the object type". — object-link-types/edit-object-type/ . I found no docs statement that a proposal check fails because a Workshop app or OSDK app would break, nor that dependents' owners are notified or asked to approve.

### 1.9 Cleanup and drift
- Cleanup tool flags: past deprecation date; trashed datasource; datasource not updated in x days; **description missing**; display name matching a regex; de-indexed (OSv1 only). Actions: snooze (personal), deprecate, delete; staged as normal changes or a proposal. "not exhaustive". — ontology-manager/cleanup/ **[INFERENCE]** nothing deletes at a deprecation deadline; the deadline only raises a flag.
- Schema drift: "OSv2 enforces data type coherence between datasource schema and object type schema on every sync. Incompatible data types for a property will cause the build to fail." Streams instead *drop* bad records. — object-indexing/data-restrictions/
- Named errors for column removed/type changed; remedy partly social: "communicate with the owner of the object and its backing data source". — object-link-types/edit-object-type/
- Freshness: monitoring rules on object types/links/actions/functions, incl. "Sync Propagation Delay"; project scope auto-covers new resources; "No monitors configured" shows coverage gaps. — object-indexing/funnel-batch-pipelines/ , monitoring-views/overview/
- **Semantic drift**: no automated detector found. Palantir's answer is task-based validation: run real business questions with people who did not build it, *and the same questions through AIP Analyst/AI FDE*; "the question set becomes an evaluation suite for the Ontology". "People succeed, but AI struggles" → knowledge not made explicit. "Structural correctness does not guarantee operational usability." — ontology/ontology-design-validation/
- Anti-patterns with a governance cause: Department Silos ("Lack of governance or central Ontology design authority"), Misnomer. — ontology/ontology-anti-patterns/

### 1.10 Export/import and ontology as code
- JSON export/edit/import of the working state; result must still be saved. "You should not depend on the exported JSON schema as it may change over time." Conditional-formatting rules block cross-ontology import. — ontology-manager/export-import/
- **SuperRepo (beta, announced Aug 2026)**: monorepo with ontology in TypeScript (`@osdk/maker`), functions and React app. "Ontology-as-code acts as the source of truth for your entities, so you should manage all changes from your code definitions." — superrepo/overview/ , superrepo/core-concepts/ , announcements/2026-08/
  - Loop: local preview on an embedded ontology with seed data (`SEED_ONLY`) or read-only live (`REMOTE_ONLY`, which fails to start with a "Foundry schema mismatch" if local types differ from the live ones) → build → semver tag → Marketplace product → `foundry deploy`. — superrepo/advanced-workflows/ , superrepo/prepare-first-deploy/
  - Can be hosted in any Git and CI. "Ontology linting is a second established pattern". — superrepo/core-concepts/
  - Installed types are locked in the UI; if unlocked, "edits to an unlocked type are overwritten the next time your SuperRepo is deployed". — superrepo/faq/
  - Existing UI-made types can be imported; metadata goes in a committed lock file. — superrepo/core-concepts/
  - Pain: removing links from code blocked an upgrade with 47 errors; responder: "We don't yet have an auto-cleanup mechanism of dropped entities" and a break detector is a prototype. **[COMMUNITY]**, May 2026, https://community.palantir.com/t/6545
- For code-hosted ontologies review happens in the repo's PRs. **[INFERENCE]**; docs do not spell out how SuperRepo changes interact with proposals or approval policies.

## 2. Multiple ontologies

- "An ontology is mapped 1:1 with a space", same organization markings; private = one org, shared = two or more. — ontologies/ontologies-overview/
- "Working with other teams is not a reason to create a second ontology"; use project roles instead. — same page
- Sharing the ontology does not share the data: datasets keep the source org's requirement until a developer explicitly removes it in a reviewed transform. — same page; security/cross-organization-collaboration/
- Moving resources: Migrate ontology entities; immediate, no save; linked entities must be selected too or it fails; value types cannot move; edits preserved. — ontologies/ontology-migration/
- A function project cannot import more than one ontology ("currently... unsupported"). — functions/ontology-imports/ . Workflow Lineage can *display* several.
- **Packaging**: DevOps/Marketplace products carry types, links, actions, interfaces, functions, apps — not objects or user edits. Cipher, geo time, vector properties unsupported. — object-link-types/marketplace-ontology-types/
  - Installer maps inputs, picks the ontology, may add a name prefix. — marketplace/install-product/
  - Release channels, maintenance windows, auto-upgrade (beta; stops for a human if inputs or errors need it), downgrade; locked installs; unlocked edits "will be overwritten". — marketplace/upgrades/ , marketplace/installations/ . "Upgrades will cause downtime for installed resources."
  - Linked products have semver dependencies: a major bump makes a product "incompatible with any existing downstream linked products" until they are repackaged. — foundry-devops/linked-products/
  - Core Ontology product upstream, use-case products downstream; dev/test/prod = one space (so one ontology) each. — devops-release-management/use-devops-for-release-management/

## 3. Permissions

- Two levels: **ontology resources** (schema) vs **objects and links** (data). — object-permissioning/overview/
- Schema: now by project roles (Compass), default for ontologies created after 2026-01-21, replacing ontology roles, which replaced datasource-derived permissions. — object-permissioning/ontology-permissions/ , announcements/2026-01/ . Seeing a type does not give its data.
- Data: object security policies (row), property security policies (column; failing returns null), together cell-level; GA April 2026 and recommended over restricted views + multi-datasource types. Changes near-instant; testable per user before save; owner-only to edit. Limits: comparison weight 10,000; property in at most one policy; never the primary key. — object-permissioning/object-security-policies/ , object-permissioning/managing-object-security/
- **Mandatory vs discretionary**: markings, classifications and organizations travel with derived data; roles, restricted views and object/property policies "filter what a user can read" and stop there. — security/access-control-propagation/
- Applying an action: must view the edited types and pass submission criteria; with edits "only via actions" (default) no edit right on data is needed. — action-types/permissions/

### Carry-over to agents and apps
- Named leak: "Once in context, the data can be summarized, transformed, and returned through any of the model's output paths with no remaining association to the source policy." — security/access-control-propagation/
- OSDK/OAuth token = user's permissions ∩ application's allowed resources/operations ∩ requested scopes. — developer-console/application-restrictions/
- Ontology MCP (external agents, runtime): same OAuth; exposes chosen types/actions; can exclude a marking "even when the signed-in user can access the data". — ontology-mcp/authentication-and-authorization/
- Palantir MCP (builder agents): 70+ tools; ontology edits happen "on a provided branch"; can open and close a proposal; the tool list has no approve or merge. "Changes to the main Ontology through the built-in tools require human approval through proposal review" (an optional TypeScript runner calls APIs with the user's full rights). — palantir-mcp/available-tools/ , palantir-mcp/security/
- AI FDE: runs as the user, branches by default and proposes; mutating tools need consent, "Branch-aware approval": auto-approve on feature branches, ask on protected ones; audited as the user. — ai-fde/overview/ , ai-fde/security-and-governance/ . **[INFERENCE]** audit does not separate agent from human identity except through AI FDE session logs.
- AIP marking allowlist (Oct 2026): blocks LLM use when the *session* has any marking not allowed, whatever data is sent. — announcements/2026-10/
- Read/write authorizations on actions (beta) bound what marked data an action reads and the minimum marking it writes. — action-types/read-write-authorizations/

## 4. Serving architecture

- Services: **OMS** (definitions), **object databases** (OSv2), **OSS** (reads), **Actions** (writes), **Object Data Funnel** (indexes datasources + edits into OSv2), Functions. — object-backend/overview/ . OSv2 separates indexing from querying.
- OSv1/Phonograph: docs say "unavailable after June 30, 2026", though the pages still describe it; migration mandatory. — same page
- Batch path: changelog → merge edits (by primary key) → index → hydrate; incremental by default; full reindex past ~80% changed rows or on schema change. User edits hit the index immediately and are persisted at least every 6 h. — object-indexing/funnel-batch-pipelines/
- Streaming: seconds to minutes, but no user edits, max 250 properties, 1 MB records, 2 MB/s per type, most-recent-wins, invalid records dropped, and no monitors. — object-indexing/funnel-streaming-pipelines/ , object-indexing/faq/
- Source vs edit conflict: strategy per type, "user edits always win" or "most recent value". — object-edits/how-edits-applied/

### Limits
| Limit | Value | Page |
| --- | --- | --- |
| Properties per object type | 2,000 | object-backend/overview/ |
| Objects per type (indexing) | "tens of billions" | object-backend/overview/ |
| Object / string size | 50 MB / 10 MB; arrays 100k elements and 10 MB | object-indexing/data-restrictions/ |
| Objects edited per action | 10,000; 50 types; 3 MB per edit | action-types/scale-property-limits/ |
| Search Around | >100k goes to Spark; 10M leaf; 30M total | ontologies/oss-limitations/ |
| OSDK `.all()` | 100,000 objects | ontologies/oss-limitations/ |
| Migrations per change | 500 | object-edits/schema-migrations/ |

I found no published limit on number of object types; cleanup docs say excess types hurt search, performance and storage cost (ontology-manager/cleanup/).

### Costs
- Billed on indexing compute, query compute and index volume (GB-month). Volume "can be larger than dataset volume because Ontology data cannot be compressed". — ontologies/compute-usage/ , ontologies/volume-usage/
- Minimum compute-seconds per query: base 2, Search Around / aggregation / SQL 5, advanced / derived property 10, action 18 (+1 per extra object). Docs name "agentic transformations" as a driver of query volume. — ontologies/query-compute-usage/
- Active branches "incur increased cost over time". — global-branching/core-concepts/

## 5. Admitted weak spots useful for a comparison
- No four-eyes rule by default; the author's own permissions usually satisfy the default policy (1.4).
- Consumers can still be broken by an approved change (1.8); checks cover the resource and its merge, not consumers' behaviour **[INFERENCE from absence]**.
- No automatic revert of a merge (1.1).
- Ontology-as-code, interface migrations, auto-upgrades, read/write authorizations are all beta.
- Three permission models in a few years, each needing migration.
- UI-made and code-made definitions can diverge; answer is lock the UI and let code overwrite.
- Row/column policy does not follow data into a model's context.

## 6. Not found
- Whether a proposal check inspects downstream apps, or notifies/asks consumer owners.
- Whole-ontology restore or rollback of a merged global proposal.
- How long history is kept.
- How SuperRepo deployments interact with protection and approval policies.
- An API to read the ontology change history (not searched beyond these pages).
- Prices in money; docs give compute-seconds only.
- A list of what the Dependents section covers; the page only names it.
