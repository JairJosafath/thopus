#!/usr/bin/env bash
# title: A throwaway cluster, your own Claude Code and a Matrix client
# minutes: 60
# needs: Docker with 4 CPUs, 8 GiB and 15 GB free, on Linux or macOS; no model key in the cluster
# needs: Claude Code on this machine, signed in (outside): it does one small change on your account
# needs: a browser, and Element at https://app.element.io or installed (matrix)
# check: outside | #371 #361 | Your own Claude Code takes an issue over MCP, and the Crew merges it | the MCP server or docs/external-agents.md is wrong
# check: matrix | #361 | The chart's homeserver in a real Matrix client, by its guide | docs/guides/matrix.md or the chart's homeserver is wrong
#
# It makes a Kind cluster of its own and touches no other. What a script can
# see of both, Cluster Checks does on every minor release
# (hack/cluster-checks.sh outside, matrix): here are the real Claude Code and
# the real client.
# shellcheck disable=SC2034 # hack/lib/throwaway.sh reads them
SITE_PORT=8480 SITE_GIT_PORT=3480
# hack/manual.sh gives ROOT; hack/manual_test.sh reads the file by itself.
ROOT=${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}
# shellcheck source=hack/lib/cluster.sh
. "$ROOT/hack/lib/cluster.sh"
# shellcheck source=hack/lib/throwaway.sh
. "$ROOT/hack/lib/throwaway.sh"

preflight() {
  site_preflight
  cleaning || ! wanted outside || { tool claude "install Claude Code and sign in: claude"; tool git "install git"; }
}
versions() {
  site_versions
  ! command -v claude >/dev/null 2>&1 || echo "claude: $(claude --version)"
}

# client: the release's thopus for this machine, into $THOPUS.
client() {
  local os arch name url
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case $(uname -m) in x86_64 | amd64) arch=amd64 ;; *) arch=arm64 ;; esac
  name=thopus-$os-$arch url=https://github.com/JairJosafath/thopus/releases/download/v$THOPUS_VERSION
  THOPUS=$WORK/$name
  [ ! -x "$THOPUS" ] || return 0
  curl -fsSL --retry 3 -o "$THOPUS.part" "$url/$name" || stop "release $THOPUS_VERSION has no $name"
  curl -fsSL --retry 3 -o "$WORK/SHA256SUMS" "$url/SHA256SUMS" || stop "release $THOPUS_VERSION has no SHA256SUMS"
  same "the sha256 of $name" "$(sha256_of "$THOPUS.part")" "$(awk -v n="$name" '{ sub(/^\*/, "", $2) } $2 == n { print $1 }' "$WORK/SHA256SUMS")"
  [ "$FAILED" = 0 ] || stop "the download is not the release's"
  chmod +x "$THOPUS.part" && mv "$THOPUS.part" "$THOPUS"
}

check_outside() {
  local account=$MANUAL_NAME-agent password token n task dir
  site_up
  client
  git_forward || stop "Gitea does not answer on port $GIT_PORT"
  password=$(random)
  account "$account" "$password"
  token=$(access_token "$account" "$password" "$MANUAL_NAME")
  [ -n "$token" ] && [ "$token" != null ] || stop "Gitea gave $account no token"
  hide "$token" # for the redact below: the kit's own started before this check
  external_agent "$account" "$account" stand-in-demo "$MANUAL_NAME"
  # shellcheck disable=SC2317,SC2329
  admitted() { case $(value "unit.$G/stand-in-demo" .status.outsideAccounts) in *"$account"*) return 0 ;; *) return 1 ;; esac; }
  until_true 300 "the Unit names the account" admitted
  eyes "Open Crews, then stand-in-demo" "http://localhost:$SITE_PORT/" \
    "a spot filled outside the cluster: Agent $account, its account and what that account may do in the repository"
  n=$(issue stand-in-demo "Add the file HELLO.md with one line that greets the reader" "$MANUAL_NAME")
  dir=$WORK/outside-$n
  external_folder "$dir"
  # shellcheck disable=SC2317,SC2329
  offered() {
    task=$(task_of stand-in-demo "$n")
    [ -n "$task" ] && as_outside "$account" "$token" "$THOPUS" next -C "$dir" 2>/dev/null |
      jq -e --arg t "$task" 'any(.offers[]?; .task == $t)' >/dev/null
  }
  until_true 600 "the operator offers issue $n to the account" offered || stop "there is no offer to take"
  # The server the guide adds with claude mcp add, for this one run: nothing is
  # left in your Claude Code. It inherits the token; the file names none.
  jq -n --arg c "$THOPUS" --arg d "$dir" '{mcpServers: {thopus: {command: $c, args: ["mcp", "-C", $d]}}}' >"$dir/mcp.json"
  note "Your Claude Code works on it now, on your account. It takes some minutes."
  # shellcheck disable=SC2317,SC2329
  claude_works() {
    (cd "$dir" && as_outside "$account" "$token" claude -p "Use the thopus tools. List the open offers, claim Task $task as session \
$MANUAL_NAME-1, do its work order in the clone the claim names, commit there, push the branch the claim names to origin, \
then report it done with a one-line summary. Work nowhere else." \
      --mcp-config "$dir/mcp.json" --strict-mcp-config --permission-mode acceptEdits \
      --allowedTools 'mcp__thopus,Bash(git:*),Bash(make:*),Bash(go:*)' </dev/null) 2>&1 | redact
  }
  succeeds "Claude Code did the Task over MCP" claude_works
  until_true 1800 "Task $task is merged" issue_is stand-in-demo "$n" Merged || tasks_said
  eyes "Open Tasks, then $task" "http://localhost:$SITE_PORT/" "the work was done by $account outside the cluster, and it is Merged"
  unforward
}

check_matrix() {
  local password
  site_up
  matrix_on >/dev/null || stop "the chart did not take the guide's settings"
  chat_for_you
  until_true 600 "the Chat is Ready" is "chat.$G/$PROJECT" '.status.conditions[]? | select(.type == "Ready") | .status' True ||
    stop "the bot did not make its rooms"
  forward thopus-system svc/thopus-matrix 8008 8008 /_matrix/client/versions || stop "the homeserver does not answer on port 8008"
  password=$(k -n thopus-system get secret thopus-matrix-account-you -o jsonpath='{.data.password}' | base64 -d)
  # To the terminal alone: the evidence is public.
  printf '\n   Your first password on this homeserver: %s\n' "$password" >&4
  eyes "In Element choose Sign in, Edit the homeserver, http://localhost:8008, then user you and the password above" \
    "https://app.element.io" "you are signed in"
  eyes "Accept the invitation to the project's Space" "Element" \
    "the rooms general, triage, specs, reviews, updates and alerts"
  eyes "Send help in the room general" "Element" "within ten seconds, a reply that lists what you can type there"
  eyes "Send status in the room general" "Element" "a reply that counts the Tasks at work"
  unforward
}
