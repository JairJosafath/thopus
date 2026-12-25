# Palantir Foundry Ontology: the kinetic layer

Source: Palantir's own docs, fetched live 2026-12-24. Every claim carries its page. Short paths expand to
`https://www.palantir.com/docs/foundry/<path>/` (e.g. [action-types/rules] = https://www.palantir.com/docs/foundry/action-types/rules/).
"Quoted text" is verbatim. **[INFERENCE]** marks my reading, not a docs statement. Beta/legacy flags are the docs' own.

## 0. Vocabulary in one paragraph
- **Action type** = the definition; **action** = one submission. "An action is a single transaction that changes the properties of one or more objects, based on a user-defined logic." The type "also includes the side effect behaviors that occur with action submission". [action-types/overview]
- **Function** = versioned server-side code (TypeScript/Python) that reads objects; an *edit function* returns proposed edits but changes nothing by itself. [functions/overview], [functions/edits-overview]
- **Automate** = condition -> effects; replaces Object Monitors. [automate/overview]
- **Foundry Rules** = end-user-authored data-filter logic stored as objects and changed by proposals. [foundry-rules/object-model]
- **Machinery** = process/state graph over an object's `state` property. [machinery/core-concepts]
- **Autopilot** = kanban/graph control centre over automations (adjacent to scope, but it is where states + agents meet). [autopilot/overview]

## 1. What an action type declares, field by field
| Part | What it holds | Page |
|---|---|---|
| Metadata | name, description, RID; version "auto-increments each time an action type is updated" | action-types/getting-started, action-types/action-log |
| **Parameters** | Typed inputs, "the interface between the Rules and other Foundry applications". Each: type, exposed in form or not, user-editable or not, required, constraint (user input / multiple choice / object-set filter), default (static or a property of an object param placed above it). Can use a reusable *value type* | action-types/parameter-overview, parameters-default-value, parameters-filter |
| Overrides | per-parameter if/then blocks changing constraint, visibility, requiredness, default. Several blocks: "only the first one will be executed". Example: Justification required for managers, hidden for assignees | action-types/parameters-override |
| Sections | form layout, conditional visibility | action-types/configure-sections |
| **Ontology rules** | create / modify / create-or-modify / delete object; create/delete many-to-many link; same set for interfaces; or exactly one **Function rule** ("no other rule may be configured") | action-types/rules |
| Value sources in a rule | parameter, property of an object parameter, static value, current user/time; writeback-webhook response; schedule run RID | action-types/rules, webhooks, trigger-schedule-build |
| **Other rules** | Notification, Webhook (side effect), Writeback webhook, Schedule (build), Apply scenario | action-types/explore-action-types |
| **Submission criteria** | boolean tree (all/any/none) of conditions on *current user* (id, groups, attributes), *parameter* (incl. properties of a passed object), *execution context* (inside a Scenario or not). Every root-level condition has its own **failure message** shown to the user | action-types/submission-criteria |
| Capabilities | action log, isolation level, retry mode; Form tab: allow revert | action-types/action-log, consistency-guarantees, action-reverts |
| Security extras | read/write authorizations (Beta), which front ends may submit it (e.g. switch **Automate off** for this action), whether webhooks/notifications/external functions run on a branch | read-write-authorizations, automate/effect-actions, branching-action-types |

Rule compilation: many rules compile to "a single edit per object"; order matters, later wins. Not allowed: delete before add/modify, modify before add, create twice. A modify/delete rule "cannot reference an object created as a part of the current action". [action-types/rules]

Declared vs coded: simple rules are declarative and inspectable; a function-backed action is a code call, so the platform needs a declared **edits provenance** (`@Edits(...)`, `Edits` type, `edits=[...]`) saying which object types it may touch. Editing an undeclared type fails ("Undeclared object types edited error"). [functions/edits-overview], [functions/function-metrics]

## 2. Lifecycle of a submission: what is checked, when

**Before release (builder side)**
- *Test run*: evaluates with the tester's real permissions and criteria, returns proposed changes as current-vs-proposed plus an execution log "covering metadata loading, dependency validation, submission criteria, parameter validation, and edits calculation", a preview of side effects, and errors split into **admin-facing** and **end-user-facing**. Edits not applied; notifications, side-effect webhooks and builds skipped. Caveat: writeback webhooks and external functions **do** execute, after an explicit Confirm. Unavailable with unsaved changes. [action-types/test-run]
- *Branch*: action runs on a global branch in isolation; "Edits from the branch will not be merged" - only definitions merge. Webhooks and notifications off by default there; functions with external calls "fail entirely" by default. [action-types/branching-action-types]
- *Scenario* (Beta): sandbox of edits by users or agents; merged later as one transaction by a merge action with its own criteria. Criteria can be looser inside a scenario ("without granting them permission to apply those actions to the main Ontology"). Lives 31 days by default, auto-rebases every 10 min. [ontology/overview-ontology-scenario], [ontology/merge-scenario]

**At submission** (test-run log gives the order named above)
1. Permissions: submitter must be able to view the edited types and their datasources, and pass criteria. With the default "edits only via actions" setting only *read* on the objects is needed. "it is possible for users to create objects that they cannot view". [action-types/permissions]
2. Submission criteria: "Actions can only be submitted if all the submission criteria are met." Automations are held to them too, via the owner; I read this as applying to every client **[INFERENCE]**. [action-types/submission-criteria], [automate/errors]
3. Parameter validation; dropdown selection is "also validated before the action is executed". [action-types/parameters-filter]
4. Notification access: by default ("Require all users to have permissions") one recipient without access blocks the whole action: "no data will be edited and no notifications will be sent". [action-types/notifications]
5. Writeback webhook (at most one) runs "before any other rules are evaluated"; failure stops everything. [action-types/webhooks]

**During**: rules or function compute edits, collected as a batch, committed "as a single atomic batch at the end"; conflict check at object level; value type constraints and required properties enforced at commit. [action-types/consistency-guarantees]

**After**: the action log object exists (it carries the same commit timestamp as the edits); notifications and side-effect webhooks, best effort ("may happen after the success message is shown", "in no particular order"). Notification *content* is rendered from the state **before** the edits. [action-types/webhooks], [action-types/rules]

Failure categories the platform counts: invalid parameter, scale limit, authentication (failed security criteria), side effect, function, user-facing function, conflict, unclassified. [action-types/action-metrics]

## 3. Guarantees given, and explicitly not given
Page: [action-types/consistency-guarantees] unless noted.

**Given**
- ACID for the action's own Ontology edits: "all-or-nothing batch"; durable once committed; anything started after completion sees the edits.
- Snapshot isolation is the default for new (batched-write) action types: all reads from one point in time; fails if another action changed an object it writes, even a different property.
- Alternatives: *Legacy* (reads may mix points in time), *Read committed* (last commit wins per property). Chosen per action type.
- Auto-retry on transient errors/conflicts: re-executes from scratch, up to five attempts, by default **only if the action has no external calls**; "All actions" is for calls "known to be safe to repeat (idempotent)".

**Not given**
- Atomicity "does not extend to other side effects of the action, such as notifications or webhooks, or to side effects of a backing function".
- External systems: a writeback webhook gives "some degree of transactionality"; "it is still possible that the external request may succeed but Ontology changes could fail". Side-effect webhook failure is not shown to the user. [action-types/webhooks]
- **Write skew** not detected: only written objects are conflict-checked. Docs' example is on-call rotation, two engineers leave at once. Their remedy: "express the invariant as a write to a single shared object".
- The form's loaded object versions are not sent to the server, so a user may submit against data that changed since they opened the form. [object-edits/how-edits-applied]
- Read-your-own-writes needs *staged writes* (Beta), which only support legacy isolation. [functions/typescript-v2-staged-writes]
- Spurious conflicts from backing-dataset rebuilds and database maintenance, even for untouched objects. [action-types/debug-conflict-errors]
- A parameter left at its default still *writes* its property and can clobber a concurrent change; docs say "configure its rule to write only" what it means to change.
- Row/column read controls "do not extend to the action's write". [action-types/permissions]
- Bulk inline edits can violate aggregate criteria because each is checked against unedited data. [action-types/inline-edits]

## 4. Decisions as data: the action log
Page: [action-types/action-log]
- "The action log is designed to capture decisions made by submitting actions and make these decisions available as data in the Ontology."
- One **log object type per action type**, 1:1, named `[Log] <action type name>`. One submission = one log object, linked to **all** objects it edited (closing 10 alerts gives one log object, 10 links).
- **Required fields** (cannot be removed): action RID; action type RID; **action type version**; commit timestamp (UTC); user; primary keys of edited objects; webhook ids invoked; notification ids and who was notified; scenario RID; whether reverted, by whom, when.
- **Optional**: parameter values; property values of single object-reference parameters, even ones the action does not edit, i.e. the state of the world at decision time; a human-readable summary template (max 20 parts, 50 chars per literal).
- **Can be made mandatory from the data side**: object type setting "Only allow Action types with action logs"; an action lacking one then fails.
- Because logs are ordinary objects they can be queried, aggregated, unioned, shown in a timeline widget, and used as "an input to decision-making workflows".
- Limits: **successes only** (failures live in metrics: 30 days, run history 7 days); only edits through action types; no backfill; property types fixed; media params excluded; function-backed needs declared provenance; submitter needs permission on the log type or the action fails; **not supported for interface actions** [action-types/actions-on-interfaces].

The docs' own split of the "what changed" question [action-types/action-log]:
| Question | Capability |
|---|---|
| What decision, by whom, when, in what context | Action log |
| Every edit to this object, any path | Edit history |
| How often does it fail, how long | Action metrics (30 days) |
| Undo | Reverts |
| Alert me | Monitoring (p95 duration, failures in window) |

- *Edit history*: per object type, user edits only (not pipeline changes), from enablement on; **disabling it permanently deletes it**. [object-edits/user-edit-history]
- *A rationale is not a built-in field.* **[INFERENCE]** Nothing in the schema asks "why"; the builder adds a Justification parameter and logs it. Docs' example of a required justification is in [action-types/parameters-override].

**Reverts** [action-types/action-reverts]: only by the user who applied it, only from the success toast ("your only opportunity"), only if no later edit touched the object (even another property), OSv2 only. "will not revert side effects". Missed a wrong delete: migrate to a new type or drop all edits.
Docs tension: [object-edits/how-edits-applied] says "There is no mechanism to directly undo a single user edit" other than further edits; the reverts page is the exception. Pages not reconciled.

## 5. Edits, storage, merge with source, writeback
Two different things are both called writeback:
1. **Into Foundry's own store**: edit goes to the live index at once via a queue, then "periodically flushed" to a merged dataset: on new source data, else every 6 h if edits exist. A read after the edit "is guaranteed to contain the user edits". Index is "ephemeral"; the datasets are the durable copy. [object-edits/how-edits-applied]
2. **Out to a source system**: only by webhook (or an external function / export of a materialization). **[INFERENCE]** User edits never flow to the source by themselves; the edit is an overlay in Foundry.

Conflict between user edit and source update, per datasource [object-edits/how-edits-applied]:
- **Apply user edits (default)**: edited properties are pinned to the user's value "regardless of any future datasource updates"; unedited ones keep following the source. Edits survive the row vanishing and returning. An object *created* by an action ignores source values entirely and outlives the row.
- **Apply most recent value**: compares the edit's submission time with a UTC timestamp column in the source; needs the source to have one; OSv2 only.
- Delete by a user beats the source; a recreated object does not inherit old edits.
- *Edit-only properties* always take the edit.

Downstream: **materializations** = dataset of merged latest state, optional in OSv2, near-real-time (minutes) or 6-hourly; only the latest snapshot is guaranteed. [object-edits/materializations]

Schema evolution: breaking changes on a type with edits are detected and the save is **blocked until a migration is chosen** (drop, move, cast, backfill, revert); max 500 at once; primary key property not supported. [object-edits/schema-migrations]

OSv1 (Phonograph) "will be unavailable after June 30, 2026"; pages still mix v1 terms (e.g. "writeback dataset" in the actions overview). [object-edits/how-edits-applied]
Not supported: actions on stream-backed object types [object-edits/overview]; editing primary keys [action-types/scale-property-limits].

## 6. Business logic: versioning and reuse
- **One definition, many callers**: "the same action logic and validations can be made available across all user-facing applications" [action-types/overview]: Workshop, Object Explorer, OSDK, API, Automate. Functions back variables, columns, charts, actions, notification recipients/content, webhook payloads, automations. [functions/use-functions]
- **Functions**: SemVer, chosen by publisher, "immutable after creation". Automatic compatibility warnings before publish (dropped function/input, new required input, type change) but "not exhaustive"; behaviour changes not caught. Stable tags can be restricted to protected branches (code review). [functions/functions-versioning]
- **Pin or range**: Workshop, Actions and Automate depend on a pinned version or a caret range resolved at runtime. Actions pin by default. Docs advise pinning under "strict uptime requirements". [functions/version-range-dependencies-for-functions]
- **Auto-upgrade security hole, admitted**: "users who do not have edit permissions on the action can modify the action's behavior by making changes to the backing function." Mitigation: provenance stays that of the minimum version, so a release that edits a new object type fails. [action-types/function-actions-getting-started]
- **Action types** are not consumer-pinned. They carry an auto-increment version, recorded in the log. **[INFERENCE]** I found no way for an app to call an older action-type version; everyone gets the current one.
- **Queries** (read-only, API-named) always serve the latest tag, no semver; make `...V2` by hand. [functions/query-functions]
- **Interfaces**: one action over all implementing types, with uniform criteria. *Interface action type constraints* (Beta) are a contract each type must fulfil with its own action: checks name + parameter shape only, not logic, criteria or side effects - use the description for "requirements that the constraint model does not enforce". [action-types/actions-on-interfaces], [interfaces/interface-action-type-constraints]
- **Least privilege for code**: *Scoped mode* (Beta, recommended) lets a function declare the objects, actions, datasets, markings it may use; the platform mints a restricted token; it can only narrow the caller's rights, and data changes only via a declared action. [functions/scoped-mode]
- Row-level rights: a function reads with the end user's permissions, so results differ per user. [functions/permissions]
- Packaging: action types and functions ship in Marketplace products; criteria must reference groups not users. [action-types/marketplace-action-types]
- User-facing errors: "Write messages that users can act on: state what was wrong and what to change". Counted and alertable apart from system failures. [functions/user-facing-error], [functions/monitoring]

## 7. Automation on the ontology
### Automate (current)
- Conditions: time; object set (added, removed, modified, run on all, threshold crossed); dataset; stream (Beta); after another automation. Effects: action, AIP Logic, function, notification. [automate/overview], [automate/condition-objects], [automate/branching-automations]
- Live (within minutes) or scheduled. [automate/evaluation-frequency]
- Function effects **cannot** write: edits must go through an action. [automate/effect-function]
- **Identity**: effects run as the automation's *owner*; criteria are checked against the owner; history shows the owner as editor; stops if the account is disabled. Alternative: owned by a third-party app's service user. [automate/permissions]
- **At-least-once**, not exactly-once: "ensure that your actions and functions can handle potential reruns gracefully" (idempotent, consistent IDs, check first). [automate/effect-settings]
- Failure: per-effect retries with backoff and jitter; event retries (1-5, <24 h apart) for retryable errors; **fallback effect** gets error message + event id + original input, e.g. to write a failure object; success of a fallback does not resume the sequence. [automate/effect-fallback], [automate/retries]
- Guards: automatic **cycle detection** disables looping automations (opt in to up to 50 cycles) [automate/errors]; auto-mute if all effects fail in >=80% of last 30 events [automate/muting-pausing-expiration]; pause on excessive activity, queue wait 45 min, run 4 h, 10,000 objects per evaluation [automate/limits]; queue to serialise events [automate/condition-settings].
- History kept **six months**; to keep longer, write to an object through an action/fallback. [automate/history]
- Dependencies: one parent -> child only, no chains; fires on success *or* failure. [automate/automation-dependencies]
- Human in the loop: "Decide whether consequential changes should be staged for human review, and include a recovery path". [automate/overview] AIP Logic effects can stage **proposals**: reviewer sees the previewed action and "Agent decision log"; accept executes it. Limit: open proposals visible "for only 24 hours and only to the user who created the automation". [logic/aip-logic-integration-automate]

### Object Monitors: sunset, superseded by Automate
Actions-made changes "may take up to seven hours" to be detected; polling otherwise within 24 h; auto-disabled above 12/hour or 96/day; ran per subscriber. [object-monitors/evaluation], [object-monitors/limits], [object-monitors/overview]

### Foundry Rules (ex-Taurus)
- Low-code conditions over datasets/objects/time series (filter, join, aggregate) producing output rows, for alerting and categorisation. Not a trigger engine: applied by a transform pipeline build. [foundry-rules/overview], [foundry-rules/rule-logic], [foundry-rules/author-and-run-a-rule]
- **Rules are objects**: metadata, custom properties, `logic` as compressed JSON.
- **Changes go by proposal objects**, "analogous to the software development concept of 'pull requests'": author, status (open/approved/rejected), reviewer, old/new name and logic; approve/reject are ordinary actions, so who may approve is submission criteria. Optional. [foundry-rules/object-model], [foundry-rules/rule-permissions]

## 8. State machines and processes
### Machinery
Pages: [machinery/core-concepts], [machinery/draw-a-graph], [machinery/connect-data], [machinery/analyze-and-monitor], [machinery/process-mining]
- Process object = any object type with a string **state** property. States enumerable, exactly one at a time; concurrent conditions become separate/nested processes. Back the property with an enum value type to keep graph and data in sync.
- Transitions are caused by **actions** (or automations that fire on reaching a state). The graph links real actions, so "you can gradually turn your process model into a process implementation".
- **The graph does not enforce itself.** Input states "can be enforced through submission criteria" on the action. "**Output states cannot be enforced**"; validate by reading the logic. Renaming a state in Machinery changes neither data nor dependent criteria/automations.
- **Process log** object per transition: log id, process id, old state, new state, timestamp (required); isLatest, duration, path so far, action type RID, owning app RID (optional; the last tells manual from automated). Built from edit history or an external changelog; lags 2-5 min. Not supported for platform edits on multi-datasource or row-permissioned types.
- **Observation**: count ever/now in state, duration ever/now, Sankey edges, path explorer, duration outliers; builder-defined metrics.
- **Conformance**: objects taking unmodelled states/transitions are "deviations", hidden from the default view and metrics; filtering turns off above 1M log objects.
- **Process mining**: derive the model from logs; new elements amber for confirmation, modelled-but-never-seen elements dashed.
- Intended for agents too: "Managing an AIP use case end to end by orchestrating several AI agents", "supervise AIP workflows with real-time human intervention". [machinery/overview]

### Autopilot
- Kanban + dependency graph: each column a state, each card an object. States "automatically inferred from your automations or can be manually defined". Shows upstream/downstream transitions split manual vs automated, live execution, retry on a card. [autopilot/workbench], [autopilot/workbench-kanban]
- Object timeline attributes every change to an agent or human, with **token usage, runtime, waiting time for human input, "agentic coverage"**. [autopilot/object-timeline]

## 9. Numeric limits
50 object types and 10,000 objects per submission; 3 MB per object edit (OSv2); lists 10,000 primitives / 1,000 object refs; batch 10,000 calls, only 20 for a function-backed action without batched execution [action-types/scale-property-limits]. Functions 60 s default, 4 h under Automate [functions/manage-functions]. Notifications 500 recipients, 50 if content is from a function [action-types/notifications]. Webhook timeout 20 s default, 180 s max; history six months [data-connection/webhooks-reference].

## 10. Admitted weaknesses in one place
- No atomicity with external systems; write skew possible; staged writes stuck on legacy isolation.
- Log misses failures and interface actions; edit history lost when disabled; run history 7 days, automation history 6 months.
- Undo is one toast wide.
- Process graph describes, does not enforce output states.
- Auto-upgraded functions bypass the action's edit permission.
- Avoid NOT conditions on groups/markings: scoped tokens may lack the attribute, "causing the condition to pass and grant more access than intended". [action-types/submission-criteria]
- Action config "does not display permission settings on affected underlying object types"; the builder must check. [action-types/permissions]
- Interface actions: uniform criteria, no logs, no functions. [action-types/actions-on-interfaces]

## 11. Patterns worth carrying to a comparison **[all INFERENCE]**
1. All change through named, typed, guarded verbs, not free edits; the same guard whoever calls (person, app, agent, automation).
2. A guard is data with a human failure message, not only code.
3. Decision record is separate from edit record, and includes the *version of the rule* and the context at decision time.
4. "Must be logged" is declared on the thing being changed, not left to each verb.
5. Preview (test run), sandbox (scenario), proposal (staged) are three separate safety levels before a real write.
6. External writes: first (one, blocking) or after (many, best effort); never pretended atomic.
7. State = property; transition = action; the log gives time-in-state and deviations from the intended path.

## 12. Not found / not covered
- Any statement that failures can be logged as Ontology objects by the action itself (only via Automate fallback effects).
- Any way to pin callers to an old action-type version; any built-in rationale field; compensation/saga support for a writeback webhook that succeeded before a failed commit; exactly-once automation.
- Whether Machinery can block an illegal transition: the docs name submission criteria only.
- Screenshots were not read, only page text; a few guessed URLs returned 404 (e.g. automate/effect-action; the live page is automate/effect-actions).
- Read: nearly all action-type pages, all object-edits and Machinery pages, core Functions, most Automate, core Foundry Rules, and some Object Monitors pages. Not read: action-type pages on structs, attachments/media upload and notification setup; Foundry Rules time-series/setup/legacy pages; most functions language/API reference and unit-test pages; a few long pages only in part (Automate limits/expiration, TypeScript staged writes, parameter filters).
- One docs inconsistency besides reverts: [action-types/permissions] says "If notifications fail to send for whatever reason, edits may still succeed" and unauthorised recipients are just skipped, while [action-types/notifications] says the *default* blocks the action if any recipient lacks access. The latter is a configurable setting.
