#!/usr/bin/env bash
# Tests for deploy/dedicated/backup.sh and restore.sh (#615), with kubectl
# faked: the backup writes every factory.thopus.io object with its status and
# without uid, resourceVersion and ownerReferences; it never reads or writes a
# Secret's data, and lists the Secrets by name; the restore applies the
# objects parents first, each followed by its status through the status
# subresource, with the operator scaled to zero meanwhile and back after; it
# loads the Gitea dump with Gitea stopped, runs the seed again and restarts the
# shared CI runners; the load needs no second copy of the data, and one that
# fails or is killed halfway loses nothing (#694); the chat homeserver is
# stopped, copied and started again, whatever comes of the copy, and restored
# with the bot's password and tokens made again (#754); a backup that would
# miss the chart's Gitea fails before it writes (#754); the restore refuses,
# before it changes anything, a chat homeserver the install can't take, a kind
# it has no place for and an install that already holds Units; every kind in PROJECT has a place; and a
# project on the shared token isn't asked for a Secret of its own (#685).
# Run: deploy/dedicated/backup_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BACKUP=$ROOT/deploy/dedicated/backup.sh
RESTORE=$ROOT/deploy/dedicated/restore.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
# line PATTERN: the number of the first line of the log that matches, 0 for none.
line() { grep -n -m1 -- "$1" "$T/log" | cut -d: -f1 | grep . || echo 0; }

# The cluster the fake kubectl answers from, under $T/cluster: a file per
# answer. Every call is logged as "kubectl <args>" in $T/log, and what apply,
# create and patch read in $T/applied.
C=$T/cluster
mkdir -p "$C/objects" "$T/fakes"
# The value no file may hold, made for this run: what the fake kubectl
# answers for a Secret's data, were a script to ask for it.
SECRET_VALUE=$(head -c 18 /dev/urandom | base64 | tr -d '/+=')
cat >"$T/fakes/kubectl" <<FAKE
#!/usr/bin/env bash
C=$C
SECRET_VALUE=$SECRET_VALUE
FAKE
cat >>"$T/fakes/kubectl" <<'FAKE'
echo "kubectl $*" >>"$C/../log"
[ "$1" = --context ] && shift 2
ns=""
if [ "$1" = -n ]; then ns=$2; shift 2; fi
args=" $* "
case "$args" in
  " config current-context ") echo fake-cluster ;;
  *" get secret"*" -o "* | *" get secret"*" -o="*)
    # What a script must never ask for: a Secret with its data.
    echo "{\"data\":{\"token\":\"$SECRET_VALUE\"}}" ;;
  *" get secrets --no-headers ")
    printf 'claude-credentials   Opaque   1   3d\ndefault-token   kubernetes.io/service-account-token   3   3d\nsh.helm.release.v1.thopus.v1   helm.sh/release.v1   1   3d\n' ;;
  *" get secret "*" --no-headers ")
    name=$(awk '{print $3}' <<<"$*")
    grep -qx "$ns/$name" "$C/secrets" 2>/dev/null || { echo "Error from server (NotFound)" >&2; exit 1; }
    echo "$name   Opaque   1   1m" ;;
  " get statefulsets -o json ") cat "$C/statefulsets.json" ;;
  *" get job thopus-matrix-accounts -o json ")
    cat "$C/accounts.json" 2>/dev/null || { echo "Error from server (NotFound)" >&2; exit 1; } ;;
  " get pods thopus-matrix-0 --ignore-not-found -o name ") ;;
  *" exec matrix-backup -c files -- sh -c "*" matrix-save /var/lib/tuwunel ")
    printf 'MATRIX' | gzip
    if [ -e "$C/nocopy" ]; then echo "command terminated" >&2; exit 1; fi ;;
  *" exec -i matrix-restore -c files -- sh -c "*" matrix-load /var/lib/tuwunel ")
    gzip -dc >"$C/matrix-loaded"; echo "matrix-load: loaded" ;;
  *" exec matrix-restore -c files -- sh -c "*" matrix-reset thopus /work/reset.toml ") ;;
  *" exec matrix-restore -c homeserver -- tuwunel --config /work/reset.toml --maintenance ")
    # The homeserver prints the password it sets.
    echo "Successfully reset the password: $SECRET_VALUE"
    if [ -e "$C/reset" ]; then exit 1; fi ;;
  *" wait --for=condition=complete job/thopus-matrix-restore-"*) if [ -e "$C/nojob" ]; then exit 1; fi ;;
  " get deployment gitea -o name ")
    [ -e "$C/gitea" ] || { echo "Error from server (NotFound)" >&2; exit 1; }
    echo deployment.apps/gitea ;;
  *" get deployment gitea -o jsonpath="*claimName*) echo gitea-data ;;
  *" get deployment gitea -o jsonpath="*image*) echo docker.gitea.com/gitea:1.27.3-rootless ;;
  *" exec deploy/gitea -c gitea -- gitea "*" dump "*) printf 'GITEA-DUMP' ;;
  *" exec -i gitea-restore -- sh -c "*)
    cat >"$C/loaded"
    echo "gitea-load: data in /var/lib/gitea/data, repositories in /var/lib/gitea/git/repositories"
    if [ -e "$C/dbserver" ]; then echo "database postgres"; fi ;;
  *" get crd -o json ") cat "$C/crds.json" ;;
  *" get "*".factory.thopus.io --all-namespaces -o json ")
    plural=${2%%.*}
    cat "$C/objects/$plural.json" 2>/dev/null || echo '{"items":[]}' ;;
  *" get units.factory.thopus.io --all-namespaces -o name ") cat "$C/units" 2>/dev/null|| true ;;
  " get namespace "*" -o json ")
    printf '{"metadata":{"name":"%s","uid":"u-%s","labels":{"kubernetes.io/metadata.name":"%s","factory.thopus.io/shared-secrets":"true"},"annotations":{"kubectl.kubernetes.io/last-applied-configuration":"{}","team":"shop"}}}\n' "$3" "$3" "$3" ;;
  " get namespace "*" -o name ")
    grep -qx "$3" "$C/namespaces" 2>/dev/null || { echo "Error from server (NotFound)" >&2; exit 1; }
    echo "namespace/$3" ;;
  *" get deployment -l control-plane=controller-manager -o name ")
    echo deployment.apps/thopus-controller-manager ;;
  *" get deployment -l control-plane=controller-manager -o jsonpath="*) echo thopus-0.33.1 ;;
  *" get deployment.apps/thopus-controller-manager -o jsonpath="*restore-replicas*) cat "$C/kept" 2>/dev/null|| true ;;
  *" get deployment.apps/thopus-controller-manager -o jsonpath={.spec.replicas} ") echo 2 ;;
  *" get deployment.apps/thopus-controller-manager -o json ")
    echo '{"spec":{"template":{"spec":{"containers":[{"name":"manager","args":["--leader-elect","--shared-secret=claude-credentials"]}]}}}}' ;;
  *" get pods -l "*) ;;
  " get deployments -o json ") cat "$C/deployments.json" 2>/dev/null || echo '{"items":[]}' ;;
  " rollout restart deployment/"*) if [ -e "$C/norestart" ]; then echo "Error from server (Forbidden)" >&2; exit 1; fi ;;
  *" get jobs -l app.kubernetes.io/name=seed -o json ") cat "$C/jobs.json" 2>/dev/null || echo '{"items":[]}' ;;
  *" apply "*"-f - " | *" create -f - ") { echo "--- ${ns:+-n $ns }$*"; cat; echo; } >>"$C/../applied" ;;
  *" patch "*"--patch-file="*)
    file=${args##*--patch-file=}; file=${file%% *}
    { echo "--- ${ns:+-n $ns }$*"; cat "$file"; echo; } >>"$C/../applied" ;;
  *" wait "* | *" scale "* | *" annotate "* | *" delete "* | *" rollout status "* | *" exec deploy/gitea "*) ;;
  *) echo "fake kubectl: unexpected call: $*" >&2; exit 1 ;;
