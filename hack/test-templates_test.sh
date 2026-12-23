#!/usr/bin/env bash
# Tests for hack/test-templates.sh: every combo renders into a directory no
# other combo used, so two combos that name the same container (python job on
# kubernetes and aws scheduled job are both nightly-report) don't render one
# over the other's leftovers. A fake go stands in for hack/render and fails
# when its -out directory already exists; a fake make passes; nothing is
# fetched or built.
# Run: hack/test-templates_test.sh
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin"
cat > "$T/bin/go" <<'FAKE'
#!/usr/bin/env bash
# go run ./hack/render -out DIR ...: logs DIR, fails when it already exists.
while [ $# -gt 0 ]; do
	if [ "$1" = -out ]; then out=$2; fi
	if [ "$1" = -path ]; then path=$2; fi
	shift
done
if [ -n "${path:-}" ]; then
	echo "$out/$path" >> "$SHARED"
	mkdir -p "$out/$path" && echo leftover > "$out/$path/file"
	exit
fi
echo "$out" >> "$RENDERS"
if [ -e "$out" ]; then echo "render: $out already exists" >&2; exit 1; fi
mkdir -p "$out" && echo leftover > "$out/file"
FAKE
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/bin/make"
chmod +x "$T/bin/go" "$T/bin/make"

export RENDERS=$T/renders SHARED=$T/shared
: > "$SHARED"
: > "$RENDERS"
out=$(PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true "$HERE/test-templates.sh" 2>&1)

combos=$(grep '^=== ' <<<"$out" | grep -vc '^=== shared ')
check "every combo renders" "$(wc -l < "$RENDERS")" "$combos"
check "each combo renders into a directory of its own" "$(sort -u "$RENDERS" | wc -l)" "$combos"
check "no combo fails its render" "$(grep -c 'failed: render$' <<<"$out")" "0"
check "the shared rows render each combo into a folder (#659)" "$(sort -u "$SHARED" | wc -l)" "$(wc -l < "$SHARED")"
check "the shared rows put two Units in one repository" "$(grep -c '/shared/shop-\(tool\|helper\)$' "$SHARED")" "2"
check "two combos share nightly-report" "$(grep -c '/nightly-report$' "$RENDERS")" "2"

if [ $fail -ne 0 ]; then
	echo "$out" | tail -40
fi
exit $fail
