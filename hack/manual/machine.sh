#!/usr/bin/env bash
# title: The machine you sit at: the quickstart, and on a Mac the development setup
# minutes: 65 to 170
# needs: Docker running with 4 CPUs and 8 GiB of memory, and 20 GB of disk (40 GB on a Mac)
# needs: nobody at the keyboard after one question; about 65 minutes on WSL, 150 to 170 on a Mac
# needs: on a Mac also Homebrew; Docker Desktop and Colima, each for its own check
# check: arm-images | #361 | The amd64 images run on this arm64 machine | thopus needs arm64 images there: say so in the quickstart's page, and take arm64 out of its script
# check: port | #361 | With port 8080 taken, the quickstart says so and makes nothing | port_free in hack/quickstart.sh doesn't see a taken port here
# check: file | #365 | The quickstart from a file, to a merged change, then --down | the step it stopped at is broken on this system; the pods are in the file
# check: pipe | #365, #361 | The same from a pipe, twice: the second run takes the cluster that is there | bash reads the script otherwise from a pipe here, or an earlier cluster is not reused
# check: clone | #365 | The same from a clone | the script depends on where it lies
# check: setup-lite | #366 | ./dev setup --lite on a Mac | the step it stopped at is broken on macOS (dev)
# check: make-check | #366 | make check on a Mac, every step | the step that failed needs Linux: fix it, or name it in docs/dev/development.md
# check: setup-desktop | #366 | ./dev setup with Docker Desktop, and a Kind cluster from it | ./dev setup or Kind doesn't work with Docker Desktop
# check: setup-colima | #366 | ./dev setup with Colima, and a Kind cluster from it | ./dev setup or Kind doesn't work with Colima
#
# It asks once, before the first check, and then goes on without you. It offers
# only what applies to the machine it is on. Everything runs with a home and a
# temporary folder of its own, in one folder, so what the quickstart leaves
# outside its own folder shows, and nothing in your home changes. It uses the
# Docker you have and changes no setting of it. Your other clusters stay: its
# own are named thopus-manual-*.
#
# The Machines workflow (.github/workflows/machines.yml) runs these checks on
# GitHub's machines, with a yes in a file.
#
#   QUICKSTART_RELEASE  test this release's script (v0.34.0), as a stranger
#                       downloads it. Empty: this checkout's script
#   MACHINE_DIR         where its folder thopus-manual-machine goes (default: your home)

WORK=${MACHINE_DIR:-$HOME}/$MANUAL_NAME-machine
CLUSTER=$MANUAL_NAME-quickstart
DEV_CLUSTER=$MANUAL_NAME-dev
KIND_LABEL=io.x-k8s.kind.cluster
UI_PORT=

# which_machine: macos, wsl or linux, and amd64 or arm64.
which_machine() {
  local os arch
  case $(uname -s) in
    Darwin) os=macos ;;
    *) case "$(uname -r)${WSL_DISTRO_NAME:+ microsoft}" in *[Mm]icrosoft*) os=wsl ;; *) os=linux ;; esac ;;
  esac
  arch=$(uname -m)
  # A shell under Rosetta says x86_64 on Apple silicon.
  if [ "$os" = macos ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null)" = 1 ]; then arch=arm64; fi
  case $arch in arm64 | aarch64) arch=arm64 ;; x86_64) arch=amd64 ;; esac
  echo "$os-$arch"
}
MACHINE=$(which_machine)
# Each machine keeps evidence of its own: a pass on WSL is none on a Mac.
# shellcheck disable=SC2034 # hack/manual.sh reads it
EVIDENCE_PART=$MACHINE

mac() { case $MACHINE in macos-*) return 0 ;; *) return 1 ;; esac; }
arm() { case $MACHINE in *-arm64) return 0 ;; *) return 1 ;; esac; }

os_name() {
  if mac; then
    echo "macOS $(sw_vers -productVersion) ($(sw_vers -buildVersion))"
  else
    # shellcheck source=/dev/null
    (. /etc/os-release && echo "$PRETTY_NAME") 2>/dev/null || uname -s
  fi
}

