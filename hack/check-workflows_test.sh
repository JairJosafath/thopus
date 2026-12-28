#!/usr/bin/env bash
# Tests for hack/check-workflows.sh: the repository's workflows pass, and a job
# off vars.RUNS_ON, without runs-on, without timeout-minutes (#1655), or
# making a Kind cluster without the thopus-kind label fails, and so does a workflow on pushes to a branch
# without the concurrency group, or one that cancels the run in progress; and
# Lint and UI off pull requests or with other paths there, Lint without its
# test-hack job (#1101), and Tests off pull requests or off pushes to main
# (#1556) or without cancel-in-progress on pull requests fail. Every check
# but a release's is partial (#127): Lint or Tests asking for every step, on a
# shallow clone, without main's head before a push to compare with, grouped
# so that a push to main can lose its run or cancelling one, and Tests on a
# pushed tag fail, and so does a release.yml without a job that runs make
# check FORCE=1 or whose publishing job doesn't need it. The weekly full check of
# main (weekly-check.yml) may ask for every step too, and fails with a right, a
# secret, a trigger or a runner it doesn't have today (#886). So does a job on pull
# requests missing from .github/required-checks, a line there naming no job,
# or two checks with one name (#1380);
# and so does a release.yml that doesn't dispatch Verify Release for minors
# only (#1105); and so does a job on pull requests whose runs-on would let a
# fork's pull request run on a self-hosted runner, or a workflow on
# pull_request_target (#49).
# Tests leaving out hack/ without taking its Go packages back in fails (#281).
# A job on macos-latest passes off vars.RUNS_ON, unless it makes a Kind
# cluster (#54).
# Only scorecard.yml, running Scorecard and not on pull requests, may run on
# the literal ubuntu-latest (#51), and quickstart.yml, running
# hack/quickstart.sh (#610), recordings.yml, which holds nothing (#787), and
# on-github.yml, whose jobs only read (#369).
# Run: hack/check-workflows_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
CHECK=$(cd "$(dirname "$0")" && pwd)/check-workflows.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

"$CHECK"
check "the repository's workflows pass" "$?" 0

# wf NAME BODY: a workflow with BODY as its jobs, alone in a directory.
wf() { rm -rf "$T/wf" && mkdir "$T/wf" && printf 'name: x\non:\n  push:\n\njobs:\n%s\n' "$2" >"$T/wf/$1.yml"; }
timeout="    timeout-minutes: 10"
good="    runs-on: \${{ vars.RUNS_ON || 'ubuntu-latest' }}
$timeout"
kind="    runs-on: \${{ vars.RUNS_ON == 'self-hosted' && fromJSON('[\"self-hosted\", \"thopus-kind\"]') || vars.RUNS_ON || 'ubuntu-latest' }}
$timeout"

wf ok "  a:
$good
    steps:
      - run: make test
  b:
    uses: ./.github/workflows/other.yml"
"$CHECK" "$T/wf" 2>/dev/null
check "RUNS_ON and a reusable workflow pass" "$?" 0

wf hosted "  a:
$good
  b:
    runs-on: ubuntu-latest"
out=$("$CHECK" "$T/wf" 2>&1)
check "hosted runs-on fails" "$?" 1
check "hosted runs-on names the job" "$(grep -c 'job b runs on ubuntu-latest' <<<"$out")" 1

# #54: a job that must run on macOS runs on GitHub's hosted macOS runner, the
# one exception to vars.RUNS_ON, and makes no Kind cluster there.
wf mac "  a:
    runs-on: macos-latest
$timeout
    steps:
      - run: ./dev setup --lite"
"$CHECK" "$T/wf" 2>/dev/null
check "#54 macos-latest passes" "$?" 0
wf mackind "  a:
    runs-on: macos-latest
$timeout
    steps:
      - run: kind create cluster"
out=$("$CHECK" "$T/wf" 2>&1)
check "#54 a Kind cluster on macos-latest fails" "$?" 1
check "#54 a Kind cluster on macos-latest says why" "$(grep -c 'job a makes a Kind cluster on macos-latest' <<<"$out")" 1
wf notmac "  a:
    runs-on: macos-latest-or-anything && 'self-hosted'
$timeout"
"$CHECK" "$T/wf" 2>/dev/null
check "#54 an expression that only starts with macos- fails" "$?" 1

wf none "  a:
$timeout
    steps:
      - run: true"
"$CHECK" "$T/wf" 2>/dev/null
check "no runs-on fails" "$?" 1

# #1655: a hung Lint job without a timeout held main's concurrency group for
# hours, and GitHub would have let it run 6.
wf no-timeout "  a:
    runs-on: \${{ vars.RUNS_ON || 'ubuntu-latest' }}
    steps:
      - run: make lint"
out=$("$CHECK" "$T/wf" 2>&1)
check "no timeout-minutes fails (#1655)" "$?" 1
check "no timeout-minutes names the job" "$(grep -c 'job a has no timeout-minutes' <<<"$out")" 1

wf kind "  a:
$good
    steps:
      - run: kind create cluster --wait 120s"
out=$("$CHECK" "$T/wf" 2>&1)
check "Kind without the label fails" "$?" 1
check "Kind without the label says so" "$(grep -c 'job a makes a Kind cluster' <<<"$out")" 1

wf kind-ok "  a:
$kind
    steps:
      - run: kind create cluster --wait 120s"
"$CHECK" "$T/wf" 2>/dev/null
check "Kind with the label passes" "$?" 0

# pushwf NAME CONCURRENCY: a workflow on pushes to main with CONCURRENCY as its
# top-level lines, alone in a directory.
pushwf() { rm -rf "$T/wf" && mkdir "$T/wf" && printf 'name: x\non:\n  push:\n    branches: [main]\n  workflow_dispatch:\n\n%s\njobs:\n  a:\n%s\n' "$2" "$good" >"$T/wf/$1.yml"; }
group='  group: ${{ github.workflow }}-${{ github.ref }}'

pushwf grouped "concurrency:
$group
"
"$CHECK" "$T/wf" 2>/dev/null
check "push with the group passes" "$?" 0

