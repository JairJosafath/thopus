#!/usr/bin/env bash
# Tests hack/cluster-checks.sh and hack/lib/cluster.sh on faked kubectl, helm,
# docker and curl: no cluster. Run: hack/cluster-checks_test.sh
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(dirname "$HERE")
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2], want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/bin" "$T/work"
REAL_CURL=$(command -v curl)
export T REAL_CURL

# kubectl logs its command line and what it is given on stdin, and answers a
# get from $T/answers/<the words after get, _ for each other character>.
cat >"$T/bin/kubectl" <<'SH'
#!/usr/bin/env bash
echo "kubectl $*" >>"$T/calls"
words=" $* "
case $words in *" -f - "*) cat >>"$T/applied" ;; esac
[ ! -x "$T/kubectl.sh" ] || . "$T/kubectl.sh"
case $words in
  *" port-forward "*) sleep 60 ;;
  *" auth whoami "*) echo kubernetes-admin; exit 0 ;;
esac
SH
cat >"$T/bin/helm" <<'SH'
#!/usr/bin/env bash
echo "helm $*" >>"$T/calls"
case " $* " in
  *" list "*) echo '[{"chart":"thopus-'"${HELM_NOW:-0.40.1}"'"}]' ;;
  *crossedBreak*) ;;
  *" upgrade "*) [ ! -f "$T/refuse" ] || { echo "Error: thopus 0.32.0 is installed, and 0.40.1 is across an API break: your objects" >&2; exit 1; } ;;
  *" history "*) cat "$T/history" ;;
esac
SH
printf '#!/usr/bin/env bash\necho %s\n' "'[{\"IPAM\":{\"Config\":[{\"Gateway\":\"fc00::1\"},{\"Gateway\":\"172.18.0.1\"}]}}]'" >"$T/bin/docker"
cat >"$T/bin/curl" <<'SH'
#!/usr/bin/env bash
echo "curl $*" >>"$T/calls"
case "$*" in *127.0.0.1:*) exec "$REAL_CURL" "$@" ;; esac
# As curl does, read all of it, or its writer dies of a closed pipe.
case " $* " in *" -K - "*) trap 'cat >/dev/null' EXIT ;; esac
[ ! -x "$T/curl.sh" ] || . "$T/curl.sh"
SH
chmod +x "$T/bin/"*
new() { rm -rf "$T/work" "$T/calls" "$T/applied" "$T/kubectl.sh" "$T/curl.sh"; mkdir -p "$T/work"; : >"$T/calls"; : >"$T/applied"; }
# answers KUBECTL [CURL]: the case arms the fakes answer with.
answers() {
  # shellcheck disable=SC2016 # the fake's own words
  printf 'case $words in\n%s\nesac\n' "$1" >"$T/kubectl.sh"
  printf 'case "$*" in\n%s\nesac\n' "${2:-}" >"$T/curl.sh"
  chmod +x "$T/kubectl.sh" "$T/curl.sh"
}
run() {
  out=$(PATH=$T/bin:$PATH WORK=$T/work VERSION=0.40.1 CLUSTER_POLL=0.1 MINUTE=0 HOLD=0 GITHUB_ACTIONS='' "$HERE/cluster-checks.sh" "$@" 2>&1)
  code=$?
}

# --- the command itself
new; run nothing
check "an unknown check exits 2" "$code" 2
holds "and says which there are" "$out" "image-runner"
out=$(PATH=$T/bin:$PATH WORK='' VERSION=0.40.1 "$HERE/cluster-checks.sh" backup 2>&1); check "no WORK exits 2" "$?" 2
workflow=$REPO/.github/workflows/cluster-checks.yml
# shellcheck disable=SC2016 # the script's own text
known=" $(sed -n '/^case \$check in/,/;;/p' "$HERE/cluster-checks.sh" | tr '|)' '  ') "
for c in $(sed -n 's/^            checks: //p' "$workflow") $(sed -n 's/.*cluster-checks\.sh \([a-z-]*\).*/\1/p' "$workflow"); do
  [ "$c" = s ] || holds "the workflow's check $c is one of the script's" "$known" " $c "