versions() {
  echo "machine: $MACHINE, uname -m says $(uname -m)"
  echo "os: $(os_name)"
  echo "docker: $(docker info --format '{{.ServerVersion}} on {{.OperatingSystem}}, {{.Architecture}}, {{.NCPU}} CPUs, {{.MemTotal}} bytes of memory' || echo none)"
  echo "quickstart: ${QUICKSTART_RELEASE:-of this checkout}"
}

# --- preflight -------------------------------------------------------------------

# docker_context desktop|colima: the name of its Docker context, when it runs.
docker_context() {
  local name=$1
  [ "$name" != desktop ] || name=desktop-linux
  env -u DOCKER_HOST -u DOCKER_CONTEXT docker --context "$name" info >/dev/null 2>&1 && echo "$name"
}

# unfit CHECK: why this machine can't make it, or nothing.
unfit() {
  case $1 in
    arm-images) arm || echo "this machine is amd64, as the images are" ;;
    setup-lite | make-check) mac || echo "only for a Mac: the workflows run it on Linux" ;;
    setup-desktop)
      if ! mac; then echo "only for a Mac"
      elif ! docker_context desktop >/dev/null; then echo "Docker Desktop isn't running. Start it, then: hack/manual.sh run machine $1"; fi ;;
    setup-colima)
      if ! mac; then echo "only for a Mac"
      elif ! docker_context colima >/dev/null; then
        echo "Colima isn't running. brew install colima docker, colima start --cpu 4 --memory 8, then: hack/manual.sh run machine $1"
      fi ;;
  esac
}

# minutes_of CHECK: about how long it takes. On an Intel Mac Homebrew has no
# ready-made packages any more and compiles them.
minutes_of() {
  case $1 in port) echo 1 ;; arm-images) echo 8 ;; setup-lite) if arm; then echo 5; else echo 25; fi ;; make-check) echo 60 ;; setup-*) echo 10 ;; *) echo 20 ;; esac
}

# free_gb DIR
free_gb() { df -Pk "$1" | awk 'NR == 2 { print int($4 / 1048576) }'; }

preflight() {
  local id why kept='' minutes=0 disk=0 cpus memory
  ! cleaning || return 0
  # The path of your home has your name.
  hide "$HOME"
  echo "  machine  $MACHINE: $(os_name)"
  for id in $CHECKS; do
    why=$(unfit "$id")
    if [ -n "$why" ]; then
      without "$id" "$why"
    else
      kept="$kept $id" minutes=$((minutes + $(minutes_of "$id")))
    fi
  done
  CHECKS=$kept
  [ -n "$CHECKS" ] || return 0

  tool git "install git"
  if [ -e "$WORK" ] && [ ! -f "$WORK/.$MANUAL_NAME" ]; then
    missing "the folder $WORK" "it is there and not this sitting's: move it, or set MACHINE_DIR"
  fi
  if wanted arm-images port file pipe clone; then
    disk=20
    tool curl "install curl"
    ! wanted port || tool perl "install perl"
    case ${QUICKSTART_RELEASE:-v0} in v[0-9]*) ;; *) missing QUICKSTART_RELEASE "a release, such as v0.34.0" ;; esac
    if ! command -v docker >/dev/null 2>&1; then
      missing docker "install Docker Desktop, or on a Mac Colima (brew install colima docker)"
    elif ! read -r cpus memory <<<"$(docker info --format '{{.NCPU}} {{.MemTotal}}' 2>/dev/null)" || [ "${memory:-0}" = 0 ]; then
      missing "a running Docker" "start it (Docker Desktop, or colima start --cpu 4 --memory 8); on WSL, turn on the integration for this distro"
    else
      have "docker"
      # 8 GiB as Docker counts it, less what its machine keeps.
      if [ "$cpus" -ge 4 ] && [ "$memory" -ge 7000000000 ]; then
        have "$cpus CPUs and $((memory / 1000000000)) GB of memory for Docker"
      else
        missing "4 CPUs and 8 GiB for Docker" "it has $cpus CPUs and $((memory / 1000000000)) GB: Docker Desktop's Settings, Resources; or colima stop, colima start --cpu 4 --memory 8"
      fi
    fi
  fi
  if wanted setup-lite make-check setup-desktop setup-colima; then
    disk=$((disk + 20))
    if xcode-select -p >/dev/null 2>&1; then have "Apple's command line tools"; else missing "Apple's command line tools" "xcode-select --install"; fi
    if [ -x /opt/homebrew/bin/brew ] || [ -x /usr/local/bin/brew ] || command -v brew >/dev/null 2>&1; then
      have Homebrew
    else
      missing Homebrew "https://brew.sh"
    fi
  fi
  if [ "$(free_gb "${MACHINE_DIR:-$HOME}")" -ge "$disk" ]; then
    have "$disk GB of disk"
  else
    missing "$disk GB of disk" "${MACHINE_DIR:-$HOME} has $(free_gb "${MACHINE_DIR:-$HOME}") GB free"
  fi
  if [ "$MISSING" = 0 ]; then plan "$minutes" "$disk"; fi
}

