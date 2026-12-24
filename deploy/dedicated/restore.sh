#!/usr/bin/env bash
# Restore a backup of thopus onto a new install (#615; docs/operate/backup.md).
#
#   deploy/dedicated/restore.sh --from DIR [--namespace NS] [--gitea-namespace NS] [--context CTX]
#                               [--force] [--gitea-db-loaded]
#
# DIR is what backup.sh wrote. The cluster is a new one with the same release
# installed (deploy/dedicated/install.sh once it is in, #612; until then the
# chart as docs/getting-started.md installs it), its Secrets made again. In
# order, each step safe to run again:
#   1. Refuse what it can't restore, before it changes anything: a kind it has
#      no place for, a chat homeserver this install can't take, an install that
#      already holds Units (unless --force, for a run again after a failed one).
#   2. Scale the operator to zero, so it sees no object until its status is
#      back: a Unit without its status would be scaffolded a second time. The
#      replicas it had are kept in an annotation, factory.thopus.io/restore-replicas.
#   3. With a Gitea dump: stop Gitea, load the dump onto its volume from a pod
#      of Gitea's image, start it, and run the seed again, which replaces the
#      new install's tokens that the restored database no longer knows, and
#      restart the shared CI runners, which register with one of them. With a
#      database server (gitea.database), it stops after loading the files: load
#      gitea-db.sql from the dump into the empty database, then run it again
#      with --gitea-db-loaded.
#      With a copy of the chat homeserver: stop the homeserver, load the copy
#      onto its volume, which keeps what it had until the load is done, give the
#      bot the password this install's Secret holds, start it, and run the
#      accounts Job again, which makes the bot's tokens again.
#   4. Make the namespaces the backup has and the cluster lacks.
#   5. Apply the objects, parents first (Project; the catalog, Agents and
#      GitProviders; Problems; Units; Crews, Sessions, Benchmarks and Scorers;
#      Tasks), each followed by its status through the status subresource.
#   6. Scale the operator back. It sets the ownerReferences again; a Unit
#      restored with its status is not scaffolded again; a Task whose sandbox
#      is gone runs its round again.
# It names each Secret the objects name and the cluster lacks: a GitProvider
# or an Agent waits for its Secret, and the restore goes on without it. The
# token a project shares (--shared-secret, the chart's agents.credentialsSecret)
# is looked for in the operator's namespace, where the model proxy reads it.
#
# Needs kubectl and jq, and runs with bash 3.2, macOS's own, or later.
set -euo pipefail

PROG=restore.sh
# shellcheck source=deploy/dedicated/lib.sh
. "$(dirname "$0")/lib.sh"

usage() { sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0"; }

FROM="" FORCE="" DB_LOADED=""
# How long to wait for a pod or a Job.
WAIT=${THOPUS_RESTORE_WAIT:-600}
# The annotation that keeps the operator's replicas while it is scaled down.
REPLICAS_ANNOTATION=factory.thopus.io/restore-replicas
while [ $# -gt 0 ]; do
  case $1 in
    --from) FROM=${2:-}; shift 2 ;;
    --namespace) NAMESPACE=${2:-}; shift 2 ;;
    --gitea-namespace) GITEA_NAMESPACE=${2:-}; shift 2 ;;
    --context) CONTEXT=${2:-}; shift 2 ;;
    --force) FORCE=1; shift ;;
    --gitea-db-loaded) DB_LOADED=1; shift ;;
    -h | --help) usage; exit 0 ;;
    *) die "unknown argument $1 (see --help)" ;;
  esac
