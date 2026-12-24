#!/usr/bin/env bash
# Tests for hack/manual/github.sh, the GitHub sitting (#361), against a GitHub
# that is a fake curl with bare repositories beside it, whose runner makes a
# tag's release the moment someone asks for its run; and a fake go, make and
# kubectl. What the sitting asks GitHub through the adapter is tested in
# internal/adapters/github/github_manual_integration_test.go.
# Run: hack/manual/github_test.sh
T=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SH=${MANUAL_BASH:-bash} # another bash to run the sitting with, such as macOS's 3.2
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/hub/repos" "$T/git/acme" "$T/k8s"
export T ROOT

# The fake GitHub. $T/hub/repos/NAME/ has a repository's runs, release and more.
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
config=$(cat) out='' headers='' method=GET url=''
while [ $# -gt 0 ]; do
  case $1 in
    -o) out=$2; shift 2 ;;
    -D) headers=$2; shift 2 ;;
    -X) method=$2; shift 2 ;;
    -H | -w | -K | --connect-timeout | --max-time) shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
[ -z "$headers" ] || printf 'X-OAuth-Scopes: %s\r\n' "${HUB_SCOPES-repo, workflow, delete_repo, write:packages, delete:packages, admin:org, admin:org_hook}" >"$headers"
answer() { printf '%s' "$2" >"$out"; printf '%s' "$1"; exit 0; }
case $config in *"Bearer $HUB_TOKEN\""*) ;; *) answer 401 '{"message": "Bad credentials"}' ;; esac
sent=$(printf '%s\n' "$config" | sed -n 's/^data-binary = "\(.*\)"$/\1/p' | sed $'s/\\\\\\\\/\001/g; s/\\\\"/"/g; s/\\\\n/ /g; s/\001/\\\\/g')
path=${url#https://api.github.com} query=${url#*\?}
path=${path%%\?*}
H=$T/hub
IFS=/ read -r _ kind owner name rest <<<"$path"
R=$H/repos/$name
next() { local n; n=$(($(cat "$H/n" 2>/dev/null || echo 100) + 1)); echo "$n" >"$H/n"; echo "$n"; }
sum() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }
# asset FILE NAME: FILE as NAME of the release, in place of the one there.
asset() { [ -n "${HUB_KEEPS:-}" ] && ls "$R/assets/"*"-$2" >/dev/null 2>&1 && return; rm -f "$R/assets/"*"-$2"; cp "$1" "$R/assets/$(next)-$2"; }
# release: what the run of a tag leaves behind.
release() {
  local w=$R/work digest f
  rm -rf "$w"; mkdir -p "$w/blobs/sha256" "$R/assets"
  case $name in
    *-go) for f in go_linux_amd64 go_windows_amd64.exe; do echo "$f $(next)" >"$w/$f"; asset "$w/$f" "$f"; echo "$(sum "$w/$f")  $f"; done >"$w/SHA256SUMS"
      asset "$w/SHA256SUMS" SHA256SUMS; return ;;
  esac
  jq -n --arg s "https://github.com/$owner/$name" --arg n "$(next)" '{annotations: {"org.opencontainers.image.source": $s, n: $n},
    manifests: [{platform: {os: "linux", architecture: "arm64"}}, {platform: {os: "linux", architecture: "amd64"}}, {platform: {os: "unknown", architecture: "unknown"}}]}' >"$w/index"
  digest=$(sum "$w/index"); mv "$w/index" "$w/blobs/sha256/$digest"; echo "$digest" >"$R/built"
  jq -n --arg d "sha256:$digest" '{manifests: [{digest: $d}]}' >"$w/index.json"
  tar -cf "$w/a.tar" -C "$w" index.json blobs; asset "$w/a.tar" "$name-v0.1.0.oci.tar"
  case $name in *-operator)
    [ -n "${HUB_FORGETS:-}" ] || [ ! -f "$H/package" ] || digest=$(cat "$H/package")
    echo "image: ghcr.io/$owner/$name@sha256:$digest" >"$w/install.yaml"; asset "$w/install.yaml" install.yaml ;;
  esac
}
run() { jq -n --arg id "$1" --arg n "$2" --arg s "$3" --argjson a "$4" --arg c "${HUB_CONCLUSION:-success}" \
  '{id: ($id | tonumber), name: $n, head_sha: $s, run_attempt: $a, status: "completed", conclusion: $c}'; }