# plan MINUTES GB: what will be made, and the one question. will_make asks in
# each check, which would keep the person at the machine.
plan() {
  printf '\nThis takes about %s minutes and up to %s GB, a part of it downloads:%s\n' "$1" "$2" "$CHECKS"
  [ "$MACHINE" != linux-amd64 ] || echo "The Quickstart workflow shows the same on Linux each week: no person has to."
  echo "This will be made:"
  if wanted file pipe clone; then echo "  Kind cluster $CLUSTER, once for each check, removed at its end"; fi
  if wanted setup-desktop setup-colima; then echo "  Kind cluster $DEV_CLUSTER, removed at the end of its check"; fi
  echo "  folder $WORK, until: hack/manual.sh clean machine"
  if wanted setup-lite make-check setup-desktop setup-colima; then
    echo "  the Homebrew formulae of ./dev setup that you lack, which stay (BREW_FORMULAE in dev)"
  fi
  if wanted file pipe clone setup-desktop setup-colima; then
    echo "  Kind's node image and network in Docker, which stay (docker image ls kindest/node)"
  fi
  [ "${cmd:-}" = run ] || return 0
  echo "Nothing asks again after this. Leave the computer on power, awake and online."
  confirm "Make it, and go on without you?" || { missing "your yes" "nothing is made without it"; return 0; }
  # A Mac stays awake as long as this script runs.
  if mac && command -v caffeinate >/dev/null 2>&1; then caffeinate -i -w $$ >/dev/null 2>&1 & fi
}

# --- what the checks share -------------------------------------------------------

# work: the sitting's folder, with a docker in it that keeps your home, so your
# login helper works as ever.
work() {
  mkdir -p "$WORK/bin" "$WORK/home" "$WORK/tmp"
  touch "$WORK/.$MANUAL_NAME"
  # shellcheck disable=SC2016 # the shim's own shell expands it
  printf '#!/bin/sh\nHOME=$MACHINE_HOME exec "$MACHINE_DOCKER" "$@"\n' >"$WORK/bin/docker"
  chmod +x "$WORK/bin/docker"
}

# wipe DIR: ours alone. Go makes its module cache read-only.
wipe() {
  case $1 in "$WORK"/?* | "$WORK") ;; *) return 1 ;; esac
  [ -e "$1" ] || return 0
  chmod -R u+w "$1" 2>/dev/null || true
  rm -rf "$1"
}

