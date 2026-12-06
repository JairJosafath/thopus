#!/usr/bin/env bash
# Tests for hack/check-c4-names.sh, the ontology's ratchet (#499): in a
# throwaway repository a C4 kind outside hack/c4-names-allowlist.txt fails
# with its path and line, one inside passes; an OCI container and an
# approval rule's Person are no match; a line of the list that names no file
# with a match fails, so the list only shrinks; and make names runs it.
# Run: hack/check-c4-names_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
CHECK=$ROOT/hack/check-c4-names.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

check "make names runs it" "$(grep -c '^	@hack/check-c4-names.sh$' "$ROOT/Makefile")" 1

# tree: an empty repository with the list LINES... and the ratchet's files.
tree() {
  rm -rf "$T/r" && mkdir -p "$T/r/hack" "$T/r/docs" && git -C "$T/r" init -q
  printf '%s\n' "# a comment" "" "$@" >"$T/r/hack/c4-names-allowlist.txt"
  printf 'SoftwareSystem\n' >"$T/r/hack/check-c4-names.sh"
  printf 'SoftwareSystem\n' >"$T/r/hack/check-c4-names_test.sh"
}
run() { git -C "$T/r" add -A; out=$("$CHECK" "$T/r" 2>&1); rc=$?; }

tree
printf 'kind: Unit\nimage: a container image\nrequire: Person\n' >"$T/r/docs/a.md"
run; check "Units, containers and an approval's Person pass" "$rc" 0

for word in 'kind: SoftwareSystem' 'spec.containerRef' 'a DataStore' 'Relationships added later' \
  'kind: Container' 'a Brief' 'factory.thopus.io/container' '{{ .Container }}' 'a C4 model'; do
  tree; printf 'x\n%s\n' "$word" >"$T/r/docs/a.md"
  run
  check "\"$word\" fails" "$rc" 1
  check "and names the path and line" "$(grep -c '^docs/a.md:2: ' <<<"$out")" 1
done

tree docs/old/
mkdir -p "$T/r/docs/old" && printf 'a Relationship\n' >"$T/r/docs/old/h.md"
run; check "a match inside the list passes" "$rc" 0

tree docs/gone.md
run; check "a line naming no file with a match fails" "$rc" 1
check "and says to remove it" "$(grep -c 'docs/gone.md names no file' <<<"$out")" 1

exit $fail
