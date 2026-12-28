#!/usr/bin/env bash
# Tests for hack/release-to-test.sh (#896), in a shallow clone as a job has it,
# against a fake gh that answers the chart of the commit before from $T/base,
# and the releases and tags from $T/releases and $T/tags.
# Run: hack/release-to-test_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HACK="$(cd "$(dirname "$0")" && pwd)"
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin"
cat >"$T/bin/gh" <<'GH'
#!/usr/bin/env bash
case "$*" in
  *"repos/o/r/contents/dist/chart/Chart.yaml?ref=$(cat "$T/parent")") [ "$GH_FAIL" != chart ] && cat "$T/base" ;;
  "api repos/o/r/releases --paginate")
    [ "$GH_FAIL" != releases ] || exit 1
    echo look >>"$T/looks"
    # Release publishes it between two looks.
    if [ -e "$T/later" ] && [ "$(wc -l <"$T/looks")" -ge 3 ]; then cat "$T/later"; else cat "$T/releases"; fi ;;
  "api repos/o/r/tags --paginate") [ "$GH_FAIL" != tags ] && cat "$T/tags" ;;
  *) echo "gh: unexpected $*" >&2; exit 1 ;;
esac
GH
chmod +x "$T/bin/gh"
export T GH_FAIL=

names() { local key=$1; shift; printf '%s\n' "$@" | jq -Rn --arg k "$key" '[inputs | select(. != "") | {($k): .}]'; }
releases() { names tag_name "$@" >"$T/releases"; }
tags() { names name "$@" >"$T/tags"; }
g() { git -C "$T/src" -c user.name=t -c user.email=t@t -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
chart() { mkdir -p "$1/dist/chart" && printf 'apiVersion: v2\nversion: %s\n' "$2" >"$1/dist/chart/Chart.yaml"; }
# commit OLD NEW: main at chart OLD, and a merge into it of a branch with chart
# NEW, cloned at depth 1 as actions/checkout does.
commit() {
  rm -rf "$T/src" "$T/clone"
  git init -q -b main "$T/src"
  chart "$T/src" "$1" && g add -A && g commit -q -m main
  g rev-parse HEAD >"$T/parent"
  g checkout -q -b branch
  chart "$T/src" "$2" && echo change >"$T/src/file" && g add -A && g commit -q -m "a change"
  g checkout -q main && g merge -q --no-ff -m "Merge pull request #1 from o/branch" branch
  printf 'apiVersion: v2\nversion: %s\n' "$1" >"$T/base"
  git clone -q --depth 1 "file://$T/src" "$T/clone"
}
# ask EVENT: the script's output in $out, its exit code in $rc.
ask() {
  : >"$T/looks"
  : >"$T/summary"
  out=$(cd "$T/clone" && env -u REPO GITHUB_REPOSITORY=o/r GITHUB_EVENT_NAME="$1" GITHUB_STEP_SUMMARY="$T/summary" \
    WAIT_MINUTES="${WAIT_MINUTES:-1}" WAIT_SECONDS=0.01 PATH="$T/bin:$PATH" "$HACK/release-to-test.sh" 2>"$T/err")
  rc=$?
}

commit 1.1.0 1.2.0
releases v1.1.0 v1.0.0
tags v1.1.0 v1.0.0
ask pull_request
check "a bump's pull request: the newest published release instead (#896)" "$rc $out" "0 v1.1.0"
check "  the run's annotation says that the new one wasn't tested" \
  "$(grep -c '^::warning::NOT tested: the release v1.2.0, .* asks for v1.1.0, ' "$T/err")" 1
check "  and so does its summary" "$(grep -c '^NOT tested: the release v1.2.0, ' "$T/summary")" 1
for event in schedule workflow_dispatch workflow_call; do
  ask "$event"
  check "  on $event the release it names is asked for" "$rc $out" "0 "
done
tags v1.2.0 v1.1.0 v1.0.0
ask pull_request
check "a tag whose Release failed is asked for, so the checks fail" "$rc $out" "0 "
check "  with no word of another" "$(cat "$T/err" "$T/summary")" ""
releases v1.2.0 v1.1.0
ask pull_request
check "a bump whose release is published: asked for" "$rc $out" "0 "
releases
tags
ask pull_request
check "no release at all to test against: the one it names is asked for" "$rc $out" "0 "

releases v1.1.0
tags v1.1.0
for f in chart releases tags; do
  GH_FAIL=$f ask pull_request
  check "a failed lookup of the $f fails, and names no release" "$([ "$rc" != 0 ] && echo failed) $out" "failed "
done

# Any other pull request, whatever is published: nothing changes.
commit 1.2.0 1.2.0
releases v1.1.0
tags v1.1.0
ask pull_request
check "another pull request while main's release isn't published: asked for" "$rc $out$(cat "$T/err")" "0 "
commit 1.2.0 1.1.9
ask pull_request
check "a pull request that lowers the version is no bump" "$rc $out" "0 "

# main: the bump's merge waits, and asks for the new release.
commit 1.1.0 1.2.0
names tag_name v1.2.0 v1.1.0 >"$T/later"
ask push
check "main, at the bump's merge: waits for the release, then asks for it" "$rc $out" "0 "
check "  it looked until it was there" "$(wc -l <"$T/looks" | tr -d ' ')" 3
check "  and says so" "$(grep -c '^::notice::v1.2.0 is' "$T/err")" 2
rm "$T/later"
WAIT_MINUTES=0 ask push
check "main, a release that never comes is asked for, so the checks fail" "$rc $out" "0 "
check "  and says so" "$(grep -c "^::warning::v1.2.0 still isn't published" "$T/err")" 1
commit 1.2.0 1.2.0
ask push
check "main, any other commit: no wait" "$rc $out$(cat "$T/err" "$T/looks")" "0 "

# Both workflows ask it, and nothing else turns them to another release.
WF=$HACK/../.github/workflows
check "On GitHub asks it once, for its two jobs that need a release" \
  "$(grep -cF '$(hack/release-to-test.sh)' "$WF/on-github.yml") $(grep -c 'needs.which-release.outputs.instead }}' "$WF/on-github.yml")" "1 2"
check "Quickstart asks it, on a pull request alone" \
  "$(grep -B8 -F '$(hack/release-to-test.sh)' "$WF/quickstart.yml" | grep -c "if: github.event_name == 'pull_request'")" 1

exit $fail
