#!/usr/bin/env bash
# Checks that every job of the GitHub workflows can run on the self-hosted
# runners (hack/gh-runner, docs/dev/devices.md): its runs-on uses vars.RUNS_ON,
# and a job that makes a Kind cluster (kind create cluster, the e2e target)
# asks for the label thopus-kind, which only runner 1 of a device carries,
# so a device runs one of them at a time. A job of a workflow that runs on
# pull requests starts its runs-on with github.event.pull_request.head.repo.fork
# && 'ubuntu-latest' ||, so a fork's pull request runs on GitHub's hosted
# runner and never on a device (#49), and no workflow runs on
# pull_request_target. A workflow that runs on pushes to a
# branch carries the concurrency group ${{ github.workflow }}-${{ github.ref }}
# (one pending run per branch; GitHub drops the superseded pending runs),
# ${{ github.workflow }}-${{ github.sha }} (one run per commit) or
# ${{ github.workflow }}-${{ github.event_name == 'pull_request' && github.ref
# || github.sha }} (one per pull request, one per commit elsewhere), without
# cancel-in-progress on a branch, so a running job on main finishes. The pull
# requests (#1380): a workflow that runs on pull requests to main does so with
# the same paths as on pushes, and carries cancel-in-progress
# ${{ github.event_name == 'pull_request' }}, so a new push to a pull request
# replaces its run and main's runs still finish. Lint (lint.yml), UI (ui.yml)
# and Tests (test.yml) run on pull requests to main, and Lint has a test-hack
# job running the shell tests' part of make check, with the four scans of
# the whole repository the shell tests make (the Markdown's links, the Go
# files' license headers, the readers table, the rename's ratchet), each of
# which runs by itself when the shell tests don't. UI runs for a change to
# the CRDs too, which a test of its reads. Secrets (secrets.yml) runs
# make secrets-scan from a full clone on every pull request and push to main,
# without paths (#52), and make names, the rename's ratchet, which reads
# every file and so must run whatever a change touches (#395). Tests must run on pushes to main, since yolo mode
# merges a pull request unchecked and main's run is what shows a red main
# (#1556). Tests leaves ui/ out of its paths and takes ui/src/model/testdata/
# back in after it: the Go tests read the fixtures there, which the UI's
# tests share with them (#66). Tests leaves hack/ out and takes
# hack/**/*.go back in after it: only it runs the hack packages' Go tests (#281).
# Tests leaves docs/ out and takes docs/examples/** back in after it, for the
# Go tests beside the examples (#867).
# Every check is partial, against main, and only a release runs every step
# (#127). So Lint and Tests clone the whole history (fetch-depth: 0, or there
# is no merge base and everything runs), name what a run is compared with
# (TEST_BASE: main's head before a push, github.event.before), and carry the
# third group above: a push to main is compared with the head before it, so
# each push needs its own run, and one GitHub dropped or cancelled for a
# newer push would leave its change unchecked until a release. No workflow
# but Release asks for every step (TEST_ALL, FORCE): a workflow that did would
# spend half an hour and more on each change, and main's checks and a pull
# request's would no longer say the same. The one exception is the weekly full
# check of main (weekly-check.yml, #886), by that name and only while it runs on
# a schedule or by hand, on the literal ubuntu-latest, with no permission but
# contents: read and no secret: it shows what the partial checks missed before
# release day, and no change waits for it. Tests no longer runs
# on a pushed tag: Release (release.yml) has a job that runs make check
# FORCE=1, and the job that pushes the images needs it, so nothing ships
# unless every step passed (it replaces the tag's run of Tests, #1522, #1525).
# Every job of a workflow that runs on pull requests is listed, by its
# workflow file and its name:, in .github/required-checks (the checks
# hack/lib/github.sh land waits for), the names are distinct, and every line
# there names such a job. Release (release.yml) has a step that
# dispatches verify-release.yml for a minor tag only, `if:`
# endsWith(github.ref_name, '.0'), in a job granted actions: write (#1105).
# A self-hosted runner builds and pulls on the device's Docker, whose disk
# never shrinks (#1636): Release has a step under if: always() that removes
# the images (docker rmi), after the step that pushes them, and Verify
# Release (verify-release.yml) has one too, so the images go whatever the
# steps before did. Release's Images job builds each image on a machine of its
# platform (#780): it is the only job whose vars.RUNS_ON may stand beside an
# arm64 label, GitHub's hosted ubuntu-24.04-arm for the matrix's arm64, since no
# device is one; it holds no permission but contents: read, so nothing a build
# runs on a machine that isn't the owner's can publish.
# Every job that runs on a runner (not one that calls a
# reusable workflow, uses:) sets timeout-minutes, a few times its normal
# duration: without one GitHub lets a hung job run 6 hours, and a hung Lint
# job on main held its concurrency group, so every later run on main waited
# behind it and nothing said whether main was green (#1655). The one
# exception to vars.RUNS_ON is a job that must run on macOS (runs-on:
# macos-latest, or another macos- label): it runs on GitHub's hosted runner,
# which no device stands in for, and makes no Kind cluster (#54).
# Another is Scorecard's job (scorecard.yml), which publishes its
# result only from a GitHub-hosted runner, named literally (#51). Another is
# the Quickstart's job (quickstart.yml), which times hack/quickstart.sh on
# GitHub's hosted runner, named literally, since the number README states is
# that runner's; it runs no code a device would (#610). So do the jobs of
# Machines (machines.yml) that run the quickstart on windows-2025 and
# ubuntu-24.04-arm, named literally, since they are there to show what an
# amd64 Linux device can't (#361). So does the Recordings'
# job (recordings.yml), whose agent CLIs act without asking, on a small
# model: never on a device. It may only read, and names no secret (#787).
# So do GitLab's jobs
# (gitlab.yml): they give a GitLab Runner the machine's Docker and privileged
# jobs, which no device may give, and one makes a Kind cluster there (#369).
# So does Real model's job
# (real-model.yml): a model on the CPUs takes a whole machine for a while (#601).
# So do On GitHub's jobs (on-github.yml), which show what GitHub's hosted runner
# makes of a rendered workflow, and may do nothing but read (#369). A workflow whose jobs come from a
# matrix lists one job in .github/required-checks that needs every other,
# runs if: always() and reads each one's result, in place of them all.
# Prints each job or workflow that doesn't and exits 1.
# hack/check-workflows_test.sh runs it in make check.
#
#   hack/check-workflows.sh [DIR]   the workflows in DIR (default .github/workflows),
#                                   the list in DIR/../required-checks
set -euo pipefail

# shellcheck disable=SC2016 # the expressions are GitHub's, not the shell's
BY_REF='${{ github.workflow }}-${{ github.ref }}' BY_SHA='${{ github.workflow }}-${{ github.sha }}'
# shellcheck disable=SC2016
ON_PR='${{ github.event_name == '"'pull_request'"' }}'
# One group per pull request and one per commit elsewhere: what a workflow
# carries whose run on main is compared with the head before the push (#127).
# shellcheck disable=SC2016
BY_PR_OR_SHA='${{ github.workflow }}-${{ github.event_name == '"'pull_request'"' && github.ref || github.sha }}'

# trigger FILE EVENT: the EVENT trigger of the workflow FILE, one line per
# setting: "branches <list>", "tags <list>" and "path <pattern>" for each
# path, or "none" when the workflow has no such trigger.
trigger() {
  awk -v ev="$2" '
    /^[^ #]/ { top = $0; sub(/:.*/, "", top); inev = 0; next }
    top == "on" && $0 ~ "^  " ev ":" { inev = 1; found = 1; inpaths = 0; next }
    top == "on" && /^  [^ ]/ { inev = 0 }
    inev && /^    [^ ]/ { inpaths = 0 }
    inev && /^    branches:/ { b = $0; sub(/^    branches:[[:space:]]*/, "", b); print "branches " b }
    inev && /^    tags:/ { t = $0; sub(/^    tags:[[:space:]]*/, "", t); print "tags " t }
    inev && /^    paths:/ { inpaths = 1; next }
    inev && inpaths && /^      - / { p = $0; sub(/^      - /, "", p); print "path " p }
    END { if (!found) print "none" }
  ' "$1"
}

# What the runs-on of a job that runs on pull requests starts with: a pull
# request from a fork gets GitHub's hosted runner whatever vars.RUNS_ON says,
# so nobody's fork runs code on the owner's devices (#49).
FORK_HOSTED="github.event.pull_request.head.repo.fork && 'ubuntu-latest' ||"

# scorecard_hosted FILE RUNS_ON PR: whether the job is Scorecard's one
# exception to vars.RUNS_ON (#51). Scorecard's API takes a published result
# only from a job on a GitHub-hosted runner, so scorecard.yml's job runs on the
# literal ubuntu-latest. It holds only for scorecard.yml, only for a workflow
# that runs ossf/scorecard-action, and never on pull requests, so no other
# job leaves the devices and no fork's code runs on its runner.
scorecard_hosted() {
  [ "${1##*/}" = scorecard.yml ] && [ "$2" = ubuntu-latest ] && [ "$3" = none ] &&
    grep -q '^        uses: ossf/scorecard-action@' "$1"
}

# quickstart_hosted FILE RUNS_ON: whether the job is the Quickstart's
# exception to vars.RUNS_ON (#610): quickstart.yml's job runs
# hack/quickstart.sh on the literal ubuntu-latest, a fork's pull request's
# too, so it never runs on a device.
quickstart_hosted() {
  [ "${1##*/}" = quickstart.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^          PATH=$path hack/quickstart.sh 2>&1 | tee ' "$1"
}

# recordings_hosted FILE RUNS_ON: whether the job is the Recordings' exception to
# vars.RUNS_ON (#787): recordings.yml's job runs hack/recording/record.sh,
# whose CLIs act without asking, on the literal ubuntu-latest, never on a
# device. Whatever they do there, they hold nothing: the one permission it
# grants is contents: read, and it names no secret.
recordings_hosted() {
  [ "${1##*/}" = recordings.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^        run: hack/recording/record.sh$' "$1" && ! grep -q 'secrets\.' "$1" &&
    grep -qx 'permissions: {}' "$1" && [ "$(grep -E '^ +[a-z-]+: (read|write)' "$1")" = '      contents: read' ]
}

# gitlab_hosted FILE RUNS_ON: whether the job is one of GitLab's exceptions to
# vars.RUNS_ON (#369): gitlab.yml runs the GitLab sitting on a GitLab that
# hack/gitlab-local.sh starts, on the literal ubuntu-latest, a fork's pull
# request's too, so its privileged runner never gets a device's Docker.
gitlab_hosted() {
  [ "${1##*/}" = gitlab.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^          hack/gitlab-local.sh start$' "$1"
}

# real_model_hosted FILE RUNS_ON: whether the job is Real model's exception to
# vars.RUNS_ON (#601): real-model.yml's job runs hack/real-model.sh on the
# literal ubuntu-latest, a fork's pull request's too, so it never runs on a
# device.
real_model_hosted() {
  [ "${1##*/}" = real-model.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^          hack/real-model.sh 2>&1 | tee ' "$1"
}

# shared_templates_hosted FILE RUNS_ON: whether the job is Shared templates'
# exception to vars.RUNS_ON (#816): shared-templates.yml proves strangers'
# templates on the literal ubuntu-latest, so none runs on a device. All it
# grants is contents: read, and it names no secret.
shared_templates_hosted() {
  [ "${1##*/}" = shared-templates.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^          go run ./shared-templates ' "$1" && ! grep -q 'secrets\.\|github\.token' "$1" &&
    grep -qx 'permissions: {}' "$1" && [ "$(grep -E '^ +[a-z-]+: (read|write)' "$1")" = '      contents: read' ]
}

# on_github_hosted FILE RUNS_ON: whether the job is one of On GitHub's
# exception to vars.RUNS_ON (#369): on-github.yml runs the rendered workflows
# on the literal ubuntu-latest, as a scaffolded repository's own run on it, and
# no job of it is granted a write.
on_github_hosted() {
  [ "${1##*/}" = on-github.yml ] && [ "$2" = ubuntu-latest ] &&
    grep -q '^        uses: \./\.git/thopus/job$' "$1" && ! grep -Eq '^[^#]*(:[[:space:]]*write|write-all)' "$1"
}

# gated FILE JOB: whether a required check of the workflow FILE stands in for
# JOB: a listed job that needs it, runs whatever the others did, and reads
# every result. The rows of a matrix have names of their own, which no list
# can keep.
gated() {
  local gate
  gate=$(awk -v job="$2" '
    function flush() { if (needs && always && reads) print name; name = ""; needs = always = reads = 0 }
    /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { flush() }
    /^    name:/ { name = $0; sub(/^    name:[[:space:]]*/, "", name) }
    /^    needs: \[/ { list = $0; gsub(/^    needs: \[|\].*$|,/, " ", list); needs = index(" " list " ", " " job " ") }
    /^    if: \$\{\{ always\(\) \}\}$/ { always = 1 }
    /^          RESULTS: \$\{\{ join\(needs\.\*\.result, \x27 \x27\) \}\}$/ { reads = 1 }
    END { flush() }
  ' "$1")
  [ -n "$gate" ] && grep -qxF "${1##*/}"$'\t'"$gate" <<<"$required"
}

# release_images FILE JOB RUNS_ON: whether the job is Release's Images (#780):
# release.yml's images, on GitHub's hosted arm64 runner for the matrix's arm64
# and on vars.RUNS_ON for the rest, granted contents: read and nothing else.
release_images() {
  [ "${1##*/}" = release.yml ] && [ "$2" = images ] || return 1
  [ "$3" = "\${{ matrix.arch == 'arm64' && 'ubuntu-24.04-arm' || vars.RUNS_ON || 'ubuntu-latest' }}" ] || return 1
  [ "$(awk '
    /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { injob = ($1 == "images:"); perms = 0; next }
    injob && /^    permissions:/ { perms = 1; sub(/^    permissions:[[:space:]]*/, ""); if ($0 != "") print; next }
    /^    [^ ]/ { perms = 0 }
    perms && /^      [^ #]/ { sub(/^      /, ""); print }
  ' "$1")" = "contents: read" ]
}

# machines_hosted FILE RUNS_ON: whether the job is one of Machines' exceptions
# to vars.RUNS_ON (#361): WSL and arm64, which no device is, on GitHub's hosted
# runners, in a workflow that runs hack/manual.sh's sitting of the machine.
machines_hosted() {
  [ "${1##*/}" = machines.yml ] || return 1
  case $2 in windows-2025 | ubuntu-24.04-arm) ;; *) return 1 ;; esac
  grep -q 'hack/manual.sh run machine $CHECKS$' "$1"
}

# weekly_faults FILE: why weekly-check.yml may not ask for every step (#886),
# one reason per line; nothing when it may. It is the one workflow beside
# Release that does, so it names what the file may hold and refuses the rest,
# in whatever way YAML lets one write it.
weekly_faults() {
  local code
  code=$(grep -v '^[[:space:]]*#' "$1")
  # The keys of the top level, then the triggers under on:.
  [ "$(grep '^[^ ]' <<<"$code" | sed 's/^name: .*/name:/' | sort)" = "$(printf '%s\n' 'jobs:' 'name:' 'on:' 'permissions: {}' | sort)" ] ||
    echo "its top level holds more or less than name:, on:, permissions: {} and jobs:"
  [ "$(awk '/^[^ ]/ { on = ($0 == "on:"); next } on && /^ ? ? ?[^ ]/' <<<"$code" | sort)" = $'  schedule:\n  workflow_dispatch:' ] ||
    echo "it runs on something else than a schedule and workflow_dispatch"
  if [ "$(grep -i 'permissions' <<<"$code" | sort -u)" != $'    permissions:\npermissions: {}' ] ||
    grep -Eiq '(^|[^a-z])write' <<<"$code" ||
    [ "$(grep -E '^ +[a-z-]+: *["'"'"']?read' <<<"$code" | sort -u)" != '      contents: read' ]; then
    echo "it has a permission that isn't contents: read"
  fi
  ! grep -iq 'secrets' <<<"$code" || echo "it names a secret"
  if grep -q '^    uses:' <<<"$code" ||
    [ "$(grep -i 'runs-on\|RUNS_ON' <<<"$code" | sort -u)" != '    runs-on: ubuntu-latest' ]; then
    echo "a job of it runs elsewhere than on the literal ubuntu-latest"
  fi
  [ "$(grep -E "$EVERY_STEP" <<<"$code")" = '        run: make check FORCE=1' ] ||
    echo "it asks for every step in another way than one step's run: make check FORCE=1"
}
# What asks make check for every step.
EVERY_STEP='(^|[^A-Z_])(TEST_ALL|FORCE)[=:]'

DIR=${1:-$(cd "$(dirname "$0")/.." && pwd)/.github/workflows}
LIST=$(dirname "$DIR")/required-checks
# The required checks, "FILE<TAB>NAME" per line, and the jobs of the workflows
# that run on pull requests, in the same form.
required=$(sed -e 's/#.*//' -e '/^[[:space:]]*$/d' -e 's/[[:space:]]*$//' -e 's/^\([^[:space:]]*\)[[:space:]][[:space:]]*/\1\t/' "$LIST" 2>/dev/null || true)
pr_jobs=
fail=0
for f in "$DIR"/*.yml "$DIR"/*.yaml; do
  [ -e "$f" ] || continue
  pr=$(trigger "$f" pull_request)
  # pull_request_target runs the base's workflow with the repository's token
  # and secrets on a stranger's pull request; no workflow here needs it (#49).
  if [ "$(trigger "$f" pull_request_target)" != none ]; then
    echo "$f: runs on pull_request_target, which gives a fork's pull request the repository's token (#49)" >&2
    fail=1
  fi
  # One line per job: its id, its runs-on (or -), kind when it makes a Kind
  # cluster, its name: (or -) and its timeout-minutes (or -). A job that
  # calls a reusable workflow (uses:) has no runs-on and no timeout. A job named
  # ${{ matrix.name }} shows as one check per row of its matrix, so its name is
  # the rows' names, \001 between them.
  while IFS=$'\t' read -r job runs_on kind name timeout; do
    if [ "$pr" != none ]; then
      while IFS= read -r shown; do
        pr_jobs+="${f##*/}"$'\t'"$shown"$'\n'
        if [ "$shown" = - ]; then
          echo "$f: job $job runs on pull requests without a name:" >&2
          fail=1
        elif ! grep -qxF "${f##*/}"$'\t'"$shown" <<<"$required" && ! gated "$f" "$job"; then
          echo "$f: job $job ($shown) runs on pull requests but isn't in $LIST" >&2
          fail=1
        fi
      done < <(tr '\001' '\n' <<<"$name")
    fi
    if [ "$runs_on" = - ]; then
      echo "$f: job $job has no runs-on" >&2
      fail=1
    elif [[ $runs_on =~ ^macos-[0-9a-z.-]+$ ]]; then
      # #54: the devices are Linux, so a job that must run on macOS runs on
      # GitHub's hosted macOS runner, a fork's pull request's too; it makes
      # no Kind cluster, since that runner has no Docker.
      if [ "$kind" = kind ]; then
        echo "$f: job $job makes a Kind cluster on $runs_on, which has no Docker" >&2
        fail=1
      fi
    elif quickstart_hosted "$f" "$runs_on" || machines_hosted "$f" "$runs_on" ||
      recordings_hosted "$f" "$runs_on" || gitlab_hosted "$f" "$runs_on" || real_model_hosted "$f" "$runs_on" ||
      on_github_hosted "$f" "$runs_on" || shared_templates_hosted "$f" "$runs_on" ||
      { [ "${f##*/}" = weekly-check.yml ] && [ "$runs_on" = ubuntu-latest ]; }; then
      :
    elif [ "$runs_on" != uses ] && [[ $runs_on != *vars.RUNS_ON* ]] && ! scorecard_hosted "$f" "$runs_on" "$pr"; then
      echo "$f: job $job runs on $runs_on, not \${{ vars.RUNS_ON || ... }}" >&2
      fail=1
    elif [ "$pr" != none ] && [[ $runs_on != *"$FORK_HOSTED"* ]]; then
      echo "$f: job $job runs on pull requests, so its runs-on must start \${{ $FORK_HOSTED ... }}: a fork's code never runs on a self-hosted runner (#49)" >&2
      fail=1
    elif [ "$kind" = kind ] && [[ $runs_on != *thopus-kind* ]]; then
      echo "$f: job $job makes a Kind cluster but doesn't ask for the label thopus-kind" >&2
      fail=1
    elif [[ $runs_on == *vars.RUNS_ON* && $runs_on =~ (^|[^a-z0-9])[a-z0-9.-]+-arm([^a-z0-9]|$) ]] && ! release_images "$f" "$job" "$runs_on"; then
      echo "$f: job $job runs on $runs_on; only release.yml's images job, with no permission but contents: read, may name an arm64 runner beside vars.RUNS_ON (#780)" >&2
      fail=1
    fi
    if [ "$runs_on" != uses ] && [ "$timeout" = - ]; then
      echo "$f: job $job has no timeout-minutes, so a hung job runs 6 hours and holds the concurrency group (#1655)" >&2
      fail=1
    fi
  done < <(awk '
    function flush() { if (name == "${{ matrix.name }}" && rows != "") name = rows; rows = ""; if (job != "") print job "\t" (runs ? runs : "-") "\t" (kind ? "kind" : "-") "\t" (name != "" ? name : "-") "\t" (timeout != "" ? timeout : "-"); job = ""; runs = ""; kind = 0; name = ""; timeout = "" }
    /^[^ #]/ { flush(); injobs = ($0 ~ /^jobs:/); next }
    injobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { flush(); job = $1; sub(/:$/, "", job); next }
    job != "" && /^    runs-on:/ { runs = $0; sub(/^    runs-on:[[:space:]]*/, "", runs) }
    job != "" && /^    uses:/ { runs = "uses" }
    job != "" && /^    timeout-minutes:/ { timeout = $0; sub(/^    timeout-minutes:[[:space:]]*/, "", timeout) }
    job != "" && /^    name:/ { name = $0; sub(/^    name:[[:space:]]*/, "", name); gsub(/^["\x27]|["\x27]$/, "", name) }
    job != "" && /^            name:/ { row = $0; sub(/^            name:[[:space:]]*/, "", row); rows = rows (rows == "" ? "" : "\001") row }
    job != "" && /kind create cluster|make e2e/ { kind = 1 }
    END { flush() }
  ' "$f")

  # The workflow's push branches (push or -) and its concurrency group and
  # cancel-in-progress (- when absent).
  IFS=$'\t' read -r push group cancel < <(awk '
    /^[^ #]/ { top = $0; sub(/:.*/, "", top); inpush = 0 }
    /^concurrency:[[:space:]]*[^[:space:]]/ { group = $0; sub(/^concurrency:[[:space:]]*/, "", group) }
    top == "on" && /^  push:/ { inpush = 1; next }
    top == "on" && /^  [^ ]/ { inpush = 0 }
    inpush && /^    branches:/ { push = 1 }
    top == "concurrency" && /^  group:/ { group = $0; sub(/^  group:[[:space:]]*/, "", group) }
    top == "concurrency" && /^  cancel-in-progress:/ { cancel = $0; sub(/^  cancel-in-progress:[[:space:]]*/, "", cancel) }
    END { print (push ? "push" : "-") "\t" (group != "" ? group : "-") "\t" (cancel != "" ? cancel : "-") }
  ' "$f")
  group=${group#[\'\"]} group=${group%[\'\"]} cancel=${cancel#[\'\"]} cancel=${cancel%[\'\"]}
  if [ "$push" = push ]; then
    if [ "$group" != "$BY_REF" ] && [ "$group" != "$BY_SHA" ] && [ "$group" != "$BY_PR_OR_SHA" ]; then
      echo "$f: runs on pushes to a branch without the concurrency group $BY_REF, $BY_SHA or $BY_PR_OR_SHA" >&2
      fail=1
    elif [ "$cancel" != - ] && [ "$cancel" != false ] && [ "$cancel" != "$ON_PR" ]; then
      echo "$f: cancels the run in progress (cancel-in-progress: $cancel); a running job on main must finish" >&2
      fail=1
    fi
  fi
  # #127: only a release runs every step, and Release is the one to ask;
  # beside it the weekly check of main, held to what weekly_faults says (#886).
  if [ "${f##*/}" = weekly-check.yml ]; then
    while IFS= read -r why; do
      echo "$f: $why; it may ask for every step only on a schedule or by hand, on ubuntu-latest, with contents: read and no secret (#886)" >&2
      fail=1
    done < <(weekly_faults "$f")
  elif [ "${f##*/}" != release.yml ] && grep -v '^[[:space:]]*#' "$f" | grep -E "$EVERY_STEP" >/dev/null; then
    echo "$f: asks for every step (TEST_ALL or FORCE); every check but a release's and the weekly one's is partial, against main (#127)" >&2
    fail=1
  fi
  if [ "$pr" != none ]; then
    if ! grep -qx 'branches \[main\]' <<<"$pr"; then
      echo "$f: doesn't run on pull requests to main" >&2
      fail=1
    elif [ "$push" = push ] && [ "$(grep '^path ' <<<"$pr")" != "$(trigger "$f" push | grep '^path ')" ]; then
      echo "$f: runs on pull requests with other paths than on pushes" >&2
      fail=1
    fi
    if [ "$cancel" != "$ON_PR" ]; then
      echo "$f: runs on pull requests without cancel-in-progress: $ON_PR, so a new push doesn't replace the old run" >&2
      fail=1
    fi
  fi

  case ${f##*/} in
    lint.yml | ui.yml | test.yml)
      if [ "$pr" = none ]; then
        echo "$f: doesn't run on pull requests to main" >&2
        fail=1
      fi
      ;;&
    lint.yml | test.yml)
      # #127: their runs are partial, a push to main against the head before it.
      if [ "$group" != "$BY_PR_OR_SHA" ]; then
        echo "$f: groups runs by $group, not $BY_PR_OR_SHA: a push to main is compared with the head before it, so each push needs its own run (#127)" >&2
        fail=1
      fi
      if ! grep -q '^  TEST_BASE: .*github\.event\.before' "$f"; then
        echo "$f: doesn't compare a push with main's head before it (env: TEST_BASE: ... github.event.before ...), so a push to main is compared with itself and nothing runs (#127)" >&2
        fail=1
      fi
      if [ "$(grep -c 'uses: actions/checkout@' "$f")" != "$(grep -c '^          fetch-depth: 0$' "$f")" ]; then
        echo "$f: a job clones without fetch-depth: 0, so there is no merge base and every step runs (#127)" >&2
        fail=1
      fi
      ;;&
    lint.yml)
      # The scans read the Go and docs trees, which the shell tests' own
      # inputs leave out: without them a pull request that changes only a Go
      # file runs no license check here (#127).
      if ! grep -q '^  test-hack:' "$f" ||
        ! grep -q 'run: make check CHECK_STEPS="test-hack doc-links license-headers readers names"$' "$f"; then
        echo "$f: has no test-hack job running make check CHECK_STEPS=\"test-hack doc-links license-headers readers names\"" >&2
        fail=1
      fi
      # #148: the link check runs in the Shell tests job, so a pull request
      # (and a push to main) that changes only Markdown or docs/ must start
      # this workflow, or its dead links are found by someone else's change.
      for ev in pull_request push; do
        paths=$(trigger "$f" "$ev")
        for pat in '**/*.md' 'docs/**'; do
          if ! grep -qxF "path '$pat'" <<<"$paths"; then
            echo "$f: its $ev paths lack '$pat', so a change to only documents starts no link check (#148)" >&2
            fail=1
          fi
        done
      done
      ;;
    ui.yml)
      # #127: ui/src/demo/limits.test.ts reads the CRDs.
      if ! grep -qx 'path config/crd/bases/\*\*' <<<"$pr"; then
        echo "$f: doesn't run for a change to config/crd/bases/**, which a test of the UI reads (#127)" >&2
        fail=1
      fi
      # #685: ui/src/demo/operatorReasons.test.ts reads the operator's Go code.
      for dir in api/v1beta1 internal/controller internal/engine internal/model; do
        if ! grep -qxF "path $dir/**" <<<"$pr"; then
          echo "$f: doesn't run for a change to $dir/**, where a test of the UI looks for the operator's reasons (#685)" >&2
          fail=1
        fi
      done
      ;;
    test.yml)
      if ! grep -qx 'branches \[main\]' <<<"$(trigger "$f" push)"; then
        echo "$f: doesn't run on pushes to main, so nothing tests main until a release (#1556)" >&2
        fail=1
      fi
      if grep -q '^tags ' <<<"$(trigger "$f" push)"; then
        echo "$f: runs on a pushed tag; a release's run of every step is Release's own job, which gates the release (#127)" >&2
        fail=1
      fi
      # #66: internal/model's TestFactoryReportFixture reads the fixture the
      # UI's tests share with it, ui/src/model/testdata/report. With ui/**
      # left out and that path not taken back in, a pull request that changed
      # a UI rule and the fixture's report never ran the Go test that reads
      # it. A later pattern wins, so the path comes after the exclusion. The
      # pushes have the same paths (above).
      if ! awk '
        { gsub(/['"'"'"]/, "") }
        $0 == "path !ui/**" { out = NR }
        $0 == "path ui/src/model/testdata/**" { back = NR }
        END { exit !(out == 0 || back > out) }
      ' <<<"$pr"; then
        echo "$f: leaves out ui/** without taking ui/src/model/testdata/** back in after it, so a pull request that changes the fixtures the UI's tests share with Go's never runs the Go tests that read them (#66)" >&2
        fail=1
      fi
      # #281: hack/ holds Go packages with tests (hack/render,
      # hack/runner-fence, ...) that only this workflow runs; Lint's make
      # check has no test step. Left out with hack/** and not taken back in
      # after it, a change to one of them ran none of its tests.
      if ! awk '
        { gsub(/['"'"'"]/, "") }
        $0 == "path !hack/**" { out = NR }
        $0 == "path hack/**/*.go" { back = NR }
        END { exit !(out == 0 || back > out) }
      ' <<<"$pr"; then
        echo "$f: leaves out hack/** without taking hack/**/*.go back in after it, so a change to a Go package under hack/ runs none of its tests (#281)" >&2
        fail=1
      fi
      # #867: a Go test beside an example of the docs reads the example's
      # files. Left out with docs/**, a pull request that changed only the
      # example never ran it.
      if ! awk '
        { gsub(/['"'"'"]/, "") }
        $0 == "path !docs/**" { out = NR }
        $0 == "path docs/examples/**" { back = NR }
        END { exit !(out == 0 || back > out) }
      ' <<<"$pr"; then
        echo "$f: leaves out docs/** without taking docs/examples/** back in after it, so a change to an example of the docs runs no Go test that reads it (#867)" >&2
        fail=1
      fi
      ;;
    secrets.yml)
      # #52: every pull request and every push to main, whatever it changes,
      # scanned from a full clone, so no commit reaches main unscanned.
      if [ "$pr" != 'branches [main]' ] || [ "$(trigger "$f" push)" != 'branches [main]' ]; then
        echo "$f: doesn't run on every pull request and push to main, without paths, so a commit can reach main unscanned (#52)" >&2
        fail=1
      fi
      if ! grep -q '^          fetch-depth: 0$' "$f" || ! grep -q 'run: make secrets-scan$' "$f"; then
        echo "$f: doesn't run make secrets-scan on a full clone (fetch-depth: 0), so it scans one commit, not the history (#52)" >&2
        fail=1
      fi
      if ! grep -q 'run: make names$' "$f"; then
        echo "$f: doesn't run make names, so the old name a change adds outside hack/names-allowlist.txt can reach main when no other workflow's paths take the change (#395)" >&2
        fail=1
      fi
      ;;
  esac
done

# Each required check names a job of a workflow that runs on pull requests,
# and no two of them share a name, so a ruleset can tell them apart.
while IFS=$'\t' read -r file name; do
  [ -n "$file" ] || continue
  if ! grep -qxF "$file"$'\t'"$name" <<<"$pr_jobs"; then
    echo "$LIST: $file $name is no job of a workflow that runs on pull requests" >&2
    fail=1
  fi
done <<<"$required"
for name in $(cut -f2 <<<"$required" | sort | uniq -d | tr ' ' '\001'); do
  echo "$LIST: two required checks are named ${name//$'\001'/ }" >&2
  fail=1
done

# Release's dispatch of Verify Release: the step's if and run, and whether its
# job may write actions.
rel=$DIR/release.yml
if [ -e "$rel" ]; then
  IFS=$'\t' read -r found minor actions < <(awk '
    function flush() {
      if (run ~ /gh workflow run verify-release\.yml/) { found = 1; if (cond ~ /endsWith\(github\.ref_name, \x27\.0\x27\)/) { minor = 1; if (jobactions) actions = 1 } }
      cond = ""; run = ""
    }
    /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { flush(); jobactions = 0; perms = 0; next }
    /^    permissions:/ { perms = 1; next }
    perms && /^      actions:[[:space:]]*write/ { jobactions = 1 }
    /^    [^ ]/ { perms = 0 }
    /^      - / { flush() }
    /^      (- |  )if:/ { cond = $0 }
    { run = run "\n" $0 }
    END { flush(); print (found ? "yes" : "-") "\t" (minor ? "yes" : "-") "\t" (actions ? "yes" : "-") }
  ' "$rel")
  if [ "$found" != yes ]; then
    echo "$rel: no step dispatches verify-release.yml" >&2
    fail=1
  elif [ "$minor" != yes ]; then
    echo "$rel: the step that dispatches verify-release.yml doesn't run only for a minor, if: endsWith(github.ref_name, '.0')" >&2
    fail=1
  elif [ "$actions" != yes ]; then
    echo "$rel: the job that dispatches verify-release.yml has no permission actions: write" >&2
    fail=1
  fi
fi

# Release's full check (#127): the job with a step that runs make check
# FORCE=1, and whether the job that pushes the images (docker push, or
# hack/push-release.sh) needs it.
if [ -e "$rel" ]; then
  IFS=$'\t' read -r full needed < <(awk '
    /^jobs:/ { injobs = 1; next }
    injobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { job = $1; sub(/:$/, "", job); next }
    job != "" && /run: make check FORCE=1[[:space:]]*$/ { full = job }
    job != "" && /^    needs:/ { n = $0; sub(/^    needs:[[:space:]]*/, "", n); gsub(/[\[\],]/, " ", n); needs[job] = n }
    job != "" && /docker push |hack\/push-release\.sh/ { pusher = job }
    END {
      ok = 0
      if (full != "" && pusher != "") { c = split(needs[pusher], a, " "); for (i = 1; i <= c; i++) if (a[i] == full) ok = 1 }
      print (full != "" ? full : "-") "\t" (ok ? "yes" : "-")
    }
  ' "$rel")
  if [ "$full" = - ]; then
    echo "$rel: no job runs make check FORCE=1, so a release ships without a run of every step, and every other check is partial (#127)" >&2
    fail=1
  elif [ "$needed" != yes ]; then
    echo "$rel: the job that pushes the images doesn't need the job that runs make check FORCE=1 (needs: $full), so a release ships whatever the full check says (#127)" >&2
    fail=1
  fi
fi

# removal FILE: "yes" when a step of FILE under if: always() runs docker rmi,
# then "yes" when it comes after the last step that runs docker push or
# hack/push-release.sh, which runs it (or there is none), for the workflows
# that leave images on the device (#1636).
removal() {
  awk '
    function flush() {
      n++
      if (run ~ /docker push |hack\/push-release\.sh/) push = n
      if (run ~ /docker rmi / && cond ~ /always\(\)/) rmi = n
      cond = ""; run = ""
    }
    /^      - / { flush() }
    /^      (- |  )if:/ { cond = $0 }
    { run = run "\n" $0 }
    END { flush(); print (rmi ? "yes" : "-") "\t" (rmi && rmi > push ? "yes" : "-") }
  ' "$1"
}
if [ -e "$rel" ]; then
  IFS=$'\t' read -r found after < <(removal "$rel")
  if [ "$found" != yes ]; then
    echo "$rel: no step under if: always() removes the images it built (docker rmi), so a release leaves them on the device (#1636)" >&2
    fail=1
  elif [ "$after" != yes ]; then
    echo "$rel: the step that removes the images (docker rmi) comes before the one that pushes them" >&2
    fail=1
  fi
fi
# Every action is pinned to a full commit SHA, not a tag that can move, and no
# step pipes a download into a shell; both are Scorecard's Pinned-Dependencies
# (alerts 34, 35, 46). A local action or reusable workflow (./...) is the
# repository's own.
for f in "$DIR"/*.yml "$DIR"/*.yaml; do
  [ -e "$f" ] || continue
  while IFS= read -r line; do
    echo "$f:${line%%:*}: an action not pinned to a commit SHA:${line#*:}" >&2
    fail=1
  done < <(grep -nE '^[[:space:]]*(- )?uses:[[:space:]]' "$f" |
    grep -vE 'uses:[[:space:]]+(\./|[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}([[:space:]]|$))')
  while IFS= read -r line; do
    echo "$f:${line%%:*}: pipes a download into a shell; fetch a pinned version and check its sha256:${line#*:}" >&2
    fail=1
  done < <(grep -nE '(curl|wget)[^|]*\|[[:space:]]*(sudo[[:space:]]+)?(ba|z)?sh\b' "$f")
done
ver=$DIR/verify-release.yml
if [ -e "$ver" ]; then
  IFS=$'\t' read -r found _ < <(removal "$ver")
  if [ "$found" != yes ]; then
    echo "$ver: no step under if: always() removes the images it pulled (docker rmi), so a check leaves them on the device (#1636)" >&2
    fail=1
  fi
fi
exit $fail
