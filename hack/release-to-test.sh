#!/usr/bin/env bash
# Which published release On GitHub and Quickstart ask for (#896). Both take
# the release this commit names (its chart's version) from GitHub and GHCR. A
# release's bump names one that is made only after it is merged, so:
#
#   - on the bump's pull request it prints the newest published release below
#     it, vX.Y.Z, to test against instead, and says that the new one wasn't
#     looked at;
#   - on main, at the bump's merge, it waits until Release has published it,
#     or WAIT_MINUTES are over, and prints nothing;
#   - on any other commit or event it prints nothing.
#
# Nothing printed means: ask for the release the commit names, whether it is
# there or not. A pull request is a bump when its chart's version is above its
# base's and has neither a published release nor a tag: a tag without a
# release is one whose Release failed, and the checks fail on it.
#
#   hack/release-to-test.sh     run in a checkout of the commit, of any depth
#
# It reads REPO with gh, so a workflow gives it GH_TOKEN. A failed lookup
# fails; it never means "no release".
#
#   GITHUB_EVENT_NAME    pull_request or push; anything else prints nothing
#   GITHUB_STEP_SUMMARY  where it says what it chose too
#   REPO                 owner/name (default $GITHUB_REPOSITORY, else JairJosafath/thopus)
#   WAIT_MINUTES         how long main waits (default 120; Release takes about 75)
#   WAIT_SECONDS         between two looks (default 60)
set -euo pipefail

HACK=$(cd "$(dirname "$0")" && pwd)
CHART=dist/chart/Chart.yaml
export REPO=${REPO:-${GITHUB_REPOSITORY:-JairJosafath/thopus}}

case ${GITHUB_EVENT_NAME:-} in pull_request | push) ;; *) exit 0 ;; esac

# say LEVEL TEXT: an annotation of the run, and a line of its summary.
say() {
  echo "::$1::$2" >&2
  [ -z "${GITHUB_STEP_SUMMARY:-}" ] || printf '%s\n\n' "$2" >>"$GITHUB_STEP_SUMMARY"
}
version() { sed -n 's/^version: *//p'; }

new=$(version <"$CHART")
[[ $new =~ ^([0-9]+\.[0-9]+)\.([0-9]+)$ ]] || { echo "$CHART says version ${new:-nothing}, not X.Y.Z" >&2; exit 1; }
above=v${BASH_REMATCH[1]}.$((BASH_REMATCH[2] + 1))
# The first parent: main before the merge, which for a pull request is the
# base GitHub merged it into. The raw commit names it in a shallow clone too.
parent=$(git cat-file commit HEAD | sed -n '/^$/q;s/^parent //p' | head -n 1)
[ -n "$parent" ] || { echo "HEAD has no parent to compare the version with" >&2; exit 1; }
old=$(gh api -H 'Accept: application/vnd.github.raw+json' "repos/$REPO/contents/$CHART?ref=$parent" | version)
[ -n "$old" ] || { echo "$CHART at $parent has no version" >&2; exit 1; }
if [ "$new" = "$old" ] || [ "$(printf '%s\n' "$old" "$new" | sort -V | tail -n 1)" != "$new" ]; then exit 0; fi

# newest: the newest published release up to v$new.
newest() { "$HACK/previous-release.sh" "$above"; }
last=$(newest)
[ "$last" != "v$new" ] || exit 0

if [ "$GITHUB_EVENT_NAME" = push ]; then
  say notice "v$new isn't published yet. This run waits up to ${WAIT_MINUTES:-120} minutes for Release, then asks for v$new."
  end=$((SECONDS + ${WAIT_MINUTES:-120} * 60))
  while [ "$SECONDS" -lt "$end" ]; do
    sleep "${WAIT_SECONDS:-60}"
    # One look that fails in two hours is no answer; the next one asks again.
    if last=$(newest) && [ "$last" = "v$new" ]; then
      say notice "v$new is published."
      exit 0
    fi
  done
  say warning "v$new still isn't published. The checks ask for it all the same."
  exit 0
fi

tagged=$("$HACK/previous-release.sh" --skipped "$above")
if grep -qxF "v$new" <<<"$tagged" || [ -z "$last" ]; then exit 0; fi
say warning "NOT tested: the release v$new, which this pull request names and which doesn't exist before it is merged and tagged. This run asks for $last, the newest published release, instead."
echo "$last"
