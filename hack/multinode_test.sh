#!/usr/bin/env bash
# Tests for hack/multinode.sh (#125), against a faked kubectl: pin-gitea puts
# Gitea on the control-plane and uncordons the workers; drain-under-task
# drains the node of a running Task's sandbox, waits for the Task to say its
# run was interrupted and uncordons the node, and fails when no sandbox runs,
# when one runs on Gitea's node, or when the Task never says so; placement
# fails on a sandbox or CI pod on Gitea's node.
# Run: hack/multinode_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
SCRIPT=$ROOT/hack/multinode.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The fake kubectl logs each call to $T/calls and answers from files in $T:
# gitea-node (Gitea's pod's node), sandbox (the running sandbox pods'
# "pod node ns/task" lines), task.json, pods (placement's rows).
cat >"$T/kubectl" <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"$T/calls"
case "$*" in
  "-n gitea get deployment gitea") exit 0 ;;
  "-n gitea patch deployment gitea"*) echo patched >"$T/patched" ;;
  "-n gitea get pods -l app.kubernetes.io/name=gitea"*) [ -f "$T/patched" ] || [ -n "$UNPINNED" ] && cat "$T/gitea-node" ;;
  "get nodes -l node-role.kubernetes.io/control-plane"*) printf 'kind-control-plane' ;;
  *"agent-sandbox=true,factory.thopus.io/unit --field-selector=status.phase=Running"*) cat "$T/sandbox" 2>/dev/null ;;
  *"agent-sandbox=true --no-headers"*) cat "$T/pods" 2>/dev/null ;;
  *"ci-runner=true --no-headers"*) ;;
  *"get tasks.factory.thopus.io"*) cat "$T/task.json" ;;
  drain*) [ -n "$DRAIN_FAILS" ] && { echo "error: unable to drain node \"$2\""; exit 1; }; echo "node/$2 drained" ;;
  uncordon*) echo "node/$2 uncordoned" ;;
esac
EOF
chmod +x "$T/kubectl"
export T KUBECTL=$T/kubectl SLEEP=0 WAIT_SECONDS=3 INTERRUPT_SECONDS=3

# pin-gitea
printf 'kind-control-plane' >"$T/gitea-node"
out=$("$SCRIPT" pin-gitea 2>&1)
check "pin-gitea puts Gitea on the control-plane" "$?" 0
check "it says where" "$(tail -1 <<<"$out")" "multinode: Gitea runs on the control-plane kind-control-plane"
grep -q 'nodeSelector":{"node-role.kubernetes.io/control-plane":""}' "$T/calls"
check "the patch names the control-plane" "$?" 0
check "it uncordons the workers" "$(grep -c '^uncordon -l !node-role.kubernetes.io/control-plane' "$T/calls")" 1

rm -f "$T/patched" "$T/calls"
printf 'kind-worker' >"$T/gitea-node"
UNPINNED=1 "$SCRIPT" pin-gitea >/dev/null 2>&1
check "Gitea elsewhere fails" "$?" 1
check "and still uncordons the workers" "$(grep -c '^uncordon -l' "$T/calls")" 1

# drain-under-task
printf 'kind-control-plane' >"$T/gitea-node"
touch "$T/patched"
echo 'sb-1 kind-worker2 webshop/stand-in-demo-1' >"$T/sandbox"
echo '{"status":{"reruns":1,"conditions":[{"type":"Progressing","reason":"Interrupted"}]}}' >"$T/task.json"
rm -f "$T/calls"
"$SCRIPT" drain-under-task "$T/out" >/dev/null
check "drain-under-task passes when the Task says it was interrupted" "$?" 0
check "it drains the sandbox's node" "$(grep -c '^drain kind-worker2 ' "$T/calls")" 1
check "it uncordons it" "$(grep -c '^uncordon kind-worker2' "$T/calls")" 1
grep -q "Task webshop/stand-in-demo-1 after the drain: reruns 1, resumes 0, Progressing reason Interrupted." "$T/out"
check "the evidence names the Task's counts" "$?" 0

# #538: a Unit's Task's sandbox, not the planner's, which ends in seconds;
# the CI runner pods stay, their record finalizer outlasting the drain; and a
# drain that fails still reads the Task.
check "it looks for a Unit's Task's sandbox (#538)" \
  "$(grep -c 'agent-sandbox=true,factory.thopus.io/unit ' "$T/calls")" 1
check "it leaves the CI runner pods be (#538)" \
  "$(grep -c "^drain kind-worker2 .*--pod-selector=factory.thopus.io/ci-runner!=true" "$T/calls")" 1
rm -f "$T/calls"
DRAIN_FAILS=1 "$SCRIPT" drain-under-task "$T/out" >/dev/null 2>&1
check "a drain that fails still reads the Task (#538)" "$?" 0
check "and keeps the drain's error in the evidence" "$(grep -c 'unable to drain' "$T/out")" 1

echo '{"status":{"resumes":2}}' >"$T/task.json"
"$SCRIPT" drain-under-task "$T/out" >/dev/null
check "a resume counts" "$?" 0

echo '{"status":{"conditions":[{"type":"Progressing","reason":"Working"}]}}' >"$T/task.json"
rm -f "$T/calls"
"$SCRIPT" drain-under-task "$T/out" >/dev/null 2>&1
check "a Task that never says it was interrupted fails" "$?" 1
check "the node is uncordoned anyway" "$(grep -c '^uncordon kind-worker2' "$T/calls")" 1

echo 'sb-1 kind-control-plane webshop/stand-in-demo-1' >"$T/sandbox"
"$SCRIPT" drain-under-task "$T/out" >/dev/null 2>&1
check "a sandbox on Gitea's node fails" "$?" 1
grep -q "Gitea's node" "$T/out"
check "and says so" "$?" 0

echo 'sb-0 kind-worker webshop/' >"$T/sandbox"
"$SCRIPT" drain-under-task "$T/out" >/dev/null 2>&1
check "no Task's sandbox runs (a Problem's has no Task): fails" "$?" 1

# placement
printf 'webshop sb-1 kind-worker Running\nwebshop sb-2 kind-worker2 Succeeded\n' >"$T/pods"
"$SCRIPT" placement >/dev/null
check "placement passes with every pod on a worker" "$?" 0
printf 'webshop sb-1 kind-control-plane Running\n' >"$T/pods"
"$SCRIPT" placement >/dev/null 2>&1
check "placement fails on Gitea's node" "$?" 1

exit $fail