case "$method $path" in
  "GET /user") answer 200 '{"login": "ada"}' ;;
  "GET /orgs/acme") answer 200 "{\"plan\": {\"name\": \"${HUB_PLAN:-team}\"}}" ;;
  "GET /user/memberships/orgs/acme") answer 200 '{"role": "admin"}' ;;
  "GET /orgs/acme/actions/permissions") answer 200 '{"enabled_repositories": "all", "allowed_actions": "all"}' ;;
  "GET /orgs/acme/repos") answer 200 "$(ls "$H/repos" | jq -Rn '[inputs | {name: .}]')" ;;
  "POST /orgs/acme/repos")
    name=$(printf '%s' "$sent" | jq -r .name)
    mkdir -p "$H/repos/$name"; printf '%s' "$sent" >"$H/repos/$name/made"
    git init -q --bare "$T/git/acme/$name.git"; git -C "$T/git/acme/$name.git" symbolic-ref HEAD refs/heads/main; answer 201 '{}' ;;
  "GET /orgs/acme/packages/container/"*) [ -f "$H/package" ] && answer 200 '{}'; answer 404 '{}' ;;
  "DELETE /orgs/acme/packages/container/"*) rm "$H/package"; answer 204 '' ;;
esac
[ "$kind" = repos ] && [ -d "$R" ] || answer 404 '{"message": "Not Found"}'
case "$method $rest" in
  "GET ") answer 200 '{}' ;;
  "DELETE ") rm -rf "$R" "$T/git/acme/$name.git"; answer 204 '' ;;
  "GET actions/runs")
    sha=$(printf '%s' "$query" | sed 's/.*head_sha=\([0-9a-f]*\).*/\1/')
    if [ ! -f "$R/runs-$sha" ]; then
      release
      for w in release image manual-registry; do i=$(next); run "$i" "$w" "$sha" 1 >"$R/run-$i"; cat "$R/run-$i"; done >"$R/runs-$sha"
    fi
    answer 200 "$(jq -s '{workflow_runs: .}' "$R/runs-$sha")" ;;
  "GET actions/runs/"*/jobs) answer 200 '{"jobs": [{"id": 7, "conclusion": "failure"}]}' ;;
  "GET actions/jobs/7/logs")
    code=404; [ ! -f "$H/package" ] || code=200
    answer 200 "2026-12-24T10:00:00.1234567Z the registry answers ${HUB_REGISTRY:-$code} for v0.1.0, with a bearer token: yes" ;;
  "GET actions/runs/"*) answer 200 "$(cat "$R/run-${rest##*/}")" ;;
  "POST actions/runs/"*/rerun)
    i=${rest%/rerun} i=${i##*/}; f=$(cat "$R/run-$i")
    printf '%s' "$f" | jq '.run_attempt += 1' >"$R/run-$i"
    [ "$(printf '%s' "$f" | jq -r .name)" != release ] || release
    answer 201 '{}' ;;
  "GET releases/tags/v0.1.0")
    [ -d "$R/assets" ] || answer 404 '{}'
    answer 200 "$(ls "$R/assets" | jq -Rn '{assets: [inputs | capture("^(?<id>[0-9]+)-(?<name>.*)$")]}')" ;;
  "GET releases/assets/"*) cp "$R/assets/${rest##*/}"-* "$out"; printf 200 ;;
  "GET commits/"*/check-runs) answer 200 "{\"check_runs\": [{\"name\": \"${HUB_CHECK:-check}\", \"status\": \"completed\", \"conclusion\": \"success\"}]}" ;;
  "GET issues") answer 200 "$(cat "$R/issues" 2>/dev/null || echo '[]')" ;;
  "POST issues") printf '[%s]' "$sent" | jq . >"$R/issues" || answer 422 '{}'; answer 201 '{"html_url": "https://github.com/acme/x/issues/1"}' ;;
  "GET pulls") answer 200 '[{"html_url": "https://github.com/acme/x/pull/2", "title": "Total an order", "merged_at": "2026-12-24", "head": {"sha": "abc"}}]' ;;
  "GET actions/secrets/THOPUS_READ_TOKEN") [ -z "${HUB_NO_SECRET:-}" ] && answer 200 '{}'; answer 404 '{}' ;;
  *) echo "the fake GitHub has no $method $path" >&2; answer 404 '{}' ;;
