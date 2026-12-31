#!/usr/bin/env bash
# What the workflow Cut a release (cut-release.yml) does between the owner's
# press and the start of Release, and what Release (release.yml) asks when it
# was started and not pushed (docs/dev/releases.md, "Cut a release").
#
#   hack/cut-release.sh pressed         exit 1 unless the repository's owner started
#                                       this run, on main
#   hack/cut-release.sh check X.Y.Z     exit 1 unless X.Y.Z can be released from the
#                                       commit checked out: main names it, no
#                                       release has it, its tag isn't taken, and
#                                       main's checks are green. Prints tag=, sha=
#                                       and make= (whether the tag is still to be
#                                       made) for $GITHUB_OUTPUT
#   hack/cut-release.sh tag vX.Y.Z SHA  make the tag on SHA; one that is there stays,
#                                       and on another commit it is an error
#   hack/cut-release.sh start vX.Y.Z    start Release on the tag, unless it has run
#   hack/cut-release.sh started         in Release: exit 1 unless this run is on a
#                                       tag vX.Y.Z without a release, started by Cut
#                                       a release or the owner
#
# A tag is never moved and never deleted. A tag that Release never ran for is
# a press that stopped halfway, and the next press goes on with it, on the commit
# it is on. Any other tag is refused.
#
# Main is green when the newest run of each workflow that ran for a push to
# main, up to the commit, succeeded. A workflow whose paths the last push missed
# counts with its run before. On GitHub is left out: at a release's bump it
# waits for the very release (hack/release-to-test.sh). Runs of the schedule or
# by hand don't count, as they say nothing about a push.
#
# It reads and writes the repository with gh, so a workflow gives it GH_TOKEN.
# A failed lookup fails; it never means "not there".
#
#   REPO   owner/name (default $GITHUB_REPOSITORY)
#   ROOT   the checkout, with its whole history (default the repository's root)
#   GITHUB_ACTOR, GITHUB_TRIGGERING_ACTOR, GITHUB_REPOSITORY_OWNER, GITHUB_REF,
#   GITHUB_REF_NAME, GITHUB_STEP_SUMMARY, GITHUB_SERVER_URL   as GitHub sets them
set -euo pipefail

HACK=$(cd "$(dirname "$0")" && pwd)
ROOT=${ROOT:-$(dirname "$HACK")}
REPO=${REPO:-${GITHUB_REPOSITORY:-}}
# Who a run is by that a workflow started with its own GITHUB_TOKEN.
BOT='github-actions[bot]'

refuse() {
  echo "::error::$1" >&2
  exit 1
}
# say TEXT: a notice of the run, and a line of its summary.
say() {
  echo "::notice::$1" >&2
  [ -z "${GITHUB_STEP_SUMMARY:-}" ] || printf '%s\n\n' "$1" >>"$GITHUB_STEP_SUMMARY"
}
usage() {
  echo "usage: hack/cut-release.sh pressed | check X.Y.Z | tag vX.Y.Z SHA | start vX.Y.Z | started" >&2
  exit 2
}
is_tag() { [[ $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; }

# released TAG: whether TAG has a published release: yes or no.
released() {
  local pages
  pages=$(gh api "repos/$REPO/releases?per_page=100" --paginate) || return 1
  jq -rs --arg tag "$1" '
    if length > 0 and all(.[]; type == "array") then
      if any(.[][]; .tag_name == $tag and (.draft | not)) then "yes" else "no" end
    else error("the releases: not a list") end' <<<"$pages"
}
# not_released TAG: exit 1 when it is, or when that can't be told.
not_released() {
  local is
  is=$(released "$1") || refuse "Can't tell whether $1 is released. Try again."
  [ "$is" = no ] || refuse "$1 is released already. Nothing was done."
}
# tagged TAG: the commit TAG is on, or nothing when there is no such tag.
tagged() {
  local refs
  refs=$(gh api "repos/$REPO/git/matching-refs/tags/$1") || return 1
  refs=$(jq -r --arg ref "refs/tags/$1" '
    if type == "array" then .[] | select(.ref == $ref) | .ref else error("the tags: not a list") end' <<<"$refs") || return 1
  [ -n "$refs" ] || return 0
  gh api "repos/$REPO/commits/tags/$1" --jq .sha
}
# release_run TAG: Release's newest run for TAG, as "URL (status)", or nothing.
release_run() {
  gh api "repos/$REPO/actions/workflows/release.yml/runs?branch=$1&per_page=1" \
    --jq '.workflow_runs[] | "\(.html_url) (\(.conclusion // .status))"'
}

# not_green SHA: why main isn't green at SHA, one reason a line; nothing when it is.
not_green() {
  local file runs found run sha status conclusion url
  for file in "$ROOT"/.github/workflows/*.yml; do
    file=${file##*/}
    [ "$file" != on-github.yml ] || continue
    # Newest first, whatever the paths of a push started.
    runs=$(gh api "repos/$REPO/actions/workflows/$file/runs?branch=main&event=push&per_page=50" \
      --jq '.workflow_runs[] | [.head_sha, .status, .conclusion // "-", .html_url] | @tsv') || return 1
    found=
    while IFS=$'\t' read -r run status conclusion url; do
      [ -n "$run" ] || continue
      # A run of a later push, or of a commit this clone hasn't.
      git -C "$ROOT" merge-base --is-ancestor "$run" "$1" 2>/dev/null || continue
      found=$run
      if [ "$status" != completed ]; then
        echo "$file hasn't finished: $url"
      elif [ "$conclusion" != success ] && [ "$conclusion" != skipped ]; then
        echo "$file ended in $conclusion: $url"
      fi
      break
    done <<<"$runs"
    [ -n "$found" ] || [ -z "$runs" ] || echo "$file has no run up to $1 among its newest 50"
    # Secrets runs for every push to main, so without its run GitHub hasn't
    # started this push's checks yet, and the others' runs are of a push before.
    [ "$file" != secrets.yml ] || [ "$found" = "$1" ] || echo "$file hasn't run for $1"
  done
}

case ${1:-} in
pressed)
  [ $# = 1 ] || usage
  [ "${GITHUB_REF:-}" = refs/heads/main ] || refuse "A release is cut from main, not from ${GITHUB_REF:-nowhere}. Nothing was done."
  owner=${GITHUB_REPOSITORY_OWNER:-}
  [ -n "$owner" ] && [ "${GITHUB_ACTOR:-}" = "$owner" ] && [ "${GITHUB_TRIGGERING_ACTOR:-}" = "$owner" ] ||
    refuse "Only the repository's owner cuts a release, not ${GITHUB_TRIGGERING_ACTOR:-nobody}. Nothing was done."
  ;;
check)
  [ $# = 2 ] || usage
  [[ $2 =~ ^v?([0-9]+\.[0-9]+\.[0-9]+)$ ]] || refuse "The version isn't X.Y.Z. Nothing was done."
  tag=v${BASH_REMATCH[1]}
  if ! wrong=$(ROOT=$ROOT "$HACK/release.sh" --check "$tag" 2>&1); then
    while IFS= read -r line; do echo "::error::$line" >&2; done <<<"$wrong"
    refuse "This commit of main doesn't name $tag. Nothing was done."
  fi
  not_released "$tag"
  head=$(git -C "$ROOT" rev-parse HEAD)
  sha=$(tagged "$tag") || refuse "Can't tell whether $tag is there. Try again."
  make=true
  if [ -n "$sha" ]; then
    make=false
    run=$(release_run "$tag") || refuse "Can't tell whether Release ran for $tag. Try again."
    [ -z "$run" ] || refuse "$tag is tagged, and Release ran for it: $run. If it failed by chance, re-run its failed jobs there. If the code is at fault, fix main and release the next patch: a tag never moves."
    git -C "$ROOT" merge-base --is-ancestor "$sha" "$head" 2>/dev/null ||
      refuse "$tag is on $sha, which this commit of main doesn't come from. Nothing was done."
  else
    sha=$head
  fi
  why=$(not_green "$sha") || refuse "Can't read main's checks. Try again."
  if [ -n "$why" ]; then
    while IFS= read -r line; do echo "::error::$line" >&2; done <<<"$why"
    refuse "Main isn't green at $sha. Nothing was done: press again once it is."
  fi
  [ "$make" = true ] || say "$tag is there, on $sha, and Release never ran for it. This run starts it."
  printf 'tag=%s\nsha=%s\nmake=%s\n' "$tag" "$sha" "$make"
  ;;
tag)
  { [ $# = 3 ] && is_tag "$2" && [[ $3 =~ ^[0-9a-f]{40}$ ]]; } || usage
  at=$(tagged "$2") || refuse "Can't tell whether $2 is there. Try again."
  if [ -z "$at" ]; then
    # GitHub makes a ref only when there is none, so this can't move one.
    gh api -X POST "repos/$REPO/git/refs" -f ref="refs/tags/$2" -f sha="$3" >/dev/null ||
      refuse "GitHub didn't make $2. Press again."
    say "Tagged $3 as $2."
  elif [ "$at" != "$3" ]; then
    refuse "$2 is on $at, not on $3. It stays there: a tag never moves."
  fi
  ;;
start)
  { [ $# = 2 ] && is_tag "$2"; } || usage
  not_released "$2"
  run=$(release_run "$2") || refuse "Can't tell whether Release ran for $2. Try again."
  if [ -n "$run" ]; then
    say "Release ran for $2 already: $run"
    exit 0
  fi
  gh workflow run release.yml --repo "$REPO" --ref "$2" >&2 ||
    refuse "$2 is tagged, but Release didn't start. Press again: it goes on from here."
  say "Release builds $2: ${GITHUB_SERVER_URL:-https://github.com}/$REPO/actions/workflows/release.yml"
  ;;
started)
  [ $# = 1 ] || usage
  tag=${GITHUB_REF_NAME:-}
  { is_tag "$tag" && [ "${GITHUB_REF:-}" = "refs/tags/$tag" ]; } ||
    refuse "Release publishes a tag vX.Y.Z, not ${GITHUB_REF:-nothing}. Start it with Cut a release."
  for who in "${GITHUB_ACTOR:-}" "${GITHUB_TRIGGERING_ACTOR:-}"; do
    [ -n "$who" ] && { [ "$who" = "$BOT" ] || [ "$who" = "${GITHUB_REPOSITORY_OWNER:-}" ]; } ||
      refuse "Only Cut a release and the repository's owner start Release, not ${who:-nobody}."
  done
  not_released "$tag"
  ;;
*) usage ;;
esac
