# What backup.sh and restore.sh share (#615, docs/plans/hosted-dedicated.md,
# decision 6). Sourced, never run.
#
# Settings, each also a flag of both scripts:
#   THOPUS_NAMESPACE        the release's namespace (default thopus-system)
#   THOPUS_GITEA_NAMESPACE  the chart's Gitea's namespace (default gitea)
#   THOPUS_CONTEXT          the kubeconfig context (default the current one)

GROUP=factory.thopus.io
NAMESPACE=${THOPUS_NAMESPACE:-thopus-system}
GITEA_NAMESPACE=${THOPUS_GITEA_NAMESPACE:-gitea}
CONTEXT=${THOPUS_CONTEXT:-}
# Where the chart's Gitea (the rootless image) keeps its work and its app.ini.
GITEA_WORK=/var/lib/gitea
GITEA_APP_INI=$GITEA_WORK/custom/conf/app.ini
# gitea dump's arguments: everything Gitea holds (repositories, issues,
# packages, images, attachments and the database as SQL in its own syntax), as
# a tar.gz on stdout, its log on stderr.
GITEA_DUMP_ARGS=(dump --type tar.gz --file - --quiet --tempdir /tmp)

# The order a restore applies the kinds in, parents first: a child names its
# parent in spec, and the operator sets its ownerReference once both exist.
# Project owns the catalog kinds and Agents; Problem owns Units and its plan
# Tasks; a Unit owns its Crews, Sessions and Tasks; a Benchmark and a Scorer
# own Tasks. A kind not listed here is refused, by name, before anything is
# changed: a new kind gets its place here (deploy/dedicated/backup_test.sh holds
# every kind in PROJECT to one).
KIND_RANKS='{
  "Project": 0,
  "GitProvider": 1, "Framework": 1, "Domain": 1, "Standard": 1, "Compute": 1,
  "Deployment": 1, "Connector": 1, "Bundle": 1, "Agent": 1, "DeployTarget": 1,
  "TestEnvironment": 1, "AlertSource": 1, "Chat": 1,
  "Problem": 2,
  "Unit": 3,
  "Crew": 4, "Session": 4, "Benchmark": 4, "Scorer": 4,
  "Task": 5
}'

log() { printf '%s: %s\n' "$PROG" "$*"; }
die() { printf '%s: %s\n' "$PROG" "$*" >&2; exit 1; }

# k ARGS...: kubectl on the chosen context.
k() { kubectl ${CONTEXT:+--context "$CONTEXT"} "$@"; }

need() {
  local tool
  for tool in "$@"; do
    command -v "$tool" >/dev/null 2>&1 || die "$tool is needed and is not on PATH"
  done
}

# wait_gone NS PODS...: wait until kubectl get pods PODS... finds none, WAIT
# seconds at most.
wait_gone() {
  local deadline=$((SECONDS + WAIT)) ns=$1
  shift
  while [ -n "$(k -n "$ns" get pods "$@" -o name)" ]; do
    [ $SECONDS -lt "$deadline" ] || die "pods $* in $ns still there after ${WAIT}s"
    sleep 2
  done
}

# find_matrix: MATRIX is the StatefulSet of the chart's Matrix homeserver
# (chat.homeserver), empty when none runs here, and MATRIX_JSON is its object,
# which names Secrets and holds none of their data. A homeserver outside the
# cluster is backed up there.
MATRIX="" MATRIX_JSON=""
find_matrix() {
  local all
  all=$(k -n "$NAMESPACE" get statefulsets -o json |
    jq -c '[.items[] | select((.metadata.labels["app.kubernetes.io/name"] // "") | endswith("-matrix"))]')
  case $(jq length <<<"$all") in
    0) return 0 ;;
    1) MATRIX_JSON=$(jq -c '.[0]' <<<"$all"); MATRIX=$(jq -r .metadata.name <<<"$MATRIX_JSON") ;;
    *) die "namespace $NAMESPACE runs more than one chat homeserver: $(jq -r '[.[].metadata.name] | join(", ")' <<<"$all")" ;;
  esac
}

# matrix_env NAME: a setting of the homeserver's container.
matrix_env() {
  jq -r --arg n "$1" '[.spec.template.spec.containers[] | select(.name == "homeserver") | .env[]? | select(.name == $n) | .value // empty][0] // empty' <<<"$MATRIX_JSON"
}

