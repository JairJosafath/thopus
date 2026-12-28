#!/usr/bin/env bash
# Pushes a release's images and its chart to GHCR, retrying each push that
# fails, and every one of them even when some still fail; then it fails,
# naming each package GHCR denied and what to do about it. Release
# (release.yml) runs it once the images are built and the chart is packaged.
#
# An image is one name for every platform (#780). Release builds each platform
# on a machine of its own and hands over an archive per platform; this pushes
# the platform's images as <name>:<version>-<arch>, then an index of them as
# <name>:<version>, so the release's own tag never names half an image. Each
# archive is loaded, pushed and removed before the next, for disk. An image
# with a layer that isn't compressed gets no index (#902): Docker's older image
# store saves plain tar layers, and a push from containerd's store keeps them,
# which makes a pull several times larger than it needs to be. An image of
# one platform alone (AMD64_ONLY) gets an index too: a node of another platform
# is told there is no image for it, not left with an "exec format error".
#
# A push that GHCR denies is one of two things. On the first push of a new
# package GHCR can deny the manifest moments after it created the package:
# v0.32.0's push of gitea-runner-base was denied in the second the push
# itself created it, linked to this repository, while six other new packages
# pushed fine. That passes, so each push is tried again with backoff. Or the
# package existed before, under the owner, and hasn't given this repository
# Actions access: GITHUB_TOKEN may create a package but not write to such a
# one, and no workflow can grant itself the access; the package's admin does,
# once, in its settings. A release that stopped at the first denial found one
# package per 20-minute build; this shows them all in one run.
#
#   hack/push-release.sh
#
# From the environment:
#   REGISTRY    ghcr.io/<owner>/<repository>, lower case
#   VERSION     the tag the images carry and the chart's version
#   IMAGES      the image names, pushed as $REGISTRY/<name>:$VERSION
#   AMD64_ONLY  those of them that have no arm64 image
#   ARCHIVES    the directory of images-<arch>.tar.zst, one for amd64 and one
#               for arm64 (default .), each a docker save of
#               $REGISTRY/<name>:$VERSION-<arch>
#   CHART       the packaged chart (default thopus-$VERSION.tgz), pushed to
#               oci://$REGISTRY/charts; CHART=none pushes no chart
#   OWNER       the packages' owner as GitHub spells it (default the
#               registry's), and OWNER_TYPE, User or Organization (default
#               User): where the settings page is
#   REPOSITORY  owner/name of the repository to grant (default $GITHUB_REPOSITORY)
#   PUSH_TRIES  how many times each push is tried (default 4)
#   PUSH_WAIT   seconds before the first retry, doubled before each next
#               (default 15: 15, 30 and 60)
#
# It writes pushed.txt, "name digest" per line for each image and the chart
# that pushed, an image's being its index's, what the signatures and
# provenance are bound to, and, under
# GitHub Actions, the output pushed=[{"name": ..., "digest": ...}] from it.
# One ::error:: line per package that failed. Exit 1 when any did.
set -uo pipefail

: "${REGISTRY:?REGISTRY is ghcr.io/<owner>/<repository>}" "${VERSION:?VERSION is the release version}"
IMAGES=${IMAGES:-}
CHART=${CHART:-thopus-$VERSION.tgz}
AMD64_ONLY=${AMD64_ONLY:-}
ARCHIVES=${ARCHIVES:-.}
REPOSITORY=${REPOSITORY:-${GITHUB_REPOSITORY:-}}
PUSH_TRIES=${PUSH_TRIES:-4}
PUSH_WAIT=${PUSH_WAIT:-15}
path=${REGISTRY#ghcr.io/}
OWNER=${OWNER:-${path%%/*}}
case ${OWNER_TYPE:-User} in
  Organization) owners=orgs ;;
  *) owners=users ;;
esac

log=$(mktemp)
trap 'rm -f "$log"' EXIT
: >pushed.txt
denied=()
failed=()

# fix NAME: the ::error:: line for the package of NAME, which the registry
# denied. Its name on GHCR is its path below the owner, / encoded.
fix() {
  local pkg=${path#*/}/$1
  local url="https://github.com/$owners/$OWNER/packages/container/${pkg//\//%2F}/settings"
  echo "::error title=GHCR denied $REGISTRY/$1::The registry denied the push of $REGISTRY/$1 $PUSH_TRIES times. If the package existed before this release, it hasn't given ${REPOSITORY:-this repository} write access: open $url, Manage Actions access, add the repository ${REPOSITORY:-this repository} with the Write role. If that page already lists the repository with Write (a package this run created), GHCR's denial was transient: re-run the failed jobs."
}

# push LABEL CMD...: CMD, its output shown and kept in $log, tried up to
# PUSH_TRIES times while it fails, waiting PUSH_WAIT seconds, then twice that
# and so on, between tries. Fails when the last try did.
push() {
  local label=$1 try=1 wait=$PUSH_WAIT
  shift
  while :; do
    "$@" 2>&1 | tee "$log"
    [ "${PIPESTATUS[0]}" -ne 0 ] || return 0
    [ "$try" -lt "$PUSH_TRIES" ] || return 1
    echo "::warning::the push of $label failed (try $try of $PUSH_TRIES); trying again in ${wait}s"
    sleep "$wait"
    try=$((try + 1)) wait=$((wait * 2))
  done
}

# was_denied LOG: whether the push whose output is LOG was denied by the
# registry, rather than failing some other way.
was_denied() {
  grep -qiE '(^|[^a-z])denied|status code 403' "$1"
}

# refuse NAME: NAME's push failed for good: denied, or some other way.
refuse() {
  if was_denied "$log"; then denied+=("$1"); else failed+=("$1"); fi
}

# images ARCH: the names that have an image for ARCH.
images() {
  local name
  for name in $IMAGES; do
    [ "$1" != amd64 ] && [[ " $AMD64_ONLY " == *" $name "* ]] || echo "$name"
  done
}

# compressed IMAGE REF: whether every layer of IMAGE, pushed as REF, is gzip or
# zstd in the registry, or an ::error:: that says how many aren't.
compressed() {
  local plain
  if ! docker buildx imagetools inspect --raw "$2" >"$log"; then
    echo "::error::can't read $1 back after its push"
    return 1
  fi
  plain=$(jq -r '[.layers[].mediaType] | "\(map(select(test("gzip$|zstd$") | not)) | length) of \(length)"' "$log")
  case $plain in
    "0 of 0" | '') echo "::error::$1 lists no layers: $(head -c 300 "$log")" ;;
    "0 of "*) return 0 ;;
    *) echo "::error::$1 has layers that aren't compressed: $plain. Docker saved them from its older image store; Images turns containerd's on (release.yml)" ;;
  esac
  return 1
}

