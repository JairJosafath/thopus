#!/usr/bin/env bash
# title: GitLab
# minutes: 150
# needs: a GitLab group that holds nothing, on gitlab.com or your own GitLab; the free tier will do, and leaves out what it can't show
# needs: a personal access token of an account that owns the group, with the scopes api and write_registry
# needs: runners the group's projects can use, privileged ones for releases and images. gitlab.com's do, once the account is verified; the sitting takes about 60 compute minutes
# needs: for guide (45 of the minutes; left out without it): a cluster with thopus, its kubeconfig context, and a group whose plan has project access tokens (Premium on gitlab.com). It spends from the cluster's model account
# check: contracts | #369 | The GitLab adapter's contract suites on GitLab itself, dependencies and exclusive labels among them | the fake GitLab differs from GitLab: correct the fake, and the adapter where it relied on it
# check: gate | #369 | The required check runs in GitLab CI and holds the merge, and a merge holds to its head | the pipeline of templates/ (include: local), or MergePullRequest and ProtectBranch of the GitLab adapter
# check: release | #369 | A tag's job makes a release and uploads its files with its own token | templates/gitea-release's release.yaml.tmpl for GitLab CI
# check: folder-release | #748 #369 | A tag cli/v1.2.3 releases that folder's files and no others | templates/gitea-release's release.yaml.tmpl, or hack/render's -path
# check: image | #369 | build-image builds with Docker-in-Docker and pushes both platforms | templates/k8s-manifests' image.yaml for GitLab CI
# check: token-refused | #751 | A plan without project access tokens is refused in words a Task repeats | the words of ReasonNeedsProjectAccessTokens in the GitLab adapter
# check: guide | #369 | The guide's path, to the first merge request that thopus merged | docs/guides/github.md, "Use GitLab as the Git host", or the step of the operator that the evidence stops at
# check: guide-refused | #751 | On the cluster, a Task says the plan has no project access tokens | the Task's Progressing condition in internal/controller
#
# The GitLab sitting of #361, for hack/manual.sh. All but the two on the
# cluster are Go tests that also run against the fake GitLab in make test
# (internal/adapters/gitlab/gitlab_unit_integration_test.go), so this file
# names them and holds no second copy of the adapter.
#
# Beside what it asks for, from the environment, each for one part of the
# contract suites (docs/dev/maintainer.md): THOPUS_GITLAB_OUTSIDE_LOGIN, and
# THOPUS_GITLAB_HOOK_BASES with THOPUS_GITLAB_HOOK_PORT. And for guide and
# guide-refused GITLAB_AGENT, an Agent of the project that implements and
# reviews in place of the chart's two: with stand-in, which needs no model, no
# person is asked to look, as .github/workflows/gitlab.yml runs them.

KEEP=$MANUAL_NAME-units     # the subgroup of the rendered repositories
CLUSTERS=$MANUAL_NAME-guide # the subgroup the cluster's GitProvider owns
UNIT=$MANUAL_NAME-orders PROVIDER=$MANUAL_NAME-gitlab
IMPLEMENTER=${GITLAB_AGENT:-implementer} REVIEWER=${GITLAB_AGENT:-reviewer}

# --- GitLab ----------------------------------------------------------------------

# lab METHOD PATH [BODY]: a call to the API. body FILTER: the last answer through jq.
lab() { http THOPUS_GITLAB_TOKEN "$1" "$THOPUS_GITLAB_URL/api/v4$2" "${3:-}"; }
body() { local f=$1; shift; printf '%s' "$http_body" | jq -r "$@" "$f"; }
# escaped PATH: a full path as one segment of an address.
escaped() { printf '%s' "$1" | sed 's|/|%2F|g'; }
# every PATH FILTER: FILTER of each page of a list, of 100 a page; fails when a page does.
every() {
  local page=1 sep='?'
  case $1 in *\?*) sep='&' ;; esac
  while :; do
    lab GET "$1${sep}per_page=100&page=$page"
    [ "$http_status" = 200 ] || return 1
    body "$2"
    [ "$(body length)" = 100 ] || return 0
    page=$((page + 1))
  done
}
# subgroups: ID<TAB>PATH of each one that isn't on its way out.
subgroups() {
  every "/groups/$GROUP_ID/subgroups?all_available=true" \
    '.[] | select(.marked_for_deletion_on == null) | "\(.id)\t\(.path)"'
}

preflight() {
  local link
  tool git "install git"
  tool curl "install curl"
  tool jq "install jq"
  cleaning || tool go "start this as ./dev run hack/manual.sh ..., or install the Go of go.mod"
  setting THOPUS_GITLAB_URL "GitLab's address" https://gitlab.com
  THOPUS_GITLAB_URL=${THOPUS_GITLAB_URL%/}
  setting THOPUS_GITLAB_GROUP "The test group's full path"
  link="$THOPUS_GITLAB_URL/-/user_settings/personal_access_tokens?name=$MANUAL_NAME&scopes=api,write_registry"
  secret THOPUS_GITLAB_TOKEN "A personal access token, made at $link"
  if [ -n "$THOPUS_GITLAB_TOKEN" ] && [ -n "$THOPUS_GITLAB_GROUP" ] && command -v jq >/dev/null; then
    preflight_token "$link"
  fi
  if cleaning; then
    MANUAL_CONTEXT=${MANUAL_CONTEXT:-$(recall MANUAL_CONTEXT)} GITLAB_PROJECT=$(recall GITLAB_PROJECT)
    return
  fi
  if wanted guide guide-refused; then preflight_cluster; fi
}

preflight_token() {
  local scope lacks='' scopes role names
  lab GET /user
  if [ "$http_status" != 200 ]; then
    missing "a token GitLab takes" "$THOPUS_GITLAB_URL answers $http_status; make one at $1"
    return
  fi
  LOGIN=$(body .username) USER_ID=$(body .id)
  lab GET /personal_access_tokens/self
  scopes=" $(body '.scopes // [] | join(" ")' 2>/dev/null) "
  for scope in api write_registry; do case $scopes in *" $scope "*) ;; *) lacks="$lacks $scope" ;; esac; done
  if [ -z "$lacks" ]; then have "the token of $LOGIN, with api and write_registry"; else missing "scopes of the token" "$lacks; make one at $1"; fi

  lab GET "/groups/$(escaped "$THOPUS_GITLAB_GROUP")?with_projects=false"
  if [ "$http_status" != 200 ]; then
    missing "group $THOPUS_GITLAB_GROUP" "GitLab answers $http_status; make one at $THOPUS_GITLAB_URL/groups/new"
    return
  fi
  GROUP_ID=$(body .id)
  role=$(lab GET "/groups/$GROUP_ID/members/all/$USER_ID"; body '.access_level // 0' 2>/dev/null)
  if [ "${role:-0}" -ge 50 ] 2>/dev/null; then have "$LOGIN owns $THOPUS_GITLAB_GROUP"; else missing "an owner's token" "$LOGIN is no owner of $THOPUS_GITLAB_GROUP"; fi
  lab GET "/namespaces/$GROUP_ID"
  PLAN=$(body '.plan // "unknown"' 2>/dev/null)
  have "plan: ${PLAN:-unknown}"
  if cleaning; then return; fi

  # What the sitting doesn't own means that the group is in use.
  if ! names=$(others); then
    missing "what $THOPUS_GITLAB_GROUP holds" "GitLab doesn't list it"
  elif [ -n "$names" ]; then
    missing "a group that holds nothing else" "$THOPUS_GITLAB_GROUP has $(printf '%s' "$names" | tr '\n' ' ')"
  else
    have "nothing in $THOPUS_GITLAB_GROUP but the sitting's own"
  fi
  if wanted gate release folder-release image guide; then
    lab GET "/groups/$GROUP_ID/runners?status=online&per_page=1"
    if [ "$(body length 2>/dev/null)" = 1 ]; then
      have "a runner online for the group"
    else
      missing "a runner online for $THOPUS_GITLAB_GROUP" "GitLab answers $http_status and names none: $THOPUS_GITLAB_URL/groups/$THOPUS_GITLAB_GROUP/-/runners"
    fi
  fi
  if [ "$PLAN" = free ]; then
    without "the AgentAccess suite of contracts" "the free tier makes no project access tokens"
    leave_out "the free tier makes no project access tokens, which the agents need" guide
  elif [ "$PLAN" != unknown ]; then
    leave_out "plan $PLAN has project access tokens, so nothing is refused; a group on the free tier shows it" token-refused guide-refused
  fi
}
# others: the projects and subgroups of the group that aren't the sitting's.
others() {
  local all subs
  all=$(every "/groups/$GROUP_ID/projects?include_subgroups=false" '.[] | select(.marked_for_deletion_on == null) | .path') || return 1
  subs=$(subgroups) || return 1
  printf '%s\n' "$all" "$subs" | awk -F'\t' '{ print $NF }' | grep -v -e '^$' -e "^$MANUAL_NAME-" || true
}

preflight_cluster() {
  local both="guide guide-refused" version
  # shellcheck disable=SC2086 # two checks
  if ! command -v kubectl >/dev/null; then leave_out "no kubectl" $both; return; fi
  setting MANUAL_CONTEXT "The kubeconfig context of the cluster with thopus ($(kubectl config get-contexts -o name 2>/dev/null | tr '\n' ' '))" -
  # shellcheck disable=SC2086
  if [ -z "$MANUAL_CONTEXT" ]; then leave_out "no cluster named" $both; return; fi
  setting GITLAB_PROJECT "The project's namespace on the cluster" webshop
  if ! kube get crd units.factory.thopus.io -o name >/dev/null 2>&1; then
    missing "thopus on context $MANUAL_CONTEXT" "no CRD units.factory.thopus.io there; docs/getting-started.md installs it"
    return
  fi
  version=$(kube get deployments -A -l control-plane=controller-manager -o 'jsonpath={.items[*].spec.template.spec.containers[*].image}' 2>/dev/null)
  have "cluster $MANUAL_CONTEXT, where these checks run: ${version:-thopus}"
  if kube get project "$GITLAB_PROJECT" -o name >/dev/null 2>&1; then have "project $GITLAB_PROJECT"; else missing "project $GITLAB_PROJECT" "kubectl get projects -A lists them"; fi
  if kube auth can-i create secrets >/dev/null 2>&1; then have "the right to make Secrets there"; else missing "the right to make Secrets in $GITLAB_PROJECT" "use a context that may"; fi
  if kube get agent "$IMPLEMENTER" "$REVIEWER" -o name >/dev/null 2>&1; then have "Agents $IMPLEMENTER and $REVIEWER"; else missing "Agents $IMPLEMENTER and $REVIEWER in $GITLAB_PROJECT" "the chart makes them (docs/getting-started.md)"; fi
}

versions() {
  lab GET /version
  echo "gitlab: $THOPUS_GITLAB_URL $(body '.version // "version unknown"' 2>/dev/null), group $THOPUS_GITLAB_GROUP, plan ${PLAN:-unknown}"
  git --version
  go version
  [ -z "${MANUAL_CONTEXT:-}" ] || echo "cluster: $(kube get deployments -A -l control-plane=controller-manager -o 'jsonpath={.items[*].spec.template.spec.containers[*].image}')"
}

# --- Go tests --------------------------------------------------------------------

