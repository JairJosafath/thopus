# thopus: the custom resources as an ontology of a software factory
Commit c4f5c6f. Read-only; nothing run (no tests, no cluster). Claims are from reading code/docs; [I] = inference.
"~" = within a few lines. The feature called "ontology" (notes in context/) is out of scope here.
Maturity caveat: approval rules, triage, specs, verifier, schedules, Benchmarks/Scorers, chat (Slack), GitHub/GitLab, deploys, SSO are "Tested against fakes": docs/reference/status.md:35-37,57-58,65-79,93.

## 1. Object types: 21 kinds, one group/version, all namespaced
Model table: docs/design.md:93-116 (18 kinds; AlertSource, Chat, TestEnvironment are described elsewhere: design.md:986,2289).
Identity = metadata.name in a namespace ("metadata.name is the stable id": design.md:~97). No references across namespaces, reuse is by copying: api/v1beta1/shared_types.go:20.

| Kind | Meaning | Parent (spec) | Lifecycle in status |
|---|---|---|---|
| Project | whole story, one per namespace; name == namespace (config/policy/project_name_policy.yaml) | none | conditions; factory version (project_types.go:78-100) |
| Problem | idea + prompts, or hand-written group of Units | none (Project by namespace) | HandWritten/Pending/Planning/Applying/Planned/NeedsInput/Failed problem_types.go:479-492 |
| Unit | an app/part in a repo or folder | problemRef unit_types.go:37 | Pending/Scaffolding/Ready/Failed :508-511 |
| Crew | agents + rules + releases for one Unit | unitRef crew_types.go:35 | Waiting/Idle/Working/Paused :604-610 |
| Task | one goal carried to a merge; kinds Implement/Plan/Triage/Spec/Score | unitRef :89 XOR problemRef :95 | 10 phases task_types.go:272-290 |
| Session | person/agent in a devcontainer | unitRef session_types.go:39 | Active/Stale :57-58 |
| Agent | harness, model, image, limits, creds; or `external` | none | no status |
| Framework, Standard, Compute, Deployment, Connector | pinned template + supportedTypes | none | no status |
| Domain | pinned template of subject knowledge (no supportedTypes) | none | no status |
| Bundle | named combination of the 4 sides | none | no status |
| GitProvider | Git host + credential | none | conditions Events/AgentAccess/Capabilities |
| DeployTarget | where releases ship; tier, approval | none, not owned | Ready |
| TestEnvironment | leasable tools | none, not owned | Ready/CredentialsValid/CI |
| AlertSource | sender of alerts -> issues | none, not owned | Ready |
| Chat | rooms + people mapping | none, not owned | Ready/Invited |
| Scorer | criteria + judge Agent | none, not owned | Ready + counts |
| Benchmark | same goals under variants | unitRef benchmark_types.go:67 | Done |

Shared shapes: Go structs only. LocalRef; CatalogEntrySpec embedded by 5 catalog kinds (shared_types.go:~94-140); metav1.Condition; CheckStatus, TokenUsage. Condition NAMES are shared constants (shared_types.go:146-204) but there is no declared interface ("has phase", "has parent", "is catalog entry") that a client can query. Closest: the kubectl categories `thopus` and `c4catalog` (e.g. agent_types.go:248), and the UI's hand-written lifecycle dictionary, ui/src/model/lifecycle.ts (path, exits, what a person does, "moves").

Task is five types in one: `kind` + ~30 CEL rules in task_types.go say which fields go with which kind.

## 2. Link types
General: target is a name in the same namespace. CEL checks shape, exclusivity, immutability, NOT existence. No webhooks by design; "the operator checks compatibility after creation": docs/dev/api-and-controllers.md:~29-33.

