#!/usr/bin/env bash
# Tests for hack/push-release.sh, on a fake docker and helm: Release retries a
# push GHCR denies (v0.32.0's gitea-runner-base was denied in the second its
# own push created the package), pushes every image and the chart even when
# GHCR keeps denying some, and fails at the end
# with one ::error:: per denied package naming its settings page, where the
# owner gives this repository write access (v0.32.0 was denied one package
# per 20-minute build). An image is one index of its platforms' images (#780):
# each platform is loaded, pushed as <version>-<arch> and removed, and the
# release's own tag is made last, only of a whole image whose layers are
# compressed (#902). pushed.txt and the
# pushed output hold exactly what pushed, with its index's digest.
# Run: hack/push-release_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
PUSH=$ROOT/hack/push-release.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin" "$T/work"
# FAKE_DENY and FAKE_FAIL: the names (an image's, or charts/thopus) the
# registry denies, or that fail some other way; FAKE_DENY_ONCE: those it
# denies on the first try only. $FAKE_PUSHED.tries counts the tries. FAKE_NOARM:
# those whose index comes back without arm64. FAKE_TAR: those whose arm64 image
# has a layer that isn't compressed. $FAKE_PUSHED.log has the loads,
# pushes, removals and indexes in order.
cat >"$T/bin/docker" <<'SH'
#!/usr/bin/env bash
ref=${!#}
name=${ref##*/}; name=${name%%[:@]*}
tag=${ref##*:}
# index NAME: what the registry serves under NAME's release tag.
index() {
  cat "$FAKE_PUSHED.index.$1"
}
case "$1 $2" in
  "load ") echo "load $(cat)" >>"$FAKE_PUSHED.log"; exit ;;
  "rmi -f") echo "rmi $name:$tag" >>"$FAKE_PUSHED.log"; exit ;;
  "buildx imagetools")
    if [ "$3" = inspect ]; then
      # A platform's image by its digest, or the index by its tag.
      case $ref in *@*) ;; *) index "$name"; exit ;; esac
      last=application/vnd.oci.image.layer.v1.tar+zstd
      case "${ref##*-} $FAKE_TAR " in "arm64 "*"$name "*) last=application/vnd.oci.image.layer.v1.tar ;; esac
      jq -cn --arg last "$last" '{layers: [{mediaType: "application/vnd.docker.image.rootfs.diff.tar.gzip"}, {mediaType: $last}]}'
      exit
    fi
    # create --tag TAG REF...: an index of the platforms the REFs name.
    case " $FAKE_DENY_INDEX " in *" $name "*) echo "error from registry: denied"; exit 1 ;; esac
    echo "index $5: ${*:6}" >>"$FAKE_PUSHED.log"
    for ref in "${@:6}"; do
      arch=${ref##*-}
      case "$arch $FAKE_NOARM " in "arm64 "*"$name "*) continue ;; esac
      jq -cn --arg a "$arch" '{platform: {os: "linux", architecture: $a}}'
    done | jq -sc '{manifests: .}' >"$FAKE_PUSHED.index.$name"
    exit ;;
esac
case "$1 $2" in
  "push "*)
    echo "The push refers to repository [${ref%:*}]"
    echo "8e93cd662c78: Pushed"
    echo "$name" >>"$FAKE_PUSHED.tries"
    case " $FAKE_DENY_ONCE " in *" $name "*)
      [ "$(grep -cx "$name" "$FAKE_PUSHED.tries")" -gt 1 ] || { echo "error from registry: denied"; exit 1; } ;;
    esac
    case " $FAKE_DENY " in *" $name "*) echo "error from registry: denied"; echo denied; exit 1 ;; esac
    case " $FAKE_FAIL " in *" $name "*) echo "connection reset by peer"; exit 1 ;; esac
    echo "$name:$tag" >>"$FAKE_PUSHED"
    echo "push $name:$tag" >>"$FAKE_PUSHED.log"
    echo "$tag: digest: sha256:$name-${tag##*-} size: 1" ;;
  "image inspect")
    # A digest only for an image whose push went through, and another name's
    # digest first, which isn't this repository's.
    echo "docker.io/other/$name@sha256:other"
    grep -qx "$name:$tag" "$FAKE_PUSHED" 2>/dev/null && echo "${ref%:*}@sha256:$name-${tag##*-}" ;;
  *) exit 2 ;;