# go_tests PATTERN [VAR=VALUE...]: the adapter's tests that match, against GitLab;
# $GO_LOG is what they said. Its exit code is theirs.
go_tests() {
  local pattern=$1
  shift
  GO_LOG=$STATE/go.log
  (
    # shellcheck disable=SC2163 # each argument is VAR=VALUE
    export THOPUS_GITLAB_URL THOPUS_GITLAB_GROUP THOPUS_GITLAB_TOKEN "$@"
    cd "$ROOT" && go test -count=1 -v -timeout 120m ./internal/adapters/gitlab/ -run "$pattern"
  ) 2>&1 | redact | tee "$GO_LOG"
  return "${PIPESTATUS[0]}"
}
# go_test NAME: one of them, on the repositories that stay for the next check.
go_test() {
  go_tests "^$1\$" "THOPUS_GITLAB_KEEP=$KEEP" || true
  if grep -q "^--- PASS: $1 " "$GO_LOG"; then pass "$1 against GitLab"; return; fi
  if grep -q "^--- SKIP: $1 " "$GO_LOG"; then skip "$1 skipped, and says why above"; fi
  fail "$1 against GitLab"
}
# rendered: asks before the subgroup of the rendered repositories is made.
rendered() {
  lab GET "/groups/$(escaped "$THOPUS_GITLAB_GROUP/$KEEP")"
  [ "$http_status" != 404 ] ||
    will_make "subgroup $THOPUS_GITLAB_URL/$THOPUS_GITLAB_GROUP/$KEEP, with a private project per kind of app, rendered from this checkout's templates" \
      "pipelines on the group's runners, which use its compute minutes"
}

check_contracts() {
  local rc=0
  will_make "a subgroup $MANUAL_NAME-... of $THOPUS_GITLAB_GROUP for each subtest, which the subtest removes"
  go_tests 'ContractIntegration$' || rc=$?
  note "$(grep -c '^ *--- PASS' "$GO_LOG" || true) passed, $(grep -c '^ *--- FAIL' "$GO_LOG" || true) failed, $(grep -c '^ *--- SKIP' "$GO_LOG" || true) skipped; each skip says why above"
  [ "$rc" = 0 ] && ! grep -q '^--- PASS' "$GO_LOG" && fail "no suite ran"
  same "the suites' exit code" "$rc" 0
}
check_gate() { rendered; go_test TestUnitGateIntegration; }
check_release() { rendered; go_test TestUnitReleaseIntegration; }
check_folder_release() { rendered; go_test TestUnitFolderReleaseIntegration; }
check_image() { rendered; go_test TestUnitImageIntegration; }
check_token_refused() { go_test TestAgentTokenRefusalIntegration; }

# --- on the cluster --------------------------------------------------------------

kube() { kubectl --context "$MANUAL_CONTEXT" -n "$GITLAB_PROJECT" "$@"; }
# condition KIND/NAME TYPE: its "status reason message".
condition() { kube get "$1" -o "jsonpath={range .status.conditions[?(@.type==\"$2\")]}{.status} {.reason} {.message}{end}" 2>/dev/null; }
holds() { case $(condition "$1" "$2") in "True "*) return 0 ;; *) return 1 ;; esac; }
phase_is() { [ "$(kube get "$1" -o 'jsonpath={.status.phase}' 2>/dev/null)" = "$2" ]; }
# wait_for SECONDS KIND/NAME TYPE: until the condition is True; says what it was instead.
wait_for() {
  until_true "$1" "$2 is $3" holds "$2" "$3" || { note "$3: $(condition "$2" "$3")"; stop "$2 is not $3"; }
  note "$3: $(condition "$2" "$3")"
}

