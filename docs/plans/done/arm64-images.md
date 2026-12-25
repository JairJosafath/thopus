# Plan: images for amd64 and arm64

Issue [#780](https://github.com/JairJosafath/thopus/issues/780).

## Goal

The same image names and tags work on amd64 and on arm64: Graviton nodes, a Raspberry Pi cluster, a Mac with an M
chip. A release takes no longer for it.

## What happened before

One job built 13 images on amd64, one after the other, pushed them and published. Two toolchain tools, both Gitea
runners and the Godot engine were fetched for amd64 by name. Every base image was already pinned by the digest of
its index, and every one of them has arm64.

## Decisions

| # | Topic | Decision | Why |
| --- | --- | --- | --- |
| D1 | Where arm64 builds | On an arm64 machine, GitHub's hosted `ubuntu-24.04-arm`. | Emulated on amd64, compiling `thopus-agent` and `thopus-env` took nine minutes on four cores, and the Go toolchain's warm cache compiles far more. The hosted runner is free for a public repository. |
| D2 | Cross-compiling Go | No. | With a machine of each platform nothing is emulated, so it would save nothing. Eight of the 13 images also need their own platform to install packages or run npm. |
| D3 | When | Both platforms build beside *Full check*, in a job of their own, *Images*. *Build and publish* needs both. | The check takes half an hour and the build about as long. In a row they were most of a release. |
| D4 | What a build may do | Read the repository. It hands the images over as the run's artifacts. | No build step runs with a token that can publish, which it did before. No job got a new permission. Nothing is public until every image of both platforms passed. |
| D5 | The check before publishing | `hack/check-images.sh`, on each platform's own machine: the image's architecture, its label, and its programs started. | It finds a base pinned by one platform's digest and a download for the wrong one. |
| D6 | One name | Each platform is pushed as `X.Y.Z-<arch>`, then `X.Y.Z` as an index of the two. | The release's tag never names half an image. Docker can't push without a tag, so two more tags per package stay visible. |
| D7 | Digests, signatures, SBOMs, provenance | All bound to the index's digest. The signature is recursive, and each image has an SBOM per platform. | A tag resolves to the index, so what people and admission policies check today keeps working and covers both. |
| D8 | Pinned downloads | Each tool has a sum per platform in its Dockerfile, taken from its publisher's list. | Kubebuilder, kustomize, Node and golangci-lint had none, for amd64 either. |
| D9 | `env-android` | amd64 alone, as an index of one platform. | Google publishes the emulator and build tools for Linux on x86_64 only. The index makes an arm64 node say that there is no image for it, not `exec format error`. |
| D10 | The runner rule | `hack/check-workflows.sh` lets only release.yml's `images` job name an arm64 runner beside `vars.RUNS_ON`, and only while it may do no more than read. | No other job should leave the owner's devices by accident. |
| D11 | Loading into Kind | `hack/load-images.sh` saves the one platform Docker pulled and loads that. | `docker save` of a pulled index names the other platform's image without holding it (seen). Kind's import is expected to refuse such an archive, which would fail *Verify Release*; that was not tried on Kind. |
| D12 | Annotating the index | No. | GHCR connects a package by the label of the first image pushed to it, which is a platform's. `docker buildx imagetools` refuses an annotation on images from Docker's older image store, which a runner may use. |

## The time a release takes

v0.33.2 took 72 minutes: 33 for the check, then 38 to build and publish, of which 21 built and 9 made SBOMs and
signed. Now the builds and the SBOMs run beside the check. The estimate, not a measurement:

| Part | Before | Now |
| --- | --- | --- |
| Full check, and *Images* beside it | 33 | 35 to 40 |
| Build and publish | 38 | 15 to 20 |
| Provenance | 1 | 1 |
| **Release** | **72** | **50 to 60** |

It uses about 35 more minutes of runners, on arm64.

## Done when

The shell tests that name #780 pass, and the output in [780-arm64-images.txt](../../screenshots/780-arm64-images.txt)
shows arm64 images built and started, and an index pushed, signed and pulled. Only a release shows the rest: the
hosted arm64 runner, GHCR and the time.
