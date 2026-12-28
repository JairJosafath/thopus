#!/usr/bin/env bash
# Pushes the templates to one Git repository, each as a tag <name>/<version>
# (go-cli/v1.4.0, the version versions.txt names) that holds that template's
# files and nothing else, so reading one downloads one. It is where the chart's
# catalog.templates.url points: Release runs it on the thopus repository, and a
# person on a repository of their own (docs/guides/github.md, "The catalog").
#
#   push-templates.sh URL
#
#   GIT_TOKEN      a token that may push to URL; empty: git's own credentials
#   GIT_USERNAME   its user name, for a host that checks it (default git)
#   TEMPLATES_DIR  the templates (default /templates, in the seed image)
#
# It pushes tags only, and only those URL lacks: no branch, and no tag is ever
# moved. A template's commit depends on its files, name and version alone, so
# the same version has the same commit on every host. A tag there that holds
# something else is left, with a warning.
set -euo pipefail

url=${1:?usage: push-templates.sh URL}
TEMPLATES_DIR=$(cd "${TEMPLATES_DIR:-/templates}" && pwd)

log() { printf '%s templates: %s\n' "$(date -u +%H:%M:%S)" "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }

export GIT_TERMINAL_PROMPT=0
if [[ -n ${GIT_TOKEN:-} ]]; then
  # In the environment, not on a command line or in the URL.
  basic=$(printf '%s:%s' "${GIT_USERNAME:-git}" "$GIT_TOKEN" | base64 | tr -d '\n')
  export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraHeader
  export GIT_CONFIG_VALUE_0="Authorization: Basic $basic"
fi
# Fixed, so that a commit's hash says only what it holds.
export GIT_AUTHOR_NAME="thopus templates" GIT_AUTHOR_EMAIL="seed@factory.thopus.io"
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
export GIT_AUTHOR_DATE="2026-01-01T00:00:00Z" GIT_COMMITTER_DATE="2026-01-01T00:00:00Z"

there=$(git ls-remote --tags "$url") || die "can't read $url: make the repository first, and give a GIT_TOKEN that may push to it"

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
export GIT_DIR=$WORK/repo.git
git init -q --bare "$GIT_DIR"

new=() kept=0
while read -r name version <&3; do
  [[ -n $name ]] || continue
  [[ -n $version ]] || die "versions.txt: no version for $name"
  [[ -d $TEMPLATES_DIR/$name ]] || die "versions.txt lists $name, but $TEMPLATES_DIR/$name does not exist"
  tag=$name/$version
  # --force: a template's own .gitignore must not drop any of its files.
  commit=$(
    export GIT_INDEX_FILE=$WORK/index GIT_WORK_TREE=$TEMPLATES_DIR/$name
    rm -f "$GIT_INDEX_FILE"
    cd "$GIT_WORK_TREE"
    git -c core.autocrlf=false add --all --force .
    git commit-tree -m "Template $name $version" "$(git write-tree)"
  )
  has=$(awk -v ref="refs/tags/$tag" '$2 == ref { print $1 }' <<<"$there")
  if [[ -z $has ]]; then
    new+=("$commit:refs/tags/$tag")
  elif [[ $has == "$commit" ]]; then
    kept=$((kept + 1))
  else
    log "WARNING: $url has a tag $tag with other files; it stays. A changed template needs a new version in templates/versions.txt"
  fi
done 3<"$TEMPLATES_DIR/versions.txt"

if ((${#new[@]})); then
  git push -q "$url" "${new[@]}"
  printf '%s\n' "${new[@]}" | sed 's|.*:refs/tags/|    |'
fi
log "$url: pushed ${#new[@]} tags, $kept were there"
