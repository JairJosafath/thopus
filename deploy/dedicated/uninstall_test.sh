#!/usr/bin/env bash
# Tests for deploy/dedicated/uninstall.sh (#938), with kubectl and helm faked and
# a cluster kept in files. It says what goes, what can't be made again and what
# stays; without the word it asks for it changes nothing; confirmed, it removes
# the release alone, or with --delete-data everything of thopus in the order that
# lets the operator clean up; it ends, changing nothing, where it can't ask the
# cluster or would delete what isn't this install's.
# Run: deploy/dedicated/uninstall_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
UNINSTALL=$ROOT/deploy/dedicated/uninstall.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The cluster, in $S: release (its name), crds, projects (their namespaces),
# pvcs (release-namespace/release-name namespace size), operators (their
# namespaces), available (the operator's replicas), namespaces/<ns>, each with
# the names of its Secrets; broken (a call that fails, by its words). Each fake logs
# "<tool> <args>" in $T/log, the --context taken off once it is checked.
S=$T/cluster
mkdir -p "$T/fakes"
cat >"$T/fakes/kubectl" <<FAKE
#!/usr/bin/env bash
if [ "\$*" = "config current-context" ]; then echo fake-context; exit 0; fi
if [ "\$1" = --context ]; then [ "\$2" = "\$(cat "$S/context")" ] || echo "wrong context \$2" >>"$T/log"; shift 2; else echo "no context" >>"$T/log"; fi
echo "kubectl \$*" >>"$T/log"
if [ -s "$S/broken" ] && grep -qF -- "\$(cat "$S/broken")" <<<"\$*"; then echo "refused" >&2; exit 1; fi
ns=
if [ "\$1" = -n ]; then ns=\$2; shift 2; fi
case "\$*" in
  "config view "*) echo https://cluster.example:6443 ;;
  "get crd -o name") cat "$S/crds"; echo customresourcedefinition.apiextensions.k8s.io/sandboxes.agents.x-k8s.io ;;
  "get projects.factory.thopus.io -A -o jsonpath="*) cat "$S/projects" ;;
  "get projects.factory.thopus.io -A -o name") sed 's|^|project.factory.thopus.io/|' "$S/projects" ;;
  "get pvc -A "*) cat "$S/pvcs" ;;
  "get pvc -o name") [ "\$ns" != thopus-system ] || cat "$S/matrix" ;;
  "get deployment -A "*) cat "$S/operators" ;;
  "get deployment -l control-plane=controller-manager "*) cat "$S/available" ;;
  "get namespace "*" -o name --ignore-not-found") [ ! -e "$S/namespaces/\$3" ] || echo "namespace/\$3" ;;
  "get secrets -o name") sed 's|^|secret/|' "$S/namespaces/\$ns" ;;
  "delete namespace "*) rm -f "$S/namespaces/\$3"; grep -vxF "\$3" "$S/projects" >"$S/p"; mv "$S/p" "$S/projects" ;;
  "delete customresourcedefinition"*) : >"$S/crds" ;;
esac
exit 0
FAKE
cat >"$T/fakes/helm" <<FAKE
#!/usr/bin/env bash
[ "\$1" = --kube-context ] && [ "\$2" = "\$(cat "$S/context")" ] && shift 2 || echo "helm: wrong context" >>"$T/log"
echo "helm \$*" >>"$T/log"
if [ -s "$S/broken" ] && grep -qF -- "\$(cat "$S/broken")" <<<"\$*"; then echo "refused" >&2; exit 1; fi
case "\$1" in
  list) [ "\$3" != "\$(cat "$S/release-ns")" ] || cat "$S/release" ;;
  uninstall) : >"$S/release"; : >"$S/operators" ;;
