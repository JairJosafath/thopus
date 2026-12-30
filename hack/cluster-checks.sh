#!/usr/bin/env bash
# The checks of a release that need a cluster and no person (#361,
# #363, #370, #371): the stand-in Agent, a fake Linear and a script in place of
# a person's own agent. Cluster Checks (.github/workflows/cluster-checks.yml)
# makes the throwaway clusters on GitHub's runners and runs these, one step
# each; what only a person can see is a sitting (hack/manual.sh). Never run it
# on a cluster that holds anything: uninstall removes all of the factory.
#
#   hack/cluster-checks.sh CHECK
#
# On one node, after hack/quickstart.sh:
#   requests      a Linear request with the label R&D is accepted, another
#                 declined, by a click in the UI (#370)
#   outside       an external Agent takes an issue with the thopus client, from
#                 the offer to the merge (#371)
#   outside-claude  the same by the real Claude Code over MCP, on a scripted
#                 model (hack/fake-model), with no key
#   approval      a part of an app with crewDefaults waits for a person (#747)
#   image-runner  the guide's image runner turns ImageRunner True, and a
#                 release's image is built (#751)
#   backup        deploy/dedicated/backup.sh, into $WORK/backup (#745), with the
#                 chart's chat homeserver where the release backs it up (#754)
#   matrix        the chart's homeserver: a room answers a person's command
#   uninstall     docs/install/uninstall.md, "Remove everything"
# On a new, empty cluster:
#   install [ARG...]  the chart as hack/quickstart.sh sets it, with no Problem;
#                 ARGs go to helm
#   restore       $WORK/backup comes back, and a Crew merges a change (#745);
#                 you sign in to its chat with your old password (#754)
# On three nodes that share $SHARED:
#   kind-config   prints the Kind configuration, from hack/kind-multinode.yaml
#   shared-class  StorageClass shared, a volume on every node, before install
#   gitea-moves   Gitea comes back on another node than the drained one (#363)
#   go-cache      a second Go change builds on another node, with Pod Security
#                 enforced (#363)
#   project-gone  a deleted project leaves no cache claim (#363)
# On a new, empty cluster, with $FROM the release under the newest API break:
#   across-break  helm refuses the upgrade across it, and changes nothing (#754)
# From the release before ($FROM) to this one:
#   upgrade       the chart's designer Agent stays, and can be deleted (#750)
#   rollback      helm rollback within a minor, and a change merges after it
#
# Each prints "ok", "FAIL" and "skip" lines. Exit 1 when one failed; a check
# the release has nothing for says skip and exits 0. One that fails saves what
# the cluster was doing at that moment (state_saved), before the next check
# changes it and uninstall removes it.
#
#   VERSION   the release checked, without v
#   REGISTRY  where its chart is (default ghcr.io/jairjosafath/thopus)
#   TREE      a checkout of its tag: its samples, guides and deploy/dedicated
#   WORK      a folder that lasts from one check to the next
#   KUBECTL, HELM  the command lines (default kubectl, helm)
#   THOPUS    the release's thopus client (outside, outside-claude)
#   CLAUDE    Claude Code (outside-claude; default claude)
#   EVIDENCE  a folder for the pictures (requests) and for the state of a
#             failed check, CHECK-failed (default $WORK)
#   FROM      the release before, without v (upgrade, rollback, across-break)
#   SHARED    the folder of the machine the three nodes share
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
KUBECTL=${KUBECTL:-kubectl} HELM=${HELM:-helm}
WORK=${WORK:-} TREE=${TREE:-$ROOT}
. "$ROOT/hack/lib/cluster.sh"
AGENT_SANDBOX=https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml
# chart_of VERSION: where its chart is. REGISTRY may hold $VERSION alone, not
# yet released (hack/checkout-release.sh); a release before it is published.
chart_of() {
  local registry=ghcr.io/jairjosafath/thopus
  [ "$1" != "$VERSION" ] || registry=${REGISTRY:-$registry}
  echo "oci://$registry/charts/thopus"
}
# The seconds a minute of waiting has: 0 in the test, which tries once.
MINUTE=${MINUTE:-60}

failed=0
ok() { echo "ok   $*"; }
bad() { echo "FAIL $*"; failed=1; }
# die WHY: a step the rest needs. skip WHY: the release has nothing to check.
die() { echo "FAIL $*"; exit 1; }
skip() { echo "skip $*"; [ -z "${GITHUB_ACTIONS:-}" ] || echo "::notice::$*"; exit 0; }
# within MINUTES WHAT CMD...: waits for CMD, and says where the Tasks are when it never comes.
within() {
  local minutes=$1 what=$2
  shift 2
  if wait_for $((minutes * MINUTE)) "$@"; then ok "$what"; return 0; fi
  tasks_said || true
  die "$what: not within $minutes minutes"
}
problem() { # NAME [SPEC]: the stand-in's sample Problem under another name, SPEC merged in
  k create --dry-run=client -o json -f "$TREE/config/samples/problem/stand-in.yaml" |
    jq --arg n "$1" --argjson more "${2:-"{}"}" '.metadata.name = $n | .spec += $more' | kp apply -f -
}
repositories() { gitea GET "/orgs/$PROJECT/repos?limit=50" | jq -r '.[] | "\(.name) \(.empty)"' | sort; }

