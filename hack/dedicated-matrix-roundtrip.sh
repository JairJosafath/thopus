#!/usr/bin/env bash
# Tier 3 of #754: the chart's chat homeserver (Tuwunel) copied as
# deploy/dedicated/backup.sh copies its volume, and loaded into a new
# install's as deploy/dedicated/restore.sh loads it, has the same account, room
# and message; the bot, whose password the new install doesn't know, gets the
# new one; and the chart's own accounts script then logs it in. The pinned
# homeserver, no Kubernetes: `make test-backup-matrix` takes it from its image.
#
#   TUWUNEL=path/to/tuwunel hack/dedicated-matrix-roundtrip.sh
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
PROG=dedicated-matrix-roundtrip
# shellcheck source=deploy/dedicated/lib.sh
. "$ROOT/deploy/dedicated/lib.sh"
TUWUNEL=${TUWUNEL:-tuwunel}
command -v "$TUWUNEL" >/dev/null || die "no homeserver at $TUWUNEL; run make test-backup-matrix"
need curl jq tar openssl

T=$(mktemp -d)
pid=""
stop() { if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; pid=""; fi; }
trap 'stop; rm -rf "$T"' EXIT
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The chart's settings (templates/chat/homeserver.yaml), on loopback.
port=$((15000 + RANDOM % 1000))
export TUWUNEL_SERVER_NAME=thopus.internal TUWUNEL_ADDRESS=127.0.0.1 TUWUNEL_PORT=$port \
  TUWUNEL_ALLOW_FEDERATION=false TUWUNEL_ALLOW_REGISTRATION=false TUWUNEL_TRUSTED_SERVERS='[]'
# What the chart's accounts script reads. Each install has its own shared
# secret and its own password for the bot.
export HOMESERVER=http://127.0.0.1:$port SERVER_NAME=thopus.internal SHARED_SECRET MATRIX_ACCOUNTS_SOURCED=1
# shellcheck source=dist/chart/files/matrix-accounts.sh
. "$ROOT/dist/chart/files/matrix-accounts.sh"
start() { # start DIR
  SHARED_SECRET=$(openssl rand -hex 32)
  TUWUNEL_DATABASE_PATH=$1 TUWUNEL_REGISTRATION_SHARED_SECRET=$SHARED_SECRET "$TUWUNEL" >"$T/server.log" 2>&1 &
  pid=$!
  local n=0
  until curl -fs -o /dev/null "$HOMESERVER/_matrix/client/versions"; do
    n=$((n + 1))
    [ $n -lt 120 ] || { tail -20 "$T/server.log"; die "the homeserver did not answer on $HOMESERVER"; }
    sleep 0.5
  done
}
api() { # api TOKEN METHOD PATH [BODY]
  curl -fsS -m 20 -X "$2" -H "Authorization: Bearer $1" -H 'Content-Type: application/json' ${4:+-d "$4"} "$HOMESERVER/_matrix/$3"
}

old_bot=$(password) new_bot=$(password) ada=$(password)
mkdir "$T/old" "$T/new"
start "$T/old"
register thopus "$old_bot" >/dev/null
register ada "$ada" >/dev/null
bot=$(login thopus "$old_bot")
person=$(login ada "$ada")
room=$(api "$bot" POST client/v3/createRoom '{"name":"Webshop","invite":["@ada:thopus.internal"]}' | jq -r .room_id)
api "$person" POST "client/v3/join/$room" '{}' >/dev/null
event=$(api "$person" PUT "client/v3/rooms/$room/send/m.room.message/1" '{"msgtype":"m.text","body":"Add crop"}' | jq -r .event_id)
printf 'a photo of #754' >"$T/photo"
media=$(curl -fsS -H "Authorization: Bearer $person" -H 'Content-Type: image/png' --data-binary "@$T/photo" \
  "$HOMESERVER/_matrix/media/v3/upload" | jq -r .content_uri)

echo "Copied while it is stopped, as backup.sh does"
stop
sh -c "$MATRIX_SAVE_SCRIPT" matrix-save "$T/old" >"$T/matrix-data.tar.gz"

echo "Loaded over a new install's, as restore.sh does"
start "$T/new"
register thopus "$new_bot" >/dev/null
stop
sh -c "$MATRIX_LOAD_SCRIPT" matrix-load "$T/new" <"$T/matrix-data.tar.gz" >/dev/null
# As in the restore's pod, a homeserver on a database of its own idles beside
# the one that sets the password.
TUWUNEL_DATABASE_PATH=$T/new "$TUWUNEL" --option "database_path=\"$T/idle\"" >"$T/idle.log" 2>&1 &
pid=$!
for _ in $(seq 120); do ! curl -fs -o /dev/null "$HOMESERVER/_matrix/client/versions" || break; sleep 0.5; done
reset() { # reset BOT
  BOT_PASSWORD=$new_bot sh -c "$MATRIX_RESET_SCRIPT" matrix-reset "$1" "$T/reset.toml"
  TUWUNEL_DATABASE_PATH=$T/new "$TUWUNEL" --config "$T/reset.toml" --maintenance >"$T/reset.log" 2>&1
}
check "the bot's password is set" "$(reset thopus && echo set)" set
check "a bot the copy doesn't have is named as restore.sh looks for it" \
  "$(reset nobody || grep -c 'does not exist on this server' "$T/reset.log")" 1
stop
start "$T/new"

check "the bot logs in with the new install's password" "$(login thopus "$new_bot" >"$T/token" && echo in)" in
check "and not with the old one's" "$(login thopus "$old_bot" >/dev/null 2>&1 || echo refused)" refused
person=$(login ada "$ada") || person=""
check "a person logs in with their own" "$([ -n "$person" ] && echo in)" in
check "the bot is in its room" "$(api "$(cat "$T/token")" GET client/v3/joined_rooms | jq -r '.joined_rooms[]')" "$room"
check "the message is back" "$(api "$person" GET "client/v3/rooms/$room/event/$event" | jq -r .content.body)" "Add crop"
check "the picture is back" "$(api "$person" GET "client/v1/media/download/${media#mxc://}")" "$(cat "$T/photo")"
check "the room takes a new message" \
  "$(api "$(cat "$T/token")" PUT "client/v3/rooms/$room/send/m.room.message/2" '{"msgtype":"m.text","body":"Done"}' | jq 'has("event_id")')" true
rc=0
register grace "$(password)" >/dev/null || rc=$?
check "the new install's shared secret makes an account" "$rc" 0

if [ "$fail" != 0 ]; then
  echo "--- the homeserver's log"; tail -30 "$T/server.log"
  exit 1
fi
echo "dedicated-matrix-roundtrip: a copied homeserver restored into a new one is the same"
