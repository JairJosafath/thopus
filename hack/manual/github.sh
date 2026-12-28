#!/usr/bin/env bash
# title: GitHub
# minutes: 105
# needs: a GitHub organization of its own that holds no repository, on the Team plan or Enterprise (GitHub makes none through its API)
# needs: a classic token of an account that owns it; the preflight has the link that makes one
# needs: for guide, adopt-protected and shared (45 of the minutes; left out without it): a cluster with thopus, its kubeconfig context, and the agents' GitHub App. guide spends from the cluster's model account
# check: answers | #372 | What GitHub answers for a repository that is missing or out of sight | the mapping in internal/adapters/git (historyError) is wrong: correct it, and the fake's answer with it
# check: contracts | #362 | The contract suites on GitHub itself | the fake GitHub differs from GitHub: correct the fake, with a contract subtest that would have caught it
# check: release-python | #375 | k8s-manifests: a tag builds the image and attaches it | templates/k8s-manifests' image.yaml is wrong
# check: release-go | #375 | gitea-release: a tag attaches the binaries and SHA256SUMS | templates/gitea-release's release.yaml.tmpl is wrong
# check: release-operator | #375 | gitea-release: install.yaml names the image GitHub's registry holds | templates/gitea-release's release.yaml.tmpl is wrong, or the adapter's PublishImage
# check: gate | #369 | The required check on GitHub Actions holds a pull request | a red change can merge, or a green one can't: ProtectBranch or MergePullRequest of the GitHub adapter
# check: adopt | #361 | adopt on a clone from github.com names the checks GitHub reports | the names adopt proposes (internal/model, DetectRepository)
# check: guide | #362 #369 | The guide's path, to a pull request that thopus merged | docs/guides/github.md, or the step of the operator that the evidence stops at
# check: adopt-protected | #361 | An adopted repository becomes Protected without an edit | the names adopt proposes, or the operator's Protected condition
# check: shared | #361 | Units that share a repository get their read access | internal/controller/project_read_token.go
#
# The GitHub sitting of #361, for hack/manual.sh. What rests on an assumption
# of the GitHub adapter is a Go test that also runs against the fake GitHub in
# make test (internal/adapters/github/github_manual_integration_test.go).
#
# Beside what it asks for, from the environment, each for one part of the
# contract suites (docs/dev/maintainer.md): THOPUS_GITHUB_OUTSIDE_LOGIN with
# THOPUS_GITHUB_OUTSIDE_TOKEN, THOPUS_GITHUB_HOOK_BASES with
# THOPUS_GITHUB_HOOK_PORT, THOPUS_GITHUB_APP_INSTALLATION_ID. And
# THOPUS_GITHUB_UNSEEN, owner/name of a private repository the token can't see.

# The Go tests know $GO, $OP and $TAG by name too.
PY=$MANUAL_NAME-python GO=$MANUAL_NAME-go OP=$MANUAL_NAME-operator
UNIT=$MANUAL_NAME-orders PROVIDER=$MANUAL_NAME-github TAG=v0.1.0
SCOPES="repo workflow delete_repo write:packages delete:packages admin:org admin:org_hook"

# --- GitHub ----------------------------------------------------------------------

# hub METHOD PATH [BODY]: a call to the API.
hub() { http THOPUS_GITHUB_TOKEN "$1" "$API$2" "${3:-}"; }
# body FILTER [JQ ARG...]: the last answer through jq.
body() { local f=$1; shift; printf '%s' "$http_body" | jq -r "$@" "$f"; }
# places: the API's address and the container registry's, from THOPUS_GITHUB_URL.
places() {
  THOPUS_GITHUB_URL=${THOPUS_GITHUB_URL%/}
  API=https://api.github.com REGISTRY=ghcr.io
  [ "$THOPUS_GITHUB_URL" = https://github.com ] ||
    API=$THOPUS_GITHUB_URL/api/v3 REGISTRY=containers.${THOPUS_GITHUB_URL#*://}
}
# every PATH FILTER: FILTER of each page of a list, of 100 a page; fails when a page does.
every() {
  local page=1 sep='?'
  case $1 in *\?*) sep='&' ;; esac
  while :; do
    hub GET "$1${sep}per_page=100&page=$page"
    [ "$http_status" = 200 ] || return 1
    body "$2"
    [ "$(body length)" = 100 ] || return 0
    page=$((page + 1))
  done
}
repos() { every "/orgs/$THOPUS_GITHUB_ORG/repos" '.[].name'; }

preflight() {
  local link have_scopes scope lacks=''
  tool git "install git"
  tool curl "install curl"
  tool jq "install jq"
  if ! cleaning; then
    tool tar "install tar"
    tool go "start this as ./dev run hack/manual.sh ..., or install the Go of go.mod"
    ! wanted contracts || tool make "install make"
  fi
  setting THOPUS_GITHUB_ORG "The test organization's name"
  setting THOPUS_GITHUB_URL "GitHub's address" https://github.com
  places
  link="$THOPUS_GITHUB_URL/settings/tokens/new?description=$MANUAL_NAME&scopes=$(echo "$SCOPES" | tr ' ' ,)"
  secret THOPUS_GITHUB_TOKEN "A classic token, made at $link"
  [ -z "${THOPUS_GITHUB_OUTSIDE_TOKEN:-}" ] || secret THOPUS_GITHUB_OUTSIDE_TOKEN "The outside account's token" -
  if [ -n "$THOPUS_GITHUB_TOKEN" ] && [ -n "$THOPUS_GITHUB_ORG" ] && command -v jq >/dev/null; then
    hub GET /user
    if [ "$http_status" != 200 ]; then
      missing "a token GitHub takes" "$API/user answers $http_status; make one at $link"
    else
      LOGIN=$(body .login)
      have_scopes=" $(printf '%s\n' "$http_headers" | sed -n 's/^[Xx]-[Oo][Aa]uth-[Ss]copes: *//p' | tr -d ,) "
      for scope in $SCOPES; do case $have_scopes in *" $scope "*) ;; *) lacks="$lacks $scope" ;; esac; done
      if [ -z "$lacks" ]; then have "the token of $LOGIN, with every scope"; else missing "scopes of the token" "$lacks; make a classic one at $link"; fi
      preflight_org
    fi
  fi
  if cleaning; then
    MANUAL_CONTEXT=${MANUAL_CONTEXT:-$(recall MANUAL_CONTEXT)} GITHUB_PROJECT=$(recall GITHUB_PROJECT)
    return
  fi
  if wanted adopt adopt-protected guide shared; then
    setting GITHUB_PROJECT "The project's namespace on the cluster" webshop
  fi
  if wanted contracts guide adopt-protected shared; then preflight_app; fi
  if wanted guide adopt-protected shared; then preflight_cluster; fi
}

# preflight_org: the organization, the account's role and what it holds.
preflight_org() {
  local names plan
  hub GET "/orgs/$THOPUS_GITHUB_ORG"
  if [ "$http_status" != 200 ]; then
    missing "organization $THOPUS_GITHUB_ORG" "GitHub answers $http_status; make one at $THOPUS_GITHUB_URL/organizations/plan"
    return
  fi
  plan=$(body '.plan.name // "unknown"')
  if [ "$plan" = free ]; then
    missing "a plan with rulesets on private repositories" "$THOPUS_GITHUB_ORG is on Free, and needs Team: $THOPUS_GITHUB_URL/organizations/$THOPUS_GITHUB_ORG/settings/billing"
  else
    have "organization $THOPUS_GITHUB_ORG, plan $plan"
  fi
  hub GET "/user/memberships/orgs/$THOPUS_GITHUB_ORG"
  if [ "$(body '.role // ""' 2>/dev/null)" = admin ]; then have "$LOGIN owns it"; else missing "an owner's token" "$LOGIN is no owner of $THOPUS_GITHUB_ORG"; fi
  if cleaning; then return; fi
  hub GET "/orgs/$THOPUS_GITHUB_ORG/actions/permissions"
  case $(body '"\(.enabled_repositories) \(.allowed_actions)"' 2>/dev/null) in
    "all all") have "GitHub Actions on every repository" ;;
    *) missing "GitHub Actions for every repository, every action allowed" "$THOPUS_GITHUB_URL/organizations/$THOPUS_GITHUB_ORG/settings/actions" ;;
  esac
  if wanted contracts; then
    if ! names=$(repos); then
      missing "the list of $THOPUS_GITHUB_ORG's repositories" "GitHub doesn't give it"
    elif [ -z "$names" ]; then
      have "no repository in $THOPUS_GITHUB_ORG"
    else
      leave_out "$THOPUS_GITHUB_ORG holds $(printf '%s' "$names" | tr '\n' ' '), and the suites delete every repository there. When all are the sitting's own, first: hack/manual.sh clean github" contracts
    fi
  fi
}