esac
FAKE
chmod +x "$T/fakes/kubectl"

# The CRDs: the factory's and one of another group.
jq -n '{items: ([("agents", "crews", "gitproviders", "problems", "projects", "tasks", "units")
  | {spec: {group: "factory.thopus.io", names: {plural: .}}}] + [{spec: {group: "other.example.com", names: {plural: "widgets"}}}])}' \
  >"$C/crds.json"
# obj KIND NAME [EXTRA]: an object as the API server returns it, with what the
# server sets and an ownerReference.
obj() {
  local none='{}'
  jq -nc --arg kind "$1" --arg name "$2" --argjson extra "${3:-$none}" '{apiVersion: "factory.thopus.io/v1beta1",
    kind: $kind, metadata: {name: $name, namespace: "webshop", uid: ("uid-" + $name), resourceVersion: "42",
      generation: 3, creationTimestamp: "2026-12-01T00:00:00Z", managedFields: [{manager: "thopus"}],
      ownerReferences: [{apiVersion: "factory.thopus.io/v1beta1", kind: "Problem", name: "shop", uid: "uid-shop"}],
      annotations: {"kubectl.kubernetes.io/last-applied-configuration": "{}"}, labels: {app: "shop"}},
    spec: {}, status: {phase: "Ready", observedGeneration: 3}} * $extra'
}
list() { jq -s '{items: .}'; }
obj Project webshop | list >"$C/objects/projects.json"
obj GitProvider gitea '{"spec":{"credentialsSecretRef":{"name":"gitea-credentials"}}}' | list >"$C/objects/gitproviders.json"
obj Agent claude '{"spec":{"env":[{"name":"TOKEN","valueFrom":{"secretKeyRef":{"name":"claude-credentials","key":"token"}}}]}}' |
  list >"$C/objects/agents.json"
obj Problem shop | list >"$C/objects/problems.json"
{ obj Unit orders-api '{"status":{"scaffoldedFrom":"python-fastapi@v1"}}'
  obj Unit going-away '{"metadata":{"deletionTimestamp":"2026-12-09T00:00:00Z"}}'; } | list >"$C/objects/units.json"
obj Crew orders-cli | list >"$C/objects/crews.json"
obj Task add-crop '{"status":{"phase":"Implementing","round":1,"sandbox":"add-crop-r1-implement"}}' | list >"$C/objects/tasks.json"
echo '{"items":[{"metadata":{"name":"other"}}]}' >"$C/statefulsets.json"
touch "$C/gitea"
jq -n '{items: [
  {metadata: {name: "seed-1", creationTimestamp: "2026-12-01T00:00:00Z", labels: {"app.kubernetes.io/name": "seed"}},
   spec: {template: {spec: {containers: [{name: "seed", image: "seed:old"}]}}}},
  {metadata: {name: "seed-2", creationTimestamp: "2026-12-02T00:00:00Z",
     labels: {"app.kubernetes.io/name": "seed", "batch.kubernetes.io/controller-uid": "x", "controller-uid": "x"}},
   spec: {selector: {matchLabels: {"controller-uid": "x"}}, manualSelector: false,
     template: {metadata: {labels: {"controller-uid": "x", "job-name": "seed-2", "app.kubernetes.io/name": "seed"}},
       spec: {containers: [{name: "seed", image: "seed:new"}]}}}}]}' >"$C/jobs.json"
# The Deployments of Gitea's namespace, as the chart labels them: only the pod
# template says that it is a shared CI runner.
jq -n '{items: [("gitea", "gitea-runner-base", "gitea-runner-go", "other")
  | {metadata: {name: ., labels: {"app.kubernetes.io/name": .}}, spec: {template: {metadata: {labels:
      ({"app.kubernetes.io/name": .} + if startswith("gitea-runner-") then {"app.kubernetes.io/component": "ci-runner"} else {} end)}}}}]}' \
  >"$C/deployments.json"

