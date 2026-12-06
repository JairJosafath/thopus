#!/usr/bin/env bash
# The ontology's ratchet (#499, step 1 of the ontology plan): fails on a C4
# kind of the old model (SoftwareSystem, Container, DataStore, Relationship,
# Person, Brief) anywhere outside the allow-list hack/c4-names-allowlist.txt.
# The list holds path prefixes: the history that keeps the old words for
# good. The check also fails on a line that no longer names a file with a
# match, so the list only shrinks.
#
# A match is the kinds as a reader or a program meets them: the kind names
# SoftwareSystem, DataStore, Relationship and Brief (and their plurals and
# resources), the fields containerRef, briefRef and softwareSystemRef, a
# manifest's kind: Container or kind: Person, the labels
# factory.thopus.io/container and factory.thopus.io/brief, the template
# inputs .Container and .SoftwareSystem, the old API package alias, and "C4"
# before model, context, story, style or inspired. "Container" alone is no
# match: an OCI container, a devcontainer or a pod's containers say it, and
# so does "Person" in an approval rule.
#
#   hack/check-c4-names.sh [ROOT]           check the files of ROOT (default: the repository)
#   hack/check-c4-names.sh --paths [ROOT]   print every path with a match, the list aside
#
# The files are git's: tracked, and untracked ones that aren't ignored. Binary
# files are left out. make names runs it.
set -euo pipefail
export LC_ALL=C

paths_only=
if [ "${1:-}" = --paths ]; then
  paths_only=1
  shift
fi
ROOT=${1:-$(cd "$(dirname "$0")/.." && pwd)}
cd "$ROOT"
LIST=hack/c4-names-allowlist.txt
OWN=(hack/check-c4-names.sh hack/check-c4-names_test.sh "$LIST")
RE='\b(SoftwareSystems?|softwareSystems?|softwareSystemRef|softwaresystems|DataStores?|datastores|Relationships?|containerRef|briefRef|Briefs?|c4v1beta1)\b|\bC4[ -](model|context|story|style|inspired)|\bkind: (Container|Person)\b|factory\.thopus\.io/(container|brief)\b|\{\{-? *\.(Container|SoftwareSystem)\b'

# hits: every match, "PATH<TAB>LINE<TAB>TEXT".
hits() {
  # git grep -z: PATH NUL LINE NUL TEXT. Exit 1 is no match at all.
  { git grep -z -I -n -P --untracked -e "$RE" -- . || [ $? = 1 ]; } | tr '\t' ' ' | tr '\0' '\t' |
    awk -F'\t' -v own="$(printf '%s\n' "${OWN[@]}")" '
      BEGIN { n = split(own, o, "\n"); for (i = 1; i <= n; i++) skip[o[i]] = 1 }
      !($1 in skip)'
}

if [ -n "$paths_only" ]; then
  hits | cut -f1 | sort -u
  exit 0
fi

if [ ! -f "$LIST" ]; then
  echo "check-c4-names: no $LIST" >&2
  exit 1
fi
mapfile -t prefixes < <(sed -e 's/[[:space:]]*#.*//' -e 's/[[:space:]]*$//' -e '/^$/d' "$LIST")

found=$(mktemp)
trap 'rm -f "$found"' EXIT
if ! hits >"$found"; then
  echo "check-c4-names: could not search $ROOT" >&2
  exit 1
fi

awk -F'\t' -v plist="$(printf '%s\n' "${prefixes[@]}")" -v listf="$LIST" '
  BEGIN { np = split(plist, pre, "\n"); if (plist == "") np = 0 }
  {
    listed = 0
    for (i = 1; i <= np; i++) if (index($1, pre[i]) == 1) { used[i] = 1; listed = 1 }
    if (listed) next
    if (!($1 in first)) {
      order[++nf] = $1
      t = $3; if (length(t) > 120) t = substr(t, 1, 117) "..."
      first[$1] = $1 ":" $2 ": " t
    } else more[$1]++
  }
  END {
    for (k = 1; k <= nf; k++) {
      f = order[k]
      print first[f] (more[f] ? "  (and " more[f] " more)" : "")
    }
    if (nf) printf "check-c4-names: %d files name a C4 kind outside %s; say Problem, Unit, connectorRefs or uses (#499), or for history add the path to the list\n", nf, listf
    for (i = 1; i <= np; i++) if (!used[i]) {
      printf "%s: %s names no file that names a C4 kind; remove the line, the list only shrinks\n", listf, pre[i]
      stale++
    }
    exit (nf || stale) ? 1 : 0
  }' "$found"