# matrix_down, matrix_up: the homeserver stopped, and as it was. Its replicas
# are kept in an annotation, so a run after one that was killed knows them.
MATRIX_REPLICAS_ANNOTATION=factory.thopus.io/matrix-replicas
matrix_down() {
  local kept
  kept=$(jq -r --arg a "$MATRIX_REPLICAS_ANNOTATION" '.metadata.annotations[$a] // empty' <<<"$MATRIX_JSON")
  if [ -z "$kept" ]; then
    k -n "$NAMESPACE" annotate statefulset "$MATRIX" \
      "$MATRIX_REPLICAS_ANNOTATION=$(jq -r '.spec.replicas // 1' <<<"$MATRIX_JSON")" --overwrite >/dev/null
  fi
  k -n "$NAMESPACE" scale statefulset "$MATRIX" --replicas=0 >/dev/null
  # By name: the accounts Job's pods carry the homeserver's labels.
  wait_gone "$NAMESPACE" "$MATRIX-0" --ignore-not-found
}
matrix_up() {
  local replicas
  replicas=$(jq -r --arg a "$MATRIX_REPLICAS_ANNOTATION" '.metadata.annotations[$a] // .spec.replicas // 1' <<<"$MATRIX_JSON")
  k -n "$NAMESPACE" scale statefulset "$MATRIX" --replicas="$replicas" >/dev/null &&
    k -n "$NAMESPACE" annotate statefulset "$MATRIX" "$MATRIX_REPLICAS_ANNOTATION-" >/dev/null
}

# matrix_pod NAME [reset]: a pod on the stopped homeserver's volume, ready.
# Its container files runs the chart's kubectl image, which has a shell; the
# homeserver's own has none. With reset it also has the homeserver's image,
# idle on a database of its own in /tmp, for restore.sh to run its commands
# in, and files gets the bot's password from its Secret, which no one reads.
matrix_pod() {
  k -n "$NAMESPACE" delete pod "$1" --ignore-not-found --wait=true >/dev/null
  jq --arg name "$1" --arg reset "${2:-}" --arg data "$MATRIX_DATA" '
    .metadata.name as $sts | .spec.template.spec as $pod
    | ($pod.containers[] | select(.name == "homeserver")) as $hs
    | {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: {drop: ["ALL"]}} as $locked
    | [{name: "data", mountPath: $data}, {name: "work", mountPath: "/work"}] as $mounts
    | {apiVersion: "v1", kind: "Pod",
      metadata: {name: $name, labels: {"app.kubernetes.io/name": $name}},
      spec: ({restartPolicy: "Never", automountServiceAccountToken: false,
        securityContext: $pod.securityContext,
        containers: ([{name: "files", image: ($pod.initContainers[] | select(.name == "credentials") | .image),
            command: ["sleep", "86400"], securityContext: $locked, volumeMounts: $mounts}
          + (if $reset == "" then {} else {env: [{name: "BOT_PASSWORD",
              valueFrom: {secretKeyRef: {name: ($sts + "-bot"), key: "password"}}}]} end)]
          + (if $reset == "" then [] else [{name: "homeserver", image: $hs.image,
              args: ["--option", "database_path=\"/tmp/idle\""],
              env: [$hs.env[] | select(.name != "TUWUNEL_ADMIN_EXECUTE")], securityContext: $locked,
              volumeMounts: ($mounts + [{name: "tmp", mountPath: "/tmp"}])}] end)),
        volumes: [{name: "data", persistentVolumeClaim: {claimName: ("data-" + $sts + "-0")}},
          {name: "work", emptyDir: {medium: "Memory"}}, {name: "tmp", emptyDir: {}}]}
        + (if $pod.imagePullSecrets then {imagePullSecrets: $pod.imagePullSecrets} else {} end))}' <<<"$MATRIX_JSON" |
    k -n "$NAMESPACE" apply -f - >/dev/null
  k -n "$NAMESPACE" wait --for=condition=Ready "pod/$1" --timeout="${WAIT}s" >/dev/null
}

# Where the homeserver's volume is mounted: its database and its media.
MATRIX_DATA=/var/lib/tuwunel

# MATRIX_SAVE_SCRIPT, run as `sh -c "$MATRIX_SAVE_SCRIPT" matrix-save DIR`
# with the homeserver stopped: DIR as a tar.gz on stdout. A copy of the files
# of a database that runs is no backup of it.
# shellcheck disable=SC2016 # expanded by the sh that runs it
MATRIX_SAVE_SCRIPT='set -eu
cd "$1"
[ ! -e .thopus-old ] || { echo "matrix-save: a restore was cut short on $1; run restore.sh again first" >&2; exit 1; }
set --
for f in * .[!.]*; do
  case $f in lost+found | .thopus-restore) continue ;; esac
  if [ -e "$f" ]; then set -- "$@" "./$f"; fi
