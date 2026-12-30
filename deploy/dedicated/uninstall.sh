#!/usr/bin/env bash
# Uninstall thopus (#938, docs/install/uninstall.md). It says what goes and what
# stays, then asks, and does nothing without the word it asks for:
#
#   deploy/dedicated/uninstall.sh [--delete-data] [--context NAME] [--namespace NS] [--dry-run]
#
# Without --delete-data it removes the release alone. The projects, the Git
# host's repositories and the Secrets stay, and install.sh with the same file
# brings thopus back over them.
#
# With --delete-data everything of thopus goes, in this order, since only a
# running operator can clean up what a project has outside the cluster:
#   1. each project's work, then its namespace with all that is in it
#   2. the release
#   3. the Git host's namespace, if this release made the volume in it, and the
#      release's own
#   4. thopus's kinds (CRDs)
# What can't be made again is listed apart, before the question. The word to
# type is then the cluster's name. A run that was cut short goes on when it is
# run again.
#
#   --delete-data    delete the projects, repositories and Secrets too
#   --context NAME   the kubeconfig context (default: the current one, for the whole run)
#   --namespace NS   the release's namespace (default thopus-system)
#   --dry-run        say what goes and what stays, and end there
#
# THOPUS_NAMESPACE and THOPUS_CONTEXT set the same. The answer is read from stdin;
# without one, nothing is changed. It never reads a Secret's value.
#
# Needs kubectl and helm, and runs with bash 3.2, macOS's own, or later.
set -euo pipefail

PROG=uninstall.sh
# shellcheck source=deploy/dedicated/lib.sh
. "$(dirname "$0")/lib.sh"
RELEASE=thopus
DOCS=docs/install/uninstall.md

DATA="" DRY=""
while [ $# -gt 0 ]; do
  case $1 in
    --context | --namespace)
      [ -n "${2:-}" ] || die "$1 needs a name"
      if [ "$1" = --context ]; then CONTEXT=$2; else NAMESPACE=$2; fi
      shift
      ;;
    --delete-data) DATA=1 ;;
    --dry-run) DRY=1 ;;
    -h | --help)
      sed -n '2,/^set -euo/{/^set -euo/d;s/^# \{0,1\}//;p}' "$0"
      exit 0
      ;;
    *) die "unknown argument $1 (see --help)" ;;
  esac
  shift
done
need kubectl helm

# The context is settled once: someone who changes the current one while this
# waits for an answer doesn't change where it deletes.
[ -n "$CONTEXT" ] || CONTEXT=$(kubectl config current-context 2>/dev/null) || CONTEXT=""
server=$(k config view --minify -o 'jsonpath={.clusters[0].cluster.server}' 2>/dev/null) || server=""
h() { helm ${CONTEXT:+--kube-context "$CONTEXT"} "$@"; }
item() { printf '  - %s\n' "$*"; }

# --- What is there ----------------------------------------------------------

# Each question that fails ends it: "none" must never mean "couldn't ask".
cant="can't ask the cluster ${server:-of the current context}; nothing was changed"
release=$(h list -n "$NAMESPACE" --all --filter "^$RELEASE\$" --short) || die "$cant"
crds=$(k get crd -o name) || die "$cant"
crds=$(grep "\.${GROUP//./\\.}\$" <<<"$crds" || true)
projects=""
if grep -q "/projects\.$GROUP\$" <<<"$crds"; then
  projects=$(k get "projects.$GROUP" -A -o 'jsonpath={range .items[*]}{.metadata.namespace}{"\n"}{end}') || die "$cant"
  projects=$(sort -u <<<"$projects")
fi
# The volume of the chart's Gitea, where this release made it: another Gitea's
# namespace is never this script's to delete.
gitea=$(k get pvc -A --field-selector metadata.name=gitea-data -o \
  'jsonpath={range .items[*]}{.metadata.annotations.meta\.helm\.sh/release-namespace}/{.metadata.annotations.meta\.helm\.sh/release-name} {.metadata.namespace} {.spec.resources.requests.storage}{"\n"}{end}') || die "$cant"