# remembered: what the project's repositories hold, a line for each main's
# commit and each issue with who wrote it.
remembered() {
  local repo
  for repo in $(gitea GET "/orgs/$PROJECT/repos?limit=50" | jq -r '.[] | select(.empty | not) | .name'); do
    gitea GET "/repos/$PROJECT/$repo/branches/main" | jq -r --arg r "$repo" '"commit \($r) \(.commit.id)"'
    gitea GET "/repos/$PROJECT/$repo/issues?state=all&type=issues&limit=50" |
      jq -r --arg r "$repo" '.[] | "issue \($r) \(.number) \(.user.login) \(.title)"'
  done
}

# --- what a failed check leaves ------------------------------------------------

# secret_values: a line for each line of each Secret's value, but Helm's own
# records, plain addresses and what is too short to be a credential.
secret_values() {
  k get secrets -A -o json --request-timeout=30s | jq -r '.items[] | select(.type != "helm.sh/release.v1") | .data // {} | .[]
    | (try @base64d catch empty) | split("\n")[] | select(length >= 12 and (test("^https?://[^@]*$") | not))' | sort -u
}
# masked: stdin without the lines' parts in $hidden, which awk reads from a
# pipe: no value is an argument or in a file.
masked() {
  awk 'FNR == NR { hide[++n] = $0; next }
    { for (i = 1; i <= n; i++) while (at = index($0, hide[i])) $0 = substr($0, 1, at - 1) "<hidden>" substr($0, at + length(hide[i])); print }' \
    <(printf '%s\n' "$hidden") -
}
# state_saved CHECK: into $EVIDENCE/CHECK-failed, what says why nothing moved:
# the operator's log and each CI runner's, each pod with how its containers
# ended, the events, the project's objects, and Gitea's queue and runners. No
# Secret is asked for but to take its values out of all of it; when they can't
# be read, nothing is saved. A runner's init container holds the registration
# token: its log is left out, its exit code is with the pods.
state_saved() {
  local dir=${EVIDENCE:-$WORK}/$1-failed hidden pod status
  hidden=$(secret_values 2>/dev/null) || hidden=
  [ -n "$hidden" ] || { echo "the Secrets can't be read, to leave them out: no state is saved"; return 0; }
  mkdir -p "$dir"
  k -n thopus-system logs deployment/thopus-controller-manager --timestamps --tail=5000 --request-timeout=30s 2>&1 | masked >"$dir/operator.log"
  for pod in $(kp get pods -l "$G/ci-runner" -o name --request-timeout=30s 2>/dev/null); do
    kp logs "$pod" -c runner --timestamps --tail=1000 --request-timeout=30s 2>&1 | masked >"$dir/runner-${pod#pod/}.log"
  done
  k get pods -A -o json --request-timeout=30s 2>&1 | jq '[.items[] | {namespace: .metadata.namespace, name: .metadata.name,
    created: .metadata.creationTimestamp, deleted: .metadata.deletionTimestamp, node: .spec.nodeName, phase: .status.phase,
    reason: .status.reason, message: .status.message,
    runner: ((.metadata.annotations // {}) | with_entries(select(.key | contains("/runner-")))),
    conditions: [.status.conditions[]? | {type, status, reason, message, lastTransitionTime}],
    containers: [(.status.initContainerStatuses, .status.containerStatuses)[]? | {name, ready, restartCount, state, lastState}]}]' 2>&1 |
    masked >"$dir/pods.json"
  k get events -A --sort-by=.lastTimestamp --request-timeout=30s 2>&1 | masked >"$dir/events.txt"
  kp get "projects.$G,gitproviders.$G,problems.$G,units.$G,crews.$G,tasks.$G" -o yaml --request-timeout=30s 2>&1 | masked >"$dir/objects.yaml"
  if [ -n "${GIT_PASSWORD:-}" ] && gitea GET /version >/dev/null 2>&1 || git_forward; then
    for status in queued waiting in_progress; do
      echo "--- jobs $status"
      gitea GET "/orgs/$PROJECT/actions/jobs?status=$status&limit=50" |
        jq -c '.jobs[]? | {id, run_id, name, status, labels, runner_id, runner_name, created_at, started_at, html_url}'
    done 2>&1 | masked >"$dir/queue.txt"
    { echo "--- runners"; gitea GET "/orgs/$PROJECT/actions/runners?limit=50" |
      jq -c '.runners[]? | {id, name, status, busy, ephemeral, labels: [.labels[]?.name]}'; } 2>&1 | masked >>"$dir/queue.txt"
  else
    echo "Gitea does not answer" >"$dir/queue.txt"
  fi
  echo "what the cluster was doing is in $1-failed"
}
# finish: the last thing of each check.
finish() {
  local code=$?
  trap - EXIT
  [ "$code" = 0 ] || state_saved "$check" || true
  unforward
  exit "$code"
}

# --- one node ----------------------------------------------------------------