esac
CURL

# The fake go: hack/render with templates that must exist, adopt, and a test that must exist.
cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$T/calls"
case "$1 $2" in
  "version ") echo "go version fake" ;;
  "run ./hack/render")
    while [ $# -gt 0 ]; do
      case $1 in -out) out=$2 ;; [A-Z]*=*) [ -d "$ROOT/templates/${1#*=}" ] || { echo "no template $1"; exit 1; } ;; esac
      shift
    done
    [ ! -e "$out" ] || { echo "$out exists"; exit 1; }
    mkdir -p "$out/.github/workflows"; echo "unit: x" >"$out/.thopus.yaml" ;;
  "run ./cmd/thopus-session")
    while [ $# -gt 0 ]; do case $1 in --dir) dir=$2 ;; esac; shift; done
    git -C "$dir" config --get remote.origin.url >"$T/origin"
    echo "project: webshop" >"$dir/.thopus.yaml"
    echo "The model names the CI checks as they are on github; --host names another Git host." >&2
    printf '# a model\nkind: Problem\nmetadata:\n  name: thopus-manual-adopt\n---\nkind: Unit\nmetadata:\n  name: thopus-manual-python\nspec:\n  checkContexts:\n  - "check*"\n---\n# Start small\nkind: Crew\n' ;;
  "test "*)
    name=$(printf '%s\n' "$@" | sed -n 's/^^\(.*\)\$$/\1/p')
    grep -q "^func $name(" "$ROOT/internal/adapters/github/github_manual_integration_test.go" || { echo "no test $name"; exit 1; }
    echo "$name org=$THOPUS_GITHUB_ORG unseen=${THOPUS_GITHUB_UNSEEN:-} token=$([ "$THOPUS_GITHUB_TOKEN" = "$HUB_TOKEN" ] && echo given)" >>"$T/tests"
    [ "$name" != TestManualPublishIntegration ] || cp "$T/hub/repos/thopus-manual-operator/built" "$T/hub/package"
    echo "--- ${GO_RESULT:-PASS}: $name (0.00s)" ;;
