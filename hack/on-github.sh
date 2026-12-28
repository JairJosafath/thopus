#!/usr/bin/env bash
# What the jobs of .github/workflows/on-github.yml do between the rendered
# workflows' own steps (#369, #375).
#
#   hack/on-github.sh bundle DIR       renders the rows and builds the tools into DIR/bundle.tar;
#                                      prints for GITHUB_OUTPUT checks=JSON, the check jobs, and
#                                      release=IMAGE, what gitea-release's release job runs in
#
# The rest run from the bundle, unpacked in $RUNNER_TEMP/on-github:
#
#   on-github.sh enter ROW [JOB]       puts the row's repository in the workspace, its jobs as the
#                                      actions ./.git/thopus/<job>, and JOB as ./.git/thopus/job
#   on-github.sh standin REGISTRY REPOSITORY...
#                                      starts the stand-in GitHub, whose images are at REGISTRY, with
#                                      the workspace's repository as each REPOSITORY
#   on-github.sh same WHAT GOT WANT    fails unless GOT is WANT
#   on-github.sh archive REPOSITORY    what the release's image archive holds
#   on-github.sh files REPOSITORY      the release's files against its SHA256SUMS
#   on-github.sh attach REPOSITORY FILE   attaches FILE to the release
#   on-github.sh replaced REPOSITORY   the files are those of the last call, each a new one
#   on-github.sh installs REPOSITORY IMAGE   install.yaml names IMAGE and no other
#   on-github.sh publish REPOSITORY    thopus pushes the archive to the registry
#   on-github.sh pull IMAGE            docker pulls it for both platforms
#   on-github.sh ghcr REPOSITORY       what GitHub's registry answers the job for a missing image
#
# Nothing is published: the stand-in is the fake GitHub of the adapter's
# tests (hack/github-standin), and the registry a container of the job.
#   THOPUS_RELEASE   vX.Y.Z whose toolchain images the renders name (bundle); empty, the ones
#                    thopus falls back to (hack/release-to-test.sh, #896)
set -euo pipefail

HOST=github.thopus.test IMAGES=containers.github.thopus.test TAG=v0.1.0
API=https://$HOST/api/v3
HERE=$(cd "$(dirname "$0")" && pwd)
TEMP=${RUNNER_TEMP:-/tmp}/on-github
TOOLCHAINS=ghcr.io/jairjosafath/thopus

# name|flags of hack/render|layers. The units of python, go and operator have
# the names of the GitHub sitting (hack/manual/github.sh), which the Go test
# publish runs knows.
rows=(
  "hello|-type cli|Framework=hello Standard=hello-standard"
  "hello-html|-type static-site|Framework=hello-html Standard=hello-html-standard"
  "go|-type cli -unit thopus-manual-go|Framework=go-cli Standard=go-standard Deployment=gitea-release"
  "go-before-release|-type cli -checks BeforeRelease|Framework=go-cli Standard=go-standard Deployment=gitea-release"
  "go-in-folder|-type cli -path sample-app|Framework=go-cli Standard=go-standard Deployment=gitea-release"
  "operator|-type operator -unit thopus-manual-operator|Framework=go-kubebuilder Standard=go-operator-standard Compute=small Deployment=gitea-release"
  "python|-type service -unit thopus-manual-python|Framework=python-fastapi Standard=python-standard Compute=small Deployment=k8s-manifests"
  "python-cli|-type cli|Framework=python-cli Standard=python-standard Deployment=gitea-release"
  "node-cli|-type cli|Framework=node-cli Standard=ts-standard Deployment=gitea-release"
  "react|-type static-site|Framework=react-vite Standard=ts-standard Compute=small Deployment=k8s-manifests"
  "vscode|-type extension|Framework=vscode-extension Standard=ts-standard Deployment=gitea-release"
  "aws-lambda-ts|-type function|Framework=aws-lambda-ts Standard=aws-standard Deployment=gitea-release"
  "aws-lambda-go|-type function|Framework=aws-lambda-go Standard=aws-standard Deployment=gitea-release"
  "aws-lambda-py|-type function|Framework=aws-lambda-py Standard=aws-standard Deployment=gitea-release"
  "aws-fargate|-type service|Framework=aws-fargate-ts Standard=aws-standard Deployment=gitea-release"
)

die() { echo "on-github: $*" >&2; exit 1; }
# same WHAT GOT WANT
same() { if [ "$2" = "$3" ]; then echo "ok   $1: $2"; else echo "FAIL $1: got [$2], want [$3]" >&2; exit 1; fi; }
gitc() { git -c user.name=on-github -c user.email=on-github@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }

# --- the bundle ----------------------------------------------------------------

