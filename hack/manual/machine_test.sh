#!/usr/bin/env bash
# Tests for hack/manual/machine.sh (#365, #366, #361): what it offers on each
# machine, its one question, the quickstart's walk from a file, a pipe and a
# clone with the proof that nothing is left, the Mac's checks, and a clean-up
# that keeps to its own. In a made-up repository whose quickstart.sh and dev are
# fakes, on a fake docker, curl, perl and uname; the kit is the real one.
# Run: hack/manual/machine_test.sh
T=$(mktemp -d) || exit 1
trap 'rm -rf "$T"' EXIT
export T
HERE=$(cd "$(dirname "$0")/.." && pwd)
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

mkdir -p "$T/repo/hack/lib" "$T/repo/hack/manual" "$T/bin"
cp "$HERE/manual.sh" "$T/repo/hack/"
cp "$HERE/lib/manual.sh" "$T/repo/hack/lib/"
cp "$HERE/manual/machine.sh" "$T/repo/hack/manual/"

# $S is one scenario's machine, a new folder each time: clusters, one a line;
# port-N, a port that answers; context-NAME, a Docker that runs; no-emulation.
cat >"$T/repo/hack/quickstart.sh" <<'EOF'
#!/usr/bin/env bash
VERSION=${THOPUS_VERSION:-9.9.9}
env >>"$S/quickstart.env"
echo "${BASH_SOURCE[0]:-pipe} $*" >>"$S/quickstart.calls"
h=$HOME/.thopus port=${THOPUS_UI_PORT:-8080} name=$THOPUS_CLUSTER_NAME
case ${1:-} in
  --status) echo "stand-in-demo-1 Merged"; exit 0 ;;
  --down)
    kill "$(cat "$h/pid")"
    grep -vx "$name" "$S/clusters" >"$S/new"; mv "$S/new" "$S/clusters"
    rm -f "$S/port-$port" "$h/kubeconfig" "$h/pid"
    exit 0 ;;
esac
if [ ! -f "$h/pid" ] && [ -f "$S/port-$port" ]; then
  echo "quickstart: port $port on this machine is taken, and the UI needs one; nothing was made. Pick another: THOPUS_UI_PORT=8090 bash x" >&2
  exit 1
fi
mkdir -p "$h/bin"
if grep -qx "$name" "$S/clusters"; then
  echo "It exists; using it."
else
  echo "$name" >>"$S/clusters"
  : >"$h/kubeconfig"
  bash -c 'exec -a "kubectl --kubeconfig $HOME/.thopus/kubeconfig port-forward svc/thopus-ui" sleep 60' >/dev/null 2>&1 &
  echo $! >"$h/pid"
  touch "$S/port-$port"
fi
[ -z "${FAKE_LEAK:-}" ] || mkdir -p "$HOME/.cache/helm"
[ -z "${FAKE_BROKEN:-}" ] || { echo "no change merged" >&2; exit 1; }
printf 'cluster 10\nmerged 90\n' >"$h/timings"
EOF
cat >"$T/repo/dev" <<'EOF'
#!/usr/bin/env bash
echo "${DOCKER_CONTEXT:-current} $*" >>"$S/dev.calls"
case "$*" in
  setup*) mkdir -p .dev/bin; touch .dev/bin/kubebuilder; chmod +x .dev/bin/kubebuilder; echo "    docker: ok"; echo "Ready. Open a new terminal" ;;
  "run make check FORCE=1") echo "FAIL some/package"; echo "make check: ${FAKE_CHECK:-passed}."; [ -z "${FAKE_CHECK:-}" ] ;;
  "run kind create cluster --name "*) echo "$6" >>"$S/clusters" ;;
  "run kind delete cluster --name "*) grep -vx "$6" "$S/clusters" >"$S/new"; mv "$S/new" "$S/clusters" ;;
  *"get nodes"*) echo "thopus-manual-dev-control-plane   Ready    control-plane" ;;
