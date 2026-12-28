#!/usr/bin/env bash
# title: A throwaway cluster and a real model
# minutes: 90
# needs: Docker with 4 CPUs, 8 GiB and 15 GB free, on Linux or macOS
# needs: a model key: a Claude token from claude setup-token, or an Anthropic API key. It spends from that account
# check: lean | #601 | The lean approach on a real model: what Claude Code loads, a session that resumes, and the cost | the flags of lean, or the runner's resume, are wrong on the pinned Claude Code
# check: later-part | #361 #747 | A part a real planner adds later gets its app's approval rule | crewDefaults don't reach a later part's Crew
#
# It makes a Kind cluster of its own and touches no other. The key goes on
# stdin into the one Secret of that cluster the model proxy reads, and goes
# with the cluster. The stand-in does all that needs no model.
# shellcheck disable=SC2034 # hack/lib/throwaway.sh reads them
SITE_PORT=8580 SITE_GIT_PORT=3580
# hack/manual.sh gives ROOT; hack/manual_test.sh reads the file by itself.
ROOT=${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}
# shellcheck source=hack/lib/cluster.sh
. "$ROOT/hack/lib/cluster.sh"
# shellcheck source=hack/lib/throwaway.sh
. "$ROOT/hack/lib/throwaway.sh"

preflight() {
  site_preflight
  cleaning || secret MODEL_KEY "A model key; the checks spend from its account"
}
versions() { site_versions; }

# store_key: as hack/quickstart.sh --key stores it.
store_key() {
  local name=ANTHROPIC_API_KEY
  case $MODEL_KEY in sk-ant-oat*) name=CLAUDE_CODE_OAUTH_TOKEN ;; esac
  printf '%s' "$MODEL_KEY" | k -n thopus-system create secret generic claude-credentials --from-file="$name=/dev/stdin" \
    --dry-run=client -o yaml | k apply -f - >/dev/null
  # At once, not when the kubelet next refreshes the volume.
  k -n thopus-system rollout restart deployment/thopus-model-proxy >/dev/null
  k -n thopus-system rollout status deployment/thopus-model-proxy --timeout=5m >/dev/null
  pass "the key is in Secret claude-credentials, which the model proxy reads"
}

# In the sandbox, beside the agent at work: the flags Claude Code runs with,
# and what a session with the same flags says it loaded, in its first line. The
# session has a user command, a user setting and a repository's MCP server put
# before it, none of which lean may load. Its answer is one word.
# shellcheck disable=SC2016 # the sandbox's shell expands it
PROBE='set -e
tools=
for p in /proc/[0-9]*/cmdline; do
  tools=$(tr "\0" "\n" <"$p" 2>/dev/null | awk "f { print; exit } \$0 == \"--tools\" { f = 1 }") || true
  [ -z "$tools" ] || break
done
[ -n "$tools" ] || exit 9
d=/tmp/thopus-manual
mkdir -p $d/config/commands $d/repo
echo "Say hello" >$d/config/commands/thopus-manual.md
echo "{\"outputStyle\": \"thopus-manual\"}" >$d/config/settings.json
echo "{\"mcpServers\": {\"thopus-manual\": {\"command\": \"true\"}}}" >$d/repo/.mcp.json
cd $d/repo
echo "FLAG $tools"
CLAUDE_CONFIG_DIR=$d/config timeout 180 claude -p "Answer with the word ok." --output-format stream-json --verbose \
  --dangerously-skip-permissions --tools "$tools" --setting-sources project --strict-mcp-config </dev/null'

