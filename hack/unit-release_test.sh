#!/usr/bin/env bash
# Tests for hack/unit-release.sh (#538): Verify Release reads the Gitea
# release of the Problem's Unit where the release run put it. Since #500 a
# Problem's Units are in folders, the Crew's v0.1.0 is the tag
# stand-in-demo/v0.1.0 on Gitea, and the check read
# repos/webshop/stand-in-demo/releases/tags/v0.1.0.
# Run: hack/unit-release_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
UR=$ROOT/hack/unit-release.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# stand-in-demo as v0.33.0's operator left it in Verify Release run 48205290155.
cat >"$T/folder.json" <<'JSON'
{"kind":"Unit","metadata":{"name":"stand-in-demo","namespace":"webshop"},
 "spec":{"problemRef":{"name":"stand-in-demo"},
         "place":{"repository":"stand-in-demo","path":"stand-in-demo"}},
 "status":{"phase":"Ready",
           "repositoryURL":"http://gitea.gitea.svc.cluster.local:3000/webshop/stand-in-demo"}}
JSON
check "a Unit in a folder reads <folder>/TAG, escaped (#538)" \
  "$("$UR" v0.1.0 <"$T/folder.json")" repos/webshop/stand-in-demo/releases/tags/stand-in-demo%2Fv0.1.0

cat >"$T/own.json" <<'JSON'
{"metadata":{"name":"orders-cli"},"spec":{},
 "status":{"repositoryURL":"http://gitea.gitea.svc.cluster.local:3000/webshop/orders-cli.git/"}}
JSON
check "a Unit at its repository's root reads TAG" \
  "$("$UR" v0.1.0 <"$T/own.json")" repos/webshop/orders-cli/releases/tags/v0.1.0

cat >"$T/nested.json" <<'JSON'
{"metadata":{"name":"worker"},"spec":{"place":{"repository":"mono","path":"/services/worker/"}},
 "status":{"repositoryURL":"http://localhost:3000/acme/mono"}}
JSON
check "a nested folder is escaped whole" \
  "$("$UR" v1.2.3 <"$T/nested.json")" repos/acme/mono/releases/tags/services%2Fworker%2Fv1.2.3

echo '{"metadata":{"name":"stand-in-demo"},"spec":{},"status":{"phase":"Scaffolding"}}' >"$T/pending.json"
out=$("$UR" v0.1.0 <"$T/pending.json" 2>&1)
check "a Unit without a repository yet fails" "$?" 1
check "and says which Unit" "$(grep -c 'Unit stand-in-demo has no status.repositoryURL' <<<"$out")" 1

"$UR" v0.1.0 </dev/null >/dev/null 2>&1
check "no Unit on stdin fails" "$?" 1

"$UR" </dev/null >/dev/null 2>&1
check "no TAG is a usage error" "$?" 2

# Verify Release's Problem step reads the release through it.
check "Verify Release reads the Problem's release through unit-release.sh" \
  "$(grep -c '| hack/unit-release.sh "$tag")$' "$ROOT/.github/workflows/verify-release.yml")" 1
check "and no longer reads repos/webshop/\$unit/releases" \
  "$(grep -c 'repos/webshop/$unit/releases' "$ROOT/.github/workflows/verify-release.yml")" 0

exit $fail