esac
EOF
chmod +x "$T/repo/dev"
cat >"$T/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "$HOME" >>"$S/docker.homes"
if [ "$1" = --context ]; then [ -f "$S/context-$2" ] || exit 1; shift 2; fi
[ "${FAKE_DOCKER:-}" != off ] || exit 1
case "$*" in
  info*bytes*) echo "29 on Fake" ;;
  info*NCPU*) echo "${FAKE_DOCKER:-8 16000000000}" ;;
  "ps -aq "*) grep -x "${4##*=}" "$S/clusters" || true ;;
  "ps -a "*) cat "$S/clusters" ;;
  "rm -f -v "*) shift 3; for c in "$@"; do grep -vx "$c" "$S/clusters" >"$S/new"; mv "$S/new" "$S/clusters"; done ;;
  run*) [ ! -f "$S/no-emulation" ] || { echo "exec format error"; exit 1; } ;;
esac
EOF
cat >"$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
for last; do :; done
port=${last##*:}
[ -f "$S/port-${port%/}" ] || exit 7
EOF
# The program that takes port 8080, until it is stopped.
cat >"$T/bin/perl" <<'EOF'
#!/usr/bin/env bash
trap 'rm -f "$S/port-8080"; exit' TERM
touch "$S/port-8080"
while [ -d "$S" ]; do sleep 0.1; done
EOF
cat >"$T/bin/uname" <<'EOF'
#!/bin/sh
case $1 in
  -s) echo "${FAKE_OS:-Linux}" ;;
  -m) echo "${FAKE_ARCH:-x86_64}" ;;
  -r) echo "${FAKE_KERNEL:-6.18.0-microsoft-standard-WSL2}" ;;
  *) echo "${FAKE_OS:-Linux} ${FAKE_KERNEL:-6.18.0} ${FAKE_ARCH:-x86_64}" ;;
esac
EOF
printf '#!/bin/sh\nprintf "F B U A C M\\n/dev/x 1 1 %%s 1%%%% /\\n" "${FAKE_DISK:-104857600}"\n' >"$T/bin/df"
# As the real one, it keeps a cache in the home unless it is told where.
cat >"$T/bin/kubectl" <<'EOF'
#!/usr/bin/env bash
case " $* " in *" --cache-dir "*) ;; *) mkdir -p "$HOME/.kube/cache" ;; esac
case " $* " in
  *" --no-headers "*) printf 'thopus-system thopus-ui-1 0/1 CrashLoopBackOff 8 43m\ngitea gitea-1 1/1 Running 0 43m\n' ;;
  *" logs "*) echo "the words of $(sed 's/.* logs \([^ ]*\) .*/\1/' <<<"$*")" ;;
  *) echo "the cluster's answer to ${*: -3}" ;;