esac
GO
cat >"$T/bin/make" <<'MAKE'
#!/usr/bin/env bash
echo "make $*" >>"$T/calls"
printf -- '--- PASS: A (0s)\n    --- SKIP: A/b (0s)\n'
exit "${MAKE_RC:-0}"
MAKE
# The fake kubectl: objects are files KIND-NAME; every condition is True.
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
  "delete "*) rm "$T/k8s/$2-$3" && echo "$2 $3 deleted" ;;
  "get "*)
    case "$*" in
      "get "*" -o name") case $2 in
          */* | problem | gitprovider | secret | unit | task) ;; esac
        if [ "$3" = -o ]; then ls "$T/k8s" | sed -n "s|^$2-|$2/|p"; exit 0; fi
        [ "$2" = task ] || [ -e "$T/k8s/$2-$3" ] || exit 1 ;;
      *repositoryURL*) echo https://github.com/acme/thopus-manual-shared ;;
      *conditions*) [ -n "${KUBE_REASON:-}" ] && echo "False $KUBE_REASON a message" || echo "True Fine a message" ;;
      *"task"*phase*) echo "${KUBE_TASK:-Merged}" ;;
      *phase*) echo Idle ;;
      *) echo "$*" ;;
    esac ;;
esac
KUBE
chmod +x "$T/bin/"*

token=$(printf 'gh%s_%s' p "$(head -c 60 /dev/urandom | base64 | tr -dc A-Za-z0-9 | head -c 36)")
edge() { printf -- '-----%s RSA %s KEY-----\n' "$1" PRIVATE; }
{ edge BEGIN; head -c 90 /dev/urandom | base64; edge END; } >"$T/app.pem"
keyline=$(sed -n 2p "$T/app.pem")
export HUB_TOKEN=$token MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty MANUAL_POLL=0 PATH="$T/bin:$PATH"
# Git reaches github.com's addresses in $T/git, whatever Git the person has set up.
export GIT_CONFIG_GLOBAL=$T/gitconfig GIT_CONFIG_NOSYSTEM=1
git config --file "$T/gitconfig" "url.$T/git/.insteadOf" https://github.com/
for name in thopus-manual-go thopus-manual-operator v0.1.0; do
  check "the Go tests know $name" "$(grep -c "= \"$name\"" "$ROOT/internal/adapters/github/github_manual_integration_test.go")" 1
done
# sit ANSWERS ARG...: the sitting's output in $out, its exit code in $rc. Every setting comes from the environment.
sit() {
  printf '%b' "$1" >"$T/tty"
  shift
  out=$(THOPUS_GITHUB_ORG=acme THOPUS_GITHUB_URL=https://github.com THOPUS_GITHUB_TOKEN=${SIT_TOKEN-$token} GITHUB_PROJECT=webshop \
    THOPUS_GITHUB_APP_ID=${APP-} THOPUS_GITHUB_APP_KEY_FILE=${APP:+$T/app.pem} MANUAL_CONTEXT=${CONTEXT-} "$SH" "$ROOT/hack/manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/evidence/github/$1.txt" 2>/dev/null; }
evidence() { cat "$T/evidence/github/$1.txt"; }

HUB_SCOPES="repo" HUB_PLAN=free sit '' preflight github
check "a preflight that misses something fails" "$rc" 1
holds "  the scopes" "$out" "workflow delete_repo write:packages"
holds "  with the link that makes the token" "$out" "settings/tokens/new?description=thopus-manual&scopes=repo,workflow"
holds "  the plan, in the same go" "$out" "acme is on Free, and needs Team"
holds "  and says what is left out without a cluster" "$out" "left out guide"
holds "  with the guide's own link for the App" "$out" "https://github.com/organizations/acme/settings/apps/new?name=thopus-agents-acme&"
SIT_TOKEN=$(printf 'gh%s_%s' p aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) sit '' preflight github
holds "a token GitHub refuses" "$out" "answers 401"

sit '' run github answers
check "answers runs the Go test" "$(told answers) $(cat "$T/tests")" \
  "pass TestManualAnswersIntegration org=acme unseen=github/github token=given"
GO_RESULT=SKIP sit '' run github answers
check "  and a skipped one is no pass" "$(told answers)" fail

sit '\n\nn\n' run github contracts # no App, twice
check "contracts asks first" "$(told contracts) $(grep -c ^make "$T/calls")" "skipped 0"
sit '\n\ny\n' run github contracts
check "  then runs make test-github" "$(told contracts)" pass
MAKE_RC=2 sit '\n\ny\n' run github contracts
check "  whose failure is the check's" "$(told contracts)" fail

sit 'n\n' run github release-go
check "nothing is made on a no" "$(told release-go) $(ls "$T/hub/repos")" "skipped "
sit 'y\ny\ny\n' run github release-python release-go release-operator
check "the three releases pass" "$(told release-python) $(told release-go) $(told release-operator)" "pass pass pass"
[ $fail = 0 ] || printf '%s\n' "$out"
check "  in private repositories" "$(cat "$T/hub/repos/"*/made | jq -r .private | sort -u)" true
holds "  replaced by the second run" "$(evidence release-go)" "files of the first run that stayed: 0"
holds "  with what the registry said" "$(evidence release-operator)" "for a tag that is not there: the registry answers 404"
holds "  before and after the push" "$(evidence release-operator)" "for the tag thopus pushed: the registry answers 200"
holds "  pushed by the adapter" "$(cat "$T/tests")" "TestManualPublishIntegration org=acme"
sit '' preflight github contracts
holds "contracts is left out while the organization holds repositories" "$out" "left out contracts: acme holds thopus-manual-go"

