#!/usr/bin/env bash
# Back up an install of thopus (#615; docs/getting-started/operations.md,
# "Backup and restore"): what restore.sh needs to bring the install back on a
# new cluster.
#
#   deploy/dedicated/backup.sh --to DIR [--namespace NS] [--gitea-namespace NS] [--context CTX]
#
# DIR, which must be empty or not exist, gets:
#   gitea-dump.tar.gz     `gitea dump` of the chart's Gitea, from its running pod:
#                         repositories, issues, pull requests, packages, images,
#                         attachments and the database. Left out when Gitea isn't
#                         in the cluster (gitea.enabled false): a Git host outside
#                         backs itself up.
#   objects.json          every factory.thopus.io object, spec and status, without
#                         uid, resourceVersion and ownerReferences (the operator
#                         sets those again) or what else the API server sets.
#   namespaces.json       the namespaces the objects live in, with their labels.
#   secrets-named.tsv     each Secret the objects name: namespace/name, and which
#                         object names it where.
#   secrets-present.tsv   the Secrets in the install's namespaces at the backup:
#                         namespace/name and type.
#   backup.txt            when, from which context and release.
#
# No Secret's data is ever read or written: the Secrets are listed by name, and
# come back from where they came from. The Gitea tokens come back with Gitea's
# database. Where a backup is copied to, and when one runs, is whoever runs it.
#
# It runs while Tasks run. It refuses an install that runs the chart's chat
# homeserver, by name, until a step adds it. Needs kubectl and jq.
set -euo pipefail

PROG=backup.sh
# shellcheck source=deploy/dedicated/lib.sh
. "$(dirname "$0")/lib.sh"

usage() { sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0"; }

TO=""
while [ $# -gt 0 ]; do
  case $1 in
    --to) TO=${2:-}; shift 2 ;;
    --namespace) NAMESPACE=${2:-}; shift 2 ;;
    --gitea-namespace) GITEA_NAMESPACE=${2:-}; shift 2 ;;
    --context) CONTEXT=${2:-}; shift 2 ;;
    -h | --help) usage; exit 0 ;;
    *) die "unknown argument $1 (see --help)" ;;
  esac
done
[ -n "$TO" ] || die "--to DIR is required (see --help)"
need kubectl jq
if [ -e "$TO" ] && [ -n "$(ls -A "$TO")" ]; then
  die "$TO is not empty; a backup goes into a directory of its own"
fi

log "Backing up the install on context $(k config current-context), release namespace $NAMESPACE"
refuse_homeserver
mkdir -p "$TO"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 1. Gitea, while it runs: gitea dump reads the database through Gitea's own
# connection, SQLite or a server.
gitea=none
if k -n "$GITEA_NAMESPACE" get deployment gitea -o name >/dev/null 2>&1; then
  log "Dumping Gitea in namespace $GITEA_NAMESPACE"
  k -n "$GITEA_NAMESPACE" exec deploy/gitea -c gitea -- \
    gitea --config "$GITEA_APP_INI" "${GITEA_DUMP_ARGS[@]}" >"$work/gitea-dump.tar.gz"
  [ -s "$work/gitea-dump.tar.gz" ] || die "gitea dump wrote nothing"
  mv "$work/gitea-dump.tar.gz" "$TO/gitea-dump.tar.gz"
  gitea=gitea-dump.tar.gz
else
  log "No Gitea in namespace $GITEA_NAMESPACE: the Git host is outside the cluster and is backed up there"
fi

# 2. Every factory.thopus.io object, spec and status.
mapfile -t plurals < <(k get crd -o json |
  jq -r --arg g "$GROUP" '.items[] | select(.spec.group == $g) | .spec.names.plural' | sort)
[ ${#plurals[@]} -gt 0 ] || die "no $GROUP CRDs on this cluster: is thopus installed here?"
lists=()
for plural in "${plurals[@]}"; do
  k get "$plural.$GROUP" --all-namespaces -o json >"$work/$plural.json"
  lists+=("$work/$plural.json")
done
# What the API server sets, and the ownerReferences the operator sets again;
# an object on its way out is left out.
jq -s '{apiVersion: "v1", kind: "List", items: [
    .[].items[] | select(.metadata.deletionTimestamp == null)
    | del(.metadata.uid, .metadata.resourceVersion, .metadata.ownerReferences, .metadata.managedFields,
          .metadata.creationTimestamp, .metadata.generation, .metadata.selfLink,
          .metadata.annotations["kubectl.kubernetes.io/last-applied-configuration"])
    | if .metadata.annotations == {} then del(.metadata.annotations) else . end
  ] | sort_by(.kind, .metadata.namespace, .metadata.name)}' \
  "${lists[@]}" >"$work/objects.json"
mv "$work/objects.json" "$TO/objects.json"
objects=$(jq '.items | length' "$TO/objects.json")

# 3. Their namespaces, with labels and annotations, for a cluster that lacks one.
mapfile -t namespaces < <(jq -r '.items[].metadata.namespace' "$TO/objects.json" | sort -u)
for ns in "${namespaces[@]}"; do
  k get namespace "$ns" -o json
done | jq -s '{apiVersion: "v1", kind: "List", items: [.[] | {apiVersion: "v1", kind: "Namespace",
    metadata: {name: .metadata.name,
      labels: ((.metadata.labels // {}) | del(."kubernetes.io/metadata.name")),
      annotations: ((.metadata.annotations // {})
        | with_entries(select(.key | startswith("kubectl.kubernetes.io/") | not)))}}]}' >"$TO/namespaces.json"

# 4. The Secrets, by name only: those the objects name (a key ending in
# "secret" or "secretName", or the name of a ...SecretRef), and those in the
# install's namespaces, from kubectl's table, which carries no data.
jq -r '.items[] as $o | ($o.spec // {}) | paths(type == "string") as $p
  | select(($p[-1] | tostring | test("secret(name)?$"; "i"))
      or ($p[-1] == "name" and ($p | length) > 1 and ($p[-2] | tostring | test("secret"; "i"))))
  | "\($o.metadata.namespace)/\(getpath($p))\t\($o.kind)/\($o.metadata.name) spec.\($p | map(tostring) | join("."))"' \
  "$TO/objects.json" | sort -u >"$TO/secrets-named.tsv"
for ns in $(printf '%s\n' "$NAMESPACE" "$GITEA_NAMESPACE" "${namespaces[@]}" | sort -u); do
  # A namespace that isn't there (no Gitea in the cluster) has none.
  table=$(k -n "$ns" get secrets --no-headers 2>/dev/null || true)
  awk -v ns="$ns" 'NF && $2 != "kubernetes.io/service-account-token" && $2 != "helm.sh/release.v1" {
    print ns "/" $1 "\t" $2 }' <<<"$table"
done >"$TO/secrets-present.tsv"

release=$(k -n "$NAMESPACE" get deployment -l control-plane=controller-manager \
  -o jsonpath='{.items[0].metadata.labels.helm\.sh/chart}' 2>/dev/null || true)
{
  echo "thopus backup"
  echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "context: $(k config current-context)"
  echo "release: ${release:-unknown}"
  echo "gitea: $gitea"
  echo "objects: $objects"
} >"$TO/backup.txt"

log "Backed up $objects objects in ${#namespaces[@]} namespaces, Gitea: $gitea, to $TO"
log "No Secret's data is in it: bring back the ones in $TO/secrets-named.tsv before restore.sh"
