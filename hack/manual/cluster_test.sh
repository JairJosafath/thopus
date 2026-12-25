#!/usr/bin/env bash
# Tests the sitting cluster, and hack/lib/throwaway.sh under it, on faked
# docker, kind, kubectl, helm, claude and curl: no cluster.
# Run: hack/manual/cluster_test.sh
. "$(dirname "$0")/fake_test_lib.sh"
fakes cluster

kit 'n\n' preflight cluster
check "nothing is missing" "$rc" 0
holds "it names the context it will use" "$out" "kind-thopus-manual-cluster"
kit 'n\n' run cluster outside
check "a no makes nothing" "$(evidence outside)" skipped
lacks "and starts no quickstart" "$(calls)" "quickstart"

# The cluster is there: a real run of outside, with the fakes for the host.
up
offer='{"offers":[{"task":"stand-in-demo-1"}]}'
printf '#!/usr/bin/env bash\necho "thopus $* token=${THOPUS_GIT_TOKEN:+set}" >>"$T/calls"\necho %s\n' "'$offer'" >"$T/state/cluster/work/$CLIENT"
chmod +x "$T/state/cluster/work/$CLIENT"
kit 'y\ny\n' run cluster outside
check "outside passes" "$(evidence outside)" pass
holds "Claude Code gets the MCP server for this run alone" "$(calls)" "--strict-mcp-config"
holds "and the account's token in its environment" "$(calls)" "claude token=set"
lacks "the token is on no command line" "$(calls)" "$(cat "$T/token")"
lacks "nor in the evidence" "$(cat "$T"/evidence/cluster/*)" "$(cat "$T/token")"
lacks "nor in a file" "$(grep -rlF "$(cat "$T/token")" "$T/state" "$T/evidence" || true)" "/"
holds "it registers whoever runs it as the delegate" "$(cat "$T/applied")" '"delegateOf": "kubernetes-admin"'
only_ours

kit 'y\ny\ny\ny\n' run cluster matrix
check "matrix passes" "$(evidence matrix)" pass
holds "the person's group gives them the right" "$(cat "$T/applied")" '"kubeadm:cluster-admins"'
lacks "no system: group, which the Chat refuses" "$(cat "$T/applied")" '"system:'
lacks "the first password is not in the evidence" "$(cat "$T/evidence/cluster/matrix.txt")" "$(cat "$T/password")"
kit 'y\nn\nno reply\ny\ny\n' run cluster matrix
check "a step the person doesn't see fails" "$(evidence matrix)" fail

kit 'y\n' clean cluster
check "clean leaves nothing" "$rc" 0
holds "it deletes the sitting's cluster alone" "$(calls)" "kind delete cluster --name thopus-manual-cluster"
lacks "and no other" "$(calls)" "delete cluster --name other"
exit $fail
