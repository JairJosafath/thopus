#!/usr/bin/env bash
# Tests for hack/manual/gitlab.sh, the GitLab sitting (#361, #369), against a
# GitLab that is a fake curl, and a fake go and kubectl. What the Go tests it
# names do on GitLab is tested on the fake GitLab of make test
# (TestGroupHarness369).
# Run: hack/manual/gitlab_test.sh
T=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "${T:?}"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SH=${MANUAL_BASH:-bash} # another bash to run the sitting with, such as macOS's 3.2
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/lab/groups" "$T/k8s"
export T ROOT

# The fake GitLab. $T/lab/groups/ID holds a subgroup's path; ID.marked says it is on its way out.
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
config=$(cat) out='' method=GET url=''
while [ $# -gt 0 ]; do
  case $1 in
    -o) out=$2; shift 2 ;;
    -X) method=$2; shift 2 ;;
    -D) : >"$2"; shift 2 ;;
    -H | -w | -K | --connect-timeout | --max-time) shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
answer() { printf '%s' "$2" >"$out"; printf '%s' "$1"; exit 0; }
case $config in *"Bearer $LAB_TOKEN\""*) ;; *) answer 401 '{"message": "401 Unauthorized"}' ;; esac
sent=$(printf '%s\n' "$config" | sed -n 's/^data-binary = "\(.*\)"$/\1/p' | sed $'s/\\\\\\\\/\001/g; s/\\\\"/"/g; s/\\\\n/ /g; s/\001/\\\\/g')
path=${url#https://gitlab.com/api/v4} query=${url#*\?}
path=${path%%\?*}
G=$T/lab/groups
group() {
  jq -n --arg id "$1" --arg p "$(cat "$G/$1")" --arg m "$(cat "$G/$1.marked" 2>/dev/null)" \
    '{id: ($id | tonumber), path: $p, full_path: ("acme/" + $p), marked_for_deletion_on: (if $m == "" then null else $m end)}'
}
all() { for f in "$G"/*; do case $f in *.marked | *\*) ;; *) echo "${f##*/}" ;; esac; done; }
api='"api", "write_registry"' runner='[{"id": 1}]'
case "$method $path" in
  "GET /user") answer 200 '{"id": 3, "username": "ada"}' ;;
  "GET /version") answer 200 '{"version": "18.7.0"}' ;;
  "GET /personal_access_tokens/self") answer 200 "{\"scopes\": [${LAB_SCOPES:-$api}]}" ;;
  "GET /groups/acme") answer 200 '{"id": 7, "path": "acme"}' ;;
  "GET /groups/7/members/all/3") answer 200 "{\"access_level\": ${LAB_ROLE:-50}}" ;;
  "GET /namespaces/7") answer 200 "{\"plan\": \"${LAB_PLAN:-free}\"}" ;;
  "GET /groups/7/runners") answer 200 "${LAB_RUNNERS:-$runner}" ;;
  "GET /groups/7/projects") answer 200 "[${LAB_PROJECTS:-}]" ;;
  "GET /groups/7/subgroups") answer 200 "$(for id in $(all); do group "$id"; done | jq -s .)" ;;
  "GET /groups/acme%2F"*)
    for id in $(all); do [ "$(cat "$G/$id")" != "${path##*%2F}" ] || answer 200 "$(group "$id")"; done
    answer 404 '{"message": "404 Group Not Found"}' ;;
  "POST /groups") printf '%s' "$sent" | jq -r .path >"$G/41"; answer 201 '{"id": 41}' ;;
  "GET /groups/"*) [ ! -f "$G/${path##*/}" ] || answer 200 "$(group "${path##*/}")"; answer 404 '{}' ;;
  "DELETE /groups/"*)
    id=${path##*/}
    if [ ! -f "$G/$id.marked" ]; then
      was=$(cat "$G/$id"); echo "$was-deletion_scheduled-$id" >"$G/$id"; echo 2027-01-23 >"$G/$id.marked"
      answer 202 '{}'
    fi
    case $query in *permanently_remove=true*"full_path=acme%2F$(cat "$G/$id")") ;; *) answer 400 '{"message": "already marked"}' ;; esac
    [ -z "${LAB_KEEPS:-}" ] || answer 400 '{"message": "no"}'
    rm "${G:?}/${id:?}" "${G:?}/${id:?}.marked"; answer 202 '{}' ;;
  "GET /projects/"*/issues) answer 200 "$(cat "$T/lab/issues" 2>/dev/null || echo '[]')" ;;
  "POST /projects/"*/issues)
    echo "$path" >"$T/lab/filed"
    printf '[%s]' "$sent" | jq . >"$T/lab/issues" || answer 422 '{}'
    answer 201 '{"web_url": "https://gitlab.com/x/-/issues/1"}' ;;
  "GET /projects/"*/merge_requests) answer 200 '[{"iid": 2, "web_url": "https://gitlab.com/x/-/merge_requests/2", "merged_at": "2026-12-24", "sha": "abc"}]' ;;
  "GET /projects/"*/merge_requests/2) answer 200 '{"description": "Added round 1 to STAND-IN.md."}' ;;
  "GET /projects/"*/merge_requests/2/notes) answer 200 "[{\"system\": true, \"body\": \"approved\"}, {\"system\": false, \"body\": \"${LAB_REVIEW:-Stand-in review: fine.}\"}]" ;;
  "GET /projects/"*/merge_requests/2/pipelines) answer 200 "[{\"status\": \"${LAB_PIPELINE:-success}\"}]" ;;
  *) echo "the fake GitLab has no $method $path" >&2; answer 404 '{}' ;;