# apart CMD...: CMD with an empty home and temporary folder, and without the
# settings of yours that would lead it elsewhere: a model key above all. Nor does
# it get the kit's own pipes (5 to 8), which a port-forward would hold open.
apart() (
  # shellcheck disable=SC2086 # names of variables
  unset ${!XDG_*} ${!THOPUS_*} ${!HELM_*} ${!GHCR_*} KUBECONFIG KUBECACHEDIR
  MACHINE_HOME=$HOME MACHINE_DOCKER=$(command -v docker || true)
  DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker}
  [ -z "$MACHINE_DOCKER" ] || PATH=$WORK/bin:$PATH
  HOME=$WORK/home TMPDIR=$WORK/tmp
  export MACHINE_HOME MACHINE_DOCKER DOCKER_CONFIG HOME TMPDIR PATH
  "$@" 5>&- 6>&- 7>&- 8>&-
)

# clusters: every Kind cluster of this Docker, yours too.
clusters() { docker ps -a --filter "label=$KIND_LABEL" --format "{{.Label \"$KIND_LABEL\"}}" | sort -u; }
# drop_cluster NAME: one of ours.
drop_cluster() {
  local ids
  case $1 in "$MANUAL_NAME"-*) ;; *) return 1 ;; esac
  ids=$(docker ps -aq --filter "label=$KIND_LABEL=$1") || return 1
  # shellcheck disable=SC2086 # one id a word
  [ -z "$ids" ] || docker rm -f -v $ids >/dev/null
}
# forwards: the port-forwards of the sitting's clusters, by their kubeconfig.
forwards() { ps -A -ww -o pid= -o command= | awk -v w="$WORK/" 'index($0, w) && / port-forward / && !/awk/'; }
stop_forwards() { forwards | awk '{ print $1 }' | while read -r pid; do kill "$pid" 2>/dev/null || true; done; }

# asked PORT: curl's exit code for a request to it: 0 a page, 7 nothing listens.
asked() {
  local rc=0
  curl -fsS --noproxy '*' -m 5 -o /dev/null "http://localhost:$1/" >/dev/null 2>&1 || rc=$?
  echo "$rc"
}
free_port() {
  local port=18080
  while [ "$(asked $port)" != 7 ] && [ $port -lt 18100 ]; do port=$((port + 1)); done
  echo $port
}

# nothing WHAT LIST: LIST is empty, or names what is left.
nothing() { if [ -z "$2" ]; then pass "no $1 is left"; else fail "$1 left:"; printf '%s\n' "$2"; fi; }

# script_url: where the release under test has its script.
script_url() { echo "https://github.com/JairJosafath/thopus/releases/download/$QUICKSTART_RELEASE/quickstart.sh"; }
# script: the quickstart's text, as the pipe gets it.
script() { if [ -n "${QUICKSTART_RELEASE:-}" ]; then curl -fsSL "$(script_url)"; else cat "$ROOT/hack/quickstart.sh"; fi; }

# prepare HOW: nothing of an earlier try, and the script where HOW has it.
prepare() {
  local part
  work
  stop_forwards
  drop_cluster "$CLUSTER"
  for part in home tmp clone; do wipe "$WORK/$part"; done
  work
  case $1 in
    file) script >"$WORK/quickstart.sh" ;;
    clone)
      if [ -n "${QUICKSTART_RELEASE:-}" ]; then
        git clone -q --depth 1 --branch "$QUICKSTART_RELEASE" https://github.com/JairJosafath/thopus.git "$WORK/clone"
      else
        git clone -q "$ROOT" "$WORK/clone"
      fi ;;
  esac
}

# quickstart HOW [OPTION]: the script as HOW runs it. It may wait longer than by
# default, since nobody waits for it.
quickstart() {
  local how=$1 with="env THOPUS_CLUSTER_NAME=$CLUSTER THOPUS_WAIT_MINUTES=40${UI_PORT:+ THOPUS_UI_PORT=$UI_PORT}"
  shift
  # shellcheck disable=SC2086 # $with is a command and its settings
  case $how in
    file) (cd "$WORK" && apart $with bash quickstart.sh "$@" </dev/null) ;;
    pipe) script | (cd "$WORK" && apart $with bash -s -- "$@") ;;
    clone) (cd "$WORK/clone" && apart $with bash hack/quickstart.sh "$@" </dev/null) ;;
  esac
}

