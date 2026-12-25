# godot-web (Framework)

A game in Godot 4.7 for the browser: a small playable one, its rules in a script
that needs no scene, so tests can play it, and a static site as its build.

- **Supports:** `static-site`. A browser game ships and runs as any static site
  does, so it has no type of its own (#815).
- **Layout:** `src/game.gd` holds the rules, `src/main.gd` and `src/main.tscn`
  draw them and read the keys, `tests/test_*.gd` play them.
- **Writes:** `project.godot`, `export_presets.cfg`, `src/`, `tests/`,
  `README.md`, `.gitignore`, and with k8s-manifests `Dockerfile`, `.dockerignore`
  and `deploy/nginx.conf`. The `.uid` files are Godot's own names for the
  scripts, which belong in Git: without them each checkout would make others.
- **The app's name** is `config/name` in `project.godot` (the display name,
  quoted), which Godot puts in the page's title.
- **Build:** the export preset `Web`, without threads, so the site needs no
  cross-origin isolation headers. Tests, tools and build output stay out of it.
- **Strict:** `project.godot` makes errors of a declaration without a type, an
  unused variable and (since v1.1.0) a method or property its type doesn't have:
  before, a misspelled `game.step()` passed the check and failed in play.
- **Standard:** godot-standard, which brings `make`, Godot itself and the
  runner of the tests.
- **On Kubernetes:** k8s-manifests writes no Dockerfile for this Framework and
  asks one that listens on port 8000 and answers `GET /healthz`. This one builds the
  site with `tools/godot.sh`, once, on the builder's own platform, and serves it with
  `nginxinc/nginx-unprivileged` as user 101. The engine goes out compressed, 10 MB
  instead of 40. The build argument `GODOT_MIRROR` names another place for Godot.
- **On AWS:** not with this Framework. A Unit has one Framework, and
  `aws-static-site-ts` is the one that brings the bucket, CloudFront and their
  CDK app. A Godot game there needs a Framework that carries both, and
  aws-standard's check to build it. `make dist` packs the site for a host of
  your own.
- **Devcontainer:** `thopus/go:1.27`, the toolchain agents use; the first `make`
  fetches Godot.

## How a template works

Everything in this repository is copied into the new Unit repository at the
same path, except `.thopus/`, which is input for the factory. Files ending in
`.tmpl` are rendered with Go `text/template` (missing keys are errors) and lose the
suffix. Other files are copied byte for byte. Release a change by tagging a new
version and bumping it in `templates/versions.txt` of thopus; a tag is never moved.
