#!/usr/bin/env bash
# Tests for hack/manual.sh and hack/lib/manual.sh (#361): the list, the
# preflight, going on where a sitting stopped, the evidence without a secret in
# it, and a clean-up that keeps to its own, on a made-up sitting whose host is
# a folder. The last tests hold every sitting in hack/manual/ to the interface.
# Run: hack/manual_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
# MANUAL_BASH: another bash to run the kit with, such as macOS's 3.2.
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/sittings" "$T/host" "$T/bin"
cat >"$T/sittings/demo.sh" <<'DEMO'
#!/usr/bin/env bash
# title: Demo
# minutes: 5
# needs: a folder
# check: hello | #1 | It answers | the mapping is wrong
# check: make-it | #2 | It makes a thing | the maker is wrong
# check: look | #3 | It looks right | the guide is wrong
preflight() {
  tool git "install git"
  [ -z "${DEMO_NEEDS:-}" ] || tool "$DEMO_NEEDS" "install $DEMO_NEEDS"
  setting DEMO_NAME "Its name" world
  secret DEMO_TOKEN "Its token"
  [ -z "${DEMO_ALONE:-}" ] || leave_out "no maker here" make-it look
  secret DEMO_OTHER "Another token" -
}
versions() { echo "demo: 1.0 for $DEMO_TOKEN"; }
check_hello() {
  pass "hello $DEMO_NAME"
  env | grep DEMO_TOKEN && fail "a child has the token"
  echo "leaks $DEMO_TOKEN and $(printf '%s' "$DEMO_TOKEN" | base64)"
  [ -z "${DEMO_BREAK:-}" ] || false
  [ -z "${DEMO_FAIL:-}" ] || same "the answer" 401 404
}
check_make_it() { will_make "$MANUAL_NAME-a"; touch "$HOST/$MANUAL_NAME-a"; pass made; }
check_look() { eyes "Open it" "http://localhost:3000/x" "a page"; }
made() { [ -z "${DEMO_DOWN:-}" ] || return 1; ls "$HOST" | awk '{ print $1 "\tfile " $1 }'; }
unmake() { rm "$HOST/$1"; }
DEMO
# Not a sitting: it has no title.
echo 'exit 1' >"$T/sittings/demo_test.sh"