# why_not: what the cluster says after a run that failed.
why_not() {
  local kubectl config=$WORK/home/.thopus/kubeconfig
  [ -f "$config" ] || return 0
  kubectl=$(command -v kubectl || echo "$WORK/home/.thopus/bin/kubectl")
  # Its cache isn't the quickstart's, so it doesn't belong among what that leaves.
  set -- --kubeconfig "$config" --cache-dir "$WORK/kube-cache"
  echo "--- the cluster at that moment"
  apart "$kubectl" "$@" get problems,crews,tasks -A || true
  apart "$kubectl" "$@" get pods -A -o wide || true
  # A pod that keeps ending says why in its own words only.
  apart "$kubectl" "$@" get pods -A --no-headers 2>/dev/null | awk '$4 ~ /BackOff|Error/ { print $1, $2 }' | while read -r ns pod; do
    echo "--- the last words of $ns/$pod"
    apart "$kubectl" "$@" -n "$ns" logs "$pod" --all-containers --previous --tail 20 </dev/null || true
  done
  apart "$kubectl" "$@" get events -A --field-selector type=Warning --sort-by=.lastTimestamp | tail -n 25 || true
  echo "---"
}

# walk HOW: from the command to a merged change, --status, --down, and what is left.
walk() {
  local how=$1 before out start took
  # Its own kernel can't run the images, so no cluster on it can.
  [ "$(recall images)" != no ] || skip "this machine doesn't run the amd64 images (check arm-images)"
  prepare "$how"
  before=$(clusters)
  UI_PORT=$(free_port)
  note "the UI's port is $UI_PORT; kind, kubectl and helm on PATH: $(command -v kind kubectl helm | tr '\n' ' ')"
  start=$SECONDS
  if quickstart "$how"; then
    took=$((SECONDS - start))
    pass "from the command to a merged change: $((took / 60))m$((took % 60))s"
    note "each step's end, in seconds: $(tr '\n' ' ' <"$WORK/home/.thopus/timings")"
    same "the UI on port $UI_PORT answers curl with" "$(asked "$UI_PORT")" 0
    out=$(quickstart "$how" --status 2>&1) || fail "--status (exit $?)"
    printf '%s\n' "$out"
    has "--status" "$out" Merged
    [ "$how" != pipe ] || again "$how"
  else
    fail "no merged change (exit $?), after $((SECONDS - start)) seconds"
    why_not
  fi
  succeeds "--down" quickstart "$how" --down
  same "the Kind clusters, before and after" "$(clusters | tr '\n' ' ')" "$(printf '%s\n' "$before" | sed '/^$/d' | tr '\n' ' ')"
  nothing "port-forward" "$(forwards)"
  same "port $UI_PORT: curl's code, where 7 is nobody" "$(asked "$UI_PORT")" 7
  nothing "file outside THOPUS_HOME" \
    "$(find "$WORK/home" "$WORK/tmp" -mindepth 1 ! -path "$WORK/home/.thopus" ! -path "$WORK/home/.thopus/*")"
  note "in THOPUS_HOME: $(find "$WORK/home/.thopus" -mindepth 1 -maxdepth 1 2>/dev/null | sed 's|.*/||' | sort | tr '\n' ' ')"
  # What the script missed is ours to remove.
  stop_forwards
  drop_cluster "$CLUSTER"
}

# again HOW: a second run finds the cluster of the first.
again() {
  local out start=$SECONDS
  if out=$(quickstart "$1" 2>&1); then pass "a second run ends well, in $((SECONDS - start)) seconds"; else fail "a second run (exit $?)"; fi
  printf '%s\n' "$out"
  has "the second run" "$out" "It exists; using it."
  same "clusters named $CLUSTER" "$(clusters | grep -cx "$CLUSTER" || true)" 1
}

