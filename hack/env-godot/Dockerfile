# syntax=docker/dockerfile:1
# The godot test environment (docs/plans/done/test-environments.md, step 5): the
# Godot 4.7 engine for Linux, with the libraries its renderers load and a
# virtual display, so a run tests a game and takes its pictures. Tests run
# headless, with no GPU (godot --headless --path . ...); a picture or a movie
# needs a renderer and a window: xvfb-run -a godot ... renders with the GPU
# driver the node's runtime class mounts (an NVIDIA GPU's, which
# NVIDIA_DRIVER_CAPABILITIES asks for), else with Mesa's software renderers
# (config/samples/webshop/testenvironment-godot.yaml). The operator runs
# thopus-env serve in it, copied in from the thopus-agent image by the lease
# pod's init container, so this image holds nothing of the factory's; a CI
# pool's pods run their jobs on it with its bash and git. No export
# templates: a project that exports installs them over public HTTPS, which
# the environment's fence allows. Published as thopus/env-godot with each
# release.
# Build: docker build -t thopus/env-godot:dev hack/env-godot
FROM ubuntu:noble-20261120.1@sha256:168a88cc61bdd95c8f871e3903d4e0a525e340c2b28a70dadd6d1503ecc7c391

ARG GODOT_VERSION=4.7.2
# The SHA-256 of the zip godotengine.org's download page served for the
# version, one per platform. Godot lists SHA-512 sums (SHA512-SUMS.txt of the
# version's release in godotengine/godot-builds): check a new zip against that.
ARG GODOT_SHA256=cadd3204e728a35d3f13adb7fd0d7902636b79f6b95c40c265eb73b6c35329e4
ARG GODOT_SHA256_ARM64=5dd0d86405cf7e8adf79fb6377b38ba682a2846cb378ffe5364f38c01ad29b9d
ARG TARGETARCH

# bash and git for a CI pool's jobs; Xvfb; Vulkan's loader and OpenGL, with
# Mesa's drivers for a node without a GPU; and what Godot loads for fonts,
# input, sound and the window.
RUN apt-get -o Acquire::Retries=5 update \
    && DEBIAN_FRONTEND=noninteractive apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
       bash ca-certificates curl git unzip xauth xvfb \
       libegl1 libgl1 libgl1-mesa-dri libvulkan1 mesa-vulkan-drivers \
       libasound2t64 libdbus-1-3 libfontconfig1 libpulse0 libudev1 libxcursor1 libxi6 libxinerama1 \
       libxkbcommon0 libxrandr2 \
    && rm -rf /var/lib/apt/lists/*

# Godot calls amd64 x86_64 in its files and 64 on its download page.
RUN case $TARGETARCH in \
      amd64) arch=x86_64 platform=64 sum=$GODOT_SHA256 ;; \
      arm64) arch=arm64 platform=arm64 sum=$GODOT_SHA256_ARM64 ;; \
      *) echo "no pinned Godot for $TARGETARCH" >&2; exit 1 ;; \
    esac \
    && curl -fsSL --retry 5 --retry-all-errors -o /tmp/godot.zip \
       "https://downloads.godotengine.org/?version=${GODOT_VERSION}&flavor=stable&slug=linux.${arch}.zip&platform=linux.${platform}" \
    && echo "$sum  /tmp/godot.zip" | sha256sum -c - \
    && unzip -q /tmp/godot.zip -d /tmp/godot \
    && mv "/tmp/godot/Godot_v${GODOT_VERSION}-stable_linux.${arch}" /usr/local/bin/godot \
    && rm -rf /tmp/godot /tmp/godot.zip

# The NVIDIA container runtime mounts the driver's graphics libraries, Vulkan's
# among them, only into a container that asks for them.
ENV NVIDIA_DRIVER_CAPABILITIES=graphics,compute,utility
WORKDIR /work

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE
