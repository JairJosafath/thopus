#!/usr/bin/env bash
# Tests the sitting setup on faked docker, kubectl and curl: no cluster, no
# agent. Run: hack/manual/setup_test.sh
. "$(dirname "$0")/fake_test_lib.sh"
fakes setup
PART=$(uname -sm | tr '[:upper:] ' '[:lower:]-') # each machine's own evidence
cat >"$T/kubectl.sh" <<'SH'
case $words in
  *" get tasks "*) echo '{"items":[{"spec":{"kind":"Plan"},"status":{"phase":"Merged"}},{"spec":{},"status":{"phase":"Merged"}}]}'; exit ;;
  *" get pods "*) echo '{"items":[{"status":{"phase":"Succeeded"}},{"status":{"phase":"Running","conditions":[{"type":"Ready","status":"'"${READY:-True}"'"}]}}]}'; exit ;;
esac
SH
arm='' # the warning for ARM is one more question there
case $(uname -m) in x86_64 | amd64) ;; *) arm='y\n' ;; esac

kit "y\n$arm"'y\n' run setup walk
check "no setup after the agent's report fails" "$(evidence walk)" fail
holds "the prompt is the quickstart's" "$out" "Set up thopus for me on this machine."
lacks "and ends where it ends" "$out" "On v0.33.2 the first"

mkdir -p "$T/home/.thopus" "$T/home/.thopus-second"
echo made >"$T/home/.thopus/kubeconfig"
echo made >"$T/home/.thopus-second/kubeconfig"
touch "$T/up-8080" "$T/up-8090"
kit '' preflight setup walk
check "a trial that is there is in the way of walk" "$rc" 1
kit 'y\ny\n\n\n\ny\n' run setup second
check "a second setup passes" "$(evidence second)" pass
holds "read at the names the instructions suggest" "$(calls)" "--kubeconfig $T/home/.thopus-second/kubeconfig --context kind-thopus-second"
READY=False kit 'y\ny\ny\n' run setup second
check "a pod that isn't ready fails it" "$(evidence second)" fail

kit 'y\n' run setup key
check "a refused key passes" "$(evidence key)" pass
holds "the made-up key is on the screen" "$out" "use it: sk-ant-"
lacks "and not in the evidence" "$(cat "$T/evidence/setup/$PART/key.txt")" "sk-ant-"

echo thopus-quickstart >"$T/clusters"
kit 'y\n' run setup removed
check "a cluster that is left fails" "$(evidence removed)" fail
echo someone-elses >"$T/clusters"
kit 'y\n' run setup removed
check "another cluster doesn't" "$(evidence removed)" pass
kit '' clean setup
holds "the sitting itself makes nothing" "$out" "setup makes nothing"
exit $fail
