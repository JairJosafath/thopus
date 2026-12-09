# Reshape: split, merge and move through issues

Step 5 of [ontology.md](ontology.md) (#503, epic #498). Built on step 2
(Units share a repository, #512) and step 3 (the open context, #511).

**Status: done (2026-12-07).** Built in PR #528, and #503 is closed. The
plan moved to `docs/plans/done/` on 2026-12-09; *Left for later*, at the
end, is what it does not do yet.

## Goal

A round may reshape what its Problem has: split a Unit, merge two, or move
one to another place. Each is planned by the planner, gated by the
Problem's autopilot and carried out by agents through issues; the operator
changes only Unit objects, scaffolds a new place as it scaffolds any Unit,
and deletes a merged Unit once its issues are closed. It never writes code.

Done when: split, merge and move are planned, gated by the autopilot and
carried out by issues and adoption; a test splits a one-unit webshop into
two units without the operator writing code.

## Steps

1. **API.** `Unit.spec.reshape` (`round`, `kind` Split/Merge/Move, `from`:
   the Unit, repository, path and web address the code comes from);
   `Unit.status.scaffoldedPlace`; CEL lets `spec.place` change only together
   with a `spec.reshape` of kind Move naming a new round, and
   `reshape.round` never goes back. `Problem.status.reshapes` (kind, unit,
   into, to, why, round, phase Waiting/Carrying/Done, the plan's issue
   numbers, since); Needs you takes the kind `Reshape`.
2. **Rules** (`internal/model/reshape.go`): `plan/reshape.yaml` parsed
   strictly; `ReshapeGate` decides Go, Wait or Refuse; the plan check holds a
   going reshape to its Units and issues and a waiting one to leaving them
   alone; `NextReshapes` keeps the Problem's record; `ReshapeTargets` says
   which Unit gets which `spec.reshape`.
3. **Problem controller** (`problem_reshape.go`): records the round's
   reshapes before it changes a Unit, sets `spec.reshape` (and a move's
   place), waits for a moving Unit's new place before filing there, lists
   waiting reshapes under Needs you, and finishes a reshape once its issues
   are closed.
4. **Unit controller**: a Ready Unit whose place moved goes back to
   Scaffolding (`Moving`) and scaffolds the new place, with the first-commit
   or pull-request path step 2 built.
5. **Task and runner**: the Unit's own `spec.reshape` grants read access to
   the source repository, clones it beside the Unit's when it is another
   one, names it in the agents' context, and lets a Unit moving between
   folders of one repository change its old folder
   (`THOPUS_MOVED_FROM`).
6. **Planner**: rule 20 and the format of `plan/reshape.yaml` in
   `PLANNER.md`, `model/reshapes.yaml` in the workspace, the autopilot's
   gate in `problem.md`.

## Decisions (mine; the ontology plan leaves the reshape file's form and these to the builder)

1. **`plan/reshape.yaml` is a list of entries naming one of `split`, `merge`
   and `move`,** with `into` (a split's new Unit, a merge's kept one) or `to`
   (a move's place) and a required `why`, the sentence the person reads
   under Needs you. At most three a round; a Unit takes part in one reshape
   at a time.
2. **The gate.** `On` carries a reshape out in the round that proposes it.
   `Ask` (the default) records it `Waiting` and lists it under Needs you
   with the planner's reason; it goes ahead in a later round that takes a
   new prompt (the person's answer) and proposes it again. A round with a
   new prompt that doesn't propose it again drops it: the person said no or
   nothing. `Off` carries it out only in a round that takes a new prompt and
   refuses it in any other. The planner can't prove a prompt asked, so a new
   prompt is the person's say, as it is for suggestions and parallel.
3. **A waiting reshape changes nothing.** Its plan keeps the Units as they
   are (no new Unit, no dropped Unit, no new place); the check refuses a
   plan that carries out a reshape that waits.
4. **Code moves through two issues the planner writes, not the operator.**
   A split or a merge needs an issue on the Unit that takes the code in and
   one on the Unit it comes from, `after:` it, that takes the code out; a
   move needs one issue on the moved Unit. The existing `after:` ordering
   files them as host dependencies. No agent writes outside its Unit's
   folder: the receiving agent reads the source and writes its own folder,
   the giving one empties its own. The one exception is a move between two
   folders of one repository, whose agents may also change the old folder.
5. **Which moves are allowed.** A root Unit has its repository to itself,
   so a move between a root and a folder of the same repository is refused.
   A Unit that shares its repository with another may move only to another
   folder of it: an agent's pull request reaches one repository, so nothing
   could take its old folder out of the shared one. The planner splits it
   out into a new Unit there and merges the old one away instead, which
   ends the same way with a new name. A Unit alone in its repository moves
   anywhere; its old repository is kept, as a deleted Unit's is.
6. **A split's new Unit is scaffolded into its place at creation**, as any
   Unit (by pull request in a shared repository), and adopts its part
   through its first issue: the plan's "adoption" is the code's, not the
   Container's `spec.adopt`, which takes over a whole repository and has no
   folder form. Rendering the Framework's skeleton first and letting the
   agent replace it keeps "the operator writes only at creation" true.
7. **A move scaffolds its new place once** (`status.scaffoldedPlace`), as a
   new Unit's: a repository of its own gets its first commit, a folder its
   pull request. The ontology plan's `status.place` ("follows once both have
   merged") is not added: every work kind reads a Unit's repository from
   `spec.place`, so the new place is where its agents work from the moment
   of the move, and the reshape's progress is on the Problem
   (`status.reshapes`). The tag prefix follows the new path; the version
   line goes on.
8. **Done is every issue of the round on the reshape's Units closed.** The
   Problem reads them on the Git host at each reconcile once the round is
   applied, then deletes a merge's Unit, clears `spec.reshape` (which ends a
   moving Unit's allowance on its old folder) and records `Done`. An issue
   handed back stays open, so the reshape waits on the person, as the issue
   does.
9. **The context may still name a merged Unit**: its code lives on in the
   Unit it went into, and step 3 left context removal out. The planner
   rewrites the files that name it (rule 20).
10. **No cluster.** Dropped on 2026-12-08 with the no-cluster mode (#545):
    there is no `thopus plan` any more, and a reshape is the operator's.

## How we know it's done

- `internal/model/reshape_test.go`: parsing, the gate for each mode, the
  checks of a split, a merge and a move (each refusal named), the record
  from proposal to yes, and `TestCheckPlanSplitsAOneUnitWebshop503`.
- `internal/controller/problem_reshape_test.go` (envtest): *splits a
  one-unit webshop into two units through issues, the operator writing no
  code (#503)*, under Ask: round 2 proposes and waits under Needs you, round
  3's yes makes `payments` in folder `payments/` of `webshop` and files the
  two issues, the take-out blocked by the bring-in, main's `shop/` files
  byte for byte as they were, and the split `Done` once the issues close.
  A merge under On deletes the merged Unit once its issues close; a move
  scaffolds the new repository; CEL refuses a place changed without a move.
- `internal/agentrunner`: `TestRunImplementMayEmptyTheMovedFromFolder503`;
  `internal/controller`: `TestMovedFrom503`, `TestUnitContextNamesTheReshape503`;
  `internal/model`: `TestPlannerGuideShowsReshape503`.

## Left for later

- The stand-in planner doesn't propose reshapes; the envtest plays the
  planner, as the other round specs do.
- The UI shows no reshape yet (step 7's Problem page).
- A move out of a shared repository, and Units in folders of a repository
  whose root a Unit owns, wait for a need.
