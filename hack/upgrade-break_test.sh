#!/usr/bin/env bash
# Tests for hack/upgrade-break.sh, the API break between two releases, on a
# list of its own in $T and on test/compat/breaks.txt.
# Run: hack/upgrade-break_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
BREAK="$(cd "$(dirname "$0")" && pwd)/upgrade-break.sh"
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
# brk ARG...: the script's output in $out, its exit code in $rc.
brk() { out=$("$BREAK" "$@" 2>"$T/err"); rc=$?; }

cat >"$T/breaks" <<'LIST'
# a comment

v0.10.0  the tenth
v0.33.0  Unit replaces Container
LIST
export BREAKS=$T/breaks

brk v0.32.0 v0.33.0
check "an upgrade to the break names it" "$rc $out" "0 v0.33.0 Unit replaces Container"
brk v0.32.0 v0.34.1
check "an upgrade past the break names it" "$rc $out" "0 v0.33.0 Unit replaces Container"
brk v0.33.0 v0.33.1
check "an upgrade from the break has none" "$rc $out" "0 "
brk v0.33.0 v0.34.0
check "an upgrade above the break has none" "$rc $out" "0 "
brk v0.31.0 v0.32.0
check "an upgrade below the break has none" "$rc $out" "0 "
brk v0.9.0 v0.40.0
check "across two breaks, the newest" "$rc $out" "0 v0.33.0 Unit replaces Container"
brk v0.9.0 v0.10.0
check "versions sort as versions, not text" "$rc $out" "0 v0.10.0 the tenth"
brk v0.33.0 v0.33.0
check "a release to itself has none" "$rc $out" "0 "

brk v0.32.0
check "a missing TAG is a usage error" "$rc" "2"
brk main v0.33.0
check "a branch is a usage error" "$rc" "2"
echo "main the branch" >"$T/bad"
BREAKS=$T/bad brk v0.1.0 v0.2.0
check "a list naming no release fails" "$rc" "1"
BREAKS=$T/missing brk v0.1.0 v0.2.0
check "a missing list fails" "$rc" "1"

# The repository's own list: v0.33.0 broke the API, so Verify Release checks
# no upgrade to it from v0.32.0 (#477), and v0.33.x upgrade from v0.33.0.
unset BREAKS
brk v0.32.0 v0.33.0
check "#477: v0.32.0 has no upgrade to v0.33.0" "$rc ${out%% *}" "0 v0.33.0"
brk v0.33.0 v0.33.1
check "#477: v0.33.0 upgrades to v0.33.1" "$rc $out" "0 "

exit "$fail"
