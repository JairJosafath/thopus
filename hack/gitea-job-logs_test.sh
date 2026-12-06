#!/usr/bin/env bash
# Tests for hack/gitea-job-logs.sh (#477): it saves each repository's default
# branch with its statuses, the operator's error status on a squash merge
# among them, and the log of each failed or cancelled job, newest first,
# each cut to LOG_LINES lines and no more than MAX_JOBS of them; an owner
# Gitea doesn't know is said, not fatal; the credential goes to curl only.
# A fake curl answers from files, so no Gitea is needed.
# Run: hack/gitea-job-logs_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
LOGS=$ROOT/hack/gitea-job-logs.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

G=http://gitea:3000
mkdir -p "$T/bin" "$T/api"
# The fake curl: the last argument is the URL; its path under /api/v1/, with
# / and ? and & as _, names the answer's file; none is a 404. It records the
# credential it was given on a config on stdin (-K -), and any argument
# that holds the password.
cat >"$T/bin/curl" <<EOF
#!/usr/bin/env bash
for a; do case \$a in *s3cret*) echo "\$a" >>"$T/argv-creds" ;; esac; done
for a; do [ "\$a" = - ] && sed -n 's/^user = "\\(.*\\)"\$/\\1/p' >>"$T/creds"; done
url=\${!#}
f="$T/api/\$(sed -e 's|^$G/api/v1/||' -e 's|[/?&=]|_|g' <<<"\$url")"
[ -f "\$f" ] || { echo "curl: (22) 404" >&2; exit 22; }
cat "\$f"
EOF
chmod +x "$T/bin/curl"
answer() { cat >"$T/api/$(sed 's|[/?&=]|_|g' <<<"$1")"; }

answer 'orgs/webshop/repos?limit=50&page=1' <<'EOF'
[{"name":"stand-in-demo","default_branch":"main"},{"name":"orders-cli","default_branch":"main"}]
EOF
# v0.32.0's main of stand-in-demo after the merge: the operator's error, the
# carried check of the pull request's run (#477).
answer 'repos/webshop/stand-in-demo/commits/main/status' <<EOF
{"state":"failure","sha":"2c0b590","statuses":[{"status":"error","context":"check / check (pull_request)",
"description":"merged without a check: main moved during the merge","target_url":"/webshop/stand-in-demo/actions/runs/7/jobs/7"}]}
EOF
answer 'repos/webshop/orders-cli/commits/main/status' <<'EOF'
{"state":"success","sha":"aaa111","statuses":[{"status":"success","context":"check / check (push)","description":"Successful in 9s","target_url":"/x"}]}
EOF
jobs='['
for id in 3 9 5; do
  jobs+="{\"id\":$id,\"name\":\"check\",\"status\":\"completed\",\"conclusion\":\"failure\",\"html_url\":\"$G/webshop/orders-cli/actions/runs/$id/jobs/$id\"},"
done
answer 'orgs/webshop/actions/jobs?status=failure&limit=50&page=1' <<<"{\"total_count\":3,\"jobs\":${jobs%,}]}"
answer 'orgs/webshop/actions/jobs?status=cancelled&limit=50&page=1' <<EOF
{"total_count":1,"jobs":[{"id":7,"name":"full check","status":"completed","conclusion":"cancelled","html_url":"$G/webshop/stand-in-demo/actions/runs/7/jobs/7"}]}
EOF
for id in 3 5 9; do seq 1 1000 | sed "s/^/job $id line /" | answer "repos/webshop/orders-cli/actions/jobs/$id/logs"; done
printf 'make: *** [Makefile:36: fmt-check] Error 1\n' | answer 'repos/webshop/stand-in-demo/actions/jobs/7/logs'

out=$T/out
PATH=$T/bin:$PATH GITEA_USER=admin GITEA_PASS=s3cret LOG_LINES=10 MAX_JOBS=3 "$LOGS" "$G/" "$out" webshop nosuch
check "it exits 0" "$?" 0
check "main's head, state and each status, the operator's error with its description (#477)" \
  "$(head -2 "$out/statuses.txt")" \
  'webshop/stand-in-demo main 2c0b590 failure
  check / check (pull_request): error "merged without a check: main moved during the merge" /webshop/stand-in-demo/actions/runs/7/jobs/7'
check "every repository's branch is there" "$(grep -c '^webshop/' "$out/statuses.txt")" 2
check "an owner Gitea doesn't know is said" "$(grep -c '^nosuch: Gitea did not list' "$out/statuses.txt")" 1
check "the failed and cancelled jobs, newest first, with repository, name, conclusion and link" \
  "$(head -2 "$out/jobs.txt")" \
  "9 webshop/orders-cli check failure $G/webshop/orders-cli/actions/runs/9/jobs/9
7 webshop/stand-in-demo full check cancelled $G/webshop/stand-in-demo/actions/runs/7/jobs/7"
check "it says how many logs it kept" "$(tail -1 "$out/jobs.txt")" "(4 jobs; the logs of the newest 3 are saved)"
check "the newest MAX_JOBS jobs' logs" "$(cd "$out" && ls ./*.log | sort | tr '\n' ' ')" \
  "./webshop.orders-cli.5.log ./webshop.orders-cli.9.log ./webshop.stand-in-demo.7.log "
check "each log is its last LOG_LINES lines" "$(wc -l <"$out/webshop.orders-cli.9.log"):$(tail -1 "$out/webshop.orders-cli.9.log")" \
  "10:job 9 line 1000"
check "a job's log as it is" "$(cat "$out/webshop.stand-in-demo.7.log")" "make: *** [Makefile:36: fmt-check] Error 1"
check "the credential is in no curl argument" "$(cat "$T/argv-creds" 2>/dev/null)" ""
check "the credential goes to curl, not the files" "$(sort -u "$T/creds"):$(grep -rc s3cret "$out" | grep -vc ':0$')" "admin:s3cret:0"

# A log Gitea doesn't give is said.
rm "$T/api/repos_webshop_stand-in-demo_actions_jobs_7_logs"
rm -rf "$out"
PATH=$T/bin:$PATH LOG_LINES=10 "$LOGS" "$G" "$out" webshop
check "a log Gitea doesn't give is said" "$(cat "$out/webshop.stand-in-demo.7.log")" "Gitea did not give job 7's log"

"$LOGS" "$G" "$out" 2>/dev/null
check "without an owner it is a usage error" "$?" 2

exit $fail
