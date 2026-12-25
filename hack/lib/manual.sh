# shellcheck shell=bash disable=SC2034 # hack/manual.sh and the sittings read what is set here
# The helpers a manual sitting (hack/manual/*.sh) is written with;
# hack/manual.sh sources it. hack/manual/README.md lists them by example. It
# runs on macOS's bash 3.2: no associative array, no ${x,,}, no mapfile.

# Every name a sitting makes on a host, in a cluster or on the machine starts
# with it: clean deletes nothing without it.
MANUAL_NAME=thopus-manual

# manual_start: opens where answers come from (fd 3) and where questions go (fd 4).
manual_start() {
  SECRETS='' HIDDEN='' MISSING=0 CLEANING='' CHECKS=''
  if [ -n "${MANUAL_TTY:-}" ]; then
    exec 3<"$MANUAL_TTY" 4>&2
  elif (: </dev/tty) 2>/dev/null; then
    exec 3</dev/tty 4>/dev/tty
  else
    exec 3</dev/null 4>&2
  fi
}

# --- secrets ---------------------------------------------------------------------

# hide VALUE: VALUE, each line of it, is redacted from now on, also as base64
# and percent-encoded. For what is private but no credential too. Inside a
# check the redactor already runs, in another process: hide tells it down the
# pipe the output goes through (fd 5), on lines that start with $HIDDEN.
hide() {
  local line
  hide_here "$1"
  [ -n "${HIDDEN:-}" ] || return 0
  while IFS= read -r line || [ -n "$line" ]; do printf '%s%s\n' "$HIDDEN" "$line" >&5; done <<<"$1"
}
# hide_here VALUE: hide, for this process and those it starts.
hide_here() {
  local line coded i c LC_ALL=C
  while IFS= read -r line || [ -n "$line" ]; do
    [ ${#line} -ge 6 ] || continue
    case $line in -----*) continue ;; esac
    coded=
    for ((i = 0; i < ${#line}; i++)); do
      c=${line:i:1}
      case $c in [a-zA-Z0-9._~-]) coded=$coded$c ;; *) coded=$coded$(printf '%%%02X' "'$c") ;; esac
    done
    SECRETS="$SECRETS$line"$'\n'
    [ "$coded" = "$line" ] || SECRETS="$SECRETS$coded"$'\n'
    SECRETS="$SECRETS$(printf '%s' "$line" | base64 | tr -d '\n=')"$'\n'
  done <<<"$1"
  # The longest first: a secret inside another leaves none of the longer one.
  SECRETS=$(printf '%s' "$SECRETS" | awk '{ print length($0) "\t" $0 }' | sort -rn | cut -f2-)$'\n'
}

# What a credential looks like when nobody gave it: a host's own answer may hold one.
MANUAL_CREDENTIAL='(gh[a-z]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|gl[a-z]+-[A-Za-z0-9_.-]{20,}|xox[a-z]-[A-Za-z0-9-]{10,}|xapp-[A-Za-z0-9-]{10,}|sk-(ant|proj|svcacct|admin|or-v1)-[A-Za-z0-9_-]{10,}|sk-[A-Za-z0-9]{40,}|AIza[A-Za-z0-9_-]{35}|lin_[a-z]+_[A-Za-z0-9]{20,}|syt_[A-Za-z0-9_]{10,}|AKIA[A-Z0-9]{16}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]*)'
MANUAL_HEADER='([Aa]uthorization: *|[Bb]earer +|[Bb]asic +)([^][ "'\'',]{16,})'
MANUAL_URL='(://[^/@: ]*:)([^][/@ ]+)@'

# redact: stdin with every hidden value and everything that looks like a
# credential taken out. With LEARN=1 it ends by writing what hide told it to fd 6.
redact() {
  local line secret key='' learned=''
  while IFS= read -r line || [ -n "$line" ]; do
    if [ -n "${HIDDEN:-}" ]; then
      case $line in
        *"$HIDDEN"*)
          secret=${line#*"$HIDDEN"} line=${line%%"$HIDDEN"*}
          hide_here "$secret"
          learned=$learned$secret$'\n'
          [ -n "$line" ] || continue # else what was printed before it without a newline
          ;;
      esac
    fi
    case $line in
      *"-----BEGIN "*"PRIVATE KEY-----"*) key=1; echo '[redacted private key]' ;;
    esac
    if [ -n "$key" ]; then
      case $line in *"-----END "*) key= ;; esac
      continue
    fi
    while IFS= read -r secret; do
      [ -z "$secret" ] || line=${line//"$secret"/[redacted]}
    done <<<"$SECRETS"
    while [[ $line =~ $MANUAL_CREDENTIAL ]]; do line=${line//"${BASH_REMATCH[1]}"/[redacted]}; done
    while [[ $line =~ $MANUAL_HEADER ]] || [[ $line =~ $MANUAL_URL ]]; do
      line=${line//"${BASH_REMATCH[2]}"/[redacted]}
    done
    printf '%s\n' "$line"
  done
  [ -z "${LEARN:-}" ] || printf '%s' "$learned" >&6
}

# --- questions -------------------------------------------------------------------

# answer: one line from the person into $REPLY; fails without one.
answer() { IFS= read -r REPLY <&3; }

# confirm QUESTION: yes, or not. Nobody there is a no.
confirm() {
  sleep 0.2 # what the check printed before goes through redact, and comes first
  printf '%s [y/N] ' "$1" >&4
  answer || { echo >&4; return 1; }
  case $REPLY in y | Y | yes) return 0 ;; *) return 1 ;; esac
}

