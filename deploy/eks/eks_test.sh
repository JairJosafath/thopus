#!/usr/bin/env bash
# Tests for deploy/eks/eks.sh, with aws, kubectl, helm and eksctl faked: the
# files are filled in completely and hold no account number; a step that
# costs or deletes does nothing until the cluster's name is typed; the
# runner's token and the email address are never on a command line; the
# cluster isn't deleted while a disk of it is left; a cleanup goes on when
# one piece is gone already.
# Run: deploy/eks/eks_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
has() { grep -c -e "$1" "$2"; }

TOKEN=$(head -c 24 /dev/urandom | base64 | tr -d '/+=\n')
mkdir "$T/fakes" "$T/home"
for tool in kubectl helm eksctl aws; do
  cat >"$T/fakes/$tool" <<FAKE
#!/usr/bin/env bash
echo "$tool \$*" >>"$T/log"
case "$tool \$*" in
"aws sts get-caller-identity"*) echo 000000000000 ;;
"aws eks list-clusters"*) [ -e "$T/no-cluster" ] || printf 'other\tthopus-trial\n' ;;
"aws budgets describe-budget"*) exit 1 ;;
"aws budgets create-budget"*) cat "\${4#file://}" >>"$T/budgets" ;;
"aws ecr describe-repositories --repository-names"*) exit 1 ;;
"aws ecr describe-repositories --query repositories[?starts_with"*) echo thopus-trial/factcheck/api ;;
"kubectl -n gitea get secret image-runner"*) exit 1 ;;
"kubectl -n factcheck get secret c4-ci-runner-gitea"*) printf %s "$TOKEN" ;;
"kubectl -n gitea create secret"*) cat >"$T/runner-token" ;;
"kubectl -n factcheck get units"*) printf 'gitea.local:3000/factcheck/api\n\ngitea.local:3000/factcheck/api\n' ;;
"kubectl auth whoami"*) printf arn:aws:iam::000000000000:user/you ;;
"kubectl apply -f -") cat >>"$T/applied" ;;
"kubectl get persistentvolumes"*) cat "$T/volumes" 2>/dev/null ;;
"kubectl delete namespace factcheck-apps"*) exit 1 ;;
esac
exit \$?
FAKE
  chmod +x "$T/fakes/$tool"
done

# run ANSWERS STEP...: eks.sh with ANSWERS typed; its output in $T/out.
run() {
  local answers=$1
  shift
  : >"$T/log"
  rm -f "$T/applied" "$T/budgets"
  printf '%b' "$answers" | env -u CLUSTER -u NODES -u PROJECT -u VERSION -u REGION -u ZONE -u ZONE2 -u TIER -u UNFENCED \
    HOME="$T/home" PATH="$T/fakes:$PATH" WAIT=0 "${SET[@]}" "$HERE/eks.sh" "$@" >"$T/out" 2>&1
}
SET=(A=1)

run "" render "$T/r"
check "render succeeds" $? 0
# shellcheck disable=SC2016 # A literal ${.
check "every setting is filled in" "$(grep -rhv '^ *#' "$T/r" | grep -c '\${')" 0
check "no account number but the made-up one" "$(grep -rhoE '\b[0-9]{12}\b' "$T/r" "$HERE" --include='*.yaml' --include='*.json' | sort -u)" 000000000000
check "render asks AWS nothing" "$(wc -l <"$T/log" | tr -d ' ')" 0

for step in budget up install down "expose api"; do
  SET=(ALLOW_FROM=192.0.2.1/32)
  # shellcheck disable=SC2086 # The step and its argument.
  run 'no\n' $step
  check "$step stops without the cluster's name" "$?/$(grep -cv 'aws sts get-caller-identity' "$T/log")" 1/0
done
SET=(CLUSTER='a;b')
run "" check
check "a name that isn't one is refused" "$?/$(wc -l <"$T/log" | tr -d ' ')" 1/0

SET=(A=1)
run 'thopus-trial\n' up
check "up makes the cluster" "$?/$(has '^eksctl create cluster -f' "$T/log")" 0/1

run 'thopus-trial\n' install
check "install succeeds" $? 0
check "agents wait for the fence" "$(has 'fenceCheck.unfencedAgents=hold' "$T/log")" 1
check "the runner gets its token" "$(cat "$T/runner-token")" "$TOKEN"
check "the token is shown nowhere" "$(cat "$T/log" "$T/out" "$T/applied" | grep -c "$TOKEN")" 0
check "the target names the ECR registry" \
  "$(has 'imageRegistry: 000000000000.dkr.ecr.eu-west-1.amazonaws.com/thopus-trial$' "$T/applied")" 1

run "" repositories
check "one repository per image" "$(has 'ecr create-repository --repository-name thopus-trial/factcheck/api ' "$T/log")" 1

run 'thopus-trial\nyou@example.com\n' budget
check "two cost alerts" "$?/$(has 'budgets create-budget' "$T/log")" 0/2
check "the address is on no command line" "$(has you@example.com "$T/log")" 0
check "the alerts are JSON" "$(sed 's/}{"AccountId/}\n{"AccountId/' "$T/budgets" | while read -r l || [ -n "$l" ]; do
  node -e 'JSON.parse(process.argv[1])' "$l" && echo ok; done | sort | uniq -c | tr -s ' ')" " 2 ok"

run "" chat
check "chat needs a Slack ID" $? 1
SET=(SLACK_ID=U0123ABCD)
run "" chat
check "the Chat names the person who applies it" \
  "$?/$(has 'user: "arn:aws:iam::000000000000:user/you"' "$T/applied")" 0/1

SET=(A=1)
echo persistentvolume/left >"$T/volumes"
run 'thopus-trial\n' down
check "a disk that stays keeps the cluster" "$?/$(has 'eksctl delete' "$T/log")" 1/0
rm "$T/volumes"
run 'thopus-trial\n' down
check "down goes on past a piece that fails" "$?/$(has 'eksctl delete cluster' "$T/log")" 0/1
check "down deletes the images" "$(has 'ecr delete-repository --repository-name thopus-trial/factcheck/api ' "$T/log")" 1
touch "$T/no-cluster"
run 'thopus-trial\n' down
check "down without a cluster still deletes the images" \
  "$?/$(has '^eksctl' "$T/log")/$(has 'ecr delete-repository' "$T/log")" 0/0/1
exit $fail
