# shellcheck shell=bash
# What hack/cluster-checks.sh (Cluster Checks, on a runner) and the sittings on
# a throwaway cluster (hack/manual/*.sh) both do to a cluster that was made for
# them (#361): reach its Gitea, make a person's account there, file an issue a
# Crew takes, register an external Agent. Sourced, never run. bash 3.2.
#
#   KUBECTL   the kubectl command line, with the kubeconfig or context of that
#             cluster (required: nothing here falls back to the current context)
#   HELM      helm's, the same way
#   PROJECT   the project's namespace (default webshop)
#   GIT_PORT  the port on localhost Gitea is forwarded to (default 3300)
#   WORK      a folder for what is under way
#
# A password or a token is only ever in a variable, and goes to a program on
# stdin or in its environment, never as an argument.

PROJECT=${PROJECT:-webshop}
GIT_PORT=${GIT_PORT:-3300}
G=factory.thopus.io

k() { ${KUBECTL:?the kubectl of the cluster made for this} "$@"; }
kp() { k -n "$PROJECT" "$@"; }
helm_() { ${HELM:?the helm of the cluster made for this} "$@"; }
# value OBJECT JQ: one value of an object of the project, empty when it has none.
value() { kp get "$1" -o json 2>/dev/null | jq -r "($2) // empty" 2>/dev/null; }
random() { LC_ALL=C tr -dc 'a-zA-Z0-9' </dev/urandom 2>/dev/null | head -c 32 || true; }
# config_quote VALUE: as a line of curl's config file takes it.
config_quote() {
  local v=${1//\\/\\\\} q='\"'
  printf '"%s"' "${v//\"/$q}"
}

# --- waiting -----------------------------------------------------------------

# wait_for SECONDS CMD...: tries CMD every CLUSTER_POLL seconds (5); fails when
# it never succeeds.
wait_for() {
  local end=$((SECONDS + $1))
  shift
  while ! "$@"; do
    [ "$SECONDS" -lt "$end" ] || return 1
    sleep "${CLUSTER_POLL:-5}"
  done
}
# is OBJECT JQ WANT: whether the value is WANT now.
is() { [ "$(value "$1" "$2")" = "$3" ]; }

# --- port-forwards -------------------------------------------------------------

FORWARDS=
# forward_start NS TARGET LOCAL REMOTE: kubectl in the background, by exec: what
# unforward ends is kubectl itself, not a shell around it.
forward_start() { (exec ${KUBECTL:?} -n "$1" port-forward "$2" "$3:$4") >/dev/null 2>&1 & }
# forward NS TARGET LOCAL REMOTE PATH: until unforward, http://localhost:LOCAL
# is TARGET's port REMOTE. PATH answers once it is up. A port something else
# listens on is refused, or its owner would get what is meant for Gitea.
forward() {
  local ns=$1 target=$2 port=$3 remote=$4 path=$5 pid
  forwards_left
  if curl -sS --noproxy '*' -m 5 -o /dev/null "http://localhost:$port/" 2>/dev/null; then
    echo "port $port on this machine is taken" >&2
    return 1
  fi
  forward_start "$ns" "$target" "$port" "$remote"
  pid=$!
  FORWARDS="$FORWARDS $pid"
  echo "$pid" >>"$WORK/forwards"
  # shellcheck disable=SC2317,SC2329 # wait_for calls it
  forward_up() { kill -0 "$pid" 2>/dev/null && curl -fsS --noproxy '*' -m 5 -o /dev/null "http://localhost:$port$path" 2>/dev/null; }
  wait_for 60 forward_up || { echo "$ns/$target does not answer on port $port" >&2; return 1; }
}
# forwards_left: ends the ones a check that stopped halfway left behind, and
# nothing that has their number since.
forwards_left() {
  local pid
  [ -f "$WORK/forwards" ] || return 0
  while read -r pid; do
    case " $FORWARDS " in *" $pid "*) continue ;; esac
    case $(ps -o args= -p "$pid" 2>/dev/null) in *kubectl*port-forward*) kill "$pid" 2>/dev/null || true ;; esac
  done <"$WORK/forwards"
}
unforward() {
  local pid
  for pid in $FORWARDS; do kill "$pid" 2>/dev/null || true; done
  FORWARDS=
}

# --- Gitea -------------------------------------------------------------------

