# Each Unit's agents read its own guides (#660)

**Goal.** An agent working on a Unit reads the guidance for that Unit's
Framework, and none written for another's. With the default layout every
Unit's agents read the guides at the shared root, which the Standard rendered
once, for the first Unit: a Node CLI's implementer was told to write React
components and its verifier to run `vite preview`.

## Decisions

- **`AGENTS.md`, `docs/agents/`, `docs/style/` and the Domains render in each
  Unit's folder,** as its Makefile does since #659. The guides differ by
  Framework, so one copy can't serve two, and a folder then holds what a
  root of its own would.
- **The root's `AGENTS.md` is the operator's and names no Unit.** Some
  harnesses load it by themselves and people open it first; it sends them to
  the Unit's folder.
- **`.claude/`, `CLAUDE.md` and `.mcp.json` stay at the root:** a harness reads
  them only there, and no seeded Standard's differ by Framework.
- **The operator says where the guides are** (`THOPUS_GUIDES_PATH`, from
  `status.standardInFolder`). The runner never looks for them by itself: in a
  Unit scaffolded before, a guide in the folder would be an agent's own file.
- **The guides in a folder are as protected as the root's,** in the branch
  rule, the runner and the operator's gated merge, whatever the Standard's
  `protectedPaths` name, and no Standard change may be allowed one.
- **Not chosen:** a repository per Framework (Units of one stack share a
  repository, and the webshop's Python Units are two Frameworks), and root
  guides that cover every Framework of a Standard (an agent would still read
  the others' rules, and a Framework added later would change them all).
- **Repositories scaffolded before are left as they are,** as in
  [units-in-folders.md](units-in-folders.md): a Unit there reads the root's
  guides, no Standard update moves them, and one that joins later gets its own.

## Steps

1. `scaffold.BuildInFolder` places the guides and Domains and writes the
   root's `AGENTS.md`.
2. `model`'s fence and `modelfacts.SharedStandardPaths` cover the folders.
3. The operator passes the folder, and the runner reads and names the guides
   there in every role's prompt.
4. `make test-templates` checks the guides of its shared rows.

## Done when

- For each seeded Standard with more than one Framework, a test finds each
  Unit's guides in a shared repository equal to those it has in its own.
- A test runs each role on a Unit in a folder and finds no word of the other
  Framework's guides in the prompt.
