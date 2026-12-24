# Releases

When thopus is released, which number a release gets and what may not go out. An owner's session cuts
each one ([Governance](../../GOVERNANCE.md#what-agents-decide)); [Checking a
release](testenv.md#checking-a-release) has the command and what the workflows do after it.

## When

- **As soon as there is something to ship.** A tag `vX.Y.Z` goes on main once a `feat` or a `fix` has
  landed since the last tag, main is green and nothing half-built would ship. There is no daily limit,
  and changes aren't saved up for a bigger release.
- **A fix doesn't wait** for anything else that is under way.

## Which number

| Since the last tag | The next release |
| --- | --- |
| at least one `feat` | minor, `0.33.2` to `0.34.0` |
| only `fix` changes | patch, `0.33.2` to `0.33.3` |

This holds before 1.0. [What 1.0 means](../../ROADMAP.md#what-10-means) is in the roadmap, and a change to
the API follows [its own rules](../reference/compatibility.md#api-versions).

## What waits

A release never ships a half-built feature that users can see. When main already shows it, as a box in
the UI or a value of the chart, and the step that turns it on is still in progress, the release waits for
that step.

Two releases go out anyway, and their notes say what is a preview:

- one that a reporter waits for;
- a security fix: a change that fixes a reported vulnerability, or one that a scanner (govulncheck, Trivy
  or CodeQL) finds reachable. A new version of a dependency with no finding doesn't count.

## The notes

*Release* drafts them with `hack/release-notes.sh`, from the pull requests merged since the last published
release, in the categories of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Left out are a
pull request that only touches the project's own files, such as `hack/` and `docs/dev/`, and one of type
`chore`, `ci`, `test` or `docs`, unless it is a security or a breaking change.

## Support

Only the newest release gets fixes ([Security policy](../../SECURITY.md#supported-versions)).
