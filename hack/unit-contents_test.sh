#!/usr/bin/env bash
# Tests for hack/unit-contents.sh (#538): Verify Release lists orders-api's
# scaffold where the operator put it. Since #500 the webshop sample's Python
# Units share the repository webshop-core, each in its folder, and the check
# that read repos/webshop/orders-api failed v0.33.0's install with a 404.
# Run: hack/unit-contents_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
UC=$ROOT/hack/unit-contents.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# orders-api as v0.33.0's operator left it in Verify Release run 48202981329.
cat >"$T/shared.json" <<'JSON'
{"kind":"Unit","metadata":{"name":"orders-api","namespace":"webshop"},
 "spec":{"problemRef":{"name":"webshop-core"},
         "place":{"repository":"webshop-core","path":"orders-api"}},
 "status":{"phase":"Ready",
           "repositoryURL":"http://gitea.gitea.svc.cluster.local:3000/webshop/webshop-core"}}
JSON
check "a Unit in a shared repository lists its folder of it (#538)" \
  "$("$UC" <"$T/shared.json")" repos/webshop/webshop-core/contents/orders-api

cat >"$T/own.json" <<'JSON'
{"metadata":{"name":"orders-cli"},"spec":{},
 "status":{"repositoryURL":"http://gitea.gitea.svc.cluster.local:3000/webshop/orders-cli"}}
JSON
check "a Unit with a repository of its own lists the root" \
  "$("$UC" <"$T/own.json")" repos/webshop/orders-cli/contents

cat >"$T/rooted.json" <<'JSON'
{"metadata":{"name":"catalog-api"},"spec":{"place":{"repository":"webshop-core","path":""}},
 "status":{"repositoryURL":"https://gitea.example.com/shop/webshop-core.git/"}}
JSON
check "an empty path is the root, and .git and a trailing slash go" \
  "$("$UC" <"$T/rooted.json")" repos/shop/webshop-core/contents

cat >"$T/nested.json" <<'JSON'
{"metadata":{"name":"worker"},"spec":{"place":{"repository":"mono","path":"/services/worker/"}},
 "status":{"repositoryURL":"http://localhost:3000/acme/mono"}}
JSON
check "a nested folder keeps its inner slash and loses the outer ones" \
  "$("$UC" <"$T/nested.json")" repos/acme/mono/contents/services/worker

echo '{"metadata":{"name":"orders-api"},"spec":{},"status":{"phase":"Scaffolding"}}' >"$T/pending.json"
out=$("$UC" <"$T/pending.json" 2>&1)
check "a Unit without a repository yet fails" "$?" 1
check "and says which Unit" "$(grep -c 'Unit orders-api has no status.repositoryURL' <<<"$out")" 1

echo '{"metadata":{"name":"x"},"status":{"repositoryURL":"webshop-core"}}' >"$T/bad.json"
"$UC" <"$T/bad.json" >/dev/null 2>&1
check "a repositoryURL with no owner fails" "$?" 1

"$UC" </dev/null >/dev/null 2>&1
check "no Unit on stdin fails" "$?" 1

"$UC" extra </dev/null >/dev/null 2>&1
check "an argument is a usage error" "$?" 2

# The webshop sample Verify Release applies: orders-api is placed in a folder
# of a shared repository, so the check must not assume a repository named
# after the Unit.
if grep -q 'repository: webshop-core' "$ROOT/config/samples/webshop/story.yaml"; then
  check "Verify Release lists orders-api through unit-contents.sh" \
    "$(grep -c '| guide/hack/unit-contents.sh)$' "$ROOT/.github/workflows/verify-release.yml")" 1
  check "and no longer reads repos/webshop/orders-api" \
    "$(grep -c 'api/v1/repos/webshop/orders-api' "$ROOT/.github/workflows/verify-release.yml")" 0
fi

exit $fail