token="t&0k/en\"\\$(head -c 24 /dev/urandom | base64 | tr -d '\n')"
export HOST=$T/host MANUAL_DIR=$T/sittings MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty DEMO_TOKEN=$token
# kit ANSWERS ARG...: the kit's output in $out, its exit code in $rc.
kit() {
  printf "$1" >"$T/tty"
  shift
  out=$("$SH" "$HERE/manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/demo/$1.txt" 2>/dev/null; }

kit ''
holds "list names the sitting" "$out" "demo: Demo, 5 minutes"
holds "  and what it needs" "$out" "needs  a folder"
holds "  and an open check" "$out" "open               make-it           It makes a thing (#2)"
lacks "  and no file without a title" "$out" "demo_test"

DEMO_NEEDS=no-such-tool DEMO_TOKEN='' kit '' run demo
check "a preflight that misses something fails" "$rc" 1
holds "  it names a tool" "$out" "MISSING  no-such-tool: install no-such-tool"
holds "  and a secret, in the same go" "$out" "MISSING  DEMO_TOKEN"
holds "  and counts" "$out" "2 missing. Nothing was made."
check "  and runs no check" "$(ls "$T/evidence" 2>/dev/null)" ""
DEMO_TOKEN=short kit '' preflight demo
holds "a secret too short to redact is refused" "$out" "MISSING  DEMO_TOKEN: a value of 8"
rm -rf "$T/state"

# The name, no second token, no to making, no to the look and what is seen.
kit 'moon\n\nn\nn\nan error with '"$(printf '%s' "$token" | sed 's/\\/\\\\/g; s/%/%%/g')"'\n' run demo
check "a run ends well when a check fails" "$rc" 0
check "a check that asserts passes" "$(told hello)" pass
check "a no before making skips" "$(told make-it)" skipped
check "  and makes nothing" "$(ls "$T/host")" ""
check "a no at a step fails" "$(told look)" fail
holds "  with what the person saw" "$(cat "$T/evidence/demo/look.txt")" "FAIL step 1: an error with [redacted]"
holds "  and an address with a port stays" "$(cat "$T/evidence/demo/look.txt")" "at http://localhost:3000/x"
holds "the evidence has a date" "$(cat "$T/evidence/demo/hello.txt")" "date: 20"
holds "  and the versions, redacted" "$(cat "$T/evidence/demo/hello.txt")" "demo: 1.0 for [redacted]"
holds "  the secret and its base64 are taken out" "$(cat "$T/evidence/demo/hello.txt")" "leaks [redacted] and [redacted]"
lacks "nothing on the screen has the secret" "$out" "$token"
check "no file has the secret" "$(grep -rlF -e "$token" -e "$(printf '%s' "$token" | base64)" "$T/evidence" "$T/state")" ""
holds "the end says what a failure means" "$out" "#3: the guide is wrong"
holds "  and how to open the pull request" "$out" "gh pr create --base main"
holds "  whose text has the results" "$(cat "$T/state/demo/pull-request.md")" "| It looks right | #3 | fail |"

kit '\ny\ny\n' run demo
lacks "going on leaves out what passed" "$out" "== hello"
check "  and does the rest" "$(told make-it) $(told look)" "pass pass"
check "  with the name as answered before" "$(sed -n 's/^DEMO_NAME=//p' "$T/state/demo/kept")" moon
kit '\n' run demo
holds "all passed: nothing runs" "$out" "Every check of demo has passed"
DEMO_ALONE=1 kit '\n' run demo hello look
holds "a check that can't run here is left out" "$out" "left out look: no maker here"
lacks "  and doesn't run" "$out" "== look"
holds "  while the others do" "$out" "== hello: pass"
DEMO_ALONE=1 kit '\n' run demo look
check "  with no other, that is an error" "$rc" 1
DEMO_FAIL=1 kit '\n' run demo hello
check "a named check runs again" "$(told hello)" fail
DEMO_BREAK=1 kit '\n' run demo hello
holds "a command that fails unasserted fails the check" "$out" "FAIL the check stopped before its end"
check "  in its evidence too" "$(told hello)" fail
kit '' run demo nope
check "an unknown check is refused" "$rc" 2
kit '' run nope
check "an unknown sitting is refused" "$rc" 2

# What a check hides itself: the redactor runs already, in another process.
cat >"$T/sittings/hides.sh" <<'HIDES'
#!/usr/bin/env bash
# title: Hides
# minutes: 1
# needs: nothing
# check: makes | #1 | It makes a secret | wrong
# check: after | #2 | The next one prints it | wrong
EVIDENCE_PART=${HIDES_ON:-}
preflight() { :; }
versions() { echo "made with $(cat "$HOST/../made")"; }
check_makes() {
  local s
  s=$(cat "$HOST/../made")
  echo "early $s"
  printf 'no newline'
  hide "$s"
  echo "late $s"
  (echo "nested $s") | redact | cat
}
check_after() { echo "next $(cat "$HOST/../made")"; }
HIDES
made=$(head -c 24 /dev/urandom | base64 | tr -dc A-Za-z0-9)
printf '%s' "$made" >"$T/made"
kit '' run hides
h=$T/evidence/hides/makes.txt
holds "what a check hides is taken out of what follows" "$out" "late [redacted]"
holds "  and of what it started" "$out" "nested [redacted]"
holds "  and nothing else is lost" "$out" "no newline"
lacks "  the word to the redactor stays unseen" "$out$(cat "$h")" "hide "
check "  no evidence holds it, even of before" "$(grep -rlF "$made" "$T/evidence" "$T/state")" ""
holds "  nor the next check's" "$(cat "$T/evidence/hides/after.txt")" "next [redacted]"
holds "  nor the versions" "$(cat "$h")" "made with [redacted]"

HIDES_ON=macos kit '' run hides after
holds "a part has its own evidence" "$(cat "$T/evidence/hides/macos/after.txt")" "result: pass"
holds "  its own results" "$out" "open     makes"
holds "  and its own branch" "$out" "test/361-manual-hides-macos"
HIDES_ON=macos kit ''
holds "  in the list too" "$out" "hides on macos: Hides"
check "  where the other's pass is none" "$(printf '%s\n' "$out" | grep -c 'open  *makes')" 1
rm "$T/sittings/hides.sh"

touch "$T/host/someone-elses"
DEMO_DOWN=1 kit '\ny\n' clean demo
check "a host that can't list is no clean host" "$rc" 1
kit '\nn\n' clean demo
check "clean deletes nothing on a no" "$(ls "$T/host" | tr '\n' ' ')" "someone-elses thopus-manual-a "
kit '\ny\n' clean demo
check "clean deletes its own and nothing else" "$(ls "$T/host")" someone-elses
holds "  and says so" "$out" "Nothing of demo is left."
MANUAL_TTY='' kit '' clean demo </dev/null
check "clean of nothing is fine" "$rc" 0

# The library by itself, in the bash under test.
lib() { "$SH" -c 'STATE=$1; . "$2/lib/manual.sh"; SECRETS=; eval "$3"' - "$T" "$HERE" "$1"; }
made() { head -c 200 /dev/urandom | base64 | tr -dc a-z0-9 | head -c "$1"; }
edge() { printf -- '-----%s RSA %s KEY-----\n' "$1" PRIVATE; }
g=$(printf 'gh%s_%s' p "$(head -c 40 /dev/urandom | base64 | tr -dc a-z0-9)aaaaaaaaaaaaaaaaaaaa")
check "a token nobody gave is taken out by its form" "$(echo "x $g y" | lib redact)" "x [redacted] y"
check "  and a header's" "$(echo "Authorization: Bearer $(made 24)" | lib redact)" "Authorization: Bearer [redacted]"
check "  and a URL's password" "$(echo "https://me:$(made 5)@host/x" | lib redact)" "https://me:[redacted]@host/x"
check "  and a private key" "$( (echo a; edge BEGIN; made 40; echo; edge END; echo b) | lib redact)" \
  "$(printf 'a\n[redacted private key]\nb')"
check "a secret inside another leaves nothing of it" \
  "$(echo 'x abcdefgh-long' | lib 'hide abcdefgh; hide abcdefgh-long; redact')" "x [redacted]"

# A host that gives no answer: curl fails and leaves no file.
printf '#!/bin/sh\ncat >/dev/null; printf 000; exit 7\n' >"$T/bin/curl"
chmod +x "$T/bin/curl"
check "http goes on without an answer" \
  "$(PATH="$T/bin:$PATH" lib 'set -e -o pipefail; http "" GET https://h/x; echo "$http_status [$http_headers] [$http_body]"' 2>&1)" "000 [] []"

# curl gets the token and the body on stdin alone.
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
printf '%s\n' "$*" >"$T/argv"; cat >"$T/stdin"
while [ $# -gt 0 ]; do [ "$1" != -o ] || echo '{"a": 1}' >"$2"; shift; done
printf 201
CURL
chmod +x "$T/bin/curl"
export T
check "http gives the status and the body" \
  "$(TOK=$token PATH="$T/bin:$PATH" lib 'http TOK POST https://h/x "{\"p\": \"s3cret\"}"; echo "$http_status $http_body"')" '201 {"a": 1}'
lacks "  with no token in the arguments" "$(cat "$T/argv")" "t&0k"
lacks "  nor the body" "$(cat "$T/argv")" s3cret
holds "  both on stdin, quoted" "$(cat "$T/stdin")" 'data-binary = "{\"p\": \"s3cret\"}"'
holds "  as a bearer token" "$(cat "$T/stdin")" 'Authorization: Bearer t&0k/en\"\\'
TOK=$token PATH="$T/bin:$PATH" lib 'http TOK=PRIVATE-TOKEN GET https://h/x'
lacks "  which no redirect takes elsewhere" " $(cat "$T/argv") " " -L "
holds "  or in the header asked for" "$(cat "$T/stdin")" 'header = "PRIVATE-TOKEN: t&0k'
check "git_as answers Git with the secret" \
  "$(TOK=$token lib 'printf "protocol=https\nhost=h\n\n" | git_as TOK me credential fill' | sed -n 's/^password=//p')" "$token"

# Every sitting of the kit keeps to the interface.
for f in "$HERE"/manual/*.sh; do
  [ -f "$f" ] && grep -q '^# title: ' "$f" || continue
  name=$(basename "$f" .sh)
  for key in minutes needs check; do
    check "$name has a $key line" "$(grep -c "^# $key: " "$f" | sed 's/^[1-9][0-9]*$/yes/')" yes
  done
  check "$name's checks have four fields" "$(sed -n 's/^# check: //p' "$f" | awk -F'|' 'NF != 4 || $4 ~ /^ *$/')" ""
  bad=$("$SH" -c '. "$1/lib/manual.sh"; . "$2"; [ "$(type -t preflight)" = function ] || echo preflight
    [ "$(type -t made)" = "$(type -t unmake)" ] || echo "made without unmake"
    for id in $(sed -n "s/^# check: *\([a-z0-9-]*\) *|.*/\1/p" "$2"); do
      [ "$(type -t "check_$(echo "$id" | tr - _)")" = function ] || echo "check_$id"; done' - "$HERE" "$f")
  check "$name defines what its header names" "$bad" ""
done
exit $fail
