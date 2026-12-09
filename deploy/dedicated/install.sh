#!/usr/bin/env bash
# The production install for one team, and its upgrade: the same command for
# both (docs/getting-started/dedicated.md, docs/plans/hosted-dedicated.md
# decision 3, #612). Run it from a clone of this repository at the release's
# tag, with your values file:
#
#   deploy/dedicated/install.sh -f customer.yaml [--version X.Y.Z] [--context NAME] [--dry-run]
#
# Every step is safe to run again, and a second run changes nothing:
#   1. It checks its tools, renders the chart with the profile and your file
#      (the chart refuses a value you left empty, naming it), and prints the
#      cluster it will change.
#   2. It refuses a version across an API break from the one installed
#      (hack/upgrade-break.sh), or below it, before it changes anything.
#   3. It makes the namespaces the Secrets go in.
#   4. It refuses, naming each, the Secrets your values name that don't
#      exist. It asks the cluster for each by name and never reads a value.
#   5. It applies the pinned Agent Sandbox with its patch, once per version.
#   6. It runs helm upgrade --install with the profile, then your file, and
#      waits. Never --reuse-values: your file in Git is what the install is.
#   7. It checks the result: the Deployments available, each GitProvider's
#      login on its host and its agents' access, and the UI's and Gitea's
#      addresses answering. It ends 1, naming what failed.
#
#   -f FILE          your values file (required), given to helm after the profile;
#                    several are given in their order
#   --version X.Y.Z  the release; the clone's chart's version, which is the default,
#                    so the profile and the checks are that release's
#   --context NAME   the kubeconfig context (default: the current one)
#   --dry-run        print what it would run against the cluster, and run none of it
#
#   THOPUS_NAMESPACE     the release's namespace (default thopus-system)
#   THOPUS_REGISTRY      where the chart is (default ghcr.io/jairjosafath/thopus)
#   THOPUS_TIMEOUT       how long helm waits (default 15m)
#   THOPUS_CHECK_TRIES   step 7's tries of each check, THOPUS_CHECK_SLEEP seconds
#                        apart (defaults 30 and 10): Gitea's seed and DNS take a while
#
# It needs kubectl, helm and curl on PATH. Runs with bash 3.2 or later.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
PROFILE=$ROOT/deploy/dedicated/values.yaml
CHART_DIR=$ROOT/dist/chart
RELEASE=thopus
NS=${THOPUS_NAMESPACE:-thopus-system}
REGISTRY=${THOPUS_REGISTRY:-ghcr.io/jairjosafath/thopus}
TIMEOUT=${THOPUS_TIMEOUT:-15m}
TRIES=${THOPUS_CHECK_TRIES:-30}
SLEEP=${THOPUS_CHECK_SLEEP:-10}
# The guide's Agent Sandbox (docs/getting-started.md, section 1); the test
# holds the two together. The annotation on its namespace says which version
# this script applied and patched, so a second run leaves it alone.
AGENT_SANDBOX_VERSION=v1.0.4
SANDBOX_MARK=factory.thopus.io/agent-sandbox

say() { printf '\n==> %s\n' "$*"; }
die() {
  printf 'install: %s\n' "$*" >&2
  exit 1
}

CUSTOMERS=() VERSION= CONTEXT= DRY=
while [ $# -gt 0 ]; do
  case $1 in
    -f | --values)
      [ $# -ge 2 ] || die "$1 needs a file"
      [ -r "$2" ] || die "can't read $2"
      CUSTOMERS+=("$(cd "$(dirname "$2")" && pwd)/$(basename "$2")")
      shift
      ;;
    --version)
      [ $# -ge 2 ] || die "--version needs X.Y.Z"
      VERSION=${2#v}
      shift
      ;;
    --context)
      [ $# -ge 2 ] || die "--context needs a name"
      CONTEXT=$2
      shift
      ;;
    --dry-run) DRY=1 ;;
    -h | --help)
      sed -n '2,/^set -euo/p' "$0" | sed -e '$d' -e 's/^# \{0,1\}//'
      exit 0
      ;;
    *) die "unknown argument $1; see $0 --help" ;;
  esac
  shift