gitea=$(sed -n "s|^$NAMESPACE/$RELEASE ||p" <<<"$gitea" | sed -n 1p)
gitea_ns=${gitea%% *} gitea_size=${gitea#* }
matrix=$(k -n "$NAMESPACE" get pvc -o name) || die "$cant"
matrix=$(sed -n 's|^persistentvolumeclaim/\(data-.*-matrix-0\)$|\1|p' <<<"$matrix")
own=$(k get namespace "$NAMESPACE" -o name --ignore-not-found) || die "$cant"

kept=""
if [ -n "$DATA" ]; then
  # The kinds are the whole cluster's, so another install would lose its objects.
  others=$(k get deployment -A -l app.kubernetes.io/name=thopus,control-plane=controller-manager \
    -o 'jsonpath={range .items[*]}{.metadata.namespace}{"\n"}{end}') || die "$cant"
  others=$(grep -vxF "$NAMESPACE" <<<"$others" | sort -u || true)
  [ -z "$others" ] || die "thopus runs in namespace $(echo $others) too, and would lose its objects: give that one with --namespace; nothing was changed"
  # Without a release, only the default name says that the namespace is thopus's.
  if [ -z "$release" ] && [ "$NAMESPACE" != thopus-system ] && [ -n "$own" ]; then kept=1 own=""; fi
fi

if [ -z "$release" ] && { [ -z "$DATA" ] || [ -z "$own$crds$gitea_ns" ]; }; then
  die "no release $RELEASE in namespace $NAMESPACE of ${server:-this cluster}${DATA:+, and nothing it left}; nothing was changed"
fi
if [ -n "$DATA" ] && [ -n "$projects" ]; then
  for p in $projects; do
    case $p in
      default | kube-* | "$NAMESPACE" | "$gitea_ns")
        die "project namespace $p holds more than a project: delete that project by hand ($DOCS), then run this again; nothing was changed"
        ;;
    esac
  done
  up=$(k -n "$NAMESPACE" get deployment -l control-plane=controller-manager \
    -o 'jsonpath={.items[*].status.availableReplicas}') || die "$cant"
  [ -n "$up" ] && [ "$up" != 0 ] ||
    die "the operator isn't running, and only it can clean up after the projects: start it first, or see \"A namespace stays in Terminating\" in $DOCS; nothing was changed"
fi

# --- What goes, and what stays ----------------------------------------------

# names NS: the Secrets in it, by name alone, without Helm's own.
names() {
  local all
  all=$(k -n "$1" get secrets -o name) || die "$cant"
  sed -n 's|^secret/||p' <<<"$all" | { grep -v '^sh\.helm\.release\.' || true; } | tr '\n' ' ' | sed 's/ *$//; s/ /, /g'
}
# secrets_of NS: the line that names them, if there are any.
secrets_of() {
  local list
  list=$(names "$1") || exit 1
  [ -z "$list" ] || item "the Secrets in namespace $1 that you hold no copy of: $list"
}

echo "Cluster  ${server:-(none)} (context ${CONTEXT:-(none)})"
echo "Release  $RELEASE in $NAMESPACE${release:+, installed}"
echo
echo "This goes:"
[ -z "$release" ] || item "the operator, the UI, the model proxy, thopus-chat, the built-in Git host's pod, its CI runners and their build cache, with their Services, roles and policies"
if [ -n "$DATA" ]; then
  for p in $projects; do item "namespace $p, with everything in it, what you put there too"; done
  [ -z "$gitea_ns" ] || item "namespace $gitea_ns, with everything in it"
  [ -z "$own" ] || item "namespace $NAMESPACE, with everything in it"
  [ -z "$crds" ] || item "thopus's $(wc -l <<<"$crds" | tr -d ' ') kinds, and every object of them in the cluster"
fi
echo
echo "This can't be made again:${DATA:+ a backup brings it back, but for the Secrets, which no backup holds}"
if [ -n "$DATA" ]; then
  [ -z "$gitea_ns" ] || item "every repository, issue, package and CI log of the built-in Git host: volume $gitea_ns/gitea-data ($gitea_size)"
  for p in $projects; do item "project $p: its apps, plans, approvals and the history of its runs"; done
  for v in $matrix; do item "the chat's rooms and accounts: volume $NAMESPACE/$v"; done
  [ -z "$gitea_ns" ] || secrets_of "$gitea_ns"
  [ -z "$own" ] || secrets_of "$NAMESPACE"
  for p in $projects; do secrets_of "$p"; done
else
  item "nothing: it all stays"
fi
echo
echo "This stays:"
if [ -z "$DATA" ]; then
  for p in $projects; do item "project $p and its namespace"; done
  [ -z "$gitea_ns" ] || item "the built-in Git host's repositories: volume $gitea_ns/gitea-data ($gitea_size)"
  for v in $matrix; do item "the chat's rooms and accounts: volume $NAMESPACE/$v"; done
  item "every Secret, and thopus's kinds"
  item "agents and CI jobs at work now, which go on with nothing to look after them: pause the work first (docs/install/upgrade.md)"
fi
[ -z "$kept" ] || item "namespace $NAMESPACE: no release says that it is thopus's; delete it yourself"
item "the apps you released, and repositories on another Git host"
item "Agent Sandbox: others may use it ($DOCS says how to remove it)"
[ -z "$DATA" ] || item "outside the cluster: your sign-in clients, DNS records, the model key and a database server of your own"

if [ -n "$DRY" ]; then
  echo
  echo "A dry run: nothing was changed."
  exit 0
fi

# --- The question -----------------------------------------------------------

word=$RELEASE act=uninstall
if [ -n "$DATA" ]; then
  word=${CONTEXT:-$server} act="delete all of this for good"
  [ -n "$word" ] || die "this cluster has no name to confirm; give --context; nothing was changed"
  echo
  echo "No backup yet? Stop here, and run deploy/dedicated/backup.sh --to DIR."
fi
echo
printf 'Type %s to %s, or anything else to stop: ' "$word" "$act"
read -r answer || { answer=""; echo; }
[ "$answer" = "$word" ] || die "not confirmed; nothing was changed"

# --- The removal ------------------------------------------------------------

if [ -n "$DATA" ]; then
  for p in $projects; do
    log "Deleting project $p's work, then its namespace: up to 20 minutes, while the operator cleans up outside the cluster"
    k -n "$p" delete "problems.$GROUP,units.$GROUP,testenvironments.$GROUP" --all --timeout=20m ||
      die "project $p's work isn't all gone; thopus still runs, so run this again"
    k delete namespace "$p" --ignore-not-found --timeout=20m ||
      die "namespace $p isn't gone; thopus still runs, so run this again"
  done
  if [ -n "$projects" ]; then
    left=$(k get "projects.$GROUP" -A -o name) || die "can't ask whether a project is left; thopus still runs, so run this again"
    [ -z "$left" ] || die "a project is left: $(echo $left); thopus still runs, so run this again"
  fi
fi

if [ -n "$release" ]; then
  log "Uninstalling release $RELEASE"
  h uninstall "$RELEASE" -n "$NAMESPACE" --wait --timeout 10m || die "helm didn't finish; run this again"
fi

if [ -z "$DATA" ]; then
  echo
  log "thopus is uninstalled, and your data is where it was. deploy/dedicated/install.sh with the same file and version brings it back."
  exit 0
fi

for ns in $gitea_ns ${own:+"$NAMESPACE"}; do
  log "Deleting namespace $ns"
  k delete namespace "$ns" --ignore-not-found --timeout=10m || die "namespace $ns isn't gone; run this again"
done
if [ -n "$crds" ]; then
  log "Deleting thopus's kinds"
  # shellcheck disable=SC2086 # one word a kind
  k delete $crds --ignore-not-found --timeout=10m || die "not every kind is gone; run this again"
fi
echo
log "thopus and its data are gone. $DOCS says how to remove Agent Sandbox, and what is left outside the cluster."
