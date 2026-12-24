# Choose when CI runs the full check

Every repository that thopus makes has a `make check`: its linter, its type
checks and its tests. Normally CI runs all of it on every change, except one that
touches only the changelog, `docs/` or pictures. When that is slow and changes
come often, a Unit (one app or service) can run a light check
on each change and the full one once before each release.

## What you need

- A Unit with a repository to itself, such as `orders-cli` of [Build an app by
  hand](first-app.md) in project `webshop`. In a repository that several Units
  share, only the Unit at its root can change this.
- A Standard (coding rules and checks) with `checksBeforeRelease: true`. Of those
  that come with thopus, `go-standard`, `go-operator-standard`, `ts-standard`,
  `python-standard` and `aws-standard` have it.
- `kubectl` on the cluster, or the web UI with [its actions turned
  on](../guides/ui.md#turn-on-more-actions).

## Choose

| [`spec.checks`](../../config/crd/bases/factory.thopus.io_units.yaml#spec-checks) | `EveryChange` (default) | `BeforeRelease` |
| --- | --- | --- |
| **On each pull request** | `make check`, tests included | `make check-light`: lint and type checks, no tests |
| **On the commit of a release** | nothing more | `make check`, before the tag |
| **A failing test shows up** | before the merge | in the agent's own sandbox, where it is told to run `make check` before it pushes; for certain, only before the release |
| **Take it when** | the check takes minutes, or `main` must always work | the check is slow, and a break that is found later is acceptable |

## Change it

```bash
kubectl -n webshop patch unit orders-cli --type merge -p '{"spec":{"checks":"BeforeRelease"}}'
```

In the UI it is on the Unit's page, under *When CI runs the full check*.

A Unit that has its repository already gets a pull request with the new CI file
and `Makefile` parts. The operator merges it once its checks pass. Until then CI
runs as before.

## See that it worked

```bash
kubectl -n webshop get unit orders-cli \
  -o jsonpath='{range .status.conditions[?(@.type=="ChecksApplied")]}{.status} {.reason}: {.message}{"\n"}{end}'
```

It starts with `True BeforeRelease` when the change is in. `False Pending` names
the pull request that it waits for.

To go back, set `EveryChange` in the same way.

## Release with BeforeRelease

A Crew that [tags releases](releases.md) does this by itself. It pushes the
branch `release-check/vX.Y.Z` at the release's commit, waits for its `full` job,
tags when it passes and deletes the branch.

When the full check fails, nothing is tagged. The Crew's condition `Released`
says `FullCheckFailed`, and the Crew files the issue `Full check fails for
vX.Y.Z` in that release. Once its fix is merged, the release goes round again.

> [!IMPORTANT]
> If you tag releases by hand, run the full check yourself first. Nothing else
> does.

Only the operator's account, or an administrator of the repository, may push a
release tag. On the chart's Gitea that is `c4admin`. In a clone, replace `COMMIT`
with the commit to release and `v1.4.0` with your version:

```bash
git push origin COMMIT:refs/heads/release-check/v1.4.0
```

Wait until the job `check / full (push)` on that commit passes. Then:

```bash
git tag v1.4.0 COMMIT
git push origin v1.4.0
git push origin --delete release-check/v1.4.0
```

If it fails, fix `main` and check the new commit. For a Unit in a folder, put the
folder before the version in both names: `release-check/orders-cli/v1.4.0` and
`orders-cli/v1.4.0`.

## When it doesn't work

`ChecksApplied` is False, and CI keeps its old way. For `NoLightCheck` and
`ChecksLeftOut`, the condition `StandardUpdated` is False too. The reason says why:

| Reason | What it means | What to do |
| --- | --- | --- |
| `Pending` | The pull request isn't merged yet. | Wait, or read its checks. In a shared repository, change the Unit at the root. |
| `StandardRunsFullChecks` | The Unit's Standard can't run a light check. | Keep `EveryChange`, or have the Standard offer it. |
| `NoLightCheck` | The `Makefile` was changed in the repository and has no `check-light`. | File an issue that adds the target: lint and type checks, the fast part of `check`. The switch then goes on by itself. |
| `ChecksLeftOut` | A file it has to change, such as `.gitea/workflows/check.yaml`, was edited on the same lines. The message names it. | Undo that edit, then set `checks` back and forth once: it is tried again when `checks` or the Standard's `ref` changes. |
| `AddedAfterScaffold` | The Unit got its Standard after its repository was made. | The Standard's changes don't reach this repository. Edit the workflow there yourself. |

## Next steps

- [Release an app](releases.md): have the Crew tag, so that the full check runs
  by itself.
- [Require your approval](approvals.md): another way to catch a mistake before
  the merge.
- [Scaffolding and Standards](../concepts/scaffolding.md#standards-keep-following):
  how a change to a Standard reaches a repository.