run() {
  : >"$T/log"
  : >"$T/applied"
  env PATH="$T/fakes:$PATH" THOPUS_RESTORE_WAIT=5 "$@" >"$T/out" 2>&1
}

# --- The backup.
B=$T/backup
run "$BACKUP" --to "$B"
check "the backup exits 0" "$?" 0
check "it dumps Gitea from its running pod with the dump's arguments" \
  "$(grep -c '^kubectl -n gitea exec deploy/gitea -c gitea -- gitea --config /var/lib/gitea/custom/conf/app.ini dump --type tar.gz --file - --quiet --tempdir /tmp$' "$T/log")" 1
check "and keeps what it wrote" "$(cat "$B/gitea-dump.tar.gz")" GITEA-DUMP
check "it reads only the factory's kinds" "$(grep -c 'widgets' "$T/log")" 0
check "every object but the one being deleted is in objects.json" \
  "$(jq -r '[.items[] | .kind + "/" + .metadata.name] | join(" ")' "$B/objects.json")" \
  "Agent/claude Crew/orders-cli GitProvider/gitea Problem/shop Project/webshop Task/add-crop Unit/orders-api"
check "without uid, resourceVersion and ownerReferences, nor what else the API server sets" \
  "$(jq '[.items[].metadata | (.uid, .resourceVersion, .ownerReferences, .managedFields, .creationTimestamp, .generation,
     .annotations)] | map(select(. != null)) | length' "$B/objects.json")" 0
check "with their labels" "$(jq -r '[.items[].metadata.labels.app] | unique | join(",")' "$B/objects.json")" shop
check "with their status" "$(jq -c '.items[] | select(.kind == "Task") | .status' "$B/objects.json")" \
  '{"phase":"Implementing","observedGeneration":3,"round":1,"sandbox":"add-crop-r1-implement"}'
check "with their namespaces, labels kept and the server's dropped" \
  "$(jq -c '.items[] | .metadata' "$B/namespaces.json")" \
  '{"name":"webshop","labels":{"factory.thopus.io/shared-secrets":"true"},"annotations":{"team":"shop"}}'
check "it lists the Secrets the objects name, and where" "$(cat "$B/secrets-named.tsv")" \
  "$(printf 'webshop/claude-credentials\tAgent/claude spec.env.0.valueFrom.secretKeyRef.name\nwebshop/gitea-credentials\tGitProvider/gitea spec.credentialsSecretRef.name')"
check "and those in the install's namespaces, by name and type, but no ServiceAccount's or Helm's" \
  "$(cut -f1 "$B/secrets-present.tsv" | tr '\n' ' ')" "gitea/claude-credentials thopus-system/claude-credentials webshop/claude-credentials "
check "it never asks for a Secret with its data" "$(grep -c 'get secret.* -o' "$T/log")" 0
check "and no file of the backup holds a Secret's value" "$(grep -rlc "$SECRET_VALUE" "$B" | wc -l | tr -d ' ')" 0
check "backup.txt names the release" "$(sed -n 's/^release: //p' "$B/backup.txt")" thopus-0.33.1

run "$BACKUP" --to "$B"
check "a backup into a directory that isn't empty is refused" "$?" 1
check "and says so" "$(grep -c "$B is not empty" "$T/out")" 1

# --- #754: the chart's chat homeserver, as templates/chat makes it
# (test/chart/matrix_backup_754_test.go holds the pod made of it to the chart).
matrix_sts() { # matrix_sts SERVER ANNOTATIONS
  jq -n --arg server "$1" --argjson annotations "$2" '{items: [{metadata: {name: "thopus-matrix", annotations: $annotations,
      labels: {"app.kubernetes.io/name": "thopus-matrix"}},
    spec: {replicas: 1, template: {spec: {securityContext: {runAsUser: 65532},
      initContainers: [{name: "credentials", image: "seed:1"}],
      containers: [{name: "homeserver", image: "tuwunel:1", env: [{name: "TUWUNEL_SERVER_NAME", value: $server}]}]}}}}]}' \
    >"$C/statefulsets.json"
}
matrix_accounts() {
  jq -n '{metadata: {name: "thopus-matrix-accounts", labels: {app: "matrix", "controller-uid": "x"}, annotations: {"helm.sh/hook": "post-install"}},
    spec: {selector: {matchLabels: {"controller-uid": "x"}}, template: {metadata: {labels: {"controller-uid": "x"}}, spec: {containers: [
      {name: "accounts", image: "seed:1", env: [{name: "BOT", value: "thopus"}, {name: "TOKEN_SECRET", value: "matrix-bot"},
        {name: "NAMESPACES", value: "webshop apps"}, {name: "ACCOUNTS", value: "ada"},
        {name: "ACCOUNT_PREFIX", value: "thopus-matrix-account-"}]}]}}}}' >"$C/accounts.json"
}
matrix_sts thopus.internal '{}'
M=$T/chat-backup
run "$BACKUP" --to "$M"
check "#754: an install with the chat homeserver is backed up" "$?" 0
check "#754: with the homeserver's volume" "$(gzip -dc "$M/matrix-data.tar.gz")" MATRIX
check "#754: and all the rest" "$(jq '.items | length' "$M/objects.json")/$(cat "$M/gitea-dump.tar.gz")" 7/GITEA-DUMP
check "#754: backup.txt names its server" "$(sed -n 's/^matrix-server: //p' "$M/backup.txt")" thopus.internal
matrix_steps() { grep -o 'scale statefulset thopus-matrix --replicas=[0-9]\|get pods thopus-matrix-0\|exec .*matrix-backup\|delete pod matrix-backup --wait' "$T/log" | sed 's/^exec.*/copy/' | tr '\n' ';'; }
check "#754: copied while the homeserver is stopped, which then starts" "$(matrix_steps)" \
  "scale statefulset thopus-matrix --replicas=0;get pods thopus-matrix-0;copy;delete pod matrix-backup --wait;scale statefulset thopus-matrix --replicas=1;"