requests() {
  has_spec problems requestSources || skip "this release takes no requests from Linear"
  local port=4010 gateway pid items key
  # The operator reaches the runner through the nodes' network.
  gateway=$(docker network inspect kind | jq -r '[.[0].IPAM.Config[].Gateway | select(. != null and (contains(":") | not))][0] // empty')
  [ -n "$gateway" ] || die "Docker's network kind has no IPv4 gateway"
  (cd "$ROOT" && go build -o "$WORK/fake-linear" ./hack/fake-linear)
  "$WORK/fake-linear" -listen ":$port" -team ENG -label 'R&D' -item 'Accept me' -item 'Decline me' &
  pid=$!
  FORWARDS="$FORWARDS $pid"
  # shellcheck disable=SC2317,SC2329
  fake() { curl -fsS --noproxy '*' -m 10 "http://127.0.0.1:$port/$1"; }
  wait_for 60 fake items >/dev/null || die "the fake Linear does not answer"
  key=$(fake key)
  jq -n --arg k "$(printf '%s' "$key" | base64 | tr -d '\n')" \
    '{apiVersion: "v1", kind: "Secret", metadata: {name: "linear-check"}, data: {token: $k}}' | kp apply -f -
  set_values --set "requests.linear.apiURL=http://$gateway:$port/graphql" --set ui.actions.enabled=true --set ui.auth.account.enabled=false
  kp patch "problem.$G/stand-in-demo" --type merge -p '{"spec":{"requestSources":[
    {"name":"product","linear":{"team":"ENG","label":"R&D"},"credentialsSecretRef":{"name":"linear-check"},"mode":"Ask"}]}}'
  # shellcheck disable=SC2317,SC2329
  stage() { is "problem.$G/stand-in-demo" "[.status.requests[]? | select(.source == \"product\" and .number == $1) | .stage][0]" "$2"; }
  within 5 "request ENG-412 waits for a person" stage 412 Waiting
  within 5 "request ENG-413 waits for a person" stage 413 Waiting

  forward thopus-system svc/thopus-ui 8380 8080 /healthz || die "the UI does not answer"
  # answer VERB FIELD NUMBER: a person's click on the request's button, in a
  # browser, and what the page then wrote into the Problem.
  answer() {
    node "$ROOT/ui/scripts/screenshot.mjs" "http://localhost:8380/?ns=$PROJECT&kind=Problem&name=stand-in-demo" \
      "${EVIDENCE:-$WORK}/request-$3.png" --click "button[aria-label=\"$1 product:ENG-$3\"]" --delay 3000 ||
      die "the page has no button $1 for ENG-$3"
    # shellcheck disable=SC2317,SC2329
    saved() { is "problem.$G/stand-in-demo" ".spec.requestSources[0] | .linear.label == \"R&D\" and any(.$2[]?; . == $3)" true; }
    within 2 "$1 is saved, with the label as it was" saved "$@"
  }
  answer Accept accepted 412
  answer Decline declined 413
  # shellcheck disable=SC2317,SC2329
  planned() { stage 412 Planned || stage 412 Released; }
  within 20 "the accepted request is planned" planned
  # shellcheck disable=SC2317,SC2329
  closed() { fake items | jq -e '.[] | select(.Number == 413) | .StateType == "canceled" and (.Comments | length) > 0' >/dev/null; }
  within 15 "the declined item is closed in the tracker, with a comment" closed
  items=$(fake items)
  jq -r '.[] | "\(.Identifier) \(.State): \([.Comments[].Body] | join(" / "))"' <<<"$items"
}

outside() { outside_by outside-check client_works OUTSIDE.md; }
outside_claude() { outside_by claude-check claude_works HELLO.md; }