esac
CURL

# The fake go: a test it is asked for must exist.
cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$T/calls"
[ "$1" = test ] || { echo "go version fake"; exit 0; }
while [ "$1" != -run ]; do shift; done
names=$(sed -n 's/^func \(Test[A-Za-z0-9]*Integration\)(.*/\1/p' "$ROOT/internal/adapters/gitlab/"*_integration_test.go | grep -E "$2")
[ -n "$names" ] || { echo "no test $2"; exit 0; }
for n in $names; do
  echo "$n url=$THOPUS_GITLAB_URL group=$THOPUS_GITLAB_GROUP keep=${THOPUS_GITLAB_KEEP:-} token=$([ "$THOPUS_GITLAB_TOKEN" = "$LAB_TOKEN" ] && echo given)" >>"$T/tests"
  [ -z "${THOPUS_GITLAB_KEEP:-}" ] || echo "$THOPUS_GITLAB_KEEP" >"$T/lab/groups/40"
  echo "    said by the test: $THOPUS_GITLAB_TOKEN"
  echo "--- ${GO_RESULT:-PASS}: $n (0.00s)"
done
[ "${GO_RESULT:-PASS}" != FAIL ]
GO

# The fake kubectl: objects are files KIND-NAME; every condition but a Task's Progressing is True.
cat >"$T/bin/kubectl" <<'KUBE'
#!/usr/bin/env bash
echo "kubectl $*" >>"$T/calls"
[ "$1" != config ] || { echo kind-test; exit 0; }
[ "$1 $2 $3 $4" = "--context kind-test -n webshop" ] || { echo "wrong context: $*" >&2; exit 1; }
[ -z "${KUBE_DOWN:-}" ] || exit 1
shift 4
case "$1 $2" in
  "get crd" | "get project" | "get agent" | "auth can-i") exit 0 ;;
  "get deployments") echo ghcr.io/x/thopus:0.33.2 ;;
  "apply -f" | "create -f")
    doc=$(cat); printf '%s\n' "$doc" >>"$T/applied"
    printf '%s\n' "$doc" | awk 'function out() { if (k != "") print k "-" n; k = n = "" }
      /^---/ { out() } /^kind: / { k = tolower($2) } /"kind":/ { gsub(/[",]/, ""); k = tolower($2) }
      n == "" && /name: / { sub(/.*name: */, ""); sub(/}.*/, ""); n = $0 } n == "" && /"name": / { gsub(/[",]/, ""); n = $2 } END { out() }' |
      while read -r f; do touch "$T/k8s/$f"; echo "$f"; done ;;
  "delete "*) rm "${T:?}/k8s/${2:?}-${3:?}" && echo "$2 $3 deleted" ;;
  "get "*)
    case "$*" in
      "get "*" -o name")
        if [ "$3" = -o ]; then ls "$T/k8s" | sed -n "s|^$2-|$2/|p"; exit 0; fi
        [ "$2" = task ] || [ -e "$T/k8s/$2-$3" ] || exit 1 ;;
      *Progressing*) echo "${KUBE_PROGRESSING:-True Fine a message}" ;;
      *conditions*) echo "True Fine a message" ;;
      *"task"*phase*) echo "${KUBE_TASK:-Merged}" ;;
      *phase*) echo Idle ;;
      *) echo "$*" ;;
    esac ;;