# preflight_app: the agents' GitHub App, step 1 of docs/guides/github.md; its link is the guide's own.
preflight_app() {
  local link how
  link=$(sed -n '/settings\/apps\/new/p' "$ROOT/docs/guides/github.md" | sed "s/YOUR-ORG/$THOPUS_GITHUB_ORG/g; s|https://github.com/organizations|$THOPUS_GITHUB_URL/organizations|")
  setting THOPUS_GITHUB_APP_ID "The App ID of the agents' GitHub App" -
  setting THOPUS_GITHUB_APP_KEY_FILE "The path of its private key's .pem file" -
  if [ -r "${THOPUS_GITHUB_APP_KEY_FILE:-/nowhere}" ] && [ -n "$THOPUS_GITHUB_APP_ID" ]; then
    case $THOPUS_GITHUB_APP_KEY_FILE in
      /*) ;;
      *) THOPUS_GITHUB_APP_KEY_FILE=$PWD/$THOPUS_GITHUB_APP_KEY_FILE; remember THOPUS_GITHUB_APP_KEY_FILE "$THOPUS_GITHUB_APP_KEY_FILE" ;;
    esac
    hide "$(cat "$THOPUS_GITHUB_APP_KEY_FILE")"
    have "the agents' App $THOPUS_GITHUB_APP_ID"
    return
  fi
  if [ -n "$THOPUS_GITHUB_APP_KEY_FILE" ]; then
    missing "the App's key file" "$THOPUS_GITHUB_APP_KEY_FILE can't be read, or the App ID is missing: give THOPUS_GITHUB_APP_ID and THOPUS_GITHUB_APP_KEY_FILE"
    return
  fi
  how="make the agents' App as docs/guides/github.md says, install it on all repositories, and give its App ID and key file: $link"
  ! wanted contracts || without "the AgentAccess suite of contracts" "$how"
  leave_out "$how" guide adopt-protected shared
}

preflight_cluster() {
  local version
  if ! command -v kubectl >/dev/null; then leave_out "no kubectl" guide adopt-protected shared; return; fi
  setting MANUAL_CONTEXT "The kubeconfig context of the cluster with thopus ($(kubectl config get-contexts -o name 2>/dev/null | tr '\n' ' '))" -
  if [ -z "$MANUAL_CONTEXT" ]; then leave_out "no cluster named" guide adopt-protected shared; return; fi
  if ! kube get crd units.factory.thopus.io -o name >/dev/null 2>&1; then
    missing "thopus on context $MANUAL_CONTEXT" "no CRD units.factory.thopus.io there; docs/getting-started.md installs it"
    return
  fi
  version=$(kube get deployments -A -l control-plane=controller-manager -o 'jsonpath={.items[*].spec.template.spec.containers[*].image}' 2>/dev/null)
  have "cluster $MANUAL_CONTEXT, where these checks run: ${version:-thopus}"
  if kube get project "$GITHUB_PROJECT" -o name >/dev/null 2>&1; then have "project $GITHUB_PROJECT"; else missing "project $GITHUB_PROJECT" "kubectl get projects -A lists them"; fi
  if kube auth can-i create secrets >/dev/null 2>&1; then have "the right to make Secrets there"; else missing "the right to make Secrets in $GITHUB_PROJECT" "use a context that may"; fi
  if wanted guide; then
    if kube get agent implementer reviewer -o name >/dev/null 2>&1; then have "Agents implementer and reviewer"; else missing "Agents implementer and reviewer in $GITHUB_PROJECT" "the chart makes them (docs/getting-started.md)"; fi
  fi
}

versions() {
  echo "github: $THOPUS_GITHUB_URL, organization $THOPUS_GITHUB_ORG"
  git --version
  go version
  [ -z "${MANUAL_CONTEXT:-}" ] || echo "cluster: $(kube get deployments -A -l control-plane=controller-manager -o 'jsonpath={.items[*].spec.template.spec.containers[*].image}')"
}

# --- Go tests --------------------------------------------------------------------

# go_test NAME [VAR=VALUE...]: one of the adapter's tests against GitHub; a skip is no pass.
go_test() {
  local name=$1 log=$STATE/go.log
  shift
  (
    # shellcheck disable=SC2163 # each argument is VAR=VALUE
    export THOPUS_GITHUB_ORG THOPUS_GITHUB_URL THOPUS_GITHUB_TOKEN "$@"
    cd "$ROOT" && go test -count=1 -v -timeout 60m ./internal/adapters/github/ -run "^$name\$"
  ) 2>&1 | redact | tee "$log" || true
  if grep -q "^--- PASS: $name " "$log"; then pass "$name against GitHub"; else fail "$name against GitHub"; fi
}

check_answers() {
  # github/github is GitHub's own source, private and known to be there.
  go_test TestManualAnswersIntegration "THOPUS_GITHUB_UNSEEN=${THOPUS_GITHUB_UNSEEN:-github/github}"
}

check_contracts() {
  local log=$STATE/go.log rc=0
  echo "make test-github makes and deletes repositories in $THOPUS_GITHUB_ORG, and deletes every one it finds there."
  confirm "Is $THOPUS_GITHUB_ORG an organization with nothing to lose?" || skip "the person said no"
  (
    export THOPUS_GITHUB_ORG THOPUS_GITHUB_URL THOPUS_GITHUB_TOKEN
    [ -z "${THOPUS_GITHUB_OUTSIDE_TOKEN:-}" ] || export THOPUS_GITHUB_OUTSIDE_TOKEN
    [ ! -r "${THOPUS_GITHUB_APP_KEY_FILE:-/nowhere}" ] || export THOPUS_GITHUB_APP_ID THOPUS_GITHUB_APP_KEY_FILE
    make --no-print-directory -C "$ROOT" test-github
  ) 2>&1 | redact | tee "$log" || rc=${PIPESTATUS[0]}
  note "$(grep -c '^ *--- PASS' "$log" || true) passed, $(grep -c '^ *--- FAIL' "$log" || true) failed, $(grep -c '^ *--- SKIP' "$log" || true) skipped; each skip says why above"
  same "make test-github's exit code" "$rc" 0
}

# --- repositories, tags and runs -------------------------------------------------

# in_repo NAME ARG...: git in the sitting's checkout of NAME.
in_repo() { local name=$1; shift; git_as THOPUS_GITHUB_TOKEN x-access-token -C "$STATE/repos/$name" "$@"; }

# repository NAME RENDER-ARG...: $STATE/repos/NAME, rendered from this
# checkout's templates and pushed to a private repository; taken as it is when it is there.
repository() {
  local name=$1 dir=$STATE/repos/$1 url=$THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$1
  shift
  hub GET "/repos/$THOPUS_GITHUB_ORG/$name"
  if [ "$http_status" = 404 ]; then
    will_make "private repository $url, with the workflows of this checkout's templates" "runs on GitHub's runners, which use the organization's Actions minutes"
    rm -rf "$dir" # a checkout of a repository that is gone
    hub POST "/orgs/$THOPUS_GITHUB_ORG/repos" "{\"name\": \"$name\", \"private\": true, \"description\": \"Made by hack/manual.sh of thopus; safe to delete\"}"
    [ "$http_status" = 201 ] || stop "making $url: HTTP $http_status, $(body '.message // ""')"
  elif [ "$http_status" != 200 ]; then
    stop "reading $url: HTTP $http_status"
  fi
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$STATE/repos"
    rm -rf "$dir"
    if [ -n "$(git_as THOPUS_GITHUB_TOKEN x-access-token ls-remote "$url.git" refs/heads/main)" ]; then
      git_as THOPUS_GITHUB_TOKEN x-access-token clone -q "$url.git" "$dir"
    else
      (cd "$ROOT" && go run ./hack/render -out "$dir" -ci githubActions -unit "$name" -display-name "$name" "$@")
      git -C "$dir" init -q
      git -C "$dir" symbolic-ref HEAD refs/heads/main
      git -C "$dir" remote add origin "$url.git"
    fi
    git -C "$dir" config user.name "thopus manual"
    git -C "$dir" config user.email manual@example.com
    git -C "$dir" config commit.gpgsign false
  fi
  if ! git -C "$dir" rev-parse -q --verify HEAD >/dev/null; then
    [ "$name" != "$OP" ] || registry_workflow >"$dir/.github/workflows/manual-registry.yaml"
    git -C "$dir" add -A
    git -C "$dir" commit -q -m "Scaffold"
  fi
  [ -n "$(in_repo "$name" ls-remote origin refs/heads/main)" ] || in_repo "$name" push -q origin main
  pass "the repository is at $url"
}

# tagged NAME WORKFLOW: tags a new commit as $TAG, moving a tag that is there,
# and waits for WORKFLOW's run on it; $RUN is its id. It fails with the log's end.
tagged() {
  local commit
  commit=$(git -C "$STATE/repos/$1" commit-tree "HEAD^{tree}" -p HEAD -m "Release $TAG, $(date -u +%H:%M:%S) $RANDOM")
  in_repo "$1" push -q -f origin "$commit:refs/tags/$TAG"
  note "pushed $TAG at $commit"
  until_true 300 "GitHub started workflow $2" run_of "$1" "$commit" "$2" || stop "no run of $2"
  finished "$1" "$2" 1
}
run_of() {
  hub GET "/repos/$THOPUS_GITHUB_ORG/$1/actions/runs?head_sha=$2&per_page=100"
  RUN=$(body '[.workflow_runs[]? | select(.name == $n)][0].id // empty' --arg n "$3")
  [ -n "$RUN" ]
}
# finished NAME WORKFLOW ATTEMPT: waits for $RUN's attempt, which must succeed.
finished() {
  note "$THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$1/actions/runs/$RUN"
  until_true 3600 "workflow $2 ended" run_ended "$1" "$3" || stop "$2 still runs"
  if [ "$CONCLUSION" = success ]; then pass "workflow $2 succeeded"; return; fi
  hub GET "/repos/$THOPUS_GITHUB_ORG/$1/actions/runs/$RUN/jobs"
  job_log "$1" "$(body '[.jobs[] | select(.conclusion == "failure")][0].id // empty')" | tail -60
  stop "workflow $2 ended as $CONCLUSION"
}
run_ended() {
  hub GET "/repos/$THOPUS_GITHUB_ORG/$1/actions/runs/$RUN"
  CONCLUSION=$(body .conclusion)
  [ "$(body '"\(.status) \(.run_attempt >= ($a | tonumber))"' --arg a "$2")" = "completed true" ]
}
# job_log NAME JOB: a job's log without the time each line starts with.
job_log() { hub GET "/repos/$THOPUS_GITHUB_ORG/$1/actions/jobs/$2/logs"; printf '%s\n' "$http_body" | sed 's/^[0-9TZ:.-]\{20,\} //'; }

# assets NAME: $ASSETS, the files of $TAG's release, NAME<TAB>ID a line, sorted.
assets() {
  hub GET "/repos/$THOPUS_GITHUB_ORG/$1/releases/tags/$TAG"
  [ "$http_status" = 200 ] || stop "the release of $TAG: HTTP $http_status"
  ASSETS=$(body '.assets | sort_by(.name)[] | "\(.name)\t\(.id)"')
  note "the release has: $(printf '%s\n' "$ASSETS" | cut -f1 | tr '\n' ' ')"
}
asset_names() { printf '%s\n' "$ASSETS" | cut -f1 | tr '\n' ' ' | sed 's/ $//'; }
# asset NAME FILE: downloads a file of the release to $STATE/assets/FILE.
asset() {
  local id
  id=$(printf '%s\n' "$ASSETS" | awk -F'\t' -v n="$2" '$1 == n { print $2 }')
  [ -n "$id" ] || stop "the release has no $2"
  mkdir -p "$STATE/assets"
  download THOPUS_GITHUB_TOKEN "$API/repos/$THOPUS_GITHUB_ORG/$1/releases/assets/$id" "$STATE/assets/$2"
  [ "$http_status" = 200 ] || stop "downloading $2: HTTP $http_status"
}
# replaced BEFORE: the same files are there, each a new one.
replaced() {
  local before=$1
  same "the files after the second run" "$(asset_names)" "$(printf '%s\n' "$before" | cut -f1 | tr '\n' ' ' | sed 's/ $//')"
  same "files of the first run that stayed" "$(printf '%s\n%s\n' "$before" "$ASSETS" | cut -f2 | sort | uniq -d | wc -l | tr -d ' ')" 0
}

# archive_digest NAME: downloads the image archive; $DIGEST is its index's, $INDEX the index.
archive_digest() {
  local file=$1-$TAG.oci.tar
  asset "$1" "$file"
  DIGEST=$(tar -xOf "$STATE/assets/$file" index.json | jq -r '.manifests[0].digest')
  INDEX=$(tar -xOf "$STATE/assets/$file" "blobs/sha256/${DIGEST#sha256:}")
  rm -f "$STATE/assets/$file"
  note "$file holds $DIGEST"
}

check_release_python() {
  local first
  repository "$PY" -type service Framework=python-fastapi Standard=python-standard Deployment=k8s-manifests
  tagged "$PY" image
  assets "$PY"
  same "the release's files" "$(asset_names)" "$PY-$TAG.oci.tar"
  archive_digest "$PY"
  same "the image index's org.opencontainers.image.source" \
    "$(printf '%s' "$INDEX" | jq -r '.annotations["org.opencontainers.image.source"] // ""')" "$THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$PY"
  same "the image's platforms" "$(printf '%s' "$INDEX" | jq -r '[.manifests[].platform | select(.os != "unknown") | "\(.os)/\(.architecture)"] | sort | join(" ")')" \
    "linux/amd64 linux/arm64"
  first=$ASSETS
  tagged "$PY" image
  assets "$PY"
  replaced "$first"
}

check_release_go() {
  local first sum file
  go_repository
  tagged "$GO" release
  assets "$GO"
  asset "$GO" SHA256SUMS
  same "the files SHA256SUMS lists, and itself" \
    "$( (awk '{ print $2 }' "$STATE/assets/SHA256SUMS"; echo SHA256SUMS) | LC_ALL=C sort | tr '\n' ' ')" "$(asset_names | tr ' ' '\n' | LC_ALL=C sort | tr '\n' ' ')"
  while read -r sum file; do
    asset "$GO" "$file"
    same "the SHA-256 of $file" "$(sha256_of "$STATE/assets/$file")" "$sum"
  done <"$STATE/assets/SHA256SUMS"
  rm -rf "$STATE/assets"
  first=$ASSETS
  tagged "$GO" release
  assets "$GO"
  replaced "$first"
}
go_repository() { repository "$GO" -type cli Framework=go-cli Standard=go-standard Deployment=gitea-release; }

# registry_workflow: a workflow of the test repository alone, which says what
# the container registry answers a job's own token: release.yaml doesn't say
# which of 401, 403 and 404 it got.
registry_workflow() {
  sed "s/REGISTRY/$REGISTRY/g" <<'YAML'
name: manual-registry
on: {push: {tags: ["v*"]}}
permissions: {packages: read}
jobs:
  ask:
    name: ask
    runs-on: ${{ vars.THOPUS_CI_RUNS_ON || 'ubuntu-latest' }}
    env:
      TOKEN: ${{ github.token }}
      TAG: ${{ github.ref_name }}
      REPOSITORY: ${{ github.repository }}
    steps:
      - run: |
          repository=$(printf '%s' "$REPOSITORY" | tr A-Z a-z)
          bearer=$(curl -sS -u "x:$TOKEN" "https://REGISTRY/token?scope=repository:$repository:pull&service=REGISTRY" | jq -r '.token // empty')
          code=$(curl -sS -I -o /dev/null -w '%{http_code}' ${bearer:+-H "Authorization: Bearer $bearer"} \
            -H 'Accept: application/vnd.oci.image.index.v1+json' "https://REGISTRY/v2/$repository/manifests/$TAG")
          echo "the registry answers $code for $TAG, with a bearer token: ${bearer:+yes}"
YAML
}
# registry_said: what that workflow's run on $1 printed.
registry_said() {
  hub GET "/repos/$THOPUS_GITHUB_ORG/$OP/actions/runs/$1/jobs"
  job_log "$OP" "$(body '.jobs[0].id')" | sed -n 's/^\(the registry answers .*\)$/\1/p' | tail -1
}
# installs: the image install.yaml names.
installs() {
  asset "$OP" install.yaml
  grep -Eo "$REGISTRY/[a-z0-9/._-]+@sha256:[0-9a-f]{64}" "$STATE/assets/install.yaml" | sort -u
}

check_release_operator() {
  local image commit release asked said pushed
  image=$(printf '%s' "$REGISTRY/$THOPUS_GITHUB_ORG/$OP" | tr '[:upper:]' '[:lower:]')
  repository "$OP" -type operator Framework=go-kubebuilder Standard=go-operator-standard Deployment=gitea-release
  package "$OP"
  if [ "$http_status" = 200 ]; then
    echo "The registry holds $image from an earlier run, and this check starts without it."
    confirm "Delete that package?" || skip "the package stays: the person said no"
    unmake "package/$OP" || stop "deleting it: HTTP $http_status"
  fi
  tagged "$OP" release
  release=$RUN
  hub GET "/repos/$THOPUS_GITHUB_ORG/$OP/actions/runs/$release"
  commit=$(body .head_sha)
  until_true 300 "GitHub started workflow manual-registry" run_of "$OP" "$commit" manual-registry || stop "it never started"
  asked=$RUN
  finished "$OP" manual-registry 1
  said=$(registry_said "$asked")
  note "for a tag that is not there: $said"
  case $said in
    *" 401 "* | *" 403 "* | *" 404 "*) pass "one of the answers release.yaml takes for no image" ;;
    *) fail "release.yaml takes 401, 403 and 404 for no image" ;;
  esac
  assets "$OP"
  archive_digest "$OP"
  same "the image install.yaml names" "$(installs)" "$image@$DIGEST"

  pushed=$DIGEST
  go_test TestManualPublishIntegration
  for RUN in "$asked" "$release"; do
    hub POST "/repos/$THOPUS_GITHUB_ORG/$OP/actions/runs/$RUN/rerun"
    same "GitHub runs $RUN again" "$http_status" 201
  done
  finished "$OP" release 2
  RUN=$asked
  finished "$OP" manual-registry 2
  note "for the tag thopus pushed: $(registry_said "$asked")"
  assets "$OP"
  archive_digest "$OP"
  [ "$DIGEST" != "$pushed" ] || note "the second build has the first one's digest, so the next line shows less than it could"
  same "the image install.yaml names after the push, the one the registry holds" "$(installs)" "$image@$pushed"
}

check_gate() {
  go_repository
  go_test TestManualGateIntegration
}

# --- adoption --------------------------------------------------------------------

check_adopt() {
  local dir=$STATE/clone/$PY out names pattern name found host=''
  repository "$PY" -type service Framework=python-fastapi Standard=python-standard Deployment=k8s-manifests
  until_true 1800 "GitHub has checked main" main_checked "$PY" || stop "no check of main ended"
  hub GET "/repos/$THOPUS_GITHUB_ORG/$PY/commits/main/check-runs?per_page=100"
  names=$(body '.check_runs[].name')
  note "GitHub reports on main: $(echo "$names" | tr '\n' ' ')"
  rm -rf "$dir"
  mkdir -p "$STATE/clone"
  git_as THOPUS_GITHUB_TOKEN x-access-token clone -q "$THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$PY.git" "$dir"
  # On an Enterprise Server the origin doesn't tell, and a person gives --host.
  [ "$THOPUS_GITHUB_URL" = https://github.com ] || host=--host=github
  # The provider's name says nothing of its host: adopt tells it by the origin.
  out=$(cd "$ROOT" && go run ./cmd/thopus-session adopt --dir "$dir" --project "$GITHUB_PROJECT" --problem "$MANUAL_NAME-adopt" \
    --git-provider "$PROVIDER" --write-identity $host 2>&1 >"$STATE/model.yaml") || stop "adopt: $out"
  echo "$out"
  cat "$STATE/model.yaml"
  [ "$THOPUS_GITHUB_URL" != https://github.com ] || has "adopt tells GitHub by the clone's origin" "$out" "as they are on github"
  sed -n '/checkContexts:/,/^[^ ]/s/^ *- "\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$STATE/model.yaml" >"$STATE/patterns"
  [ -s "$STATE/patterns" ] || fail "adopt proposes no check"
  while IFS= read -r pattern; do
    found=
    while IFS= read -r name; do
      # shellcheck disable=SC2254 # the pattern is one
      case $name in $pattern) found=$name ;; esac
    done <<<"$names"
    if [ -n "$found" ]; then pass "pattern $pattern matches $found"; else fail "pattern $pattern matches no check of main"; fi
  done <"$STATE/patterns"
}
main_checked() {
  hub GET "/repos/$THOPUS_GITHUB_ORG/$1/commits/main/check-runs?per_page=100"
  [ "$(body '(.check_runs | length) > 0 and all(.check_runs[]; .status == "completed")')" = true ]
}

# --- on the cluster --------------------------------------------------------------

kube() { kubectl --context "$MANUAL_CONTEXT" -n "$GITHUB_PROJECT" "$@"; }
# condition KIND/NAME TYPE: its "status reason message".
condition() { kube get "$1" -o "jsonpath={range .status.conditions[?(@.type==\"$2\")]}{.status} {.reason} {.message}{end}" 2>/dev/null; }
holds() { case $(condition "$1" "$2") in "True "*) return 0 ;; *) return 1 ;; esac; }
phase_is() { [ "$(kube get "$1" -o 'jsonpath={.status.phase}' 2>/dev/null)" = "$2" ]; }
# wait_for SECONDS KIND/NAME TYPE: until the condition is True; says what it was instead.
wait_for() {
  until_true "$1" "$2 is $3" holds "$2" "$3" || { note "$3: $(condition "$2" "$3")"; stop "$2 is not $3"; }
  note "$3: $(condition "$2" "$3")"
}

# provider: the guide's steps 2 and 3, under the sitting's own names.
provider() {
  if ! kube get gitprovider "$PROVIDER" -o name >/dev/null 2>&1; then
    will_make "Secret and GitProvider $PROVIDER in $GITHUB_PROJECT on $MANUAL_CONTEXT, with the token and the App's key"
    if ! kube get secret "$PROVIDER" -o name >/dev/null 2>&1; then
      hub GET /user
      # From the environment to kubectl's stdin: on no command line, in no file.
      S_TOKEN=$THOPUS_GITHUB_TOKEN S_KEY=$(cat "$THOPUS_GITHUB_APP_KEY_FILE") jq -n --arg name "$PROVIDER" \
        --arg user "$(body .login)" --arg app "$THOPUS_GITHUB_APP_ID" '{apiVersion: "v1", kind: "Secret", metadata: {name: $name},
          stringData: {username: $user, token: $ENV.S_TOKEN, appId: $app, privateKey: $ENV.S_KEY}}' | kube create -f -
    fi
    kube apply -f - <<YAML
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata: {name: $PROVIDER}
spec:
  provider: github
  url: $THOPUS_GITHUB_URL
  owner: $THOPUS_GITHUB_ORG
  credentialsSecretRef: {name: $PROVIDER}
YAML
  fi
  wait_for 300 "gitprovider/$PROVIDER" AgentAccess
}

check_guide() {
  local samples=$ROOT/config/samples/first-app issue task=$UNIT-1
  provider
  if ! kube get unit "$UNIT" -o name >/dev/null 2>&1; then
    will_make "Problem $MANUAL_NAME-core, Unit and Crew $UNIT in $GITHUB_PROJECT, from config/samples/first-app" \
      "repository $THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$UNIT" "one Task, whose agents spend from the cluster's model account"
    sed "s/orders-cli/$UNIT/g; s/webshop-core/$MANUAL_NAME-core/g; /gitProviderRef:/{n;s/name: .*/name: $PROVIDER/;}" "$samples/story.yaml" | kube apply -f -
    sed "s/orders-cli/$UNIT/g" "$samples/crew.yaml" | kube apply -f -
  fi
  wait_for 600 "unit/$UNIT" Scaffolded
  until_true 600 "the crew waits for an issue" phase_is "crew/$UNIT" Idle || kube get crew "$UNIT" -o yaml
  hub GET "/repos/$THOPUS_GITHUB_ORG/$UNIT/issues?state=all&per_page=100"
  if [ "$(body '[.[] | select(.title == "Total an order")] | length')" = 0 ]; then
    issue=$(awk '/issue\.md/ { on = 1; next } on && /^```$/ { exit } on' "$ROOT/docs/getting-started/first-app.md" | sed "s/orders-cli/$UNIT/g")
    hub POST "/repos/$THOPUS_GITHUB_ORG/$UNIT/issues" "$(jq -n --arg b "$issue" '{title: "Total an order", body: $b, labels: ["status/ready"]}')"
    [ "$http_status" = 201 ] || stop "filing the issue: HTTP $http_status"
    pass "filed $(body .html_url)"
  fi
  until_true 600 "the crew started a Task" kube get task "$task" -o name || stop "no Task $task"
  until_true 3600 "Task $task ended" task_ended "$task" || true
  kube get task "$task" -o wide
  kube get unit "$UNIT" -o yaml
  same "the Task's phase" "$(kube get task "$task" -o 'jsonpath={.status.phase}')" Merged
  hub GET "/repos/$THOPUS_GITHUB_ORG/$UNIT/pulls?state=closed&per_page=100"
  note "$(body '.[] | "\(.html_url): \(.title), merged \(.merged_at) by the run of \(.head.sha)"')"
  hub GET "/repos/$THOPUS_GITHUB_ORG/$UNIT/commits/$(body '[.[] | select(.merged_at)][0].head.sha // "main"')/check-runs"
  same "the required check on GitHub Actions" "$(body '[.check_runs[] | select(.name == "check")][0].conclusion // "none"')" success
  eyes "Read the merged pull request beside the guide, docs/guides/github.md" "$THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$UNIT/pulls?q=is%3Amerged" \
    "the implementer's summary, a review, a green check, and nothing that the guide or the first-app page says otherwise"
}
task_ended() { phase_is "task/$1" Merged || phase_is "task/$1" Failed; }

