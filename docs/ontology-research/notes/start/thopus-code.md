# thopus's ontology in code (HEAD c4f5c6f, read only)

Marks: [V] I ran it (probe test injected with `go test -overlay`, repo untouched); [I] inference; otherwise read in code.
pc.go = internal/model/opencontext.go. `api/`, `internal/` paths are relative to the repository root.

## 0. What "ontology" is here
No kind, type or package is called Ontology. The word covers "the context thopus builds around one problem" (docs/plans/done/ontology.md, "Why"), which in code is four things:

| Layer | Where | Typed? | Who writes | Reaches agents as |
|---|---|---|---|---|
| Fixed core: Problem, Unit, `uses`, `connectorRefs`, `place` | CRDs: problem_types.go:35+, unit_types.go:32-79 | yes, CEL + operator | person, or planner's plan applied by operator | short "Where the application fits in its system" text (internal/model/context.go:104, prompt.go:505-508) |
| Open context: `context/<name>.md` + `slices/<unit>.md` | Git repo `problem-<name>` main, pc.go:38-46 | form only | planner agent via plan/context/; only the operator pushes main | quoted in the prompt |
| Domains (hand-made subject guides with glossary) | catalog entry Domain, `spec.domainRefs` problem_types.go:55-62 (max 5) | names only; Markdown | template authors | files `docs/agents/domain/<name>/` in the Unit's repo |
| Preferences, layout | problem_types.go:64-81; status 1384-1392 | layout typed, rest sentences | person; planner proposes, person says yes | planner only, `model/preferences.yaml` |

C4 (SoftwareSystem, Container, ...) was the previous ontology and is gone.

## 1. Exact schema of the open context
Front matter (pc.go:114-119):
  kind:  required, one word ^[A-Za-z][A-Za-z0-9-]*$ (pc.go:80, 128-132); "thopus knows none of them"
  name:  required, == file name, a DNS label (pc.go:95, 133)
  links: [{to, as}]  `to` required, `as` optional (pc.go:75-78, 137-140)
  units: [unit]      optional
then free Markdown. Max 64 KiB a file, 100 files a round (pc.go:49-54); no cap on the total on main.
No properties, data types, cardinality, keys, actions, states, inverse links, inheritance, versions, status or owner.
Example, the planner guide's own (internal/model/planner.md:826-836):
  ---
  kind: Concept
  name: checkout
  links:
    - {to: api, as: kept-by}
  units: [web, api]
  ---
  A shopper checks out once with every item in the basket; the order is paid before it is kept, never after.
No sample in config/samples holds a context file; the only others are test fixtures (problem_context_test.go:32-48).

Fixed core relations: `uses: [{unit, bundles}]` max 20, same Problem (unit_types.go:70-79, 270-282); `connectorRefs` max 10 (:59-68); `place` immutable except by a Move (:30).
Problem: `idea` max 4000 chars, immutable (problem_types.go:41-43); `prompts` append-only, 50 listed (:83-94); `description` 1000 (:53).
Status mirror for the UI: `Problem.status.context[]` {kind,name,links≤20,units≤20}, first 100, no text (problem_types.go:745-787, 1402-1414; pc.go:308); `Unit.status.context` {repository, path} (unit_types.go:973-979, 1162-1173).

## 2. End to end
1. Person writes `spec.idea` / appends a prompt. Operator renders problem.md, model/, PLANNER.md to main (problem_workspace.go:89-130) and protects main so only the operator pushes (:135-141).
2. Planner agent reads the guide, incl. rule 18 (planner.md:532-548), and `context/`; pushes only plan/ to branch plan/<n> (agentrunner/plan.go:61-65).
3. Operator checks: ParsePlan -> ParseContextDir (problem.go:358-364); CheckPlan -> checkPlanContext (problem.go:810, pc.go:222) over main's context merged with the round's, against the plan's Units (problem_round.go:466-478). A refusal goes back to the planner as feedback for its next try.
4. applyRound checks again (problem_apply.go:131-148), makes Units, then mergePlan (:183, :720-766) writes plan, context/ and every slices/<unit>.md in ONE commit, before Crews and issues exist (comment :176-182, a fixed race).
5. Slice = files whose `units` name the Unit + context files those link to, one step, verbatim (pc.go:248-286). recordContexts points Unit.status.context at it (problem_context.go:105-132).
6. Task controller reads only that field (task_actions.go:369-374), adds read access (read_access.go:92-97), sets THOPUS_CONTEXT_REPOSITORY / _PATH (task_sandbox.go:720).
7. Runner clones it read-only at each run's start (run.go:422, git.go:361-385) and quotes it in the prompt, up to 16 KiB (prompt.go:105-107, 755-774) for implementer :144, reviewer :260, triager :374, scorer :436, spec writer/reviewer spec.go:103,151, verifier verify.go:113. Approach `lean` cuts reviewer/verifier/scorer to 4 KiB (approach.go:106-118). Unreadable slice is said in the prompt, not fatal (git.go:358-370).

