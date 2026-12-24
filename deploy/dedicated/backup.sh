#!/usr/bin/env bash
# Back up an install of thopus (#615; docs/operate/backup.md):
# what restore.sh needs to bring the install back on a new cluster.
#
#   deploy/dedicated/backup.sh --to DIR [--namespace NS] [--gitea-namespace NS] [--context CTX]
#                              [--no-gitea]
#
# DIR, which must be empty or not exist, gets:
#   gitea-dump.tar.gz     `gitea dump` of the chart's Gitea, from its running pod:
#                         repositories, issues, pull requests, packages, images,
#                         attachments and the database. Left out when Gitea isn't
#                         in the cluster (gitea.enabled false): a Git host outside
#                         backs itself up. When a GitProvider points at the
#                         chart's Gitea and it isn't in --gitea-namespace, the
#                         backup fails before it writes anything; --no-gitea says
#                         that you back that Gitea up yourself.
#   matrix-data.tar.gz    the volume of the chart's chat homeserver, if it runs:
#                         accounts, rooms and media. The homeserver stops while it
#                         is copied, and starts again whatever comes of the copy.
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
# It runs while Tasks run. Needs kubectl and jq, and runs with bash 3.2,
# macOS's own, or later.
set -euo pipefail

PROG=backup.sh
# shellcheck source=deploy/dedicated/lib.sh
. "$(dirname "$0")/lib.sh"

usage() { sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0"; }

TO="" NO_GITEA=""
# How long to wait for a pod.
WAIT=${THOPUS_BACKUP_WAIT:-600}
while [ $# -gt 0 ]; do
  case $1 in
    --to) TO=${2:-}; shift 2 ;;
    --namespace) NAMESPACE=${2:-}; shift 2 ;;
    --gitea-namespace) GITEA_NAMESPACE=${2:-}; shift 2 ;;
    --context) CONTEXT=${2:-}; shift 2 ;;
    --no-gitea) NO_GITEA=1; shift ;;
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

# What there is to back up, before anything is written.
plurals=$(k get crd -o json |
  jq -r --arg g "$GROUP" '.items[] | select(.spec.group == $g) | .spec.names.plural' | sort)
[ -n "$plurals" ] || die "no $GROUP CRDs on this cluster: is thopus installed here?"
find_matrix

# The namespaces of the chart's Gitea that the GitProviders point at: its
# Service is gitea, so its address is gitea.NAMESPACE.svc.
gitea=none
if [ -z "$NO_GITEA" ]; then
  if k -n "$GITEA_NAMESPACE" get deployment gitea -o name >/dev/null 2>&1; then gitea=gitea-dump.tar.gz; fi
  pointed=$(k get "gitproviders.$GROUP" --all-namespaces -o json |
    jq -r '[.items[].spec.url // "" | capture("^https?://gitea\\.(?<ns>[a-z0-9-]+)\\.svc([.:/]|$)") | .ns] | unique | join(" ")')
  if [ -n "$pointed" ] && { [ $gitea = none ] || [[ " $pointed " != *" $GITEA_NAMESPACE "* ]]; }; then
    die "the GitProviders use the chart's Gitea in namespace ${pointed// /, }, and the backup looked in $GITEA_NAMESPACE: its repositories would not be saved. Give --gitea-namespace ${pointed%% *}, or --no-gitea if you back that Gitea up yourself; nothing was written"
  fi
fi

mkdir -p "$TO"
work=$(mktemp -d)
MATRIX_STOPPED=""
# The homeserver comes back whatever ends the run.
cleanup() {
  local rc=$?
  rm -rf "$work"
  if [ -n "$MATRIX_STOPPED" ]; then
    k -n "$NAMESPACE" delete pod matrix-backup --ignore-not-found --wait=true >/dev/null || true
    if ! matrix_up; then
      printf '%s: %s\n' "$PROG" "the chat homeserver is still stopped; run: kubectl -n $NAMESPACE scale statefulset $MATRIX --replicas=1" >&2
      [ "$rc" != 0 ] || rc=1
    fi
  fi
  exit "$rc"
}
trap cleanup EXIT

# 1. Gitea, while it runs: gitea dump reads the database through Gitea's own
# connection, SQLite or a server.
if [ $gitea != none ]; then
  log "Dumping Gitea in namespace $GITEA_NAMESPACE"
  k -n "$GITEA_NAMESPACE" exec deploy/gitea -c gitea -- \
    gitea --config "$GITEA_APP_INI" "${GITEA_DUMP_ARGS[@]}" >"$work/gitea-dump.tar.gz"
  [ -s "$work/gitea-dump.tar.gz" ] || die "gitea dump wrote nothing"
  mv "$work/gitea-dump.tar.gz" "$TO/gitea-dump.tar.gz"
elif [ -n "$NO_GITEA" ]; then
  log "No Gitea is saved, as --no-gitea says"
else
  log "No Gitea in namespace $GITEA_NAMESPACE: the Git host is outside the cluster and is backed up there"
fi

# The chat homeserver, stopped while its volume is copied.
matrix=none
if [ -n "$MATRIX" ]; then
  log "Copying the chat homeserver $NAMESPACE/$MATRIX, which stops meanwhile"
  MATRIX_STOPPED=1
  matrix_down
  matrix_pod matrix-backup
  k -n "$NAMESPACE" exec matrix-backup -c files -- sh -c "$MATRIX_SAVE_SCRIPT" matrix-save "$MATRIX_DATA" \
    >"$work/matrix-data.tar.gz"
  gzip -t "$work/matrix-data.tar.gz" || die "the copy of the chat homeserver was cut short"
  mv "$work/matrix-data.tar.gz" "$TO/matrix-data.tar.gz"
  matrix=matrix-data.tar.gz
  k -n "$NAMESPACE" delete pod matrix-backup --wait=true >/dev/null
  matrix_up
  MATRIX_STOPPED=""
fi

# 2. Every factory.thopus.io object, spec and status.
lists=()
for plural in $plurals; do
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
namespaces=$(jq -r '.items[].metadata.namespace' "$TO/objects.json" | sort -u)
for ns in $namespaces; do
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
for ns in $(printf '%s\n' "$NAMESPACE" "$GITEA_NAMESPACE" $namespaces | sort -u); do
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
  echo "matrix: $matrix"
  if [ -n "$MATRIX" ]; then echo "matrix-server: $(matrix_env TUWUNEL_SERVER_NAME)"; fi
  echo "objects: $objects"
} >"$TO/backup.txt"

log "Backed up $objects objects in $(wc -w <<<"$namespaces" | tr -d ' ') namespaces, Gitea: $gitea, chat homeserver: $matrix, to $TO"
log "No Secret's data is in it: bring back the ones in $TO/secrets-named.tsv before restore.sh"