esac
SH
cat >"$T/bin/helm" <<'SH'
#!/usr/bin/env bash
[ "$1" = push ] || exit 2
case " $FAKE_DENY " in *" charts/thopus "*)
  echo 'Error: failed to perform "Push" on destination: PUT https://ghcr.io/v2/acme/app/charts/thopus/manifests/0.0.1: response status code 403: denied: permission_denied: write_package'
  exit 1 ;;
esac
echo "Pushed: ${2#oci://}/thopus:0.0.1"
echo "Digest: sha256:chart"
SH
# The archives are plain text here, and a machine may have no zstd.
printf '#!/bin/sh\n[ "$1" = -dc ] && cat "$2"\n' >"$T/bin/zstd"
chmod +x "$T/bin/docker" "$T/bin/helm" "$T/bin/zstd"

# sum PLATFORM...: the digest of the index the fake makes of them.
sum() {
  local a
  echo "sha256:$(for a in "$@"; do jq -cn --arg a "$a" '{platform: {os: "linux", architecture: $a}}'; done |
    jq -sc '{manifests: .}' | sha256sum | cut -d' ' -f1)"
}
both=$(sum amd64 arm64)

# run: hack/push-release.sh in $T/work with the fakes, its output in $T/out.
run() {
  rm -f "$T/work/pushed.txt" "$T/pushed" "$T"/pushed.* "$T/output"
  echo amd64 >"$T/work/images-amd64.tar.zst"
  [ -n "${NO_ARM_ARCHIVE:-}" ] && rm -f "$T/work/images-arm64.tar.zst" || echo arm64 >"$T/work/images-arm64.tar.zst"
  (cd "$T/work" && PATH="$T/bin:$PATH" FAKE_PUSHED="$T/pushed" GITHUB_OUTPUT="$T/output" PUSH_WAIT=0 \
    REGISTRY=ghcr.io/acme/app VERSION=0.0.1 IMAGES="operator ui gitea-runner-base" OWNER=Acme \
    REPOSITORY=Acme/App CHART=thopus-0.0.1.tgz "$PUSH") >"$T/out" 2>&1
}

FAKE_DENY= FAKE_FAIL= run
check "everything pushed passes" "$?" 0
check "pushed.txt has each image and the chart with this repository's digest, an image's being its index's (#780)" "$(cat "$T/work/pushed.txt")" \
  "operator $both
ui $both
gitea-runner-base $both
charts/thopus sha256:chart"
check "#780: a platform at a time is loaded, pushed and removed, then each index names both by digest" "$(cat "$T/pushed.log")" \
  "load amd64
push operator:0.0.1-amd64
rmi operator:0.0.1-amd64
push ui:0.0.1-amd64
rmi ui:0.0.1-amd64
push gitea-runner-base:0.0.1-amd64
rmi gitea-runner-base:0.0.1-amd64
load arm64
push operator:0.0.1-arm64
rmi operator:0.0.1-arm64
push ui:0.0.1-arm64
rmi ui:0.0.1-arm64
push gitea-runner-base:0.0.1-arm64
rmi gitea-runner-base:0.0.1-arm64
index ghcr.io/acme/app/operator:0.0.1: ghcr.io/acme/app/operator@sha256:operator-amd64 ghcr.io/acme/app/operator@sha256:operator-arm64
index ghcr.io/acme/app/ui:0.0.1: ghcr.io/acme/app/ui@sha256:ui-amd64 ghcr.io/acme/app/ui@sha256:ui-arm64
index ghcr.io/acme/app/gitea-runner-base:0.0.1: ghcr.io/acme/app/gitea-runner-base@sha256:gitea-runner-base-amd64 ghcr.io/acme/app/gitea-runner-base@sha256:gitea-runner-base-arm64"
check "the pushed output is the same as JSON" "$(cat "$T/output")" \
  'pushed=[{"name":"operator","digest":"'"$both"'"},{"name":"ui","digest":"'"$both"'"},{"name":"gitea-runner-base","digest":"'"$both"'"},{"name":"charts/thopus","digest":"sha256:chart"}]'
check "and no error" "$(grep -c '::error' "$T/out")" 0

# #780: an image for amd64 alone is an index of that one platform.
AMD64_ONLY=ui run
check "#780: an image for amd64 alone passes" "$?" 0
check "its arm64 is never pushed" "$(grep -c '^push ui:0.0.1-arm64' "$T/pushed.log")" 0
check "and its index names amd64 alone" "$(grep '^ui ' "$T/work/pushed.txt")" "ui $(sum amd64)"