esac
exit 0
FAKE
chmod +x "$T/fakes"/*

fresh() {
  rm -rf "$S"
  mkdir -p "$S/namespaces"
  echo fake-context >"$S/context"
  echo thopus >"$S/release"
  echo thopus-system >"$S/release-ns"
  echo thopus-system >"$S/operators"
  echo 2 >"$S/available"
  printf 'customresourcedefinition.apiextensions.k8s.io/%s.factory.thopus.io\n' projects units tasks >"$S/crds"
  printf '%s\n' webshop billing >"$S/projects"
  printf '%s\n' "/ other-gitea 5Gi" "thopus-system/thopus gitea 50Gi" >"$S/pvcs"
  echo persistentvolumeclaim/data-thopus-matrix-0 >"$S/matrix"
  printf '%s\n' claude-credentials sh.helm.release.v1.thopus.v1 thopus-ui-oidc >"$S/namespaces/thopus-system"
  echo thopus-gitea-oidc >"$S/namespaces/gitea"
  echo git-token >"$S/namespaces/webshop"
  : >"$S/namespaces/billing"
}
# uninstall ANSWER ARGS...
uninstall() {
  local answer=$1
  shift
  : >"$T/log"
  printf '%s' "${answer:+$answer
}" | env -u THOPUS_NAMESPACE -u THOPUS_CONTEXT PATH="$T/fakes:$PATH" "$UNINSTALL" "$@" >"$T/out" 2>&1
}
# writes: the calls that change the cluster, in order.
writes() { grep -E '^(kubectl (-n [^ ]* )?(delete|patch|create|apply|scale|annotate)|helm uninstall) ?' "$T/log"; }
none() { writes | wc -l | tr -d ' '; }
# part FROM TO: what it said between two lines.
part() { sed -n "/^$1/,/^$2/p" "$T/out"; }

# --- The release alone ------------------------------------------------------

fresh
uninstall ""
check "without an answer it ends" "$?/$(grep -c '^uninstall.sh: not confirmed; nothing was changed$' "$T/out")" 1/1
check "and changes nothing" "$(none)" 0
check "it says the cluster" "$(grep -c '^Cluster  https://cluster.example:6443 (context fake-context)$' "$T/out")" 1
check "it says what goes" "$(part 'This goes' 'This can' | grep -c 'the operator, the UI, the model proxy, thopus-chat')" 1
check "that nothing goes that can't be made again" "$(part 'This can' 'This stays' | grep -c '^  - ')/$(grep -c '^  - nothing: it all stays$' "$T/out")" 1/1
check "and that each project and the repositories stay" \
  "$(part 'This stays' 'Type' | grep -c 'project \(webshop\|billing\) and its namespace\|volume gitea/gitea-data (50Gi)\|volume thopus-system/data-thopus-matrix-0')" 4
for answer in y yes fake-context "thopus "x; do
  uninstall "$answer"
  check "the answer $answer changes nothing" "$?/$(none)" 1/0
done
uninstall thopus --dry-run
check "--dry-run says the same, asks nothing and changes nothing" "$?/$(grep -c '^Type ' "$T/out")/$(grep -c '^This stays' "$T/out")/$(none)" 0/0/1/0
uninstall thopus
check "confirmed, it removes the release, and that alone" "$?/$(writes)" "0/helm uninstall thopus -n thopus-system --wait --timeout 10m"
uninstall thopus
check "with no release it ends, and changes nothing" "$?/$(grep -c 'no release thopus in namespace thopus-system' "$T/out")/$(none)" 1/1/0

# --- The data too -----------------------------------------------------------

fresh
uninstall thopus --delete-data
check "--delete-data wants another word than the release's" "$?/$(none)" 1/0
check "the question names what it does" "$(grep -c '^Type fake-context to delete all of this for good, or anything else to stop: ' "$T/out")" 1
check "every namespace that goes is named" \
  "$(part 'This goes' 'This can' | grep -c 'namespace \(webshop\|billing\|gitea\|thopus-system\), with everything in it')" 4
check "what can't be made again is listed apart: repositories, projects, chat, Secrets" \
  "$(part 'This can' 'This stays' | grep '^  - ' | cut -c5-)" "every repository, issue, package and CI log of the built-in Git host: volume gitea/gitea-data (50Gi)
project billing: its apps, plans, approvals and the history of its runs
project webshop: its apps, plans, approvals and the history of its runs
the chat's rooms and accounts: volume thopus-system/data-thopus-matrix-0
the Secrets in namespace gitea that you hold no copy of: thopus-gitea-oidc
the Secrets in namespace thopus-system that you hold no copy of: claude-credentials, thopus-ui-oidc
the Secrets in namespace webshop that you hold no copy of: git-token"
check "a Secret is asked for by its name alone" "$(grep secret "$T/log" | grep -vc ' get secrets -o name$')" 0
check "it says to back up first" "$(grep -c 'run deploy/dedicated/backup.sh --to DIR' "$T/out")" 1
uninstall fake-context --delete-data
check "confirmed, it exits 0" "$?" 0
check "the projects go first, while the operator runs, then the release, the data and the kinds" "$(writes)" \
  "kubectl -n billing delete problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io --all --timeout=20m
kubectl delete namespace billing --ignore-not-found --timeout=20m
kubectl -n webshop delete problems.factory.thopus.io,units.factory.thopus.io,testenvironments.factory.thopus.io --all --timeout=20m
kubectl delete namespace webshop --ignore-not-found --timeout=20m
helm uninstall thopus -n thopus-system --wait --timeout 10m
kubectl delete namespace gitea --ignore-not-found --timeout=10m
kubectl delete namespace thopus-system --ignore-not-found --timeout=10m
kubectl delete customresourcedefinition.apiextensions.k8s.io/projects.factory.thopus.io customresourcedefinition.apiextensions.k8s.io/units.factory.thopus.io customresourcedefinition.apiextensions.k8s.io/tasks.factory.thopus.io --ignore-not-found --timeout=10m"
check "every call goes to the context it named" "$(grep -c 'context' "$T/log")" 0

# A project that doesn't go: the operator must stay for it.
fresh
echo "delete namespace webshop" >"$S/broken"
uninstall fake-context --delete-data
check "a project that isn't gone stops it, before the release" "$?/$(writes | grep -c '^helm\|namespace gitea')" 1/0
: >"$S/broken"
uninstall fake-context --delete-data
check "and a second run goes on to the end" "$?/$(writes | tail -1 | grep -c customresourcedefinition)" 0/1

# Cut short after the release: the rest goes with a second run.
fresh
: >"$S/projects"
echo "delete namespace gitea" >"$S/broken"
uninstall fake-context --delete-data
check "a namespace that isn't gone stops it" "$?" 1
: >"$S/broken"
uninstall fake-context --delete-data
check "and a second run, with no release, deletes the rest" "$?/$(writes | grep -c '^helm')/$(none)" 0/0/3

# --- What it must not touch -------------------------------------------------

for call in "list -n" "get crd" "get projects" "get pvc -A" "get namespace" "get deployment -A" "get secrets"; do
  fresh
  echo "$call" >"$S/broken"
  uninstall fake-context --delete-data
  check "a question the cluster doesn't answer ($call) changes nothing" "$?/$(none)" 1/0
done
fresh
: >"$S/available"
uninstall fake-context --delete-data
check "projects with no operator to clean up after them end it" "$?/$(grep -c "the operator isn't running" "$T/out")/$(none)" 1/1/0
fresh
echo "/ gitea 50Gi" >"$S/pvcs"
uninstall fake-context --delete-data
check "a Gitea that isn't this release's stays" "$?/$(writes | grep -c 'namespace gitea')/$(grep -c 'gitea-data' "$T/out")" 0/0/0
fresh
echo default >>"$S/projects"
uninstall fake-context --delete-data
check "a project in namespace default ends it" "$?/$(grep -c 'project namespace default holds more' "$T/out")/$(none)" 1/1/0
fresh
echo unrelated >"$S/namespaces/prod"
uninstall fake-context --delete-data --namespace prod
check "a wrong --namespace, with thopus in another, ends it" "$?/$(grep -c 'thopus runs in namespace thopus-system too' "$T/out")/$(none)" 1/1/0
: >"$S/operators"; : >"$S/projects"; : >"$S/release"
uninstall fake-context --delete-data --namespace prod
check "with no release, a namespace of another name stays" \
  "$?/$(writes | grep -c 'namespace prod')/$(grep -c "namespace prod: no release says that it is thopus's" "$T/out")" 0/0/1
fresh
echo customer-a >"$S/context"
uninstall thopus --context customer-a
check "--context reaches every call" "$?/$(grep -c 'context' "$T/log")" 0/0
uninstall thopus --nope
check "an unknown argument is refused" "$?/$(none)" 1/0

check "it runs under bash 3.2: no associative array, mapfile or case conversion" \
  "$(grep -c 'declare -A\|mapfile\|readarray\|\${[a-zA-Z_]*,,}\|\${[a-zA-Z_]*^^}' "$UNINSTALL")" 0

exit $fail
