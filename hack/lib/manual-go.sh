# shellcheck shell=bash
# For a manual sitting (hack/manual/*.sh) whose checks are Go tests: the
# repository's own adapter calls the real host (internal/adapters/sitting).
# A sitting sources it by its own path:  . "${BASH_SOURCE[0]%/*}/../lib/manual-go.sh"

# go_tool: Go is on PATH, or how to get it.
go_tool() { tool go "run ./dev setup --lite once, then ./dev run hack/manual.sh ... in place of hack/manual.sh"; }

# go_sitting ADAPTER TEST: runs TEST of internal/adapters/ADAPTER, and passes
# only when it ran and passed: go test is content with a test that skipped or
# isn't there. Give it what the test reads, a secret too, in front of the call:
# THOPUS_SITTING_ROOM=x go_sitting slack TestSittingUpdate
go_sitting() {
  local out rc=0
  note "$2 of internal/adapters/$1, which may take some minutes"
  out=$(cd "$ROOT" && go test -count=1 -v -timeout 10m -run "^$2\$" "./internal/adapters/$1/" 2>&1) || rc=$?
  printf '%s\n' "$out" | grep -v '^=== ' || true
  GO_KEPT=$(printf '%s\n' "$out" | sed -n 's/^.*: KEEP //p')
  case $rc$out in
    0*"--- PASS: $2 "*) pass "the adapter's $2" ;;
    0*) fail "$2 did not run" ;;
    *) fail "the adapter's $2: the lines above say what is wrong" ;;
  esac
}
# go_kept NAME: what the last test kept by that name.
go_kept() { printf '%s\n' "$GO_KEPT" | sed -n "s/^$1=//p" | tail -n 1; }
