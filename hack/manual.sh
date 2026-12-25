#!/usr/bin/env bash
# The manual checks of issue #361, and of others: what only a person's own account, cluster or
# machine can show, each group a sitting (hack/manual/*.sh). A sitting asks for
# what it needs, says what is missing before it makes anything, goes on where it
# stopped, and writes its evidence to docs/screenshots/manual/<sitting>/.
#
#   hack/manual.sh                         the sittings, what each needs, and what is done
#   hack/manual.sh preflight SITTING [CHECK...]
#                                          everything that is missing, in one go
#   hack/manual.sh run SITTING [CHECK...]  the checks that haven't passed yet; or the named ones, again
#   hack/manual.sh result SITTING          what to do with the evidence
#   hack/manual.sh clean SITTING           delete what the sitting made, after asking
#
# For a person only: an agent holds no credential and touches no cluster
# (AGENTS.md). Without a terminal to ask at, every question is answered no.
# hack/manual/README.md says how to write a sitting; docs/dev/manual-checks.md
# how to run one. It runs on macOS's bash 3.2.
#
#   MANUAL_DIR       the sittings (default hack/manual)
#   MANUAL_EVIDENCE  the evidence (default docs/screenshots/manual)
#   MANUAL_STATE     answers that are no secret, and logs under way (default .dev/manual)
#   MANUAL_TTY       where answers are read from (default /dev/tty)
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd -P)
MANUAL_DIR=${MANUAL_DIR:-$ROOT/hack/manual}
MANUAL_EVIDENCE=${MANUAL_EVIDENCE:-$ROOT/docs/screenshots/manual}
MANUAL_STATE=${MANUAL_STATE:-$ROOT/.dev/manual}
. "$ROOT/hack/lib/manual.sh"

usage() {
  echo "usage: hack/manual.sh [list | preflight SITTING [CHECK...] | run SITTING [CHECK...] | result SITTING | clean SITTING]" >&2
  exit 2
}

# header FILE KEY: the values of "# KEY: value" in FILE's leading comment.
header() {
  awk -v k="# $2: " '!/^#/ { exit } index($0, k) == 1 { print substr($0, length(k) + 1) }' "$1"
}
# field N LINE: field N of a "a | b | c" line, trimmed.
field() { printf '%s\n' "$2" | awk -F'|' -v n="$1" '{ gsub(/^ +| +$/, "", $n); print $n }'; }
# sittings: the files that are one, those with a title.
sittings() {
  local f
  for f in "$MANUAL_DIR"/*.sh; do
    if [ -f "$f" ] && [ -n "$(header "$f" title)" ]; then echo "$f"; fi
  done
}
# check_ids: this sitting's checks, in order.
check_ids() { header "$FILE" check | awk -F'|' '{ gsub(/ /, "", $1); print $1 }'; }
# check_line ID: its header line.
check_line() { header "$FILE" check | awk -F'|' -v id="$1" '{ i = $1; gsub(/ /, "", i) } i == id'; }
# said FILE KEY: the value of "KEY: value" at the top of an evidence file.
said() { [ ! -f "$1" ] || awk -v k="$2: " '/^$/ { exit } index($0, k) == 1 { print substr($0, length(k) + 1) }' "$1"; }
# evidence: this sitting's folder; a sitting whose result differs by machine
# sets EVIDENCE_PART, such as macos, and has a folder for each.
evidence() { echo "$MANUAL_EVIDENCE/$SITTING${EVIDENCE_PART:+/$EVIDENCE_PART}"; }
result_of() { said "$(evidence)/$1.txt" result; }

list() {
  local f id line got
  while IFS= read -r f; do
    [ -n "$f" ] || { echo "no sitting in $MANUAL_DIR"; return; }
    FILE=$f SITTING=$(basename "$f" .sh)
    # shellcheck source=/dev/null # a sitting does nothing by itself
    EVIDENCE_PART=$(EVIDENCE_PART=''; . "$f" >/dev/null 2>&1 </dev/null; echo "$EVIDENCE_PART")
    printf '\n%s%s: %s, %s minutes\n' "$SITTING" "${EVIDENCE_PART:+ on $EVIDENCE_PART}" "$(header "$f" title)" "$(header "$f" minutes)"
    header "$f" needs | sed 's/^/  needs  /'
    for id in $(check_ids); do
      line=$(check_line "$id")
      got=$(result_of "$id")
      [ -z "$got" ] || got="$got $(said "$(evidence)/$id.txt" date | cut -c1-10)"
      printf '  %-18s %-17s %s (%s)\n' "${got:-open}" "$id" "$(field 3 "$line")" "$(field 2 "$line")"
    done
  done <<<"$(sittings)"
  printf '\nRun one: hack/manual.sh run SITTING\n'
}

# load SITTING: its file, sourced.
load() {
  SITTING=$1 FILE=$MANUAL_DIR/$1.sh
  case $1 in *[!a-z0-9-]* | '') usage ;; esac
  if [ ! -f "$FILE" ] || [ -z "$(header "$FILE" title)" ]; then
    echo "no sitting $1; there are: $(sittings | sed 's|.*/||; s|\.sh$||' | tr '\n' ' ')" >&2
    exit 2
  fi
  STATE=$MANUAL_STATE/$SITTING
  (umask 077 && mkdir -p "$STATE") || exit 1
  manual_start
  EVIDENCE_PART=
  # shellcheck source=/dev/null
  . "$FILE"
}

# choose CHECK...: the checks to run in $CHECKS: the named ones, else those that haven't passed.
choose() {
  local id
  CHECKS=
  for id in "$@"; do
    [ -n "$(check_line "$id")" ] || { echo "$SITTING has no check $id; it has: $(check_ids | tr '\n' ' ')" >&2; exit 2; }
    CHECKS="$CHECKS $id"
  done
  [ $# -gt 0 ] || for id in $(check_ids); do [ "$(result_of "$id")" = pass ] || CHECKS="$CHECKS $id"; done
}

# checked_preflight: the sitting's preflight; says all that is missing, and fails when something is.
checked_preflight() {
  MISSING=0
  echo "What $SITTING needs for:$CHECKS"
  preflight
  if [ "$MISSING" -gt 0 ]; then
    printf '\n%s missing. Nothing was made.\n' "$MISSING"
    return 1
  fi
  if [ -z "$CHECKS" ]; then printf '\nNo check is left to run.\n'; return 1; fi
  printf '\nNothing is missing. To run:%s\n' "$CHECKS"
}

# in_check ID: the check itself, in the subshell it is called in.
in_check() {
  FAILED=0 STEP=0 ENDED=
  trap 'rc=$?; [ -n "$ENDED" ] || { echo "FAIL the check stopped before its end (exit $rc)"; exit 1; }' EXIT
  trap 'ENDED=1; echo "stopped by hand"; exit 130' INT TERM
  set -e
  "check_$(echo "$1" | tr - _)"
  end_check
}
# piped ID LOG: the check, its output redacted, to the screen (fd 7) and LOG;
# prints what the check hid, and exits as the check did.
piped() {
  { (in_check "$1") 2>&1 5>&1 8>&- | LEARN=1 redact 6>&8 8>&- | tee "$2" >&7; exit "${PIPESTATUS[0]}"; } 8>&1
}

# run_check ID: runs the check and writes its evidence file.
run_check() {
  local id=$1 line log rc result learned dir
  dir=$(evidence)
  line=$(check_line "$id") log=$STATE/$id.log
  trap 'exit 130' INT TERM # after the pipeline: a check stopped by hand has no result
  printf '\n== %s: %s (%s)\n' "$id" "$(field 3 "$line")" "$(field 2 "$line")"
  HIDDEN=$'\001'"hide $RANDOM$RANDOM$RANDOM "
  exec 7>&1
  learned=$(piped "$id" "$log") # no || after it: that would switch off the check's set -e
  rc=$?
  exec 7>&-
  HIDDEN=
  [ -z "$learned" ] || hide_here "$learned"
  case $rc in
    0) result=pass ;;
    3) result=skipped ;;
    130) echo "$id has no result. The same command goes on here."; exit 130 ;;
    *) result=fail ;;
  esac
  mkdir -p "$dir"
  {
    echo "sitting: $SITTING"
    echo "check: $id, $(field 3 "$line")"
    echo "issues: $(field 2 "$line")"
    echo "result: $result"
    echo "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "thopus: $(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown)"
    echo "system: $(uname -srm)"
    if [ "$(type -t versions)" = function ]; then versions </dev/null 2>/dev/null | redact; fi
    echo
    redact <"$log" # again: it may hold what a later line hid
  } >"$dir/$id.txt"
  rm -f "$log"
  echo "== $id: $result"
}

# result: each check's result, what a failure means, and the command for the pull request.
result() {
  local id line got open='' body=$STATE/pull-request.md dir name=$SITTING${EVIDENCE_PART:+-$EVIDENCE_PART} issue files
  issue=$(header "$FILE" issue)
  issue=${issue:-361}
  dir=$(evidence)
  dir=${dir#"$ROOT"/} files=$dir
  if [ "$(type -t commits)" = function ]; then files="$dir$(commits | sed 's/^/ /' | tr -d '\n')"; fi
  if ! ls "$(evidence)"/*.txt >/dev/null 2>&1; then
    echo "$SITTING has no evidence yet: hack/manual.sh run $SITTING"
    return
  fi
  # shellcheck disable=SC2016 # Markdown's backquotes
  printf '%s\n\n## What changed\n\nThe evidence of the manual sitting `%s`, by `hack/manual.sh`.\n\n' \
    "Part of #$issue" "$name" >"$body"
  printf '| Check | Issues | Result |\n| --- | --- | --- |\n' >>"$body"
  echo
  for id in $(check_ids); do
    line=$(check_line "$id") got=$(result_of "$id")
    printf '%-8s %s: %s\n' "${got:-open}" "$id" "$(field 3 "$line")"
    printf '| %s | %s | %s |\n' "$(field 3 "$line")" "$(field 2 "$line")" "${got:-not run}" >>"$body"
    case $got in
      fail) printf '         %s: %s\n' "$(field 2 "$line")" "$(field 4 "$line")" ;;
      pass) ;;
      *) open="$open $id" ;;
    esac
  done
  # shellcheck disable=SC2016 # Markdown's backquotes
  printf '\n## Evidence\n\nThe files under `%s/`.\n\n## Not tested\n\n%s\n' "${files// //\`, \`}" \
    "${open:+The checks without a result or skipped:$open.}" >>"$body"
  cat <<END

A check that failed: say so in the issue beside it, with its file from $dir/.
Read the files first, then open the pull request:

  git switch -c test/$issue-manual-$name && git add $files &&
    git commit -m "test(#$issue): evidence of the manual sitting $name" && git push -u origin HEAD &&
    gh pr create --base main --title "test(#$issue): evidence of the manual sitting $name" --body-file $body
END
  if [ "$(type -t made)" = function ]; then
    printf '\nWhat the sitting made is still there: hack/manual.sh clean %s\n' "$SITTING"
  fi
}

# mine: what the sitting made and is still there, ID<TAB>WHAT a line. An item
# without the kit's name in its line is not ours, whatever made says.
mine() {
  local all
  all=$(made) || { echo "could not list what $SITTING made" >&2; return 1; }
  printf '%s\n' "$all" | grep -F "$MANUAL_NAME" || true
}

clean() {
  local items id what left
  if [ "$(type -t made)" != function ]; then echo "$SITTING makes nothing."; return 0; fi
  CLEANING=1 CHECKS=' ' MISSING=0
  preflight
  [ "$MISSING" = 0 ] || { echo "$MISSING missing. Nothing was deleted."; return 1; }
  items=$(mine) || return 1
  if [ -z "$items" ]; then echo "Nothing of $SITTING is left."; return 0; fi
  echo "This will be deleted:"
  printf '%s\n' "$items" | awk -F'\t' '{ print "  " $2 " (" $1 ")" }' | redact
  confirm "Delete it?" || { echo "Nothing was deleted."; return 1; }
  while IFS=$'\t' read -r id what; do
    unmake "$id" </dev/null 2>&1 | redact
    if [ "${PIPESTATUS[0]}" = 0 ]; then echo "deleted $what"; else echo "FAIL deleting $what ($id)"; fi
  done <<<"$items"
  left=$(mine) || return 1
  if [ -n "$left" ]; then printf 'Still there:\n%s\n' "$left" | redact; return 1; fi
  echo "Nothing of $SITTING is left."
}

cmd=${1:-list}
[ $# -eq 0 ] || shift
case $cmd in
  list) [ $# -eq 0 ] || usage; list ;;
  preflight | run)
    [ $# -gt 0 ] || usage
    load "$1"; shift
    choose "$@"
    if [ -z "$CHECKS" ]; then echo "Every check of $SITTING has passed. Name one to run it again."; result; exit 0; fi
    checked_preflight || exit 1
    [ "$cmd" = run ] || exit 0
    for id in $CHECKS; do run_check "$id"; done
    result ;;
  result) [ $# -eq 1 ] || usage; load "$1"; result ;;
  clean) [ $# -eq 1 ] || usage; load "$1"; clean ;;
  -h | --help) sed -n '2,/^set /{/^#/s/^# \{0,1\}//p;}' "$0" ;;
  *) usage ;;
esac