# outside_by ACCOUNT HOW FILE: an issue goes to Agent ACCOUNT outside the
# cluster, HOW does its work, a new FILE, and a Crew merges it. HOW finds
# $account, $token, $task, $n, $dir and client.
outside_by() {
  local account=$1 how=$2 file=$3 password token n task dir repo folder
  [ -x "${THOPUS:-}" ] || die "THOPUS names no thopus client"
  git_forward || die "Gitea does not answer"
  password=$(random)
  account "$account" "$password"
  token=$(access_token "$account" "$password" check)
  [ -n "$token" ] && [ "$token" != null ] || die "Gitea gave $account no token"
  external_agent "$account" "$account" stand-in-demo "$account"
  # shellcheck disable=SC2317,SC2329
  admitted() { case $(value "unit.$G/stand-in-demo" '.status.outsideAccounts') in *"$account"*) return 0 ;; *) return 1 ;; esac; }
  within 5 "the Unit names the account" admitted
  value "unit.$G/stand-in-demo" '.status.outsideAccounts'
  n=$(issue stand-in-demo "Add the file $file" "$account")
  dir=$WORK/$account
  rm -rf "$dir"
  external_folder "$dir"
  client() { as_outside "$account" "$token" "$THOPUS" "$@"; }
  # shellcheck disable=SC2317,SC2329
  offered() {
    task=$(task_of stand-in-demo "$n")
    [ -n "$task" ] && client next -C "$dir" 2>/dev/null | jq -e --arg t "$task" 'any(.offers[]?; .task == $t)' >/dev/null
  }
  within 10 "the operator offers issue $n to the account" offered
  folder=$(value "unit.$G/stand-in-demo" .spec.place.path)
  "$how"
  within 30 "Task $task, done outside, is merged" issue_is stand-in-demo "$n" Merged
  repo=$(repository stand-in-demo)
  if gitea GET "/repos/$repo/contents/${folder:+$folder/}$file?ref=main" >/dev/null; then
    ok "main has the outside change"
  else
    bad "main lacks $file"
  fi
}
# shellcheck disable=SC2317,SC2329
client_works() {
  local repo=$dir/work/$task commit
  client claim -C "$dir" -task "$task" -session check-1
  [ -d "$repo/.git" ] || die "the claim cloned nothing into work/$task"
  mkdir -p "$repo/${folder:-.}"
  echo "Written outside the cluster, for issue $n." >"$repo/${folder:-.}/$file"
  git -C "$repo" add -A
  git -C "$repo" -c user.name="$account" -c user.email="$account@example.invalid" commit -qm "Add $file"
  as_outside "$account" "$token" git -C "$repo" push -q origin HEAD
  commit=$(git -C "$repo" rev-parse HEAD)
  client "done" -C "$dir" -task "$task" -session check-1 -commit "$commit" -summary "Added $file."
}
# claude_works: docs/guides/external-agents.md's MCP server, given to Claude Code for
# this one run. The script decides which tools are called; that Claude Code
# finds the server, calls its tools and gets their answers is real.
# shellcheck disable=SC2317,SC2329
claude_works() {
  local port=4020 out=$WORK/claude.jsonl tool
  (cd "$ROOT" && go build -o "$WORK/fake-model" ./hack/fake-model)
  "$WORK/fake-model" -listen "127.0.0.1:$port" &
  FORWARDS="$FORWARDS $!"
  wait_for 60 curl -fsS --noproxy '*' -m 5 -o /dev/null "http://127.0.0.1:$port/healthz" || die "the scripted model does not answer"
  jq -n --arg c "$THOPUS" --arg d "$dir" '{mcpServers: {thopus: {command: $c, args: ["mcp", "-C", $d]}}}' >"$dir/mcp.json"
  # The token is for a server that asks none; Claude Code wants one.
  (cd "$dir" && CLAUDE_CONFIG_DIR=$WORK/claude ANTHROPIC_BASE_URL=http://127.0.0.1:$port ANTHROPIC_AUTH_TOKEN=$(random) \
    as_outside "$account" "$token" "${CLAUDE:-claude}" -p "Use the thopus tools. List the open offers, claim Task $task as session \
check-1, do its work order in the clone the claim names, in folder ${folder:-.}, commit there, push the branch the claim names to \
origin, then report it done with a one-line summary." --mcp-config "$dir/mcp.json" --strict-mcp-config \
    --allowedTools 'mcp__thopus,Bash' --output-format stream-json --verbose </dev/null) >"$out" ||
    { tail -5 "$out"; die "Claude Code failed"; }
  jq -r 'select(.type == "system" and .subtype == "init") | "Claude Code \(.claude_code_version)"' "$out"
  for tool in next claim "done"; do
    if jq -se --arg t "mcp__thopus__thopus_$tool" '
      [.[].message.content[]? | objects] as $c | [$c[] | select(.type == "tool_use" and .name == $t) | .id] as $ids
      | any($c[]; .type == "tool_result" and (.is_error | not) and (.tool_use_id as $i | any($ids[]; . == $i)))' "$out" >/dev/null; then
      ok "Claude Code called thopus_$tool"
    else
      bad "thopus_$tool gave Claude Code: $(jq -c 'select(.type == "user") | .message.content' "$out" | cut -c1-600)"
    fi
  done
  [ "$failed" = 0 ] || exit 1
}

approval() {
  has_spec problems crewDefaults || skip "this release has no crewDefaults"
  local name=approval-check password n pr repo
  git_forward || die "Gitea does not answer"
  problem "$name" '{"crewDefaults":{"approval":[{"require":"Person"}]}}'
  within 20 "the app is planned" is "problem.$G/$name" .status.phase Planned
  if is "crew.$G/$name" '.spec.approval[0].require' Person; then
    ok "the new part's Crew has the app's rule"
  else
    bad "the new part's Crew has $(value "crew.$G/$name" .spec.approval)"
  fi
  n=$(value "problem.$G/$name" '.status.issues[0].number')
  within 30 "the change waits for a person" issue_is "$name" "$n" AwaitingApproval
  pr=$(value "task.$G/$(task_of "$name" "$n")" .status.pullRequest)
  repo=$(repository "$name")
  sleep "${HOLD:-60}"
  if [ "$(gitea GET "/repos/$repo/pulls/$pr" | jq -r .merged)" = false ]; then ok "it is still open"; else bad "it merged with no person"; fi
  password=$(random)
  account person-check "$password"
  builder person-check
  as person-check "$password" POST "/repos/$repo/pulls/$pr/reviews" '{"event":"APPROVED","body":"Approved by a person."}' >/dev/null
  within 15 "the person's approval merges it" issue_is "$name" "$n" Merged
}

