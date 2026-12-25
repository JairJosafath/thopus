#!/usr/bin/env bash
# Tier 3 of #615: a Gitea dumped as deploy/dedicated/backup.sh dumps the
# chart's, and loaded into a fresh one as deploy/dedicated/restore.sh loads it,
# gives the same organization, repository, issue and package. A local Gitea,
# no Kubernetes: `make test-backup-gitea` runs it with the pinned binary.
#
#   GITEA=path/to/gitea hack/dedicated-gitea-roundtrip.sh
#
# Both Giteas use the chart's rootless layout under one work directory, as the
# new cluster's Gitea has the old one's paths: the dump is taken while the
# first runs, the first is moved away, and the second is set up in its place
# (migrated, its admin made, as the chart's setup container does) before the
# dump is loaded and it starts. It runs twice: with Gitea's data in the work
# directory itself, the root of the volume, as the chart's image has it (#361),
# and in data/ under it.
set -euo pipefail

if [ -z "${LAYOUT:-}" ]; then
  LAYOUT=root "$0"
  LAYOUT=data "$0"
  exit
fi

ROOT=$(cd "$(dirname "$0")/.." && pwd)
PROG=dedicated-gitea-roundtrip
# shellcheck source=deploy/dedicated/lib.sh
. "$ROOT/deploy/dedicated/lib.sh"
GITEA=${GITEA:-gitea}
command -v "$GITEA" >/dev/null || die "no Gitea binary at $GITEA; run make test-backup-gitea"
need curl jq tar
# Gitea refuses root; a root sandbox runs it anyway, CI as a user.
if [ "$(id -u)" = 0 ]; then export GITEA_I_AM_BEING_UNSAFE_RUNNING_AS_ROOT=true; fi

T=$(mktemp -d)
pid=""
cleanup() {
  if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$T"
}
trap cleanup EXIT
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

work=$T/gitea
ini=$work/custom/conf/app.ini
# The database is where the chart's GITEA__database__PATH has it in both: the
# dump keeps the data folder's own tree, so at the root it is data/data/.
case $LAYOUT in root) data=$work db=data/data/gitea ;; *) data=$work/data db=data/gitea ;; esac
port=$((14000 + RANDOM % 1000))
url=http://127.0.0.1:$port
admin=restore-admin
password=Restore-$RANDOM-$RANDOM-x

# setup: a new Gitea in $work, as the chart's setup container makes one.
setup() {
  mkdir -p "$(dirname "$ini")"
  cat >"$ini" <<EOF
WORK_PATH = $work
RUN_USER = $(id -un)
[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = $port
ROOT_URL = $url/
APP_DATA_PATH = $data
DISABLE_SSH = true
OFFLINE_MODE = true
[database]
DB_TYPE = sqlite3
PATH = $work/data/gitea.db
[repository]
ROOT = $work/git/repositories
DEFAULT_BRANCH = main
[security]
INSTALL_LOCK = true
[service]
DISABLE_REGISTRATION = true
[log]
MODE = console
LEVEL = Warn
EOF
  "$GITEA" --config "$ini" --work-path "$work" migrate >/dev/null 2>&1
  "$GITEA" --config "$ini" --work-path "$work" admin user create --admin --username "$admin" \
    --password "$password" --email "$admin@example.com" --must-change-password=false >/dev/null 2>&1
}
start() {
  "$GITEA" --config "$ini" --work-path "$work" web >"$T/web.log" 2>&1 &
  pid=$!
  local n=0
  until curl -fs -o /dev/null "$url/api/healthz"; do
    n=$((n + 1))
    [ $n -lt 120 ] || { tail -20 "$T/web.log"; die "Gitea did not answer on $url"; }
    sleep 0.5
  done
}
stop() { kill "$pid"; wait "$pid" 2>/dev/null || true; pid=""; }
api() { curl -fsS -u "$admin:$password" -H 'Content-Type: application/json' "$@"; }

setup
start
api -X POST "$url/api/v1/orgs" -d '{"username":"acme"}' >/dev/null
api -X POST "$url/api/v1/orgs/acme/repos" -d '{"name":"shop","auto_init":true}' >/dev/null
api -X POST "$url/api/v1/repos/acme/shop/issues" -d '{"title":"Add crop","body":"Crop the photo."}' >/dev/null
printf 'the package of #615\n' >"$T/tool.txt"
curl -fsS -u "$admin:$password" -X PUT --upload-file "$T/tool.txt" \
  "$url/api/packages/acme/generic/tool/1.0.0/tool.txt" >/dev/null
head=$(api "$url/api/v1/repos/acme/shop/branches/main" | jq -r .commit.id)

echo "With its data in $LAYOUT: dumping it while it runs, as backup.sh does"
"$GITEA" --config "$ini" --work-path "$work" "${GITEA_DUMP_ARGS[@]}" >"$T/gitea-dump.tar.gz" 2>"$T/dump.log"
stop
check "the dump holds the database, the data and the repositories" \
  "$(tar -tzf "$T/gitea-dump.tar.gz" | grep -c "^\(app\.ini\|gitea-db\.sql\|$db\.db\|repos/acme/shop\.git/HEAD\)\$")" 4

echo "A new Gitea in its place, loaded as restore.sh loads it"
mv "$work" "$T/old"
setup
sh -c "$GITEA_LOAD_SCRIPT" gitea-load "$work" "$ini" <"$T/gitea-dump.tar.gz" >"$T/load.log"
check "the load says where it put the data" "$(grep -c "^gitea-load: data in $data, repositories in $work/git/repositories$" "$T/load.log")" 1
check "the database is where the chart's app.ini reads it" "$([ -s "$work/data/gitea.db" ] && echo yes)" yes
check "nothing of the load is left" "$(find "$work" -name '*thopus*')" ""
check "SQLite needs no database step" "$(grep -c '^database ' "$T/load.log")" 0
"$GITEA" --config "$ini" --work-path "$work" admin regenerate hooks >/dev/null 2>&1
start

check "the organization is back" "$(api "$url/api/v1/orgs/acme" | jq -r .username)" acme
check "the repository is back at the same commit" "$(api "$url/api/v1/repos/acme/shop/branches/main" | jq -r .commit.id)" "$head"
check "its issue is back" "$(api "$url/api/v1/repos/acme/shop/issues/1" | jq -r '.title + ": " + .body')" "Add crop: Crop the photo."
check "the package is back" "$(curl -fsS -u "$admin:$password" "$url/api/packages/acme/generic/tool/1.0.0/tool.txt")" "the package of #615"
git clone -q "$url/acme/shop.git" "$T/clone" 2>/dev/null
check "the repository clones" "$(git -C "$T/clone" rev-parse HEAD)" "$head"
api -X POST "$url/api/v1/repos/acme/shop/issues" -d '{"title":"After the restore"}' >/dev/null
check "and takes a new issue after the old one" "$(api "$url/api/v1/repos/acme/shop/issues/2" | jq -r .title)" "After the restore"

if [ "$fail" != 0 ]; then
  echo "--- Gitea's log"; tail -30 "$T/web.log"
  exit 1
fi
echo "dedicated-gitea-roundtrip: with its data in $LAYOUT, a dumped Gitea restored into a fresh one is the same"