done
[ -n "$FROM" ] || die "--from DIR is required (see --help)"
need kubectl jq
[ -f "$FROM/objects.json" ] && [ -f "$FROM/backup.txt" ] || die "$FROM is not a backup of backup.sh: no objects.json and backup.txt"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 1. What can't be restored, before anything changes.
unknown=$(jq -r --argjson ranks "$KIND_RANKS" '[.items[].kind | select($ranks[.] == null)] | unique | join(", ")' "$FROM/objects.json")
[ -z "$unknown" ] || die "the backup holds kinds restore.sh has no place for: $unknown; use the restore.sh of the release that made it"
log "Restoring $FROM ($(sed -n 's/^date: //p' "$FROM/backup.txt"), $(sed -n 's/^release: //p' "$FROM/backup.txt")) onto context $(k config current-context)"
[ ! -f "$FROM/matrix-data.tar.gz" ] || gzip -t "$FROM/matrix-data.tar.gz" || die "$FROM/matrix-data.tar.gz is damaged; nothing was changed"
find_matrix
accounts=""
if [ -f "$FROM/matrix-data.tar.gz" ]; then
  [ -n "$MATRIX" ] || die "the backup holds a chat homeserver and none runs in namespace $NAMESPACE; install with chat.homeserver.enabled; nothing was changed"
  server=$(sed -n 's/^matrix-server: //p' "$FROM/backup.txt")
  if [ "$(matrix_env TUWUNEL_SERVER_NAME)" != "$server" ]; then
    die "the backup's chat homeserver is $server and this install's is $(matrix_env TUWUNEL_SERVER_NAME); install with chat.homeserver.serverName $server on an empty volume; nothing was changed"
  fi
  accounts=$(k -n "$NAMESPACE" get job "$MATRIX-accounts" -o json) ||
    die "no Job $NAMESPACE/$MATRIX-accounts, which makes the bot's tokens; run helm upgrade with this release's chart; nothing was changed"
elif [ -n "$MATRIX" ]; then
  log "The backup holds no chat homeserver: $NAMESPACE/$MATRIX is left as it is"
fi
if [ -z "$FORCE" ] && [ -n "$(k get "units.$GROUP" --all-namespaces -o name)" ]; then
  die "this cluster already holds Units: a restore goes onto a new install; --force runs it again after a failed run"
fi

# The operator's Deployment.
manager=$(k -n "$NAMESPACE" get deployment -l control-plane=controller-manager -o name)
[ -n "$manager" ] || die "no operator Deployment (label control-plane=controller-manager) in namespace $NAMESPACE; install the release first"

# 2. The operator down, its replicas kept on its Deployment for a run again.
replicas=$(k -n "$NAMESPACE" get "$manager" -o jsonpath="{.metadata.annotations.factory\.thopus\.io/restore-replicas}")
if [ -z "$replicas" ]; then
  replicas=$(k -n "$NAMESPACE" get "$manager" -o jsonpath='{.spec.replicas}')
  k -n "$NAMESPACE" annotate "$manager" "$REPLICAS_ANNOTATION=${replicas:-1}" --overwrite >/dev/null
fi
log "Scaling the operator ($manager) to zero; it comes back with ${replicas:-1} replicas"
k -n "$NAMESPACE" scale "$manager" --replicas=0 >/dev/null
wait_gone "$NAMESPACE" -l control-plane=controller-manager

# rerun_job NEW: the Job on stdin as a new one named NEW, without what its
# controller set.
rerun_job() {
  jq --arg name "$1" '{apiVersion: "batch/v1", kind: "Job",
      metadata: {name: $name, labels: (.metadata.labels // {}
        | del(."controller-uid", ."batch.kubernetes.io/controller-uid", ."job-name", ."batch.kubernetes.io/job-name"))},
      spec: (.spec | del(.selector, .manualSelector)
        | .template.metadata.labels |= ((. // {}) | del(."controller-uid", ."batch.kubernetes.io/controller-uid",
            ."job-name", ."batch.kubernetes.io/job-name")))}'
}

