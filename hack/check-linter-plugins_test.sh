#!/usr/bin/env bash
# Tests for hack/check-linter-plugins.sh (#886): the repository's linter and its
# plugins are pinned, and one at latest, at a branch, at a part of a version or
# at none fails with its name.
# Run: hack/check-linter-plugins_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
CHECK=$(cd "$(dirname "$0")" && pwd)/check-linter-plugins.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

"$CHECK"
check "#886 the repository's linter and its plugins are pinned" "$?" 0

# gcl LINTER PLUGIN: a configuration with the linter at LINTER, one pinned
# plugin and one whose version line is PLUGIN; run it.
gcl() {
  printf 'version: %s\nplugins:\n  # one\n  - module: "example.com/a"\n    import: "example.com/a/x"\n    version: v1.2.3\n  - module: example.com/b\n%s\n' "$1" "$2" >"$T/gcl.yml"
  out=$("$CHECK" "$T/gcl.yml" 2>&1)
  rc=$?
}
gcl v2.14.0 '    version: "v0.0.0-20261016061823-77efb0aa0d9f" # a commit'
check "a version and a pseudo-version pass" "$rc" 0
for v in latest main v0.11 '"latest"' 'latest # v0.11.0'; do
  gcl v2.14.0 "    version: $v"
  check "#886 a plugin at $v fails" "$rc" 1
  check "a plugin at $v: names it alone" "$(sed 's/ is not pinned.*//; s/.*: //' <<<"$out")" example.com/b
done
gcl v2.14.0 '    path: ./b'
check "a plugin without a version fails" "$rc" 1
gcl latest '    version: v1.0.0'
check "the linter at latest fails" "$rc" 1
check "the linter at latest: names it" "$(grep -c ': golangci-lint is not pinned to a version vX.Y.Z (latest)$' <<<"$out")" 1

exit $fail