touch "$C/nocopy"
run "$BACKUP" --to "$T/chat-cut"
check "#754: a copy that fails fails the backup" "$?/$([ -e "$T/chat-cut/backup.txt" ] && echo whole || echo none)" 1/none
check "#754: and the homeserver starts again" "$(grep -c 'scale statefulset thopus-matrix --replicas=1' "$T/log")" 1
rm "$C/nocopy"
matrix_sts thopus.internal '{"factory.thopus.io/matrix-replicas": "1"}'
jq '.items[0].spec.replicas = 0' "$C/statefulsets.json" >"$T/sts" && mv "$T/sts" "$C/statefulsets.json"
run "$BACKUP" --to "$T/chat-again"
check "#754: a homeserver that a killed backup left stopped starts at the next one" \
  "$?/$(grep -c 'scale statefulset thopus-matrix --replicas=1' "$T/log")" 0/1

matrix_sts thopus.internal '{}'
matrix_accounts
run "$RESTORE" --from "$M"
check "#754: the restore brings the homeserver back" "$?/$(cat "$C/matrix-loaded")" 0/MATRIX
check "#754: loaded and the bot's password set while it is stopped" \
  "$(grep -o 'scale statefulset thopus-matrix --replicas=[0-9]\|matrix-load /var/lib/tuwunel\|tuwunel --config\|delete pod matrix-restore --wait' "$T/log" | tr '\n' ';')" \
  "scale statefulset thopus-matrix --replicas=0;matrix-load /var/lib/tuwunel;tuwunel --config;delete pod matrix-restore --wait;scale statefulset thopus-matrix --replicas=1;"
check "#754: the new install's tokens and first passwords are dropped" \
  "$(sed -n 's/^kubectl \(.*delete secret .*\) --ignore-not-found$/\1/p' "$T/log" | tr '\n' ';')" \
  "-n webshop delete secret matrix-bot;-n apps delete secret matrix-bot;-n thopus-system delete secret thopus-matrix-account-ada;"
job=$(sed -n '/^--- -n thopus-system create -f -$/,/^$/p' "$T/applied" | grep -v '^---')
check "#754: and the accounts Job runs again, no hook and with no old label" \
  "$(jq -c '[(.metadata.name | test("^thopus-matrix-restore-[0-9]+$")), .metadata.annotations, .metadata.labels, .spec.selector, .spec.template.metadata.labels]' <<<"$job")" \
  '[true,null,{"app":"matrix"},null,{}]'
check "#754: after they are dropped and before the objects" \
  "$([ "$(line 'delete secret thopus-matrix-account-ada')" -lt "$(line 'job/thopus-matrix-restore-')" ] &&
    [ "$(line 'job/thopus-matrix-restore-')" -lt "$(line 'apply --server-side')" ] && echo between)" between
check "#754: the password the homeserver prints is not shown" "$(grep -c "$SECRET_VALUE" "$T/out" "$T/log" | tr '\n' ' ')" "$T/out:0 $T/log:0 "
touch "$C/reset"
run "$RESTORE" --from "$M"
check "#754: a bot the copy doesn't have is left for the Job to make, and named" \
  "$?/$(grep -c 'did not set the password of its bot thopus' "$T/out")/$(grep -c "$SECRET_VALUE" "$T/out")" 0/1/0
touch "$C/nojob"
run "$RESTORE" --from "$M"
check "#754: and when that Job fails the operator stays stopped" \
  "$?/$(grep -c 'Job thopus-system/thopus-matrix-restore-.* did not complete' "$T/out")/$(grep -c 'scale deployment.apps/thopus-controller-manager --replicas=2' "$T/log")" 1/1/0
rm "$C/nojob"
rm "$C/reset"
# refused WHY PATTERN: the restore of $M stops before it changes anything.
refused() {
  run "$RESTORE" --from "$M"
  check "#754: $1 is refused before anything changes" \
    "$?/$(grep -c "$2" "$T/out")/$(grep -c ' \(scale\|apply\|patch\|create\|delete\|annotate\) ' "$T/log")" 1/1/0
}
rm "$C/accounts.json"
refused "an install with no accounts Job" 'no Job thopus-system/thopus-matrix-accounts'
matrix_sts other.example '{}'
refused "an install with another server name" 'is thopus.internal and this install.s is other.example'
echo '{"items":[]}' >"$C/statefulsets.json"
refused "an install without a homeserver" 'install with chat.homeserver.enabled'
cp "$M/matrix-data.tar.gz" "$T/whole.tar.gz"
head -c 12 "$T/whole.tar.gz" >"$M/matrix-data.tar.gz"
refused "a copy that is cut short" 'matrix-data.tar.gz is damaged'
matrix_sts thopus.internal '{}'
run "$RESTORE" --from "$B"
check "#754: a backup without a homeserver leaves the install's alone" "$?/$(grep -c 'thopus-matrix ' "$T/log")" 0/0
echo '{"items":[]}' >"$C/statefulsets.json"

# --- #754: a backup that would miss the chart's Gitea.
gitprovider() { obj GitProvider gitea "{\"spec\":{\"url\":\"$1\"}}" | list >"$C/objects/gitproviders.json"; }
cp "$C/objects/gitproviders.json" "$T/gitproviders.json"
rm "$C/gitea"
for url in http://gitea.git.svc.cluster.local:3000 http://gitea.git.svc:3000 https://gitea.git.svc; do
  gitprovider "$url"
  rm -rf "$T/missed"
  run "$BACKUP" --to "$T/missed"
  check "#754: with $url and no Gitea found the backup fails and writes nothing" \
    "$?/$([ -e "$T/missed" ] && echo written || echo none)/$(grep -c 'Give --gitea-namespace git' "$T/out")" 1/none/1
