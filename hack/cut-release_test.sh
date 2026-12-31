#!/usr/bin/env bash
# Tests for hack/cut-release.sh, against a fake gh that answers from files in
# $T and notes what it is asked to change, and a main of three commits; and for
# the two workflows that call it: Cut a release (cut-release.yml) and what
# Release (release.yml) does when it is started on a tag and not pushed one.
# Run: hack/cut-release_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HACK=$(cd "$(dirname "$0")" && pwd)
CUT=$HACK/cut-release.sh
WF=$HACK/../.github/workflows
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
# says WHAT TEXT: the last run's stderr has TEXT.
says() { check "$1" "$(grep -cF -- "$2" "$T/err")" 1; }

# The fake gh. FAIL is a part of a call that fails; a run of a workflow is in
# $T/runs/<file> as "sha status conclusion", newest first.
mkdir -p "$T/bin"
cat >"$T/bin/gh" <<'GH'
#!/usr/bin/env bash
[ -z "$FAIL" ] || [[ $* != *"$FAIL"* ]] || exit 1
filter=.
for ((i = 1; i < $#; i++)); do
  [ "${!i}" != --jq ] || { n=$((i + 1)); filter=${!n}; }
done
case "$*" in
  "api repos/o/r/releases?per_page=100 --paginate") cat "$T/releases" ;;
  "api repos/o/r/git/matching-refs/tags/"*) cat "$T/tags" ;;
  "api repos/o/r/commits/tags/"*) jq -r '.[0].object | {sha}' "$T/tags" | jq -r "$filter" ;;
  "api repos/o/r/actions/workflows/release.yml/runs?branch=v1.2.0&per_page=1 "*) jq -r "$filter" "$T/release-runs" ;;
  "api repos/o/r/actions/workflows/"*"/runs?branch=main&event=push&per_page=50 "*)
    file=${2#repos/o/r/actions/workflows/} file=${file%%/*}
    cat "$T/runs/$file" 2>/dev/null | jq -Rn --arg f "$file" '{workflow_runs: [inputs | split(" ")
      | {head_sha: .[0], status: .[1], conclusion: (if .[2] == "-" then null else .[2] end), html_url: ("https://x/" + $f)}]}' |
      jq -r "$filter" ;;
  "api -X POST repos/o/r/git/refs "* | "workflow run "*) echo "$*" >>"$T/did" ;;
  *) echo "gh: unexpected $*" >&2; exit 1 ;;
esac
GH
chmod +x "$T/bin/gh"
export T FAIL=

