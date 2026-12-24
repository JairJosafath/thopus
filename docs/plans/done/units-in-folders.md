# Units in folders pass their own check (#659)

**Goal.** With the default layout, a Unit on any seeded Standard passes
`make check` from its scaffold on and releases its own files, as it does at a
repository's root. At v0.33.2 only a Go Unit did: the Standard rendered once
at the shared root, and the tools of the others look for their files, and the
packages those import, where they run.

## Decisions

- **The Standard's tool files render in each Unit's folder, for that Unit.**
  Patching each Standard to run from the root (a config flag per tool) can't
  help a CDK app, whose `infra/stacks.ts` imports the Standard's
  `./standard`, nor two Frameworks in one repository, whose Makefiles differ.
  A folder that holds what a root holds is one case to test, not two.
- **CI's files and the agents' guides stay at the root** (`AGENTS.md`,
  `docs/agents/`, `docs/style/`, `.claude/`): CI and harnesses look there,
  and no fence rule about them changes. They were still the first Unit's;
  #660 moved the guides into each Unit's folder
  ([guides-per-unit.md](guides-per-unit.md)).
- **Each Unit's own Standard updates keep its folder's files;** the root's
  stay with the Unit that keeps the root. When CI runs the full check is the
  root's, so another Unit's update never changes it.
- **Repositories scaffolded before are left as they are.** A Unit there runs
  the root's Makefile (`ownStandard` is absent from the root's
  `.thopus.yaml`), and one that joins later gets its own. Moving an old
  Unit's files would take one pull request across all of a repository's
  Units; a Unit that fails its check for this has merged nothing yet, so
  planning it again costs less.

## Steps

1. `scaffold.BuildInFolder` places the Standard's files, the `GNUmakefile`
   runs each Unit's Makefile, and Standard updates and the branch rule follow.
2. gitea-release v1.16.0 runs `make dist` with the folder's Makefile.
3. `hack/render -path` renders into a folder, and `make test-templates` runs
   seeded combinations in folders of one repository, each Standard but the
   operator's, with a second Framework where the Standard's files differ by it.

## Done when

`make test-templates` passes with its shared rows, which fail on v0.33.2's
layout, and `make check` passes.
