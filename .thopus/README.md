# godot-standard (Standard)

How a Godot game in a thopus Unit is written, checked and reviewed: Godot itself,
pinned and fetched, a check that needs no screen, the agent guide and role guides,
offline style digests, issue and pull request templates, and the `make check`
contract CI runs.

- **Supports:** `static-site`; Frameworks: `godot-web`
- **Writes:** `Makefile`, `tools/`, `.editorconfig`, `AGENTS.md`, `docs/style/`,
  `docs/agents/`, `.claude/agents/`, and the CI system's check workflow and issue and
  pull request templates.
- **Check contract:** `make check` = `make load` (every script, scene and resource
  loads), `make test` (each `test_*` function of `tests/*.gd`) and `make
  build-check` (the web export). Any error Godot prints fails it, also when Godot
  exits 0. `make load` is there because importing and exporting both pass a script
  that doesn't compile when no scene names it.
- **Godot:** `tools/godot.sh` holds the version, 4.7.2, the one of the `env-godot`
  test environment (`TestGodotIsTheTestEnvironments815` in thopus holds the two
  together). It uses `$GODOT` or `godot` on PATH when that is the same version, as in
  `env-godot`; else it fetches the engine from Godot's releases on GitHub.
  `GODOT_MIRROR` names another place, `GODOT_CACHE` another folder than `.tools/`.
- **Export files:** Godot offers them as one pack of 1.3 GB for every platform. The
  web build needs one file of it, so `tools/godot.sh` asks for those 10 MB alone, with
  an HTTP Range request, and checks them against a SHA-256 taken from a whole pack
  that matched Godot's own `SHA512-SUMS.txt`. A server that ignores the range sends
  the whole pack, which fails the sum.
- **CI** runs on a runner labelled `base`, or in the `base` toolchain image, which
  has all it needs: `make`, `curl`, `gzip`. Each run fetches 88 MB into the checkout.
- **Checks before a release:** not supported; `make check` runs on every change.
- **Releases:** `make dist VERSION=v1.2.3` packs the site as
  `dist/<unit>-1.2.3.tar.gz`, which gitea-release attaches. k8s-manifests builds an
  image instead.
- **Framework contract:** `project.godot` at the root, an export preset named `Web`
  without threads, tests in `tests/`, and `.tools/`, `build/` and `dist/` ignored by
  Git.
- **Protect:** list `AGENTS.md`, `Makefile`, `tools/godot.sh`, `tools/load_all.gd`,
  `tools/run_tests.gd`, `.editorconfig`, `docs/style/`, `docs/agents/`,
  `.claude/agents/`, `.claude/`, `CLAUDE.md` and `.mcp.json` in the catalog entry's
  `protectedPaths`; the CI system's folder is always protected.

## CI systems

`.thopus/ci/` keeps the files of each CI system, and a Unit gets its own host's:
`giteaActions/` writes `.gitea/`, `githubActions/` writes `.github/` and `gitlabCI/`
writes `.gitlab/`. The job is named `check`, which main requires. On GitHub and GitLab
it runs in the image `THOPUS_CI_IMAGE_BASE` names, else the factory release's own.

## How a template works

Everything in this repository is copied into the new Unit repository at the
same path, except `.thopus/`, which is input for the factory. Files ending in
`.tmpl` are rendered with Go `text/template` (missing keys are errors) and lose the
suffix. Other files are copied byte for byte.
