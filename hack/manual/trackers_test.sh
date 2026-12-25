#!/usr/bin/env bash
# Tests for hack/manual/trackers.sh (#227, #370) against a fake Linear and a
# fake Jira (a curl that keeps their items in a folder) and a go that only says
# what it was asked. The checks themselves run against the fakes in make test.
# Run: hack/manual/trackers_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/linear" "$T/jira"
# An item is a file named by its number (Linear: TEAM-NUMBER) that holds its
# title; teams and labels are files too. An ID is its file's name.
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
config=$(cat) out='' url='' method=GET
printf '%s\n' "$*" >>"$T/argv"
while [ $# -gt 0 ]; do
  case $1 in -o) out=$2; shift ;; -D) echo HTTP/2 >"$2"; shift ;; -X) method=$2; shift ;; https://*) url=$1 ;; esac
  shift
done
sent=$(printf '%s\n' "$config" | sed -n 's/^data[a-z-]* = //p' | head -n 1 | jq -r . 2>/dev/null)
var() { printf '%s' "$sent" | jq -r ".variables.$1 // empty"; }
status=200 body='{}'
next() { n=$(($(cat "$T/number" 2>/dev/null || echo 0) + 1)); echo "$n" >"$T/number"; }
# items FILTER: the items whose title FILTER (a pattern) takes, as Linear's nodes.
items() {
  for f in "$T"/linear/*-*; do
    [ -f "$f" ] || continue
    case $(cat "$f") in $1) ;; *) continue ;; esac
    k=${f##*/}
    case $k in $2) ;; *) continue ;; esac
    jq -nc --arg k "$k" --arg t "$(cat "$f")" --arg was "$(cat "$T/was-$k" 2>/dev/null)" \
      '{id: $k, identifier: $k, title: $t, number: ($k | split("-")[1] | tonumber), previousIdentifiers: [$was | select(. != "")]}'
  done | jq -sc .
}
linear() {
  query=$(printf '%s' "$sent" | jq -r .query | tr '\n' ' ')
  own=$(cat "$T/team" 2>/dev/null)
  case $query in
    *'viewer { admin }'*)
      body=$(jq -nc --argjson admin "${ADMIN:-true}" --arg teams "${TEAMS:-ENG}" --arg own "$own" '{data: {viewer: {admin: $admin},
        organization: {name: "Acme", urlKey: "acme", subscription: null},
        teams: {nodes: ([$teams | split(" ")[] | {key: ., name: "Team \(.)"}] + [$own | select(. != "") | {key: ., name: "thopus-manual"}])}}}') ;;
    *'issueDelete(id: "0000'*)
      body='{"errors": [{"message": "Entity not found", "extensions": {"type": "invalid input", "code": "INPUT_ERROR"}}]}'
      [ -z "${READS:-}" ] || body='{"errors": [{"message": "no", "extensions": {"type": "forbidden", "code": "FORBIDDEN"}}]}' ;;
    *teamCreate*) var k >"$T/team"; body=$(jq -nc --arg k "$(var k)" '{data: {teamCreate: {team: {id: "team", key: $k}}}}') ;;
    *teamUpdate*)
      for f in "$T/linear/$own"-*; do mv "$f" "$T/linear/$(var k)-${f##*-}"; done
      var k >"$T/team" ;;
    *teamDelete*) rm "$T/team"; body='{"data": {"teamDelete": {"success": true}}}' ;;
    *issueLabelCreate*) var n >"$T/label"; body='{"data": {"issueLabelCreate": {"issueLabel": {"id": "label"}}}}' ;;
    *issueLabelDelete*) rm "$T/label"; body='{"data": {"issueLabelDelete": {"success": true}}}' ;;
    *issueCreate*) next; var n >"$T/linear/$own-$n"
      body=$(jq -nc --arg k "$own-$n" --argjson n "$n" '{data: {issueCreate: {issue: {id: $k, number: $n}}}}') ;;
    *issueUpdate*) next; mv "$T/linear/$(var i)" "$T/linear/$(var t)-$n"; var i >"$T/was-$(var t)-$n"
      body=$(jq -nc --arg k "$(var t)-$n" --argjson n "$n" '{data: {issueUpdate: {issue: {number: $n, identifier: $k}}}}') ;;
    *issueDelete*) rm "$T/linear/$(var i)"; body='{"data": {"issueDelete": {"success": true}}}' ;;
    *'teams(filter: {key:'*) body=$(jq -nc --arg k "$(var k)" '{data: {teams: {nodes: [{id: $k}]}}}') ;;
    *'issueLabels('*'teams('*)
      body=$(jq -nc --argjson i "$(items 'thopus-manual*' '*')" --arg own "$own" --arg l "$(cat "$T/label" 2>/dev/null)" '{data: {issues: {nodes: $i},
        issueLabels: {nodes: [$l | select(. != "") | {id: "label", name: .}]},
        teams: {nodes: [$own | select(. != "") | {id: "team", key: ., name: "thopus-manual"}]}}}') ;;
    *'teams('*) body=$(jq -nc --arg k "$own" '{data: {teams: {nodes: [$k | select(. != "") | {id: "team", key: .}]}}}') ;;
    *'issueLabels('*) body='{"data": {"issueLabels": {"nodes": []}}}'
      [ ! -f "$T/label" ] || body='{"data": {"issueLabels": {"nodes": [{"id": "label"}]}}}' ;;
    *'issues('*) team=$(var k); body=$(jq -nc --argjson i "$(items "$(var n)" "${team:-$own}-*")" '{data: {issues: {nodes: $i}}}') ;;
  esac
}
jira() {
  path=${url#*/rest/api/3}
  key=${path#/issue/} key=${key%%\?*}
  case "$method $path" in
    'GET /myself') ;;
    'GET /mypermissions'*) body='{"permissions": {"BROWSE_PROJECTS": {"havePermission": true}, "CREATE_ISSUES": {"havePermission": true},
      "ADD_COMMENTS": {"havePermission": true}, "TRANSITION_ISSUES": {"havePermission": true}, "DELETE_ISSUES": {"havePermission": '"${DELETES:-true}"'}}}' ;;
    'GET /issue/createmeta/'*) body='{"issueTypes": [{"id": "1", "name": "Epic"}, {"id": "2", "name": "Task"}, {"id": "3", "name": "Sub", "subtask": true}]}' ;;
    'GET /search/jql'*) body=$(ls "$T/jira" | jq -Rc '{key: .}' | jq -sc '{issues: .}') ;;
    'POST /issue')
      if [ -n "${READS:-}" ]; then status=401 body='{"message": "Unauthorized; scope does not match"}'
      elif [ "$sent" = '{"fields": {}}' ]; then status=400 body='{"errors": {"project": "Specify a valid project ID or key"}}'
      else
        next
        printf '%s' "$sent" | jq -r '"\(.fields.issuetype.id) \(.fields.labels[0])"' >>"$T/filed"
        printf '%s' "$sent" | jq -r .fields.summary >"$T/jira/TM-$n"
        status=201 body="{\"key\": \"TM-$n\"}"
      fi ;;
    'GET /issue/'*)
      if [ -f "$T/jira/$key" ]; then
        body=$(jq -nc --arg s "$(cat "$T/jira/$key")" '{fields: {summary: $s, status: {statusCategory: {key: "new"}}}}')
      else status=404; fi ;;
    'DELETE /issue/'*) status=204; rm "$T/jira/$key" || status=404 ;;
  esac
}
case $url in
  https://api.linear.app/graphql) linear ;;
  */_edge/tenant_info) body='{"cloudId": "cloud-1"}' ;;
  https://api.atlassian.com/ex/jira/cloud-1/*) jira ;;
  *) status=404 ;;
