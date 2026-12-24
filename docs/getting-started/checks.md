# When CI runs the full check

Every repository that thopus makes has a `make check`, which runs its linter,
its type or vet checks and its tests. Each Unit chooses when CI runs all of it:
on every change, or once before a release.

You need a Unit, such as `orders-cli` of [Your first app](first-app.md). The
commands name it and its project, `webshop`.

## Choose

The Unit's
[`spec.checks`](../../config/crd/bases/factory.thopus.io_units.yaml#spec-checks)
is one of:

- `EveryChange`, the default: every pull request and every push to `main` runs
  `make check`.
- `BeforeRelease`: each change runs a light check, `make check-light` (lint
  and the type or vet checks, no tests), trusting the agent's own
  `make check` in its workspace; the full `make check` runs on the commit a
  release will be tagged at, before the tag. Choose it when the full check is
  slow and changes come often.

```bash
kubectl -n webshop patch unit orders-cli --type merge -p '{"spec":{"checks":"BeforeRelease"}}'
```

With [the UI's actions](../guides/ui.md#turn-on-more-actions) on, the Unit's
page sets it too, under *When CI runs the full check*.

## When it takes effect

A new Unit gets its checks when it is scaffolded. On a Unit that already has
its repository, changing `spec.checks` is enough, as long as the Unit has the
repository to itself. The factory opens a pull request with the change and
merges it once its checks pass. Until then the
Unit's condition `ChecksApplied` is False, reason `Pending`, and the Unit's
page says that the repository still runs the other mode.

In a repository that several Units share, only the Unit at its root can change
this. On a Unit in a folder, `ChecksApplied` stays `Pending`.

It works only when the Unit's
[Standard](../concepts/scaffolding.md#standards-keep-following) can do it
(`checksBeforeRelease: true`):
`go-standard`, `go-operator-standard`, `ts-standard` and `python-standard` can.
With any other, CI keeps the full check on every change, and `ChecksApplied` is
False, reason `StandardRunsFullChecks`.

## The light check

The light check is a target of the app's `Makefile`. A repository that still
has its Standard's Makefile has it; an app with a Makefile of its own, such as
one a Standard update left out because the app changed the same lines
(`StandardUpdated` False, `FilesBehind`), needs a `check-light` target before
it switches: lint and the type or vet checks, the fast part of its `check`.
Until it has one, the factory holds the switch rather than let CI fail every
change: `ChecksApplied` and `StandardUpdated` are False, reason
`NoLightCheck`, and CI keeps running the full check on every change. Adding
the target, through a normal issue for the app, lets the switch through on
its own.

## The full check before a release

With `BeforeRelease`, a Crew that tags releases (`tagReleases`) doesn't tag at
once: it pushes the branch `release-check/vX.Y.Z` at the release's commit, waits
for its `full` job, tags once it passes and deletes the branch. If you tag by
hand, do the same, since nothing else runs the full check. For a Unit in a
folder, put the folder in front of the version in both names, as in
`release-check/orders-cli/v1.4.0` and `orders-cli/v1.4.0`:

```bash
git push origin <commit>:refs/heads/release-check/v1.4.0
# wait for "check / full (push)" on that commit to pass in the repository's Actions
git tag v1.4.0 <commit> && git push origin v1.4.0
git push origin --delete release-check/v1.4.0
```

A failed `full` job means the commit isn't fit to release: fix it on `main`
and run the check again on the new commit. The Crew tags nothing then (its
`Released` condition says `FullCheckFailed`) and files `Full check fails for
vX.Y.Z` in the release's milestone, whose merge brings the release round again.

## When the change can't be made

One case doesn't reach the repository: a change of checks whose files were
changed in the repository since in a way that doesn't merge with it, such as a
hand-edited `.gitea/workflows/check.yaml`. No pull request opens; the
Unit's `StandardUpdated` and `ChecksApplied` are False, reason
`ChecksLeftOut`, naming the file, and CI keeps its mode until the Unit's
checks or the Standard's `ref` change again.

## What next

- [Release an app](releases.md)
- [Choose what merges without you](approvals.md)