done
[ $# -gt 0 ] || { echo "matrix-save: the volume is empty" >&2; exit 1; }
tar -czf - "$@"
'

# MATRIX_LOAD_SCRIPT, run as `sh -c "$MATRIX_LOAD_SCRIPT" matrix-load DIR`
# with the homeserver stopped and matrix-save output on stdin: it replaces
# what is in DIR. DIR is the root of a volume, which nothing can rename, so
# each entry moves by itself. As with Gitea (#694), what was there is touched
# only once all is unpacked and waits in .thopus-old until the last step: a
# step that fails puts it back, and so does the next run when this one was
# killed. moved says that every old entry has gone, so what stands in DIR is
# new; loaded, that the new is complete.
# shellcheck disable=SC2016 # expanded by the sh that runs it
MATRIX_LOAD_SCRIPT='set -eu
cd "$1"
new=.thopus-restore old=.thopus-old
# move FROM TO: every entry of FROM into TO.
move() {
  for f in "$1"/* "$1"/.[!.]*; do
    case ${f##*/} in lost+found | $new | $old) continue ;; esac
    if [ -e "$f" ]; then mv "$f" "$2/"; fi
  done
}
undo() {
  [ -e $old ] || return 0
  if [ -e $new/moved ]; then
    for f in * .[!.]*; do
      case $f in lost+found | $new | $old) ;; *) rm -rf "./$f" ;; esac
    done
    rm $new/moved
  fi
  move $old .
  rmdir $old
}
[ -e $new/loaded ] || undo
rm -rf $old
rm -rf $new
mkdir -p $new/data
tar -xzf - -C $new/data
[ -f $new/data/CURRENT ] || { echo "matrix-load: the backup holds no database" >&2; exit 1; }
trap "undo; echo \"matrix-load: failed, and put back what was there\" >&2" EXIT
mkdir $old
move . $old
touch $new/moved
move $new/data .
touch $new/loaded
trap - EXIT
rm -rf $old
rm -rf $new
echo "matrix-load: loaded"
'

# MATRIX_RESET_SCRIPT, run as `sh -c "$MATRIX_RESET_SCRIPT" matrix-reset BOT FILE`
# with BOT_PASSWORD set: writes FILE, the homeserver settings with which it
# gives BOT that password and stops. In a file, since a value in argv shows.
# shellcheck disable=SC2016 # expanded by the sh that runs it
MATRIX_RESET_SCRIPT='set -eu
umask 077
{ echo "[global]"; printf "admin_execute = "
  BOT=$1 jq -nc "[\"users reset-password \(env.BOT) \(env.BOT_PASSWORD)\", \"server shutdown\"]"; } >"$2"
'