image_runner() {
  local guide=$TREE/docs/operate/gitea.md manifest=$WORK/image-runner.yaml repo job tag=orders-api/v0.0.1
  [ -f "$TREE/internal/controller/unit_image_runner.go" ] || skip "this release has no ImageRunner condition"
  # The guide's own Deployment, with the requests of a small runner.
  awk '/^```yaml \{filename="image-runner.yaml"\}$/ { on = 1; next } /^```$/ { on = 0 } on' "$guide" |
    sed -e "s/:VERSION$/:$VERSION/" -e 's/requests: {cpu: "1", memory: 2Gi}/requests: {cpu: 100m, memory: 128Mi}/' >"$manifest"
  [ -s "$manifest" ] || die "$guide has no image-runner.yaml"
  k kustomize "$TREE/config/samples" | "$ROOT/hack/drop-kind.sh" GitProvider gitea | k apply -f -
  within 10 "Unit orders-api is Ready" is "unit.$G/orders-api" .status.phase Ready
  # shellcheck disable=SC2317,SC2329
  runner_is() { is "unit.$G/orders-api" '.status.conditions[]? | select(.type == "ImageRunner") | .reason' "$1"; }
  within 3 "without a runner the Unit says NoImageRunner" runner_is NoImageRunner
  kp get secret c4-ci-runner-gitea -o json | jq '{apiVersion: "v1", kind: "Secret",
    metadata: {name: "webshop-image-runner"}, data: {token: .data.token}}' | k -n gitea apply -f -
  k apply -f "$manifest"
  within 10 "with the guide's runner it says RunnerRegistered" runner_is RunnerRegistered
  git_forward || die "Gitea does not answer"
  repo=$(repository orders-api)
  gitea POST "/repos/$repo/tags" "{\"tag_name\":\"$tag\",\"target\":\"main\"}" >/dev/null
  # shellcheck disable=SC2317,SC2329
  built() { gitea GET "/repos/$repo/releases/tags/$(jq -rn --arg t "$tag" '$t | @uri')" 2>/dev/null | jq -e '[.assets[]?.name | select(endswith(".oci.tar"))] | length > 0' >/dev/null; }
  # The tag's job on the image runner. The release workflow has one too, which
  # Gitea skips for an app that is no operator.
  # shellcheck disable=SC2317,SC2329
  image_job() { gitea GET "/repos/$repo/actions/jobs?limit=50" | jq -c '[.jobs[]? | select(((.labels // []) | index("image")) and .conclusion != "skipped")] | max_by(.id) // empty'; }
  # shellcheck disable=SC2317,SC2329
  settled() { built || image_job 2>/dev/null | jq -e '.conclusion // "" | IN("failure", "cancelled")' >/dev/null; }
  wait_for $((30 * MINUTE)) settled || true
  if ! built; then
    job=$(image_job) || job=
    echo "the image job: $(jq -r '"\(.name) \(.status) \(.conclusion // "")"' <<<"${job:-{\}}" 2>/dev/null || echo none)"
    [ -z "$job" ] || gitea GET "/repos/$repo/actions/jobs/$(jq -r .id <<<"$job")/logs" | tail -80 || true
    die "the tag's image is built and on the release"
  fi
  ok "the tag's image is built and on the release"
}

backup() {
  local said chat=
  rm -rf "${WORK:?}/backup" "${WORK:?}/you"
  # A release whose backup takes the chart's homeserver gets one to take (#754).
  if grep 'matrix-data.tar.gz' "$TREE/deploy/dedicated/backup.sh" >/dev/null; then
    chat=1
    matrix
    # What a person would remember: your password, for the new cluster. The folder is this run's alone.
    (umask 077 && k -n thopus-system get secret thopus-matrix-account-you -o jsonpath='{.data.password}' | base64 -d >"$WORK/you")
  fi
  git_forward || die "Gitea does not answer"
  repositories >"$WORK/repositories"
  remembered >"$WORK/remembered"
  said=$("$TREE/deploy/dedicated/backup.sh" --to "$WORK/backup" 2>&1) || die "backup.sh failed: $said"
  echo "$said"
  case $said in
    *"Gitea: gitea-dump.tar.gz"*) ok "it holds the objects and Gitea" ;;
    *) bad "it does not say that it backed up Gitea" ;;
  esac
  [ -n "$chat" ] || return 0
  case $said in
    *"chat homeserver: matrix-data.tar.gz"*) ok "and the chat homeserver" ;;
    *) bad "it does not say that it backed up the chat homeserver" ;;
  esac
  k -n thopus-system rollout status statefulset/thopus-matrix --timeout=5m
  ok "which runs again"
}

matrix() {
  local password
  [ -f "$TREE/dist/chart/templates/chat/homeserver.yaml" ] || skip "this release's chart has no homeserver"
  matrix_on
  password=$(k -n thopus-system get secret thopus-matrix-account-you -o jsonpath='{.data.password}' | base64 -d)
  [ -n "$password" ] || die "Secret thopus-matrix-account-you holds no password"
  chat_for_you
  matrix_talk "$password"
}
# matrix_talk PASSWORD: you sign in with it, and the room general answers.
matrix_talk() {
  local token='' room asked=0
  within 10 "the Chat is Ready" is "chat.$G/$PROJECT" '.status.conditions[]? | select(.type == "Ready") | .status' True
  forward thopus-system svc/thopus-matrix 8408 8008 /_matrix/client/versions || die "the homeserver does not answer"
  # hs METHOD PATH [BODY]: a call of the homeserver as you, once signed in.
  hs() {
    { [ -z "$token" ] || echo "header = $(config_quote "Authorization: Bearer $token")"
      [ -z "${3:-}" ] || printf 'header = "Content-Type: application/json"\ndata-binary = %s\n' "$(config_quote "$3")"
    } | curl -sS --noproxy '*' -K - --fail-with-body -m 30 -X "$1" "http://localhost:8408/_matrix/client/v3$2"
  }
  token=$(hs POST /login "$(PASS=$1 jq -cn '{type: "m.login.password", identifier: {type: "m.id.user", user: "you"}, password: env.PASS}')" | jq -r .access_token)
  [ -n "$token" ] && [ "$token" != null ] || die "you can't sign in"
  ok "you sign in with your password"
  room=$(value "chat.$G/$PROJECT" '.status.rooms[] | select(.purpose == "general") | .id' | jq -Rr @uri)
  hs POST "/join/$room" '{}' >/dev/null
  ok "you are in the room general"
  # Only an answer to what is asked now counts: a restored room has older ones.
  # shellcheck disable=SC2317,SC2329
  answered() {
    local since
    since=$(hs GET "/rooms/$room/messages?dir=b&limit=1" | jq -r '.chunk[0].origin_server_ts // 0')
    asked=$((asked + 1))
    hs PUT "/rooms/$room/send/m.room.message/check-$$-$asked" '{"msgtype":"m.text","body":"status"}' >/dev/null || return 1
    sleep "${CHAT_WAIT:-15}"
    hs GET "/rooms/$room/messages?dir=b&limit=20" | jq -e --argjson since "$since" '[.chunk[]
      | select(.sender != "@you:thopus.internal" and .origin_server_ts > $since)
      | .content.body? // "" | select(contains("at work"))] | length > 0' >/dev/null
  }
  within 5 "the room answers status" answered
}

