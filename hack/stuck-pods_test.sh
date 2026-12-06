#!/usr/bin/env bash
# Tests for hack/stuck-pods.sh (#477): a CI runner or sandbox pod waiting on an
# image it can't pull, or OOMKilled, is stuck and named with its container
# and reason; running, finished and unlabelled pods aren't; the go-cache init
# container's OOMKilled names #466 and #470.
# Run: hack/stuck-pods_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
STUCK=$ROOT/hack/stuck-pods.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# pod NAME LABEL INIT_STATUSES STATUSES: a pod of `kubectl get pods -o json`.
pod() {
  echo "{\"metadata\":{\"name\":\"$1\",\"labels\":{\"$2\":\"true\"}},\"status\":{\"initContainerStatuses\":$3,\"containerStatuses\":$4}}"
}
pods() { local IFS=,; echo "{\"items\":[$*]}"; }
ci=factory.thopus.io/ci-runner
sandbox=factory.thopus.io/agent-sandbox
running='[{"name":"runner","image":"r","state":{"running":{}}}]'
done_='[{"name":"register","image":"r","state":{"terminated":{"reason":"Completed","exitCode":0}}}]'

# v0.32.0's run: the pool's pods on thopus/gitea-runner-go:dev (#477).
pull='[{"name":"register","image":"thopus/gitea-runner-go:dev","state":{"waiting":{"reason":"ImagePullBackOff"}}}]'
pods "$(pod ci-gitea-go-ch5g4 $ci "$pull" '[]')" "$(pod ci-gitea-base-pwspq $ci "$done_" '[]')" >"$T/pods.json"
out=$("$STUCK" "$T/pods.json")
check "a pool pod that can't pull its image is stuck (#477)" "$?" 1
check "it names the pod, container, reason and image" "$(head -1 <<<"$out")" \
  "ci-gitea-go-ch5g4 register ImagePullBackOff thopus/gitea-runner-go:dev"
check "it says where a runner's image comes from" "$(grep -c "GitProvider's spec.ci.giteaActions.runners" <<<"$out")" 1
check "the finished pod isn't named" "$(grep -c pwspq <<<"$out")" 0

# The go-release pool's go-cache init container OOMKilled (#466), now or before.
oom='[{"name":"register","image":"r","state":{"terminated":{"reason":"Completed"}}},
      {"name":"go-cache","image":"r","state":{"waiting":{"reason":"PodInitializing"}},"lastState":{"terminated":{"reason":"OOMKilled"}}}]'
pods "$(pod ci-gitea-go-release-rgzpt $ci "$oom" '[]')" >"$T/pods.json"
out=$("$STUCK" "$T/pods.json")
check "an OOMKilled go-cache is stuck (#466)" "$?" 1
check "it names it" "$(head -1 <<<"$out")" "ci-gitea-go-release-rgzpt go-cache OOMKilled"
check "it names the fix, #470" "$(grep -c '#470' <<<"$out")" 1

sb='[{"name":"agent","image":"a","state":{"waiting":{"reason":"CrashLoopBackOff"}}}]'
pods "$(pod stand-in-demo-1-r1 $sandbox '[]' "$sb")" >"$T/pods.json"
check "a crash-looping sandbox is stuck" "$("$STUCK" "$T/pods.json")" "stand-in-demo-1-r1 agent CrashLoopBackOff a"

pods "$(pod ci-gitea-go-vs4kr $ci "$done_" "$running")" "$(pod other app '[]' "$(sed s/runner/x/ <<<"$pull")")" >"$T/pods.json"
out=$("$STUCK" "$T/pods.json")
check "running pool pods and pods of neither kind aren't stuck" "$?:$out" "0:"

echo '{"items":[]}' >"$T/pods.json"
"$STUCK" "$T/pods.json" >/dev/null
check "no pods isn't stuck" "$?" 0

"$STUCK" >/dev/null 2>&1
check "no file is a usage error" "$?" 2

exit $fail
