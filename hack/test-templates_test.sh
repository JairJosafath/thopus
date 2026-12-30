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
	# #660: the guides are the Unit's, in its folder; the root's name none.
	guides=$out/$path
	[ -z "${ROOT_GUIDES:-}" ] || guides=$out
	mkdir -p "$guides/docs/agents"
	echo "Each Unit's guides are in its folder." > "$out/AGENTS.md"
	echo "This is \`$path\`." > "$guides/AGENTS.md"
	touch "$guides/docs/agents/implementer.md" "$guides/docs/agents/reviewer.md"
	exit
fi
echo "$out" >> "$RENDERS"
if [ -e "$out" ]; then echo "render: $out already exists" >&2; exit 1; fi
mkdir -p "$out/src" && echo leftover > "$out/file"
# What check_mistakes plants its mistakes in.
echo "score += 1" > "$out/src/game.gd"
echo "game.step(delta)" > "$out/src/main.gd"
[ -z "${GODOT_ROW:-}" ] || { echo dist/ > "$out/.gitignore"; touch "$out/src/game.gd.uid" "$out/src/main.gd.uid"; }
FAKE
# make check fails with a planted mistake, but for the one PASSES names. It
# leaves mypy's cache, unless NO_MYPY_CACHE is set.
cat > "$T/bin/make" <<'FAKE'
#!/usr/bin/env bash
[ -n "${NO_MYPY_CACHE:-}" ] || mkdir -p .mypy_cache
[ -z "${MISTAKE:-}" ] || [ "$MISTAKE" = "${PASSES:-}" ]
FAKE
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

# #673: what CI runs. Every Framework is rendered at a root and in a folder.
rows() { grep '^=== ' <<<"$1" | sort; }
frameworks=$(grep -o 'Framework=[a-z0-9-]*' "$HERE/test-templates.sh" | grep -v '=$' | sort -u)
: > "$RENDERS"
: > "$SHARED"
short=$(PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true ROWS=frameworks JOBS=3 "$HERE/test-templates.sh" 2>&1)
check "ROWS=frameworks renders each Framework once at a root" \
	"$(rows "$short" | grep -v '^=== shared ' | grep -o 'Framework=[a-z0-9-]*' | sort)" "$frameworks"
shared=$(rows "$short" | sed -n 's/^=== shared [^(]*(\(.*\))$/\1/p' | tr '|' '\n' | sort -u)
check "and every one in a folder too" \
	"$(while read -r c; do grep -F "\"$c|" "$HERE/test-templates.sh" | grep -o 'Framework=[a-z0-9-]*'; done <<<"$shared" | sort -u)" "$frameworks"
seeded=$(awk '/- kind: Framework$/ { getline; print "Framework=" $2 }' "$HERE/../dist/chart/values.yaml" |
	grep -v '=go-kubebuilder$' | sort)
check "the chart seeds no other, but the operator's (make test-templates-operator)" "$seeded" "$frameworks"
: > "$RENDERS"
: > "$SHARED"
many=$(PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true JOBS=3 "$HERE/test-templates.sh" 2>&1)
check "JOBS=3 runs the same rows" "$(rows "$many")" "$(rows "$out")"
PASSES="a misspelled call" COMBO="godot game" PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true \
	"$HERE/test-templates.sh" >"$T/red" 2>&1
check "a make check that passes a misspelled call fails it (#815)" "$?" 1
check "naming the mistake" "$(grep -c 'godot game: make check with a misspelled call$' "$T/red")" 1
# #967: the check workflow alone turns mypy's cache off.
python() {
	COMBO="python job on kubernetes" PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true "$HERE/test-templates.sh" >"$T/mypy" 2>&1
}
python
check "a make check that keeps mypy's cache passes (#967)" "$?" 0
NO_MYPY_CACHE=1 python
check "one that keeps none fails it (#967)" "$?" 1
check "naming the cache" "$(grep -c "python job on kubernetes: mypy's cache after make check$" "$T/mypy")" 1
# #896: Godot writes a .uid file beside each script that has none, and the
# script check_mistakes plants has none. A make that does so too, and packs
# the site: the row passes, and leaves nothing of the planted script. DIRTIES
# is a file its make dist changes, as a template's fault would.
cat > "$T/bin/make" <<'FAKE'
#!/usr/bin/env bash
[ -z "${MISTAKE:-}" ] || exit 1
for f in src/*.gd; do [ -e "$f.uid" ] || echo "uid://new" > "$f.uid"; done
[ "$1" = dist ] || exit 0
mkdir -p dist && echo site > dist/star-catcher-0.1.0.tar.gz
[ -z "${DIRTIES:-}" ] || echo changed >> "$DIRTIES"
FAKE
godot() {
	GODOT_ROW=1 COMBO="godot game" PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true "$HERE/test-templates.sh" >"$T/godot" 2>&1
}
godot
check "the godot game passes though Godot writes a .uid file beside the planted script (#896)" "$?" 0
for f in src/game.gd src/game.gd.uid src/new.gd src/unused.gd.uid; do
	DIRTIES=$f godot
	check "a make dist that changes $f still fails it (#896)" "$?" 1
	check "  naming the file" "$(grep -c "^ *[M?]* $f\$" "$T/godot")" 1
done
ROOT_GUIDES=1 PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true ROWS=frameworks JOBS=3 \
	"$HERE/test-templates.sh" >"$T/red" 2>&1
check "one Unit's guides at the root of a shared repository fail it (#660)" "$?" 1
check "in each shared row" "$(grep -c "^  shared .*: the root's AGENTS.md" "$T/red")" "$(rows "$short" | grep -c '^=== shared ')"
printf '#!/usr/bin/env bash\nexit 1\n' > "$T/bin/make"
PATH="$T/bin:$PATH" KUSTOMIZE=true GOLANGCI_LINT=/bin/true ROWS=frameworks JOBS=3 "$HERE/test-templates.sh" >"$T/red" 2>&1
check "a failing make check fails it" "$?" 1
check "naming each combo" "$(grep -c '^  .*: make check' "$T/red")" "$(rows "$short" | wc -l | tr -d ' ')"

if [ $fail -ne 0 ]; then
	echo "$out" | tail -40
fi
exit $fail
