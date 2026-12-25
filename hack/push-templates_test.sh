#!/usr/bin/env bash
# Tests for hack/seed/push-templates.sh (#779) on bare repositories in a
# temporary directory: one tag <name>/<version> per template with its files
# alone, the same commit on every host, a second run changes nothing, a new
# version joins the old one, and a tag is never moved.
# Run: hack/push-templates_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
PUSH="$(cd "$(dirname "$0")" && pwd)/seed/push-templates.sh"
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
unset GIT_TOKEN GIT_USERNAME

mkdir -p "$T/templates/go-cli/bin" "$T/templates/small"
printf 'go-cli v1.4.0\nsmall v1.3.0\n' >"$T/templates/versions.txt"
echo '*.log' >"$T/templates/go-cli/.gitignore"
echo kept >"$T/templates/go-cli/kept.log"
echo run >"$T/templates/go-cli/bin/run"
chmod 755 "$T/templates/go-cli/bin/run"
echo size >"$T/templates/small/size.yaml"
git init -q --bare "$T/a.git"
git init -q --bare "$T/b.git"
push() { TEMPLATES_DIR="$T/templates" "$PUSH" "$1" 2>&1; }
refs() { git ls-remote "$1"; }

out=$(push "$T/a.git"); check "the first push works" "$?" 0
check "it says how many" "$(grep -c 'pushed 2 tags, 0 were there' <<<"$out")" 1
check "tags only, <name>/<version>" "$(refs "$T/a.git" | cut -f2 | tr '\n' ' ')" "refs/tags/go-cli/v1.4.0 refs/tags/small/v1.3.0 "
check "a tag holds its template's files alone, an ignored one too, with their modes" \
  "$(git -C "$T/a.git" ls-tree -r go-cli/v1.4.0 | awk '{ printf "%s %s;", $1, $4 }')" \
  "100644 .gitignore;100755 bin/run;100644 kept.log;"

sleep 1
push "$T/b.git" >/dev/null
check "another host gets the same commits" "$(refs "$T/b.git")" "$(refs "$T/a.git")"

before=$(refs "$T/a.git")
out=$(push "$T/a.git"); check "a second run works" "$?" 0
check "and pushes nothing" "$(grep -c 'pushed 0 tags, 2 were there' <<<"$out")" 1
check "and changes nothing" "$(refs "$T/a.git")" "$before"

echo changed >"$T/templates/small/size.yaml"
out=$(push "$T/a.git"); check "a change without a new version doesn't fail" "$?" 0
check "it warns" "$(grep -c 'WARNING: .*small/v1.3.0' <<<"$out")" 1
check "and the tag stays" "$(refs "$T/a.git")" "$before"

printf 'go-cli v1.4.0\nsmall v1.3.1\n' >"$T/templates/versions.txt"
push "$T/a.git" >/dev/null
check "a new version joins the old one" "$(refs "$T/a.git" | cut -f2 | tr '\n' ' ')" \
  "refs/tags/go-cli/v1.4.0 refs/tags/small/v1.3.0 refs/tags/small/v1.3.1 "

echo 'gone v1.0.0' >>"$T/templates/versions.txt"
out=$(push "$T/a.git"); check "a template without a folder fails" "$?" 1
check "and says which" "$(grep -c 'versions.txt lists gone' <<<"$out")" 1
out=$(push "$T/none.git"); check "no repository fails" "$?" 1
check "and says to make it" "$(grep -c 'make the repository first' <<<"$out")" 1

# The token goes to git by the environment: never in an argument or the output.
token=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
mkdir "$T/bin"
printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >>%q\nprintf "%%s\\n" "${GIT_CONFIG_VALUE_0:-}" >>%q\nexit 1\n' "$T/args" "$T/header" >"$T/bin/git"
chmod +x "$T/bin/git"
out=$(PATH="$T/bin:$PATH" GIT_USERNAME=ada GIT_TOKEN=$token TEMPLATES_DIR="$T/templates" "$PUSH" https://git.example.com/a/b 2>&1)
check "the token reaches git as a header" "$(head -n1 "$T/header")" \
  "Authorization: Basic $(printf 'ada:%s' "$token" | base64 | tr -d '\n')"
check "and shows nowhere" "$(cat "$T/args" - <<<"$out" | grep -c "$token")" 0

exit "$fail"
