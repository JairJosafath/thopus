# thopus "ontology": intent, decisions, evidence, gaps (design reasoning only)

Read at c4f5c6f (2026-12-24). Paths are relative to the repository root. History from a blobless clone in
scratch (the checkout is shallow, 50 commits). Issues/PRs read over `gh api` REST; access worked. Nothing was run:
"tested" below means "the docs/PR say a test exists". [INF] marks my inference.
Short names: ONT = docs/plans/done/ontology.md, OC = docs/plans/done/open-context.md,
RS = docs/plans/done/reshape.md, OH = docs/plans/open-and-hosted.md.

## 1. What "ontology" means here
- "the ontology is the context thopus builds around one problem" (ONT:35): sized to the problem, shaped by
  preferences, lean (ONT:37-42). Public definition: "what thopus knows about your app: its parts, which get built,
  and notes, which agents have to remember" (docs/concepts/how-thopus-understands.md:3).
- Two halves. FIXED CORE: Problem, Unit (typed CRDs, CEL). OPEN REST: Markdown files in `context/` of the Git
  repository `problem-<name>`, any `kind`, `links {to, as}`, `units` (ONT:101-233; docs/design.md:1829).
- Word use: "ontology" is the plan/docs-page name; the CRD/code say "context"/"slice"; the UI says
  "what thopus knows" (docs/plans/done/docs-visual-ideas.md, 2d; docs/plans/done/ui-v2-roles.md:50-54). design.md uses "ontology"
  only when it names the plan.

## 2. Timeline
| When | What | Source |
| --- | --- | --- |
| 2026-09-30 | theos starts as a "C4-inspired model"; "Storytelling first" | docs/design-history.md:11-13 |
| 2026-10-02 | agents get "C4 context" (needs, KPIs, users, relationships) | docs/design-history.md:745; docs/plans/done/2026-10-02-issue-driven-factory-design.md:49 |
| 2026-10-22 | Domains (generic subject knowledge as a pinned template) | docs/plans/done/domains.md |
| 2026-11-14 | #270: three Containers wanted in one repo; two "exist only in the diagram" | issue #270 |
| 2026-12-01 | owner: ontology before launch/hosting; an early draft "discarded as too hasty", "discuss first and draft after, and that discussion is not finished" | commit 45a8b561, open-and-hosted.md lines 43-49 of that version; PR #403 |
| 2026-12-06 05:04Z | plan written from the owner's discussion | commit 67159af2, PR #497 (merged 21:18Z) |
| 2026-12-06 08:58Z | open-context PR opened, before the plan was merged | PR #511 |
| 2026-12-07 02:51Z | all 7 steps merged, epic closed: about 22 h after the plan PR opened | epic #498 closing comment |
| 2026-12-08 | context audit, `lean` cap | #546, #551 / PR #583 |
| 2026-12-24 | docs page "The ontology" | #707 / PR #717 |
Shipped in v0.33.0 (PR #534), a deliberate API break without migration (docs/design.md, Compatibility).

## 3. Problem it was meant to solve
- "C4 describes software, and only in one shape: a system holds Containers and every Container is its own
  repository, whatever the idea." (ONT:27-28)
- Owner's words: "allows the context generation around a problem that needs a solution to be dynamic to the scale of
  the problem and how the solution is preferred to be crafted ... simple setup for solving simple problems, more complex
  setups for complex problems ... adapt lean methodologies and iterate over time and grow" (ONT:28-33).
- Concrete trigger for the shared-repo part: #270.
- Commercial: it is the "fundamental change" to land before launch and hosting; hosting C4 "would build onboarding,
  docs and a first run for a model that is about to be deleted" (OH, decision 3).
- So the aim is right-sizing the setup and briefing coding agents. It is NOT modelling a business's data/operations.

## 4. Palantir as an influence?
- NO recorded influence. "Palantir"/"Foundry": zero hits in docs/ and README; 0 issues and 0 PRs for Palantir (body and
  comments searched); "foundry" gives 0 issues and 3 PRs that are only dependency bumps (#591, #643, #759); no commit
  message across the 4868 commits.
- Influences that ARE named: C4 (replaced); Rakazo and Inbox Zero, for the business model only (OH, "The model the owner
  named"); Warp's factory, for positioning and measurement (OH decision 9; docs/plans/done/measure-and-improve.md:3-6).
- No text explains why the word "ontology" was chosen. The owner's design discussion itself is not in the repo, so an
  unrecorded influence can't be excluded.

## 5. Decisions (who, why, still true?)
| Decision | Who | Reason given | Still true today? |
| --- | --- | --- | --- |
| Fixed core + open rest; nothing checked about a `kind` (ONT:208-212) | owner | the label only; no longer argument | Holds. OC choice 3 adds only "one word" |
| Work kinds know only their Unit, never the Problem/context (ONT:49-52) | owner | "work whatever the context looks like" | Holds, guarded by a call-graph test (OC:55; docs/design.md:1846) |
| Slice = files naming the Unit + one link step (ONT:219-221; internal/model/opencontext.go:248) | call | "the slice an agent needs, not the whole graph" | Holds; no evidence one step is the right number |
| Slice computed by the Problem controller, path on Unit.status.context (ONT:221-227) | call | "work kinds never parse it" | Holds |
| Preferences in CRDs, not files (ONT:270-272) | call | "nothing thopus acts on lives in a file anyone can push to" | Holds |
| Only what thopus acts on is typed (ONT:276-279) | call | the operator must enforce `layout` | Holds |
| Learned preference needs the person's yes (ONT:57, 281-290) | owner | - | Holds; answer only in a round with a new prompt (docs/design.md:1892 on) |
| Lean start is guidance, not a rule (ONT:235 on: "nothing in the operator does") | plan | planner sizes the setup | Holds; PR #527: "Whether a real model follows Start lean. Only the guide's wording is tested" |
| Monorepo default (ONT:54) | owner | #270 | Holds; but v0.33.0-0.33.2 TypeScript/Python/AWS Units fail their own checks in a shared repo (ROADMAP.md, "Apps that share a repository"), fixed on main |
| No migration (ONT:70) | owner | "Nobody runs thopus" | One-time licence: v1beta1 now promises no removal, no tightening of CEL (docs/design.md, Compatibility) |
| A file's name is its identity; no clash with Unit names (OC:39) | builder | unique by construction | Holds |
| Slice quoted in every role's prompt, 16 KiB (OC:53; internal/agentrunner/prompt.go:107) | builder | "every role reads it with no extra step" | Changed: `lean` gives reviewer/verifier/judge 4 KB (#551); `default` unchanged |
| Graph copied to Problem.status.context, form only, first 100 files, 20 links (ONT:303-309; opencontext.go:296) | call | "the UI reads only the resources" | Holds |

## 6. Alternatives rejected
- Rollout only: A one cut-over ("huge unreviewable change"), B side by side ("two models and every rule twice for
  weeks"), C grow Container ("first steps still look like C4") (ONT:84-97). Chosen: "a clean target, built as a short
  stack" ("we don't care about the old way", owner).
- No C4 objects generated as an intermediate step (OH:45-46).
- Closed-source engine: rejected, because obscurity is the bigger risk and one owner can't keep two top layers (OH decision 1).
- Whole graph to each agent: rejected in one clause (ONT:221).
- NOT discussed in any plan I read: typed/declared kinds or link types, a per-Problem or per-Project vocabulary, context as
  a CRD, a graph store/query API, embeddings/retrieval, reuse of context across Problems. The alternatives table compares
  how to ship, not how to represent knowledge.
- Explicit non-goals (ONT:60-72): "Describing a whole company" (but "built so that new kinds of context can appear
  later"); "Agents acting on non-software things. Context is read, not acted on"; learning from real product users
  ("nothing in thopus collects them today"); a migration.

## 7. Evidence that it helps agents: none found
- "No real `context/` or slice is on record. Say 'made up'" (docs/plans/done/docs-visual-ideas.md:533). The public page
  says its webshop notes are "made up" (docs/concepts/how-thopus-understands.md:9).
- docs/results.md is the C4-era MVP; docs/results-v3.md is monitoring/I/O. Neither concerns the ontology.
- With real models there is one recorded change, on 0.3.0, long before the ontology (docs/reference/status.md:3, 29).
- Stand-in runs don't fill the gap: the stand-in planner (internal/model/problem_standin.go) has no code for context, and
  PR #529 says it proposes no preferences, PR #528 no reshapes. Those paths are covered by envtest/table tests where the test plays the planner.
- What IS tested: plumbing. A never-seen kind (`Flibbertigibbet`) reaches the slice, the sandbox env and the prompt (PR #511).
- #546 (static reading, "No model was run"): slice up to 16 KB / about 4,000 tokens per role; "Yes" needed for implementer
  and triager, "Rarely needed to judge a diff" for reviewer, "Rarely" for verifier. These are judgements, not measurements.
- Benchmarks compare Agents (harness, approach, model) and `lean` changes many things at once besides the slice cap
  (docs/plans/done/harness-choice.md, decisions 4 and 7). I found no variant "with/without slice". [INF] so today's
  tool can't isolate the ontology's effect without a new approach or a Unit without context.
- TaskRunContext records promptBytes, tokens, tools, not which slice/commit was read (api/v1beta1/task_types.go, TaskRunContext).
  [INF] an outcome can't be traced to a note.
- Same gap for Domains: no update path "before anything shows the domain text helps" (docs/plans/done/domains.md:101).

## 8. Promised or implied, not built
1. **Context removal.** OC:43-46: "Removal comes with reshape (step 5), which needs it". RS decision 9 (RS:107-109) then says
   "step 3 left context removal out". design.md: "A round adds or rewrites context and removes none" (design.md:1850).
   Each step pointed at the other; I see no open issue for it (21 open on 2026-12-24).
2. **Automatic lessons.** ONT:215-218 promises lessons from "a task that failed twice in the same place, a reviewer's
   repeated finding". A tending round (the round the factory starts itself on failed issues) may write only failed.yaml,
   summary.md and issues; any other file refuses the plan (internal/model/autopilot.go:595-611). So a lesson is written only
   in a round a prompt/request started (docs/plans/done/docs-visual.md, "The ontology", Careful; docs-visual-ideas.md:515).
3. `status.place` "follows once both have merged" (ONT, Reshape): dropped on purpose (RS decision 7).
4. Reshape cases left out: a move out of a shared repo; folder Units in a repo whose root a Unit owns (RS, Left for later).
5. The no-cluster path (ONT, "Without a cluster"): built, then removed by #545 (OC choice 7).
6. How the graph reads with a large real context: "Left for a person to check by hand" (PR #530).
7. External agents get none of it: "Also not given: the model's context" (docs/plans/done/external-agents.md:307, written
   before the ontology); nothing I found changes that for the slice. Sound reason there: the offer is posted on the Git
   host, so "the model's context is not published" (same file:110). [INF] still a gap for "humans and agents are equal".

## 9. Docs that later changes contradict
- design.md:37 "nothing else is modelled" and :54 "One truth. The model is custom resources in the cluster's API" vs
  :1829, the context, whose truth is Git. The rule "CRDs are the truth" survives only by the reading "nothing thopus ACTS on
  lives in Git" (ONT:270-272).
- ONT:215-218 (lessons) vs autopilot.go:595-611, above. PLANNER.md rule 18 still offers "a lesson from a failed issue"
  (internal/model/planner.md:532-535): possible only in a prompted round.
- ONT Goal 1 / "Without a cluster" vs #545.
- ONT status and RS say the UI shows no reshape/preferences; the UI's decisions code now reads both
  (ui/src/model/decisions.ts:315 for proposals), so that "left for later" is partly stale.

## 10. What C4 had that was lost
Before #508 a SoftwareSystem had typed `needs` ("the outcomes the system exists for") and `kpis` ("how you know the
system delivers"), and `c4Context` put needs, KPIs, users (Person) and described Relationships into EVERY agent run
(softwaresystem_types.go and internal/controller/task_context.go at ff8aea57). Now unitContext gives the Unit, its `uses` and a
reshape (internal/controller/task_context.go:33; internal/model/context.go:52); `uses` is {unit, bundles}, with no description
(api/v1beta1/unit_types.go:270). Purpose, users and why-links arrive only if the planner chose to write a note.
Disproof tried: the plan says what c4Context adds "becomes the Unit, its `uses` and that path" (ONT:230-231), so the shift was
deliberate; but no plan names needs/KPIs or says why they went. For a hand-written Problem nothing replaces them.

## 11. Settled rules that bound any improvement
- CRDs are the truth; UI/clients enforce nothing (AGENTS.md; design.md:19).
- Fixed core / open rest, and work kinds read only their Unit (owner goal + guard test). Typed knowledge that a Task acts on
  must reach it through a Unit field or a file, not by reading the Problem.
- Only the operator writes `problem-<name>` main (internal/controller/problem_workspace.go, ProtectBranch); the planner proposes. No direct
  human edit: correct a note by prompt (docs/concepts/how-thopus-understands.md, "To correct a note").
- Scaffold once: Domains and Connectors added later don't reach old Units (`AddedAfterScaffold`).
- One Project per namespace, no cross-namespace references, "reuse is by copying" (design.md:36).
- v1beta1 compatibility: only additive; no removal, no tightened CEL. [INF] a later vocabulary must be opt-in; the files
  themselves are not CRDs, but refusing old notes would break running Problems.
- Agents never touch a cluster; no agent runs a real model: proof that notes help needs a person (cf. #601).
- Merges only by operator; planner can't approve its own learned preference.
- Lean anti-goal: the one-line idea may not get harder (ONT:78-79). Any richer model must cost nothing when unused.
- etcd: status shows form only, capped at 100 files.
- What can be configured is configured (AGENTS.md).

## 12. Judgement of the reasoning (each criticism tested)
GOOD
- One sharp principle, "type only what the system acts on", applied consistently (ONT:270-279).
- Decoupling with a test that fails, not a convention (OC:55).
- Decisions labelled (owner)/(call) with reasons, plus non-goals and falsifiable anti-goals (ONT:60-82).
- Human consent for learned preferences, and evidence attached.
- Honest records: PRs' "Not tested", "made up", status.md levels.
NOT SO GOOD
- Slice policy (one step, 16 KB) is asserted, not derived. Disproof: `lean` revisited the cap (#551), but by judgement.
  Files are sorted by name and the prompt quotes up to 16 KB while ONE file may hold 64 KB (opencontext.go:51), so
  [INF] what is cut depends on the alphabet. Mitigation: the whole file is cloned and its path named.
- Links/kinds carry no meaning to thopus: a typo'd kind or synonym link passes. Disproof: that is the owner's choice and
  keeps the simple case free. It stands only as a cost: no query, no consistency, no impact analysis.
- UI value unproven: the audit marks the Context tab "∅ for daily jobs (explainability)"
  (docs/ux-research/02-thopus-ui-audit.md:163).
- One slice per Unit, only within one Problem; no reuse between Problems. Declared scope, so a limit rather than an error.
BAD
- No measured or even observed evidence on a real run (section 7), and no plan step asked for it: "How we know it worked"
  lists stand-in tests only (ONT:365 on). Disproof tried: results*, status.md, measure/velocity plans, issues: nothing.
- The learning loop is cut where it matters: factory-started failure rounds can't write lessons, and nothing can be removed (section 8).
  Disproof: tending rounds are limited on purpose ("no say on the story") and a rewrite can neutralise a note; but the
  plan names exactly those failures as the source of lessons, and a neutralised note still takes slice space.
- Representation alternatives never weighed (section 6), and the needs/KPI loss is unrecorded (section 10). Disproof: the owner's
  discussion may have covered them; it isn't in the repo.

## 13. Not established
- What the owner's 2026-12-06 discussion said beyond the quotes. Whether any private install has real notes.
- I read design.md by section, not whole; the code only where a design claim needed checking.
