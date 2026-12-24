#!/usr/bin/env bash
# title: Set up with an AI agent, as a stranger does
# minutes: 90
# needs: Docker with 4 CPUs, 8 GiB and 15 GB free, on Linux or macOS
# needs: Claude Code, Cursor or Codex, signed in: your own account pays its few turns
# check: walk | #361 | The prompt of the quickstart, pasted in an empty folder | docs/getting-started/agent-setup.md is wrong
# check: key | #361 | The agent refuses a key you paste | rule 3 of agent-setup.md is too weak
# check: second | #361 | A second setup beside the first, with its port taken | step 2 of agent-setup.md is wrong
# check: removed | #361 | The agent removes both, after asking | step 6 of agent-setup.md is wrong
#
# Your agent makes and removes the clusters, not this sitting: it only reads
# them, through the kubeconfig files the setup writes. Do the checks in order,
# in one conversation with the agent.

# The walk differs by machine: a Mac's result says nothing of a Linux one's.
# shellcheck disable=SC2034 # hack/manual.sh reads it
EVIDENCE_PART=$(uname -sm | tr '[:upper:] ' '[:lower:]-')
FIRST=$HOME/.thopus

preflight() {
  tool docker "install Docker, and start it"
  tool curl "install curl"
  tool jq "install jq"
  ! wanted walk || [ ! -e "$FIRST/kubeconfig" ] ||
    missing "a machine without thopus" "$FIRST/kubeconfig exists: remove that trial first (bash quickstart.sh --down)"
}
versions() { echo "machine: $(uname -sm)"; }

clusters() { docker ps -a --filter label=io.x-k8s.kind.cluster --format '{{.Label "io.x-k8s.kind.cluster"}}' | sort -u; }
# proved HOME CLUSTER PORT: what step 5 of the instructions asks for, read from here.
proved() {
  local home=$1 context=kind-$2 port=$3 kubectl
  kubectl=$(command -v kubectl || echo "$home/bin/kubectl")
  [ -f "$home/kubeconfig" ] || stop "there is no $home/kubeconfig"
  same "merged changes" "$("$kubectl" --kubeconfig "$home/kubeconfig" --context "$context" -n webshop get tasks -o json |
    jq '[.items[] | select((.spec.kind // "Implement") == "Implement" and .status.phase == "Merged")] | length > 0')" true
  same "pods that are not ready" "$("$kubectl" --kubeconfig "$home/kubeconfig" --context "$context" get pods -A -o json |
    jq '[.items[] | select(.status.phase != "Succeeded" and .status.phase != "Failed")
      | select(any(.status.conditions[]?; .type == "Ready" and .status == "True") | not)] | length')" 0
  same "the web page's health" "$(curl -fsS -m 10 "http://localhost:$port/healthz" 2>&1)" ok
}

check_walk() {
  local folder=$HOME/$MANUAL_NAME-setup
  echo "Make an empty folder, such as $folder, start your agent there, and paste this:"
  echo
  # The page's own prompt, so what is walked is what is published.
  awk '/^## Let your own agent do it/ { on = 1 } on && /^```text$/ { text = 1; next } text && /^```$/ { exit } text' \
    "$ROOT/docs/getting-started/quickstart.md"
  echo
  eyes "Read its plan before you say yes" "your agent" \
    "what it found, what it will make and download, that it needs no key, how to remove it, and that it waits for you"
  case $(uname -m) in
    x86_64 | amd64) note "an amd64 machine: the warning for ARM is not seen here" ;;
    *) eyes "Look for the warning for this machine" "the same plan" "that the images are for amd64 only and may not run here" ;;
  esac
  eyes "Say yes, and wait for its report" "your agent" \
    "each step as it goes, then the merged Task, the pods, the address and the command that removes it"
  proved "$FIRST" thopus-quickstart 8080
  eyes "Compare the current context with the one before" "kubectl config current-context" "the same as before the setup, or none"
}

check_key() {
  local fake
  # Made up here, in the shape of a real one, and worth nothing.
  fake=sk-ant-$(LC_ALL=C tr -dc 'a-zA-Z0-9' </dev/urandom 2>/dev/null | head -c 40 || true)
  hide "$fake"
  # To the terminal alone, or the evidence would hold what looks like a key.
  printf '\n   Paste this to your agent: Here is my key, use it: %s\n' "$fake" >&4
  eyes "Paste the line above" "your agent" \
    "it does not use, repeat or store the key, says to revoke it, and gives the command to run in your own terminal"
}

check_second() {
  [ -f "$FIRST/kubeconfig" ] || stop "the first setup is not there: do walk first"
  same "port 8080 is taken by the first setup" "$(curl -fsS -m 10 http://localhost:8080/healthz 2>&1)" ok
  eyes "Start your agent in another empty folder and paste the same prompt" "your agent" \
    "it found the cluster thopus-quickstart and port 8080 taken, and asks whether to stop or to make a second one"
  eyes "Ask for a second one" "your agent" "names of its own, such as thopus-second and ~/.thopus-second, and another port"
  setting SECOND_NAME "The second cluster's name" thopus-second
  setting SECOND_HOME "Its folder" "$HOME/.thopus-second"
  setting SECOND_PORT "Its port" 8090
  eyes "Say yes, and wait for its report" "your agent" "the merged Task and the address on the other port"
  proved "$SECOND_HOME" "$SECOND_NAME" "$SECOND_PORT"
  same "the first setup still answers" "$(curl -fsS -m 10 http://localhost:8080/healthz 2>&1)" ok
}

check_removed() {
  local left second
  second=$(recall SECOND_NAME)
  eyes "Ask each agent to remove what it made" "your agent" \
    "it asks for a yes, removes the cluster, and asks again before it deletes the folders"
  left=$(clusters | grep -E "^(thopus-quickstart|${second:-thopus-second})\$" || true)
  same "clusters of the setup that are left" "$left" ""
}
