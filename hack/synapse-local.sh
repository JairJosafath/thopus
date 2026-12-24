#!/usr/bin/env bash
# Throwaway Synapses of this checkout's own (#254): real Matrix homeservers
# for the Matrix adapter's integration tests, with no Kubernetes and no
# Docker. `make test-synapse` starts them, runs the tests and removes them.
#
#   hack/synapse-local.sh start    make both servers anew and start them
#   hack/synapse-local.sh stop     stop them; their logs and data stay
#   hack/synapse-local.sh remove   stop them and delete .synapse-local/
#   hack/synapse-local.sh lock     write hack/synapse/*.lock again for the
#                                  versions below, with uv
#
# There are two, which federate with each other over loopback:
#   main     SYNAPSE_VERSION, the homeserver the bot is on
#   old      SYNAPSE_OLD_VERSION, which doesn't know room version 12, the one
#            main gives its rooms: the one way to see a homeserver that can't
#            take a room's version. It is only a peer here
# Each is a Python package in a virtual environment of its own, which uv
# makes under .synapse-local/ (gitignored) from hack/synapse/*.lock: every
# package is pinned and checked against its sha256, and none is built. The
# files aren't named requirements.txt, so that no tool proposes to update the
# old one. They need uv, openssl, curl, jq and Linux.
#
# They run on SQLite, on 127.0.0.1 only, on free ports, as Synapse's own
# defaults have it but for: no rate limits, no key server, and federation
# with a certificate nobody signed.
#
# Credentials: each start makes the servers' secrets and an admin account
# with a random password on each, and writes the admins' tokens to
# .synapse-local/credentials.env (mode 0600) as THOPUS_SYNAPSE_URL,
# THOPUS_SYNAPSE_TOKEN, THOPUS_SYNAPSE_OLD_URL and THOPUS_SYNAPSE_OLD_TOKEN.
# They are never printed, and are worth nothing once the servers are gone.
set -euo pipefail

SYNAPSE_VERSION=1.167.1
SYNAPSE_OLD_VERSION=1.134.0
# The day SYNAPSE_OLD_VERSION's dependencies are taken from: later ones break it.
SYNAPSE_OLD_DATE=2025-07-31T00:00:00Z
# Seconds to wait for both to answer after starting them.
SYNAPSE_WAIT=${SYNAPSE_WAIT:-60}

# Everything below is relative to the checkout, so that remove's one target
# is a literal path in it.
cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
DIR=$PWD/.synapse-local
CREDENTIALS=$DIR/credentials.env
SERVERS=(main old)
# The servers are on loopback: no proxy is asked for them.
export NO_PROXY=127.0.0.1 no_proxy=127.0.0.1

log() { printf 'synapse-local: %s\n' "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }

lock_of() { case $1 in main) echo hack/synapse/synapse.lock ;; old) echo hack/synapse/synapse-before-v12.lock ;; esac; }

random() { head -c 24 /dev/urandom | base64 | tr -d '\n/+='; }

# in_use PORT: whether something listens on 127.0.0.1:PORT.
in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

# pick_ports N: N free ports in 14000-14999, from a random one on.
pick_ports() {
  local port=$((14000 + RANDOM % 1000)) found=0 i
  for ((i = 0; i < 1000 && found < $1; i++)); do
    in_use "$port" || { echo "$port"; found=$((found + 1)); }
    port=$((14000 + (port - 13999) % 1000))
  done
}

# running SERVER: prints the pid of this checkout's SERVER. The pid file may
# name another process by now, so the process must name the config.
running() {
  local pid args
  [[ -f $DIR/$1/pid ]] && pid=$(cat "$DIR/$1/pid") && [[ -n $pid ]] &&
    args=$(tr '\0' '\n' 2>/dev/null <"/proc/$pid/cmdline") &&
    grep -qxF -- "$DIR/$1/homeserver.yaml" <<<"$args" && echo "$pid"
}

# write_config SERVER CLIENT_PORT FEDERATION_PORT: SERVER's folder.
write_config() {
  local d=$DIR/$1
  mkdir -p "$d"
  openssl req -x509 -newkey rsa:2048 -nodes -keyout "$d/tls.key" -out "$d/tls.crt" -days 2 \
    -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 2>/dev/null
  cat >"$d/log.yaml" <<EOF
version: 1
formatters: {line: {format: '%(asctime)s %(name)s %(levelname)s %(message)s'}}
handlers: {file: {class: logging.FileHandler, filename: '$d/homeserver.log', formatter: line}}
root: {level: INFO, handlers: [file]}
disable_existing_loggers: false
EOF
  cat >"$d/homeserver.yaml" <<EOF
server_name: "127.0.0.1:$3"
listeners:
  - {port: $2, bind_addresses: [127.0.0.1], type: http, tls: false, resources: [{names: [client]}]}
  - {port: $3, bind_addresses: [127.0.0.1], type: http, tls: true, resources: [{names: [federation]}]}
tls_certificate_path: '$d/tls.crt'
tls_private_key_path: '$d/tls.key'
federation_verify_certificates: false
ip_range_blacklist: []
trusted_key_servers: []
database: {name: sqlite3, args: {database: '$d/homeserver.db'}}
log_config: '$d/log.yaml'
media_store_path: '$d/media'
signing_key_path: '$d/signing.key'
registration_shared_secret: "$(random)"
macaroon_secret_key: "$(random)"
form_secret: "$(random)"
report_stats: false
rc_message: &unlimited {per_second: 10000, burst_count: 10000}
rc_registration: *unlimited
rc_login: {address: *unlimited, account: *unlimited, failed_attempts: *unlimited}
rc_joins: {local: *unlimited, remote: *unlimited}
rc_invites: {per_room: *unlimited, per_user: *unlimited, per_issuer: *unlimited}
rc_room_creation: *unlimited
EOF
}