# lagging DIR: the templates of a commit after a release can ask for a newer
# Go than the release's toolchain image has, which a check then refuses: the
# next release brings both. Until then the render's go.mod asks for the
# image's, and nothing else of the render changes.
lagging() {
  local image has mod wants
  image=$("$BIN/job-action" -workflow "$1/.github/workflows/check.yaml" -job check -out "$T/check.yml")
  has=$(docker buildx imagetools inspect "$image" --format '{{json .Image}}' |
    jq -r '[.. | objects | .Env? // empty | .[] | select(startswith("GOLANG_VERSION="))][0] // "" | ltrimstr("GOLANG_VERSION=")')
  [ -n "$has" ] || return 0
  while read -r mod; do
    wants=$(sed -n 's/^go //p' "$mod")
    [ "$(printf '%s\n' "$has" "$wants" | sort -V | tail -1)" != "$has" ] || continue
    go mod edit -go="${has%.*}.0" "$mod"
    echo "${mod#"$T/"} asks for Go $wants, and $image has $has: go ${has%.*}.0 for this run" >&2
  done < <(find "$1" -name go.mod)
}

# actions DIR: each job of DIR's workflows as an action under DIR/.git/thopus,
# and a line "job image" on stdout for each job of check.yaml.
actions() {
  local dir=$1 file job image
  for file in "$dir"/.github/workflows/*.yaml; do
    for job in $("$BIN/job-action" -workflow "$file"); do
      image=$("$BIN/job-action" -workflow "$file" -job "$job" -out "$dir/.git/thopus/$job/action.yml" \
        -input github.api_url=api -input github.server_url=server -input github.repository=repository \
        -input github.repository_owner=owner -input github.token=token -input github.ref_name=tag \
        -input github.event.pull_request.base.sha=base -input github.event.before=before \
        -input needs.plan.outputs.image=builds -input needs.image.outputs.digest=digest \
        -output code=steps.changes.outputs.code)
      [ "${file##*/}" != check.yaml ] || echo "$job $image"
    done
  done
}

bundle() {
  local out=$1 row name flags layers dir base jobs checks='[]' images=()
  if [ -n "${THOPUS_RELEASE:-}" ]; then
    images=(-ci-image-go "$TOOLCHAINS/go:${THOPUS_RELEASE#v}" -ci-image-base "$TOOLCHAINS/base:${THOPUS_RELEASE#v}")
    echo "The renders name the toolchain images of $THOPUS_RELEASE, not those this commit falls back to" >&2
  fi
  T=$(mktemp -d)
  trap 'rm -rf "$T"' EXIT
  BIN=$T/bin
  mkdir -p "$out" "$BIN" "$T/bundle/rows"
  cd "$HERE/.."
  # Without cgo they run in any image.
  CGO_ENABLED=0 go build -o "$BIN/" ./hack/render ./hack/job-action ./hack/github-standin
  CGO_ENABLED=0 go test -c -o "$BIN/github.test" ./internal/adapters/github
  for row in "${rows[@]}"; do
    IFS='|' read -r name flags layers <<<"$row"
    dir=$T/$name
    # shellcheck disable=SC2086 # the flags and the layers are words
    "$BIN/render" -out "$dir" -ci githubActions "${images[@]}" $flags $layers >&2
    lagging "$dir"
    git -C "$dir" init -q -b main
    git -C "$dir" add -A
    gitc -C "$dir" commit -q -m Scaffold
    git -C "$dir" tag "$TAG"
    jobs=$(actions "$dir")
    tar -cf "$T/bundle/rows/$name.tar" -C "$dir" .
    checks=$(jq -c --arg row "$name" --arg jobs "$jobs" '. + [$jobs | split("\n")[] | split(" ") | {row: $row, job: .[0], image: .[1], base: "", code: ""}]' <<<"$checks")
    [ "$name" = go ] || continue
    # The same repository after a change to docs/ alone, whose base the
    # checkout can fetch: the check passes without make check.
    base=$(git -C "$dir" rev-parse HEAD)
    git clone -q --bare "$dir" "$dir/.git/thopus/origin.git"
    git -C "$dir" remote add origin .git/thopus/origin.git
    mkdir -p "$dir/docs"
    echo "A change to the documents alone." >"$dir/docs/on-github.md"
    git -C "$dir" add -A
    gitc -C "$dir" commit -q -m "Change only docs/"
    tar -cf "$T/bundle/rows/go-docs-only.tar" -C "$dir" .
    checks=$(jq -c --arg jobs "$jobs" --arg base "$base" '. + [$jobs | split(" ") | {row: "go-docs-only", job: .[0], image: .[1], base: $base, code: "false"}]' <<<"$checks")
  done
  mkdir "$T/bundle/bin"
  mv "$BIN/github-standin" "$BIN/github.test" "$T/bundle/bin/"
  cp "$HERE/on-github.sh" "$T/bundle/"
  tar -cf "$out/bundle.tar" -C "$T/bundle" .
  echo "checks=$checks"
  echo "release=$("$BIN/job-action" -workflow "$T/operator/.github/workflows/release.yaml" -job release -out "$T/release.yml" \
    -input needs.plan.outputs.image=builds -input needs.image.outputs.digest=digest)"
}

# --- in a job ------------------------------------------------------------------

# workspace: the row's repository in the working directory, whatever is there gone.
workspace() {
  find . -mindepth 1 -maxdepth 1 -exec rm -rf {} +
  tar -xf "$RUNNER_TEMP/rendered.tar" --no-same-owner
}

enter() {
  local row=$1 job=${2:-}
  mkdir -p "$TEMP/row"
  tar -xf "$TEMP/rows/$row.tar" -C "$TEMP/row" --no-same-owner
  [ -z "$job" ] || cp -R "$TEMP/row/.git/thopus/$job" "$TEMP/row/.git/thopus/job"
  # A job's steps read it here (hack/job-action).
  tar -cf "$RUNNER_TEMP/rendered.tar" -C "$TEMP/row" .
  workspace
}

root() { if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi; }

standin() {
  local registry=$1 repository args=()
  shift
  for repository in "$@"; do args+=(-repository "$repository=$TEMP/row"); done
  echo "127.0.0.1 $HOST $IMAGES" | root tee -a /etc/hosts >/dev/null
  [ "$(id -u)" = 0 ] || sudo sysctl -q -w net.ipv4.ip_unprivileged_port_start=443
  until_ok 60 curl -sf -o /dev/null "$registry/v2/" || die "no registry at $registry"
  nohup "$TEMP/bin/github-standin" -dir "$TEMP/standin" -host "$HOST" -registry "$registry" "${args[@]}" \
    >"$TEMP/standin.log" 2>&1 &
  until_ok 60 test -e "$TEMP/standin/ready" || { cat "$TEMP/standin.log" >&2; die "the stand-in didn't start"; }
  # The programs of every later step trust the stand-in's authority beside
  # the system's own.
  {
    echo "CURL_CA_BUNDLE=$TEMP/standin/ca.pem"
    echo "SSL_CERT_FILE=$TEMP/standin/ca.pem"
  } >>"$GITHUB_ENV"
  echo "::add-mask::$(cat "$TEMP/standin/token")"
  echo "token=$(cat "$TEMP/standin/token")" >>"$GITHUB_OUTPUT"
}
until_ok() {
  local seconds=$1 i
  shift
  for ((i = 0; i < seconds; i++)); do ! "$@" 2>/dev/null || return 0; sleep 1; done
  return 1
}

# api ARG...: curl with the operator's token, given on no command line.
api() { curl -sS --fail-with-body -K <(printf 'header = "Authorization: Bearer %s"\n' "$(cat "$TEMP/standin/token")") "$@"; }
# assets REPOSITORY: the files of the release, NAME ID a line, sorted.
assets() { api "$API/repos/$1/releases/tags/$TAG" | jq -r '.assets | sort_by(.name)[] | "\(.name) \(.id)"'; }
# asset REPOSITORY NAME FILE: a file of the release.
asset() {
  local id
  id=$(assets "$1" | awk -v n="$2" '$1 == n { print $2 }')
  [ -n "$id" ] || die "the release has no $2"
  api -L -H "Accept: application/octet-stream" -o "$3" "$API/repos/$1/releases/assets/$id"
}
keep_assets() { assets "$1" >"$TEMP/assets"; echo "the release has: $(cut -d' ' -f1 "$TEMP/assets" | tr '\n' ' ')"; }

