# A release without an image ships its files again

Goal (#904): the release workflow of a Unit that builds no image ships its files on Gitea 1.27, and a release
run that shipped nothing says so.

## The cause

Gitea 1.27 evaluates a job's `if` on the server. When the `image` job is skipped, the pass that skips it also
evaluates `release`, and reads the needs from the database, which still says `blocked`. The `if` asked for
`success` or `skipped`, so `release` was skipped too, and a run of skipped jobs is a success. It was reproduced on a
local Gitea 1.27.3 with its runner:
[release-skipped-need.txt](../../screenshots/release-skipped-need.txt).

## Steps

1. gitea-release v1.19.1: the `if` of `release` asks the plan's output whether there is an image, and the `image`
   job's result only when there is one. GitHub evaluates a skipped need rightly; its workflow gets the same `if`, so
   one test holds both. GitLab's has no such job: its `build-image` passes when there is nothing to build.
2. No other workflow of a template asks for a need's result. A test keeps `skipped` out of all of them.
3. The operator says when release runs succeeded and made no release: `PackagesPublished` False, reason `NoRelease`,
   and a Warning Event for a Unit it scaffolded.
4. The docs say how to mend a Unit that v0.34.0 or v0.34.1 scaffolded: a Unit is scaffolded once, so an upgrade
   doesn't.

## Choices

- **`status.lastRelease.run` stays `Succeeded`.** It says how the host's runs ended, and `rerun-release` re-runs what
  failed there: nothing did, and the same workflow would skip the job again.
- **An adopted Unit gets no Warning.** Its own workflows decide what a tag does, and a tag that only runs the checks is
  no fault.

## Done when

`TestReleaseRunsWithoutAnImage904` passes, and *Verify Release* passes on the next release.