FAKE_NOARM=ui run
check "#780: an index that comes back without a platform fails" "$?" 1
check "and says which it holds" "$(grep -c '^::error::ghcr.io/acme/app/ui:0.0.1 is for linux/amd64, not for linux/amd64 linux/arm64' "$T/out")" 1
check "and isn't in pushed.txt" "$(grep -c '^ui ' "$T/work/pushed.txt")" 0

# #902: Docker's older image store saves plain tar layers, and a push of them
# from containerd's keeps them so.
FAKE_TAR=ui run
check "#902: an image with a layer that isn't compressed fails" "$?" 1
check "and names the image" "$(grep -c "^::error::ghcr.io/acme/app/ui:0.0.1-arm64 has layers that aren't compressed: 1 of 2" "$T/out")" 1
check "it gets no release tag and isn't in pushed.txt" \
  "$(grep -c '^index ghcr.io/acme/app/ui' "$T/pushed.log") $(grep -c '^ui ' "$T/work/pushed.txt")" "0 0"
check "and the others are published" "$(cut -d' ' -f1 "$T/work/pushed.txt" | tr '\n' ' ')" "operator gitea-runner-base charts/thopus "

NO_ARM_ARCHIVE=yes run
check "#780: without a platform's archive no release tag is made" "$? $(grep -c '^index' "$T/pushed.log")" "1 0"
check "and no image is in pushed.txt" "$(cat "$T/work/pushed.txt")" "charts/thopus sha256:chart"

FAKE_DENY_INDEX=ui run
check "#780: a denied index fails and names the package's settings page" \
  "$? $(grep -c '^::error title=GHCR denied ghcr.io/acme/app/ui::' "$T/out")" "1 1"

# v0.32.0: the denial on a new package's first push passes on a retry.
FAKE_DENY= FAKE_FAIL= FAKE_DENY_ONCE=gitea-runner-base run
check "a push denied once passes on its retry" "$?" 0
check "it is in pushed.txt" "$(grep -c '^gitea-runner-base sha256:' "$T/work/pushed.txt")" 1
check "and the retry is a warning, not an error" "$(grep -c '^::warning::the push of ghcr.io/acme/app/gitea-runner-base failed (try 1 of 4)' "$T/out")" 1
check "with no error" "$(grep -c '::error' "$T/out")" 0

export FAKE_DENY="operator gitea-runner-base charts/thopus"
run
check "a denied push fails the step" "$?" 1
check "each denied image was tried 4 times, for its first platform alone, the rest once a platform" "$(sort "$T/pushed.tries" | uniq -c | awk '{ printf "%s:%s ", $2, $1 }')" "gitea-runner-base:4 operator:4 ui:2 "
check "after every push was tried: the one that wasn't denied is in pushed.txt alone" "$(cat "$T/work/pushed.txt")" "ui $both"
check "and in the output" "$(cat "$T/output")" 'pushed=[{"name":"ui","digest":"'"$both"'"}]'
check "one ::error:: per denied package" "$(grep -c '^::error' "$T/out")" 3
check "naming the package and its settings page, the name URL-encoded" \
  "$(grep -c '^::error title=GHCR denied ghcr.io/acme/app/gitea-runner-base::.*https://github.com/users/Acme/packages/container/app%2Fgitea-runner-base/settings, Manage Actions access, add the repository Acme/App with the Write role' "$T/out")" 1
check "the chart's is charts/thopus under the repository" \
  "$(grep -c 'https://github.com/users/Acme/packages/container/app%2Fcharts%2Fthopus/settings' "$T/out")" 1
check "a summary names them all" "$(grep -c 'denied 3 package(s): operator gitea-runner-base charts/thopus' "$T/out")" 1

FAKE_DENY=operator OWNER_TYPE=Organization run
check "an organization's settings page is under orgs/" \
  "$(grep -c 'https://github.com/orgs/Acme/packages/container/app%2Foperator/settings' "$T/out")" 1

FAKE_DENY= FAKE_FAIL=ui run
check "a push that fails otherwise fails the step too" "$?" 1
check "the rest still pushed" "$(cut -d' ' -f1 "$T/work/pushed.txt" | tr '\n' ' ')" "operator gitea-runner-base charts/thopus "
check "and it isn't called a denial" "$(grep -c '^::error::ghcr.io/acme/app/ui didn.t push, and the registry didn.t deny it' "$T/out")" 1
check "with no settings page" "$(grep -c 'Manage Actions access' "$T/out")" 0

exit "$fail"
