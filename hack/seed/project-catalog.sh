#!/usr/bin/env bash
# Applies FILE, the chart's catalog for the projects of catalog.projects
# (ConfigMap thopus-project-catalog), as catalog.sh does, except that it
#   - leaves an entry alone that somebody else made: one of the same kind and
#     name without the label app.kubernetes.io/managed-by=thopus-chart;
#   - applies nothing and fails when URL, where the templates are, lacks a tag
#     an entry is pinned to, so an upgrade keeps the pins that work. A URL it
#     can't read (a private one: only the operator has the GitProvider's
#     token) is not checked, and it says so.
#
# With STARTER_WHY (starter.sh) that file gets a word for the second.
#
#   project-catalog.sh FILE URL
set -euo pipefail

file=${1:?usage: project-catalog.sh FILE URL}
url=${2:?usage: project-catalog.sh FILE URL}
log() { printf '%s catalog: %s\n' "$(date -u +%H:%M:%S)" "$*"; }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# The file as a JSON list. Nothing is created.
kubectl create --dry-run=client --validate=false -o json -f "$file" |
  jq -s '[.[] | if .kind == "List" then .items[] else . end]' >"$WORK/chart.json"

if tags=$(GIT_TERMINAL_PROMPT=0 timeout 60 git ls-remote --tags "$url" 2>"$WORK/err"); then
  missing=$(jq -r '.[].spec.template.ref // empty' "$WORK/chart.json" | sort -u |
    awk 'NR == FNR { sub("^refs/tags/", "", $2); has[$2] = 1; next } !($0 in has) { print "    " $0 }' <(printf '%s\n' "$tags") -)
  if [[ -n $missing ]]; then
    if [[ -n ${STARTER_WHY:-} ]]; then printf templates-missing >"$STARTER_WHY" || true; fi
    log "ERROR: $url lacks these tags, so the catalog stays as it was:" >&2
    printf '%s\n' "$missing" >&2
    log "Push this release's templates there with push-templates, then run helm upgrade again (docs/guides/github.md, The catalog)" >&2
    exit 1
  fi
else
  log "Can't read $url from here, so its tags are not checked: $(tail -n1 "$WORK/err")"
fi

kubectl get --ignore-not-found -o json -f "$file" >"$WORK/get.json"
jq -s '[.[] | if .kind == "List" then .items[] else . end
  | select(.metadata.labels["app.kubernetes.io/managed-by"] != "thopus-chart")
  | "\(.kind) \(.metadata.name) in \(.metadata.namespace)"]' "$WORK/get.json" >"$WORK/own.json"
jq -r '.[] | "    left alone, not the chart'"'"'s: \(.)"' "$WORK/own.json"
jq --slurpfile own "$WORK/own.json" '{apiVersion: "v1", kind: "List", items: [.[]
  | select("\(.kind) \(.metadata.name) in \(.metadata.namespace)" | IN($own[0][]) | not)]}' \
  "$WORK/chart.json" >"$WORK/apply.json"
if [[ $(jq '.items | length' "$WORK/apply.json") == 0 ]]; then
  log "Nothing to apply"
  exit 0
fi
kubectl apply --server-side --force-conflicts --field-manager=thopus-chart -f "$WORK/apply.json"