done
for c in across-break requests outside outside-claude approval matrix uninstall image-runner backup gitea-moves go-cache project-gone upgrade rollback; do
  holds "the workflow runs $c" "$(sed -n 's/^            checks: \(.*\)/ \1 /p' "$workflow")" " $c "
done

# --- three nodes
out=$(SHARED=/some/dir "$HERE/cluster-checks.sh" kind-config)
check "every node shares the folder" "$(grep -c 'hostPath: /some/dir' <<<"$out")" 3
new; SHARED=$T/shared run shared-class
check "shared-class passes" "$code" 0
check "a volume for Gitea and each cache" "$(grep -c '^kind: PersistentVolume$' "$T/applied")" 4
holds "bound ahead to the sandboxes' cache" "$(cat "$T/applied")" "claimRef: {namespace: webshop, name: c4-go-cache-sandbox}"

pod() { echo '{"items":[{"metadata":{},"spec":{"nodeName":"'"$1"'"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}'; }
secret_arms='*jsonpath=*data.username*) printf admin | base64; exit 0 ;; *jsonpath=*data.password*) head -c 9 /dev/urandom | base64 | base64; exit 0 ;;'
new
answers "$secret_arms
  *'get pods -l app.kubernetes.io/name=gitea'*) if grep -q 'kubectl drain' \"\$T/calls\"; then echo '$(pod two)'; else echo '$(pod one)'; fi ;;" \
  "*3300/api/v1/orgs/*) echo '[{\"name\":\"shop\",\"empty\":false}]' ;; *3300/api*) ;; *) exit 7 ;;"
run gitea-moves
check "Gitea on another node passes" "$code" 0
holds "and says where" "$out" "ok   Gitea went from one to two"
holds "the node is put back" "$(cat "$T/calls")" "kubectl uncordon one"
sed -i.bak 's/pod two/pod one/; s/"nodeName":"two"/"nodeName":"one"/' "$T/kubectl.sh"; : >"$T/calls"
run gitea-moves
check "Gitea that stays away fails" "$code" 1
holds "and the node is put back all the same" "$(cat "$T/calls")" "kubectl uncordon one"

new
answers "*'get pvc -A'*) echo '{\"items\":[{\"metadata\":{\"namespace\":\"webshop\",\"name\":\"c4-go-cache-ci\"}}]}' ;; *'get pv '*) echo '{\"items\":[]}' ;;"
run project-gone
check "a cache claim left behind fails" "$code" 1
holds "and is named" "$out" "FAIL left: c4-go-cache-ci"

# --- uninstall
gone="*'get namespaces -o json'*) echo '{\"items\":[{\"metadata\":{\"name\":\"default\"},\"status\":{\"phase\":\"Active\"}}]}' ;;
  *'get crd -o name'*) grep -q 'kubectl delete customresourcedefinition' \"\$T/calls\" || echo customresourcedefinition.apiextensions.k8s.io/tasks.factory.thopus.io ;;"
new; answers "$gone"; run uninstall
check "a clean uninstall passes" "$code" 0
holds "the CRDs go" "$(cat "$T/calls")" "kubectl delete customresourcedefinition.apiextensions.k8s.io/tasks.factory.thopus.io"
new; answers "*'get namespaces -o json'*) echo '{\"items\":[{\"metadata\":{\"name\":\"other\"},\"status\":{\"phase\":\"Terminating\"}}]}' ;;"
run uninstall
check "a namespace in Terminating fails" "$code" 1
holds "and is named" "$out" "other Terminating"
# The commands are the guide's.
for line in 'uninstall thopus --wait --timeout 10m' 'clusterroles,clusterrolebindings,validatingadmissionpolicies'; do
  holds "docs/install/uninstall.md says: $line" "$(cat "$REPO/docs/install/uninstall.md")" "$line"
  holds "and so does the check" "$(cat "$HERE/cluster-checks.sh")" "$line"
done

# --- two releases
new; FROM=0.39.2 run rollback
check "no rollback across a minor" "$code" 0
holds "is a skip" "$out" "skip 0.39.2 to 0.40.1 crosses a minor"
lacks "and rolls nothing back" "$(cat "$T/calls")" "helm"
echo '[{"revision":1,"chart":"thopus-0.40.0","status":"superseded"},{"revision":2,"chart":"thopus-0.40.1","status":"deployed"}]' >"$T/history"
planned='{"status":{"phase":"Planned","issues":[{"number":1}]}}'
merged='{"items":[{"metadata":{"name":"t1","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"unitRef":{"name":"stand-in-demo"},"issue":1}}]}'
new; answers "*' create --dry-run'*) echo '{\"metadata\":{},\"spec\":{}}' ;; *'get problem'*) echo '$planned' ;; *'get tasks'*) echo '$merged' ;;
  *'get task.'*) echo '{\"status\":{\"phase\":\"Merged\"}}' ;;
  *'get deployment thopus-controller-manager'*) echo '{\"spec\":{\"template\":{\"spec\":{\"containers\":[{\"image\":\"r/thopus:0.40.0\"}]}}}}' ;;"
FROM=0.40.0 run rollback
check "a rollback within a minor passes" "$code" 0
holds "to the revision of the release before" "$(cat "$T/calls")" "helm -n thopus-system rollback thopus 1 --wait"
# A checkout's own release is in a registry of the machine; the one before it isn't.
new; TREE=$REPO REGISTRY=localhost:5001/r/thopus FROM=0.40.0 run upgrade
holds "the release before comes from where it is published" "$(cat "$T/calls")" "helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version 0.40.0"
holds "and the one checked from REGISTRY" "$(cat "$T/calls")" "helm upgrade thopus oci://localhost:5001/r/thopus/charts/thopus --version 0.40.1"
mkdir -p "$T/tree/dist/chart"; echo 'agents:' >"$T/tree/dist/chart/values.yaml"
new; TREE=$T/tree FROM=0.40.0 run upgrade
check "an upgrade whose designer stays passes" "$code" 0
holds "and deletes it as the guide does" "$(cat "$T/calls")" "kubectl -n webshop delete agent designer"

# --- a release without the field
crd() { echo '{"spec":{"versions":[{"schema":{"openAPIV3Schema":{"properties":{"spec":{"properties":{'"$1"'}}}}}}]}}'; }
new; answers "*' get crd '*) echo '$(crd '"idea":{}')' ;;"
run approval
check "no crewDefaults is a skip" "$code $out" "0 skip this release has no crewDefaults"

# --- the image runner's manifest is the guide's
new; mkdir -p "$T/tree/docs/operate" "$T/tree/internal/controller"
cp "$REPO/docs/operate/gitea.md" "$T/tree/docs/operate/"; : >"$T/tree/internal/controller/unit_image_runner.go"
TREE=$T/tree run image-runner
holds "the guide's Deployment, at the release" "$(cat "$T/work/image-runner.yaml")" ":0.40.1"
holds "with requests a runner has room for" "$(cat "$T/work/image-runner.yaml")" "requests: {cpu: 100m, memory: 128Mi}"
lacks "and no VERSION left" "$(cat "$T/work/image-runner.yaml")" "VERSION"

# --- a failed image job ends the check, with its log; the skipped one of the release is not it
image_arms="$secret_arms
  *'get unit.factory.thopus.io/orders-api -o json'*) if grep -q 'apply -f .*image-runner.yaml' \"\$T/calls\"; then r=RunnerRegistered; else r=NoImageRunner; fi
    echo '{\"status\":{\"phase\":\"Ready\",\"repositoryURL\":\"http://g/shop/core.git\",\"conditions\":[{\"type\":\"ImageRunner\",\"reason\":\"'\$r'\"}]}}' ;;
  *'get secret c4-ci-runner-gitea'*) echo '{\"data\":{}}' ;;"
image_curl() {
  echo "*releases/tags*) echo '$1' ;;
  */actions/jobs/7/logs*) echo 'rootlesskit: operation not permitted' ;;
  */actions/jobs*) echo '{\"jobs\":[{\"id\":7,\"name\":\"image\",\"status\":\"completed\",\"conclusion\":\"$2\",\"labels\":[\"image\"]},{\"id\":8,\"name\":\"release\",\"conclusion\":\"skipped\",\"labels\":[\"image\"]}]}' ;;
  *3300/api*) ;; *) exit 7 ;;"
}
new; answers "$image_arms" "$(image_curl '{}' failure)"
TREE=$T/tree run image-runner; check "an image job that fails fails the check" "$code" 1
holds "it names the job" "$out" "the image job: image completed failure"
holds "and shows its log" "$out" "rootlesskit: operation not permitted"
new; answers "$image_arms" "$(image_curl '{"assets":[{"name":"core.oci.tar"}]}' success)"
TREE=$T/tree run image-runner; check "an image on the release passes" "$code" 0

# --- backup
new; mkdir -p "$T/tree/deploy/dedicated"
printf '#!/bin/sh\necho "Backed up 9 objects in 1 namespaces, Gitea: %s, to x"\necho "No Secret is in it"\n' gitea-dump.tar.gz >"$T/tree/deploy/dedicated/backup.sh"
chmod +x "$T/tree/deploy/dedicated/backup.sh"
answers "$secret_arms" "*3300/api/v1/orgs/*) echo '[]' ;; *3300/api*) ;; *) exit 7 ;;"
TREE=$T/tree run backup; check "a backup with Gitea passes" "$code" 0
sed -i.bak 's/gitea-dump.tar.gz/none/' "$T/tree/deploy/dedicated/backup.sh"
TREE=$T/tree run backup; check "one without fails" "$code" 1

# --- what comes back is compared by content (#361)
printf '#!/bin/sh\necho "Restored. Check it."\n' >"$T/tree/deploy/dedicated/restore.sh"
chmod +x "$T/tree/deploy/dedicated/restore.sh"
answers "$secret_arms" "*/orgs/shop/repos*) echo '[{\"name\":\"core\",\"empty\":false}]' ;;
  */branches/main*) echo '{\"commit\":{\"id\":\"new1\"}}' ;; */git/commits/abc1*) echo '{\"sha\":\"abc1\"}' ;;
  */issues*) echo '[{\"number\":1,\"title\":\"Add crop\",\"user\":{\"login\":\"ann\"}}]' ;; *3300/api*) ;; *) exit 7 ;;"
back() {
  new; mkdir -p "$T/work/backup"; : >"$T/work/backup/objects.json"
  echo "core false" >"$T/work/repositories"; printf '%s\n' "$@" >"$T/work/remembered"
}
PROJECT_WAS=${PROJECT:-}; export PROJECT=shop
cp "$T/curl.sh" "$T/curl.kept"; cp "$T/kubectl.sh" "$T/kubectl.kept"
again() { cp "$T/curl.kept" "$T/curl.sh"; cp "$T/kubectl.kept" "$T/kubectl.sh"; }
back "commit core abc1" "issue core 1 ann Add crop"; again
TREE=$T/tree run restore; holds "the commit and the issue are back" "$out" "ok   with main's commit and every issue from before the backup (2 looked up)"
back "commit core abc2" "issue core 1 ann Add crop"; again
TREE=$T/tree run restore; holds "a lost commit is named" "$out" "lost: commit core abc2"
back "commit core abc1" "issue core 2 ann Rotate"; again
TREE=$T/tree run restore; holds "a lost issue too" "$out" "lost: issue core 2 ann Rotate"
back "commit core abc1"; again
TREE=$T/tree run restore; lacks "no issue to look for proves nothing" "$out" "ok   with main's commit"
export PROJECT=$PROJECT_WAS; [ -n "$PROJECT_WAS" ] || unset PROJECT

# --- the chat homeserver goes with it, where the release's script takes it (#754)
new
printf '#!/bin/sh\necho "Backed up 9 objects in 1 namespaces, Gitea: gitea-dump.tar.gz, chat homeserver: %s, to x"\n' \
  matrix-data.tar.gz >"$T/tree/deploy/dedicated/backup.sh"
mkdir -p "$T/tree/dist/chart/templates/chat"; : >"$T/tree/dist/chart/templates/chat/homeserver.yaml"
chat='{"status":{"conditions":[{"type":"Ready","status":"True"}],"rooms":[{"purpose":"general","id":"!a:b"}]}}'
matrix_arms="*8408*/login*) echo '{\"access_token\":\"t\"}' ;; *8408*limit=1*) echo '{\"chunk\":[{\"origin_server_ts\":5}]}' ;;
  *8408*limit=20*) echo '{\"chunk\":[{\"sender\":\"@bot:x\",\"origin_server_ts\":AT,\"content\":{\"body\":\"0 Tasks at work\"}}]}' ;; *8408/_matrix*) ;;"
whoami_arm="*'auth whoami -o json'*) echo '{\"status\":{\"userInfo\":{\"username\":\"kubernetes-admin\",\"groups\":[\"system:authenticated\"]}}}'; exit 0 ;;"
matrix_curl="${matrix_arms//limit=1\*/limit=1} *3300/api/v1/orgs/*) echo '[]' ;; *3300/api*) ;; *) exit 7 ;;"
answers "$secret_arms $whoami_arm *'get chat.'*) echo '$chat' ;;" "${matrix_curl//AT/9}"
CHAT_WAIT=0 TREE=$T/tree run backup
check "a backup with the chat homeserver passes" "$code" 0
holds "its room answered before" "$out" "ok   the room answers status"
holds "it is in the backup" "$out" "ok   and the chat homeserver"
check "your password is for the runner's user alone" "$(find "$T/work/you" -perm 600)" "$T/work/you"
answers "$secret_arms $whoami_arm *'get chat.'*) echo '$chat' ;;" "${matrix_curl//AT/3}"
CHAT_WAIT=0 TREE=$T/tree run matrix
check "an answer from before the question does not count" "$code" 1
: >"$T/calls"; mkdir -p "$T/work/backup"; : >"$T/work/backup/matrix-data.tar.gz"
run install
holds "the new cluster gets a homeserver of the same name" "$(cat "$T/calls")" "chat.homeserver.serverName=thopus.internal"

# --- an API break is refused (#754)
mkdir -p "$T/tree/dist/chart/files"; cp "$REPO/dist/chart/files/breaks.txt" "$T/tree/dist/chart/files/"
new; : >"$T/refuse"
TREE=$T/tree FROM=0.32.0 HELM_NOW=0.32.0 run across-break
check "a refused upgrade passes" "$code" 0
holds "the refusal is the chart's" "$out" "ok   helm refuses 0.32.0 to 0.40.1, across v0.33.0"
rm "$T/refuse"; new
TREE=$T/tree FROM=0.32.0 HELM_NOW=0.40.1 run across-break
check "one that goes through fails" "$code" 1
: >"$T/refuse"; new
TREE=$T/tree FROM=0.32.0 HELM_NOW=0.32.0 run across-break
holds "a break crossed by hand is let through" "$out" "ok   upgrade.crossedBreak=v0.33.0"
sed -i.bak 's/is across an API break/has no such value/' "$T/bin/helm"
TREE=$T/tree FROM=0.32.0 HELM_NOW=0.32.0 run across-break
check "a refusal for another reason fails" "$code" 1
mv "$T/bin/helm.bak" "$T/bin/helm"; rm "$T/refuse"
holds "the words are the chart's" "$(cat "$REPO/dist/chart/templates/profile/check/api-break.yaml")" \
  'thopus %s is installed, and %s is across an API break'

# --- requests: the fake Linear is real, and the browser a fake that writes what the page would
cat >"$T/bin/node" <<'SH'
#!/usr/bin/env bash
echo "node $*" >>"$T/calls"
case "$*" in *'"Accept product:ENG-412"'*) : >"$T/work/accepted" ;; *'"Decline product:ENG-413"'*) : >"$T/work/declined" ;; *) exit 1 ;; esac
SH
chmod +x "$T/bin/node"
problem='{"spec":{"requestSources":[{"name":"product","linear":{"team":"ENG","label":"LABEL"},"mode":"Ask"ANSWERS}]},"status":{"requests":[{"source":"product","number":412,"stage":"S412"},{"source":"product","number":413,"stage":"Waiting"}]}}'
page() {
  new; answers "*' get crd '*) echo '$(crd '"requestSources":{}')' ;;
  *'get problem'*) s=Waiting a=; [ ! -f \"\$T/work/accepted\" ] || { s=Planned; a=',\"accepted\":[412]'; }
    [ ! -f \"\$T/work/declined\" ] || a=\"\$a,\\\"declined\\\":[413]\"
    echo '$problem' | sed \"s/S412/\$s/; s/ANSWERS/\$a/; s/LABEL/$1/\" ;;" \
    "*8380/healthz*) ;; *) exit 7 ;;"
  run requests
}
page 'R\\&D'
holds "Accept is clicked and saved" "$out" "ok   Accept is saved, with the label as it was"
holds "Decline too" "$out" "ok   Decline is saved, with the label as it was"
holds "on the app's page" "$(cat "$T/calls")" "http://localhost:8380/?ns=webshop&kind=Problem&name=stand-in-demo"
holds "the accepted one is planned" "$out" "ok   the accepted request is planned"
check "the item the operator never closes fails the check" "$code" 1
holds "and says so" "$out" "FAIL the declined item is closed in the tracker, with a comment: not within"
holds "the operator gets the runner's address" "$(cat "$T/calls")" "requests.linear.apiURL=http://172.18.0.1:4010/graphql"
lacks "the key is on no command line" "$(cat "$T/calls")" "Authorization"

page 'R\\&amp;D'
holds "a label the page changed fails (#370)" "$out" "FAIL Accept is saved, with the label as it was"

# --- a failed check saves what the cluster was doing, and nothing of a Secret (#1023)
hidden=$(LC_ALL=C tr -dc 'a-zA-Z0-9' </dev/urandom | head -c 32); export hidden
state_arms='*"get secrets -A"*) [ ! -f "$T/no-secrets" ] || exit 1
    printf "{\"items\":[{\"type\":\"Opaque\",\"data\":{\"token\":\"%s\",\"user\":\"%s\"}}]}" "$(printf %s "$hidden" | base64 | tr -d "\n")" "$(printf admin | base64)" ;;
  *"logs deployment/thopus-controller-manager"*) echo "admin made a pod with $hidden, twice $hidden." ;;
  *"get pods -l factory.thopus.io/ci-runner"*) echo pod/ci-gitea-go-abc ;;
  *"logs pod/ci-gitea-go-abc"*) echo "runner is not registered $hidden" ;;
  *"get pods -A"*) echo "{\"items\":[{\"metadata\":{\"namespace\":\"webshop\",\"name\":\"ci-gitea-go-abc\",\"annotations\":{\"factory.thopus.io/runner-fate\":\"lost\"}},\"spec\":{\"containers\":[{\"env\":[{\"name\":\"A\",\"value\":\"of-the-spec\"}]}]},\"status\":{\"phase\":\"Running\",\"containerStatuses\":[{\"name\":\"runner\",\"restartCount\":1,\"lastState\":{\"terminated\":{\"reason\":\"OOMKilled\",\"exitCode\":137}}}]}}]}" ;;
  *"get events -A"*) echo "FailedScheduling $hidden" ;;
  *"get projects.factory.thopus.io,"*) echo "kind: List" ;;'
state_curl='*actions/jobs?status=queued*) echo "{\"jobs\":[{\"id\":7,\"name\":\"check\",\"status\":\"queued\",\"labels\":[\"go\"]}]}" ;;
  *actions/runners*) echo "{\"runners\":[{\"id\":3,\"name\":\"ci-gitea-go-abc\",\"status\":\"offline\",\"busy\":false,\"token\":\"of-the-runner\",\"labels\":[{\"name\":\"go\"}]}]}" ;;
  *3300/api*) ;; *) exit 7 ;;'
left="*'get pvc -A'*) echo '{\"items\":[{\"metadata\":{\"namespace\":\"webshop\",\"name\":\"c4-go-cache-ci\"}}]}' ;; *'get pv '*) echo '{\"items\":[]}' ;;"
saved=$T/evidence/project-gone-failed
rm -rf "$T/evidence"; new; answers "$secret_arms $state_arms $left" "$state_curl"
EVIDENCE=$T/evidence run project-gone
check "saving the state leaves the check failed" "$code" 1
holds "it says where the state is" "$out" "what the cluster was doing is in project-gone-failed"
holds "the operator's log, without the Secret's value" "$(cat "$saved/operator.log")" "admin made a pod with <hidden>, twice <hidden>."
holds "the CI runner's log" "$(cat "$saved/runner-ci-gitea-go-abc.log")" "runner is not registered <hidden>"
holds "of the container that holds no token" "$(cat "$T/calls")" "logs pod/ci-gitea-go-abc -c runner"
check "how a pod's container ended before" "$(jq -r '.[0] | "\(.runner | to_entries[0].value) \(.containers[0].lastState.terminated.reason)"' "$saved/pods.json")" "lost OOMKilled"
holds "the events" "$(cat "$saved/events.txt")" "FailedScheduling"
holds "the project's objects" "$(cat "$saved/objects.yaml")" "kind: List"
holds "Gitea's queue" "$(cat "$saved/queue.txt")" '"name":"check","status":"queued","labels":["go"]'
holds "and its runners" "$(cat "$saved/queue.txt")" '"name":"ci-gitea-go-abc","status":"offline","busy":false'
for word in "$hidden" of-the-spec of-the-runner; do
  check "no file holds a credential or a pod's spec" "$(grep -rlF "$word" "$T/evidence" | wc -l | tr -d ' ')" 0
done
lacks "a Secret's value is on no command line" "$(cat "$T/calls")" "$hidden"
rm -rf "$T/evidence"; : >"$T/no-secrets"
EVIDENCE=$T/evidence run project-gone
check "Secrets that can't be read: no state, the check still failed" "$code $(find "$T/evidence" -type f 2>/dev/null | wc -l | tr -d ' ')" "1 0"
rm "$T/no-secrets"; new; answers "$secret_arms $state_arms *'get pvc -A'*|*'get pv '*) echo '{\"items\":[]}' ;;" "$state_curl"
EVIDENCE=$T/evidence run project-gone
check "a check that passes saves nothing" "$code $(find "$T/evidence" -type f 2>/dev/null | wc -l | tr -d ' ')" "0 0"

# --- the library: a password goes to curl on stdin, quoted
(
  # shellcheck disable=SC2030
  export PATH=$T/bin:$PATH KUBECTL=kubectl HELM=helm WORK=$T/work
  # shellcheck source=hack/lib/cluster.sh
  . "$HERE/lib/cluster.sh"
  new; answers "" "*) cat >\"\$T/stdin\" ;;"
  pass=$(random)'"\x'
  as jane "$pass" POST /user/repos '{"a":"b \" c"}' >/dev/null
  lacks "no password on curl's command line" "$(cat "$T/calls")" "${pass%%\"*}"
  holds "quoted on its stdin" "$(cat "$T/stdin")" "user = \"jane:${pass%%\"*}\\\"\\\\x\""
  holds "with the body" "$(cat "$T/stdin")" 'data-binary = "{\"a\":\"b \\\" c\"}"'
  exit $fail
) || fail=1
exit $fail
