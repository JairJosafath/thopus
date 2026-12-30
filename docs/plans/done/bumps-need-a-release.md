# A bump waits for the release it names

Goal (#923): no bump is filed for a release that the runs should have made and that isn't there.

## The cases

| The released Unit | A missing release means | Its bumps |
| --- | --- | --- |
| Scaffolded with `gitea-release` | The runs failed to make it: that workflow attaches files or fails | Wait for the release |
| Scaffolded with `k8s-manifests` | No Dockerfile, or GitLab, where CI pushes the image itself | Filed once the runs succeed |
| No Deployment | Its tags start no workflow | Filed an hour after the tag |
| Adopted | Its own workflows decide what a tag does | Filed as before |

## Steps

1. `model.ShipsRelease` tells the first row from the others, by `status.scaffoldedFrom`: what was rendered, not what
   the spec names now.
2. The Crew asks the Git host for the release before it files such a Unit's bumps, on each poll, so one that appears
   later gets them then.
3. The message of `PackagesPublished`, which says why there is no release, also names the Units whose bumps wait.
4. The Warning `NoRelease` (#904) goes by `model.ShipsRelease` too: a `k8s-manifests` Unit that makes no release on
   purpose gets none.

## Choices

- **The release is read, not `status.lastRelease.packages`.** That is `Failed` too when only an upload to a package
  registry failed, and those bumps go out today.
- **A host that can't be read files nothing.** The next poll asks again.
- **A `gitea-release` tag that starts no run waits too**, past the hour: its repository has the workflow.
- **No new condition or field.** The reason is where #904 put it.
- **A Deployment of the user's own is not known to make a release**, so its Unit's bumps go out as before. Saying so
  needs a field on the Deployment.

## Done when

The spec "files no bump while the release its runs should have made is missing (#923)" passes:
[bumps-need-a-release.txt](../../screenshots/bumps-need-a-release.txt).
