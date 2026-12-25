# 8. thopus today and the split
Read directly from the repository, 2026-12-25. Nothing was changed. [read] = seen in code or design doc; [inference] = my conclusion.

## Today
- The Problem's `context/` in Git holds one Markdown file per thing: `kind` (any word), `name`, `links {to, as}`, `units` [read, docs/design.md 1828; internal/model/opencontext.go].
- The operator "checks its form only". A round adds or rewrites context and **removes none** [read, design.md].
- Each Unit gets the files naming it plus one link step, verbatim, as `slices/<unit>.md`; `status.context` points there. "A work kind never reads a Problem or a context file"; a test walks the reconcilers' calls [read].
- `status.context` on the Problem carries the graph's form (max 100 files) for the UI [read].
- The code is small and in few places: `opencontext.go` 329 lines, `problem_context.go` 132, UI `contextGraph.ts` 216 and `ContextGraph.tsx` 315. The operator calls `UnitSlices` and `ContextGraph` once each outside tests [read]. So the seam already exists. [inference]
- `internal/engine` is taken (Crews and Tasks). `internal/` can't be imported by another project. The module already carries cel-go indirectly and go.yaml.in/yaml/v3 directly [read, go.mod].

## What already fits
- Definitions in Git, what the factory acts on in CRDs. The engine keeps that, so "the CRDs are the truth" stands: no Unit, Crew or Task is decided by the ontology alone. [inference]
- Slices are a read API in disguise; plan rounds are a write API in disguise. [inference]

## What must change (needs a design.md change)
1. "Checks form only" becomes "checks form and meaning".
2. Rounds must be able to remove and rename.
3. Slices: from "files naming me, one step" to a budgeted slice that says what it left out.
4. The UI gets a write path for change files; today its writes go to the API server only.

## The split
| Piece | Job | Knows thopus? |
|---|---|---|
| Engine (Go library, same repo, importable path, own module later) | types, checks, trace, slice, diff, plan, apply | no |
| Command line and WebAssembly build of it | the same calls for agents and the UI | no |
| Adapter in the Problem controller | stores in Git, is the only one that applies, writes slices | yes |
| Adapter from Tasks, CI, releases | turns results into "seen" facts on links | yes |
| Explorer in the UI | reads; proposes changes | no |

## Anti-goals that bind us [read, docs/plans/done/ontology.md]
- "the simple case got harder": a one-line idea may not need more objects, files or prompts than today. Our samples have 27 to 31 boxes. A first-app idea must work with about five.
- A work kind's controller may not read a Problem or context file.
- The operator may not rewrite a repository outside a reviewed pull request.