| Link | Card. | Where | Checked | If it dangles |
|---|---|---|---|---|
| Unit->Problem | N:1, immutable | unit_types.go:37 | after | ReferencesResolved=False NotFound; Ready stays Ready: unit_controller.go:236-247 |
| Unit->GitProvider, Bundle XOR Framework/Standard/Compute/Deployment | N:1 | :97-125 | after | Unit Pending, message names each missing: unit_controller.go:325-337; modelfacts.go:109-150 |
| Unit->Connector (string) | N:M, max 10 | :68 | after | same; added later = AddedAfterScaffold |
| **Unit->Unit `uses`** (string + bundles) | N:M, max 20 | :79,:270-275 | self-use only (CEL); a planner's plan: model/problem.go:~872-890 | **nothing says so**: modelfacts.Resolve never reads uses; "named alone: the context informs, it doesn't gate": task_context.go:31-45 |
| Unit->DeployTarget (string) + `after` | N:M, max 5 | :290,:297 | after | Deployed condition |
| Problem->Domain (string) | N:M | problem_types.go:62 | after | named missing |
| Problem->Agent planner/implementer/reviewer/designer | N:1 | :451-468 | after | NeedsInput NotFound. `designer` is read by nothing: design.md:1253-1254 |
| Problem.releases->Unit (string) | | :233 | after | |
| Crew->Unit; Crew->Agent x5 + routes | 1; N | crew_types.go:35,49-92,207-217 | after | UnitNotFound crew_controller.go:169; AgentNotFound :432 |
| Task->Unit/Problem/Agent/reviewer/verifier | N:1, mostly immutable | task_types.go:89-117 | after | UnitNotFound task_controller.go:226; AgentNotFound :277,:294 |
| **Task->Crew** | N:1 | LABEL only: crew_controller.go:51,:372 | no | gone Crew = no cap, no pause, no rules: task_controller.go:442-464 |
| Task->Task `continues` | | status :894 | | |
| Score Task->Scorer + generation + judged Task + copy of criteria | N:1 | :184-204 | | self-contained |
| Benchmark->Agents, Scorers | | benchmark_types.go:47-54,:102 | after | Unit: BenchmarkUnitNotFound :108. **Missing Scorer is skipped in silence**: benchmark_controller.go:285-291, so judged() is true without it :312-325 |
| Scorer->Agent | N:1 | scorer_types.go judgeRef | after | ScorerJudgeNotFound scorer_controller.go:143 |
| AlertSource route->Unit | | alertsource_types.go:109 | after | |
| *->Secret | | LocalRef in 8 kinds | after | SecretMissing etc. |
| ownerReference | tree | adopt(): common.go:36-67 turns spec parent into ownerRef + labels | | cascade delete |

External objects (half the model lives on the Git host):
- Task -> issue number (spec :132), branch, commit, mergeCommit, pullRequest (status :849-862); followUps and byHand are URL strings (:839,:845); standardChange.issue (:740).
- Issue -> Task/schedule/alert/bump by hidden marker lines in the body and `unit/<name>` labels.
- Problem -> its own repo with each round's plan.
- Nothing stops deleting an Agent, Standard or Unit that others name (no finalizer or guard; only finalizers are problem-bot, problem_workspace.go:160, and ci-runner-record).

## 3. Actions
There is no "action type" object. An action is one of: spec patch, annotation, issue label/comment, PR review, agent result, operator decision.
Two hand-kept allowlists are the nearest thing to an action catalogue: ui/server.mjs (table in design.md:2228-2250) and internal/model/chat_request.go:396-415. The Go one says of itself "each is the UI's entry it names ... and no wider"; both are checks of shape, not of business preconditions.

