#!/usr/bin/env bash
# Tests for hack/check-images.sh, on a fake docker (#780): Release publishes an
# image only when it is for the platform it was built on, names its repository
# and starts there, and the script knows every image release.yml builds.
# Run: hack/check-images_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-images.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin"
# FAKE_ARCH: the architecture of ui (default the one asked for); FAKE_SOURCE:
# ui's label; FAKE_BROKEN: the image whose programs don't start.
cat >"$T/bin/docker" <<'SH'
#!/usr/bin/env bash
case "$1 $2" in
  "image inspect")
    ref=${!#}; arch=${ref##*-} source=https://github.com/acme/app
    case $ref in */ui:*) arch=${FAKE_ARCH:-$arch} source=${FAKE_SOURCE:-$source} ;; esac
    case $4 in *Architecture*) echo "linux/$arch" ;; *) echo "$source" ;; esac ;;
  "run --rm")
    # run --rm --network none --entrypoint PROGRAM IMAGE ...
    echo "$7" >>"$FAKE_RAN"
    case $7 in */"${FAKE_BROKEN:-none}":*) echo "exec format error"; exit 255 ;; esac ;;
  *) exit 2 ;;
esac
SH
chmod +x "$T/bin/docker"

# CHECKED: the images checked (default operator and ui), never the IMAGES in the
# test's own environment: release.yml sets one for the whole workflow (#899).
run() {
  : >"$T/ran"
  PATH="$T/bin:$PATH" FAKE_RAN="$T/ran" REGISTRY=ghcr.io/acme/app VERSION=0.0.1 SOURCE=https://github.com/acme/app \
    IMAGES="${CHECKED:-operator ui}" "$CHECK" "$@" >"$T/out" 2>&1
}

run arm64
check "images for the platform that start pass" "$?" 0
check "each of the operator's three programs is started, and the UI's" "$(sort "$T/ran" | uniq -c | awk '{ print $2, $1 }')" \
  "ghcr.io/acme/app/operator:0.0.1-arm64 3
ghcr.io/acme/app/ui:0.0.1-arm64 1"

IMAGES="seed base" run arm64
check "an IMAGES in the test's environment, as Release sets, changes nothing (#899)" "$(sort -u "$T/ran")" \
  "ghcr.io/acme/app/operator:0.0.1-arm64
ghcr.io/acme/app/ui:0.0.1-arm64"

FAKE_ARCH=amd64 run arm64
check "an amd64 image among the arm64 ones fails" "$?" 1
check "and is named" "$(grep -c '^::error::ghcr.io/acme/app/ui:0.0.1-arm64 is for linux/amd64, not linux/arm64' "$T/out")" 1

FAKE_SOURCE=https://github.com/other/app run amd64
check "an image labelled with another repository fails" "$?" 1
check "and says so" "$(grep -c 'ui:0.0.1-amd64 is labelled org.opencontainers.image.source=https://github.com/other/app' "$T/out")" 1

FAKE_BROKEN=operator run arm64
check "a program that doesn't start fails" "$?" 1
check "and its output is shown" "$(grep -c '^    exec format error' "$T/out")" 1
check "and the next image is still checked" "$(grep -c '^ok   ghcr.io/acme/app/ui' "$T/out")" 1

CHECKED="operator new" run amd64
check "an image it has no command for fails" "$? $(grep -c 'has no command for new' "$T/out")" "1 1"

CHECKED=$(sed -n 's/^  IMAGES: //p' "$ROOT/.github/workflows/release.yml") run amd64
check "it has one for every image release.yml builds" "$?" 0

run s390x
check "another platform is a usage error" "$?" 2

exit "$fail"