# refs[NAME]: its platforms' images by digest; bad[NAME]: one didn't push.
declare -A refs=() bad=()
for arch in amd64 arm64; do
  if ! zstd -dc "$ARCHIVES/images-$arch.tar.zst" | docker load; then
    echo "::error::can't load $ARCHIVES/images-$arch.tar.zst: no $arch image is pushed"
    for name in $(images "$arch"); do
      [ -n "${bad[$name]:-}" ] || failed+=("$name")
      bad[$name]=1
    done
    continue
  fi
  for name in $(images "$arch"); do
    image=$REGISTRY/$name:$VERSION-$arch
    # Its other platform is refused already, so there is no index to make.
    if [ -z "${bad[$name]:-}" ]; then
      if ! push "$REGISTRY/$name" docker push "$image"; then
        refuse "$name"
        bad[$name]=1
      else
        # The digest of this repository's push, not of another name the same
        # image was pushed under.
        digest=$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$image" |
          sed -n "s|^$REGISTRY/$name@||p" | head -n1)
        if [ -z "$digest" ]; then
          echo "::error::no digest for $image after its push"
          failed+=("$name")
          bad[$name]=1
        elif ! compressed "$image" "$REGISTRY/$name@$digest"; then
          failed+=("$name")
          bad[$name]=1
        else
          refs[$name]+=" $REGISTRY/$name@$digest"
        fi
      fi
    fi
    docker rmi -f "$image" >/dev/null
  done
done

# The index: one name for the platforms just pushed. What the registry then
# serves under the release's tag is read back, for its digest and to see that
# it holds each platform. The index names no repository: the package is
# connected by the label of the images pushed above, which GHCR reads, and
# imagetools refuses an annotation on images from Docker's older image store.
for name in $IMAGES; do
  [ -z "${bad[$name]:-}" ] || continue
  image=$REGISTRY/$name:$VERSION
  # shellcheck disable=SC2086 # refs is a list
  if ! push "$REGISTRY/$name" docker buildx imagetools create --tag "$image" ${refs[$name]}; then
    refuse "$name"
    continue
  fi
  want=$(for arch in amd64 arm64; do images "$arch" | grep -x "$name" >/dev/null && echo "linux/$arch"; done | paste -sd' ' -)
  if ! docker buildx imagetools inspect --raw "$image" >"$log"; then
    echo "::error::can't read $image back after its push"
    failed+=("$name")
    continue
  fi
  got=$(jq -r '[.manifests[]?.platform | "\(.os)/\(.architecture)"] | sort | join(" ")' "$log")
  if [ "$got" != "$want" ]; then
    echo "::error::$image is for ${got:-no platform}, not for $want"
    failed+=("$name")
    continue
  fi
  echo "$name sha256:$(sha256sum "$log" | cut -d' ' -f1)" >>pushed.txt
done

if [ "$CHART" != none ]; then
  if ! push "$REGISTRY/charts/thopus" helm push "$CHART" "oci://$REGISTRY/charts"; then
    refuse charts/thopus
  else
    digest=$(sed -n 's/^Digest: //p' "$log")
    if [ -z "$digest" ]; then
      echo "::error::helm push printed no digest"
      failed+=(charts/thopus)
    else
      echo "charts/thopus $digest" >>pushed.txt
    fi
  fi
fi

cat pushed.txt
if [ -n "${GITHUB_OUTPUT:-}" ]; then
  echo "pushed=[$(awk '{ printf "%s{\"name\":\"%s\",\"digest\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }' pushed.txt)]" >>"$GITHUB_OUTPUT"
fi

for name in "${denied[@]}"; do fix "$name"; done
for name in "${failed[@]}"; do
  echo "::error::$REGISTRY/$name didn't push, and the registry didn't deny it: see its output above"
done
if [ ${#denied[@]} -gt 0 ]; then
  echo "The registry denied ${#denied[@]} package(s): ${denied[*]}. Each was denied on every try: see each error above for its settings page (docs/dev/testenv.md, section The GHCR packages)."
fi
[ ${#denied[@]} -eq 0 ] && [ ${#failed[@]} -eq 0 ]
