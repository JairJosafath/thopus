# A folder's tag builds that folder's image (#753)

**Goal.** In a repository Units share, the tag `<folder>/v1.2.3` builds that
Unit's image, if it has one, and attaches that Unit's files, on Gitea, GitHub
and GitLab, whichever Unit came first. gitea-release's workflow is written
once, with the first Unit, and v1.17.0's was shaped for that Unit: after an
operator or a Fargate service no folder's tag ran it, and after any other Unit
it built no image for a later one.

## Decisions

- **One workflow, the same for every Unit, that decides when it runs.** Not a
  `<unit>-release.yaml` each: a repository's Units would each carry the same
  three jobs, and a `v*` pattern per folder, to keep in step. Not a tag
  `<folder>-v1.2.3` either: the operator, the branch rules and k8s-manifests
  already use `<folder>/v1.2.3`.
- **The Unit's `.thopus.yaml` says whether its release builds an image:** the
  line `image: true`, written by the scaffold from `model.BuildsImage`, the
  rule the operator pushes images by. k8s-manifests asks whether the folder has
  a `Dockerfile`; that suits a Deployment whose every Unit has an image. Here a
  CLI may have a `Dockerfile` of its own that no release should need an image
  runner for, and an operator that lost its own must fail, not release
  manifests that name no image.
- **A `plan` job on Gitea and GitHub.** thopus runs no image runner for the
  built-in Gitea, so a job that asked for one and then did nothing would hold
  every CLI's release. A skipped job asks for no runner. GitLab decides a job's
  rules before it has the checkout, so there the `build-image` job decides in
  its script, as k8s-manifests' does.
- **A folder's image is `<repository>/<folder>:v1.2.3`,** as k8s-manifests
  names it on GitLab: two Units' `v1.0.0` are two images. The operator looked
  for a folder's image on the release `v1.2.3`, which no folder has, so
  k8s-manifests' folder images were built and never pushed either; it now reads
  the release `<folder>/v1.2.3` (`ports.Repository.Folder`).
- **On GitLab the operator reports the image the release's job pushed.** That
  job attaches no archive, so the operator said `NoImage` and a deploy found
  nothing to ship.
- **A folder's packages and Go module are the folder's too.** The operator
  read them at the bare tag, so it found neither. It now takes npm tarballs,
  wheels and sdists from the release `<folder>/v1.2.3`, and the module from the
  folder's `go.mod` at that tag, which is where `go` looks on GitHub and GitLab
  and what the scaffold's module path says. Gitea's registry takes a zip of the
  folder alone, with the repository's `LICENSE` when the folder has none, as
  `go` makes one. The version stays `v1.2.3`.
- **Repositories scaffolded before keep their workflow,** as scaffold once
  has it. A new Unit there still releases as the first Unit's workflow allows.
  To move one over, a person copies `release.yaml` from a new repository and
  adds `image: true` to the `.thopus.yaml` of each Unit with an image.

## Steps

1. `scaffold.Identity.Image`, written at a root and in a folder.
2. gitea-release v1.18.0: the three workflows and `RELEASING.md`, which names
   the folder's tag.
3. `ports.Repository.Folder`, read by the three hosts' image methods and set by
   the operator's view of a Unit in a folder.

## Done when

- `TestFolderReleaseBuildsItsImageWhicheverUnitCameFirst753` passes: an
  operator with a CLI and a Fargate service with a Lambda, each first and
  second, on the three hosts.
- `TestPublishImageOfAFolder753`, `TestImagesOnGitHub`,
  `TestImagesOfAFolderOnGitLab753` and the controller's spec of a folder's
  image pass.
- `make check` and the `make test-templates` combinations with gitea-release
  pass.