# provider: the guide's Secret and GitProvider, under the sitting's own names
# and on a subgroup of its own.
provider() {
  lab GET "/groups/$(escaped "$THOPUS_GITLAB_GROUP/$CLUSTERS")"
  if [ "$http_status" = 404 ]; then
    will_make "subgroup $THOPUS_GITLAB_URL/$THOPUS_GITLAB_GROUP/$CLUSTERS"
    lab POST /groups "{\"name\": \"$CLUSTERS\", \"path\": \"$CLUSTERS\", \"parent_id\": $GROUP_ID, \"visibility\": \"private\"}"
    [ "$http_status" = 201 ] || stop "making $CLUSTERS: HTTP $http_status, $(body '.message // ""')"
  elif [ "$http_status" != 200 ]; then
    stop "reading $CLUSTERS: HTTP $http_status"
  fi
  if ! kube get gitprovider "$PROVIDER" -o name >/dev/null 2>&1; then
    will_make "Secret and GitProvider $PROVIDER in $GITLAB_PROJECT on $MANUAL_CONTEXT, with the token"
    if ! kube get secret "$PROVIDER" -o name >/dev/null 2>&1; then
      # From the environment to kubectl's stdin: on no command line, in no file.
      S_TOKEN=$THOPUS_GITLAB_TOKEN jq -n --arg name "$PROVIDER" --arg user "$LOGIN" \
        '{apiVersion: "v1", kind: "Secret", metadata: {name: $name}, stringData: {username: $user, token: $ENV.S_TOKEN}}' | kube create -f -
    fi
    kube apply -f - <<YAML
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata: {name: $PROVIDER}
spec:
  provider: gitlab
  url: $THOPUS_GITLAB_URL
  owner: $THOPUS_GITLAB_GROUP/$CLUSTERS
  credentialsSecretRef: {name: $PROVIDER}
YAML
  fi
}

# crewed: the first app on that provider, and the page's own issue; $PROJECT
# is its path in the API, $TASK the Task the issue becomes.
crewed() {
  local samples=$ROOT/config/samples/first-app issue
  PROJECT=/projects/$(escaped "$THOPUS_GITLAB_GROUP/$CLUSTERS/$UNIT") TASK=$UNIT-1
  provider
  if ! kube get unit "$UNIT" -o name >/dev/null 2>&1; then
    will_make "Problem $MANUAL_NAME-core, Unit and Crew $UNIT in $GITLAB_PROJECT, from config/samples/first-app" \
      "project $THOPUS_GITLAB_URL/$THOPUS_GITLAB_GROUP/$CLUSTERS/$UNIT" "$1"
    # Without its deploy: the sitting has no DeployTarget.
    sed "s/orders-cli/$UNIT/g; s/webshop-core/$MANUAL_NAME-core/g; /gitProviderRef:/{n;s/name: .*/name: $PROVIDER/;}; /^  deploy:/,\$d" \
      "$samples/story.yaml" | kube apply -f -
    sed "s/orders-cli/$UNIT/g; s/name: implementer$/name: $IMPLEMENTER/; s/name: reviewer$/name: $REVIEWER/" "$samples/crew.yaml" |
      kube apply -f -
  fi
  wait_for 600 "unit/$UNIT" Scaffolded
  until_true 600 "the crew waits for an issue" phase_is "crew/$UNIT" Idle || kube get crew "$UNIT" -o yaml
  lab GET "$PROJECT/issues?state=all&per_page=100"
  if [ "$(body '[.[] | select(.title == "Total an order")] | length')" = 0 ]; then
    issue=$(awk '/issue\.md/ { on = 1; next } on && /^```$/ { exit } on' "$ROOT/docs/getting-started/first-app.md" | sed "s/orders-cli/$UNIT/g")
    lab POST "$PROJECT/issues" "$(jq -n --arg b "$issue" '{title: "Total an order", description: $b, labels: "status/ready"}')"
    [ "$http_status" = 201 ] || stop "filing the issue: HTTP $http_status"
    pass "filed $(body .web_url)"
  fi
  until_true 600 "the crew started a Task" kube get task "$TASK" -o name || stop "no Task $TASK"
}
task_ended() { phase_is "task/$1" Merged || phase_is "task/$1" Failed; }

