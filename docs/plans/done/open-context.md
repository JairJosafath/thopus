# The open context and each unit's slice

Step 3 of the ontology plan (`docs/plans/done/ontology.md`, from #497), issue #501 (epic #498). It builds
on step 1 (#499, PR #508): Problems own Units, work kinds name `unitRef`,
and `unitContext` already reads nothing of a Problem.

**Status: done (2026-12-06).** Built in PR #511, and #501 is closed. The
plan moved to `docs/plans/done/` on 2026-12-09.

## Goal

The planner writes context of any kind; the operator checks its form only
and applies it; each Unit's agents get the context that names their Unit.
A work kind's controller never reads a Problem or a context file.

## Steps

1. **Model** (`internal/model/opencontext.go`): a context file's front
   matter (`kind`, `name`, `links`, `units`) and body; the form check; the
   merge of a round's files over main's; a unit's slice.
2. **Plan**: `ParsePlan` reads `plan/context/*.md`; `CheckPlan` checks the
   merged context against `CurrentModel.Context` (main's `context/`) and the
   plan's Units.
3. **API**: `Unit.status.context: {repository, path}`.
4. **Problem controller**: reads main's `context/` for the check; when it
   merges a round's plan, the same commit writes the round's files to
   `context/` and every slice to `slices/<unit>.md`, removes stale slices,
   then records `status.context` on each of its Units (cleared for a Unit
   no context names).
5. **Task controller**: reads only its Unit's `status.context`; the read
   credential covers that repository; the sandbox gets
   `THOPUS_CONTEXT_REPOSITORY` and `THOPUS_CONTEXT_PATH`.
6. **Agent runner**: clones that repository like a related one and puts
   the slice in every role's prompt.
7. **Planner guide and docs**: `PLANNER.md`, design.md, architecture.md.

## Choices (mine, as the plan leaves them to the builder)

1. **A file's name is its file name.** `context/<name>.md` holds `name:
   <name>`, a DNS label, so names are unique by construction and a round
   rewrites a file by writing the same name. A context name may not be a
   Unit's name, so a link names one or the other, never both.
2. **A round adds or rewrites, never removes.** `plan/context/` holds only
   what the round changes; main's `context/` keeps the rest. Removal comes
   with reshape (step 5), which needs it; until then a planner rewrites a
   file that no longer holds.
3. **`kind` is any word** matching `^[A-Za-z][A-Za-z0-9-]*$`, so it stays
   one word in the graph and the UI. Nothing else about it is checked.
4. **The slice** is the files whose `units` name the Unit, then the files
   they link to one step away, each verbatim (front matter included, so a
   kind thopus never saw reaches the agent as written), sorted by name.
   A Unit no file names has no slice and no `status.context`.
5. **The slice is in the prompt,** clipped at 16 KiB with the file's path
   for the rest, besides the clone: every role reads it with no extra step.
6. **The guard test** (`workkinds_unit_test.go`) type-checks
   `internal/controller` and walks the calls from the Task, Crew, Session
   and Benchmark reconcilers (Agent has none): no function they reach may
   use the model's context API, and only the named functions of the Plan
   Task (the Problem's own planner run) and of a Problem's pause may use
   the Problem type.
7. **No-cluster**: dropped with the no-cluster mode on 2026-12-08 (#545):
   there is no `thopus plan` any more.

## Done when

- `make check` passes but for the two checks the owner holds red.
- An envtest round with a context kind thopus never saw ends with the slice
  on the Problem repository's main, `status.context` on the Unit and the
  implementer's sandbox pointed at it; the runner test shows that kind in
  the agent's prompt.
- The guard test fails when a work kind's controller reads a Problem or a
  context file.
