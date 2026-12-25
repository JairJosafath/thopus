#!/usr/bin/env bash
# Makes a release of this checkout for one machine alone, so that Cluster
# Checks (.github/workflows/cluster-checks.yml) can check code no release has
# yet, by the same steps as a release: a registry on this machine holds its
# chart and images, and a Kind cluster's nodes ask that registry first for what
# they pull from ghcr.io. Nothing leaves the machine, and nothing here needs a
# login. A release before this one still comes from ghcr.io.
#
#   hack/checkout-release.sh version         the version it takes, vX.Y.Z: the next patch after
#                                            the last release, or the API break the checkout
#                                            waits to release (test/compat/breaks.txt)
#   hack/checkout-release.sh serve DIR       the registry on https://localhost:$PORT, with its
#                                            store in DIR/store and a certificate made now;
#                                            DIR/ca.pem is this machine's own list with it added,
#                                            for SSL_CERT_FILE
#   hack/checkout-release.sh publish         builds the images and the chart as VERSION and
#                                            pushes them there (SSL_CERT_FILE, for helm)
#   hack/checkout-release.sh kind-patch      what a Kind configuration needs for mirror
#   hack/checkout-release.sh mirror DIR CLUSTER
#                                            the Kind cluster's nodes pull ghcr.io's images from
#                                            it, and from ghcr.io what it lacks
#
#   VERSION  without v (publish)
#   PORT     the registry's (default 5001)
#   KEEP     1 keeps the built images in Docker (publish; default: removed, for disk)
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
PORT=${PORT:-5001}
NAME=checkout-release
IMAGE=registry:3@sha256:b16f50434f3fc0f545c4b340b166b0d80f229c027859729bff1407396d006586
# The names in the chart, which stay as they are.
PUBLISHED=ghcr.io/jairjosafath/thopus
LOCAL=localhost:$PORT/jairjosafath/thopus
# This machine's list of authorities, Debian's and Ubuntu's.
AUTHORITIES=${AUTHORITIES:-/etc/ssl/certs/ca-certificates.crt}

