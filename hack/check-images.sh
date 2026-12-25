#!/usr/bin/env bash
# Checks a release's images of one platform, on a machine of that platform,
# before anything is published (#780): each image is for the platform, is
# labelled with its repository, and its programs start. Release (release.yml)
# runs it on what it just built, on amd64 and on arm64. A base image pinned by
# one platform's digest instead of the index's, or a download for the other
# platform, shows here rather than as an "exec format error" on a node.
#
#   hack/check-images.sh ARCH     amd64 or arm64
#
# From the environment:
#   REGISTRY  ghcr.io/<owner>/<repository>, lower case
#   VERSION   the release: the images are $REGISTRY/<name>:$VERSION-ARCH
#   IMAGES    the image names; one this script has no command for fails
#   SOURCE    what each image's org.opencontainers.image.source must name
#
# Prints one line per image and exits 1 when any is wrong.
set -uo pipefail

ARCH=${1:-}
case $ARCH in
  amd64 | arm64) ;;
  *)
    echo "usage: hack/check-images.sh amd64|arm64 (got: ${ARCH:-nothing})" >&2
    exit 2
    ;;
esac
: "${REGISTRY:?}" "${VERSION:?}" "${IMAGES:?}" "${SOURCE:?}"

# start IMAGE NAME: runs the programs the image is there for, no further than
# their version or usage, and with no network, which none of that needs.
start() {
  local program
  case $2 in
    operator)
      # Distroless: no shell to run them in one container.
      for program in /manager /model-proxy /thopus-chat; do
        docker run --rm --network none --entrypoint "$program" "$1" --help || return
      done
      ;;
    ui) sh_in "$1" 'node --check server.mjs && test -s dist/index.html && (cd downloads && sha256sum -c SHA256SUMS)' ;;
    seed) sh_in "$1" 'bash --version && curl --version && git --version && jq --version && openssl version && kubectl version --client' ;;
    base) sh_in "$1" "$base" ;;
    go) sh_in "$1" "$base && $go" ;;
    agent-base) sh_in "$1" "$base && $agent" ;;
    agent-go) sh_in "$1" "$base && $go && $agent" ;;
    gitea-runner-base) sh_in "$1" "$base && gitea-runner --version" ;;
    gitea-runner-go) sh_in "$1" "$base && $go && gitea-runner --version" ;;
    gitea-runner-image) sh_in "$1" 'gitea-runner --version && buildctl --version && buildkitd --version && rootlesskit --version && jq --version' ;;
    env-browser) sh_in "$1" 'node --version && command -v xvfb-run && for b in /ms-playwright/chromium-*/chrome-linux*/chrome /ms-playwright/firefox-*/firefox/firefox; do "$b" --version || exit; done' ;;
    env-android) sh_in "$1" 'java -version && adb version && aapt2=$(ls "$ANDROID_HOME"/build-tools/*/aapt2) && "$aapt2" version && emulator -version' ;;
    env-godot) sh_in "$1" 'godot --headless --version' ;;
    *)
      echo "hack/check-images.sh has no command for $2: add one"
      return 1
      ;;
  esac
}
sh_in() { docker run --rm --network none --entrypoint sh "$1" -c "$2"; }
base='node --version && npm --version && uv --version && git --version'
go='go version && golangci-lint version && kubebuilder version && controller-gen --version && kustomize version && /usr/local/kubebuilder/bin/kube-apiserver --version && /usr/local/kubebuilder/bin/etcd --version'
agent='claude --version && codex --version && opencode --version && gemini --version && thopus-agent --help && thopus-env install /tmp/thopus-env'

log=$(mktemp)
trap 'rm -f "$log"' EXIT
fail=0
for name in $IMAGES; do
  image=$REGISTRY/$name:$VERSION-$ARCH
  why=
  got=$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image" 2>&1)
  if [ "$got" != "linux/$ARCH" ]; then
    why="is for $got, not linux/$ARCH"
  else
    got=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.source"}}' "$image")
    if [ "$got" != "$SOURCE" ]; then
      why="is labelled org.opencontainers.image.source=$got, not $SOURCE"
    elif ! start "$image" "$name" >"$log" 2>&1; then
      why="has a program that doesn't start on linux/$ARCH"
      sed 's/^/    /' "$log"
    fi
  fi
  if [ -n "$why" ]; then
    echo "::error::$image $why"
    fail=1
  else
    echo "ok   $image starts on linux/$ARCH"
  fi
done
exit "$fail"
