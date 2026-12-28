#!/usr/bin/env bash
# Tests that what make check and CI download with curl outside a Dockerfile is
# tried again after a passing error (#886): GitHub answered hack/k8s-openapi.sh
# with a 503 and turned Lint red, on a change that had nothing to do with it.
# Every curl -fsSL of that script, the Makefile and hack/*.mk has --retry, which
# tries a 503 or a time-out again and fails at once on a 404. The Dockerfiles'
# downloads are hack/check-download-retries.sh's.
# Run: hack/download-retries_test.sh
cd "$(dirname "$0")/.." || exit 1
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

downloads=$(grep -nE '^[^#]*curl -[a-zA-Z]*f' hack/k8s-openapi.sh Makefile hack/*.mk)
check "the Kubernetes schemas are two of the downloads" "$(grep -c '^hack/k8s-openapi.sh:' <<<"$downloads")" 2
check "#886 every download is tried again" "$(grep -vE -- '--retry [0-9]+ --retry-delay [0-9]+ ' <<<"$downloads")" ""

exit $fail
