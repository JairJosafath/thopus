# Plan: a first game template, Godot in the browser

GitHub issue #815, part of #799.

## Goal

A person who asks for a browser game gets one that starts, with a check that can fail:
Framework `godot-web` and Standard `godot-standard`. Done when `make check` loads every
script, tests the rules and builds the site; a wrong rule and a script that doesn't
compile each fail it; the image serves the game; and a picture shows it in a browser.

## Decisions, and why

1. **A game is a `static-site`.** It builds, ships and runs as one. A type `game` would
   change the CRD, the UI and every table of types, and nothing would act on it.
2. **`tools/godot.sh` fetches Godot; no image changes.** The CI images serve every
   template, and a game is the only one that needs 160 MB of engine. The script pins the
   version and sums of `hack/env-godot/Dockerfile`, and a test holds them equal.
3. **It fetches 10 MB of the export pack, not 1.3 GB.** A web build needs one file of
   the pack, at a known place, and GitHub and Godot's own server answer a request for
   a range. The SHA-256 is of those bytes, cut from a pack that matched Godot's
   `SHA512-SUMS.txt`. `GODOT_MIRROR` names another server.
4. **`make load` comes before the tests.** Godot's import and export exit 0 with a script
   that doesn't compile when no scene names it.
5. **The Framework brings its own Dockerfile.** `k8s-manifests` lets one it doesn't know
   do so, on port 8000 with `/healthz` (#806), so that template stays as it is.
6. **Not on AWS.** A Unit has one Framework, and `aws-static-site-ts` holds the CDK app
   that makes the bucket and CloudFront. Serving another Framework's site there needs that
   app to leave its Framework, which is a change to every AWS static site.

## Evidence

[godot-game.txt](../../screenshots/godot-game.txt) and
[godot-game.png](https://github.com/JairJosafath/thopus/blob/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots/godot-game.png). What each template promises is in
[How the templates are tested](../../dev/templates-tested.md).