done
run "$BACKUP" --to "$T/own" --no-gitea
check "#754: --no-gitea says the person saves it" "$?/$(sed -n 's/^gitea: //p' "$T/own/backup.txt")" 0/none
touch "$C/gitea"
run "$BACKUP" --to "$T/missed"
check "#754: a Gitea found in another namespace than the GitProvider's is not it" "$?" 1
run "$BACKUP" --to "$T/named" --gitea-namespace git
check "#754: the named namespace is backed up" "$?/$(cat "$T/named/gitea-dump.tar.gz")" 0/GITEA-DUMP
rm "$C/gitea"
for url in https://git.example.com https://gitea.example.com http://gitlab.git.svc https://gitea.svc.example.com; do
  gitprovider "$url"
  rm -rf "$T/outside"
  run "$BACKUP" --to "$T/outside"
  check "#754: with the Git host $url there is no dump, and no failure" "$?" 0
done
cp "$T/gitproviders.json" "$C/objects/gitproviders.json"
touch "$C/gitea"

rm "$C/gitea"
run "$BACKUP" --to "$T/no-gitea"
check "with no Gitea in the cluster there is no dump" "$?/$([ -e "$T/no-gitea/gitea-dump.tar.gz" ] && echo dump || echo none)" 0/none
touch "$C/gitea"

# --- The restore of that backup.
printf 'webshop/gitea-credentials\n' >"$C/secrets"
run "$RESTORE" --from "$B"
check "the restore exits 0" "$?" 0
first_apply=$(line 'apply --server-side')
check "it scales the operator to zero before the first object" \
  "$([ "$(line 'scale deployment.apps/thopus-controller-manager --replicas=0')" -lt "$first_apply" ] && echo before)" before
check "keeping its replicas on it for a run again" \
  "$(grep -c 'annotate deployment.apps/thopus-controller-manager factory.thopus.io/restore-replicas=2 --overwrite' "$T/log")" 1
check "it stops Gitea before it loads the dump" \
  "$([ "$(line 'gitea scale deployment gitea --replicas=0')" -lt "$(line 'exec -i gitea-restore')" ] && echo before)" before
check "it loads the dump into Gitea's volume" "$(cat "$C/loaded")" GITEA-DUMP
check "from a pod of Gitea's image on Gitea's claim" \
  "$(sed -n '/^--- .*-n gitea apply -f -$/,/^$/p' "$T/applied" | grep -v '^---' | jq -r '.spec.containers[0].image + " " + .spec.volumes[0].persistentVolumeClaim.claimName')" \
  "docker.gitea.com/gitea:1.27.3-rootless gitea-data"
check "and starts Gitea again" "$(grep -c 'gitea scale deployment gitea --replicas=1' "$T/log")" 1
seed=$(sed -n '/^--- .*-n gitea create -f -$/,/^$/p' "$T/applied" | grep -v '^---')
check "it runs the newest seed Job again under a new name" \
  "$(jq -r '(.metadata.name | test("^seed-restore-[0-9]+$")|tostring) + " " + .spec.template.spec.containers[0].image' <<<"$seed")" "true seed:new"
check "without the old Job's selector and controller labels" \
  "$(jq -c '[.spec.selector, .spec.manualSelector, .metadata.labels."controller-uid", .spec.template.metadata.labels."job-name"]' <<<"$seed")" \
  "[null,null,null,null]"
check "before the objects" "$([ "$(line 'wait --for=condition=complete job/seed-restore-')" -lt "$first_apply" ] && echo before)" before
check "#694: it restarts the shared CI runners, and nothing else" \
  "$(sed -n 's/^kubectl -n gitea rollout restart //p' "$T/log" | tr '\n' ' ')" "deployment/gitea-runner-base deployment/gitea-runner-go "
check "#694: once the seed has stored their new token" \
  "$([ "$(line 'rollout restart')" -gt "$(line 'wait --for=condition=complete job/seed-restore-')" ] && echo after)" after
order=$(grep -o '^--- \(apply --server-side\|-n webshop patch [a-z]*\.factory\.thopus\.io [a-z-]*\)' "$T/applied" |
  sed 's/^--- -n webshop patch \([a-z]*\)\.factory\.thopus\.io \(.*\)/status \1\/\2/')
applied=$(sed -n '/^--- apply --server-side/,/^$/p' "$T/applied" | grep -v '^---' | grep . | jq -r '.kind + "/" + .metadata.name' | tr '\n' ' ')
check "it applies the objects parents first" "$applied" \
  "Project/webshop Agent/claude GitProvider/gitea Problem/shop Unit/orders-api Crew/orders-cli Task/add-crop "
check "without their status" "$(sed -n '/^--- apply --server-side/,/^$/p' "$T/applied" | grep -v '^---' | grep . | jq -s 'map(.status) | map(select(. != null)) | length')" 0
check "each followed by its status through the status subresource" "$(grep -c '^status ' <<<"$order")" 7
check "right after it" "$(sed -n '1,2p' <<<"$order" | tr '\n' ' ')" "--- apply --server-side status project/webshop "
check "the whole status" \
  "$(sed -n '/patch task.factory.thopus.io add-crop --subresource=status --type=json/{n;p}' "$T/applied")" \
  '[{"op":"add","path":"/status","value":{"phase":"Implementing","observedGeneration":3,"round":1,"sandbox":"add-crop-r1-implement"}}]'
check "it scales the operator back after the last status" \
  "$([ "$(line 'scale deployment.apps/thopus-controller-manager --replicas=2')" -gt "$(line 'patch task.factory.thopus.io add-crop')" ] && echo after)" after
check "and drops the replicas it kept" "$(grep -c 'annotate deployment.apps/thopus-controller-manager factory.thopus.io/restore-replicas-' "$T/log")" 1
check "it makes the namespace the cluster lacks" "$(grep -c '^--- create -f -$' "$T/applied")" 1
check "it names a Secret the objects name that the cluster lacks" \
  "$(grep -c 'webshop/claude-credentials (Agent/claude spec.env.0.valueFrom.secretKeyRef.name)' "$T/out")" 1
check "and not one it has" "$(grep -c 'webshop/gitea-credentials (' "$T/out")" 0
check "it never asks for a Secret with its data" "$(grep -c 'get secret.* -o' "$T/log")" 0