# Main: a, then b, then c, which names 1.2.0.
R=$T/repo
mkdir -p "$R/dist/chart" "$R/docs" "$R/.github/workflows"
echo 'version: 1.2.0' >"$R/dist/chart/Chart.yaml"
printf 'The commands use the release `1.2.0`.\nVERSION=1.2.0\n' >"$R/docs/getting-started.md"
touch "$R/.github/workflows/"{secrets,test,on-github,verify-release}.yml
git() { command git -C "$R" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
git init --quiet
git add -A
git commit --quiet -m a && a=$(git rev-parse HEAD)
git commit --quiet --allow-empty -m b && b=$(git rev-parse HEAD)
git commit --quiet --allow-empty -m c && c=$(git rev-parse HEAD)
git checkout --quiet --detach "$c"
git commit --quiet --allow-empty -m later && later=$(git rev-parse HEAD)
git checkout --quiet --detach "$c"

# fresh: no release or tag of 1.2.0, and a green main whose last push missed the
# Tests' paths. On GitHub is red: it waits for this release.
fresh() {
  rm -rf "$T/runs" "$T/did"
  mkdir "$T/runs"
  : >"$T/did"
  echo '[{"tag_name": "v1.1.0", "draft": false}]' >"$T/releases"
  echo '[]' >"$T/tags"
  echo '{"workflow_runs": []}' >"$T/release-runs"
  echo "$c completed success" >"$T/runs/secrets.yml"
  printf '%s\n' "$b completed success" "$a completed failure" >"$T/runs/test.yml"
  echo "$c completed failure" >"$T/runs/on-github.yml"
}
tag_on() { printf '[{"ref": "refs/tags/v1.2.0", "object": {"sha": "%s"}}]\n' "$1" >"$T/tags"; }
release_ran() { printf '{"workflow_runs": [{"html_url": "https://x/release", "status": "completed", "conclusion": "%s"}]}\n' "$1" >"$T/release-runs"; }
# cut ARG...: the script's output in $out, its exit code in $rc, its stderr in $T/err.
cut_() {
  out=$(env -u REPO -u GITHUB_STEP_SUMMARY ROOT="$R" GITHUB_REPOSITORY=o/r PATH="$T/bin:$PATH" "$CUT" "$@" 2>"$T/err")
  rc=$?
}
did() { cat "$T/did"; }

# Who presses, and where.
# pressed REF ACTOR TRIGGERING
pressed() {
  GITHUB_REF=$1 GITHUB_ACTOR=$2 GITHUB_TRIGGERING_ACTOR=$3 GITHUB_REPOSITORY_OWNER=own cut_ pressed
}
pressed refs/heads/main own own
check "pressed: the owner on main" $rc 0
pressed refs/heads/other own own
check "pressed: another branch is refused" $rc 1
says "  and named" "not from refs/heads/other"
pressed refs/tags/main own own
check "pressed: a tag named main is refused" $rc 1
pressed refs/heads/main other other
check "pressed: someone else is refused" $rc 1
says "  and named" "not other"
pressed refs/heads/main own other
check "pressed: someone else's re-run of the owner's is refused" $rc 1
pressed refs/heads/main other own
check "pressed: the owner's re-run of someone else's is refused" $rc 1
pressed refs/heads/main 'github-actions[bot]' 'github-actions[bot]'
check "pressed: a workflow is refused" $rc 1
GITHUB_REF=refs/heads/main GITHUB_ACTOR='' GITHUB_TRIGGERING_ACTOR='' GITHUB_REPOSITORY_OWNER='' cut_ pressed
check "pressed: no names at all is refused" $rc 1

# check: what it lets through.
fresh
cut_ check 1.2.0
check "check: a new version on a green main passes, On GitHub red" $rc 0
check "  it says what to tag" "$out" "tag=v1.2.0
sha=$c
make=true"
check "  and changes nothing" "$(did)" ""
cut_ check v1.2.0
check "check: the version with its v passes too" $rc 0
# shellcheck disable=SC2016 # not to be expanded is the point
for typed in 1.2.1 v1.1.0; do
  cut_ check "$typed"
  check "check: $typed, which main doesn't name, is refused" "$rc$out" 1
done
says "  with what main names" "Chart.yaml says version 1.2.0, not 1.1.0"
# shellcheck disable=SC2016
for typed in '' 1.2 main '1.2.0;x' '$(x)' $'1.2.0\nmake=true'; do
  cut_ check "$typed"
  check "check: [${typed//$'\n'/ }] is no version" "$rc$out" 1
done

# A release and its lookups.
fresh
echo '[{"tag_name": "v1.2.0", "draft": false}]' >"$T/releases"
cut_ check 1.2.0
check "check: a version that is released is refused" "$rc$out" 1
says "  and says so" "v1.2.0 is released already"
fresh
for part in releases matching-refs secrets.yml test.yml; do
  FAIL=$part
  cut_ check 1.2.0
  check "check: a failed lookup ($part) is refused" "$rc$out" 1
done
FAIL=
echo '{"message": "down"}' >"$T/releases"
cut_ check 1.2.0
check "check: an answer that is no list is refused" "$rc$out" 1

# Main's checks.
# red NAME FILE TEXT RUN...: with these runs of FILE, check refuses and says TEXT.
red() {
  local name=$1 file=$2 text=$3
  shift 3
  fresh
  printf '%s\n' "$@" >"$T/runs/$file"
  cut_ check 1.2.0
  check "check: $name is refused" "$rc$out" 1
  says "  and says so" "$text"
}
red "a red check on the commit" test.yml "test.yml ended in failure: https://x/test.yml" "$c completed failure" "$b completed success"
red "a red check of the push before, which this one didn't run again" test.yml "test.yml ended in failure" "$b completed failure"
red "a cancelled check" test.yml "test.yml ended in cancelled" "$c completed cancelled"
red "a check that still runs" test.yml "test.yml hasn't finished" "$c in_progress -"
red "a commit whose checks haven't started" secrets.yml "secrets.yml hasn't run for $c" "$b completed success"
red "a commit with no run of Secrets at all" secrets.yml "secrets.yml hasn't run for $c"
fresh
printf '%s\n' "$later completed failure" "$b completed success" >"$T/runs/test.yml"
cut_ check 1.2.0
check "check: a later push's red run doesn't count" $rc 0
red "a workflow whose runs are all later" test.yml "test.yml has no run up to $c" "$later completed success"

# A press that stopped halfway: the tag is there, and Release never ran.
fresh
tag_on "$c"
cut_ check 1.2.0
check "check: goes on with a tag Release never ran for" "$out" "tag=v1.2.0
sha=$c
make=false"
fresh
tag_on "$b"
echo "$b completed success" >"$T/runs/secrets.yml"
cut_ check 1.2.0
check "check: goes on with it where it is, once main has moved" "$out" "tag=v1.2.0
sha=$b
make=false"
fresh
tag_on "$later"
cut_ check 1.2.0
check "check: a tag off this main is refused" "$rc$out" 1
for ended in failure success; do
  fresh
  tag_on "$c"
  release_ran $ended
  cut_ check 1.2.0
  check "check: a tag whose Release ended in $ended is refused" "$rc$out" 1
  says "  with its run and the next step" "https://x/release ($ended). If it failed by chance, re-run its failed jobs"
done
FAIL=release.yml
fresh
tag_on "$c"
cut_ check 1.2.0
check "check: a failed lookup of Release's runs is refused" "$rc$out" 1
FAIL=

# tag.
fresh
cut_ tag v1.2.0 "$c"
check "tag: makes it on the commit" "$rc $(did)" "0 api -X POST repos/o/r/git/refs -f ref=refs/tags/v1.2.0 -f sha=$c"
fresh
tag_on "$c"
cut_ tag v1.2.0 "$c"
check "tag: one that is there on the commit is left" "$rc$(did)" 0
tag_on "$b"
cut_ tag v1.2.0 "$c"
check "tag: one on another commit is refused, and not moved" "$rc$(did)" 1
fresh
FAIL=POST
cut_ tag v1.2.0 "$c"
check "tag: one GitHub refuses fails" $rc 1
FAIL=
cut_ tag main "$c"
check "tag: a name that is no version is refused" "$rc$(did)" 2
check "no call moves or deletes a ref" "$(grep -cE 'PATCH|DELETE|force|git push' "$CUT")" 0

# start.
fresh
cut_ start v1.2.0
check "start: starts Release on the tag" "$rc $(did)" "0 workflow run release.yml --repo o/r --ref v1.2.0"
fresh
release_ran failure
cut_ start v1.2.0
check "start: not when Release ran for it" "$rc$(did)" 0
fresh
echo '[{"tag_name": "v1.2.0", "draft": false}]' >"$T/releases"
cut_ start v1.2.0
check "start: not when it is released" "$rc$(did)" 1
fresh
FAIL="workflow run"
cut_ start v1.2.0
check "start: a Release that doesn't start fails" $rc 1
says "  and says to press again" "Press again"
FAIL=

# started REF NAME ACTOR TRIGGERING: Release's question.
started() {
  GITHUB_REF=$1 GITHUB_REF_NAME=$2 GITHUB_ACTOR=$3 GITHUB_TRIGGERING_ACTOR=$4 GITHUB_REPOSITORY_OWNER=own cut_ started
}
bot='github-actions[bot]'
fresh
started refs/tags/v1.2.0 v1.2.0 "$bot" "$bot"
check "started: by Cut a release, on a tag" $rc 0
started refs/tags/v1.2.0 v1.2.0 "$bot" own
check "started: re-run by the owner" $rc 0
started refs/tags/v1.2.0 v1.2.0 own own
check "started: by the owner" $rc 0
started refs/tags/v1.2.0 v1.2.0 other other
check "started: by someone else is refused" $rc 1
started refs/tags/v1.2.0 v1.2.0 "$bot" other
check "started: re-run by someone else is refused" $rc 1
started refs/heads/main main own own
check "started: on main is refused" $rc 1
started refs/heads/v1.2.0 v1.2.0 own own
check "started: on a branch named as a tag is refused" $rc 1
started refs/tags/webshop/v1.2.0 webshop/v1.2.0 own own
check "started: on a template's tag is refused" $rc 1
echo '[{"tag_name": "v1.2.0", "draft": false}]' >"$T/releases"
started refs/tags/v1.2.0 v1.2.0 "$bot" "$bot"
check "started: on a tag that is released is refused" $rc 1

for args in "" "check" "tag v1.2.0" "start 1.2.0" "nothing"; do
  # shellcheck disable=SC2086 # the words are the arguments
  cut_ $args
  check "[$args] is a usage error" $rc 2
done

# The workflows. job FILE JOB: the lines of a job, without its comments.
job() { awk -v j="  $2:" '/^  [a-z-]+:$/ { on = $0 == j } /^[^ ]/ { on = 0 } on && !/^ *#/' "$WF/$1"; }
# perms FILE JOB: what the job may do, on one line.
perms() { job "$1" "$2" | awk '/^    [^ ]/ { p = /^    permissions:$/; next } p' | tr -s ' \n' ' ' | sed 's/^ //;s/ $//'; }
triggers() { awk '/^[^ #]/ { on = $0 == "on:" } on && /^  [a-z_]+:/ { print $1 }' "$WF/$1" | tr '\n' ' '; }
button=$(grep -v '^ *#' "$WF/cut-release.yml")
check "the button starts by hand alone" "$(triggers cut-release.yml)" "workflow_dispatch: "
check "  has three jobs" "$(awk '/^jobs:/ { on = 1 } on && /^  [a-z-]+:$/ { print $1 }' "$WF/cut-release.yml" | tr '\n' ' ')" "check: tag: start: "
check "  and names no secret" "$(grep -ci 'secrets' <<<"$button")" 0
check "  grants nothing to the whole workflow" "$(grep -c '^permissions: {}$' <<<"$button")" 1
check "  Check only reads" "$(perms cut-release.yml check)" "contents: read actions: read"
check "  Tag may write contents alone" "$(perms cut-release.yml tag)" "contents: write"
check "  Start may write actions alone" "$(perms cut-release.yml start)" "contents: read actions: write"
owner="    if: github.ref == 'refs/heads/main' && github.actor == github.repository_owner && github.triggering_actor == github.repository_owner"
for j in tag start; do
  check "  $j asks who pressed it itself, for a re-run" "$(job cut-release.yml $j | grep -cxF "$owner")" 1
done
check "  Check asks before anything else" "$(job cut-release.yml check | grep 'run: ' | head -1)" "        run: hack/cut-release.sh pressed"
check "  Tag waits for Check" "$(job cut-release.yml tag | grep -c '^    needs: check$')" 1
check "  Start waits for both" "$(job cut-release.yml start | grep -c '^    needs: \[check, tag\]$')" 1
check "  the typed version is only ever a variable" "$(grep -F 'inputs.' <<<"$button")" '          VERSION: ${{ inputs.version }}'
# An expression in a script is code; each one here sits on a key's line.
check "  no expression in a script" "$(grep -F '${{' <<<"$button" | grep -cvE '^ +[A-Za-z_-]+: \$\{\{ [^}]* \}\}$')" 0
check "  no clone keeps the token" "$(grep -c 'uses: actions/checkout@' <<<"$button")" "$(grep -c 'persist-credentials: false' <<<"$button")"

release=$(grep -v '^ *#' "$WF/release.yml")
check "Release starts for a pushed tag, and by a start" "$(triggers release.yml)" "push: workflow_dispatch: "
check "  a pushed vX.Y.Z, as before" "$(grep -c "^    tags: \['v\[0-9\]+.\[0-9\]+.\[0-9\]+'\]$" <<<"$release")" 1
check "  asks who started it, on what, before the full check" \
  "$(job release.yml check | grep 'run: ' | head -1)" "        run: hack/cut-release.sh started"
check "  only when it was started" "$(job release.yml check | grep -c "^        if: github.event_name == 'workflow_dispatch'$")" 1
check "  publishes for a tag, however it began" "$(grep '^      PUBLISH: ' <<<"$release")" "      PUBLISH: \${{ startsWith(github.ref, 'refs/tags/v') }}"
check "  nothing else in it asks how it began, but Docs" "$(grep -c 'github.event_name' <<<"$release")" 2
check "  signs as the workflow on the tag" "$(grep -c '^          IDENTITY: .*/release.yml@${{ github.ref }}$' <<<"$release")" 1
check "  still verifies the tag" "$(grep -c -- '--verify-tag$' <<<"$release")" 1
# docs.yml publishes after a Release that a push started, so a started one asks it.
check "Docs publishes after a pushed Release" "$(grep -c "github.event.workflow_run.event == 'push'" "$WF/docs.yml")" 1
check "  and a started Release starts it" "$(job release.yml docs | grep -cE "^    if: github.event_name == 'workflow_dispatch'$|gh workflow run docs.yml .*--ref main$")" 2
check "  with that right alone, after everything" "$(perms release.yml docs) $(job release.yml docs | grep needs:)" "actions: write     needs: [release, provenance]"

exit $fail
