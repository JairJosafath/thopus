#!/usr/bin/env bash
# Names the API break between two releases: the newest release in
# test/compat/breaks.txt above FROM and at or below TAG, and why, as
# "vX.Y.Z why". Nothing when there is none: an install of FROM upgrades to
# TAG. Verify Release checks no upgrade across a break (#477): v0.33.0
# replaced the C4 kinds with no migration, so v0.32.0's objects can't run on it.
#
#   hack/upgrade-break.sh FROM TAG
#
#   BREAKS   the list (default test/compat/breaks.txt beside this script)
set -euo pipefail

FROM=${1:-} TAG=${2:-}
for t in "$FROM" "$TAG"; do
  if ! [[ $t =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "usage: hack/upgrade-break.sh vX.Y.Z vX.Y.Z (got: ${t:-nothing})" >&2
    exit 2
  fi
done
BREAKS=${BREAKS:-$(dirname "$0")/../test/compat/breaks.txt}
[ -r "$BREAKS" ] || { echo "hack/upgrade-break.sh: can't read $BREAKS" >&2; exit 1; }

# above A B: A sorts after B as a version.
above() { [ "$1" != "$2" ] && [ "$(printf '%s\n' "$1" "$2" | sort -V | tail -1)" = "$1" ]; }

found= why=
while read -r release rest; do
  case "$release" in '' | '#'*) continue ;; esac
  if ! [[ $release =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "hack/upgrade-break.sh: $BREAKS names $release, not a release" >&2
    exit 1
  fi
  if above "$release" "$FROM" && ! above "$release" "$TAG"; then
    if [ -z "$found" ] || above "$release" "$found"; then found=$release why=$rest; fi
  fi
done <"$BREAKS"
[ -z "$found" ] || echo "$found $why"