# GITEA_LOAD_SCRIPT, run as `sh -c "$GITEA_LOAD_SCRIPT" gitea-load WORK APP_INI`
# where Gitea's volume is and Gitea is stopped, with a gitea dump tar.gz on
# stdin: it replaces Gitea's data, repositories and app.ini with the dump's.
# The app.ini comes back too, for its secret key and tokens, which the
# database's encrypted fields need; the chart's settings are applied over it
# again when Gitea starts. The paths are the new install's, read from its
# app.ini before it is replaced. With SQLite the database is in the data;
# with a database server it prints "database DB_TYPE" and leaves gitea-db.sql
# in WORK, for a person to load into the empty database.
# What was there is touched only once the whole dump is unpacked, and then
# everything changes place by a rename: the volume needs room for one unpacked
# dump beside what it holds, and no more after that. What was there waits as
# DIR.thopus-old until the last step is done: a step that fails puts it back,
# and so does the next run when this one was killed (#694).
# The chart's Gitea keeps its data at WORK itself, the root of its volume,
# which nothing can rename (#361). There the whole new tree is made first,
# repositories and app.ini in it, and each entry of the root moves by itself,
# as MATRIX_LOAD_SCRIPT's do; what was there waits in WORK/.thopus-old.
# shellcheck disable=SC2016 # expanded by the sh that runs it
GITEA_LOAD_SCRIPT='set -eu
work=$1 ini=$2
# ini_get SECTION KEY FILE: a value of app.ini; SECTION "" is the top.
ini_get() {
  awk -v s="$1" -v k="$2" "
    /^[[:space:]]*\\[/ { sec = \$0; gsub(/[][[:space:]]/, \"\", sec); next }
    sec == s {
      line = \$0; sub(/^[[:space:]]*/, \"\", line); n = index(line, \"=\")
      if (n) { key = substr(line, 1, n - 1); gsub(/[[:space:]]/, \"\", key)
        if (key == k) { v = substr(line, n + 1); sub(/^[[:space:]]*/, \"\", v); sub(/[[:space:]]*\$/, \"\", v); print v; exit } }
    }" "$3"
}
tmp=$work/.thopus-restore old=$work/.thopus-old
# A load that was killed may have left the old app.ini where the old entries wait.
from=$ini
if [ -f "$old${ini#"$work"}" ]; then from=$old${ini#"$work"}; fi
data=$(ini_get server APP_DATA_PATH "$from")
data=${data:-$work/data}
data=${data%/}
repos=$(ini_get repository ROOT "$from")
repos=${repos:-$data/gitea-repositories}
# move FROM TO: every entry of FROM into TO.
move() {
  for f in "$1"/* "$1"/.[!.]*; do
    case ${f##*/} in lost+found | .thopus-restore | .thopus-old) continue ;; esac
    if [ -e "$f" ] || [ -L "$f" ]; then mv "$f" "$2/"; fi
  done
}
# The repositories may be inside the data, so they go back first.
undo() {
  if [ -e "$old" ]; then
    if [ -e "$tmp/moved" ]; then
      for f in "$work"/* "$work"/.[!.]*; do
        case ${f##*/} in lost+found | .thopus-restore | .thopus-old) ;; *) rm -rf "$f" ;; esac
      done
      rm "$tmp/moved"
    fi
    move "$old" "$work"
    rmdir "$old"
  fi
  if [ -e "$repos.thopus-old" ]; then rm -rf "$repos"; mv "$repos.thopus-old" "$repos"; fi
  if [ -e "$data.thopus-old" ]; then rm -rf "$data"; mv "$data.thopus-old" "$data"; fi
}
[ -e "$tmp/loaded" ] || undo
rm -rf "$repos.thopus-old" "$data.thopus-old" "$old"
rm -rf "$tmp"
mkdir -p "$tmp"
tar -xzf - -C "$tmp"
[ -f "$tmp/app.ini" ] || { echo "gitea-load: the dump holds no app.ini" >&2; exit 1; }
trap "undo; echo \"gitea-load: failed, and put back what was in $data and $repos\" >&2" EXIT
swap_repos() {
  mkdir -p "$(dirname "$repos")"
  if [ -e "$repos" ]; then mv "$repos" "$repos.thopus-old"; fi
  if [ -d "$tmp/repos" ]; then mv "$tmp/repos" "$repos"; else mkdir "$repos"; fi
}
if [ "$data" = "$work" ]; then
  new=$tmp/data
  mkdir -p "$new$(dirname "${ini#"$work"}")"
  cp "$tmp/app.ini" "$new${ini#"$work"}"
  case $repos in
    "$work"/*)
      rm -rf "$new${repos#"$work"}"
      mkdir -p "$tmp/repos" "$new$(dirname "${repos#"$work"}")"
      mv "$tmp/repos" "$new${repos#"$work"}" ;;
    *) swap_repos ;;
  esac
  mkdir "$old"
  move "$work" "$old"
  touch "$tmp/moved"
  move "$new" "$work"
  touch "$tmp/loaded"
else
  mkdir -p "$(dirname "$data")" "$(dirname "$ini")"
  if [ -e "$data" ]; then mv "$data" "$data.thopus-old"; fi
  if [ -d "$tmp/data" ]; then mv "$tmp/data" "$data"; else mkdir "$data"; fi
  swap_repos
  # app.ini last: a run again reads the paths from it.
  cp "$tmp/app.ini" "$ini.thopus-new"
  touch "$tmp/loaded"
  mv "$ini.thopus-new" "$ini"
fi
trap - EXIT
rm -rf "$repos.thopus-old" "$data.thopus-old" "$old"
db=$(ini_get database DB_TYPE "$ini")
case ${db:-sqlite3} in
  sqlite3) ;;
  *) cp "$tmp/gitea-db.sql" "$work/gitea-db.sql"; echo "database $db" ;;
esac
rm -rf "$tmp"
echo "gitea-load: data in $data, repositories in $repos"
'