esac
printf '%s' "$body" >"$out"
printf %s "$status"
CURL
cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$T/argv"
test=$(printf '%s\n' "$@" | sed -n 's/^^\(.*\)\$$/\1/p')
echo "$test ${!#} $(env | grep '^THOPUS_SITTING_' | grep -v -e _KEY= -e _TOKEN= | sort | tr '\n' ' ')" >>"$T/go"
[ "${GO_SAYS:-pass}" = pass ] || { printf -- '--- FAIL: %s (0.00s)\n' "$test"; exit 1; }
printf -- '--- PASS: %s (0.00s)\nok\n' "$test"
GO
chmod +x "$T/bin/curl" "$T/bin/go"

rand() { head -c 24 /dev/urandom | base64 | tr -dc a-zA-Z0-9; }
linear="lin_api_$(rand)" second="lin_api_$(rand)" jira="ATATT$(rand)" reads="ATATT$(rand)"
export T PATH="$T/bin:$PATH" MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty
export LINEAR_KEY='' JIRA_TOKEN=''
kit() {
  printf "$1" >"$T/tty"
  shift
  out=$("$SH" "$HERE/../manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/trackers/$1.txt" 2>/dev/null; }
# went TEST: what go was told by its last run of TEST.
went() { grep "^$1 .*/$2/" "$T/go" | tail -n 1; }
number() { grep -lx "thopus-manual $2" "$T/$1"/* | sed 's/.*-//'; }

kit '\n\n' preflight trackers
check "with neither tracker the preflight fails" "$rc" 1
holds "  and says so" "$out" "MISSING  a tracker"

export LINEAR_KEY=$linear
ADMIN=false READS=1 kit '\n' preflight trackers linear-requests
holds "a member's key is refused" "$out" "MISSING  an admin's key"
holds "a key that only reads is refused" "$out" "MISSING  Linear's key may write"
TEAMS='ENG OPS' kit '\n' preflight trackers linear-requests
holds "a free workspace with two teams has no room" "$out" "MISSING  room for a team"
kit 'NOPE\n\n' preflight trackers linear-moved
holds "an unknown team is refused" "$out" "there is no team NOPE; there are: ENG"
check "nothing was made so far" "$(ls "$T/linear")$(cat "$T/team" 2>/dev/null)" ""

LINEAR_RESTRICTED_KEY=$second LINEAR_OTHER_TEAM=ENG kit 'y\n' run trackers linear-errors linear-requests linear-marker linear-moved linear-restricted
for c in errors requests marker moved restricted; do check "linear-$c passes" "$(told "linear-$c")" pass; done
team=$(cat "$T/team")
check "the label holds &" "$(cat "$T/label")" "thopus-manual R&D"
holds "the requests go by their numbers" "$(went TestSittingRequests linear)" \
  "THOPUS_SITTING_COMPLETE=$(number linear 'to complete') THOPUS_SITTING_DECLINE=$(number linear 'to turn down') THOPUS_SITTING_DELETED=1 THOPUS_SITTING_LABEL=thopus-manual R&D THOPUS_SITTING_OPEN=$(number linear open) THOPUS_SITTING_TEAM=$team"
holds "two requests wait for the UI" "$out" "accept $(number linear 'accept me') and decline $(number linear 'decline me')"
moved=$(sed "s/.*-//" "$T"/was-ENG-*)
holds "the moved item goes by the number it had" "$(went TestSittingMoved linear)" "THOPUS_SITTING_MOVED=$moved "
holds "  and the restricted key gets the one it has" "$(went TestSittingRestricted linear)" "THOPUS_SITTING_OTHER=$(number linear moved) "
check "  and it is moved once" "$(ls "$T"/was-* | wc -l | tr -d ' ')" 1

kit '' run trackers linear-renamed
check "linear-renamed passes" "$(told linear-renamed)" pass
holds "  with the old key and the new one" "$(went TestSittingRenamed linear)" \
  "THOPUS_SITTING_OLD_TEAM=$team THOPUS_SITTING_OPEN=$(number linear open) THOPUS_SITTING_TEAM=$(cat "$T/team") "
kit '\n' run trackers linear-restricted
check "without a second key its check is skipped" "$(told linear-restricted)" skipped
GO_SAYS=fail kit '' run trackers linear-marker
check "a test that failed fails" "$(told linear-marker)" fail
holds "  and says what is wrong then" "$out" "MarkersLast"

export LINEAR_KEY='' JIRA_TOKEN=$jira JIRA_SITE=https://acme.atlassian.net/ JIRA_EMAIL=ada@example.com JIRA_PROJECT=TM
READS=1 DELETES=false kit '' preflight trackers jira-requests
holds "a Jira token without a scope is told which" "$out" "MISSING  the token's scope write:jira-work"
holds "  and a permission by its name" "$out" "MISSING  the permission DELETE_ISSUES in TM"
JIRA_READ_TOKEN=$reads kit 'y\n' run trackers jira-errors jira-requests jira-marker jira-scopes
for c in errors requests marker scopes; do check "jira-$c passes" "$(told "jira-$c")" pass; done
check "its items are tasks with a label that holds &" "$(sort -u "$T/filed")" "2 thopus-manual-R&D"
holds "the open item goes by its number" "$(went TestSittingMarker jira)" "THOPUS_SITTING_OPEN=$(number jira open) "
holds "  the site as given but for the slash" "$(went TestSittingMarker jira)" "THOPUS_SITTING_SITE=https://acme.atlassian.net "
holds "two of its requests wait for the UI" "$out" "accept $(number jira 'accept me') and decline $(number jira 'decline me')"

seen=$(cat "$T"/evidence/trackers/* "$T/argv" "$T"/state/* 2>/dev/null)
for s in "$linear" "$second" "$jira" "$reads" "$(printf %s "ada@example.com:$jira" | base64 | tr -d '\n')"; do
  lacks "no secret in the evidence, an argument or a file" "$seen" "$s"
done
lacks "no address in the evidence" "$(cat "$T"/evidence/trackers/*)" ada@example.com

echo "Something of theirs" | tee "$T/linear/ENG-900" >"$T/jira/TM-900"
echo "About thopus-manual" >"$T/jira/TM-901"
export LINEAR_KEY=$linear
kit 'y\n' clean trackers
check "clean takes its own items and leaves theirs" "$(cd "$T" && echo linear/* jira/*)" "linear/ENG-900 jira/TM-900 jira/TM-901"
check "  and its team and label go" "$(cat "$T/team" "$T/label" 2>/dev/null)" ""
exit $fail