### Edits after scaffold
- Open context: live. A later round rewrites a file by name; slices are recomputed; the next run clones the new slice. But nothing is triggered: status.context is unchanged when repo+path are equal (problem_context.go:121-123), so no Task, issue or review of already built code follows unless the planner files an issue itself. No Task records which context commit it read (no such field in task_types.go; its `context` at :512-517 is token counts).
- Domains: scaffold once. A changed domainRefs only sets DomainsApplied=False / AddedAfterScaffold (unit_domains.go:44-71). A changed Domain template doesn't reach built Units (templates/webshop-domain/.thopus/README.md, "Scaffold once").
- Planner may not change an existing Unit's place except by reshape, and connectorRefs/uses only grow (problem.go:817-840).
- Person: no way to edit context but a prompt; no spec field for it, main is operator-only (problem_workspace.go:135-141). A Git-host admin could still bypass protection [I].

## 3. Enforced / accepted silently
Enforced, at plan check and at apply, by the operator (never by CRD/CEL, since context isn't in a CR):
- front matter parses, kind one word, name==file, link/unit targets exist, context name != Unit name, size, count (pc.go:90-215)
- names unique by construction (file name); a duplicate = a rewrite (MergeContext pc.go:173)
- main's whole context is rechecked each prompt round, so a dangling link after a Unit is deleted by hand refuses the next plan until the planner rewrites that file [V: "context/cart.md: links to "web", which is neither..."]. Merged-away Units are excepted (reshape.go:274-284).
Accepted silently [V all]:
- unknown keys: `unit: [api]` (typo) and `relations: [{to: ghost}]` pass; the file reaches nobody. YAML decoder is not strict (pc.go:122), on purpose ("a key thopus doesn't know is the planner's", :113), while preferences/domains/releases/parallel use KnownFields(true) (preferences.go parsePlanPreferences, problem.go:380-400).
- a file with no `units` that no named file links to: no agent ever sees it, no warning.
- `kind: Concept` vs `concept`; a link with no `as`; a file linking to itself.
- two files saying opposite things ("a cart expires in 1 day" / "never expires"): thopus reads no text.
- context link `{to: web, as: uses}` vs Unit.spec.uses: never compared.
Slice blind spots [V]: a link to a Unit gives that Unit nothing; inbound links are ignored (a Decision that links to `cart` doesn't reach cart's Unit); two steps away is dropped.
Slice order is alphabetical, own files then linked (pc.go:261,270), so clipping cuts by name, not importance.

## 4. Checking the software; learning back
- No code compares built software with the open context. Tests assert only that the slice reaches prompts.
- Reviewer prompt quotes the slice with no instruction to use it. Criteria: goal, correct, AGENTS.md + style, "fits what the application is for" (prompt.go:276-280). Slice text introduces itself only as "what the planner knows" (:772-773). An LLM reviewer may use it anyway [I].
- Contrast Domains: AGENTS.md.tmpl tells implementers to follow them and reviewer.md.tmpl says a listed mistake is BLOCKING (templates/go-standard/AGENTS.md.tmpl:36-49, docs/agents/reviewer.md.tmpl:35-46; review-style.md:19-20; same in ts, python, go-operator, aws Standards). So the static layer is judged by an agent, the dynamic one isn't asked for.
- Feedback path: only the planner writes context. It sees Units' open issue titles, suggestions, failed issues with reasons (planner.md:28-46), not the code: its sandbox gets only the Problem repo, no related repos or read secret (task_kinds.go:241-247), and model/units.yaml has repo name + issue titles (problem_workspace.go:133-149). Unit agents get the slice read-only and are given no way to propose a change.
- Tending rounds, the ones that decide failed issues with no person, may not write context: any other file refuses the plan (autopilot.go:598-616; planner.md:400-405) [V]. So "a lesson from a failed issue" (rule 18) can only be saved by a round with a new prompt.
- The planner sees a Domain's name and description only (problem_workspace.go:479-482, 527-530), not its text, though the plan says it "may write Concepts from it".

## 5. Review
- Context isn't gated: no person approves it, whatever the autopilot; needsYou kinds have no Context (problem_types.go needsYou Enum: Issue;Task;Crew;Unit;Request;Preference;Reshape;Problem). Contrast preferences and reshapes, which wait for a yes.
- It is visible after the fact: Git history of problem-<name>, and the status graph (form, no text).

## 6. Who doesn't get it
- Hand-written Problems (no idea): no repo, no planner, no context (problem_controller.go:207-226, problem_types.go:36-39). The reference webshop (config/samples/webshop/story.yaml) is one, so it has Domain + uses only.
- External Agents (played outside the cluster): their work order holds the issue, feedback, guide pointer, lease, and no slice (internal/method/method.go:98-130; model.WorkOrder run_markers.go:63-84). job.go:137-140's "every role's prompt" is true of sandbox runs only.
- Cross-Problem sharing: links and units resolve only inside one Problem (pc.go:192-218). Nothing merges context across Problems; Domains are the only shared layer.

## 7. hack/check-c4-names.sh
A vocabulary ratchet for thopus's OWN repo: fails on any C4 kind name (SoftwareSystem, DataStore, Relationship, Brief, containerRef, kind: Container|Person, C4 model...) outside allow-listed history paths, and on an allow-list line that no longer matches, so the list only shrinks (script :2-22, 65-88; list: docs/plans/done/, design-history, results, screenshots, release-note fixtures). `make names` (Makefile:205-208), a default step of `make check` (hack/check.sh:89). Tested by check-c4-names_test.sh. Passes at HEAD [V, rc=0]. It checks nothing about a user's ontology: the project enforces its own vocabulary mechanically and offers users no equivalent.

## 8. Tests
- internal/model/opencontext_test.go: parse, dir, CheckContext, over main, merge, slices one step, status limits
- internal/controller/problem_context_test.go: envtest, unknown kind `Flibbertigibbet` reaches main, slice, status, sandbox env; dangling refused then fixed
- internal/controller/workkinds_unit_test.go:28-120: static call-graph guard, no work-kind reconciler reads a Problem or context
- agentrunner_test.go:2350-2390, lean_context_test.go:69: slice in prompts, clip per role
- planner_guide_test.go:327: guide's example parses and passes
- not tested: orphan files, typo keys, inbound links, whether agents follow context (searched; none found)
- Ran: `go test ./internal/model ./internal/agentrunner -run Context|Slice|Reshape|Preference|Planner|PromptsPerRole` ok; `./internal/controller -run TestWorkKinds` ok. Not run: the envtest specs, make check.

## 9. Judgement (each with the attempt to disprove it)
GOOD
1. Fixed typed core + open rest: new kinds need no API change, tested with an unknown kind.
2. Referential integrity of links/units over the whole merged graph, twice, with actionable refusals.
3. Per-Unit slices delivered into the prompt, versioned in Git, atomic with the plan, before the first Task.
4. Work kinds decoupled from the ontology, held by a call-graph test.
5. Domains: rich, and wired as blocking review rules.
6. Learned preferences: evidence + person's yes. The best governed learning loop here.
NOT SO GOOD
1. Silent orphans/typos. Disproof tried: a warning or status field? None; the UI graph would show an unlinked node (up to 100 files), so a person could spot it, not the planner.
2. No deletion: design.md:1850 states it on purpose; workaround is rewriting to `units: []` (then it still sits on main and is read by the planner). It was promised for the reshape step (open-context.md choice 2) and left out (reshape.md:107-110).
3. Slice misses inbound links and Unit links; alphabetical clip. Mitigation: prompt gives the file path for the rest.
4. Domain edits never reach built Units; at least reported in DomainsApplied (names only, not content).
5. No provenance: a Task doesn't record the context commit. Reconstructable from Git times [I].
BAD
1. Nothing asks for or checks agreement between the context and the software. Disproof tried: reviewer/verifier/scorer prompts, role guides, Go: none names the context. The planner can put the rule in an issue's criteria, which IS checked, so it's a gap in the ontology, not in all enforcement.
2. The learning loop is nearly open: single writer that can't see code, builders can't propose, tending rounds barred. Disproof tried: reviewer followUps become suggestions (issues) the planner reads by title, so signals exist, but none becomes context by itself.
3. A person can't directly author, correct or approve the context; only prompt an LLM. Disproof tried: spec fields, needsYou kinds, branch rule: none. idea/prompts/preferences/description are direct inputs, but not to the graph.
4. External Agents get no slice.

## Addendum: `uses` on hand-written Units
A PLAN's `uses` must name another Unit of the plan (problem.go:870-888). On a hand-written Unit the field comment says "same namespace and Problem" (unit_types.go:270-275), but the only readers of `Spec.Uses` in internal/ are modelfacts/story.go:135, task_context.go:35, crew_bump.go:90 and indexes.go:90; none sets a condition for a missing Unit, a self-use or another Problem's Unit. A missing one is told to the agent by name only ("the context informs, it doesn't gate", task_context.go:30-44). So a dangling or cross-Problem `uses` is accepted silently when written by hand.