uninstall() {
  local left
  # docs/install/uninstall.md, "Remove everything", steps 2 to 4.
  kp delete --all "problems.$G,units.$G,testenvironments.$G" --timeout=20m
  k delete namespace "$PROJECT" --timeout=20m
  left=$(k get "projects.$G" -A -o name)
  if [ -z "$left" ]; then ok "the project is gone"; else bad "left: $left"; fi
  helm_ -n thopus-system uninstall thopus --wait --timeout 10m
  k delete namespace gitea --timeout=10m
  k delete namespace thopus-system --timeout=10m
  k get crd -o name | grep '\.factory\.thopus\.io$' >"$WORK/crds" || true
  while read -r left; do k delete "$left" --timeout=10m </dev/null; done <"$WORK/crds"
  left=$(k get sandboxes.agents.x-k8s.io -A -o name)
  if [ -z "$left" ]; then ok "no Sandbox is left"; else bad "left: $left"; fi
  k delete -f "$AGENT_SANDBOX" --timeout=10m
  # "See that it worked", and #361's: no namespace stays in Terminating.
  left=$(k get crd -o name | grep "$G" || true)
  if [ -z "$left" ]; then ok "no CRD is left"; else bad "left: $left"; fi
  left=$(k get namespaces -o json | jq -r --arg p "$PROJECT" '.items[] | select(.status.phase == "Terminating"
    or ([.metadata.name] | inside(["thopus-system", "gitea", $p]))) | "\(.metadata.name) \(.status.phase)"')
  if [ -z "$left" ]; then ok "no namespace is left, or Terminating"; else bad "left: $left"; fi
  left=$(k get clusterroles,clusterrolebindings,validatingadmissionpolicies -o name | grep thopus || true)
  if [ -z "$left" ]; then ok "no cluster role or policy is left"; else bad "left: $left"; fi
}

# --- a new cluster ---------------------------------------------------------------

# prepare: what the chart needs before it (docs/getting-started.md, step 1).
prepare() {
  local ns
  k apply --server-side -f "$AGENT_SANDBOX"
  k -n agent-sandbox-system rollout status deployment --timeout=5m
  for ns in thopus-system gitea; do k create namespace "$ns"; done
}
# chart COMMAND VERSION [ARG...]: installs or upgrades to it, with hack/quickstart.sh's settings for one machine.
chart() {
  local do=$1 version=$2 runner sets
  shift 2
  sets="gitea.createNamespace=false,gitea.projects={$PROJECT},agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi"
  for runner in go go-release image; do
    sets="$sets,runners.$runner.resources.requests.cpu=100m,runners.$runner.resources.requests.memory=128Mi"
  done
  helm_ "$do" thopus "$(chart_of "$version")" --version "$version" -n thopus-system --wait --timeout 15m --set "$sets" "$@"
}
install() {
  prepare
  # The backup of a chat homeserver wants one of the same name to load it into.
  [ ! -f "$WORK/backup/matrix-data.tar.gz" ] || set -- "${MATRIX_SETS[@]}" "$@"
  chart install "$VERSION" "$@"
  ok "thopus $VERSION is installed"
}

restore() {
  local said n kinds kind repo what lost=
  [ -f "$WORK/backup/objects.json" ] || die "there is no backup in $WORK/backup"
  said=$("$TREE/deploy/dedicated/restore.sh" --from "$WORK/backup" 2>&1) || die "restore.sh failed: $said"
  echo "$said"
  case $said in *"Restored. Check"*) ok "it says Restored" ;; *) bad "it does not say Restored" ;; esac
  git_forward || die "Gitea does not answer"
  repositories >"$WORK/repositories.after"
  if diff "$WORK/repositories" "$WORK/repositories.after"; then ok "every repository is back"; else bad "the repositories differ, above"; fi
  # By content. The operator is back too, so there may be more than before.
  remembered >"$WORK/remembered.after"
  kinds=$(cut -d' ' -f1 "$WORK/remembered" | sort -u | tr '\n' ' ')
  while read -r kind repo what; do
    case $kind in
      commit) gitea GET "/repos/$PROJECT/$repo/git/commits/$what" 2>/dev/null | jq -e --arg c "$what" '.sha == $c' >/dev/null ;;
      *) grep -qxF "$kind $repo $what" "$WORK/remembered.after" ;;
    esac || { lost=1; echo "lost: $kind $repo $what"; }
  done <"$WORK/remembered"
  if [ "$kinds" = "commit issue " ] && [ -z "$lost" ]; then
    ok "with main's commit and every issue from before the backup ($(wc -l <"$WORK/remembered" | tr -d ' ') looked up)"
  else
    bad "commits or issues from before the backup are missing (there were: ${kinds:-none})"
  fi
  within 10 "Unit stand-in-demo is Ready" is "unit.$G/stand-in-demo" .status.phase Ready
  k -n gitea rollout status deployment --timeout=10m
  n=$(issue stand-in-demo "A change after the restore")
  within 30 "a Crew merges a change on the new cluster" issue_is stand-in-demo "$n" Merged
  [ -f "$WORK/you" ] || return 0
  # The person's old password, in the old room, and the bot with its new tokens.
  said=$(cat "$WORK/you")
  rm -f "${WORK:?}/you"
  matrix_talk "$said"
}

