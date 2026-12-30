#!/usr/bin/env bash
# Puts in one project what it needs to work: the starter of a Project with
# spec.starter (docs/design.md, "Settings and Account settings"; #944). The operator
# makes its Job from the chart's suspended CronJob, whose pod hands over the
# project as environment variables:
#
#   PROJECT, PROJECT_UID   the Project's name, which is its namespace's too, and its UID.
#                          The name is the one thing here that a person chose
#   CHART_PROJECTS         the projects of the chart's values, space-separated: the
#                          chart's own Jobs serve those
#
#   starter.sh FILE        with the chart's Gitea: the seed for this one project, with
#                          the GitProvider, catalog and Agents of FILE
#   starter.sh FILE URL    without: the catalog of FILE, with the templates at URL
#
# FILE holds the objects for project the-starters-project; the name is set in their
# fields, not in their text. Why it fails is one word in STARTER_WHY, the
# container's termination message; internal/model/starter.go has the sentence for
# each. A second run changes nothing.
set -euo pipefail

file=${1:?usage: starter.sh FILE [URL]}
url=${2:-}
here=$(cd "$(dirname "$0")" && pwd)
export STARTER_WHY=${STARTER_WHY:-/dev/termination-log}
PROJECT=${PROJECT:-}
PROJECT_UID=${PROJECT_UID:-}
placeholder=the-starters-project

log() { printf '%s starter: %s\n' "$(date -u +%H:%M:%S)" "$*"; }
# fail WHY WORDS: ends with WHY for the operator and WORDS in the log.
fail() {
  printf '%s' "$1" >"$STARTER_WHY" || true
  log "ERROR: $2" >&2
  exit 1
}

# A namespace's name, which Kubernetes checked; checked again, since every script
# from here on takes it as such: no option, path, pattern or second word is one.
LC_ALL=C
if ! [[ $PROJECT =~ ^[a-z0-9]([-a-z0-9]*[a-z0-9])?$ ]] || ((${#PROJECT} > 63)); then
  fail name-refused "$(printf 'PROJECT is not the name of a namespace: %q' "$PROJECT")"
fi
[[ -n $PROJECT_UID ]] || fail project-gone "PROJECT_UID is empty"
if [[ " ${CHART_PROJECTS:-} " == *" $PROJECT "* ]]; then
  log "Project $PROJECT is in the chart's values, whose own Jobs serve it"
  exit 0
fi

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# shellcheck disable=SC2016 # jq's variables, not the shell's
kubectl create --dry-run=client --validate=false -o json -f "$file" |
  jq -s --arg from "$placeholder" --arg to "$PROJECT" '
[.[] | if .kind == "List" then .items[] else . end
  | if .metadata.namespace != $from then error("\(.kind) \(.metadata.name) is not for \($from)") else . end]
| if [.[] | del(.metadata.namespace, .spec.owner) | .. | strings | select(contains($from))] != [] then
    error("\($from) stands in a field that starter.sh does not know") else . end
| map(.metadata.namespace = $to | if .kind == "GitProvider" then .spec.owner = $to else . end)
| {apiVersion: "v1", kind: "List", items: .}' >"$WORK/objects.json"

export PROJECT PROJECT_UID
if [[ -n $url ]]; then
  "$here/project-catalog.sh" "$WORK/objects.json" "$url"
  log "Done: project $PROJECT has its catalog"
  exit 0
fi
seed=$here/seed
[[ -x $seed ]] || seed=$here/seed.sh
STARTER=true PROJECTS=$PROJECT CATALOG=$WORK/objects.json "$seed"