pushwf inline "concurrency: '\${{ github.workflow }}-\${{ github.ref }}'
"
"$CHECK" "$T/wf" 2>/dev/null
check "push with the group inline passes" "$?" 0

pushwf ungrouped ""
out=$("$CHECK" "$T/wf" 2>&1)
check "push without the group fails" "$?" 1
check "push without the group says so" "$(grep -c 'without the concurrency group' <<<"$out")" 1

pushwf other "concurrency:
  group: ci
"
"$CHECK" "$T/wf" 2>/dev/null
check "push with another group fails" "$?" 1

pushwf cancel "concurrency:
$group
  cancel-in-progress: true
"
out=$("$CHECK" "$T/wf" 2>&1)
check "cancel-in-progress fails" "$?" 1
check "cancel-in-progress says so" "$(grep -c 'cancels the run in progress' <<<"$out")" 1

pushwf by-sha "concurrency:
  group: \${{ github.workflow }}-\${{ github.sha }}
"
"$CHECK" "$T/wf" 2>/dev/null
check "push with the group by commit passes" "$?" 0

# An issue event or a tag push needs no group: each must run.
rm -rf "$T/wf" && mkdir "$T/wf" && printf 'name: x\non:\n  issues:\n    types: [opened]\n  push:\n    tags: [v1]\n\njobs:\n  a:\n%s\n' "$good" >"$T/wf/x.yml"
"$CHECK" "$T/wf" 2>/dev/null
check "issues and tag pushes need no group" "$?" 0

# real NAME SED: the repository's Lint, UI, Tests, Vulnerabilities, Secrets
# and CodeQL workflows and its required checks, alone in a directory, NAME.yml (or
# required-checks for NAME list) edited with the sed script SED.
REPO=$(cd "$(dirname "$0")/.." && pwd)
real() {
  # The workflows the list names, so a new one needs no line here.
  rm -rf "$T/r" && mkdir -p "$T/r/wf" &&
    sed -n 's/^\([^# ]*\.yml\) .*/\1/p' "$REPO/.github/required-checks" | sort -u | while read -r f; do cp "$REPO/.github/workflows/$f" "$T/r/wf/"; done
  cp "$REPO"/.github/required-checks "$T/r/"
  local f="$T/r/wf/$1.yml"
  [ "$1" = list ] && f=$T/r/required-checks
  sed -i.bak "$2" "$f" && rm "$f.bak"
}

real lint ''
"$CHECK" "$T/r/wf" 2>/dev/null
check "Lint, UI, Tests, Vulnerabilities, Secrets and CodeQL as they are pass" "$?" 0
for c in 'test.yml Tests' 'lint.yml Lint' 'lint.yml Shell tests' 'ui.yml UI' 'codeql.yml CodeQL Go' \
  'codeql.yml CodeQL TypeScript'; do
  check "the required checks list $c" "$(grep -cx "$c" "$REPO/.github/required-checks")" 1
done

real lint '/^  pull_request:/,/^  workflow_dispatch:/{/^  workflow_dispatch:/!d;}'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint off pull requests fails" "$?" 1
check "Lint off pull requests says so" "$(grep -c "lint.yml: doesn't run on pull requests to main" <<<"$out")" 1

real ui '/^  pull_request:/,/^  workflow_dispatch:/s/branches: \[main\]/branches: [dev]/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "UI on pull requests to another branch fails" "$?" 1
check "UI on pull requests to another branch says so" "$(grep -c "ui.yml: doesn't run on pull requests to main" <<<"$out")" 1

real lint '/^  pull_request:/,/^  workflow_dispatch:/{/- hack\/\*\*/d;}'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint with fewer paths on pull requests fails" "$?" 1
check "Lint with fewer paths says so" "$(grep -c 'lint.yml: runs on pull requests with other paths' <<<"$out")" 1

real lint 's/run: make check CHECK_STEPS="test-hack .*/run: make help/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint without the shell tests' part of make check fails" "$?" 1
check "Lint without the shell tests says so" "$(grep -c 'lint.yml: has no test-hack job' <<<"$out")" 1

# #127: the shell tests' own inputs leave out the Go and docs trees, which
# four of them scan; without the scans a Go file with no license header
# passed the Shell tests job.
real lint 's/run: make check CHECK_STEPS="test-hack doc-links license-headers readers names"/run: make check CHECK_STEPS=test-hack/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint's shell tests without the scans fail (#127)" "$?" 1
check "Lint's shell tests without the scans say so" "$(grep -c 'lint.yml: has no test-hack job running make check CHECK_STEPS="test-hack doc-links license-headers readers names"' <<<"$out")" 1

# #148: the link check runs in Lint's Shell tests job, so Lint's paths, for
# pull requests and for pushes, take every Markdown file and docs/**.
real lint "/^  pull_request:/,/^  workflow_dispatch:/{/- '\\*\\*\\/\\*\\.md'/d;}"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint's pull requests without **/*.md fail (#148)" "$?" 1
check "Lint's pull requests without **/*.md say so (#148)" "$(grep -c "lint.yml: its pull_request paths lack '\*\*/\*.md'" <<<"$out")" 1
real lint "/^  push:/,/^  pull_request:/{/- 'docs\\/\\*\\*'/d;}"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint's push to main without docs/** fails (#148)" "$?" 1
check "Lint's push to main without docs/** says so (#148)" "$(grep -c "lint.yml: its push paths lack 'docs/\*\*'" <<<"$out")" 1

# #127: a test of the UI reads the CRDs.
real ui '/config\/crd\/bases/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "UI off the CRDs fails (#127)" "$?" 1
check "UI off the CRDs says so" "$(grep -c "ui.yml: doesn't run for a change to config/crd/bases" <<<"$out")" 1

# #685: and another the operator's Go code.
real ui '/internal\/engine/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "UI off the operator's code fails (#685)" "$?" 1
check "UI off the operator's code says so" "$(grep -c "ui.yml: doesn't run for a change to internal/engine" <<<"$out")" 1

real test '/^  pull_request:/,/^  workflow_dispatch:/{/^  workflow_dispatch:/!d;}'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests off pull requests fails" "$?" 1
check "Tests off pull requests says so" "$(grep -c "test.yml: doesn't run on pull requests to main" <<<"$out")" 1

# #1556: Tests off pushes to main left main untested until a tag.
real test '/^  push:/,/^  pull_request:/{/^    branches: \[main\]/d;}'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests off pushes to main fails (#1556)" "$?" 1
check "Tests off pushes to main says so" "$(grep -c "test.yml: doesn't run on pushes to main" <<<"$out")" 1

# #127: every check but a release's is partial, against main. A release's run
# of every step is Release's own job, so Tests leaves the tags alone (it ran
# every package on them, #1525).
real test "/^  push:/,/^  pull_request:/s/^    branches: \[main\]$/    branches: [main]\n    tags: ['v[0-9]+.[0-9]+.[0-9]+']/"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests on a pushed tag fails (#127)" "$?" 1
check "Tests on a pushed tag says so" "$(grep -c 'test.yml: runs on a pushed tag' <<<"$out")" 1

for w in test lint; do
  real $w 's/^  TEST_BASE: .*/&\n  TEST_ALL: "1"/'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml asking for every step fails (#127)" "$?" 1
  check "$w.yml asking for every step says so" "$(grep -c "$w.yml: asks for every step (TEST_ALL or FORCE)" <<<"$out")" 1

  real $w 's/run: make check CHECK_STEPS=\(.*\)$/run: make check FORCE=1 CHECK_STEPS=\1/'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml forcing its part of the check fails (#127)" "$(grep -c "$w.yml: asks for every step (TEST_ALL or FORCE)" <<<"$out")" 1

  # A push to main is compared with the head before it: on a shallow clone
  # there is no merge base, and without that head it is compared with itself.
  real $w '0,/^          fetch-depth: 0$/{/^          fetch-depth: 0$/d;}'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml on a shallow clone fails (#127)" "$?" 1
  check "$w.yml on a shallow clone says so" "$(grep -c "$w.yml: a job clones without fetch-depth: 0" <<<"$out")" 1

  real $w 's/github\.event\.before/github.sha/'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml without main's head before a push fails (#127)" "$?" 1
  check "$w.yml without main's head before a push says so" "$(grep -c "$w.yml: doesn't compare a push with main's head before it" <<<"$out")" 1

  # Each push to main needs its own run: grouped by ref, GitHub drops a
  # pending run for a newer push, and its change is then never checked.
  real $w 's/^  group: .*/  group: ${{ github.workflow }}-${{ github.ref }}/'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml grouped by ref fails (#127)" "$?" 1
  check "$w.yml grouped by ref says so" "$(grep -c "$w.yml: groups runs by" <<<"$out")" 1

  # Grouped by commit alone, a new push to a pull request replaces no run.
  real $w 's/^  group: .*/  group: ${{ github.workflow }}-${{ github.sha }}/'
  out=$("$CHECK" "$T/r/wf" 2>&1)
  check "$w.yml grouped by commit fails" "$?" 1
  check "$w.yml grouped by commit says so" "$(grep -c "$w.yml: groups runs by" <<<"$out")" 1
done

# Tests cancelled a superseded head of main while each run tested every
# package (#1556); a partial run that is cancelled leaves its change untested.
real test "s/^  cancel-in-progress: .*/  cancel-in-progress: \${{ github.event_name == 'pull_request' || github.ref == 'refs\/heads\/main' }}/"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests cancelling a run on main fails (#127)" "$?" 1
check "Tests cancelling a run on main says so" "$(grep -c 'test.yml: cancels the run in progress' <<<"$out")" 1

# #66: Tests left out all of ui/, where the Go tests read the fixtures the
# UI's tests share with them, so a pull request that changed a UI rule and
# the fixture's report ran no Go test.
real test '/^      - ui\/src\/model\/testdata\/\*\*$/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests without the fixtures under ui/ fails (#66)" "$?" 1
check "Tests without the fixtures under ui/ says so" "$(grep -c "test.yml: leaves out ui/\*\* without taking ui/src/model/testdata/\*\* back in after it" <<<"$out")" 1

# A later pattern wins: taken back in before the exclusion, they are left out.
real test "/^      - ui\/src\/model\/testdata\/\*\*$/d; s|^      - '!docs/\*\*'$|      - ui/src/model/testdata/**\n&|"
check "the edit takes the fixtures in before the exclusion, on pushes and pull requests" \
  "$(grep -A1 '^      - ui/src/model/testdata/\*\*$' "$T/r/wf/test.yml" | grep -c "^      - '!docs/\*\*'$")" 2
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests taking the fixtures in before leaving ui/ out fails (#66)" "$?" 1
check "Tests taking the fixtures in before leaving ui/ out says so" "$(grep -c "test.yml: leaves out ui/\*\* without taking" <<<"$out")" 1

# #281: Tests left out all of hack/, so a change to a Go package under it
# (hack/render, hack/runner-fence, ...) ran none of its tests on GitHub.
real test '/^      - hack\/\*\*\/\*\.go$/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests without the Go packages under hack/ fails (#281)" "$?" 1
check "Tests without the Go packages under hack/ says so" "$(grep -c "test.yml: leaves out hack/\*\* without taking hack/\*\*/\*.go back in after it" <<<"$out")" 1

# A later pattern wins: taken back in before the exclusion, they are left out.
real test "/^      - hack\/\*\*\/\*\.go$/d; s|^      - '!hack/\*\*'$|      - hack/**/*.go\n&|"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests taking hack/**/*.go in before leaving hack/ out fails (#281)" "$?" 1

# #867: a Go test beside an example of the docs reads the example.
real test '/^      - docs\/examples\/\*\*$/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests without the docs' examples fails (#867)" "$?" 1
check "Tests without the docs' examples says so" "$(grep -c "test.yml: leaves out docs/\*\* without taking docs/examples/\*\* back in after it" <<<"$out")" 1

# A later pattern wins: taken back in before the exclusion, they are left out.
real test "/^      - docs\/examples\/\*\*$/d; s|^      - '!docs/\*\*'$|      - docs/examples/**\n&|"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Tests taking the docs' examples in before leaving docs/ out fails (#867)" "$?" 1

real ui '/^  cancel-in-progress:/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "UI without cancel-in-progress fails" "$?" 1
check "UI without cancel-in-progress says so" "$(grep -c 'ui.yml: runs on pull requests without cancel-in-progress' <<<"$out")" 1

# Lint, not Tests: Tests alone may cancel a superseded head of main (#1556).
real lint 's/^  cancel-in-progress:.*/  cancel-in-progress: true/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Lint cancelling main's runs fails" "$?" 1
check "Lint cancelling main's runs says so" "$(grep -c 'lint.yml: cancels the run in progress' <<<"$out")" 1

real list '/^ui.yml UI$/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "a pull-request job missing from the list fails" "$?" 1
check "a pull-request job missing says so" "$(grep -c "ui.yml: job check (UI) runs on pull requests but isn't in" <<<"$out")" 1

real list '$a\
release.yml Build and publish'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "a listed check naming no pull-request job fails" "$?" 1
check "a listed check naming no job says so" "$(grep -c 'release.yml Build and publish is no job' <<<"$out")" 1

real ui 's/^    name: UI$/    name: Lint/'
sed -i 's/^ui.yml UI$/ui.yml Lint/' "$T/r/required-checks"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "two checks with one name fail" "$?" 1
check "two checks with one name say so" "$(grep -c 'two required checks are named Lint' <<<"$out")" 1

real lint '/^  test-hack:/,$s/^    name: .*//'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "a pull-request job without a name fails" "$?" 1
check "a pull-request job without a name says so" "$(grep -c 'job test-hack runs on pull requests without a name' <<<"$out")" 1

# #886: the weekly full check of main is the one workflow beside Release that
# may ask for every step, by its file's name and only as it is.
WEEKLY=$REPO/.github/workflows/weekly-check.yml
check "#886 the repository has a weekly run of every step" "$(grep -c '^        run: make check FORCE=1$' "$WEEKLY")" 1
# weekly CASE SED WANT: the weekly check changed by SED, alone in a directory, is
# refused, and one line says WANT.
weekly() {
  rm -rf "$T/wf" && mkdir "$T/wf"
  sed "$2" "$WEEKLY" >"$T/wf/weekly-check.yml"
  check "#886 $1: the edit changes the file" "$(cmp -s "$WEEKLY" "$T/wf/weekly-check.yml" && echo same)" ""
  out=$("$CHECK" "$T/wf" 2>&1)
  check "#886 $1: fails" "$?" 1
  check "#886 $1: says so" "$(grep -c "$3" <<<"$out")" 1
}
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$WEEKLY" "$T/wf/"
"$CHECK" "$T/wf"
check "#886 the weekly check passes" "$?" 0
sed 's/runs-on: ubuntu-latest/runs-on: ${{ vars.RUNS_ON || '"'ubuntu-latest'"' }}/' "$WEEKLY" >"$T/wf/weekly-check.yml"
mv "$T/wf/weekly-check.yml" "$T/wf/another.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "#886 the same under another name fails" "$?" 1
check "#886 the same under another name says so" "$(grep -c 'another.yml: asks for every step (TEST_ALL or FORCE)' <<<"$out")" 1
perm="it has a permission that isn't contents: read"
weekly "a write permission" 's/^      contents: read$/&\n      issues: write/' "$perm"
weekly "contents: write" 's/^      contents: read$/      contents: write/' "$perm"
weekly "a quoted write" 's/^      contents: read$/&\n      issues: "write"/' "$perm"
weekly "another read" 's/^      contents: read$/&\n      packages: read/' "$perm"
weekly "permissions on one line" 's/^    permissions:$/    permissions: {contents: write}/; /^      contents: read$/d' "$perm"
weekly "write-all" 's/^    permissions:$/    permissions: write-all/; /^      contents: read$/d' "$perm"
weekly "a job without permissions of its own" '/^    permissions:$/d; /^      contents: read$/d' "$perm"
weekly "rights for the whole workflow" 's/^permissions: {}$/permissions: write-all/' "$perm"
weekly "a secret" 's/^          TEST_TIMEOUT: 60m$/&\n          KEY: ${{ secrets.KEY }}/' "it names a secret"
weekly "a secret by its name in brackets" "s/^          TEST_TIMEOUT: 60m\$/&\\n          KEY: \${{ secrets['KEY'] }}/" "it names a secret"
on="it runs on something else than a schedule and workflow_dispatch"
weekly "a push" 's/^  workflow_dispatch:$/&\n  push:\n    tags: [v1]/' "$on"
weekly "a pull request" 's/^  workflow_dispatch:$/&\n  pull_request:\n    branches: [main]/' "$on"
weekly "a quoted push" 's/^  workflow_dispatch:$/&\n  "push":/' "$on"
weekly "triggers on one line" 's/^on:$/on: [push, schedule]/; /^  schedule:$/,/^  workflow_dispatch:$/d' "its top level holds more or less"
weekly "no manual run" '/^  workflow_dispatch:$/d' "$on"
where="a job of it runs elsewhere than on the literal ubuntu-latest"
weekly "a self-hosted runner" 's/^    runs-on: .*/    runs-on: self-hosted/' "$where"
weekly "self-hosted labels" 's/^    runs-on: .*/    runs-on: [self-hosted, linux]/' "$where"
weekly "vars.RUNS_ON" "s/^    runs-on: .*/    runs-on: \${{ vars.RUNS_ON || 'ubuntu-latest' }}/" "$where"
weekly "a second job on a device" "s/^jobs:\$/&\\n  a:\\n    runs-on: \${{ vars.RUNS_ON || 'ubuntu-latest' }}\\n    timeout-minutes: 5/" "$where"
weekly "a reusable workflow" 's/^jobs:$/&\n  a:\n    uses: .\/.github\/workflows\/other.yml/' "$where"
weekly "TEST_ALL beside it" 's/^          TEST_TIMEOUT: 60m$/&\n          TEST_ALL: "1"/' "in another way than one step's run: make check FORCE=1"
weekly "a part of the check" 's/make check FORCE=1$/& CHECK_STEPS=vet/' "in another way than one step's run: make check FORCE=1"
weekly "not every step" 's/make check FORCE=1$/make check/' "in another way than one step's run: make check FORCE=1"
weekly "no timeout" '/^    timeout-minutes:/d' "has no timeout-minutes"

# relwf PERMS IF [RM]: release.yml whose first job runs every step of make
# check (#127) and whose second, which needs it, grants PERMS, pushes the
# images and, under IF, dispatches Verify Release, then removes the images
# under RM (default if: always(), #1636).
relwf() {
  rm -rf "$T/wf" && mkdir "$T/wf"
  printf 'name: Release\non:\n  push:\n    tags: [v1]\n\njobs:\n  check:\n%s\n    steps:\n      - name: Every step\n        run: make check FORCE=1\n  release:\n    needs: check\n    permissions:\n%s\n%s\n    steps:\n      - run: true\n      - name: Push\n        run: docker push x\n      - name: Dispatch\n%s\n        run: gh workflow run verify-release.yml -f tag=x\n      - name: Remove\n%s\n        run: docker rmi -f x\n' \
    "$good" "$1" "$good" "$2" "${3:-        if: always()}" >"$T/wf/release.yml"
}
minor="        if: env.PUBLISH == 'true' && endsWith(github.ref_name, '.0')"

relwf "      actions: write
      contents: write" "$minor"
"$CHECK" "$T/wf" 2>/dev/null
check "release dispatching for minors passes" "$?" 0

# #127: a release is the one place every step runs, and nothing ships unless
# they pass.
check "the repository's Release runs every step first" \
  "$(grep -c '^        run: make check FORCE=1$' "$REPO/.github/workflows/release.yml")" 1
relwf "      actions: write" "$minor"
sed -i 's/run: make check FORCE=1/run: make check/' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release without a run of every step fails (#127)" "$?" 1
check "release without a run of every step says so" "$(grep -c 'release.yml: no job runs make check FORCE=1' <<<"$out")" 1
relwf "      actions: write" "$minor"
sed -i '/^    needs: check$/d' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release that publishes without waiting for it fails (#127)" "$?" 1
check "release that publishes without waiting says so" \
  "$(grep -c "release.yml: the job that pushes the images doesn't need the job that runs make check FORCE=1 (needs: check)" <<<"$out")" 1
relwf "      actions: write" "$minor"
sed -i 's/^    needs: check$/    needs: [other, check]/' "$T/wf/release.yml"
"$CHECK" "$T/wf" 2>/dev/null
check "release needing it among others passes" "$?" 0
# Release pushes through hack/push-release.sh, which runs docker push.
relwf "      actions: write" "$minor"
sed -i -e 's/run: docker push x/run: hack\/push-release.sh/' -e '/^    needs: check$/d' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release pushing with hack/push-release.sh without waiting fails too (#127)" \
  "$(grep -c "release.yml: the job that pushes the images doesn't need the job that runs make check FORCE=1" <<<"$out")" 1

relwf "      contents: write" "$minor"
out=$("$CHECK" "$T/wf" 2>&1)
check "release without actions: write fails" "$?" 1
check "release without actions: write says so" "$(grep -c 'no permission actions: write' <<<"$out")" 1

relwf "      actions: write" "        if: env.PUBLISH == 'true'"
out=$("$CHECK" "$T/wf" 2>&1)
check "release dispatching for patches fails" "$?" 1
check "release dispatching for patches says so" "$(grep -c "doesn't run only for a minor" <<<"$out")" 1

relwf "      actions: write" "        if: endsWith(github.ref_name, '.0')"
sed -i 's/gh workflow run verify-release.yml -f tag=x/true/' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release without the dispatch fails" "$?" 1
check "release without the dispatch says so" "$(grep -c 'no step dispatches verify-release.yml' <<<"$out")" 1

# #1636: the images a release built stayed on the device, 13 GB a release.
perms="      actions: write"
relwf "$perms" "$minor" "        if: success()"
out=$("$CHECK" "$T/wf" 2>&1)
check "release removing the images only on success fails (#1636)" "$?" 1
check "release removing the images only on success says so" "$(grep -c 'release.yml: no step under if: always() removes the images it built' <<<"$out")" 1

relwf "$perms" "$minor"
sed -i 's/docker rmi -f x/true/' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release without the removal fails (#1636)" "$?" 1
check "release without the removal says so" "$(grep -c 'release.yml: no step under if: always() removes the images it built' <<<"$out")" 1

relwf "$perms" "$minor"
printf 'name: Release\non:\n  push:\n    tags: [v1]\n\njobs:\n  release:\n    permissions:\n%s\n%s\n    steps:\n      - name: Remove\n        if: always()\n        run: docker rmi -f x\n      - name: Push\n        run: docker push x\n      - name: Dispatch\n%s\n        run: gh workflow run verify-release.yml -f tag=x\n' \
  "$perms" "$good" "$minor" >"$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release removing the images before the push fails (#1636)" "$?" 1
check "release removing the images before the push says so" "$(grep -c 'release.yml: the step that removes the images (docker rmi) comes before the one that pushes them' <<<"$out")" 1
sed -i 's/run: docker push x/run: hack\/push-release.sh/' "$T/wf/release.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "release removing the images before hack/push-release.sh fails (#1636)" \
  "$(grep -c 'release.yml: the step that removes the images (docker rmi) comes before the one that pushes them' <<<"$out")" 1

# verwf RM: verify-release.yml whose last step, under RM, removes the images.
verwf() {
  rm -rf "$T/wf" && mkdir "$T/wf"
  printf 'name: Verify Release\non:\n  workflow_dispatch:\n\njobs:\n  verify-release:\n%s\n    steps:\n      - run: docker pull x\n      - name: Remove\n%s\n        run: docker rmi -f x\n' \
    "$good" "$1" >"$T/wf/verify-release.yml"
}
verwf "        if: always()"
"$CHECK" "$T/wf" 2>/dev/null
check "verify-release removing the images always passes (#1636)" "$?" 0
verwf "        if: failure()"
out=$("$CHECK" "$T/wf" 2>&1)
check "verify-release removing the images only on failure fails (#1636)" "$?" 1
check "verify-release removing the images only on failure says so" "$(grep -c 'verify-release.yml: no step under if: always() removes the images it pulled' <<<"$out")" 1

# #49: once the repository is public anyone's fork opens pull requests, and
# with RUNS_ON=self-hosted its make targets and tests would run on the owner's
# devices. A fork's pull request gets the hosted runner whatever RUNS_ON says.
real ui "s/^    runs-on: .*/    runs-on: \${{ vars.RUNS_ON || 'ubuntu-latest' }}/"
out=$("$CHECK" "$T/r/wf" 2>&1)
check "a pull request job that a fork could run on a device fails (#49)" "$?" 1
check "it names the job and the rule (#49)" \
  "$(grep -c "ui.yml: job check runs on pull requests, so its runs-on must start \${{ github.event.pull_request.head.repo.fork && 'ubuntu-latest' ||" <<<"$out")" 1
for w in lint ui test vulncheck; do
  check "$w.yml sends a fork's pull request to the hosted runner (#49)" \
    "$(grep -c "^    runs-on: \${{ github.event.pull_request.head.repo.fork && 'ubuntu-latest' || vars.RUNS_ON || 'ubuntu-latest' }}$" "$REPO/.github/workflows/$w.yml")" \
    "$(grep -c '^    runs-on:' "$REPO/.github/workflows/$w.yml")"
done
real ui 's/^  pull_request:/  pull_request_target:/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "a workflow on pull_request_target fails (#49)" "$?" 1
check "it says why (#49)" "$(grep -c "ui.yml: runs on pull_request_target, which gives a fork's pull request the repository's token" <<<"$out")" 1

# #52: Secrets scans every pull request and push to main, from a full clone.
real secrets '/^  pull_request:/,/^  workflow_dispatch:/s/^    branches: \[main\]$/    branches: [main]\n    paths:\n      - "**\/*.go"/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Secrets with paths on pull requests fails (#52)" "$?" 1
check "it says a commit can reach main unscanned (#52)" "$(grep -c 'secrets.yml: .*reach main unscanned (#52)' <<<"$out")" 1
real secrets '/fetch-depth: 0/d'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Secrets on a shallow clone fails (#52)" "$?" 1
check "it says it scans one commit (#52)" "$(grep -c 'secrets.yml: .*scans one commit, not the history (#52)' <<<"$out")" 1
real secrets 's/run: make secrets-scan/run: make help/'
"$CHECK" "$T/r/wf" 2>/dev/null
check "Secrets without make secrets-scan fails (#52)" "$?" 1
# #395: the rename's ratchet reads every file, so it runs in Secrets, the
# one workflow every change starts.
real secrets 's/run: make names/run: make help/'
out=$("$CHECK" "$T/r/wf" 2>&1)
check "Secrets without make names fails (#395)" "$?" 1
check "it says why (#395)" "$(grep -c 'secrets.yml: doesn.t run make names, .*(#395)' <<<"$out")" 1

# #51: Scorecard publishes only from a GitHub-hosted runner, so scorecard.yml's
# job may run on the literal ubuntu-latest; no other workflow's may, and
# scorecard.yml may not on pull requests or without Scorecard's action.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/scorecard.yml" "$T/wf/"
"$CHECK" "$T/wf" 2>/dev/null
check "scorecard.yml on the hosted runner passes (#51)" "$?" 0
check "scorecard.yml's job runs on the literal ubuntu-latest (#51)" \
  "$(grep -c '^    runs-on: ubuntu-latest$' "$REPO/.github/workflows/scorecard.yml")" 1
cp "$T/wf/scorecard.yml" "$T/wf/other.yml" && rm "$T/wf/scorecard.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "another workflow on the hosted runner fails (#51)" "$?" 1
check "it names the job (#51)" "$(grep -c 'other.yml: job analysis runs on ubuntu-latest' <<<"$out")" 1
rm -rf "$T/wf" && mkdir "$T/wf"
sed '/uses: ossf\/scorecard-action@/d' "$REPO/.github/workflows/scorecard.yml" >"$T/wf/scorecard.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "scorecard.yml on the hosted runner without Scorecard fails (#51)" "$?" 1
sed 's/^  workflow_dispatch:/  pull_request:\n    branches: [main]\n  workflow_dispatch:/' "$REPO/.github/workflows/scorecard.yml" >"$T/wf/scorecard.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "scorecard.yml on pull requests on the hosted runner fails (#51)" "$(grep -c 'scorecard.yml: job analysis runs on ubuntu-latest' <<<"$out")" 1

# #610: quickstart.yml times hack/quickstart.sh on GitHub's hosted runner, so
# its job runs on the literal ubuntu-latest, on pull requests too; another
# workflow may not, nor quickstart.yml without the script.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/quickstart.yml" "$T/wf/"
printf 'quickstart.yml Quickstart\n' >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "quickstart.yml on the hosted runner passes (#610)" "$?" 0
check "quickstart.yml's job runs on the literal ubuntu-latest (#610)" \
  "$(grep -c '^    runs-on: ubuntu-latest$' "$REPO/.github/workflows/quickstart.yml")" 1
cp "$T/wf/quickstart.yml" "$T/wf/other.yml" && rm "$T/wf/quickstart.yml"
printf 'other.yml Quickstart\n' >"$T/required-checks"
out=$("$CHECK" "$T/wf" 2>&1)
check "another workflow on the hosted runner fails (#610)" "$(grep -c 'other.yml: job quickstart runs on ubuntu-latest' <<<"$out")" 1
rm -rf "$T/wf" && mkdir "$T/wf"
printf 'quickstart.yml Quickstart\n' >"$T/required-checks"
sed 's|PATH=$path hack/quickstart.sh|make help|' "$REPO/.github/workflows/quickstart.yml" >"$T/wf/quickstart.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "quickstart.yml on the hosted runner without the script fails (#610)" "$(grep -c 'quickstart.yml: job quickstart runs on ubuntu-latest' <<<"$out")" 1

# #601: real-model.yml runs a model on GitHub's hosted runner's CPUs, never on
# a device's; another workflow may not, nor real-model.yml without the script.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/real-model.yml" "$T/wf/"
printf 'real-model.yml Real model\n' >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "real-model.yml on the hosted runner passes (#601)" "$?" 0
cp "$T/wf/real-model.yml" "$T/wf/other.yml" && rm "$T/wf/real-model.yml"
printf 'other.yml Real model\n' >"$T/required-checks"
out=$("$CHECK" "$T/wf" 2>&1)
check "another workflow on the hosted runner fails (#601)" "$(grep -c 'other.yml: job real-model runs on ubuntu-latest' <<<"$out")" 1
rm -rf "$T/wf" && mkdir "$T/wf"
printf 'real-model.yml Real model\n' >"$T/required-checks"
sed 's|hack/real-model.sh 2>&1|make help 2>\&1|' "$REPO/.github/workflows/real-model.yml" >"$T/wf/real-model.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "real-model.yml on the hosted runner without the script fails (#601)" "$(grep -c 'real-model.yml: job real-model runs on ubuntu-latest' <<<"$out")" 1
rm -f "$T/required-checks"

# #816: shared-templates.yml runs strangers' templates on GitHub's hosted
# runner, never on a device, and only while it holds nothing.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/shared-templates.yml" "$T/wf/"
printf 'shared-templates.yml Shared templates\n' >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "shared-templates.yml on the hosted runner passes (#816)" "$?" 0
for edit in 's|contents: read|contents: write|' 's|BASE: .*|BASE: ${{ secrets.X }}|' 's|BASE: .*|BASE: ${{ github.token }}|' \
  's|go run ./shared-templates|make help|'; do
  sed "$edit" "$REPO/.github/workflows/shared-templates.yml" >"$T/wf/shared-templates.yml"
  out=$("$CHECK" "$T/wf" 2>&1)
  check "shared-templates.yml after $edit fails (#816)" \
    "$(grep -c 'shared-templates.yml: job shared-templates runs on ubuntu-latest' <<<"$out")" 1
done
rm -f "$T/required-checks"

# #361: a job named by its matrix is a check per row, each on the list.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/cluster-checks.yml" "$T/wf/"
grep '^cluster-checks.yml ' "$REPO/.github/required-checks" >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "cluster-checks.yml with each of its rows on the list passes (#361)" "$?" 0
sed -i.bak '/Upgrade and roll back/d' "$T/required-checks"
out=$("$CHECK" "$T/wf" 2>&1)
check "a row that isn't on the list fails (#361)" "$(grep -c "job cluster-checks (Upgrade and roll back) runs on pull requests but isn't in" <<<"$out")" 1
rm -f "$T/required-checks" "$T/required-checks.bak"
# #787: recordings.yml runs agent CLIs that act without asking, so on GitHub's
# hosted runner and never on a device, and only while it holds nothing.
# recordings NAME SED: it, edited, as NAME.yml alone in a directory; into $out.
recordings() {
  rm -rf "$T/wf" && mkdir "$T/wf" && sed "$2" "$REPO/.github/workflows/recordings.yml" >"$T/wf/$1.yml"
  : >"$T/required-checks" # it runs on demand, so it gates nothing
  out=$("$CHECK" "$T/wf" 2>&1)
}
recordings recordings ''
check "recordings.yml on the hosted runner passes (#787)" "$out" ""
off='job recordings runs on ubuntu-latest'
recordings other ''
check "another workflow with its job fails (#787)" "$(grep -c "$off" <<<"$out")" 1
recordings recordings 's/contents: read/contents: write/'
check "recordings.yml that may write fails (#787)" "$(grep -c "$off" <<<"$out")" 1
recordings recordings 's/^      contents: read/&\n      actions: read/'
check "recordings.yml with one more permission fails (#787)" "$(grep -c "$off" <<<"$out")" 1
recordings recordings 's/^          LIMIT: .*/          A_KEY: ${{ secrets.A_KEY }}/'
check "recordings.yml with a secret fails (#787)" "$(grep -c "$off" <<<"$out")" 1
recordings recordings 's/^    runs-on: .*/    runs-on: self-hosted/'
check "recordings.yml on a device fails (#787)" "$(grep -c 'job recordings runs on self-hosted' <<<"$out")" 1
rm -f "$T/required-checks"

# #369: gitlab.yml gives a GitLab Runner the machine's Docker, so its jobs run
# on the literal ubuntu-latest; another workflow may not, nor gitlab.yml
# without a GitLab of its own.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/gitlab.yml" "$T/wf/"
printf 'gitlab.yml GitLab\ngitlab.yml GitLab on a cluster\n' >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "gitlab.yml on the hosted runner passes (#369)" "$?" 0
sed 's|hack/gitlab-local.sh start|make help|' "$REPO/.github/workflows/gitlab.yml" >"$T/wf/gitlab.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "gitlab.yml on the hosted runner without its GitLab fails (#369)" "$(grep -c 'gitlab.yml: job .* runs on ubuntu-latest' <<<"$out")" 2
cp "$REPO/.github/workflows/gitlab.yml" "$T/wf/other.yml" && rm "$T/wf/gitlab.yml"
printf 'other.yml GitLab\nother.yml GitLab on a cluster\n' >"$T/required-checks"
out=$("$CHECK" "$T/wf" 2>&1)
check "another workflow with that GitLab on the hosted runner fails (#369)" "$(grep -c 'other.yml: job .* runs on ubuntu-latest' <<<"$out")" 2

# #369: on-github.yml shows what GitHub's hosted runner makes of a rendered
# workflow, so its jobs run on the literal ubuntu-latest, and none may write.
# One required check stands in for the matrix's rows.
ongithub() {
  rm -rf "$T/wf" && mkdir "$T/wf" && printf '%s On GitHub\n' "$1" >"$T/required-checks"
  sed "$2" "$REPO/.github/workflows/on-github.yml" >"$T/wf/$1"
  out=$("$CHECK" "$T/wf" 2>&1)
}
ongithub on-github.yml ''
check "on-github.yml on the hosted runner, behind its one required check, passes (#369)" "$out" ""
ongithub other.yml ''
check "another workflow like it fails (#369)" "$(grep -c 'other.yml: job check runs on ubuntu-latest' <<<"$out")" 1
ongithub on-github.yml 's/^      contents: read$/      contents: write/'
check "on-github.yml with a job that may write fails (#369)" "$(grep -c 'job check runs on ubuntu-latest' <<<"$out")" 1
ongithub on-github.yml 's/needs: \[answers, render, check, /needs: [answers, render, /'
check "a job the required check doesn't need must be listed (#369)" \
  "$(grep -c "isn't in" <<<"$out") $(grep -c 'job check .*isn.t in' <<<"$out")" "1 1"
ongithub on-github.yml '/^    if: \${{ always() }}$/d'
check "a required check that a failed job skips stands in for none (#369)" "$(grep -c "isn't in" <<<"$out")" 7
ongithub on-github.yml 's/join(needs/join(steps/'
check "a required check that reads no result stands in for none (#369)" "$(grep -c "isn't in" <<<"$out")" 7
rm -f "$T/required-checks"

# #780: Release builds the arm64 images on GitHub's hosted arm64 runner, in a
# job that may only read; no other job or workflow names one beside
# vars.RUNS_ON.
imageswf() {
  relwf "      actions: write" "$minor"
  printf '  %s:\n    permissions:\n%s\n    runs-on: %s\n    timeout-minutes: 10\n    steps:\n      - run: true\n' "$1" "$2" "$3" >>"$T/wf/release.yml"
}
arm="\${{ matrix.arch == 'arm64' && 'ubuntu-24.04-arm' || vars.RUNS_ON || 'ubuntu-latest' }}"
imageswf images "      contents: read" "$arm"
"$CHECK" "$T/wf" 2>/dev/null
check "#780 release's images job on the arm64 runner passes" "$?" 0
imageswf other "      contents: read" "$arm"
out=$("$CHECK" "$T/wf" 2>&1)
check "#780 another job of release.yml on it fails" "$(grep -c 'job other runs on .* only release.yml.s images job' <<<"$out")" 1
imageswf images "      contents: read
      packages: write" "$arm"
out=$("$CHECK" "$T/wf" 2>&1)
check "#780 the images job with a permission to publish fails" "$(grep -c 'job images runs on' <<<"$out")" 1
imageswf images "      contents: read" "\${{ vars.RUNS_ON || 'ubuntu-22.04-arm' }}"
out=$("$CHECK" "$T/wf" 2>&1)
check "#780 the images job on another arm64 runner fails" "$(grep -c 'job images runs on' <<<"$out")" 1
imageswf images "      contents: read" "$arm" && mv "$T/wf/release.yml" "$T/wf/other.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "#780 another workflow's images job on it fails" "$(grep -c 'other.yml: job images runs on' <<<"$out")" 1

# #361: machines.yml runs the machine sitting on GitHub's WSL and arm64
# machines, which no device is; no other workflow or machine may.
rm -rf "$T/wf" && mkdir "$T/wf" && cp "$REPO/.github/workflows/machines.yml" "$T/wf/"
grep '^machines.yml ' "$REPO/.github/required-checks" >"$T/required-checks"
"$CHECK" "$T/wf" 2>/dev/null
check "machines.yml on GitHub's WSL and arm64 passes (#361)" "$?" 0
sed 's/runs-on: windows-2025/runs-on: ubuntu-latest/' "$REPO/.github/workflows/machines.yml" >"$T/wf/machines.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "machines.yml on another machine fails (#361)" "$(grep -c 'machines.yml: job wsl runs on ubuntu-latest' <<<"$out")" 1
sed 's/hack\/manual.sh run machine/make help/' "$REPO/.github/workflows/machines.yml" >"$T/wf/machines.yml"
out=$("$CHECK" "$T/wf" 2>&1)
check "machines.yml without the sitting fails (#361)" "$(grep -c 'machines.yml: job arm64 runs on ubuntu-24.04-arm' <<<"$out")" 1
rm "$T/wf/machines.yml" && cp "$REPO/.github/workflows/machines.yml" "$T/wf/other.yml"
sed 's/^machines.yml/other.yml/' "$REPO/.github/required-checks" | grep '^other.yml ' >"$T/required-checks"
out=$("$CHECK" "$T/wf" 2>&1)
check "another workflow on arm64 fails (#361)" "$(grep -c 'other.yml: job arm64 runs on ubuntu-24.04-arm' <<<"$out")" 1
rm -f "$T/required-checks"

# Scorecard Pinned-Dependencies (alerts 34, 35, 46): an action by tag, or a
# download piped into a shell, fails; an action by SHA and a local one pass.
sha=3d3c42e5aac5ba805825da76410c181273ba90b1
wf pinned "  a:
$good
    steps:
      - uses: actions/checkout@$sha # v7.0.1
      - uses: github/codeql-action/init@$sha
      - uses: ./.github/actions/local
      - run: curl -fsSL -o helm.tgz https://get.helm.sh/helm.tgz"
"$CHECK" "$T/wf" 2>/dev/null
check "actions by SHA and a local action pass" "$?" 0
wf tagged "  a:
$good
    steps:
      - uses: actions/checkout@v7"
out=$("$CHECK" "$T/wf" 2>&1)
check "an action by tag fails" "$?" 1
check "an action by tag names its line" "$(grep -c 'tagged.yml:10: an action not pinned to a commit SHA' <<<"$out")" 1
wf shortsha "  a:
$good
    steps:
      - uses: actions/checkout@3d3c42e"
"$CHECK" "$T/wf" 2>/dev/null
check "an action by a short SHA fails" "$?" 1
for pipe in "| bash" "| sh" "| sudo bash" "|bash -s -- -v 1"; do
  wf piped "  a:
$good
    steps:
      - run: curl -fsSL https://example.com/get $pipe"
  out=$("$CHECK" "$T/wf" 2>&1)
  check "a download piped into a shell ($pipe) fails" "$(grep -c 'pipes a download into a shell' <<<"$out")" 1
done

exit $fail
