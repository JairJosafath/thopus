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

# refuse_homeserver: neither script covers the chart's Matrix homeserver
# (chat.homeserver), whose rooms live on its own volume; until a step adds
# it, a backup or a restore of an install that runs one is refused by name.
# A Chat object on a homeserver outside the cluster is kept like any object.
refuse_homeserver() {
  local found
  found=$(k -n "$NAMESPACE" get statefulsets -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.metadata.labels.app\.kubernetes\.io/name}{"\n"}{end}' |
    awk '$2 ~ /-matrix$/ { print $1 }')
  if [ -n "$found" ]; then
    die "the chat homeserver StatefulSet $NAMESPACE/$found runs here, and its rooms are not in a backup yet; turn chat.homeserver off or back it up by hand (docs/getting-started/operations.md, Backup and restore)"
  fi
}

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
tmp=$work/.thopus-restore
data=$(ini_get server APP_DATA_PATH "$ini")
data=${data:-$work/data}
repos=$(ini_get repository ROOT "$ini")
repos=${repos:-$data/gitea-repositories}
# The repositories may be inside the data, so they go back first.
undo() {
  if [ -e "$repos.thopus-old" ]; then rm -rf "$repos"; mv "$repos.thopus-old" "$repos"; fi
  if [ -e "$data.thopus-old" ]; then rm -rf "$data"; mv "$data.thopus-old" "$data"; fi
}
[ -e "$tmp/loaded" ] || undo
rm -rf "$repos.thopus-old" "$data.thopus-old" "$tmp"
mkdir -p "$tmp"
tar -xzf - -C "$tmp"
[ -f "$tmp/app.ini" ] || { echo "gitea-load: the dump holds no app.ini" >&2; exit 1; }
trap "undo; echo \"gitea-load: failed, and put back what was in $data and $repos\" >&2" EXIT
mkdir -p "$(dirname "$data")" "$(dirname "$ini")"
if [ -e "$data" ]; then mv "$data" "$data.thopus-old"; fi
if [ -d "$tmp/data" ]; then mv "$tmp/data" "$data"; else mkdir "$data"; fi
mkdir -p "$(dirname "$repos")"
if [ -e "$repos" ]; then mv "$repos" "$repos.thopus-old"; fi
if [ -d "$tmp/repos" ]; then mv "$tmp/repos" "$repos"; else mkdir "$repos"; fi
# app.ini last: a run again reads the paths from it.
cp "$tmp/app.ini" "$ini.thopus-new"
touch "$tmp/loaded"
mv "$ini.thopus-new" "$ini"
trap - EXIT
rm -rf "$repos.thopus-old" "$data.thopus-old"
db=$(ini_get database DB_TYPE "$ini")
case ${db:-sqlite3} in
  sqlite3) ;;
  *) cp "$tmp/gitea-db.sql" "$work/gitea-db.sql"; echo "database $db" ;;
esac
rm -rf "$tmp"
echo "gitea-load: data in $data, repositories in $repos"
'
