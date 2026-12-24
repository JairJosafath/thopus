#!/usr/bin/env bash
# Tests for hack/manual/slack.sh (#254, #368) against a fake Slack (a curl
# that keeps its channels in a folder) and a go that only says what it was
# asked. The checks themselves run against slacktest in make test.
# Run: hack/manual/slack_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/channels"
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
config=$(cat) out='' url='' head=''
while [ $# -gt 0 ]; do
  case $1 in -o) out=$2; shift ;; -D) head=1; shift ;; https://*) url=$1 ;; esac
  shift
done
method=${url##*/api/}
echo "$method" >>"$T/calls"
case $method in
  auth.test)
    [ -z "$head" ] || printf 'HTTP/2 200\r\nX-OAuth-Scopes: %s\r\n\r\n' "$SCOPES"
    if [ -n "${REFUSED:-}" ]; then body='{"ok": false, "error": "invalid_auth"}'
    else body='{"ok": true, "url": "https://acme.slack.com/", "bot_id": "B1", "user_id": "U0BOT"}'; fi ;;
  users.conversations*)
    # A page of one, so that a second page has to be asked for.
    page=${method##*cursor=}
    body=$(ls "$T/channels" | jq -Rsc --argjson n "${page:-0}" 'split("\n")[:-1] | {ok: true,
      channels: [.[$n] // empty | {id: "ID-\(.)", name: .}],
      response_metadata: {next_cursor: (if length > $n + 1 then "\($n + 1)" else "" end)}}') ;;
  conversations.archive)
    rm "$T/channels/$(printf '%s' "$config" | sed -n 's/.*\\"ID-\([a-z0-9-]*\)\\".*/\1/p')"
    body='{"ok": true}' ;;
  *) body='{"ok": false, "error": "already_in_channel"}' ;;
esac
printf '%s' "$body" >"$out"
[ -n "$head" ] || printf 200
CURL
cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
test=$(printf '%s\n' "$@" | sed -n 's/^^\(.*\)\$$/\1/p')
echo "$test ${!#} person=$THOPUS_SITTING_PERSON gone=$THOPUS_SITTING_DEACTIVATED room=$THOPUS_SITTING_ROOM $([ "$THOPUS_SITTING_SLACK_TOKEN" = "$WANT_TOKEN" ] && echo token)" >>"$T/go"
touch "$T/channels/$THOPUS_SITTING_ROOM"
echo "=== RUN   $test"
case ${GO_SAYS:-pass} in
  pass) printf '    a_test.go:1: KEEP room=C1\n    a_test.go:2: KEEP empty=17.25\n    a_test.go:2: KEEP omitted=18.5\n--- PASS: %s (0.00s)\nok\n' "$test" ;;
  skip) printf -- '--- SKIP: %s (0.00s)\nok\n' "$test" ;;
  fail) printf -- '    a_test.go:9: refusedInviteCodes is wrong\n--- FAIL: %s (0.00s)\n' "$test"; exit 1 ;;
esac
GO
chmod +x "$T/bin/curl" "$T/bin/go"

token="xoxb-$(head -c 24 /dev/urandom | base64 | tr -dc a-zA-Z0-9)"
export T PATH="$T/bin:$PATH" SCOPES=groups:write,groups:read,groups:history,chat:write,reactions:write WANT_TOKEN=$token
export MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty SLACK_TOKEN=$token
kit() {
  printf "$1" >"$T/tty"
  shift
  out=$("$SH" "$HERE/../manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/slack/$1.txt" 2>/dev/null; }

SLACK_TOKEN='' kit '\n' preflight slack invites
holds "without a token it links to an app with the scopes" "$out" "https://api.slack.com/apps?new_app=1&manifest_json=%7B"
holds "  the guide's" "$out" "groups%3Ahistory"
SCOPES=groups:read kit 'U0ADA1234\n' preflight slack invites
check "a token without its scopes fails the preflight" "$rc" 1
for s in groups:write groups:history chat:write; do holds "  it names $s" "$out" "MISSING  scope $s"; done
holds "  and not one that is there" "$out" "ok       scope groups:read"
REFUSED=1 kit 'U0ADA1234\n' preflight slack invites
holds "a refused token says Slack's word" "$out" "MISSING  the token: Slack answers invalid_auth"
rm -rf "$T/state"
kit 'ada\n' preflight slack invites
holds "a name is no member ID" "$out" "ada is no member ID"
check "nothing was made so far" "$(ls "$T/channels")" ""

kit 'U0ADA1234\n\nn\n' run slack invites deactivated
check "a no makes nothing" "$(ls "$T/channels")$(cat "$T/go" 2>/dev/null)" ""
check "  and skips" "$(told invites) $(told deactivated)" "skipped skipped"
holds "  deactivated says how to have such a member" "$out" "deactivate it under Manage members"

# Yes to the channel, then two looks at a message.
kit '\ny\ny\ny\n' run slack
check "the checks pass" "$(told invites) $(told deactivated) $(told update) $(told update-omitted)" "pass skipped pass pass"
check "one channel is made for all of them" "$(ls "$T/channels" | grep -c '^thopus-manual-[0-9]*$')" 1
holds "the adapter's test gets the token, the room and the person" "$(cat "$T/go")" \
  "TestSittingInvites ./internal/adapters/slack/ person=U0ADA1234 gone= room=$(ls "$T/channels") token"
holds "a person looks at the message, by its address" "$out" "https://acme.slack.com/archives/C1/p1725"
lacks "no token in the evidence" "$(cat "$T"/evidence/slack/*)$out" "$token"
SLACK_DEACTIVATED=U0GONE123 kit '' run slack deactivated
check "a deactivated member is checked once there is one" "$(told deactivated)" pass
GO_SAYS=skip kit '' run slack invites
check "a test that skipped is no pass" "$(told invites)" fail
GO_SAYS=fail kit '' run slack invites
check "a test that failed fails" "$(told invites)" fail
holds "  with its words in the evidence" "$(cat "$T/evidence/slack/invites.txt")" "refusedInviteCodes is wrong"

touch "$T/channels/a-channel-of-theirs" "$T/channels/thopus-manual-2"
kit 'y\n' clean slack
check "clean archives its own on every page, and nothing else" "$(ls "$T/channels")" a-channel-of-theirs
exit $fail