# setting NAME QUESTION [DEFAULT]: $NAME from the environment, else as answered
# last time, else asked. Not for a secret: it is kept in the state folder.
# "-" as DEFAULT: it may be left empty.
setting() {
  local name=$1 kept default=${3:-} shown
  kept=$(recall "$name")
  if [ -z "${!name:-}" ] && [ -n "$kept" ]; then printf -v "$name" '%s' "$kept"; fi
  if [ -z "${!name:-}" ]; then
    shown=$default
    [ "$default" != - ] || shown="leave empty to do without"
    printf '%s%s: ' "$2" "${shown:+ [$shown]}" >&4
    answer || { REPLY=; echo >&4; }
    [ -n "$REPLY" ] || { [ "$default" = - ] || REPLY=$default; }
    printf -v "$name" '%s' "$REPLY"
  fi
  if [ -n "${!name}" ]; then remember "$name" "${!name}"; return 0; fi
  [ "$default" = - ] || missing "$name" "$2"
}

# secret NAME QUESTION [-]: $NAME from the environment, else asked, hidden. It is
# never kept, and no child process gets it but one you give it to:
# NAME=$NAME command. "-": it may be left empty.
secret() {
  local name=$1
  if [ -z "${!name:-}" ]; then
    printf '%s (hidden%s): ' "$2" "${3:+, leave empty to do without}" >&4
    IFS= read -rs REPLY <&3 || REPLY=
    echo >&4
    printf -v "$name" '%s' "$REPLY"
    REPLY=
  fi
  export -n "${name?}"
  if [ -z "${!name}" ]; then
    [ -n "${3:-}" ] || missing "$name" "$2"
    return 0
  fi
  local value=${!name}
  if [ ${#value} -lt 8 ]; then
    missing "$name" "a value of 8 characters or more: a shorter one can't be kept out of the evidence"
    printf -v "$name" '%s' ''
    return 0
  fi
  hide "${!name}"
}

# remember NAME VALUE, recall NAME: what a later check or run needs, never a secret.
remember() {
  local file=$STATE/kept
  touch "$file"
  { grep -v "^$1=" "$file" || true; printf '%s=%s\n' "$1" "$2"; } >"$file.new" && mv "$file.new" "$file"
}
recall() { [ ! -f "$STATE/kept" ] || sed -n "s/^$1=//p" "$STATE/kept"; }

# --- preflight -------------------------------------------------------------------

# wanted CHECK...: whether one of them is about to run.
wanted() { local id; for id in "$@"; do case "$CHECKS " in *" $id "*) return 0 ;; esac; done; return 1; }
# cleaning: whether it is clean that asks, which needs the credential alone.
cleaning() { [ -n "$CLEANING" ]; }
have() { echo "  ok       $1"; }
missing() { MISSING=$((MISSING + 1)); echo "  MISSING  $1: $2"; }
without() { echo "  without  $1: $2"; }
# leave_out WHY CHECK...: the checks that can't run here don't stop the others.
leave_out() {
  local why=$1 id kept='' drop
  shift
  for id in $CHECKS; do
    drop=
    case " $* " in *" $id "*) drop=1; echo "  left out $id: $why" ;; esac
    [ -n "$drop" ] || kept="$kept $id"
  done
  CHECKS=$kept
}
# tool NAME HOW: NAME is on PATH, or how to get it.
tool() { if command -v "$1" >/dev/null 2>&1; then have "$1"; else missing "$1" "$2"; fi; }

# --- inside a check --------------------------------------------------------------