archive() {
  local repository=$1 name index digest
  name=${repository#*/}-$TAG.oci.tar
  keep_assets "$repository"
  same "the release's files" "$(cut -d' ' -f1 "$TEMP/assets")" "$name"
  asset "$repository" "$name" "$TEMP/$name"
  digest=$(tar -xOf "$TEMP/$name" index.json | jq -r '.manifests[0].digest')
  index=$(tar -xOf "$TEMP/$name" "blobs/sha256/${digest#sha256:}")
  same "the image index's org.opencontainers.image.source" \
    "$(jq -r '.annotations["org.opencontainers.image.source"] // ""' <<<"$index")" "https://$HOST/$repository"
  same "the image's platforms" \
    "$(jq -r '[.manifests[].platform | select(.os != "unknown") | "\(.os)/\(.architecture)"] | sort | join(" ")' <<<"$index")" \
    "linux/amd64 linux/arm64"
  echo "ok   $name holds $digest"
  echo "digest=$digest" >>"$GITHUB_OUTPUT"
}

files() {
  local repository=$1 sum file
  keep_assets "$repository"
  mkdir -p "$TEMP/files"
  asset "$repository" SHA256SUMS "$TEMP/files/SHA256SUMS"
  same "the files SHA256SUMS lists, and itself" \
    "$( (awk '{ print $2 }' "$TEMP/files/SHA256SUMS"; echo SHA256SUMS) | LC_ALL=C sort | tr '\n' ' ')" \
    "$(cut -d' ' -f1 "$TEMP/assets" | grep -v '\.oci\.tar$' | LC_ALL=C sort | tr '\n' ' ')"
  while read -r sum file; do
    asset "$repository" "$file" "$TEMP/files/$file"
    same "the SHA-256 of $file" "$(sha256sum "$TEMP/files/$file" | cut -d' ' -f1)" "$sum"
  done <"$TEMP/files/SHA256SUMS"
}

attach() {
  local repository=$1 file=$2 url
  url=$(api "$API/repos/$repository/releases/tags/$TAG" | jq -r '.upload_url | sub("\\{.*"; "")')
  api -o /dev/null -X POST -H "Content-Type: application/octet-stream" -T "$file" "$url?name=$(basename "$file")"
  echo "Attached $(basename "$file")"
}

replaced() {
  cp "$TEMP/assets" "$TEMP/assets.before"
  keep_assets "$1"
  same "the files after the rerun" "$(cut -d' ' -f1 "$TEMP/assets")" "$(cut -d' ' -f1 "$TEMP/assets.before")"
  same "files of the run before that stayed" "$(cat "$TEMP/assets" "$TEMP/assets.before" | cut -d' ' -f2 | sort | uniq -d | wc -l | tr -d ' ')" 0
}

installs() {
  asset "$1" install.yaml "$TEMP/install.yaml"
  same "the images install.yaml names by digest" "$(grep -Eo '[a-z0-9./_-]+@sha256:[0-9a-f]{64}' "$TEMP/install.yaml" | sort -u)" "$2"
}

publish() {
  THOPUS_GITHUB_IMAGE_REPOSITORY=${1#*/} \
    THOPUS_GITHUB_URL=https://$HOST THOPUS_GITHUB_ORG=${1%/*} THOPUS_GITHUB_TOKEN=$(cat "$TEMP/standin/token") \
    "$TEMP/bin/github.test" -test.v -test.run '^TestManualPublishIntegration$' | tee "$TEMP/publish.log"
  # A skip is no pass.
  grep '^--- PASS: TestManualPublishIntegration ' "$TEMP/publish.log" >/dev/null
}

pull() {
  local image=$1 platform
  sudo mkdir -p "/etc/docker/certs.d/$IMAGES"
  sudo cp "$TEMP/standin/ca.pem" "/etc/docker/certs.d/$IMAGES/ca.crt"
  docker login "$IMAGES" -u operator --password-stdin <"$TEMP/standin/token"
  for platform in linux/arm64 linux/amd64; do
    docker pull -q --platform "$platform" "$image"
    same "the platform of the pulled image" "$(docker image inspect --platform "$platform" "$image" --format '{{.Os}}/{{.Architecture}}')" "$platform"
  done
  docker logout "$IMAGES"
}

ghcr() {
  local repository bearer code
  repository=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')
  bearer=$(curl -sS -K <(printf 'user = "x:%s"\n' "$JOB_TOKEN") \
    "https://ghcr.io/token?scope=repository:$repository:pull&service=ghcr.io" | jq -r '.token // empty')
  code=$(curl -sS -I -o /dev/null -w '%{http_code}' -K <([ -z "$bearer" ] || printf 'header = "Authorization: Bearer %s"\n' "$bearer") \
    -H 'Accept: application/vnd.oci.image.index.v1+json' "https://ghcr.io/v2/$repository/manifests/$TAG")
  echo "ghcr.io answers $code for ghcr.io/$repository:$TAG, with a bearer token: $([ -n "$bearer" ] && echo yes || echo no)"
  case $code in 401 | 403 | 404) ;; *) die "release.yaml takes 401, 403 and 404 for no image" ;; esac
}

command=${1:-}
[ $# -eq 0 ] || shift
case $command in
  bundle | enter | standin | same | archive | files | attach | replaced | installs | publish | pull | ghcr) "$command" "$@" ;;
  *) sed -n '2,34s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