# 3. Gitea.
restore_gitea() {
  local claim image pod=gitea-restore out job seed
  claim=$(k -n "$GITEA_NAMESPACE" get deployment gitea \
    -o jsonpath='{.spec.template.spec.volumes[?(@.name=="data")].persistentVolumeClaim.claimName}')
  image=$(k -n "$GITEA_NAMESPACE" get deployment gitea \
    -o jsonpath='{.spec.template.spec.containers[?(@.name=="gitea")].image}')
  [ -n "$claim" ] && [ -n "$image" ] || die "Deployment $GITEA_NAMESPACE/gitea has no data volume or gitea container"
  log "Stopping Gitea to load the dump onto its volume $claim"
  k -n "$GITEA_NAMESPACE" scale deployment gitea --replicas=0 >/dev/null
  wait_gone "$GITEA_NAMESPACE" -l app.kubernetes.io/name=gitea
  k -n "$GITEA_NAMESPACE" delete pod "$pod" --ignore-not-found --wait=true >/dev/null
  jq -n --arg name "$pod" --arg image "$image" --arg claim "$claim" --arg work "$GITEA_WORK" '{
    apiVersion: "v1", kind: "Pod",
    metadata: {name: $name, labels: {"app.kubernetes.io/name": "gitea-restore"}},
    spec: {restartPolicy: "Never", automountServiceAccountToken: false,
      securityContext: {runAsUser: 1000, runAsGroup: 1000, fsGroup: 1000, runAsNonRoot: true,
        seccompProfile: {type: "RuntimeDefault"}},
      containers: [{name: "load", image: $image, command: ["sleep", "3600"],
        securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: ["ALL"]}},
        volumeMounts: [{name: "data", mountPath: $work}]}],
      volumes: [{name: "data", persistentVolumeClaim: {claimName: $claim}}]}}' |
    k -n "$GITEA_NAMESPACE" apply -f - >/dev/null
  k -n "$GITEA_NAMESPACE" wait --for=condition=Ready "pod/$pod" --timeout="${WAIT}s" >/dev/null
  out=$(k -n "$GITEA_NAMESPACE" exec -i "$pod" -- sh -c "$GITEA_LOAD_SCRIPT" gitea-load "$GITEA_WORK" "$GITEA_APP_INI" \
    <"$FROM/gitea-dump.tar.gz")
  printf '%s\n' "$out" | sed 's/^/  /'
  k -n "$GITEA_NAMESPACE" delete pod "$pod" --wait=true >/dev/null
  if grep -q '^database ' <<<"$out" && [ -z "$DB_LOADED" ]; then
    log "Gitea's database is a server ($(sed -n 's/^database //p' <<<"$out")): its files are loaded, Gitea and the operator stay stopped."
    log "Load gitea-db.sql into the empty database (tar -xzf $FROM/gitea-dump.tar.gz gitea-db.sql; psql or mysql),"
    log "then run restore.sh again with --force --gitea-db-loaded."
    exit 3
  fi
  log "Starting Gitea on the restored data"
  k -n "$GITEA_NAMESPACE" scale deployment gitea --replicas=1 >/dev/null
  k -n "$GITEA_NAMESPACE" rollout status deployment gitea --timeout="${WAIT}s" >/dev/null
  k -n "$GITEA_NAMESPACE" exec deploy/gitea -c gitea -- gitea --config "$GITEA_APP_INI" admin regenerate hooks >/dev/null

  # The seed again, as the newest seed Job ran it: the project Secrets hold the
  # new install's tokens, which the restored database doesn't know.
  job=$(k -n "$GITEA_NAMESPACE" get jobs -l app.kubernetes.io/name=seed -o json |
    jq -c '.items | sort_by(.metadata.creationTimestamp) | last // empty')
  if [ -z "$job" ]; then
    log "No seed Job in $GITEA_NAMESPACE: make the project tokens again as the install made them"
    return
  fi
  seed=seed-restore-$(date +%s)
  rerun_job "$seed" <<<"$job" |
    k -n "$GITEA_NAMESPACE" create -f - >/dev/null
  log "Running the seed again as Job $GITEA_NAMESPACE/$seed"
  k -n "$GITEA_NAMESPACE" wait --for=condition=complete "job/$seed" --timeout="${WAIT}s" >/dev/null ||
    die "Job $GITEA_NAMESPACE/$seed did not complete; see kubectl -n $GITEA_NAMESPACE logs job/$seed, then run restore.sh again with --force"
  restart_runners
}