esac
EOF
printf '#!/bin/sh\necho 26.7\n' >"$T/bin/sw_vers"
printf '#!/bin/sh\necho "${FAKE_ROSETTA:-0}"\n' >"$T/bin/sysctl"
for t in xcode-select brew caffeinate; do printf '#!/bin/sh\nexit 0\n' >"$T/bin/$t"; done
chmod +x "$T"/bin/*
git -C "$T/repo" init -q
git -C "$T/repo" add -A
git -C "$T/repo" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -qm x

unset WSL_DISTRO_NAME DOCKER_HOST DOCKER_CONTEXT DOCKER_CONFIG MACHINE_DIR QUICKSTART_RELEASE
export PATH=$T/bin:$PATH
# A model key of the person's: the stand-in must never become a real, paid run.
export THOPUS_MODEL_KEY=not-a-key THOPUS_HOME=$T/mine XDG_CACHE_HOME=$T/cache
n=0
# fresh: the next scenario's machine, with a cluster of the person's.
fresh() {
  n=$((n + 1))
  S=$T/machine-$n
  WORK=$S/home/thopus-manual-machine
  mkdir -p "$S/home"
  echo yours >"$S/clusters"
  export S HOME=$S/home MANUAL_EVIDENCE=$S/evidence MANUAL_STATE=$S/state MANUAL_TTY=$S/tty
}
# kit ANSWERS ARG...: the kit's output in $out, its exit code in $rc.
kit() {
  printf "$1" >"$S/tty"
  shift
  out=$("$SH" "$T/repo/hack/manual.sh" "$@" 2>&1)
  rc=$?
}
evidence() { cat "$S/evidence/machine/$1/$2.txt" 2>/dev/null; }
told() { evidence "$1" "$2" | sed -n 's/^result: //p'; }
# forwarding: the port-forwards of this scenario's sitting.
forwarding() { ps -A -ww -o command= | grep -F "$WORK/home/.thopus/kubeconfig" | grep -v grep; }

# --- WSL ---
fresh
kit '' preflight machine
check "a preflight alone asks nothing and passes" "$rc" 0
holds "  it says which machine it is on" "$out" "wsl-amd64"
holds "  and how long it takes" "$out" "This takes about 61 minutes"
holds "  a Mac's check isn't offered" "$out" "without  make-check: only for a Mac"
holds "  nor an arm64 machine's" "$out" "without  arm-images: this machine is amd64"
check "  and it makes nothing" "$(ls "$HOME")" ""

kit 'n\n' run machine
check "a no makes nothing" "$rc $(ls "$HOME") $(ls "$S/evidence" 2>/dev/null)" "1  "

kit 'y\n' run machine
check "one yes runs the four checks" \
  "$(told wsl-amd64 port) $(told wsl-amd64 file) $(told wsl-amd64 pipe) $(told wsl-amd64 clone)" "pass pass pass pass"
check "  and no other" "$(ls "$S/evidence/machine/wsl-amd64" | tr '\n' ' ')" "clone.txt file.txt pipe.txt port.txt "
holds "  the time to the merged change is in the evidence" "$(evidence wsl-amd64 file)" "from the command to a merged change: 0m"
holds "  and each step's" "$(evidence wsl-amd64 file)" "cluster 10 merged 90"
holds "  and the machine" "$(evidence wsl-amd64 file)" "machine: wsl-amd64, uname -m says x86_64"
holds "  the second run took the first's cluster" "$(evidence wsl-amd64 pipe)" "ok   the second run: It exists; using it."
holds "  nothing is left" "$(evidence wsl-amd64 clone)" "ok   no file outside THOPUS_HOME is left"
lacks "  your home's path is not in the evidence" "$(cat "$S"/evidence/machine/wsl-amd64/*)" "$HOME"
check "  the script ran from a file, a pipe and a clone" \
  "$(awk '{ print $1 }' "$S/quickstart.calls" | uniq | tr '\n' ' ')" "quickstart.sh pipe hack/quickstart.sh "
check "  your clusters stay" "$(cat "$S/clusters")" yours
check "  your model key and folders never reach it" "$(grep -c -e '^THOPUS_MODEL_KEY=' -e '^XDG_' -e '^THOPUS_HOME=' "$S/quickstart.env")" 0
check "  docker keeps your home, for its login" "$(sort -u "$S/docker.homes")" "$HOME"
check "  no port-forward runs" "$(forwarding)" ""
calls=$(grep -c . "$S/quickstart.calls")
kit '' run machine
holds "all passed: nothing is left for this machine" "$out" "No check is left to run"
check "  and nothing is asked or run" "$rc $(grep -c . "$S/quickstart.calls")" "1 $calls"

fresh
FAKE_LEAK=1 kit 'y\n' run machine file
check "#365: a file left outside THOPUS_HOME fails" "$(told wsl-amd64 file)" fail
holds "  and is named" "$(evidence wsl-amd64 file)" "/thopus-manual-machine/home/.cache/helm"
fresh
FAKE_BROKEN=1 kit 'y\n' run machine file
check "#366: a quickstart that fails fails" "$(told wsl-amd64 file)" fail
holds "  the evidence says what the cluster said" "$(evidence wsl-amd64 file)" "the cluster's answer to"
holds "  and kubectl's cache isn't blamed on the quickstart" "$(evidence wsl-amd64 file)" "ok   no file outside THOPUS_HOME is left"
fresh
FAKE_BROKEN=1 kit 'y\n' run machine file
check "a quickstart that fails fails the check" "$(told wsl-amd64 file)" fail
holds "  shows the cluster" "$(evidence wsl-amd64 file)" "--- the cluster at that moment"
holds "  and what a pod that keeps ending said (#365)" "$(evidence wsl-amd64 file)" "the words of thopus-ui-1"
check "  and not the others" "$(evidence wsl-amd64 file | grep -c "the words of gitea-1")" 0
check "  and is taken down all the same" "$(cat "$S/clusters")" yours

fresh
FAKE_DOCKER=off kit '' run machine
check "without a running Docker nothing starts" "$rc" 1
holds "  and it says how" "$out" "MISSING  a running Docker: start it"
FAKE_DOCKER="2 2000000000" kit '' run machine
holds "too small a Docker is named" "$out" "it has 2 CPUs and 2 GB"
FAKE_DISK=1048576 kit '' run machine
holds "too little disk is named" "$out" "MISSING  20 GB of disk"
QUICKSTART_RELEASE=latest kit '' preflight machine
holds "a release is a version" "$out" "MISSING  QUICKSTART_RELEASE"
mkdir "$WORK" && touch "$WORK/yours"
kit 'y\n' run machine
holds "a folder of yours with its name is refused" "$out" "it is there and not this sitting's"
kit 'y\n' clean machine
check "  and clean leaves it" "$(ls "$WORK")" yours

fresh
FAKE_KERNEL=6.18.0-generic kit '' preflight machine port
holds "Linux is told apart from WSL" "$out" "linux-amd64"
holds "  and needs no person" "$out" "no person has to"

# --- a Mac ---
fresh
export FAKE_OS=Darwin FAKE_ARCH=arm64 FAKE_KERNEL=25.0
touch "$S/no-emulation" "$S/context-colima"
kit 'y\n' run machine arm-images file setup-lite make-check setup-desktop setup-colima
check "an image that can't start fails" "$(told macos-arm64 arm-images)" fail
check "  and the quickstart is not tried" "$(told macos-arm64 file) $(ls "$S"/quickstart.calls 2>/dev/null)" "skipped "
check "the setup, make check and Colima pass" \
  "$(told macos-arm64 setup-lite) $(told macos-arm64 make-check) $(told macos-arm64 setup-colima)" "pass pass pass"
holds "Docker Desktop, not running, is left out, with the command for later" "$out" \
  "then: hack/manual.sh run machine setup-desktop"
check "  so it has no evidence" "$(told macos-arm64 setup-desktop)" ""
check "Colima is used by its context, which nothing switches" "$(grep -c '^colima ' "$S/dev.calls")" 4
check "the clusters are as before" "$(cat "$S/clusters")" yours
FAKE_ARCH=x86_64 FAKE_ROSETTA=1 kit '' preflight machine arm-images
holds "a shell under Rosetta is on arm64 all the same" "$out" "macos-arm64"
fresh
kit 'y\n' run machine arm-images file
check "with emulation both pass" "$(told macos-arm64 arm-images) $(told macos-arm64 file)" "pass pass"
FAKE_CHECK=failed kit 'y\n' run machine make-check
check "a make check that fails fails" "$(told macos-arm64 make-check)" fail
holds "  with its FAIL lines" "$(evidence macos-arm64 make-check)" "FAIL some/package"

# --- clean, after a run that was cut off ---
echo thopus-manual-quickstart >>"$S/clusters"
bash -c 'exec -a "kubectl --kubeconfig $1/home/.thopus/kubeconfig port-forward svc/thopus-ui" sleep 60' - "$WORK" >/dev/null 2>&1 &
sleep 0.3
FAKE_DOCKER=off kit 'y\n' clean machine
check "clean needs Docker to know what is there" "$rc" 1
kit 'n\n' clean machine
check "a no deletes nothing" "$(tr '\n' ' ' <"$S/clusters")$(ls "$HOME")" "yours thopus-manual-quickstart thopus-manual-machine"
kit 'y\n' clean machine
holds "clean removes what is ours" "$out" "Nothing of machine is left."
check "  the cluster and the folder, and nothing of yours" "$(cat "$S/clusters") $(ls "$HOME")" "yours "
check "  and the port-forward" "$(forwarding)" ""
exit $fail
