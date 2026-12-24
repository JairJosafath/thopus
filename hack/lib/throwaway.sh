# shellcheck shell=bash
# A sitting's own throwaway cluster (#361): Kind, made and deleted by
# hack/quickstart.sh, with a kubeconfig of its own in the sitting's state
# folder. Sourced by a sitting after it set SITE_PORT and SITE_GIT_PORT; needs
# the kit (hack/lib/manual.sh) and hack/lib/cluster.sh. Nothing here reads or
# writes the person's kubeconfig, and every kubectl names this cluster's.

SITE=$MANUAL_NAME-$SITTING
SITE_HOME=$STATE/thopus
SITE_CONTEXT=kind-$SITE
# shellcheck disable=SC2034 # hack/lib/cluster.sh reads it
GIT_PORT=$SITE_GIT_PORT
WORK=$STATE/work

# site_tool NAME: the command, from PATH or as the quickstart downloaded it.
site_tool() {
  command -v "$1" 2>/dev/null || { [ -x "$SITE_HOME/bin/$1" ] && echo "$SITE_HOME/bin/$1"; } || echo "$1"
}
# In place of hack/lib/cluster.sh's, whose KUBECTL can't hold a path with a space.
k() { "$(site_tool kubectl)" --kubeconfig "$SITE_HOME/kubeconfig" --context "$SITE_CONTEXT" "$@"; }
# As the quickstart runs it: helm never reads your Docker login (#365).
helm_() {
  HELM_REGISTRY_CONFIG=$SITE_HOME/quickstart-cache/docker/config.json "$(site_tool helm)" --kubeconfig "$SITE_HOME/kubeconfig" --kube-context "$SITE_CONTEXT" "$@"
}
forward_start() {
  (exec "$(site_tool kubectl)" --kubeconfig "$SITE_HOME/kubeconfig" --context "$SITE_CONTEXT" \
    -n "$1" port-forward "$2" "$3:$4") >/dev/null 2>&1 &
}

quickstart() {
  THOPUS_HOME=$SITE_HOME THOPUS_CLUSTER_NAME=$SITE THOPUS_VERSION=$THOPUS_VERSION THOPUS_UI_PORT=$SITE_PORT \
    env -u THOPUS_MODEL_KEY -u THOPUS_PROJECT -u THOPUS_REGISTRY bash "$ROOT/hack/quickstart.sh" "$@"
}

site_preflight() {
  local default
  # shellcheck disable=SC2016 # the script's own text
  default=$(sed -n 's/^VERSION=\${THOPUS_VERSION:-\(.*\)}$/\1/p' "$ROOT/hack/quickstart.sh")
  tool docker "install Docker, and start it"
  if ! docker info >/dev/null 2>&1; then missing "Docker" "it does not answer: start it"; fi
  setting THOPUS_VERSION "The release to check, without v" "$default"
  THOPUS_VERSION=${THOPUS_VERSION#v}
  ! cleaning || return 0
  tool jq "install jq"
  tool curl "install curl"
  case $(uname -m) in
    x86_64 | amd64) have "an amd64 machine" ;;
    *) without "an amd64 machine" "the images are amd64 only, and may not run here" ;;
  esac
  have "the cluster $SITE, context $SITE_CONTEXT, made here and deleted by clean"
}
site_versions() { echo "release: $THOPUS_VERSION on Kind, context $SITE_CONTEXT"; }

site_is_up() { [ -f "$SITE_HOME/kubeconfig" ] && [ "$(value "problem.$G/stand-in-demo" .status.phase)" = Planned ]; }
# site_up: the cluster, with the stand-in's first change merged; a second check
# takes the one there is.
site_up() {
  mkdir -p "$WORK"
  if site_is_up; then note "the cluster $SITE is there"; return 0; fi
  will_make "a Kind cluster $SITE in Docker, with thopus $THOPUS_VERSION (4 to 40 minutes)" \
    "its files in $SITE_HOME, and the UI on port $SITE_PORT"
  quickstart || stop "the quickstart failed, above"
  pass "thopus $THOPUS_VERSION runs on $SITE"
}

made() {
  local kind
  kind=$(site_tool kind)
  if ! command -v "$kind" >/dev/null 2>&1; then return 0; fi # no kind: the quickstart made none
  "$kind" get clusters 2>/dev/null >"$STATE/clusters" || return 1
  awk -v n="$SITE" '$0 == n { print n "\tthe Kind cluster " n }' "$STATE/clusters"
}
unmake() { [ "$1" = "$SITE" ] && quickstart --down; }