check_adopt_protected() {
  local dir=$STATE/clone/$PY
  if [ ! -s "$STATE/model.yaml" ] || [ ! -d "$dir/.git" ]; then stop "run the check adopt first: this one applies its model"; fi
  provider
  will_make "Problem $MANUAL_NAME-adopt and Unit $PY in $GITHUB_PROJECT, as adopt proposed them but without the Crew, so no agent starts" \
    "a commit of .thopus.yaml to main of $PY"
  if [ -n "$(git -C "$dir" status --porcelain .thopus.yaml)" ]; then
    git -C "$dir" add .thopus.yaml
    git -C "$dir" -c user.name="thopus manual" -c user.email=manual@example.com -c commit.gpgsign=false commit -q -m "Let project $GITHUB_PROJECT work here"
    git_as THOPUS_GITHUB_TOKEN x-access-token -C "$dir" push -q origin main
  fi
  without_crew "$STATE/model.yaml" | kube apply -f -
  wait_for 1800 "unit/$PY" Protected
}

# without_crew FILE: its YAML documents but the Crew's.
without_crew() {
  awk 'function out() { if (("\n" doc) !~ /\nkind: Crew\n/) printf "%s", doc; doc = "" }
    /^---$/ { out() } { doc = doc $0 "\n" } END { out() }' "$1"
}

