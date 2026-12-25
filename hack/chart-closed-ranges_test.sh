#!/usr/bin/env bash
# Tests of the chart's thopus.closedRanges helper
# (dist/chart/templates/_helpers.tpl): closedRanges only ever adds to the four
# ranges that are always closed, and it takes exactly the entries the
# operator's --closed-range takes (internal/model/fence.go, ClosedRanges; its
# TestClosedRanges756 table is mirrored here), so a value the chart renders is
# one the manager starts with (#756).
# Run: hack/chart-closed-ranges_test.sh (needs bin/helm: make install-helm)
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(dirname "$(cd "$(dirname "$0")" && pwd)")
HELM=${HELM:-$ROOT/bin/helm}
FOUR='"10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","169.254.0.0/16"'
fail=0
if ! [ -x "$HELM" ]; then
	echo "FAIL no helm at $HELM; run make install-helm"
	exit 1
fi
# render YAML: the chart with closedRanges set to the YAML value; its output
# and errors in $T/out.
render() {
	printf '%s\n' "$1" >"$T/values.yaml"
	"$HELM" template thopus "$ROOT/dist/chart" --namespace thopus-system \
		--set 'gitea.projects={apps}' -f "$T/values.yaml" >"$T/out" 2>&1
}
# closes WHAT YAML MORE [FLAG...]: the CI fence keeps the four ranges and then
# MORE out, and the manager gets one --closed-range per FLAG.
closes() {
	local what=$1 yaml=$2 more=$3
	shift 3
	if ! render "$yaml"; then
		echo "FAIL $what: refused:"
		grep -o 'closedRanges.*' "$T/out" | head -1
		fail=1
	elif ! grep -qF "except: [$FOUR$more]" "$T/out"; then
		echo "FAIL $what: the CI fence has: $(grep 'except:' "$T/out")"
		fail=1
	elif [ "$(sed -n 's/^ *- "\{0,1\}--closed-range=\([^"]*\)"\{0,1\}$/\1/p' "$T/out")" != "$(printf '%s\n' "$@")" ]; then
		echo "FAIL $what: the manager has: $(grep -e '--closed-range' "$T/out")"
		fail=1
	else echo "ok   $what"; fi
}
# refuses WHAT ENTRY: the render fails, and its message names the entry and
# holds WHAT.
refuses() {
	if render "closedRanges: [\"$2\"]"; then
		echo "FAIL refuses $2: rendered"
		fail=1
	elif ! grep -qF -- "closedRanges entry \"$2\": $1" "$T/out"; then
		echo "FAIL refuses $2: not for $1:"
		grep -o 'closedRanges.*' "$T/out" | head -1
		fail=1
	else echo "ok   refuses $2"; fi
}

closes "the default" "" ',"100.64.0.0/10"' 100.64.0.0/10
closes "an empty list" "closedRanges: []" "" ""
closes "null, or a release from before the value" "closedRanges: null" "" ""
closes "two ranges" "closedRanges: [100.96.0.0/11, 198.18.0.0/15]" ',"100.96.0.0/11","198.18.0.0/15"' \
	100.96.0.0/11 198.18.0.0/15
for entry in 240.0.0.0/4 192.0.0.0/24 100.64.0.10/32 10.1.0.0/16; do
	closes "$entry" "closedRanges: [$entry]" ",\"$entry\"" "$entry"
done

for entry in "" 100.64.0.0 100.64.0/10 100.064.0.0/10 100.64.0.0/33 100.64.0.0/010 fd00::/8 ::ffff:100.64.0.0/106; do
	refuses "not an IPv4 address block" "$entry"
done
refuses "the block starts at another address" 100.64.1.0/10
for entry in 8.8.8.0/24 100.0.0.0/8 0.0.0.0/0 10.0.0.0/7; do
	refuses "reaches public addresses" "$entry"
done
if render "closedRanges: 100.64.0.0/10"; then
	echo "FAIL refuses a value that is no list: rendered"
	fail=1
else echo "ok   refuses a value that is no list"; fi

exit $fail
