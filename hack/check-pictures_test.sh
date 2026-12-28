#!/usr/bin/env bash
# Tests for hack/check-pictures.sh (#880): the repository adds no picture to
# docs/screenshots/; in a throwaway repository a new one fails, committed,
# staged or untracked, and says where it goes; text, a picture elsewhere, one
# that main has, changed or gone, and one that a later commit took out again
# pass; and make names runs it.
# Run: hack/check-pictures_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-pictures.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset TEST_BASE TEST_ALL FORCE

"$CHECK"
check "the repository adds no picture to docs/screenshots (#880)" "$?" 0
check "make names runs it" "$(grep -c '^	@hack/check-pictures.sh$' "$ROOT/Makefile")" 1

export TEST_BASE=main
R=$T/r
g() { git -C "$R" -c user.name=t -c user.email=t@example.com "$@"; }
mkdir -p "$R/hack/lib" "$R/docs/screenshots/old"
cp "$ROOT/hack/lib/change.sh" "$R/hack/lib/"
echo a >"$R/docs/screenshots/old/a.png"
echo b >"$R/docs/screenshots/b.webp"
g init -q -b main
g add -A
g commit -qm main
g checkout -qb change
# fresh: the change is empty again.
fresh() { g reset -q --hard main && g clean -qfd; }
run() {
  out=$("$CHECK" "$R" 2>&1)
  rc=$?
}

run
check "no change passes" "$rc $out" "0 "

mkdir -p "$R/docs/screenshots/new" "$R/docs/images"
echo x >"$R/docs/screenshots/new/x.PNG"
run
check "an untracked picture fails" "$rc" 1
check "and is named" "$(grep -c '^docs/screenshots/new/x.PNG: ' <<<"$out")" 1
check "and the message says where it goes" "$(grep -c 'goes in its pull request.*docs/images/.*docs/dev/evidence.md' <<<"$out")" 1
g add -A
run
check "a staged one fails" "$rc" 1
g commit -qm add
run
check "a committed one fails" "$rc" 1
g rm -q docs/screenshots/new/x.PNG
g commit -qm remove
run
check "one that a later commit took out again passes" "$rc $out" "0 "

fresh
g mv docs/screenshots/b.webp docs/screenshots/c.webp
run
check "a picture under a new name is a new one" "$rc" 1

fresh
echo t >"$R/docs/screenshots/check.txt"
mkdir -p "$R/docs/images"
echo i >"$R/docs/images/i.webp"
echo changed >"$R/docs/screenshots/old/a.png"
g rm -q docs/screenshots/b.webp
run
check "text, a picture elsewhere, a changed one and a deleted one pass" "$rc $out" "0 "

fresh
echo x >"$R/docs/screenshots/x.svg"
out=$(TEST_BASE=nowhere "$CHECK" "$R" 2>&1)
check "with nothing to compare with it says so and passes" "$? $out" \
  "0 check-pictures: looked for no new picture: no merge base with nowhere"

exit $fail