# restart_runners: the shared CI runners again, as the chart's runners.yaml makes
# them. They registered with the new install's Gitea, whose database is gone,
# and register when a pod starts, with the token the seed has just stored. A
# restart that fails stops nothing: the operator still has to come back.
restart_runners() {
  local runners runner
  runners=$(k -n "$GITEA_NAMESPACE" get deployments -o json |
    jq -r '.items[] | select(.spec.template.metadata.labels["app.kubernetes.io/component"] == "ci-runner") | .metadata.name') ||
    runners=""
  if [ -z "$runners" ]; then
    log "No shared CI runner found in $GITEA_NAMESPACE to restart"
    return
  fi
  for runner in $runners; do
    if k -n "$GITEA_NAMESPACE" rollout restart "deployment/$runner" >/dev/null; then
      log "Restarted the CI runner $GITEA_NAMESPACE/$runner, which registers with the restored Gitea"
    else
      log "Could not restart the CI runner; run: kubectl -n $GITEA_NAMESPACE rollout restart deployment/$runner"
    fi
  done
}
if [ -f "$FROM/gitea-dump.tar.gz" ]; then
  k -n "$GITEA_NAMESPACE" get deployment gitea -o name >/dev/null 2>&1 ||
    die "the backup holds a Gitea dump and there is no Gitea in namespace $GITEA_NAMESPACE; install with gitea.enabled"
  restore_gitea
else
  log "The backup holds no Gitea dump: the Git host is outside the cluster"
fi

# restore_matrix: the chat homeserver's volume, and its accounts' Secrets.
restore_matrix() {
  local pod=matrix-restore bot ns name job out
  # account_env NAME: a setting of the accounts Job.
  account_env() {
    jq -r --arg n "$1" '[.spec.template.spec.containers[0].env[] | select(.name == $n) | .value // empty][0] // empty' <<<"$accounts"
  }
  bot=$(account_env BOT)
  log "Stopping the chat homeserver $NAMESPACE/$MATRIX to load its copy"
  matrix_down
  matrix_pod "$pod" reset
  out=$(k -n "$NAMESPACE" exec -i "$pod" -c files -- sh -c "$MATRIX_LOAD_SCRIPT" matrix-load "$MATRIX_DATA" \
    <"$FROM/matrix-data.tar.gz")
  printf '%s\n' "$out" | sed 's/^/  /'
  # The restored accounts have the old install's passwords, and the bot's
  # Secret this one's. The homeserver prints the password it sets, so its
  # output goes nowhere. It fails for a bot the copy doesn't have, which the
  # Job below makes; after any other failure the bot can't log in, and that Job
  # fails and stops the restore.
  k -n "$NAMESPACE" exec "$pod" -c files -- sh -c "$MATRIX_RESET_SCRIPT" matrix-reset "$bot" /work/reset.toml
  k -n "$NAMESPACE" exec "$pod" -c homeserver -- tuwunel --config /work/reset.toml --maintenance >/dev/null 2>&1 ||
    log "The chat homeserver did not set the password of its bot $bot; if the copy has no such account, it is made below"
  k -n "$NAMESPACE" delete pod "$pod" --wait=true >/dev/null
  log "Starting the chat homeserver on the restored data"
  matrix_up
  k -n "$NAMESPACE" rollout status statefulset "$MATRIX" --timeout="${WAIT}s" >/dev/null

  # What this install's empty homeserver gave out is worth nothing now: the
  # bot's tokens, which the Job makes again, and people's first passwords.
  for ns in $(account_env NAMESPACES); do
    k -n "$ns" delete secret "$(account_env TOKEN_SECRET)" --ignore-not-found >/dev/null
  done
  for name in $(account_env ACCOUNTS); do
    k -n "$NAMESPACE" delete secret "$(account_env ACCOUNT_PREFIX)$name" --ignore-not-found >/dev/null
  done
  job=$MATRIX-restore-$(date +%s)
  rerun_job "$job" <<<"$accounts" | k -n "$NAMESPACE" create -f - >/dev/null
  log "Making the bot's tokens again, as Job $NAMESPACE/$job"
  k -n "$NAMESPACE" wait --for=condition=complete "job/$job" --timeout="${WAIT}s" >/dev/null ||
    die "Job $NAMESPACE/$job did not complete; see kubectl -n $NAMESPACE logs job/$job, then run restore.sh again with --force"
}
if [ -f "$FROM/matrix-data.tar.gz" ]; then restore_matrix; fi