check_guide() {
  local merged number said long=3600
  [ "$IMPLEMENTER" != stand-in ] || long=1200 # no model to wait for
  crewed "one Task, whose agents spend from the cluster's model account"
  until_true "$long" "Task $TASK ended" task_ended "$TASK" || note "Progressing: $(condition "task/$TASK" Progressing)"
  kube get task "$TASK" -o wide
  kube get unit "$UNIT" -o yaml
  same "the Task's phase" "$(kube get task "$TASK" -o 'jsonpath={.status.phase}')" Merged
  lab GET "$PROJECT/merge_requests?state=merged&per_page=100"
  merged=$(body '.[0].web_url // empty') number=$(body '.[0].iid // empty')
  [ -n "$merged" ] || stop "GitLab has no merged merge request"
  note "$merged, merged at $(body '.[0].merged_at') at $(body '.[0].sha')"
  lab GET "$PROJECT/merge_requests/$number/pipelines"
  same "the required check in GitLab CI" "$(body '.[0].status // "none"')" success
  if [ "$IMPLEMENTER" = stand-in ]; then
    said=$(lab GET "$PROJECT/merge_requests/$number"; body '.description // ""')
    has "the implementer's summary" "$said" "STAND-IN.md"
    said=$(every "$PROJECT/merge_requests/$number/notes?sort=asc" '.[] | select(.system | not) | .body')
    has "the review" "$said" "Stand-in review: fine."
    return
  fi
  eyes "Read the merged merge request beside the guide, docs/guides/github.md" "$merged" \
    "the implementer's summary, a review, a green pipeline, and nothing that the guide or the first-app page says otherwise"
}

check_guide_refused() {
  crewed "one Task that no agent starts, so it spends nothing"
  until_true 600 "the Task says why it waits" refused "$TASK" || true
  note "Progressing: $(condition "task/$TASK" Progressing)"
  has "the Task's words" "$(condition "task/$TASK" Progressing)" "GitProvider $PROVIDER gives agents no credential"
  has "  with the project" "$(condition "task/$TASK" Progressing)" "$THOPUS_GITLAB_GROUP/$CLUSTERS/$UNIT"
}
refused() { case $(condition "task/$1" Progressing) in "False NeedsProjectAccessTokens "*) return 0 ;; *) return 1 ;; esac; }

# --- cleaning up -----------------------------------------------------------------

made() {
  local kind name all id path
  # The cluster first: while the GitProvider is there, thopus makes things again.
  if [ -n "${MANUAL_CONTEXT:-}" ] && [ "$MANUAL_CONTEXT" != none ]; then
    for kind in problem gitprovider secret; do
      all=$(kube get "$kind" -o name) || {
        echo "context $MANUAL_CONTEXT doesn't answer; if that cluster is gone, start this with MANUAL_CONTEXT=none" >&2
        return 1
      }
      for name in $all; do
        case ${name##*/} in "$MANUAL_NAME"-*) printf 'k8s/%s/%s\t%s %s in %s on %s\n' "$kind" "${name##*/}" "$kind" "${name##*/}" "$GITLAB_PROJECT" "$MANUAL_CONTEXT" ;; esac
      done
    done
  fi
  all=$(subgroups) || return 1
  while IFS=$'\t' read -r id path; do
    case $path in "$MANUAL_NAME"-*) printf 'group/%s/%s\tsubgroup %s/%s/%s with its projects, packages and images\n' "$id" "$path" "$THOPUS_GITLAB_URL" "$THOPUS_GITLAB_GROUP" "$path" ;; esac
  done <<<"$all"
}

unmake() {
  local id full kind
  case $1 in
    k8s/*)
      kind=${1#k8s/}
      kube delete "${kind%%/*}" "${1##*/}" --timeout=5m
      ;;
    group/*)
      id=${1#group/} id=${id%%/*}
      lab DELETE "/groups/$id"
      [ "$http_status" = 202 ] || return 1
      # GitLab keeps a deleted group for days, under a new path; a second call
      # removes it at once, where the plan and the version let it.
      lab GET "/groups/$id?with_projects=false"
      [ "$http_status" = 200 ] || return 0
      full=$(body .full_path)
      lab DELETE "/groups/$id?permanently_remove=true&full_path=$(escaped "$full")"
      [ "$http_status" = 202 ] || echo "GitLab keeps $full, marked for deletion, and removes it by itself within 30 days: it answers HTTP $http_status to removing it now"
      return 0
      ;;
    *) return 1 ;;
  esac
}