| Action | Who | Checked first / where | Record left |
|---|---|---|---|
| Create/edit any CR | person with RBAC | CEL, 4 admission policies | managedFields (manager, not user) |
| Approve spec / change; ask changes; answer parked issue | person: Git host review, or chat/OIDC annotation `-by` | admission policy: no system: identity, -by == request user (config/policy/task_chat_annotations_policy.yaml:44-60); commit must be the head; factory accounts don't count (model/spec.go:167-215) | status.approval.approvedBy, issue comment. BEST CASE |
| Approve a deploy, production too | anyone who can patch Units; with ui.actions.enabled (off by default) and no sign-in, over port-forward, the UI ServiceAccount (docs/operate/access.md:~14; dist/chart/templates/ui/rbac.yaml, service-account binding) | stale-page test ui/server.mjs:402-427; gate model/deploy_ship.go:~278 | `approved: <version>` only: unit_types.go:307-311. NO actor, time, reason (from chat a thread post names the person) |
| Prompt | person | append-only CEL problem_types.go:~30-32 | text, no author/time :94 |
| Accept/decline request | person | UI allowlist | issue number in a list, no actor :283,:291 |
| Pause/resume | person, or Problem | CEL pauseRuns needs paused | boolean; paused-by only ever says "problem" (shared_types.go:368-375) |
| Retry, standard-take/keep, rerun-release, run-schedule, accept-repository | whoever can annotate | ref/id must match | several are removed after use (unit_controller.go:402-407); why ignored = log only (unit_standard.go:731-734); kept files stay in status.standard.kept |
| Label an issue status/ready | Git host write access | criteria checklist, open blockers, max attempts: model/crew.go:280-425 | Git host timeline names the person |
| Agent: push, verdict, triage, plan, `Blocked:` | the run | termination message, parsed; operator applies | status + PR review/comment |
| Operator: start, merge, hand back, tag, deploy, file issue | operator | pure rules in internal/model (e.g. awaitingApprovalStep model/task.go:~1868) | section 4 |

## 4. Decision record: can someone later ask why?
On the Task (in etcd): history (64 newest, message 200 runes: model/history.go:21-26), runs (64 newest) with agent/harness/model/approach COPIED at run time (task_types.go:~450-475) and harnessVersion, cost, tokens; approval {require, rule no., reason, commit, rules hash, approvedBy, inChat, raisedByReviewer} :683-733; triage; spec.approvedBy; latest review and verification; Succeeded reason.
On the Git host (durable): pickup comment naming Agents + rounds (task_issue.go:67-84); review per round on its commit, "Review by <agent>, round N" (:171-176); closing comment + ApprovalNote who let it in and why (:263-268; model/approval.go:259-278); annotated tags; milestones; Problem's repo keeps each plan. Squash message = "Task X, round N" + bot co-author (task_actions.go:1049-1053).

| Question | Answer |
|---|---|
| Why merged, by whom approved, on what commit? | Yes, while Task exists; mostly yes on Git host after |
| Why rejected in round 2? | Only on the Git host (status.review is latest only :902) |
| Why was a version let into production, by whom? | **No** (only that it was) |
| Who paused it / wrote this prompt / changed the approval rules? | **No** in thopus. Kubernetes audit log, if the cluster keeps one: relied on once in docs/plans/done/crew-schedules.md:187; I found no user doc telling an operator to turn it on |
| Under which version of the rules? | Partly. approval.rules = 16 hex of a sha256 (model/approval.go:219-233); the text of old rules is kept nowhere. Reason sentence has the deciding rule |
| Under which operator/prompt version, Agent generation, Standard ref? | Not on the Task (no such field in TaskStatus). Standard/guides recoverable from Git at the commit; operator version only as "now" on Project.status.factory |
| What did past releases/deploys look like? | Tags on host; Crew keeps lastRelease only (crew_types.go:722), Unit.status.deploys current state only |

Retention: Problem.history 20 rounds (problem_types.go:~1475). No Task GC found, so they last until Unit/Problem deletion cascades and removes them all. Events: Task emits only two kinds (task_actions.go:244,:836); Problem/Unit/Crew emit more; Events expire. Prometheus gauges have no actor.
Contrast inside thopus: the Score Task copies generation + criteria text (task_types.go:184-204): the pattern the rest lacks.

## 5. Permissions
- Agent: no ServiceAccount token, bot writes one repo (`write:repository,read:package` ports/agentaccess.go:29), no push to main, protected paths, network fence, model key behind proxy: design.md:848-870. No API access at all, so it reads the model only as prompt + clones. AGENTS.md, docs/agents, .claude, .thopus.yaml can never be allowed (CEL task_types.go:141).
- External agent: Git host only; only a person sets it (config/policy/external_agent_policy.yaml).
- Person: Kubernetes RBAC per KIND (admin/editor/viewer roles in config/rbac). Not per field or per action: patch on units = approve production, change checks, change uses. [I] a second approver can't be required for a deploy.
- Operator: generated RBAC, no create/delete on catalog. UI: may reach only factory.thopus.io (ui/server.mjs:61); chat impersonates the person.
- Rules of who-may-approve live in the operator and admission, not on the object type.

