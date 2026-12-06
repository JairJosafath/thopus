#!/usr/bin/env bash
# Tests for hack/drop-kind.sh (#477): the documents of a kind, or of a kind
# and a name, leave the stream and the others stay as they were; and the
# webshop sample, as kustomize builds it, loses its GitProvider gitea and
# keeps everything else.
# Run: hack/drop-kind_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DROP=$ROOT/hack/drop-kind.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

cat >"$T/in.yaml" <<'EOF'
apiVersion: v1
kind: Namespace
metadata:
  name: webshop
---
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  labels:
    name: not-the-name
  name: gitea
  namespace: webshop
spec:
  ci:
    giteaActions:
      runners:
      - image: thopus/gitea-runner-go:dev
        label: go
---
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata:
  name: github
spec:
  provider: github
---
apiVersion: factory.thopus.io/v1beta1
kind: Container
metadata:
  name: orders-api
spec:
  kind: GitProvider
EOF

out=$("$DROP" GitProvider gitea <"$T/in.yaml")
check "it exits 0" "$?" 0
check "GitProvider gitea leaves the stream (#477)" "$(grep -c 'thopus/gitea-runner-go:dev' <<<"$out")" 0
check "GitProvider github stays" "$(grep -c '^  name: github$' <<<"$out")" 1
check "the Namespace stays" "$(grep -c '^kind: Namespace$' <<<"$out")" 1
check "a Container whose spec says kind: GitProvider stays" "$(grep -c '^  name: orders-api$' <<<"$out")" 1
check "three documents are left" "$(grep -c '^kind: ' <<<"$out")" 3

out=$("$DROP" GitProvider <"$T/in.yaml")
check "without a name every GitProvider leaves" "$(grep -c '^kind: GitProvider$' <<<"$out")" 0
check "and the rest stays" "$(grep -c '^kind: ' <<<"$out")" 2

check "nothing to drop leaves the stream as it was" "$("$DROP" Secret <"$T/in.yaml" | cmp - "$T/in.yaml" && echo same)" same

"$DROP" >/dev/null 2>&1 </dev/null
check "no kind is a usage error" "$?" 2

# The webshop sample as Verify Release's "Scaffold orders-api" builds it: its
# GitProvider gitea names the dev Kind's runner images, which the chart's
# GitProvider must keep (#477).
if command -v kubectl >/dev/null 2>&1 && kubectl kustomize "$ROOT/config/samples" >"$T/samples.yaml" 2>/dev/null; then
  out=$("$DROP" GitProvider gitea <"$T/samples.yaml")
  check "the sample's GitProvider gitea leaves" "$(grep -c '^kind: GitProvider$' <<<"$out")" 0
  check "the sample's dev runner images leave with it" "$(grep -c 'gitea-runner-.*:dev' <<<"$out")" 0
  check "every other object of the sample stays" "$(grep -c '^kind: ' <<<"$out")" \
    "$(($(grep -c '^kind: ' "$T/samples.yaml") - 1))"
else
  echo "skip the webshop sample: no kubectl kustomize here"
fi

exit $fail