# --- three nodes ---------------------------------------------------------------

kind_config() {
  awk -v dir="${SHARED:?the folder the nodes share}" '{ print }
    /^  - role:/ { print "    extraMounts:"; print "      - hostPath: " dir; print "        containerPath: /shared" }' "$ROOT/hack/kind-multinode.yaml"
}

# A folder of the machine mounted into every node, and volumes with no node of
# their own on it: to the pods, what a network StorageClass gives.
shared_class() {
  local claim ns name
  k apply -f - <<YAML
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata: {name: shared}
provisioner: kubernetes.io/no-provisioner
volumeBindingMode: Immediate
YAML
  for claim in gitea/gitea-data gitea/gitea-runner-go-go-cache "$PROJECT/c4-go-cache-sandbox" "$PROJECT/c4-go-cache-ci"; do
    ns=${claim%/*} name=${claim#*/}
    mkdir -p "$SHARED/$name"
    chmod 0777 "$SHARED/$name"
    k apply -f - <<YAML
apiVersion: v1
kind: PersistentVolume
metadata: {name: shared-$name}
spec:
  capacity: {storage: 500Gi}
  accessModes: [ReadWriteOnce, ReadWriteMany]
  persistentVolumeReclaimPolicy: Retain
  storageClassName: shared
  claimRef: {namespace: $ns, name: $name}
  hostPath: {path: /shared/$name, type: Directory}
YAML
  done
}

gitea_pod() {
  k -n gitea get pods -l app.kubernetes.io/name=gitea -o json | jq -r '[.items[] | select(.metadata.deletionTimestamp == null)
    | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .spec.nodeName][0] // empty'
}
gitea_moves() {
  local before after
  before=$(gitea_pod)
  [ -n "$before" ] || die "no Gitea pod is Ready"
  git_forward || die "Gitea does not answer"
  repositories >"$WORK/repositories"
  unforward
  k drain "$before" --ignore-daemonsets --delete-emptydir-data --force --timeout=5m || true
  # shellcheck disable=SC2317,SC2329
  moved() { after=$(gitea_pod); [ -n "$after" ] && [ "$after" != "$before" ]; }
  if wait_for $((10 * MINUTE)) moved; then ok "Gitea went from $before to $after"; else bad "Gitea did not come back on another node"; fi
  k get nodes -o wide
  k -n gitea get pods -o wide
  k uncordon "$before"
  [ "$failed" = 0 ] || return 0
  git_forward || die "Gitea does not answer from $after"
  repositories >"$WORK/repositories.after"
  if diff "$WORK/repositories" "$WORK/repositories.after"; then ok "with every repository"; else bad "the repositories differ, above"; fi
}

# note_nodes: notes the node of each of the Unit's sandboxes while they run.
note_nodes() {
  while :; do
    kp get pods -l factory.thopus.io/agent-sandbox=true,factory.thopus.io/unit -o json 2>/dev/null |
      jq -r '.items[] | select(.spec.nodeName != null) | "\(.metadata.labels["factory.thopus.io/task"]) \(.spec.nodeName)"' >>"$WORK/nodes" || true
    sleep "${CLUSTER_POLL:-5}"
  done
}
go_cache() {
  local n first second task refused claim
  # The level docs/design.md says every pod the operator makes passes.
  k label namespace "$PROJECT" --overwrite pod-security.kubernetes.io/enforce=baseline
  for claim in c4-go-cache-sandbox c4-go-cache-ci; do
    within 5 "claim $claim is Bound" is "pvc/$claim" .status.phase Bound
  done
  git_forward || die "Gitea does not answer"
  : >"$WORK/nodes"
  note_nodes &
  FORWARDS="$FORWARDS $!"
  problem stand-in-demo
  within 20 "the app is planned" is "problem.$G/stand-in-demo" .status.phase Planned
  n=$(value "problem.$G/stand-in-demo" '.status.issues[0].number')
  within 30 "its first change merges" issue_is stand-in-demo "$n" Merged
  task=$(task_of stand-in-demo "$n")
  first=$(awk -v t="$task" '$1 == t { print $2; exit }' "$WORK/nodes")
  [ -n "$first" ] || die "no sandbox of $task was seen on a node"
  k cordon "$first"
  n=$(issue stand-in-demo "A change on another node")
  # Uncordoned whatever comes of it.
  if wait_for $((30 * MINUTE)) issue_is stand-in-demo "$n" Merged; then ok "a second change merges"; else tasks_said; bad "the second change did not merge within 30 minutes"; fi
  k uncordon "$first"
  task=$(task_of stand-in-demo "$n")
  second=$(awk -v t="$task" '$1 == t { print $2; exit }' "$WORK/nodes")
  if [ -n "$second" ] && [ "$second" != "$first" ]; then ok "on $second, not $first"; else bad "it ran on [${second:-no node seen}], the first on $first"; fi
  refused=$(kp get events -o json | jq -r '.items[] | select(.message // "" | contains("violates PodSecurity")) | .message' | sort -u)
  if [ -z "$refused" ]; then ok "Pod Security refused no pod"; else bad "Pod Security refused: $refused"; fi
}

