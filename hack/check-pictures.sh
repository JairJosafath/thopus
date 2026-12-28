#!/usr/bin/env bash
# No new picture goes into docs/screenshots/ (#880): the pictures there made
# most of every clone. Fails on each one that the change since main adds
# (hack/lib/change.sh), in a commit or not, and says where it goes instead.
# The ones that main has may stay, change or go, and text is welcome.
#
#   hack/check-pictures.sh [ROOT]   check ROOT (default: the repository)
#
# Without a merge base to compare with (a shallow clone), or when every step
# was asked for (TEST_ALL, FORCE), there is no change to look at: it says so
# and passes. make names runs it, so make check does when any file changed.
set -euo pipefail

cd "${1:-$(dirname "$0")/..}"
# shellcheck source=hack/lib/change.sh
. "$(git rev-parse --show-toplevel)/hack/lib/change.sh"

change_base
if [ -n "$CHANGE_ALL" ]; then
  echo "check-pictures: looked for no new picture: $CHANGE_ALL"
  exit 0
fi

new=$({
  git diff --name-only --no-renames --diff-filter=A "$CHANGE_BASE" -- docs/screenshots
  git ls-files --others --exclude-standard -- docs/screenshots
} | sort -u | grep -iE '\.(png|jpe?g|webp|gif|svg|avif|bmp|tiff?|pdf|mp4|webm|mov)"?$' || true)
[ -n "$new" ] || exit 0

{
  while IFS= read -r f; do echo "$f: a new picture in docs/screenshots/"; done <<<"$new"
  echo "check-pictures: a picture that shows a change goes in its pull request, one that a page shows beside the docs' others in docs/images/: docs/dev/evidence.md says how (#880)"
} >&2
exit 1
