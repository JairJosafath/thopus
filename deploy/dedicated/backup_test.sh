#!/usr/bin/env bash
# Tests for deploy/dedicated/backup.sh and restore.sh (#615), with kubectl
# faked: the backup writes every factory.thopus.io object with its status and
# without uid, resourceVersion and ownerReferences; it never reads or writes a
# Secret's data, and lists the Secrets by name; the restore applies the
# objects parents first, each followed by its status through the status
# subresource, with the operator scaled to zero meanwhile and back after; it
# loads the Gitea dump with Gitea stopped and runs the seed again; it refuses,
# before it changes anything, a chat homeserver, a kind it has no place for and
# an install that already holds Units; and every kind in PROJECT has a place.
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
  *" get statefulsets "*) cat "$C/statefulsets" 2>/dev/null|| true ;;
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
  *" get pods -l "*) ;;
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
  jq -nc --arg kind "$1" --arg name "$2" --argjson extra "${3:-{\}}" '{apiVersion: "factory.thopus.io/v1beta1",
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
: >"$C/statefulsets"
touch "$C/gitea"
jq -n '{items: [
  {metadata: {name: "seed-1", creationTimestamp: "2026-12-01T00:00:00Z", labels: {"app.kubernetes.io/name": "seed"}},
   spec: {template: {spec: {containers: [{name: "seed", image: "seed:old"}]}}}},
  {metadata: {name: "seed-2", creationTimestamp: "2026-12-02T00:00:00Z",
     labels: {"app.kubernetes.io/name": "seed", "batch.kubernetes.io/controller-uid": "x", "controller-uid": "x"}},
   spec: {selector: {matchLabels: {"controller-uid": "x"}}, manualSelector: false,
     template: {metadata: {labels: {"controller-uid": "x", "job-name": "seed-2", "app.kubernetes.io/name": "seed"}},
       spec: {containers: [{name: "seed", image: "seed:new"}]}}}}]}' >"$C/jobs.json"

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

echo "thopus-matrix thopus-matrix" >"$C/statefulsets"
run "$BACKUP" --to "$T/chat-backup"
check "a chat homeserver is refused" "$?" 1
check "by name" "$(grep -c 'the chat homeserver StatefulSet thopus-system/thopus-matrix' "$T/out")" 1
check "before anything is written" "$([ -e "$T/chat-backup" ] && echo written || echo none)" none
: >"$C/statefulsets"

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

echo "thopus-matrix thopus-matrix" >"$C/statefulsets"
run "$RESTORE" --from "$B"
check "the restore refuses a chat homeserver too" "$?/$(grep -c ' scale ' "$T/log")" 1/0
: >"$C/statefulsets"

# Every kind the operator serves has a place in the restore's order.
ranks=$(bash -c '. "$1"; printf "%s" "$KIND_RANKS"' _ "$ROOT/deploy/dedicated/lib.sh")
kinds=$(sed -n 's/^ *kind: //p' "$ROOT/PROJECT" | sort -u)
check "every kind in PROJECT has a place in the restore's order" \
  "$(for kind in $kinds; do jq -e --arg k "$kind" 'has($k)' <<<"$ranks" >/dev/null || echo "$kind"; done | tr '\n' ' ')" ""

exit $fail