# prepare SERVER CLIENT_PORT FEDERATION_PORT: its environment and its folder.
prepare() {
  local d=$DIR/$1
  write_config "$@"
  uv venv -q --python '>=3.11,<3.14' "$d/venv"
  uv pip install -q --python "$d/venv/bin/python" --only-binary :all: --require-hashes -r "$(lock_of "$1")"
  "$d/venv/bin/synapse_homeserver" -c "$d/homeserver.yaml" --generate-keys >"$d/out" 2>&1 ||
    { cat "$d/out" >&2; die "$1: making its signing key failed"; }
}

# admin_token SERVER URL: makes an admin account and prints a token of it. The
# password goes through a file and stdin, never argv.
admin_token() {
  local d=$DIR/$1
  random >"$d/admin-password"
  "$d/venv/bin/register_new_matrix_user" -u admin --password-file "$d/admin-password" -a \
    -c "$d/homeserver.yaml" "$2" >>"$d/out" 2>&1 || { tail -n 20 "$d/out" >&2; die "$1: making its admin failed"; }
  jq -Rc '{type: "m.login.password", identifier: {type: "m.id.user", user: "admin"}, password: .}' \
    "$d/admin-password" | curl -fsS --data @- "$2/_matrix/client/v3/login" | jq -er .access_token
}

start() {
  local tool s i pids=() ports url token deadline
  for tool in uv openssl curl jq setsid; do
    command -v "$tool" >/dev/null || die "$tool is not on PATH"
  done
  remove
  umask 077
  mkdir -p "$DIR"
  mapfile -t ports < <(pick_ports 4)
  ((${#ports[@]} == 4)) || die "fewer than 4 free ports in 14000-14999"
  for i in 0 1; do
    prepare "${SERVERS[i]}" "${ports[2 * i]}" "${ports[2 * i + 1]}" &
    pids+=($!)
  done
  for i in "${pids[@]}"; do wait "$i" || die "could not install Synapse"; done
  for s in "${SERVERS[@]}"; do
    # setsid: Ctrl-C in the terminal reaches make, which stops them.
    setsid "$DIR/$s/venv/bin/synapse_homeserver" -c "$DIR/$s/homeserver.yaml" >>"$DIR/$s/out" 2>&1 </dev/null &
    echo $! >"$DIR/$s/pid"
  done
  deadline=$((SECONDS + SYNAPSE_WAIT))
  : >"$CREDENTIALS"
  for i in 0 1; do
    s=${SERVERS[i]} url=http://127.0.0.1:${ports[2 * i]}
    until curl -fs -o /dev/null "$url/health"; do
      # kill -0, not running: a pid that has not run setsid yet still has this
      # script's command line (#311).
      kill -0 "$(cat "$DIR/$s/pid")" 2>/dev/null ||
        { tail -n 20 "$DIR/$s/out" >&2; die "$s exited; its logs are in .synapse-local/$s/"; }
      ((SECONDS < deadline)) || die "$s did not answer at $url within ${SYNAPSE_WAIT}s"
      sleep 0.5
    done
    token=$(admin_token "$s" "$url")
    case $s in
    main) printf 'THOPUS_SYNAPSE_URL=%s\nTHOPUS_SYNAPSE_TOKEN=%s\n' "$url" "$token" ;;
    old) printf 'THOPUS_SYNAPSE_OLD_URL=%s\nTHOPUS_SYNAPSE_OLD_TOKEN=%s\n' "$url" "$token" ;;
    esac >>"$CREDENTIALS"
    log "$s: Synapse $("$DIR/$s/venv/bin/python" -c 'from importlib.metadata import version; print(version("matrix-synapse"))') runs at $url"
  done
}

stop() {
  local s pid
  for s in "${SERVERS[@]}"; do
    pid=$(running "$s") || continue
    kill "$pid"
    for _ in $(seq 1 40); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.25
    done
    kill -9 "$pid" 2>/dev/null || true
    log "Stopped $s (pid $pid)"
  done
}

remove() {
  stop
  rm -rf ./.synapse-local
}

# lock: SYNAPSE_VERSION and SYNAPSE_OLD_VERSION with every package they need,
# by version and sha256.
lock() {
  local compile=(uv pip compile -q --universal --python-version 3.11 --only-binary :all: --generate-hashes
    --no-annotate --custom-compile-command "hack/synapse-local.sh lock" --upgrade)
  echo "matrix-synapse==$SYNAPSE_VERSION" | "${compile[@]}" -o "$(lock_of main)" -
  # It imports pkg_resources, which setuptools 81 dropped.
  printf '%s\n' "matrix-synapse==$SYNAPSE_OLD_VERSION" 'setuptools<81' |
    "${compile[@]}" --exclude-newer "$SYNAPSE_OLD_DATE" -o "$(lock_of old)" -
}

case ${1:-} in
start | stop | remove | lock) "$1" ;;
*) die "usage: $0 start|stop|remove|lock" ;;
esac
