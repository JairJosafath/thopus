# shellcheck shell=bash
# The fakes of the cluster, model, factory and setup sittings' tests: sourced
# by hack/manual/*_test.sh, and tests nothing itself. Every fake logs its
# command line to $T/calls; what kubectl is given on stdin goes to $T/applied.
set -uo pipefail
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
ROOT=$(dirname "$HERE")
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
export T
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2], want [$3]"; echo "$out" | tail -30; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }
calls() { cat "$T/calls"; }
evidence() { sed -n 's/^result: //p' "$T/evidence/$SIT${PART:+/$PART}/$1.txt" 2>/dev/null; }

# kit ANSWERS ARG...: hack/manual.sh with the fakes, its output in $out.
kit() {
  # shellcheck disable=SC2059 # the answers are a format, for \n
  printf "$1" >"$T/tty"
  shift
  : >"$T/calls"
  # A port closes with its kubectl, which the last run ended: left open, the
  # next one found it taken and failed whatever it was meant to show (#868).
  while read -r port; do rm -f "$T/$port"; done <"$T/forwarded"
  : >"$T/forwarded"
  out=$(PATH=$T/bin:$PATH HOME=$T/home MANUAL_EVIDENCE=$T/evidence MANUAL_STATE=$T/state MANUAL_TTY=$T/tty MANUAL_POLL=0 \
    CLUSTER_POLL=0 THOPUS_VERSION=0.40.1 "${MANUAL_BASH:-bash}" "$HERE/manual.sh" "$@" 2>&1)
  rc=$?
}

# fakes SITTING
fakes() {
  SIT=$1 out=''
  mkdir -p "$T/bin" "$T/home" "$T/state/$SIT/work" "$T/answers"
  : >"$T/calls"
  : >"$T/applied"
  : >"$T/forwarded"
  head -c 24 /dev/urandom | base64 | tr -d '/+=\n' >"$T/token"
  head -c 24 /dev/urandom | base64 | tr -d '/+=\n' >"$T/password"
  case $(uname -m) in x86_64 | amd64) CLIENT=thopus-$(uname -s | tr '[:upper:]' '[:lower:]')-amd64 ;; *) CLIENT=thopus-$(uname -s | tr '[:upper:]' '[:lower:]')-arm64 ;; esac
  export CLIENT
  cat >"$T/bin/kubectl" <<'SH'
#!/usr/bin/env bash
echo "kubectl $*" >>"$T/calls"
words=" $* "
case $words in *" -f - "*) cat >>"$T/applied" ;; esac
[ ! -f "$T/kubectl.sh" ] || . "$T/kubectl.sh"
task='{"metadata":{"name":"stand-in-demo-1","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"unitRef":{"name":"stand-in-demo"},"issue":1},"status":{"phase":"Merged"}}'
case $words in
  *" port-forward "*) for w in "$@"; do case $w in *:*) echo "up-${w%%:*}" >>"$T/forwarded"; touch "$T/up-${w%%:*}" ;; esac; done; exec sleep 30 ;;
  *" auth whoami -o json "*) echo '{"status":{"userInfo":{"username":"kubernetes-admin","groups":["kubeadm:cluster-admins","system:authenticated"]}}}' ;;
  *" auth whoami "*) echo kubernetes-admin ;;
  *data.username*) printf admin | base64 ;;
  *data.password*) base64 <"$T/password" ;;
  *" get problem."*) echo '{"status":{"phase":"Planned"}}' ;;
  *" get unit."*) echo '{"spec":{"place":{}},"status":{"repositoryURL":"http://gitea.gitea.svc:3000/webshop/demo","outsideAccounts":["thopus-manual-agent"]}}' ;;
  *" get tasks."*) echo '{"items":['"$task"']}' ;;
  *" get task."*) echo "$task" ;;
  *" get chat."*) echo '{"status":{"conditions":[{"type":"Ready","status":"True"}]}}' ;;
  *" get gitprovider."*) echo '{"status":{"operatorLogin":"c4admin"}}' ;;
  *" get units."*) echo '{"items":[{"kind":"GitProvider","spec":{"url":"http://in-cluster"}}]}' ;;
esac
SH
  cat >"$T/bin/helm" <<'SH'
#!/usr/bin/env bash
echo "helm $*" >>"$T/calls"
case " $* " in *" list "*) echo '[{"chart":"thopus-0.40.1"}]' ;; esac
SH
  cat >"$T/bin/kind" <<'SH'
#!/usr/bin/env bash
echo "kind $*" >>"$T/calls"
case "$*" in
  "get clusters") echo other; [ ! -f "$T/cluster" ] || cat "$T/cluster" ;;
  "delete cluster"*) rm -f "$T/cluster" ;;
esac
SH
  cat >"$T/bin/docker" <<'SH'
#!/usr/bin/env bash
echo "docker $*" >>"$T/calls"
[ "${1:-}" != ps ] || cat "$T/clusters" 2>/dev/null
exit 0
SH
  cat >"$T/bin/claude" <<'SH'
#!/usr/bin/env bash
[ "$1" != --version ] || { echo 2.1.333; exit 0; }
echo "claude token=${THOPUS_GIT_TOKEN:+set} $*" >>"$T/calls"
echo "I used $THOPUS_GIT_TOKEN"
SH
  # A port answers once kubectl forwards it; Gitea's calls by their path.
  cat >"$T/bin/curl" <<'SH'
#!/usr/bin/env bash
echo "curl $*" >>"$T/calls"
# As curl does: a fake that left its config unread could end before the caller
# has written it, whose printf then dies of SIGPIPE, exit 141 (#868).
case " $* " in *" -K - "*) cat >/dev/null ;; esac
url=
for w in "$@"; do case $w in http*) url=$w ;; esac; done
[ ! -f "$T/curl.sh" ] || . "$T/curl.sh"
port=$(sed -n 's|^http://localhost:\([0-9]*\)/.*|\1|p' <<<"$url")
[ -z "$port" ] || [ -f "$T/up-$port" ] || exit 7
case $url in
  */api/v1/users/*/tokens) printf '{"sha1":"%s"}' "$(cat "$T/token")" ;;
  */labels\?*) echo '[]' ;;
  */api/v1/repos/*/labels) echo '{"id":7}' ;;
  */api/v1/repos/*/issues) echo '{"number":1}' ;;
  */healthz) echo ok ;;
esac
SH
  chmod +x "$T/bin/"*
}
# up: the sitting's cluster is there, as hack/quickstart.sh leaves it.
up() {
  mkdir -p "$T/state/$SIT/thopus" "$T/state/$SIT/work"
  echo "kind: Config" >"$T/state/$SIT/thopus/kubeconfig"
  echo "thopus-manual-$SIT" >"$T/cluster"
}
# only_ours: every kubectl and helm named the sitting's own cluster.
only_ours() {
  check "every kubectl names the sitting's kubeconfig and context" \
    "$(grep '^kubectl' "$T/calls" | grep -vc -- "--kubeconfig $T/state/$SIT/thopus/kubeconfig --context kind-thopus-manual-$SIT ")" 0
  check "and every helm" \
    "$(grep '^helm' "$T/calls" | grep -vc -- "--kubeconfig $T/state/$SIT/thopus/kubeconfig --kube-context kind-thopus-manual-$SIT ")" 0
}