# admin_password: the chart's Gitea's, into $GIT_ADMIN and $GIT_PASSWORD.
admin_password() {
  GIT_ADMIN=$(k -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
  GIT_PASSWORD=$(k -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
  [ -n "$GIT_ADMIN" ] && [ -n "$GIT_PASSWORD" ]
}
# as USER PASSWORD METHOD PATH [BODY]: a call of Gitea's API, its answer on
# stdout; fails on an HTTP error, saying the status. The path begins with /.
as() {
  local user=$1 password=$2 method=$3 path=$4 body=${5:-} config
  config="user = $(config_quote "$user:$password")"
  if [ -n "$body" ]; then
    # curl's config file takes one line: jq -c gives it.
    config="$config"$'\n'"header = \"Content-Type: application/json\""$'\n'"data-binary = $(config_quote "$body")"
  fi
  printf '%s\n' "$config" |
    curl -sS --noproxy '*' -K - --fail-with-body -m 60 -X "$method" "http://localhost:$GIT_PORT/api/v1$path"
}
gitea() { as "$GIT_ADMIN" "$GIT_PASSWORD" "$@"; }
# git_forward: Gitea on localhost, and its admin's password known.
git_forward() { admin_password && forward gitea service/gitea "$GIT_PORT" 3000 /api/v1/version; }

# account NAME PASSWORD: a person's account in Gitea, which administers
# nothing. One that is there gets this password.
account() {
  local body
  body=$(NAME=$1 PASS=$2 jq -cn '{username: env.NAME, email: (env.NAME + "@example.invalid"), password: env.PASS, must_change_password: false}')
  if gitea GET "/users/$1" >/dev/null 2>&1; then
    body=$(NAME=$1 PASS=$2 jq -cn '{source_id: 0, login_name: env.NAME, password: env.PASS, must_change_password: false}')
    gitea PATCH "/admin/users/$1" "$body" >/dev/null
  else
    gitea POST /admin/users "$body" >/dev/null
  fi
}
# builder NAME: puts the account in the project's team builders, which may
# write and review but owns nothing (docs/guides/approvals.md).
builder() {
  local id
  id=$(gitea GET "/orgs/$PROJECT/teams?limit=50" | jq -r '.[] | select(.name == "builders") | .id')
  if [ -z "$id" ]; then
    id=$(gitea POST "/orgs/$PROJECT/teams" '{"name":"builders","includes_all_repositories":true,"permission":"write","units_map":{"repo.code":"write","repo.issues":"write","repo.pulls":"write"}}' | jq -r .id)
  fi
  gitea PUT "/teams/$id/members/$1" >/dev/null
}
# access_token NAME PASSWORD TOKEN_NAME: a token of the account with the scopes
# docs/guides/external-agents.md asks for, on stdout.
access_token() {
  as "$1" "$2" DELETE "/users/$1/tokens/$3" >/dev/null 2>&1 || true
  as "$1" "$2" POST "/users/$1/tokens" \
    "$(NAME=$3 jq -cn '{name: env.NAME, scopes: ["write:repository", "write:issue", "read:user"]}')" | jq -r .sha1
}

# --- the factory -----------------------------------------------------------------

# repository UNIT: owner/name of the repository its code is in.
repository() {
  value "unit.$G/$1" '.status.repositoryURL | sub("/+$"; "") | sub("\\.git$"; "") | split("/") | .[-2:] | join("/")'
}
# label REPO NAME: makes the label when the repository lacks it, and prints its ID.
label() {
  local id
  id=$(gitea GET "/repos/$1/labels?limit=100" | jq -r --arg n "$2" '[.[] | select(.name == $n) | .id][0] // empty')
  [ -n "$id" ] || id=$(gitea POST "/repos/$1/labels" "$(jq -cn --arg n "$2" '{name: $n, color: "#888888"}')" | jq -r .id)
  printf '%s' "$id"
}
# issue UNIT TITLE [LABEL...]: files an issue the Unit's Crew takes, with the
# labels and status/ready last, and prints its number.
issue() {
  local unit=$1 title=$2 repo n l
  shift 2
  repo=$(repository "$unit")
  n=$(gitea POST "/repos/$repo/issues" "$(jq -cn --arg t "$title" '{title: $t, body: ("Asked by a check of the release.\n\n## Acceptance criteria\n\n- [ ] The change is there.\n")}')" | jq -r .number)
  for l in "unit/$unit" "$@" status/ready; do
    gitea POST "/repos/$repo/issues/$n/labels" "{\"labels\":[$(label "$repo" "$l")]}" >/dev/null
  done
  printf '%s' "$n"
}
# task_of UNIT ISSUE: the newest Task of the issue that implements it.
task_of() {
  kp get tasks."$G" -o json | jq -r --arg u "$1" --argjson i "$2" '
    [.items[] | select((.spec.kind // "Implement") == "Implement" and .spec.unitRef.name == $u and .spec.issue == $i)]
    | sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty'
}
# issue_is UNIT ISSUE PHASE: whether its Task is in that phase now.
issue_is() {
  local task
  task=$(task_of "$1" "$2")
  [ -n "$task" ] && is "task.$G/$task" .status.phase "$3"
}
# tasks_said: the Tasks and why each is where it is, for a check that failed.
tasks_said() {
  kp get tasks."$G" -o json | jq -r '.items[] | "\(.metadata.name) \(.status.phase // "-") " +
    ([.status.conditions[]? | "\(.type)=\(.status) \(.reason): \(.message)"] | join("; "))' | cut -c1-600
}

# has_spec KINDS FIELD: whether the installed release's spec of the kind has FIELD.
has_spec() {
  k get crd "$1.$G" -o json | jq -e --arg f "$2" \
    '[.spec.versions[].schema.openAPIV3Schema.properties.spec.properties | has($f)] | any' >/dev/null
}
# chart_version: the chart version installed, into $CHART_VERSION.
chart_version() {
  CHART_VERSION=$(helm_ -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
  [ -n "$CHART_VERSION" ]
}
# set_values --set A=B...: changes settings of the installed release, at its version.
set_values() {
  chart_version || return 1
  helm_ upgrade thopus "oci://${REGISTRY:-ghcr.io/jairjosafath/thopus}/charts/thopus" --version "$CHART_VERSION" \
    -n thopus-system --reuse-values --wait --timeout 15m "$@"
}

# external_agent NAME ACCOUNT CREW LABEL: registers ACCOUNT as external Agent
# NAME and sends it CREW's issues with LABEL (docs/guides/external-agents.md, step 1).
external_agent() {
  local me
  me=$(k auth whoami -o jsonpath='{.status.userInfo.username}')
  jq -n --arg n "$1" --arg a "$2" --arg me "$me" --arg g "$G/v1beta1" '
    {apiVersion: $g, kind: "Agent", metadata: {name: $n}, spec: {description: "A check of the release.",
      harness: "external", external: {account: $a, roles: ["implementer"], delegateOf: $me}}}' | kp apply -f -
  kp patch "crew.$G/$3" --type merge -p \
    "$(jq -cn --arg l "$4" --arg n "$1" '{spec: {routes: [{label: $l, implementer: {name: $n}}]}}')"
}
# as_outside ACCOUNT TOKEN CMD...: CMD, git's and thopus's credentials for the
# forwarded Gitea in its environment alone: no git config is written, where the
# guide's own step sets the global one.
as_outside() {
  local account=$1 token=$2
  shift 2
  # shellcheck disable=SC2016 # git's own shell expands it
  THOPUS_OPERATOR=$(value "gitprovider.$G/gitea" .status.operatorLogin) \
    THOPUS_GIT_HOST=http://localhost:$GIT_PORT THOPUS_GIT_TOKEN=$token GIT_TERMINAL_PROMPT=0 GIT_CONFIG_COUNT=3 \
    GIT_CONFIG_KEY_0=credential.helper GIT_CONFIG_VALUE_0='' \
    GIT_CONFIG_KEY_1="credential.http://localhost:$GIT_PORT.username" GIT_CONFIG_VALUE_1=$account \
    GIT_CONFIG_KEY_2="credential.http://localhost:$GIT_PORT.helper" \
    GIT_CONFIG_VALUE_2='!f() { echo "password=$THOPUS_GIT_TOKEN"; }; f' "$@"
}
# matrix_on: the chart's own homeserver, with an account "you" (docs/guides/matrix.md).
MATRIX_SETS=(--set chat.enabled=true --set chat.homeserver.enabled=true --set chat.homeserver.serverName=thopus.internal
  --set 'chat.homeserver.accounts={you}')
matrix_on() { set_values "${MATRIX_SETS[@]}"; }
# chat_for_you: the project's Chat, with whoever runs this as @you. Their groups
# go in too: on Kind the right comes from one, kubeadm:cluster-admins.
chat_for_you() {
  k auth whoami -o json | jq --arg g "$G/v1beta1" --arg p "$PROJECT" '.status.userInfo as $me |
    {apiVersion: $g, kind: "Chat", metadata: {name: $p}, spec: {credentialsSecretRef: {name: "matrix-bot"},
      people: [{matrixID: "@you:thopus.internal", user: $me.username}
        + ([$me.groups[]? | select(startswith("system:") | not)] | if . == [] then {} else {groups: .} end)]}}' | kp apply -f -
}
# external_folder DIR: what thopus reads of the project, for the forwarded port
# (step 2). It holds no credential.
external_folder() {
  mkdir -p "$1"
  kp get "units.$G,gitproviders.$G,crews.$G" -o json | jq --arg u "http://localhost:$GIT_PORT" '
    (.items[] | select(.kind == "GitProvider") | .spec.url) = $u' >"$1/cluster.yaml"
}