# 4. The namespaces the cluster lacks.
jq -c '.items[]' "$FROM/namespaces.json" | while read -r ns; do
  name=$(jq -r .metadata.name <<<"$ns")
  if ! k get namespace "$name" -o name >/dev/null 2>&1; then
    log "Making namespace $name"
    k create -f - <<<"$ns" >/dev/null
  fi
done

# 5. The objects, parents first, each with its status.
count=0
jq -c --argjson ranks "$KIND_RANKS" \
  '.items | sort_by($ranks[.kind], .metadata.namespace, .metadata.name) | .[]' "$FROM/objects.json" |
  while read -r obj; do
    kind=$(jq -r .kind <<<"$obj")
    ns=$(jq -r .metadata.namespace <<<"$obj")
    name=$(jq -r .metadata.name <<<"$obj")
    resource=$(tr '[:upper:]' '[:lower:]' <<<"$kind").$GROUP
    jq 'del(.status)' <<<"$obj" |
      k apply --server-side --force-conflicts --field-manager=thopus-restore -f - >/dev/null
    if jq -e '.status != null' <<<"$obj" >/dev/null; then
      jq -c '[{op: "add", path: "/status", value: .status}]' <<<"$obj" >"$work/status.json"
      k -n "$ns" patch "$resource" "$name" --subresource=status --type=json --patch-file="$work/status.json" >/dev/null
    fi
    count=$((count + 1))
    echo "$count $kind $ns/$name"
  done >"$work/applied"
log "Restored $(wc -l <"$work/applied" | tr -d ' ') objects with their status"

# The Secrets the objects name that the cluster lacks, by name; their data is
# never read. In a namespace labelled shared-secrets, an Agent that names a
# shared Secret is on the one in the operator's namespace (#685).
shared=" $(k -n "$NAMESPACE" get "$manager" -o json |
  jq -r '[.spec.template.spec.containers[].args[]? | select(startswith("--shared-secret=")) | sub("^--shared-secret="; "")] | join(" ")' || true) "
sharing=" $(jq -r '[.items[] | select(.metadata.labels["factory.thopus.io/shared-secrets"] == "true") | .metadata.name] | join(" ")' \
  "$FROM/namespaces.json") "
missing=()
asked=" "
while IFS=$'\t' read -r secret named; do
  [ -n "$secret" ] || continue
  if [[ $named == Agent/*" spec.credentialsSecretRef.name" && $shared == *" ${secret#*/} "* && $sharing == *" ${secret%%/*} "* ]]; then
    secret=$NAMESPACE/${secret#*/} named="the Agents, through the model proxy"
  fi
  if [[ $asked == *" $secret $named "* ]]; then continue; fi
  asked+="$secret $named "
  k -n "${secret%%/*}" get secret "${secret#*/}" --no-headers >/dev/null 2>&1 || missing+=("$secret ($named)")
done <"$FROM/secrets-named.tsv"

# 6. The operator back.
log "Scaling the operator back to ${replicas:-1} replicas"
k -n "$NAMESPACE" scale "$manager" --replicas="${replicas:-1}" >/dev/null
k -n "$NAMESPACE" annotate "$manager" "$REPLICAS_ANNOTATION-" >/dev/null
k -n "$NAMESPACE" rollout status "$manager" --timeout="${WAIT}s" >/dev/null

if [ ${#missing[@]} -gt 0 ]; then
  log "These Secrets the objects name are missing; make them again, from where they came from:"
  printf '  %s\n' "${missing[@]}"
fi
log "Restored. Check: kubectl get units,tasks --all-namespaces"