check_shared() {
  local repo=$MANUAL_NAME-shared part
  provider
  will_make "Problem $repo with Units $repo-a and $repo-b in $GITHUB_PROJECT, without a Crew" "repository $THOPUS_GITHUB_URL/$THOPUS_GITHUB_ORG/$repo, which they share"
  {
    printf 'apiVersion: factory.thopus.io/v1beta1\nkind: Problem\nmetadata: {name: %s}\nspec: {displayName: Shared, description: Two parts in one repository}\n' "$repo"
    for part in a b; do
      cat <<YAML
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: $repo-$part}
spec:
  problemRef: {name: $repo}
  place: {repository: $repo, path: $part}
  displayName: Part $part
  type: cli
  gitProviderRef: {name: $PROVIDER}
  frameworkRef: {name: go-cli}
  standardRef: {name: go-standard}
  deploymentRef: {name: gitea-release}
YAML
    done
  } | kube apply -f -
  for part in a b; do
    wait_for 900 "unit/$repo-$part" Scaffolded
    has "the repository of $repo-$part" "$(kube get unit "$repo-$part" -o 'jsonpath={.status.repositoryURL}')" "/$repo"
  done
  # GitHub refuses the whole token when it names a Unit instead of a repository.
  until_true 900 "$repo has the secret THOPUS_READ_TOKEN, which reads the project's repositories" has_read_token "$repo" || true
}
has_read_token() { hub GET "/repos/$THOPUS_GITHUB_ORG/$1/actions/secrets/THOPUS_READ_TOKEN"; [ "$http_status" = 200 ]; }

