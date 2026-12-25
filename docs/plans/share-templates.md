# Share templates: a list, trusted by tests

GitHub issue #816, part of #799. Started 2026-12-25. Follows
[template-agent.md](template-agent.md).

## Goal

Somebody takes a stranger's template knowing that its tests ran, which commit
they ran on and what it tells agents; and hears when it is withdrawn.

## Steps

1. The format, its rules and the reading side: `internal/templatelist`.
2. The proof of an entry: `go run ./shared-templates`, on top of `hack/prove`.
3. `thopus templates`, `add` and `used`.
4. The operator holds an entry to the yes it has: `GuidesNotAccepted`.
5. The proof in CI: the owner's, see "Left for the owner".
6. The template agent looks here first and offers a proven draft back: waits
   for step 3 of #814.

## Decisions, and why

1. **The list is one file in this repository,**
   `shared-templates/list.yaml`, changed by pull request. A pull request has
   the review, the history and the CI a list needs. A registry or a second
   repository would need an account, a name and a second set of rules, and
   gives nothing more until the list is long.
2. **Which list a project reads is an annotation on its Project,**
   `factory.thopus.io/template-list`: an address, a file or `none`. Only the
   `thopus` command reads it, never the operator, so a spec field would
   promise more than there is. A field would also change the chart's copy of
   the CRD, which is the owner's.
3. **An install takes the commit that was proven, not the tag.** A tag can
   move. A moved one also fails the next proof, which compares the commit.
4. **The author writes the result, and the run checks it.** `go run
   ./shared-templates` prints the `proof` block to paste and fails when the
   list says something else. So the CI job needs no right to write, and a
   result that somebody made up doesn't pass it.
5. **A failed proof may be listed; it can't be installed.** The list then says
   `FAILED` and at which step, instead of nothing.
6. **A version is marked, never removed.** `used` can say why only while the
   entry is there. One that is gone from the list is reported too.
7. **The template says what it brings, in `catalog.yaml`.** Only catalog kinds,
   and only folders that the proof rendered: otherwise an entry could bring a
   layer that nothing proved.
8. **The yes is a digest on the entry, and the operator checks it.**
   `add` shows the guides and takes the template's name, typed at a terminal;
   no flag skips it and `thopus mcp` has no tool for it. It writes
   `factory.thopus.io/guides-accepted`. Before the operator scaffolds from
   such an entry, or updates a Standard, it computes the digest of what it
   fetched and stops when it differs. So a `ref` changed by hand can't bring
   instructions that nobody read. The catalog's own texts, which the planner
   reads, and a Standard's schedules are shown and asked for as well.
9. **What the yes is worth.** As much as the right to write the catalog. No
   agent of the factory has that right. An agent that drives a person's own
   terminal with that person's kubeconfig acts as that person, and nothing
   here can tell them apart. The user page says so.
10. **Entries without these annotations are the project's own** and work as
    before: nobody has to accept the templates that thopus ships.
11. **What a template prints is quoted.** Control characters are escaped and
    each line gets a prefix, so it can neither hide text in a terminal nor
    give CI a command.

## Left for the owner

The proof in CI needs a workflow, a line in `.github/required-checks` and an
exception in `hack/check-workflows.sh`, all three on paths reserved to the
owner. They are ready as a patch, with their tests:

```sh
git apply docs/plans/share-templates/ci.patch
hack/check-workflows.sh && hack/check-workflows_test.sh
git rm docs/plans/share-templates/ci.patch
```

What the job does: it runs on pull requests, on main and each week, always on
GitHub's own runner, with `contents: read`, no secret, no token left in the
clone and no cache. No `pull_request_target`. If a ruleset on main requires
checks by name, add *Shared templates* to it.

Until it is in, whoever reviews a new entry runs `go run ./shared-templates`.

## What waits

- For #814's agent: looking here before it drafts, and offering a proven draft
  back. `templatelist.Parse`, `Pick` and `Entries` are what it needs to look.
- The list starts empty. The Godot template (#815) can be the first entry
  once it is on main, with a `proof.yaml` and a `catalog.yaml`.

## Done when

- The tests of `internal/templatelist`, `shared-templates`, `cmd/thopus`,
  `internal/modelfacts` and `internal/controller` pass, an entry whose proof
  fails says so, and a whole run is kept in
  [docs/screenshots](../screenshots/816-shared-templates.txt).
- The owner's patch is applied and an entry's proof ran in CI.
- The agent of #814 looks at the list.