# #685: two Agents of a project on the shared token, which only the operator's
# namespace has, and one of a project with a credential of its own.
S=$T/shared
cp -r "$B" "$S"
printf '%s\tAgent/%s spec.credentialsSecretRef.name\n' webshop/claude-credentials claude \
  webshop/claude-credentials reviewer own/claude-credentials claude >"$S/secrets-named.tsv"
jq '.items += [{apiVersion: "v1", kind: "Namespace", metadata: {name: "own", labels: {}}}]' "$B/namespaces.json" >"$S/namespaces.json"
echo thopus-system/claude-credentials >"$C/secrets"
run "$RESTORE" --from "$S"
check "#685: a project on the shared token lacks no Secret, one with its own does" \
  "$?/$(grep '^  .*claude-credentials (' "$T/out")" "0/  own/claude-credentials (Agent/claude spec.credentialsSecretRef.name)"
: >"$C/secrets"
run "$RESTORE" --from "$S"
check "#685: without the shared token it asks for it once, in the operator's namespace" \
  "$(grep -c '^  thopus-system/claude-credentials (the Agents, through the model proxy)$' "$T/out")/$(grep -c 'webshop/claude-credentials' "$T/out")" 1/0
printf 'webshop/gitea-credentials\n' >"$C/secrets"

echo webshop >"$C/namespaces"
run "$RESTORE" --from "$B"
check "a namespace the cluster has is left alone" "$(grep -c '^--- create -f -$' "$T/applied")" 0

echo unit.factory.thopus.io/orders-api >"$C/units"
run "$RESTORE" --from "$B"
check "an install that holds Units is refused" "$?" 1
check "and says why" "$(grep -c 'already holds Units' "$T/out")" 1
check "before the operator is touched" "$(grep -c ' scale ' "$T/log")" 0
run "$RESTORE" --from "$B" --force
check "--force runs it again" "$?" 0
echo 2 >"$C/kept"
run "$RESTORE" --from "$B" --force
check "a run again after a failed one takes the replicas it kept, not the zero it left" \
  "$(grep -c 'annotate deployment.apps/thopus-controller-manager factory.thopus.io/restore-replicas=' "$T/log")/$(grep -c 'scale deployment.apps/thopus-controller-manager --replicas=2' "$T/log")" 0/1
rm -f "$C/units" "$C/kept"

touch "$C/dbserver"
run "$RESTORE" --from "$B"
check "with a database server it stops after the files" "$?" 3
check "and says to load gitea-db.sql" "$(grep -c 'Load gitea-db.sql into the empty database' "$T/out")" 1
check "with Gitea and the operator stopped" "$(grep -c 'scale .*--replicas=[12]' "$T/log")" 0
run "$RESTORE" --from "$B" --gitea-db-loaded
check "--gitea-db-loaded goes on" "$?" 0
rm -f "$C/dbserver"

touch "$C/norestart"
run "$RESTORE" --from "$B"
check "#694: a runner that can't be restarted doesn't stop the restore" \
  "$?/$(grep -c 'scale deployment.apps/thopus-controller-manager --replicas=2' "$T/log")" 0/1
check "#694: and the restore says how to do it" \
  "$(grep -c 'run: kubectl -n gitea rollout restart deployment/gitea-runner-go$' "$T/out")" 1
rm -f "$C/norestart"
mv "$C/deployments.json" "$C/no-deployments.json"
run "$RESTORE" --from "$B"
check "#694: an install without shared runners is restored too" "$?/$(grep -c 'rollout restart' "$T/log")" 0/0
mv "$C/no-deployments.json" "$C/deployments.json"

U=$T/unknown
cp -r "$B" "$U"
jq '.items += [{apiVersion: "factory.thopus.io/v1beta1", kind: "Widget", metadata: {name: "w", namespace: "webshop"}}]' \
  "$B/objects.json" >"$U/objects.json"
run "$RESTORE" --from "$U"
check "a kind restore.sh has no place for is refused" "$?" 1
check "by name" "$(grep -c 'kinds restore.sh has no place for: Widget' "$T/out")" 1
check "before anything changes" "$(grep -c ' \(scale\|apply\|patch\|create\) ' "$T/log")" 0

# Across an API break (#616): the notes of v0.33.0 restore a copy of the
# backup with the Gitea dump and none of the objects. Gitea comes back, and
# no object is applied.
G=$T/gitea-only
cp -r "$B" "$G"
jq '.items = []' "$B/objects.json" >"$G/objects.json"
run "$RESTORE" --from "$G"
check "#616: a restore with no objects exits 0" "$?" 0
check "#616: and loads the Gitea dump" "$(cat "$C/loaded")" GITEA-DUMP
check "#616: and applies no object" "$(grep -c '^--- apply --server-side' "$T/applied")" 0

# --- The load itself, on a volume that is a folder here (#694).
# shellcheck disable=SC2016 # expanded by the bash that runs it
load_script=$(bash -c '. "$1"; printf "%s" "$GITEA_LOAD_SCRIPT"' _ "$ROOT/deploy/dedicated/lib.sh")
REAL_MV=$(command -v mv) REAL_CP=$(command -v cp)
mkdir -p "$T/loadbin"
# cp of a tree finds the volume full. mv fails at the call that $T/mv-fails
# names, or kills the load there when $T/mv-kills is there.
cat >"$T/loadbin/cp" <<FAKE
#!/bin/sh
case \$1 in -*) echo "cp: No space left on device" >&2; exit 1 ;; esac
exec "$REAL_CP" "\$@"
FAKE
cat >"$T/loadbin/mv" <<FAKE
#!/bin/sh
echo x >>"$T/mv-calls"
if [ "\$(wc -l <"$T/mv-calls" | tr -d ' ')" = "\$(cat "$T/mv-fails" 2>/dev/null)" ]; then
  if [ -e "$T/mv-kills" ]; then kill -9 "\$PPID"; fi
  echo "mv: Input/output error" >&2; exit 1
fi
case \$1 in "$T/volume" | "$T/volume/lost+found") echo "mv: can't rename '\$1': Permission denied" >&2; exit 1 ;; esac
exec "$REAL_MV" "\$@"
FAKE
chmod +x "$T/loadbin/cp" "$T/loadbin/mv"
# The dump: a data file, a repository and an app.ini.
mkdir -p "$T/dump/data/packages" "$T/dump/repos/acme/shop.git"
echo new >"$T/dump/data/packages/a"
echo new >"$T/dump/data/gitea.db"
echo new >"$T/dump/repos/acme/shop.git/HEAD"
echo sql >"$T/dump/gitea-db.sql"
# volume REPOS: a new install's volume with its repositories in REPOS, and the
# dump of an install laid out the same. With REPOS root/DIR the data is the
# volume's own root, as in the chart's Gitea, which nothing can rename.
volume() {
  V=$T/volume
  rm -rf "$V" "$T/mv-calls" "$T/mv-fails" "$T/mv-kills"
  local data=$V/data repos=$V/${1#root/}
  mkdir -p "$V/custom/conf" "$V/data" "$repos/acme/old.git"
  echo old >"$V/data/gitea.db"
  echo old >"$repos/acme/old.git/HEAD"
  if [ "$1" != "${1#root/}" ]; then data=$V; mkdir -p "$V/lost+found"; echo old >"$V/.hidden"; fi
  printf '; old\n[server]\nAPP_DATA_PATH = %s\n[repository]\nROOT = %s\n[database]\nDB_TYPE = sqlite3\n' \
    "$data" "$repos" >"$V/custom/conf/app.ini"
  sed 's/^; old/; new/' "$V/custom/conf/app.ini" >"$T/dump/app.ini"
  tar -czf "$T/dump.tar.gz" -C "$T/dump" app.ini data gitea-db.sql repos
}
load() {
  # In a shell of its own, so that a kill is the load's alone.
  (PATH="$T/loadbin:$PATH" sh -c "$load_script" gitea-load "$V" "$V/custom/conf/app.ini" <"$1") >"$T/load.out" 2>&1
}
# held: every file of the volume with its first line.
held() { (cd "$V" && find . -type f | LC_ALL=C sort | while read -r f; do echo "$f=$(head -1 "$f")"; done | tr '\n' ' '); }
for repos in git/repositories data/gitea-repositories root/git/repositories root/gitea-repositories; do
  volume "$repos"
  before=$(held)
  # At the root, the dump's data/ is what the volume held.
  in=data/ issue='#694'
  case $repos in root/*) in='' issue='#361' ;; esac
  after=$( { echo "./custom/conf/app.ini=; new"; echo "./${in}gitea.db=new"; echo "./${in}packages/a=new"
    echo "./${repos#root/}/acme/shop.git/HEAD=new"; } | LC_ALL=C sort | tr '\n' ' ')
  load "$T/dump.tar.gz"
  check "$issue: with $repos, the load makes no second copy of the data" "$?" 0
  check "$issue: with $repos, the volume holds the dump's files and no others" "$(held)" "$after"
  moves=$(wc -l <"$T/mv-calls" | tr -d ' ')
  load "$T/dump.tar.gz"
  check "$issue: with $repos, a second load gives the same" "$?/$(held)" "0/$after"

  bad_fail="" bad_kill="" bad_again=""
  for n in $(seq "$moves"); do
    volume "$repos"
    echo "$n" >"$T/mv-fails"
    load "$T/dump.tar.gz" && bad_fail="$bad_fail $n:passed"
    rm -rf "$V/.thopus-restore" "$V/custom/conf/app.ini.thopus-new"
    [ "$(held)" = "$before" ] || bad_fail="$bad_fail $n:$(held)"
    volume "$repos"
    echo "$n" >"$T/mv-fails"
    touch "$T/mv-kills"
    load "$T/dump.tar.gz" 2>/dev/null # bash's word that it was killed
    rm -f "$T/mv-fails"
    # The next run finds a broken dump: what was there is whole again, or, when
    # the kill came at the last step, what the dump held.
    echo broken >"$T/broken.tar.gz"
    load "$T/broken.tar.gz" && bad_kill="$bad_kill $n:passed"
    rm -rf "$V/.thopus-restore" "$V/custom/conf/app.ini.thopus-new"
    case $(held) in
      "$before" | "${after/app.ini=; new/app.ini=; old}") ;;
      *) bad_kill="$bad_kill $n:$(held)" ;;
    esac
    load "$T/dump.tar.gz" && [ "$(held)" = "$after" ] || bad_again="$bad_again $n:$(held)"
  done
  check "$issue: with $repos, a load that fails at any of its $moves moves leaves what was there" "$bad_fail" ""
  check "$issue: with $repos, one that is killed there does so at the next run" "$bad_kill" ""
  check "$issue: with $repos, and a run again after that loads the dump" "$bad_again" ""

  # The run that puts it back may be killed too (#361).
  bad_twice=""
  for n in $(seq "$moves"); do
    for m in $(seq "$n"); do
      volume "$repos"
      touch "$T/mv-kills"
      for at in "$n" "$m"; do
        rm -f "$T/mv-calls"
        echo "$at" >"$T/mv-fails"
        if [ "$at" = "$n" ]; then load "$T/dump.tar.gz" 2>/dev/null; else load "$T/broken.tar.gz" 2>/dev/null; fi
      done
      rm -f "$T/mv-fails"
      load "$T/broken.tar.gz"
      rm -rf "$V/.thopus-restore" "$V/custom/conf/app.ini.thopus-new"
      case $(held) in
        "$before" | "${after/app.ini=; new/app.ini=; old}") ;;
        *) bad_twice="$bad_twice $n,$m:$(held)" ;;
      esac
    done
  done
  check "$issue: with $repos, killed again while it puts that back, it still does" "$bad_twice" ""
  case $repos in root/*)
    volume "$repos"
    load "$T/dump.tar.gz"
    check "$issue: with $repos, only the volume's own lost+found stays, and nothing of the load" \
      "$(cd "$V" && ls -A | LC_ALL=C sort | tr '\n' ' ')" "$(printf '%s\n' custom gitea.db lost+found packages "$(cut -d/ -f2 <<<"$repos")" | LC_ALL=C sort | tr '\n' ' ')" ;;
  esac

  volume "$repos"
  head -c 100 "$T/dump.tar.gz" >"$T/cut.tar.gz"
  load "$T/cut.tar.gz"
  rc=$?
  rm -rf "$V/.thopus-restore"
  check "$issue: with $repos, a dump that is cut short changes nothing" "$((rc > 0))/$(held)" "1/$before"
done

# --- #754: the same of the homeserver's volume, whose root nothing can rename,
# so each entry moves by itself.
# shellcheck disable=SC2016 # expanded by the bash that runs it
matrix_load=$(bash -c '. "$1"; printf "%s" "$MATRIX_LOAD_SCRIPT"' _ "$ROOT/deploy/dedicated/lib.sh")
# shellcheck disable=SC2016 # expanded by the bash that runs it
matrix_save=$(bash -c '. "$1"; printf "%s" "$MATRIX_SAVE_SCRIPT"' _ "$ROOT/deploy/dedicated/lib.sh")
mkdir -p "$T/old-matrix/media" "$T/old-matrix/lost+found" "$T/matrix/media"
for f in CURRENT 000001.sst media/a; do echo new >"$T/matrix/$f"; done
for f in CURRENT 000009.sst .hidden media/b; do echo old >"$T/old-matrix/$f"; done
matrix_volume() {
  V=$T/volume
  rm -rf "$V" "$T/mv-calls" "$T/mv-fails" "$T/mv-kills"
  cp -R "$T/old-matrix" "$V"
}
mload() { (PATH="$T/loadbin:$PATH" sh -c "$matrix_load" matrix-load "$V" <"$1") >"$T/load.out" 2>&1; }
settled() { rm -rf "$V/.thopus-restore"; held; }
sh -c "$matrix_save" matrix-save "$T/matrix" >"$T/matrix.tar.gz"
check "#754: the homeserver's volume is copied" "$?" 0
matrix_volume
before=$(held)
after="./000001.sst=new ./CURRENT=new ./media/a=new "
sh -c "$matrix_save" matrix-save "$V" >"$T/own.tar.gz"
check "#754: without lost+found, and with what is hidden" \
  "$(tar -tzf "$T/own.tar.gz" | grep -v '/$' | LC_ALL=C sort | tr '\n' ' ')" "./.hidden ./000009.sst ./CURRENT ./media/b "
mload "$T/matrix.tar.gz"
check "#754: the load leaves the copy's files and no others" "$?/$(held)" "0/$after"
moves=$(wc -l <"$T/mv-calls" | tr -d ' ')
bad_fail="" bad_kill="" bad_again=""
for n in $(seq "$moves"); do
  matrix_volume
  echo "$n" >"$T/mv-fails"
  mload "$T/matrix.tar.gz" && bad_fail="$bad_fail $n:passed"
  [ "$(settled)" = "$before" ] || bad_fail="$bad_fail $n:$(held)"
  matrix_volume
  echo "$n" >"$T/mv-fails"
  touch "$T/mv-kills"
  mload "$T/matrix.tar.gz" 2>/dev/null
  rm -f "$T/mv-fails"
  if [ -e "$V/.thopus-old" ]; then
    sh -c "$matrix_save" matrix-save "$V" >/dev/null 2>&1 && bad_kill="$bad_kill $n:copied"
  fi
  mload "$T/broken.tar.gz" && bad_kill="$bad_kill $n:passed"
  [ "$(settled)" = "$before" ] || bad_kill="$bad_kill $n:$(held)"
  mload "$T/matrix.tar.gz" && [ "$(held)" = "$after" ] || bad_again="$bad_again $n:$(held)"
done
check "#754: a load that fails at any of its $moves moves leaves what was there" "$bad_fail" ""
check "#754: one that is killed there does so at the next run, and no backup copies it before" "$bad_kill" ""
check "#754: and a run again after that loads the copy" "$bad_again" ""
# The run that puts it back may be killed too.
bad_twice=""
for n in $(seq "$moves"); do
  for m in $(seq "$n"); do
    matrix_volume
    touch "$T/mv-kills"
    for at in "$n" "$m"; do
      rm -f "$T/mv-calls"
      echo "$at" >"$T/mv-fails"
      if [ "$at" = "$n" ]; then mload "$T/matrix.tar.gz" 2>/dev/null; else mload "$T/broken.tar.gz" 2>/dev/null; fi
    done
    rm -f "$T/mv-fails"
    mload "$T/broken.tar.gz"
    [ "$(settled)" = "$before" ] || bad_twice="$bad_twice $n,$m:$(held)"
  done
done
check "#754: killed again while it puts that back, it still does" "$bad_twice" ""
matrix_volume
head -c 100 "$T/matrix.tar.gz" >"$T/cut.tar.gz"
mload "$T/cut.tar.gz"
check "#754: a copy that is cut short changes nothing" "$(($? > 0))/$(settled)" "1/$before"

# Every kind the operator serves has a place in the restore's order.
ranks=$(bash -c '. "$1"; printf "%s" "$KIND_RANKS"' _ "$ROOT/deploy/dedicated/lib.sh")
kinds=$(sed -n 's/^ *kind: //p' "$ROOT/PROJECT" | sort -u)
check "every kind in PROJECT has a place in the restore's order" \
  "$(for kind in $kinds; do jq -e --arg k "$kind" 'has($k)' <<<"$ranks" >/dev/null || echo "$kind"; done | tr '\n' ' ')" ""

check "#685: they run under bash 3.2: no associative array, mapfile or case conversion" \
  "$(cat "$BACKUP" "$RESTORE" "$ROOT/deploy/dedicated/lib.sh" | grep -c 'declare -A\|mapfile\|readarray\|\${[a-zA-Z_]*,,}\|\${[a-zA-Z_]*^^}')" 0

exit $fail
