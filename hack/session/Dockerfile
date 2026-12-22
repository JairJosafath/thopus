# syntax=docker/dockerfile:1
# The Session client image: thopus-session plus git, for the test Session pod
# (hack/session/pod.yaml). Build it from the repository root:
#   docker build -f hack/session/Dockerfile -t thopus/thopus-session:dev .
ARG BASE_IMAGE=golang:1.26.12@sha256:5f240956f965ebed294243ca174e775f8357e25d3a7bce8923d69c0909b08f7f
FROM ${BASE_IMAGE} AS builder
WORKDIR /workspace
COPY go.mod go.sum ./
# go mod download retries (retry: 5 tries, 10 to 40 seconds apart), so one
# slow handshake with the module proxy doesn't fail a release (#1494).
RUN --mount=type=cache,target=/go/pkg/mod \
    retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
    && retry go mod download
# The root .dockerignore lets only Go sources in.
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags=-s -o thopus-session ./cmd/thopus-session

FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
 && retry apk add --no-cache git
COPY --from=builder /workspace/thopus-session /usr/local/bin/thopus-session
ENV HOME=/tmp
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/thopus-session"]
