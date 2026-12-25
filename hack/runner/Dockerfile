# The CI runner for Unit repositories: the Gitea runner on a toolchain image
# (BASE), running jobs in host mode, so CI checks with exactly the tools the
# agents use. Jobs pick it with `runs-on: <label>`: `make runner-base` builds it
# on the minimal image (label base), `make runner-go` on the Go and Node one (label go).
# Both images have uv, so a Python project checks on either and releases on go.
ARG BASE=thopus/base:dev
FROM ${BASE}
ARG RUNNER_VERSION=3.5.0
ARG RUNNER_SHA256=16dc5c89ad5ac5496369642f01ed29c9bb130a2512e16a8cc3b400d9d0bfea73
# The arm64 build's sum. Release also attaches both builds of this version,
# checked against these sums, for a remote TestEnvironment's machine that runs
# a CI job (docs/plans/done/test-environments.md, step 8).
ARG RUNNER_SHA256_ARM64=8f48540ac05bf13b6489c0d75f03d78868e556b1dc58415d1c507a264fff2add
ARG TARGETARCH
RUN case $TARGETARCH in \
      amd64) sum=$RUNNER_SHA256 ;; \
      arm64) sum=$RUNNER_SHA256_ARM64 ;; \
      *) echo "no pinned Gitea runner for $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 5 --retry-all-errors -o /usr/local/bin/gitea-runner \
      "https://gitea.com/gitea/runner/releases/download/v${RUNNER_VERSION}/gitea-runner-${RUNNER_VERSION}-linux-${TARGETARCH}" \
 && echo "$sum  /usr/local/bin/gitea-runner" | sha256sum -c - \
 && chmod +x /usr/local/bin/gitea-runner
COPY hack/runner/config.yaml /etc/gitea-runner/config.yaml
# The pod's init container registers (c4-runner-register), the only one given
# the registration token; the entrypoint runs jobs and refuses the token.
COPY --chmod=0755 hack/runner/register.sh /usr/local/bin/c4-runner-register
COPY --chmod=0755 hack/runner/entrypoint.sh /usr/local/bin/entrypoint
COPY --chmod=0755 hack/runner/tmp-sweep.sh /usr/local/bin/c4-tmp-sweep
ENTRYPOINT ["/usr/local/bin/entrypoint"]

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE
