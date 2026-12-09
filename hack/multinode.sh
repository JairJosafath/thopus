#!/usr/bin/env bash
# The parts of Verify Release's multi-node check (#125) that move pods
# between the nodes of a Kind cluster made from hack/kind-multinode.yaml: one
# control-plane and two workers. KUBECTL is the kubectl command line, such as
# "kubectl --context kind-release-multinode" (default kubectl).
#
#   hack/multinode.sh pin-gitea
#       Run while helm install runs, with the workers cordoned: waits for the
#       chart's Deployment gitea, puts it on the control-plane (a nodeSelector
#       and a toleration of the control-plane's taint), waits until its pod
#       is placed there, then uncordons the workers. Gitea's volume is on the
#       node its pod first lands on (Kind's StorageClass is node-local), so the
#       pod must land on the control-plane first. Nothing else tolerates the
#       taint, so no sandbox or CI job ever runs on Gitea's node.
#
#   hack/multinode.sh drain-under-task OUT
#       Waits for an agent sandbox pod of a Unit's Task to run, drains its
#       node (kubectl drain), waits until the Task says the run was interrupted
#       (its Progressing reason Interrupted, or status.reruns or
#       status.resumes above 0), uncordons the node and writes what happened
#       to OUT. Exit 1, saying why in OUT, when no sandbox runs within
#       WAIT_SECONDS (default 1800), a sandbox runs on Gitea's node, or the Task
#       never says it was interrupted within
#       INTERRUPT_SECONDS (default 600) of the drain. A Problem's planner
#       Task (its sandbox names the Problem, not a Unit) ends in seconds and
#       is never interrupted, so it is not the one (#538). The drain leaves
#       the CI runner pods be: an ended one is kept by the pool's record
#       finalizer (#1697) for longer than the drain waits, and the cordon keeps
#       new ones off the node. A drain that fails is in OUT; the Task's word
#       decides.
#
#   hack/multinode.sh placement
#       One line per agent sandbox and CI runner pod of every namespace: its
#       namespace, name, node and phase. Fails when one is on Gitea's node.
set -euo pipefail
KUBECTL=${KUBECTL:-kubectl}
WAIT_SECONDS=${WAIT_SECONDS:-1800}
INTERRUPT_SECONDS=${INTERRUPT_SECONDS:-600}
SLEEP=${SLEEP:-5}
k() { $KUBECTL "$@"; }
# polls SECONDS: how many tries, SLEEP apart, fill SECONDS.
polls() { echo $(($1 / (SLEEP > 0 ? SLEEP : 1))); }

workers='!node-role.kubernetes.io/control-plane'

gitea_node() {
  k -n gitea get pods -l app.kubernetes.io/name=gitea -o jsonpath='{.items[*].spec.nodeName}' 2>/dev/null | awk '{print $1}'
}

pin_gitea() {
  local i node=
  for i in $(seq 1 "$(polls "$WAIT_SECONDS")"); do
    k -n gitea get deployment gitea >/dev/null 2>&1 && break
    sleep "$SLEEP"
  done
  k -n gitea patch deployment gitea --type=strategic -p '{"spec":{"template":{"spec":{
    "nodeSelector":{"node-role.kubernetes.io/control-plane":""},
    "tolerations":[{"key":"node-role.kubernetes.io/control-plane","operator":"Exists","effect":"NoSchedule"}]}}}}'
  for i in $(seq 1 "$(polls "$WAIT_SECONDS")"); do
    node=$(k get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].metadata.name}')
    [ -n "$node" ] && [ "$(gitea_node)" = "$node" ] && break
    sleep "$SLEEP"
  done
  k uncordon -l "$workers"
  if [ -z "$node" ] || [ "$(gitea_node)" != "$node" ]; then
    echo "multinode: Gitea's pod is on '$(gitea_node)', not the control-plane '$node'" >&2
    return 1
  fi
  echo "multinode: Gitea runs on the control-plane $node"
}

placement() {
  local g out
  g=$(gitea_node)
  out=$( {
    k get pods -A -l factory.thopus.io/agent-sandbox=true --no-headers \
      -o custom-columns=NS:.metadata.namespace,NAME:.metadata.name,NODE:.spec.nodeName,PHASE:.status.phase
    k get pods -A -l factory.thopus.io/ci-runner=true --no-headers \
      -o custom-columns=NS:.metadata.namespace,NAME:.metadata.name,NODE:.spec.nodeName,PHASE:.status.phase
  } 2>/dev/null)
  [ -n "$out" ] && echo "$out"
  if [ -n "$g" ] && awk -v g="$g" '$3 == g { found = 1 } END { exit !found }' <<<"$out"; then
    echo "multinode: a sandbox or CI pod is on $g, Gitea's node" >&2
    return 1
  fi
}

drain_under_task() {
  local out=${1:?usage: hack/multinode.sh drain-under-task OUT}
  local i pod= node= task= g state reruns resumes reason
  : >"$out"
  say() { echo "$*" | tee -a "$out"; }
  for i in $(seq 1 "$(polls "$WAIT_SECONDS")"); do
    read -r pod node task < <(k get pods -A -l factory.thopus.io/agent-sandbox=true,factory.thopus.io/unit \
      --field-selector=status.phase=Running \
      -o jsonpath='{range .items[*]}{.metadata.name} {.spec.nodeName} {.metadata.namespace}/{.metadata.labels.factory\.thopus\.io/task}{"\n"}{end}' \
      2>/dev/null | awk '$3 !~ /\/$/' | head -1) || true
    [ -n "$pod" ] && break
    sleep "$SLEEP"
  done
  if [ -z "$pod" ]; then
    say "No Task's sandbox ran within $WAIT_SECONDS seconds: no node was drained."
    return 1
  fi
  g=$(gitea_node)
  if [ "$node" = "$g" ]; then
    say "Sandbox $pod of Task $task runs on $node, Gitea's node."
    return 1
  fi
  local ns=${task%%/*} name=${task#*/}
  say "Sandbox $pod of Task $task runs on $node; Gitea is on ${g:-no node}. Draining $node."
  # Uncordoned whatever happens next, a failed drain included.
  # (drained is global: the trap runs after the function's locals are gone.)
  drained=$node
  trap 'k uncordon "$drained" >/dev/null 2>&1 || true' EXIT
  k drain "$node" --ignore-daemonsets --delete-emptydir-data --force --timeout=5m \
    --pod-selector='factory.thopus.io/ci-runner!=true' 2>&1 | tail -20 | tee -a "$out" || true
  for i in $(seq 1 "$(polls "$INTERRUPT_SECONDS")"); do
    state=$(k -n "$ns" get tasks.factory.thopus.io "$name" -o json 2>/dev/null | jq -r '[(.status.reruns // 0),
      (.status.resumes // 0), ([.status.conditions[]? | select(.type == "Progressing") | .reason][0] // "-")] | join(" ")' ||
      true)
    read -r reruns resumes reason <<<"${state:-0 0 -}"
    [ "$reruns" -gt 0 ] || [ "$resumes" -gt 0 ] || [ "$reason" = Interrupted ] && break
    state=
    sleep "$SLEEP"
  done
  if [ -z "$state" ]; then
    say "Task $task never said its run was interrupted within $INTERRUPT_SECONDS seconds of the drain."
    return 1
  fi
  say "Task $task after the drain: reruns $reruns, resumes $resumes, Progressing reason $reason."
  trap - EXIT
  k uncordon "$node" | tee -a "$out"
  say "Uncordoned $node: the run's checkpoint volume is on it (Kind's StorageClass is node-local)."
}

case ${1:-} in
  pin-gitea) pin_gitea ;;
  drain-under-task) shift; drain_under_task "$@" ;;
  placement) placement ;;
  *) echo "usage: hack/multinode.sh pin-gitea | drain-under-task OUT | placement" >&2; exit 2 ;;
esac