# --- the quickstart --------------------------------------------------------------

check_arm_images() {
  local image version had
  work
  # shellcheck disable=SC2016 # the script's text
  version=${QUICKSTART_RELEASE:-$(sed -n 's/^VERSION=${THOPUS_VERSION:-\(.*\)}$/\1/p' "$ROOT/hack/quickstart.sh")}
  image=ghcr.io/jairjosafath/thopus/go:${version#v}
  had=$(docker image ls -q "$image")
  remember images no
  if docker run --rm --platform linux/amd64 --entrypoint go "$image" version; then
    remember images yes
    pass "an amd64 image starts"
    # What a Crew's checks do: compile and run. Emulation breaks here first, or
    # hangs, so it gets 15 minutes.
    succeeds "Go compiles and tests in it, three times" docker run --rm --platform linux/amd64 --entrypoint timeout "$image" 900 sh -c '
      set -e
      mkdir /tmp/x && cd /tmp/x && go mod init x
      printf "package x\nimport \"testing\"\nfunc TestX(t *testing.T) {}\n" >x_test.go
      for n in 1 2 3; do go clean -cache && go vet ./... && go test ./...; done'
  else
    fail "an amd64 image doesn't start (exit $?)"
    note "Docker Desktop: Settings, General, Use Rosetta. Colima: colima start --vm-type vz --vz-rosetta. Linux: the package qemu-user-static."
  fi
  # Only when it wasn't yours before.
  [ -n "$had" ] || docker image rm "$image" >/dev/null 2>&1 || true
}

check_port() {
  local before out rc=0 holder=
  prepare file
  before=$(clusters)
  if [ "$(asked 8080)" = 7 ]; then
    perl -MIO::Socket::INET -e '
      my $s = IO::Socket::INET->new(LocalAddr => "127.0.0.1", LocalPort => 8080, Listen => 5, ReuseAddr => 1) or exit 1;
      alarm 120;
      while (my $c = $s->accept) { print $c "HTTP/1.0 200 OK\r\n\r\nsomeone else\n"; close $c }' >/dev/null 2>&1 &
    holder=$!
    sleep 1
  else
    note "something of yours has port 8080 already"
  fi
  UI_PORT=
  out=$(quickstart file 2>&1) || rc=$?
  [ -z "$holder" ] || kill "$holder" 2>/dev/null || true
  printf '%s\n' "$out"
  same "the script's exit code" "$rc" 1
  has "it" "$out" "port 8080 on this machine is taken"
  has "it" "$out" "nothing was made"
  has "it" "$out" "THOPUS_UI_PORT=8090"
  same "the Kind clusters, before and after" "$(clusters | tr '\n' ' ')" "$(printf '%s\n' "$before" | sed '/^$/d' | tr '\n' ' ')"
  note "that another port works is in the other checks: none uses 8080"
  stop_forwards
  drop_cluster "$CLUSTER"
}

check_file() { walk file; }
check_pipe() { walk pipe; }
check_clone() { walk clone; }

# --- the development environment, on a Mac ----------------------------------------

# in_dev CMD...: in the sitting's own clone, as on a Mac where nobody set anything up.
in_dev() { (cd "$WORK/dev" && apart "$@" </dev/null); }

# new_dev: a fresh clone of this checkout's commit, whose .dev/ is its own.
new_dev() {
  work
  wipe "$WORK/dev"
  git clone -q "$ROOT" "$WORK/dev"
}

check_setup_lite() {
  local start=$SECONDS
  new_dev
  # Apple's bash 3.2, where ./dev starts.
  succeeds "./dev setup --lite" in_dev /bin/bash ./dev setup --lite
  note "it took $((SECONDS - start)) seconds; .dev/ is $(du -sh "$WORK/dev/.dev" | cut -f1)"
  succeeds "the project's Go runs" in_dev ./dev run go version
}

check_make_check() {
  local start log=$WORK/make-check.log rc=0
  if [ ! -x "$WORK/dev/.dev/bin/kubebuilder" ]; then
    new_dev
    in_dev /bin/bash ./dev setup --lite || stop "./dev setup --lite (exit $?)"
  fi
  start=$SECONDS
  # Every step: a clone without a change would skip them all.
  in_dev ./dev run make check FORCE=1 >"$log" 2>&1 || rc=$?
  grep -E '^ *(--- )?FAIL' "$log" | head -n 60 || true
  echo "--- the end of its output"
  tail -n 60 "$log"
  echo "---"
  note "it took $(((SECONDS - start) / 60)) minutes; all of its output is in $log"
  same "make check's exit code" "$rc" 0
}

# full_setup desktop|colima: ./dev setup with that Docker, and a cluster from its Kind.
# DOCKER_CONTEXT picks it for these commands alone; your current context stays.
full_setup() {
  local context out
  context=$(docker_context "$1") || stop "it isn't running"
  note "docker context $context: $(docker --context "$context" info --format '{{.ServerVersion}} on {{.OperatingSystem}}, {{.NCPU}} CPUs, {{.MemTotal}} bytes')"
  [ -d "$WORK/dev/.git" ] || new_dev
  unset DOCKER_HOST
  export DOCKER_CONTEXT=$context
  drop_cluster "$DEV_CLUSTER"
  out=$(in_dev /bin/bash ./dev setup --full 2>&1) || fail "./dev setup (exit $?)"
  printf '%s\n' "$out"
  has "./dev setup" "$out" "docker: ok"
  has "./dev setup" "$out" "Ready."
  succeeds "a Kind cluster" in_dev ./dev run kind create cluster --name "$DEV_CLUSTER" --wait 180s
  out=$(in_dev ./dev run kubectl --context "kind-$DEV_CLUSTER" get nodes -o wide 2>&1) || fail "kubectl (exit $?)"
  printf '%s\n' "$out"
  has "its node" "$out" " Ready "
  succeeds "it is deleted" in_dev ./dev run kind delete cluster --name "$DEV_CLUSTER"
  nothing "cluster $DEV_CLUSTER" "$(clusters | grep -x "$DEV_CLUSTER" || true)"
  drop_cluster "$DEV_CLUSTER"
}
check_setup_desktop() { full_setup desktop; }
check_setup_colima() { full_setup colima; }

# --- clean -----------------------------------------------------------------------

# listed [CONTEXT]: this Docker's clusters of ours, as made says them.
listed() {
  local all
  all=$(clusters) || return 1
  printf '%s\n' "$all" | awk -v n="$MANUAL_NAME-" -v at="${1:+@$1}" \
    'index($0, n) == 1 { print "cluster:" $0 at "\tKind cluster " $0 at }'
}
made() {
  local name context
  forwards | awk -v n="$MANUAL_NAME" '{ print "process:" $1 "\tport-forward of " n }'
  if command -v docker >/dev/null 2>&1; then
    listed || return 1
    # The development cluster may be in a Docker that isn't the current one.
    if mac; then
      for name in desktop colima; do
        context=$(docker_context "$name") || continue
        # shellcheck disable=SC2030,SC2031 # for this listing alone
        (unset DOCKER_HOST; export DOCKER_CONTEXT=$context; listed "$context") || return 1
      done
    fi
  fi
  [ ! -f "$WORK/.$MANUAL_NAME" ] || printf 'folder\tfolder %s\n' "$WORK"
}
# shellcheck disable=SC2030,SC2031 # the context is for one cluster alone
unmake() {
  case $1 in
    process:*) kill "${1#process:}" ;;
    cluster:*@*) (unset DOCKER_HOST; export DOCKER_CONTEXT=${1#*@}; id=${1#cluster:}; drop_cluster "${id%@*}") ;;
    cluster:*) drop_cluster "${1#cluster:}" ;;
    folder) [ -f "$WORK/.$MANUAL_NAME" ] && wipe "$WORK" ;;
    *) return 1 ;;
  esac
}
