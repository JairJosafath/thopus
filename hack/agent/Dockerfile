# syntax=docker/dockerfile:1
# The agent image: thopus-agent and Claude Code on a toolchain image (BASE: the minimal
# one in hack/toolchain-base by default, or hack/toolchain-go), so the agent
# checks its work with exactly the tools CI uses. Tasks run it in an Agent Sandbox.
# It holds thopus-env too: the agent runs commands in a leased test environment
# with it, and a local environment's lease pod copies it in from this image
# (docs/plans/done/test-environments.md, T4).
# Build from the repository root: docker build -f hack/agent/Dockerfile .
ARG BASE=thopus/base:dev
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
WORKDIR /src
COPY go.mod go.sum ./
# go mod download retries (retry: 5 tries, 10 to 40 seconds apart), so one
# slow handshake with the module proxy doesn't fail a release (#1494).
RUN --mount=type=cache,target=/go/pkg/mod \
    retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
    && retry go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /thopus-agent ./cmd/thopus-agent \
    && CGO_ENABLED=0 go build -o /thopus-env ./cmd/thopus-env

FROM ${BASE}
# Every harness's CLI, pinned, so an Agent's harness picks and not its image
# (docs/plans/harnesses.md, decision 9): Claude Code, Codex, OpenCode and the
# Gemini CLI. The Recordings workflow records what these versions print, and holds the
# harnesses to it (decision 17). hack/agent/harnesses pins them with a lockfile, so
# npm ci checks every package's integrity (Scorecard Pinned-Dependencies);
# bump one with npm install --package-lock-only NAME@VERSION there.
COPY hack/agent/harnesses/package.json hack/agent/harnesses/package-lock.json /opt/harnesses/
RUN npm ci --prefix /opt/harnesses --fetch-retries=5 --no-audit --no-fund && npm cache clean --force \
    && ln -s /opt/harnesses/node_modules/.bin/claude /usr/local/bin/claude \
    && ln -s /opt/harnesses/node_modules/.bin/codex /usr/local/bin/codex \
    && ln -s /opt/harnesses/node_modules/.bin/opencode /usr/local/bin/opencode \
    && ln -s /opt/harnesses/node_modules/.bin/gemini /usr/local/bin/gemini \
    && claude --version && codex --version && opencode --version && gemini --version
COPY --from=build /thopus-agent /usr/local/bin/thopus-agent
COPY --from=build /thopus-env /usr/local/bin/thopus-env
# IS_SANDBOX: the pod is the sandbox, so Claude Code may skip permission prompts
# as root. The rest keeps the CLIs from updating themselves and from sending
# usage or metrics (#787). Codex and the Gemini CLI have no variable for it, so
# theirs are the settings they read in /etc, whatever home an Agent has: the
# Gemini CLI's win over an Agent's own, Codex's give way to them.
# TestCLIsCallNothingButTheModel runs the CLIs with them, on the model proxy. With a
# key of its own, OpenCode still asks for its list of models (models.opencode.ai).
COPY hack/agent/harnesses/etc/codex/config.toml /etc/codex/config.toml
COPY hack/agent/harnesses/etc/gemini-cli/settings.json /etc/gemini-cli/settings.json
ENV IS_SANDBOX=1 \
    DISABLE_AUTOUPDATER=1 \
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 \
    DISABLE_TELEMETRY=1 \
    OPENCODE_DISABLE_AUTOUPDATE=1
ENTRYPOINT ["/usr/local/bin/thopus-agent"]

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE
