#!/usr/bin/env bash
# hack/gitea-job-logs.sh GITEA_URL OUT_DIR OWNER...
#   Saves what a Gitea Actions failure needs to be read, for each OWNER (a
#   project's organization in Gitea): Verify Release's evidence runs it, so a
#   check that failed in a project's repository shows its cause (#477).
#
#   OUT_DIR/statuses.txt   each repository's default branch: its head, its
#                          combined state, and each status by context with
#                          its state, description and link. A status no job
#                          wrote, such as the operator's on a squash merge,
#                          shows here and nowhere else.
#   OUT_DIR/jobs.txt       each failed or cancelled job: id, repository,
#                          name, conclusion, link.
#   OUT_DIR/OWNER.REPO.JOB.log
#                          the last LOG_LINES lines of each such job's log,
#                          newest jobs first, at most MAX_JOBS of them.
#
#   GITEA_USER, GITEA_PASS  the admin credential (basic auth), from the
#                           environment, never the command line.
#   LOG_LINES (400), MAX_JOBS (30)  bound the evidence's size.
#
#   Best effort: what Gitea doesn't answer is said in the files, and the
#   script exits 0 unless its arguments are wrong.
set -uo pipefail
if [ $# -lt 3 ]; then
  echo "usage: $0 GITEA_URL OUT_DIR OWNER..." >&2
  exit 2
fi
url=${1%/}
out=$2
shift 2
LOG_LINES=${LOG_LINES:-400}
MAX_JOBS=${MAX_JOBS:-30}
mkdir -p "$out" || exit 2

# api PATH: GET /api/v1/PATH with the admin credential, given to curl as a
# config on stdin, so it is in no process's arguments.
api() {
	printf 'user = "%s:%s"\n' "${GITEA_USER:-}" "${GITEA_PASS:-}" |
		curl -fsS --max-time 30 -K - "$url/api/v1/$1" 2>/dev/null
}
enc() { jq -rn --arg s "$1" '$s|@uri'; }

: >"$out/statuses.txt"
: >"$out/jobs.txt"
jobs=()
for owner in "$@"; do
  # The owner's repositories, with their default branches.
  repos=()
  for page in 1 2 3 4; do
    data=$(api "orgs/$owner/repos?limit=50&page=$page") || { echo "$owner: Gitea did not list the repositories" >>"$out/statuses.txt"; break; }
    mapfile -t more < <(jq -r '.[] | "\(.name) \(.default_branch // "main")"' <<<"$data")
    repos+=("${more[@]}")
    [ "${#more[@]}" -lt 50 ] && break
  done
  for line in "${repos[@]}"; do
    [ -n "$line" ] || continue
    repo=${line% *} branch=${line#* }
    if ! data=$(api "repos/$owner/$repo/commits/$(enc "$branch")/status"); then
      echo "$owner/$repo $branch: no status (Gitea did not answer, or the branch has no commit)" >>"$out/statuses.txt"
      continue
    fi
    jq -r --arg r "$owner/$repo" --arg b "$branch" '
      "\($r) \($b) \(.sha // "?") \(.state // "none")",
      ((.statuses // [])[] | "  \(.context): \(.status) \"\(.description // "")\" \(.target_url // "")")
    ' <<<"$data" >>"$out/statuses.txt"
  done
  # The owner's failed and cancelled jobs, newest first.
  for status in failure cancelled; do
    for page in 1 2; do
      data=$(api "orgs/$owner/actions/jobs?status=$status&limit=50&page=$page") || break
      mapfile -t more < <(jq -r '.jobs // [] | .[] | "\(.id) \(.html_url // "") \(.conclusion // .status) \(.name)"' <<<"$data")
      jobs+=("${more[@]}")
      [ "${#more[@]}" -lt 50 ] && break
    done
  done
done

mapfile -t jobs < <(printf '%s\n' "${jobs[@]}" | grep . | sort -rn -k1,1 -u)
n=0
for job in "${jobs[@]}"; do
  read -r id link conclusion name <<<"$job"
  # The repository from the job's link: URL/OWNER/REPO/actions/runs/RUN/jobs/ID.
  path=${link#"$url"/}
  path=${path%%/actions/*}
  repo=${path#*/} owner=${path%%/*}
  echo "$id $owner/$repo $name $conclusion $link" >>"$out/jobs.txt"
  n=$((n + 1))
  if [ "$n" -gt "$MAX_JOBS" ]; then
    continue
  fi
  log="$out/$owner.$repo.$id.log"
  if api "repos/$owner/$repo/actions/jobs/$id/logs" >"$log.full" 2>/dev/null; then
    tail -n "$LOG_LINES" "$log.full" >"$log"
  else
    echo "Gitea did not give job $id's log" >"$log"
  fi
  rm -f "$log.full"
done
if [ "$n" -gt "$MAX_JOBS" ]; then
  echo "($n jobs; the logs of the newest $MAX_JOBS are saved)" >>"$out/jobs.txt"
fi
exit 0