project_gone() {
  local left
  kp delete --all "problems.$G,units.$G,testenvironments.$G" --timeout=20m
  k delete namespace "$PROJECT" --timeout=20m
  left=$(k get pvc -A -o json | jq -r --arg p "$PROJECT" '.items[] | select(.metadata.namespace == $p) | .metadata.name')
  if [ -z "$left" ]; then ok "no cache claim is left"; else bad "left: $left"; fi
  # Retain keeps these volumes, Released; a class that deletes drops them.
  left=$(k get pv -o json | jq -r --arg p "$PROJECT" '.items[] | select(.spec.claimRef.namespace == $p and .status.phase == "Bound") | .metadata.name')
  if [ -z "$left" ]; then ok "no volume is bound to the project"; else bad "bound: $left"; fi
}

# --- two releases ----------------------------------------------------------------

upgrade() {
  prepare
  chart install "${FROM:?the release before}"
  local had='' said
  ! kp get "agent.$G/designer" >/dev/null 2>&1 || had=1
  chart upgrade "$VERSION"
  k -n thopus-system rollout status deployment --timeout=5m
  k -n gitea rollout status deployment --timeout=10m
  ok "$FROM is upgraded to $VERSION"
  [ -n "$had" ] || skip "$FROM's chart made no Agent designer"
  if [ -f "$TREE/dist/chart/values.yaml" ] && grep -q '^  designer:' "$TREE/dist/chart/values.yaml"; then
    skip "$VERSION's chart still makes the Agent designer"
  fi
  if kp get "agent.$G/designer" >/dev/null; then ok "the Agent designer stays"; else bad "the Agent designer went"; fi
  if said=$(kp delete agent designer --timeout=2m 2>&1); then ok "the guide's command deletes it"; else bad "it can't be deleted: $said"; fi
}

# across_break: the release under the newest break is installed; no waiting for
# its pods, as the guard reads the installed Deployment alone.
across_break() {
  local breaks=$TREE/dist/chart/files/breaks.txt break said sets="gitea.createNamespace=false,gitea.projects={$PROJECT}"
  [ -f "$breaks" ] || skip "$VERSION's chart guards no API break"
  break=$(grep -oE '^v[0-9.]+' "$breaks" | sort -V | tail -1)
  prepare
  helm_ install thopus "$(chart_of "${FROM:?the release under the break}")" --version "$FROM" -n thopus-system --timeout 15m --set "$sets"
  if said=$(helm_ upgrade thopus "$(chart_of "$VERSION")" --version "$VERSION" -n thopus-system --reset-values --timeout 15m \
    --set "$sets" 2>&1); then
    bad "helm upgraded $FROM to $VERSION, across $break"
    return 0
  fi
  case $said in
    *"$FROM is installed, and $VERSION is across an API break"*) ok "helm refuses $FROM to $VERSION, across $break" ;;
    *) bad "helm failed with: $said" ;;
  esac
  chart_version
  if [ "$CHART_VERSION" = "$FROM" ]; then ok "and $FROM is still installed"; else bad "the release is $CHART_VERSION now"; fi
  # Named by a person, the guard lets it through; rendered, not applied. What
  # helm then says of kinds this cluster lacks is no matter of the guard's.
  said=$(helm_ upgrade thopus "$(chart_of "$VERSION")" --version "$VERSION" -n thopus-system --reset-values --dry-run=server \
    --set "$sets,upgrade.crossedBreak=$break" 2>&1) || true
  case $said in *"across an API break"*) bad "upgrade.crossedBreak=$break is refused too" ;; *) ok "upgrade.crossedBreak=$break: the guard no longer refuses; helm ends with: $(tail -1 <<<"$said" | cut -c1-200)" ;; esac
}

rollback() {
  local revision image
  [ "${VERSION%.*}" = "${FROM%.*}" ] || skip "$FROM to $VERSION crosses a minor release, which is never rolled back (docs/install/upgrade.md)"
  revision=$(helm_ -n thopus-system history thopus -o json | jq -r --arg c "thopus-$FROM" '[.[] | select(.chart == $c and .status != "failed") | .revision] | last // empty')
  [ -n "$revision" ] || die "helm's history has no revision of $FROM"
  helm_ -n thopus-system rollback thopus "$revision" --wait --timeout 10m
  image=$(k -n thopus-system get deployment thopus-controller-manager -o json | jq -r '[.spec.template.spec.containers[].image] | join(" ")')
  case $image in *":$FROM"*) ok "the operator is $FROM's again" ;; *) bad "the operator runs $image" ;; esac
  k -n gitea rollout status deployment --timeout=10m
  problem stand-in-demo
  within 20 "an app is planned after it" is "problem.$G/stand-in-demo" .status.phase Planned
  within 30 "and its change merges" issue_is stand-in-demo "$(value "problem.$G/stand-in-demo" '.status.issues[0].number')" Merged
}

check=${1:-}
[ $# -eq 0 ] || shift
case $check in
  requests | outside | outside-claude | approval | image-runner | backup | matrix | uninstall | install | restore | kind-config | \
    shared-class | gitea-moves | go-cache | project-gone | upgrade | rollback | across-break) ;;
  *) sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0" >&2; exit 2 ;;
esac
if [ "$check" = kind-config ]; then kind_config; exit 0; fi
[ -n "$WORK" ] || { echo "WORK names no folder" >&2; exit 2; }
[ -n "${VERSION:-}" ] || { echo "VERSION names no release" >&2; exit 2; }
mkdir -p "$WORK"
trap finish EXIT
"${check//-/_}" "$@"
[ "$failed" = 0 ]