HUB_KEEPS=1 sit '' run github release-go
check "a file that a second run leaves fails" "$(told release-go)" fail
HUB_CONCLUSION=failure sit '' run github release-python
check "a run that fails fails" "$(told release-python)" fail
holds "  with the end of its log" "$(evidence release-python)" "the registry answers"
HUB_FORGETS=1 sit 'y\n' run github release-operator
check "an install.yaml that names an image the registry lacks fails" "$(told release-operator)" fail
HUB_REGISTRY=500 sit 'y\n' run github release-operator
holds "an answer of the registry that release.yaml doesn't take fails" "$(evidence release-operator)" "FAIL release.yaml takes 401, 403 and 404"
sit '' run github release-python release-go

sit '' run github gate
check "gate runs its test on the Go repository" "$(told gate) $(tail -1 "$T/tests")" \
  "pass TestManualGateIntegration org=acme unseen= token=given"
sit '' run github adopt
check "adopt's names match GitHub's" "$(told adopt)" pass
check "  told by an origin on github.com" "$(cat "$T/origin")" https://github.com/acme/thopus-manual-python.git
HUB_CHECK="ci / check" sit '' run github adopt
check "  and names that match none fail" "$(told adopt)" fail
sit '' run github adopt

APP='' CONTEXT=kind-test sit '' run github guide
check "guide doesn't run without the App" "$rc" 1
lacks "nothing has reached the cluster" "$(cat "$T/calls")" "apply"
export APP=123456 CONTEXT=kind-test
# The operator makes these two; the fake one doesn't.
for r in orders shared; do mkdir -p "$T/hub/repos/thopus-manual-$r"; done
sit 'y\ny\ny\n' run github guide
check "the guide's path passes" "$(told guide)" pass
[ "$(told guide)" = pass ] || printf '%s\n' "$out"
check "  the issue is the page's own" "$(jq -r '.[0].body' "$T/hub/repos/thopus-manual-orders/issues" | head -3 | tail -1 | cut -c1-29)" "\`thopus-manual-orders total\` "
check "  the Secret holds the token and the key" \
  "$(sed -n '/^{/,/^}/p' "$T/applied" | jq -r '.stringData.token + " " + .stringData.appId + " " + (.stringData.privateKey | split("\n")[1])')" "$token 123456 $keyline"
holds "  the Unit is on the sitting's GitProvider" "$(cat "$T/applied")" "name: thopus-manual-github"
lacks "  and none on the chart's" "$(cat "$T/applied")" "name: gitea
"
lacks "  the sample's names stay free" "$(cat "$T/applied")" "name: orders-cli"
KUBE_TASK=Failed sit 'n\n' run github guide
check "a Task that failed fails" "$(told guide)" fail
sit 'y\n' run github adopt-protected
check "adopt-protected passes" "$(told adopt-protected)" pass
[ "$(told adopt-protected)" = pass ] || printf '%s\n' "$out"
lacks "  without a Crew" "$(sed -n '/# a model/,$p' "$T/applied")" "kind: Crew"
check "  with .thopus.yaml on main" "$(git -C "$T/git/acme/thopus-manual-python.git" show main:.thopus.yaml)" "project: webshop"
sit 'y\n' run github shared
check "shared passes with the secret there" "$(told shared)" pass
KUBE_REASON=NoMatchingCheck MANUAL_POLL=700 sit 'y\n' preflight github shared
check "the preflight names the cluster" "$(printf '%s\n' "$out" | grep -c 'cluster kind-test, where these checks run: ghcr.io/x/thopus:0.33.2')" 1

leaked=$(grep -rlF -e "$token" -e "$keyline" "$T/evidence" "$T/state" "$T/calls")
check "no secret in the evidence, the state or a command line" "$leaked" ""

mkdir -p "$T/hub/repos/real-work"; touch "$T/k8s/problem-webshop-core"
KUBE_DOWN=1 sit 'y\n' clean github
check "clean waits for a cluster that doesn't answer" "$rc $(find "$T/hub/repos" -mindepth 1 -maxdepth 1 | wc -l | tr -d ' ')" "1 6"
sit 'y\n' clean github
check "clean leaves what isn't the sitting's" "$rc $(ls "$T/hub/repos") $(cd "$T/k8s" && echo [!uc]*)" "0 real-work problem-webshop-core"
[ "$rc" = 0 ] || printf '%s\n' "$out"
check "  and no package" "$(ls "$T/hub/package" 2>/dev/null)" ""
holds "  and says what a person removes" "$out" "thopus's webhook, the App"
exit $fail