usage() { sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0" >&2; exit 2; }

version() {
  local last waits
  last=$("$ROOT/hack/previous-release.sh" v999999.0.0)
  [ -n "$last" ] || { echo "checkout-release: no release to come after" >&2; exit 1; }
  waits=$(grep -oE '^v[0-9]+\.[0-9]+\.[0-9]+' "$ROOT/test/compat/breaks.txt" | sort -V | tail -1 || true)
  if [ -n "$waits" ] && [ "$waits" != "$last" ] && [ "$(printf '%s\n' "$waits" "$last" | sort -V | tail -1)" = "$waits" ]; then
    echo "$waits"
  else
    echo "${last%.*}.$((${last##*.} + 1))"
  fi
}

serve() {
  local dir=$1 n=0
  mkdir -p "$dir/store" "$dir/tls"
  dir=$(cd "$dir" && pwd)
  # Of this run alone. The container runs as this user, who alone reads the key.
  (umask 077 && openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=$NAME" \
    -addext "subjectAltName=DNS:localhost,DNS:$NAME" -keyout "$dir/tls/key.pem" -out "$dir/tls/cert.pem" 2>/dev/null)
  cat "$AUTHORITIES" "$dir/tls/cert.pem" >"$dir/ca.pem"
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  docker run -d --name "$NAME" --user "$(id -u):$(id -g)" -p "127.0.0.1:$PORT:5000" \
    -v "$dir/store:/var/lib/registry" -v "$dir/tls:/tls:ro" \
    -e REGISTRY_HTTP_TLS_CERTIFICATE=/tls/cert.pem -e REGISTRY_HTTP_TLS_KEY=/tls/key.pem "$IMAGE" >/dev/null
  until curl -fsS --noproxy '*' --cacert "$dir/ca.pem" -o /dev/null "https://localhost:$PORT/v2/" 2>/dev/null; do
    n=$((n + 1))
    [ "$n" -lt 30 ] || { docker logs --tail 20 "$NAME" >&2; echo "checkout-release: the registry does not answer" >&2; exit 1; }
    sleep 1
  done
  echo "The registry answers on https://localhost:$PORT"
}

# image NAME ARG...: docker build's arguments, as Release gives them (release.yml).
image() {
  local name=$1
  shift
  docker build -t "$LOCAL/$name:$VERSION" --provenance=false --sbom=false "$@"
  docker push --quiet "$LOCAL/$name:$VERSION"
}
publish() {
  local tc out
  : "${VERSION:?the version, without v}"
  cd "$ROOT"
  # The chart first: a mistake in it shows before twenty minutes of builds.
  out=$(mktemp -d)
  helm package dist/chart --version "$VERSION" --app-version "$VERSION" --destination "$out"
  helm push "$out/thopus-$VERSION.tgz" "oci://$LOCAL/charts"
  rm -rf "${out:?}"
  # What a factory runs with no TestEnvironment: all of Release's but env-*.
  image operator --build-arg VERSION="$VERSION" .
  image ui --build-arg VERSION="$VERSION" -f ui/Dockerfile .
  image seed -f hack/seed/Dockerfile .
  image gitea-runner-image -f hack/runner/Dockerfile.image .
  for tc in base go; do
    image "$tc" "hack/toolchain-$tc"
    image "agent-$tc" --build-arg BASE="$LOCAL/$tc:$VERSION" -f hack/agent/Dockerfile .
    image "gitea-runner-$tc" --build-arg BASE="$LOCAL/$tc:$VERSION" -f hack/runner/Dockerfile .
  done
  [ "${KEEP:-}" = 1 ] || docker images -q "$LOCAL/*" | sort -u | xargs docker rmi -f >/dev/null
}

# Kind's node image leaves the folder unset, as containerd does.
kind_patch() {
  cat <<'YAML'
containerdConfigPatches:
  - |
    [plugins."io.containerd.grpc.v1.cri".registry]
      config_path = "/etc/containerd/certs.d"
YAML
}

mirror() {
  local dir=$1 cluster=$2 nodes node certs=/etc/containerd/certs.d/${PUBLISHED%%/*}
  nodes=$(kind get nodes --name "$cluster")
  [ -n "$nodes" ] || { echo "checkout-release: Kind has no cluster $cluster" >&2; exit 1; }
  docker network inspect kind | jq -e --arg n "$NAME" 'any(.[0].Containers[]?; .Name == $n)' >/dev/null ||
    docker network connect kind "$NAME"
  for node in $nodes; do
    # Read first, then match (hack/grep-q-pipe_test.sh).
    docker exec "$node" cat /etc/containerd/config.toml | grep '/etc/containerd/certs.d' >/dev/null ||
      { echo "checkout-release: $node's containerd reads no /etc/containerd/certs.d: make the cluster with kind-patch" >&2; exit 1; }
    docker exec "$node" mkdir -p "$certs"
    docker exec -i "$node" cp /dev/stdin "$certs/checkout.crt" <"$dir/tls/cert.pem"
    docker exec -i "$node" cp /dev/stdin "$certs/hosts.toml" <<TOML
server = "https://${PUBLISHED%%/*}"

[host."https://$NAME:5000"]
  capabilities = ["pull", "resolve"]
  ca = "$certs/checkout.crt"
TOML
    # A name on Docker's network, which the node must reach for all of this to work.
    docker exec "$node" curl -fsS --cacert "$certs/checkout.crt" -o /dev/null "https://$NAME:5000/v2/"
    echo "$node pulls from the checkout's registry first"
  done
}

case ${1:-}:$# in
  version:1 | publish:1) "$1" ;;
  kind-patch:1) kind_patch ;;
  serve:2) serve "$2" ;;
  mirror:3) mirror "$2" "$3" ;;
  *) usage ;;
esac
