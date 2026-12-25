# The Go and Node toolchain: Go, golangci-lint, Node with npm and uv, for
# Units written in Go, TypeScript or Python, and the kubebuilder operator
# tools (kubebuilder, controller-gen, kustomize, setup-envtest and the envtest
# binaries in /usr/local/kubebuilder/bin, where envtest looks when
# KUBEBUILDER_ASSETS is unset). CI (runner label `go`), agents and
# devcontainers all use it, so an agent checks its work with exactly the tools
# CI uses. uv installs the Python a project's `.python-version` pins on first
# use.
#
# UV_IMAGE is the one hack/toolchain-base/Dockerfile pins;
# hack/toolchain-uv_test.sh (make check) fails when they differ.
ARG UV_IMAGE=ghcr.io/astral-sh/uv:0.12.21@sha256:a7aed3216253ee804de3e2d8afa5073baa1a177335345d43845cd4165e43b711
FROM ${UV_IMAGE} AS uv

# The operator tools, at the versions this repository is built with (its
# PROJECT, Makefile and go.mod); hack/toolchain-go/operator-tools_test.sh
# (make check) fails when they differ. Built in their own stage, so their
# module and build caches stay out of the image.
#
# Each archive below is checked against the sum its publisher lists for the
# version, one per platform (#780): a new version takes both from that list.
# setup-envtest checks the envtest archive against its own index, and go
# install its modules against Go's checksum database.
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS operator-tools

ARG TARGETARCH
ARG KUBEBUILDER_VERSION=4.16.0
ARG KUBEBUILDER_SHA256_AMD64=539984e58832044f2326b1bb940c1eaf784f1849e65d06d3a4a4a8b5dfac7ca7
ARG KUBEBUILDER_SHA256_ARM64=6833432c8faab62d2ca6b583f32c88b0a3d1b7264562739c202084c996a55845
ARG CONTROLLER_TOOLS_VERSION=0.22.0
ARG KUSTOMIZE_VERSION=5.8.1
ARG KUSTOMIZE_SHA256_AMD64=029a7f0f4e1932c52a0476cf02a0fd855c0bb85694b82c338fc648dcb53a819d
ARG KUSTOMIZE_SHA256_ARM64=0953ea3e476f66d6ddfcd911d750f5167b9365aa9491b2326398e289fef2c142
ARG SETUP_ENVTEST_VERSION=0.25.0
ARG ENVTEST_K8S_VERSION=1.37.0

ENV GOBIN=/out/bin
# Every download retries (#1494): curl with --retry, written to a file so a
# retried transfer isn't piped to tar twice; go install and setup-envtest under
# retry (5 tries, 10 to 40 seconds apart).
RUN retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
 && case $TARGETARCH in \
      amd64) kubebuilder=$KUBEBUILDER_SHA256_AMD64 kustomize=$KUSTOMIZE_SHA256_AMD64 ;; \
      arm64) kubebuilder=$KUBEBUILDER_SHA256_ARM64 kustomize=$KUSTOMIZE_SHA256_ARM64 ;; \
      *) echo "no pinned downloads for $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && mkdir -p /out/bin /out/kubebuilder/bin \
 && curl -fsSL --retry 5 --retry-all-errors -o /out/bin/kubebuilder \
      "https://github.com/kubernetes-sigs/kubebuilder/releases/download/v${KUBEBUILDER_VERSION}/kubebuilder_linux_${TARGETARCH}" \
 && echo "$kubebuilder  /out/bin/kubebuilder" | sha256sum -c - \
 && chmod 0755 /out/bin/kubebuilder \
 && curl -fsSL --retry 5 --retry-all-errors -o /tmp/kustomize.tar.gz \
      "https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv${KUSTOMIZE_VERSION}/kustomize_v${KUSTOMIZE_VERSION}_linux_${TARGETARCH}.tar.gz" \
 && echo "$kustomize  /tmp/kustomize.tar.gz" | sha256sum -c - \
 && tar -xzf /tmp/kustomize.tar.gz -C /out/bin kustomize && rm /tmp/kustomize.tar.gz \
 && retry go install "sigs.k8s.io/controller-tools/cmd/controller-gen@v${CONTROLLER_TOOLS_VERSION}" \
 && retry go install "sigs.k8s.io/controller-runtime/tools/setup-envtest@v${SETUP_ENVTEST_VERSION}" \
 && retry /out/bin/setup-envtest use "${ENVTEST_K8S_VERSION}" --bin-dir /tmp/envtest \
 && cp -a "$(/out/bin/setup-envtest use -i "${ENVTEST_K8S_VERSION}" --bin-dir /tmp/envtest -p path)/." /out/kubebuilder/bin/ \
 && chmod -R a+rX,u+w /out \
 && /out/bin/kubebuilder version && /out/bin/controller-gen --version \
 && /out/bin/kustomize version && ls /out/kubebuilder/bin

FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e

ARG TARGETARCH
ARG NODE_VERSION=24.21.0
ARG NODE_SHA256_AMD64=fd8e59d5a511510f6a298afb548f18c7d2b1be404d8b4a27d94fbe49f56cb2d6
ARG NODE_SHA256_ARM64=6ad1325edbdb5649c379b75a237147a666c95d4f9ae8d340fef2d1575d289ad2
ARG GOLANGCI_LINT_VERSION=2.14.0
ARG GOLANGCI_LINT_SHA256_AMD64=ab90aeb7b066f92a33415b638a50fe5344bbb75a0d32ad30cc248d88f81032ab
ARG GOLANGCI_LINT_SHA256_ARM64=ee7ec5f3453d15ddf106fae5a4d6c71737712348a979d1fe9cd52ec7ea299bae

RUN apt-get -o Acquire::Retries=5 update \
 && apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      bash ca-certificates curl git jq make unzip xz-utils zip \
 && rm -rf /var/lib/apt/lists/*

# Node calls amd64 x64.
RUN case $TARGETARCH in \
      amd64) arch=x64 sum=$NODE_SHA256_AMD64 ;; \
      arm64) arch=arm64 sum=$NODE_SHA256_ARM64 ;; \
      *) echo "no pinned Node for $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 5 --retry-all-errors -o /tmp/node.tar.xz \
      "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${arch}.tar.xz" \
 && echo "$sum  /tmp/node.tar.xz" | sha256sum -c - \
 && tar -xJf /tmp/node.tar.xz -C /usr/local --strip-components=1 --exclude='*.md' --exclude=LICENSE \
 && rm /tmp/node.tar.xz \
 && node --version && npm --version \
 && npm config set fund false --location=global \
 && npm config set update-notifier false --location=global

RUN case $TARGETARCH in \
      amd64) sum=$GOLANGCI_LINT_SHA256_AMD64 ;; \
      arm64) sum=$GOLANGCI_LINT_SHA256_ARM64 ;; \
      *) echo "no pinned golangci-lint for $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 5 --retry-all-errors -o /tmp/golangci-lint.tar.gz \
      "https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${TARGETARCH}.tar.gz" \
 && echo "$sum  /tmp/golangci-lint.tar.gz" | sha256sum -c - \
 && tar -xzf /tmp/golangci-lint.tar.gz -C /usr/local/bin --strip-components=1 "golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${TARGETARCH}/golangci-lint" \
 && rm /tmp/golangci-lint.tar.gz \
 && golangci-lint version

COPY --from=uv /uv /uvx /usr/local/bin/
RUN uv --version

COPY --from=operator-tools /out/bin/ /usr/local/bin/
COPY --from=operator-tools /out/kubebuilder/ /usr/local/kubebuilder/
RUN kubebuilder version && controller-gen --version && kustomize version \
 && ls /usr/local/kubebuilder/bin

ENV GOTOOLCHAIN=local \
    GOFLAGS=-modcacherw \
    GOCACHE=/root/.cache/go-build \
    GOLANGCI_LINT_CACHE=/root/.cache/golangci-lint

# Warm the module and build caches with the Kubernetes libraries Go projects
# commonly build on. Cold, they take about 7 minutes and 3 GB to compile (half of it for
# -race); CI and agents only compile their own packages on top. Pods don't
# write here: c4-go-cache copies it into the node's caches once.
# go get and go list -deps fetch the modules under retry (#1494), so the
# builds after them need no network.
COPY warm.go.txt /tmp/warm/main.go
RUN retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
 && cd /tmp/warm && go mod init warm >/dev/null 2>&1 \
 && retry go get k8s.io/client-go@v0.37.0 sigs.k8s.io/controller-runtime@v0.25.0 \
 && retry go list -deps ./... >/dev/null \
 && go build ./... && go build -race ./... && go vet ./... \
 && cd / && rm -rf /tmp/warm \
 && chmod -R a+rX /go/pkg/mod /root/.cache

# Readies the build caches the Kind node keeps between pods, seeded from the
# warm one above: agent sandboxes run it in an init container, the go runner on
# start and hourly (docs/architecture.md, "Go build caches").
COPY --chmod=0755 go-cache.sh /usr/local/bin/c4-go-cache

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE
