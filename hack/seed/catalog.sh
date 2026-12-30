#!/usr/bin/env bash
# Applies FILE, the chart's GitProviders, catalog and Agents (ConfigMap
# thopus-catalog), with server-side apply as field manager thopus-chart:
# a new object is created, one already there changes in place and keeps its UID
# and every field the chart doesn't set (an Agent's env a person added). The
# first apply takes over the objects an older chart made as Helm hooks. The
# seed runs it last; test/chart runs it against envtest.
#
# A field of spec that a person chose in the UI, so that field manager
# thopus-ui holds it, stays: it is left out of what is applied, and the rest
# of the object follows the release (docs/design.md, "What a person chose
# survives an upgrade"). Fields that only mean something together stay
# together, whoever set the others, and a missing one stays missing: a Git
# host's address and its credential, so the release's token never goes to an
# address a person set; what a TestEnvironment runs on; a template's address and
# ref; an Agent's harness and model.
#
#   catalog.sh FILE
set -euo pipefail

file=${1:?usage: catalog.sh FILE}
log() { printf '%s seed: %s\n' "$(date -u +%H:%M:%S)" "$*"; }
# YAML, or the JSON that starter.sh makes of it.
if ! grep -Eq '^ *"?kind"?:' "$file"; then
  log "$file holds no objects; nothing to apply"
  exit 0
fi

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# The file as a JSON list. Nothing is created.
kubectl create --dry-run=client --validate=false -o json -f "$file" |
  jq -s '[.[] | if .kind == "List" then .items[] else . end]' >"$WORK/chart.json"

# fieldsV1 names a field f:<name>, an entry of a list by its keys k:{...} and one
# of a set by its value v:...; a field held whole is {}, and "." is the entry
# or the object itself.
# shellcheck disable=SC2016 # jq's variables, not the shell's
merge='
def id: "\(.kind) \(.metadata.name) in \(.metadata.namespace)";
def without($held):
  reduce ($held | keys_unsorted[]) as $k (.;
    if type == "object" and ($k | startswith("f:")) and has($k[2:]) then
      $k[2:] as $name
      | if $held[$k] == {} then del(.[$name])
        else .[$name] as $was | .[$name] |= without($held[$k])
          | if .[$name] != $was and (.[$name] == {} or .[$name] == []) then del(.[$name]) else . end
        end
    elif type == "array" and ($k | startswith("k:")) then
      ($k[2:] | fromjson) as $key
      | map(if contains($key)
          then (without($held[$k]) + $key) | if . == $key then empty else . end
          else . end)
    elif type == "array" and ($k | startswith("v:")) then
      ($k[2:] | fromjson) as $value | map(select(. != $value))
    else . end);
# Once thopus-ui holds one of "chosen", every field of "together" stays as it is.
def groups:
  if .kind == "GitProvider" then
    {chosen: ["provider", "url", "owner", "credentialsSecretRef"],
     together: ["provider", "url", "owner", "credentialsSecretRef", "ci", "packages"]}
  elif .kind == "TestEnvironment" then
    {chosen: ["aws", "deviceFarm"], together: ["local", "aws", "deviceFarm", "ci"]}
  elif .kind == "Agent" then
    {chosen: ["harness", "model", "upstream"], together: ["harness", "model", "upstream", "approach"]}
  else {chosen: ["template"], together: ["template"]} end;
([$get[] | if .kind == "List" then .items[] else . end | {key: id, value: .}] | from_entries) as $live
| [.[]
  | id as $id | $live[$id] as $now | . as $chart
  | if $now == null then {object: ., kept: []}
    else
      [$now.metadata.managedFields[]?
        | select(.manager == "thopus-ui" and (.subresource // "") == "")
        | .fieldsV1["f:spec"] // empty] as $held
      | reduce $held[] as $fields (.; .spec |= without($fields))
      | groups as $group
      | if any($held[] | keys_unsorted[]; .[2:] | IN($group.chosen[])) then
          reduce $group.together[] as $f (.;
            if $now.spec[$f] == null then del(.spec[$f]) else .spec[$f] = $now.spec[$f] end)
        else . end
      # Whoever writes the object after it was read makes this apply fail, so a
      # choice made in between is read again and not overwritten.
      | .metadata.resourceVersion = $now.metadata.resourceVersion
      | {object: ., kept: (.spec as $spec | [$chart.spec | to_entries[] | select($spec[.key] != .value) | .key])}
    end
  | .id = $id]'

for try in 1 2 3 4 5; do
  kubectl get --ignore-not-found --show-managed-fields -o json -f "$file" >"$WORK/get.json"
  jq --slurpfile get "$WORK/get.json" "$merge" "$WORK/chart.json" >"$WORK/merged.json"
  jq '{apiVersion: "v1", kind: "List", items: [.[].object]}' "$WORK/merged.json" >"$WORK/apply.json"
  if kubectl apply --server-side --force-conflicts --field-manager=thopus-chart -f "$WORK/apply.json" 2>"$WORK/err"; then
    cat "$WORK/err" >&2
    jq -r '.[] | select(.kept != []) | "    kept as set in the UI: \(.id): \(.kept | join(", "))"' "$WORK/merged.json"
    exit 0
  fi
  cat "$WORK/err" >&2
  # Any other failure is one that trying again doesn't change.
  if [[ $try == 5 ]] || ! grep -q 'the object has been modified' "$WORK/err"; then
    exit 1
  fi
  log "An object changed while the catalog was applied; trying again"
  sleep 1
done