done
[ ${#CUSTOMERS[@]} -gt 0 ] || die "give your values file with -f; deploy/dedicated/customer.example.yaml is one to copy"
# VALUES: -f before each file, the profile first, then yours in their order.
VALUES=(-f "$PROFILE")
for f in "${CUSTOMERS[@]}"; do VALUES+=(-f "$f"); done

CHART_VERSION=$(sed -n 's/^version: *//p' "$CHART_DIR/Chart.yaml")
VERSION=${VERSION:-$CHART_VERSION}
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "--version is a release, X.Y.Z (got $VERSION)"
if [ "$VERSION" != "$CHART_VERSION" ]; then
  die "this clone's chart is $CHART_VERSION, not $VERSION: check out v$VERSION of the repository and run its install.sh, so the profile and the checks are that release's"
fi

for t in kubectl helm curl; do
  command -v "$t" >/dev/null 2>&1 || die "needs $t on PATH"
done
KUBECTL=(kubectl)
HELM=(helm)
if [ -n "$CONTEXT" ]; then
  KUBECTL+=(--context "$CONTEXT")
  HELM+=(--kube-context "$CONTEXT")
fi
k() { "${KUBECTL[@]}" "$@"; }
h() { "${HELM[@]}" "$@"; }
# run CMD...: the command, or its line under --dry-run.
run() {
  if [ -n "$DRY" ]; then
    printf '+ %s\n' "$*"
  else
    "$@"
  fi
}

# --- 1. The render, and the cluster -----------------------------------------

say "The chart $CHART_VERSION with the profile and ${CUSTOMERS[*]}"
# The whole chart renders, offline; it refuses a required value left empty,
# naming each, before anything touches the cluster. The template
# install-needs lists what the install needs made before it.
needs=$(h template "$RELEASE" "$CHART_DIR" -n "$NS" "${VALUES[@]}" \
  --show-only templates/profile/install-needs.yaml) || die "the chart refuses these values; nothing was changed"
# block KEY: the lines of ConfigMap install-needs' data.KEY.
block() {
  awk -v key="  $1: |" '
    $0 == key { on = 1; next }
    on && /^    / { sub(/^    /, ""); print; next }
    on { exit }
  ' <<<"$needs"
}
NAMESPACES=$(block namespaces)
SECRETS=$(block secrets)
URLS=$(block urls)

context=$(k config current-context 2>/dev/null || echo "(none)")
server=$(k config view --minify -o 'jsonpath={.clusters[0].cluster.server}' 2>/dev/null || echo "(none)")
echo "Cluster  $server (context $context)"
echo "Release  $RELEASE $VERSION in $NS, chart oci://$REGISTRY/charts/thopus"
[ -z "$DRY" ] || echo "A dry run: the lines with + are what it would run against the cluster; it runs none of them."

# --- 2. The version ---------------------------------------------------------

say "The version installed, and the API breaks between it and $VERSION"
installed=
if [ -n "$DRY" ]; then
  printf '+ %s list -n %s --filter ^%s$ -o json\n' "${HELM[*]}" "$NS" "$RELEASE"
else
  installed=$(h list -n "$NS" --filter "^$RELEASE\$" -o json | sed -n 's/.*"chart":"thopus-\([^"]*\)".*/\1/p')
fi
# above A B: A sorts after B as a version.
above() { [ "$1" != "$2" ] && [ "$(printf '%s\n' "$1" "$2" | sort -V | tail -1)" = "$1" ]; }
if [ -z "$installed" ]; then
  echo "None installed in $NS: a new install."
elif [ "$installed" = "$VERSION" ]; then
  echo "$installed is installed: the same version, with your file as it is now."
elif above "$installed" "$VERSION"; then
  die "$installed is installed, above $VERSION: going back is helm rollback within a minor, or a restore across one (docs/getting-started/operations.md, Going back); nothing was changed"
else
  brk=$("$ROOT/hack/upgrade-break.sh" "v$installed" "v$VERSION")
  if [ -n "$brk" ]; then
    die "$installed is installed, and $VERSION is across the API break of ${brk%% *}: ${brk#* }. Its objects don't survive the upgrade: back up (deploy/dedicated/backup.sh), install $VERSION on a new cluster with this script, and bring the work over as the break's notes say (docs/getting-started/operations.md, Across an API break); nothing was changed"
  fi
  echo "$installed is installed: an upgrade to $VERSION, with no API break between them."
fi

# --- 3. The namespaces ------------------------------------------------------

say "The namespaces: $(echo $NAMESPACES)"
for ns in $NAMESPACES; do
  if [ -n "$DRY" ]; then
    printf '+ %s get namespace %s, or else %s create namespace %s\n' "${KUBECTL[*]}" "$ns" "${KUBECTL[*]}" "$ns"
  elif k get namespace "$ns" >/dev/null 2>&1; then
    echo "$ns is there."
  else
    k create namespace "$ns"
  fi
done

# --- 4. The Secrets ---------------------------------------------------------

say "The Secrets your values name"
missing=
while read -r ref path; do
  [ -n "$ref" ] || continue
  # By name alone: -o name answers whether it exists, and no value leaves
  # the cluster.
  if [ -n "$DRY" ]; then
    printf '+ %s -n %s get secret %s -o name\n' "${KUBECTL[*]}" "${ref%%/*}" "${ref#*/}"
  elif k -n "${ref%%/*}" get secret "${ref#*/}" -o name >/dev/null 2>&1; then
    echo "$ref is there ($path)."
  else
    missing="$missing
  $ref, named by $path"
  fi
done <<<"$SECRETS"
if [ -n "$missing" ]; then
  die "make these Secrets before the install (docs/getting-started/dedicated.md, The install), then run this again:$missing"
fi
[ -n "$SECRETS" ] || echo "None."

# --- 5. Agent Sandbox -------------------------------------------------------

say "Agent Sandbox $AGENT_SANDBOX_VERSION, where the agents run"
applied=
if [ -n "$DRY" ]; then
  printf '+ %s get namespace agent-sandbox-system -o jsonpath={.metadata.annotations.%s}\n' "${KUBECTL[*]}" "${SANDBOX_MARK//./\\.}"
else
  applied=$(k get namespace agent-sandbox-system -o "jsonpath={.metadata.annotations.${SANDBOX_MARK//./\\.}}" 2>/dev/null || true)
fi
if [ "$applied" = "$AGENT_SANDBOX_VERSION" ]; then
  echo "It is there, patched."
else
  # The patch turns its leader election off, as the guide says why; a later
  # kubectl apply of sandbox.yaml undoes it, so the two go together.
  run "${KUBECTL[@]}" apply -f "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/$AGENT_SANDBOX_VERSION/sandbox.yaml"
  run "${KUBECTL[@]}" -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
    -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
  run "${KUBECTL[@]}" annotate namespace agent-sandbox-system "$SANDBOX_MARK=$AGENT_SANDBOX_VERSION" --overwrite
fi

# --- 6. The release ---------------------------------------------------------

say "thopus $VERSION, the profile, then your file"
run "${HELM[@]}" upgrade --install "$RELEASE" "oci://$REGISTRY/charts/thopus" --version "$VERSION" \
  -n "$NS" --wait --timeout "$TIMEOUT" "${VALUES[@]}"

# --- 7. The check -----------------------------------------------------------

say "The check"
if [ -n "$DRY" ]; then
  for ns in $NAMESPACES; do
    printf '+ %s -n %s wait deployment --all --for=condition=Available --timeout=5m\n' "${KUBECTL[*]}" "$ns"
  done
  printf '+ %s get gitproviders.factory.thopus.io -A: each has its login on its host, and AgentAccess True\n' "${KUBECTL[*]}"
  for u in $URLS; do printf '+ curl %s: it answers\n' "$u"; done
  echo
  echo "A dry run: nothing was changed."
  exit 0
fi

failed=
for ns in $NAMESPACES; do
  k -n "$ns" wait deployment --all --for=condition=Available --timeout=5m >/dev/null ||
    failed="$failed
  a Deployment in $ns is not available: kubectl -n $ns get deployments"
done

# GitProviders: the seed makes Gitea's after the release is up. Each is good
# when the operator read its login on the host (its token works) and its host
# mints the agents' credentials (AgentAccess True); GitProvider has no Ready
# condition of its own.
gp_bad= try=0
while :; do
  try=$((try + 1))
  gps=$(k get gitproviders.factory.thopus.io -A -o \
    'jsonpath={range .items[*]}{.metadata.namespace}/{.metadata.name}|{.status.operatorLogin}|{.status.conditions[?(@.type=="AgentAccess")].status}|{.status.conditions[?(@.type=="AgentAccess")].message}{"\n"}{end}' 2>/dev/null || true)
  gp_bad=
  [ -n "$gps" ] || gp_bad="
  no GitProvider yet: kubectl get gitproviders -A, and the seed's Job in ${NS}"
  while IFS='|' read -r name login access message; do
    [ -n "$name" ] || continue
    if [ -z "$login" ]; then
      gp_bad="$gp_bad
  GitProvider $name has not read its login on its host: its token or its URL (kubectl -n ${name%%/*} describe gitprovider ${name#*/})"
    elif [ "$access" != True ]; then
      gp_bad="$gp_bad
  GitProvider $name: no agents' access: $message"
    fi
  done <<<"$gps"
  [ -n "$gp_bad" ] && [ "$try" -lt "$TRIES" ] || break
  sleep "$SLEEP"
done
[ -z "$gp_bad" ] || failed="$failed$gp_bad"
[ -n "$gp_bad" ] || echo "Every GitProvider has its login and its agents' access."

# The addresses: any answer but a server error. The UI answers a person not
# signed in with its sign-in's redirect.
for u in $URLS; do
  try=0
  while :; do
    try=$((try + 1))
    code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$u" 2>/dev/null || true)
    case $code in [234]??) break ;; esac
    [ "$try" -lt "$TRIES" ] || break
    sleep "$SLEEP"
  done
  case $code in
    [234]??) echo "$u answers ($code)." ;;
    *) failed="$failed
  $u does not answer (${code:-no answer}): its DNS record, its certificate, the Ingress controller" ;;
  esac
done

if [ -n "$failed" ]; then
  die "thopus $VERSION is installed, but the check failed:$failed"
fi
echo
echo "thopus $VERSION is installed and answers. Run this again with your file to change it, or with a new release to upgrade."