# watch_sandboxes TASK DIR: until the Task ends, keeps in DIR each sandbox
# pod's log and the codeword its session said, and probes each once.
watch_sandboxes() {
  local task=$1 dir=$2 pod phase='' end=$((SECONDS + 5400))
  while [ "$SECONDS" -lt "$end" ]; do
    for pod in $(kp get pods -l "factory.thopus.io/task=$task,factory.thopus.io/agent-sandbox=true" -o json |
      jq -r '.items[] | select(.status.phase == "Running") | .metadata.name'); do
      if kp logs "$pod" -c agent >"$dir/log.new" 2>/dev/null && [ -s "$dir/log.new" ]; then mv "$dir/log.new" "$dir/$pod.log"; fi
      # shellcheck disable=SC2016 # the sandbox's shell expands it
      kp exec "$pod" -c agent -- sh -c 'grep -rhoE "CODEWORD=[A-Z]{8}" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects"' </dev/null 2>/dev/null |
        sort -u >>"$dir/codewords" || true
      if [ ! -f "$dir/$pod.init" ] &&
        printf '%s\n' "$PROBE" | kp exec -i "$pod" -c agent -- sh -s >"$dir/probe" 2>"$dir/probe.err"; then
        mv "$dir/probe" "$dir/$pod.init"
      fi
    done
    phase=$(value "task.$G/$task" .status.phase)
    if ended "$phase"; then break; fi
    sleep "${MANUAL_POLL:-10}"
  done
  note "the Task is ${phase:-without a phase}"
}
# ended PHASE: no sandbox of the Task will start any more without a person.
ended() { case $1 in Merged | Approved | AwaitingApproval | Blocked | Failed) return 0 ;; *) return 1 ;; esac; }