## 6. Querying
- kubectl by label (project/unit/problem/crew/issue), printcolumns, categories. Kubernetes has no joins.
- Controllers: 5 field indexes (indexes.go:31-47), incl. reverse `uses`.
- UI: loads every kind, joins in the browser (ui/src/k8s/sources.ts:307-370; model/search.ts:65-90 searches kind/name).
- Agent: unitContext only: its Unit, the Units it uses, one step (task_context.go:31).
- No "what depends on this Agent/Standard?" answer anywhere central.
- Gap [read, not run]: UI watches `domains` (sources.ts:~352, types.ts:679) but its reader ClusterRole has no `domains` (dist/chart/templates/ui/rbac.yaml:22-42; config/ui/rbac.yaml same). Read is optional so the page loads, but Domains can't be read. Scorers/AlertSources are not in the role either, nor watched by the story.

## 7. Judgement (each tried against the code first)
GOOD
1. Typed kinds, CEL immutability, append-only prompts; parent in spec -> ownership tree.
2. Missing refs are named in a condition with a reason; docs/reference/conditions.md is a lookup of reasons.
3. Change approvals: named person, bound to commit, forged names refused at admission, rule + reason kept.
4. Runs copy their configuration; Score Tasks copy criteria + generation.
5. Decisions are pure functions in internal/model (AGENTS.md layering), so each rule is testable: near to "functions".
6. Agents hold no model access; closed allowlists for UI and chat; human-readable trail on the Git host.

NOT SO GOOD
1. Existence of links checked only after creation, no delete guard. (Tried: deliberate, good for apply-in-any-order; conditions mostly cover it.)
2. `uses` and Benchmark scorerRefs dangle in silence; "same Problem" for uses is a comment + planner check only. (Tried: ReferencesResolved, crew_bump: neither reports.)
3. Links are untyped strings in places, Task->Crew is a label; no registry of links, so the UI, controllers and chat each re-derive them.
4. Shared shapes exist in Go only; design's table omits three kinds; dead `designer` field.
5. Allowlists of actions kept twice (JS and Go) with shape checks only.
6. Old rule text, earlier reviews, past deploys/releases not kept in the model.

BAD
1. No uniform action record. Same weight of decision, different trail: approving a change needs a named person and leaves name+commit+reason; approving a PRODUCTION DEPLOY needs neither and leaves a version string. (Tried: chat post names the person; managedFields gives manager, not user; audit log is outside thopus. With OIDC the API server knows, thopus doesn't.)
2. A waiting person-gate fails OPEN: clear a Crew's rules, or delete the Crew, and a Task held for a person merges on agents' approval; status.approval is set to nil (task_approval.go:64-80; model/task.go:~1887; clearing is tested at task_approval_test.go:401-406; deletion is read from task_controller.go:442-464, no test found). (Tried: design.md:~1320 documents it for changed rules; the end message keeps the sentence "rules no longer ask for a person". But who removed them isn't recorded, and a SPEC in the same state keeps waiting because an empty specApproval still means Person: the two gates disagree when the Crew is gone.)
3. The in-cluster record dies with the Unit (cascade), and no version of operator, prompts, Agent or Standard is on the Task, so "under which rules" can't be answered from the model later. (Tried: Git keeps the comments and the Standard's files; the rest is lost.)

Seeds for the comparison [I]: action types with parameters+preconditions+actor+reason declared once and used by UI, chat, kubectl; an append-only decision record outliving its subject; link types as declared data; pinning rule versions as Score Tasks do; proposals already exist in thopus for plans, reshapes, preferences and Standard changes (status.needsYou), not for edits to the catalog or rules.