pass() { echo "ok   $*"; }
fail() { echo "FAIL $*"; FAILED=$((FAILED + 1)); }
note() { echo "     $*"; }
# stop WHY: the check failed and can't go on. skip WHY: it can't be done here.
stop() { fail "$*"; ENDED=1; exit 1; }
skip() { echo "skip $*"; ENDED=1; exit 3; }
end_check() { ENDED=1; [ "$FAILED" -eq 0 ] || exit 1; exit 0; }
# same WHAT GOT WANT, has WHAT TEXT PART
same() { if [ "$2" = "$3" ]; then pass "$1: $2"; else fail "$1: got [$2], want [$3]"; fi; }
has() { case $2 in *"$3"*) pass "$1: $3" ;; *) fail "$1: no [$3] in [$(printf '%s' "$2" | head -c 400)]" ;; esac; }
# succeeds WHAT CMD...: runs CMD, whose output is evidence too.
succeeds() { local what=$1; shift; if "$@"; then pass "$what"; else fail "$what (exit $?)"; fi; }

# will_make THING...: names what is about to be made; goes on after a yes.
will_make() {
  echo "This will be made:"
  printf '  %s\n' "$@"
  confirm "Make it?" || skip "not made: the person said no"
}

# eyes DO ADDRESS SEE: a numbered step for a person. Yes passes; anything else
# is asked for in a sentence, and fails.
eyes() {
  STEP=$((STEP + 1))
  printf '\n%s. %s\n   at %s\n   You should see: %s\n' "$STEP" "$1" "$2" "$3"
  if confirm "Do you see it?"; then pass "step $STEP, seen by a person"; return 0; fi
  printf 'What do you see instead? ' >&4
  answer || REPLY="no answer"
  fail "step $STEP: $REPLY"
}

# until_true SECONDS WHAT CMD...: tries CMD every MANUAL_POLL seconds (10).
until_true() {
  local end=$((SECONDS + $1)) what=$2
  shift 2
  while ! "$@"; do
    [ "$SECONDS" -lt "$end" ] || { fail "$what: not within the time"; return 1; }
    sleep "${MANUAL_POLL:-10}"
  done
  pass "$what"
}

# http SECRET_NAME METHOD URL [BODY]: one call with the secret as a bearer
# token; $http_status (000: no answer), $http_headers and $http_body are the
# answer. The token and BODY go to curl on stdin, never on its command line.
# SECRET_NAME "" sends none, NAME=HEADER sends it as "HEADER: value", such as
# LINEAR_KEY=Authorization.
http() {
  call "$1" "$2" "$3" "${4:-}" "$STATE/http.body"
  http_body=$(cat "$STATE/http.body" 2>/dev/null) || http_body='' # no answer, no file
  rm -f "$STATE/http.body"
}
# download SECRET_NAME URL FILE: a file, such as a release's; $http_status is the answer.
download() { MANUAL_ACCEPT=application/octet-stream call "$1" GET "$2" '' "$3"; }

# call SECRET_NAME METHOD URL BODY FILE: what http and download share. A
# redirect is followed only with an Authorization header: curl keeps that one
# from another host, and would send any other along.
call() {
  local name=${1%%=*} header='Authorization: Bearer ' config='' follow=-L
  case $1 in *=*) header="${1#*=}: " ;; esac
  case $header in Authorization:*) ;; *) follow=-sS ;; esac
  [ -z "$name" ] || config="header = $(curl_quote "$header${!name}")"
  if [ -n "$4" ]; then
    config="$config"$'\n'"header = \"Content-Type: application/json\""$'\n'"data-binary = $(curl_quote "$4")"
  fi
  rm -f "$5" "$STATE/http.headers"
  http_status=$(printf '%s\n' "$config" | curl -sS $follow -K - -o "$5" -D "$STATE/http.headers" -w '%{http_code}' \
    -H "Accept: ${MANUAL_ACCEPT:-application/json}" --connect-timeout 20 --max-time 900 -X "$2" "$3") || http_status=000
  http_headers=$({ tr -d '\r' <"$STATE/http.headers"; } 2>/dev/null) || http_headers=''
  rm -f "$STATE/http.headers"
}
# curl_quote VALUE: as a line of curl's config file takes it.
curl_quote() {
  local v=${1//\\/\\\\} q='\"' n='\n'
  v=${v//\"/$q}
  printf '"%s"' "${v//$'\n'/$n}"
}

# git_as SECRET_NAME USER ARG...: git with the secret as its password. No
# helper of the person's own sees it, so none stores it.
git_as() {
  local name=$1 user=$2
  shift 2
  # shellcheck disable=SC2016 # the helper's own shell expands it
  MANUAL_PASSWORD=${!name} MANUAL_USER=$user GIT_TERMINAL_PROMPT=0 git -c credential.helper= \
    -c credential.helper='!f() { [ "$1" != get ] || printf "username=%s\npassword=%s\n" "$MANUAL_USER" "$MANUAL_PASSWORD"; }; f' "$@"
}

# sha256_of FILE
sha256_of() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }
