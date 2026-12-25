# A template agent: check what a plan needs, and draft what is missing

GitHub issue #814, part of #799. Started 2026-12-25.

## Goal

A plan that needs something the catalog lacks ends in a proven draft that a
person says yes to, instead of in `plan/needs-input.md`. Where no draft can
be proven it still stops there, and says why.

## Steps

Each is a change worth having alone.

1. **The proof.** `go run ./hack/prove DRAFT` renders a draft template, builds
   it, runs its check, plants its mistakes and shows that the check fails for
   each. It starts from nothing, keeps its output in `DRAFT/proof/`, and lists
   for a person what it can't show. It takes no credential. #816 runs the
   same command for shared templates.
2. **The check.** `go run ./hack/parts WORKSPACE` says for each part of a plan,
   over the rows of the issue's table, what exists, what is missing and what
   would have to be made.
3. **The agent.** A round that lacks a Framework starts a run that researches,
   drafts and proves one; a person accepts it, agent guides included; the
   operator tags it and adds the catalog entry; the round goes on. Not
   started: see "What is left".

## Decisions, and why

1. **A draft says what its proof does, in `proof.yaml`.** The layers to render,
   the command that builds, the files that leaves, the mistakes and what a
   person has to look at. The author of a draft knows where its rules are; the
   proof only has to make sure the answers mean something, so it refuses:
   - fewer than two mistakes, or the same one twice;
   - a mistake in a file of the Standard: a broken check always fails, which
     says nothing about what it catches;
   - a mistake without the words its failure prints (`expect`), or whose words
     the passing check prints too. A check that fails because a download
     failed would count otherwise;
   - a build whose files the render already brought.
2. **The draft runs in a container,** by default the toolchain image CI and the
   agents use. A draft is code from an agent. The container gets two folders,
   the rendered repository and an empty home, and no variable of the caller's.
   Clearing the environment alone would not do: a program of the same user
   reads `~/.ssh` and its parent's environment. `-on-host` exists for a
   machine that holds nothing, and the record says it was used.
   `-pass-env` passes a named variable, such as a proxy's address; one that
   looks like a credential is refused.
3. **From nothing, each time.** Every step gets a fresh copy of the repository
   and of the home that `prepare` left, so no step passes on what another one
   left behind. `prepare` is an optional script that installs what the image
   lacks. What it installs, CI and the agents lack too, so the proof lists it
   for a person.
4. **Both places a Unit can live.** The check also runs with the Unit in a
   folder of a shared repository, the default layout.
5. **The record names what it proved.** `proof.json` holds a digest of each
   layer and of `proof.yaml`, so a later step can refuse to tag a draft that
   changed after its proof.
6. **The rules are pure, the commands do the I/O.** `internal/scaffold/proof.go`
   reads the spec, plants and judges; `internal/model/parts.go` compares a plan
   with a catalog. The commands sit in `hack/` beside `hack/render`, since a
   template's author already has that checkout.
7. **The check takes parts, not a plan.** `model.Part` is the one input type.
   Today it is filled from the files the operator writes for the planner
   (`plan/model.yaml`, `model/catalog.yaml`, `model/test-environments.yaml`);
   #812 can fill it with its own choices, or as a YAML file (`-parts`).
8. **It says "unknown" where the catalog doesn't tell.** No catalog entry names
   the tools its template needs, so that row is known only when the part names
   them. A guess would read as a fact.

## What the first proof found

The research's Godot draft (`docs/ontology-research/godot-template` at
69493c1) was tried by hand and called working. Its proof
([output](../screenshots/814-prove-and-parts.txt)) says more, for #815:

- in the toolchain image CI uses, its check can't pass: Godot misses
  `libfontconfig`;
- with that library it passes, but a misspelled call in `src/main.gd` passes
  too. The check loads only the scripts that others name, not one that only
  the scene uses, though its `AGENTS.md` says it loads every script.

## What is left (step 3)

- What decides that a round drafts depends on how parts are chosen: #812.
- A run that writes a draft needs a role, a place for the draft and a fence
  that runs the proof inside the sandbox, where no container starts:
  `-on-host` there, with the sandbox as the machine that holds nothing.
- The rules are settled in [design.md](../design.md), "A template that agents
  drafted": the operator adds the catalog entry, and a draft with agent
  guides waits for a person's yes. The proof's record already lists those
  (`agentGuides`) and what it proved (`layers`, a digest each).
  A Standard's `schedules` are guides too, but a field of the entry and no
  file: the step that writes the entry has to show them.
- That needs the operator's `create` on the catalog kinds, in its role and the
  chart's copy, and no agent gets any of it.

Until then a round without a Framework ends in `needs-input.md`, as before.

## Done when

- Steps 1 and 2: the tests of `internal/scaffold`, `internal/model`,
  `hack/prove` and `hack/parts` pass, and the draft Godot template of the
  research has a proof, kept in `docs/screenshots/`.
- Step 3: a plan for a kind of app the catalog lacks ends in a tagged template
  after a person's yes, and one whose draft can't be proven stops and says why.