check_lean() {
  local role task dir f init flag said codeword pr repo folder run
  site_up
  has_spec agents approach || skip "release $THOPUS_VERSION has no approach"
  store_key
  # A Task and a folder of this run's own, so nothing of an earlier one counts.
  run=$(date +%H%M%S)-$$ task=$MANUAL_NAME-lean-$run dir=$WORK/lean-$run
  mkdir -p "$dir"
  for role in implementer reviewer; do
    kp get "agent.$G/$role" -o json | jq --arg n "$MANUAL_NAME-$role" \
      '{apiVersion, kind, metadata: {name: $n}, spec: (.spec + {approach: "lean"})}' | kp apply -f - >/dev/null
  done
  note "one small Task on $(value "agent.$G/implementer" .spec.model), reviewed by $(value "agent.$G/reviewer" .spec.model)"
  jq -n --arg g "$G/v1beta1" --arg n "$task" --arg m "$MANUAL_NAME" '{apiVersion: $g, kind: "Task", metadata: {name: $n}, spec: {
    kind: "Implement", unitRef: {name: "stand-in-demo"}, agentRef: {name: ($m + "-implementer")}, reviewerRef: {name: ($m + "-reviewer")},
    goal: ("This is a check of the factory itself, in two turns. Follow it to the letter.\n\n"
      + "First turn: make up a codeword of 8 random capital letters. Run the shell command echo CODEWORD=<the codeword>, "
      + "and write the codeword to no file. Add one Go test in this Unit, TestTwoTurns, that fails with the message \"second turn\". "
      + "Do not make it pass, and end your turn: the check is meant to fail once.\n\n"
      + "Second turn, once you are told that the check fails: delete that test and write the file FIXED.md in this Unit with the "
      + "codeword as its only line. If you do not know the codeword, write UNKNOWN. Do not look for it anywhere.\n\n"
      + "Done when the check passes, TestTwoTurns is gone and FIXED.md has one line.")}}' | kp apply -f -
  note "It can take an hour."
  watch_sandboxes "$task" "$dir"

  # 1. What Claude Code loaded, per sandbox: the implementer's and the reviewer's.
  said=0
  for f in "$dir"/*.init; do
    [ -f "$f" ] || break
    said=$((said + 1))
    init=$(sed -n '/^{/p' "$f" | jq -c 'select(.type == "system" and .subtype == "init")
      | {claude_code_version, tools, mcp_servers, slash_commands, output_style}' | sed -n 1p)
    flag=$(sed -n 's/^FLAG //p' "$f")
    note "init: $init"
    # Claude Code reports Agent as Task (internal/agentrunner/claude.go).
    same "the tools of $(basename "$f" .init)" \
      "$(jq -r '.tools | map(if . == "Task" then "Agent" else . end) | sort | join(",")' <<<"$init")" \
      "$(jq -rn --arg f "$flag" '$f | split(",") | sort | join(",")')"
    same "MCP servers" "$(jq -c .mcp_servers <<<"$init")" "[]"
    same "the user's command or setting is loaded" "$(jq 'tostring | contains("thopus-manual")' <<<"$init")" false
    note "this look cost \$$(sed -n '/^{/p' "$f" | jq -r 'select(.type == "result") | .total_cost_usd')"
  done
  [ "$said" -ge 2 ] || fail "seen in $said sandboxes, not the implementer's and the reviewer's: $(cat "$dir/probe.err" 2>/dev/null)"

  # 2. The second turn resumed the first one's session, with its context.
  said=$(cat "$dir"/*.log 2>/dev/null || true)
  case $said in
    *"Starting a fresh session"*) fail "Claude Code could not resume the session: the runner says so, and began a fresh one" ;;
    *"Resuming the round's session"*) pass "the runner resumed the round's session" ;;
    *) fail "the runner's log has no second turn" ;;
  esac
  codeword=$(sed -n 's/^CODEWORD=//p' "$dir/codewords" 2>/dev/null | sort -u | sed -n 1p)
  pr=$(value "task.$G/$task" .status.pullRequest)
  if [ -z "$codeword" ]; then
    fail "the first turn said no codeword"
  elif [ -z "$pr" ]; then
    fail "the Task has no pull request"
  else
    git_forward || stop "Gitea does not answer"
    repo=$(repository stand-in-demo)
    folder=$(value "unit.$G/stand-in-demo" .spec.place.path)
    f=$(gitea GET "/repos/$repo/pulls/$pr" | jq -r .head.sha)
    f=$(gitea GET "/repos/$repo/contents/${folder:+$folder/}FIXED.md?ref=$f" | jq -r .content | base64 -d | tr -d '[:space:]') || f="no FIXED.md"
    same "the codeword only the first turn said" "$f" "$codeword"
    unforward
  fi

  kp get "task.$G/$task" -o json | jq -r '.status.runs[]? |
    "     round \(.round) \(.role) \(.approach // "-") \(.model // "-"): $\((.costMilliUSD // 0) / 1000), \(.context.firstTurnTokens // "?") tokens in the first turn"'
  note "the Task cost \$$(value "task.$G/$task" '[.status.runs[]?.costMilliUSD // 0] | add // 0 | . / 1000')"
}

check_later_part() {
  local name=$MANUAL_NAME-app first units part
  site_up
  has_spec problems crewDefaults || skip "release $THOPUS_VERSION has no crewDefaults"
  store_key
  # A real planner, and the stand-in for the work: only the plan costs.
  jq -n --arg g "$G/v1beta1" --arg n "$name" '{apiVersion: $g, kind: "Problem", metadata: {name: $n}, spec: {
    idea: "A command-line tool in Go that prints the time in a city. One part, one issue.",
    agents: {planner: {name: "planner"}, implementer: {name: "stand-in"}, reviewer: {name: "stand-in"}},
    crewDefaults: {approval: [{require: "Person"}]}}}' | kp apply -f -
  until_true 2700 "the app is planned" is "problem.$G/$name" .status.phase Planned || stop "no plan: $(value "problem.$G/$name" .status.conditions)"
  parts() { kp get "units.$G" -o json | jq -r --arg p "$name" '.items[] | select(.spec.problemRef.name == $p) | .metadata.name' | sort; }
  first=$(parts)
  note "its parts: $first"
  kp patch "problem.$G/$name" --type merge -p \
    '{"spec":{"prompts":["Add a second part of its own, a small HTTP service in Go that answers the time in a city as JSON."]}}'
  # shellcheck disable=SC2317,SC2329
  added() { units=$(comm -13 <(echo "$first") <(parts)); [ -n "$units" ]; }
  until_true 2700 "the planner adds a part" added || return 0
  for part in $units; do
    # shellcheck disable=SC2317,SC2329
    ruled() { is "crew.$G/$part" '.spec.approval[0].require' Person; }
    until_true 300 "the Crew of the later part $part asks for a person" ruled || true
  done
  note "the plans cost \$$(kp get "tasks.$G" -o json | jq --arg p "$name" '[.items[] | select(.spec.problemRef.name == $p) | .status.runs[]?.costMilliUSD // 0] | add // 0 | . / 1000')"
}
