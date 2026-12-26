# A template agent: check what a plan needs, and draft what is missing

GitHub issue #814, part of #799. Started 2026-12-25.

**Status (2026-12-26): done.** All three steps are built, and tests play the
whole flow with stand-ins. It has not run on a real model or a real
node (#361), and the yes is still a command and no button: see *What is left*.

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
   operator tags it and adds the catalog entry; the round goes on.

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
([output](../../screenshots/814-prove-and-parts.txt)) says more, for #815:

- in the toolchain image CI uses, its check can't pass: Godot misses
  `libfontconfig`;
- with that library it passes, but a misspelled call in `src/main.gd` passes
  too. The check loads only the scripts that others name, not one that only
  the scene uses, though its `AGENTS.md` says it loads every script.

## Step 3: how it is built

The rules are in [design.md](../../design.md), "A template that agents drafted".

| Where | What |
| --- | --- |
| `internal/model/template_need.go` | `plan/needs-template.yaml`, its check, and which step comes next |
| `internal/model/drafter.md` | what the drafting agent is told |
| `internal/agentrunner/draft.go` | both runs: `draftTemplate` starts the agent, `proveDraft` starts none |
| `internal/prover` | the commands of a proof, for `hack/prove` and `thopus-agent` alike |
| `internal/scaffold/proof_record.go` | what the operator works out of a draft and its record |
| `internal/controller/problem_draft.go` | the steps, the ask, the yes, the tag and the entries |

Decisions, and why:

9. **A drafting is Plan Tasks of the round,** as the passes are (#809): the branch, the
   budget, the restarts and the costs were all there. Each has one try, as
   the Problem counts the tries across drafts and proofs.
10. **The planner doesn't start it, the operator does.** The planner only names what it
    lacks. The operator compares that with the catalog, so a round can't have a template drafted
    while one that fits is installed and unmentioned.
11. **The proof is a pod of its own.** In the drafter's pod, the agent's processes could wait and
    write the record. It costs one more sandbox start and no model call.
12. **A person always says yes.** The design let the autopilot take a draft without
    guides. None is: each brings a Standard.
13. **Yes is a field, `spec.templateAnswer`, and no prompt.** A planner reads prompts, so the
    yes to text for agents would go through an agent. A field can name the digest,
    and an admission policy can tell a person from a machine.
14. **The entries' `ref` is the commit, and the tag names it for people.** A tag can be moved.
15. **On by default.** Off would leave the round where it stopped before, and the
    cost is bounded by three tries and the daily budget.

The whole flow, with the runs played, is in
[814-template-draft.txt](../../screenshots/814-template-draft.txt).

## What is left

- A button for the yes in the UI. *Decisions* shows the template, and the command
  in Advanced; a page can write the field only as the signed-in person.
- A run of the whole on a real model and a real node (#361).

## Done when

- Steps 1 and 2: the tests of `internal/scaffold`, `internal/model`,
  `hack/prove` and `hack/parts` pass, and the draft Godot template of the
  research has a proof, kept in `docs/screenshots/`.
- Step 3: a plan for a kind of app the catalog lacks ends in a tagged template
  after a person's yes, and one whose draft can't be proven stops and says why.