# --- cleaning up -----------------------------------------------------------------

package() { hub GET "/orgs/$THOPUS_GITHUB_ORG/packages/container/$1"; }

made() {
  local kind name all
  # The cluster first: while the GitProvider is there, thopus makes things again.
  if [ -n "${MANUAL_CONTEXT:-}" ] && [ "$MANUAL_CONTEXT" != none ]; then
    for kind in problem gitprovider secret; do
      all=$(kube get "$kind" -o name) || {
        echo "context $MANUAL_CONTEXT doesn't answer; if that cluster is gone, start this with MANUAL_CONTEXT=none" >&2
        return 1
      }
      for name in $all; do
        case ${name##*/} in "$MANUAL_NAME"-*) printf 'k8s/%s/%s\t%s %s in %s on %s\n' "$kind" "${name##*/}" "$kind" "${name##*/}" "$GITHUB_PROJECT" "$MANUAL_CONTEXT" ;; esac
      done
    done
  fi
  package "$OP"
  case $http_status in
    200) printf 'package/%s\tcontainer package %s of %s\n' "$OP" "$OP" "$THOPUS_GITHUB_ORG" ;;
    404) ;;
    *) return 1 ;;
  esac
  all=$(repos) || return 1
  for name in $all; do
    case $name in "$MANUAL_NAME"-*) printf 'repo/%s\trepository %s/%s/%s\n' "$name" "$THOPUS_GITHUB_URL" "$THOPUS_GITHUB_ORG" "$name" ;; esac
  done
}

unmake() {
  local name=${1##*/} kind
  case $1 in
    k8s/*)
      kind=${1#k8s/}
      kube delete "${kind%%/*}" "$name" --timeout=5m || return 1
      case $1 in
        k8s/gitprovider/*) echo "By hand, when you are done with $THOPUS_GITHUB_ORG: thopus's webhook, the App and the Actions variables that start with THOPUS_, under $THOPUS_GITHUB_URL/organizations/$THOPUS_GITHUB_ORG/settings" ;;
      esac
      ;;
    package/*) hub DELETE "/orgs/$THOPUS_GITHUB_ORG/packages/container/$name"; [ "$http_status" = 204 ] ;;
    repo/*)
      hub DELETE "/repos/$THOPUS_GITHUB_ORG/$name"
      rm -rf "$STATE/repos/$name" "$STATE/clone/$name"
      [ "$http_status" = 204 ]
      ;;
    *) return 1 ;;
  esac
}