esac
KUBE
chmod +x "$T/bin/"*

token=$(printf 'glp%s-%s' at "$(head -c 60 /dev/urandom | base64 | tr -dc A-Za-z0-9 | head -c 20)")
export LAB_TOKEN=$token MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty MANUAL_POLL=0 PATH="$T/bin:$PATH"
# sit ANSWERS ARG...: the sitting's output in $out, its exit code in $rc. Every setting comes from the environment.
sit() {
  printf '%b' "$1" >"$T/tty"
  shift
  out=$(THOPUS_GITLAB_URL=https://gitlab.com/ THOPUS_GITLAB_GROUP=acme THOPUS_GITLAB_TOKEN=${SIT_TOKEN-$token} GITLAB_PROJECT=webshop \
    MANUAL_CONTEXT=${CONTEXT-} "$SH" "$ROOT/hack/manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/gitlab/$1.txt" 2>/dev/null; }

LAB_SCOPES='"read_api"' LAB_ROLE=40 LAB_RUNNERS='[]' LAB_PROJECTS='{"path": "real-work"}' sit '' preflight gitlab
check "a preflight that misses something fails" "$rc" 1
holds "  the scopes" "$out" " api write_registry; make one at https://gitlab.com/-/user_settings/personal_access_tokens?name=thopus-manual&scopes=api,write_registry"
holds "  the role, in the same go" "$out" "ada is no owner of acme"
holds "  a runner" "$out" "a runner online for acme"
holds "  and a group in use" "$out" "acme has real-work"
SIT_TOKEN=$(printf 'glp%s-%s' at aaaaaaaaaaaaaaaaaaaa) sit '' preflight gitlab
holds "a token GitLab refuses" "$out" "answers 401"
sit '\n' preflight gitlab
check "the free tier will do" "$rc" 0
holds "  without the agents' path" "$out" "left out guide: the free tier"
LAB_PLAN=premium sit '\n' preflight gitlab
holds "a plan with the tokens has no refusal to show" "$out" "left out token-refused: plan premium"

sit 'n\n' run gitlab gate
check "nothing is made on a no" "$(told gate) $(cat "$T/tests" 2>/dev/null)" "skipped "
sit 'y\n' run gitlab gate release folder-release image token-refused
check "the Go tests' passes are the checks'" "$(for c in gate release folder-release image token-refused; do told "$c"; done | tr '\n' ' ')" "pass pass pass pass pass "
[ $fail = 0 ] || printf '%s\n' "$out"
check "  each its own, on the kept subgroup" "$(cut -d' ' -f1 "$T/tests" | tr '\n' ' ')$(tail -1 "$T/tests" | cut -d' ' -f2-)" \
  "TestUnitGateIntegration TestUnitReleaseIntegration TestUnitFolderReleaseIntegration TestUnitImageIntegration TestAgentTokenRefusalIntegration url=https://gitlab.com group=acme keep=thopus-manual-units token=given"
GO_RESULT=FAIL sit '' run gitlab gate
check "a test that fails fails" "$(told gate)" fail
GO_RESULT=SKIP sit '' run gitlab gate
check "a test that skips is no pass" "$(told gate)" skipped
: >"$T/tests"
sit 'y\n' run gitlab contracts
check "contracts runs every suite" "$(told contracts) $(grep -c 'ContractIntegration .*keep= ' "$T/tests")" \
  "pass $(cat "$ROOT/internal/adapters/gitlab/"*_integration_test.go | grep -c '^func Test.*ContractIntegration(')"
GO_RESULT=FAIL sit 'y\n' run gitlab contracts
check "  whose failure is the check's" "$(told contracts)" fail

export CONTEXT=kind-test
sit 'n\n' run gitlab guide-refused
lacks "nothing has reached the cluster on a no" "$(cat "$T/calls")" "apply"
KUBE_PROGRESSING="False NeedsProjectAccessTokens GitProvider thopus-manual-gitlab gives agents no credential: making a project access token for acme/thopus-manual-guide/thopus-manual-orders: HTTP 403" \
  sit 'y\ny\ny\n' run gitlab guide-refused
check "the Task's refusal passes" "$(told guide-refused)" pass
[ "$(told guide-refused)" = pass ] || printf '%s\n' "$out"
MANUAL_POLL=700 KUBE_PROGRESSING="False Waiting for something else" sit '' preflight gitlab guide-refused
check "  its preflight names the cluster" "$(printf '%s\n' "$out" | grep -c 'cluster kind-test, where these checks run: ghcr.io/x/thopus:0.33.2')" 1
check "  the issue is the page's own" "$(jq -r '.[0].description' "$T/lab/issues" | grep -q 'thopus-manual-orders total' && echo yes)" yes
check "  filed on the sitting's project" "$(cat "$T/lab/filed")" "/projects/acme%2Fthopus-manual-guide%2Fthopus-manual-orders/issues"
check "  the Secret holds the token" "$(sed -n '/^{/,/^}/p' "$T/applied" | jq -r '.stringData | .username + " " + .token')" "ada $token"
holds "  the GitProvider owns the sitting's subgroup" "$(cat "$T/applied")" "owner: acme/thopus-manual-guide"
lacks "  no Unit is on the chart's provider" "$(cat "$T/applied")" "name: gitea
"
lacks "  or has a deploy" "$(cat "$T/applied")" "target:"
export LAB_PLAN=premium
sit 'y\n' run gitlab guide
check "the guide's path passes on a paid plan" "$(told guide)" pass
[ "$(told guide)" = pass ] || printf '%s\n' "$out"
LAB_PIPELINE=failed sit 'y\n' run gitlab guide
check "  not without a green pipeline" "$(told guide)" fail
GITLAB_AGENT=stand-in sit '' run gitlab guide
check "the stand-in's path passes with nobody to look" "$(told guide)" pass
[ "$(told guide)" = pass ] || printf '%s\n' "$out"
lacks "  and doesn't say that somebody did" "$(cat "$T/evidence/gitlab/guide.txt")" "seen by a person"
LAB_REVIEW='Not yet.' GITLAB_AGENT=stand-in sit '' run gitlab guide
check "  not without its review" "$(told guide)" fail
KUBE_TASK=Failed sit 'n\n' run gitlab guide
check "  nor with a Task that failed" "$(told guide)" fail

leaked=$(grep -rlF -e "$token" "$T/evidence" "$T/state" "$T/calls")
check "no token in the evidence, the state or a command line" "$leaked" ""

echo real-work >"$T/lab/groups/50"; touch "$T/k8s/problem-webshop-core"
KUBE_DOWN=1 sit 'y\n' clean gitlab
check "clean waits for a cluster that doesn't answer" "$rc $(ls "$T/lab/groups" | tr '\n' ' ')" "1 40 41 50 "
LAB_KEEPS=1 sit 'y\n' clean gitlab
holds "clean says what GitLab keeps for a while" "$out" "GitLab keeps acme/thopus-manual-units-deletion_scheduled-40, marked for deletion"
check "  and is done with it" "$rc" 0
echo thopus-manual-units >"$T/lab/groups/42"; echo thopus-manual-x1 >"$T/lab/groups/43"
sit 'y\n' clean gitlab
check "clean leaves what isn't the sitting's" "$rc $(ls "$T/lab/groups" | tr '\n' ' ')$(cd "$T/k8s" && echo [!uct]*)" "0 40 40.marked 41 41.marked 50 problem-webshop-core"
[ "$rc" = 0 ] || printf '%s\n' "$out"
exit $fail
