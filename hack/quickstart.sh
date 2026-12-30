#!/usr/bin/env bash
# One command from a machine with Docker to a factory that has taken an idea
# to a merged change, with no model and no token (#53, #610): a Kind cluster
# of its own, Agent Sandbox, the published chart with Gitea and its runners,
# and a Problem the stand-in Agent plans, implements and reviews; it ends
# when the first change is merged, and says how long that took. Given a
# model key, the same command does it with the chart's real Agents. It
# follows docs/getting-started.md, sections 1 and 2, and
# docs/getting-started/quickstart.md, step for step, after one question the
# guide doesn't ask: can the release's chart be pulled at all? A release
# that isn't published, or a registry that wants a login it wasn't given,
# end it there. So does a UI port that something else already uses.
#
#   hack/quickstart.sh              bring the factory up, on the stand-in Agent
#   hack/quickstart.sh --key        the same with real agents: asks for a model key
#   hack/quickstart.sh --open       open the UI in your browser; installs first if nothing is here
#   hack/quickstart.sh --open git   the built-in Git host's address and sign-in
#   hack/quickstart.sh --new-code   a new setup link, for a lost password or an old code
#   hack/quickstart.sh --upgrade    move the factory to this script's release
#   hack/quickstart.sh --status     what the factory is doing
#   hack/quickstart.sh --down       remove the cluster and the port-forwards
#   hack/quickstart.sh --dry-run    print the commands instead of running them
#
# To change anything in the UI you sign in. The first time that takes the setup
# link, http://localhost:8080/#setup=CODE, whose code works once, for 24 hours.
# The script prints the link on a terminal only, since other output may be kept
# in a file, and puts the code in no argument of a program: --open gives it to
# the browser in a page that only you can read, and removes that page at once.
# --new-code ends every sign-in, and nothing else is lost. --upgrade keeps your
# apps and what you set with Helm, except what this script sets for one machine;
# for a newer release, run --upgrade of that release's script.
#
# The key, a Claude token from `claude setup-token` or an Anthropic API key,
# goes on stdin into Secret claude-credentials in thopus-system, which only
# the model proxy reads: the agents' sandboxes never hold it, and it is never
# in an argument or printed. Asked for without echo, or THOPUS_MODEL_KEY.
#
# It touches nothing of yours: the cluster's kubeconfig is its own file
# (THOPUS_HOME/kubeconfig, never ~/.kube/config), what helm and kubectl keep
# goes into THOPUS_HOME too, helm never reads your Docker login, and kind,
# kubectl and helm are used from PATH when they are there, else downloaded
# once into THOPUS_HOME/bin at the versions below and checked against their
# sha256. Docker keeps Kind's node image and its network, kind, after --down.
# Runs on Linux, macOS and WSL with bash 3.2 or later.
#
#   THOPUS_VERSION       the release to install (default: the one this script shipped with)
#   THOPUS_HOME          where its files go (default ~/.thopus)
#   THOPUS_CLUSTER_NAME  the Kind cluster's name (default thopus-quickstart)
#   THOPUS_PROJECT       the project's namespace (default webshop)
#   THOPUS_UI_PORT       the UI's port on localhost (default 8080)
#   THOPUS_GIT_PORT      the built-in Git host's port on localhost, for --open git (default 3000)
#   THOPUS_REGISTRY      where the chart and images are (default ghcr.io/jairjosafath/thopus)
#   THOPUS_MODEL_KEY     the model key, instead of asking for it; set, it means --key
#   THOPUS_WAIT_MINUTES  how long it waits for the images, the plan and the merge, each (default
#                        20, and 45 with a model key: a real planner takes 10 to 30)
#   GHCR_USER, GHCR_TOKEN  a user and a token for THOPUS_REGISTRY's host, only
#                       for a registry of your own that wants a login (the
#                       published packages on GHCR need none): they log helm
#                       in and become the pull secret
#                       (docs/getting-started/dedicated.md)
set -euo pipefail

# The release this script installs. hack/release.sh bumps it with the chart.
VERSION=${THOPUS_VERSION:-0.34.1}
THOPUS_HOME=${THOPUS_HOME:-$HOME/.thopus}
CLUSTER=${THOPUS_CLUSTER_NAME:-thopus-quickstart}
PROJECT=${THOPUS_PROJECT:-webshop}
UI_PORT=${THOPUS_UI_PORT:-8080}
GIT_PORT=${THOPUS_GIT_PORT:-3000}
REGISTRY=${THOPUS_REGISTRY:-ghcr.io/jairjosafath/thopus}
REGISTRY_HOST=${REGISTRY%%/*}
KUBECONFIG_FILE=$THOPUS_HOME/kubeconfig
# One node: four sandboxes at most, workspaces in memory (#123), and the CI
# runners' requests Verify Release gives a hosted runner, since the chart's
# (500m and 1Gi a go job, a CPU and 2Gi the image runner) left a go job's pod
# Pending on a 4-CPU node, so the stand-in's change never merged (#610).
KIND_TUNING="agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi"
KIND_TUNING+=",runners.go.resources.requests.cpu=100m,runners.go.resources.requests.memory=128Mi"
KIND_TUNING+=",runners.go-release.resources.requests.cpu=100m,runners.go-release.resources.requests.memory=128Mi"
KIND_TUNING+=",runners.image.resources.requests.cpu=100m,runners.image.resources.requests.memory=128Mi"
# thopus-chat runs and waits until somebody makes a Chat. Off in the chart itself.
CHAT="chat.enabled=true"
BIN=$THOPUS_HOME/bin
# What helm and kubectl would else keep in ~/.cache, ~/.config, ~/.local and
# ~/.kube (#365); --down removes it. A setting of the caller's own that names
# one of helm's files would win over the folders, so those are dropped.
CACHE=$THOPUS_HOME/quickstart-cache
export KUBECACHEDIR=$CACHE/kube
export HELM_CACHE_HOME=$CACHE/helm/cache HELM_CONFIG_HOME=$CACHE/helm/config HELM_DATA_HOME=$CACHE/helm/data
unset HELM_REPOSITORY_CACHE HELM_REPOSITORY_CONFIG HELM_CONTENT_CACHE HELM_PLUGINS
# A Docker config folder without your login, and helm's registry logins.
DOCKER_CONFIG_OWN=$CACHE/docker
export HELM_REGISTRY_CONFIG=$DOCKER_CONFIG_OWN/config.json
# Each step's end, in seconds from the start: "<step> <seconds>" per line.
# The Quickstart workflow reports it (.github/workflows/quickstart.yml).
TIMINGS=$THOPUS_HOME/timings
# Set below, once it is known whether a model key is given.
WAIT_MINUTES=${THOPUS_WAIT_MINUTES:-}

# The tools it downloads when PATH has none, and their sha256 per platform.
KIND_VERSION=v0.30.0
KUBECTL_VERSION=v1.34.1
HELM_VERSION=v4.3.0
AGENT_SANDBOX_VERSION=v1.0.4
sha256_of() {
  case $1 in
    kind-linux-amd64) echo 517ab7fc89ddeed5fa65abf71530d90648d9638ef0c4cde22c2c11f8097b8889 ;;
    kind-linux-arm64) echo 7ea2de9d2d190022ed4a8a4e3ac0636c8a455e460b9a13ccf19f15d07f4f00eb ;;
    kind-darwin-amd64) echo 4f0b6e3b88bdc66d922c08469f05ef507d4903dd236e6319199bb9c868eed274 ;;
    kind-darwin-arm64) echo ceaf40df1d1551c481fb50e3deb5c3deecad5fd599df5469626b70ddf52a1518 ;;
    kubectl-linux-amd64) echo 7721f265e18709862655affba5343e85e1980639395d5754473dafaadcaa69e3 ;;
    kubectl-linux-arm64) echo 420e6110e3ba7ee5a3927b5af868d18df17aae36b720529ffa4e9e945aa95450 ;;
    kubectl-darwin-amd64) echo bb211f2b31f2b3bc60562b44cc1e3b712a16a98e9072968ba255beb04cefcfdf ;;
    kubectl-darwin-arm64) echo d80e5fa36f2b14005e5bb35d3a72818acb1aea9a081af05340a000e5fbdb2f76 ;;
    helm-linux-amd64) echo 86584a54def73570558f66f5111cc53dfed56689637ae32c1201205d494f54fb ;;
    helm-linux-arm64) echo 31c5794dd55c66a51e6b7d2e2ac7a114ae8b1de41ff1d9ba51748ac973b06a08 ;;
    helm-darwin-amd64) echo 347a784877e0e20eac865e8d1c36a80f6bb0861d6f29abd34defb6570ef95d92 ;;
    helm-darwin-arm64) echo d3870437e1e95b67f8edbde964156c84a26503f560821d40c542441658934fba ;;
  esac
}

# This script's file, empty when there is none to run again: piped into bash,
# $0 is "bash", and the hints named that (#365).
SCRIPT=${BASH_SOURCE[0]:-}
case $SCRIPT in /dev/* | /proc/*) SCRIPT= ;; esac
SCRIPT_URL=https://github.com/JairJosafath/thopus/releases/download/v$VERSION/quickstart.sh
# The newest release's, which --upgrade is for.
LATEST_URL=https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
# again [OPTION [SETTING]]: the command that runs this script again. Piped, the
# script can't ask for a key, since its stdin is the script: --key needs a file.
again() {
  local option=${1:-} setting=${2:+$2 }
  if [ -n "$SCRIPT" ]; then
    echo "${setting}bash $SCRIPT${option:+ $option}"
  elif [ "$option" = --key ]; then
    echo "curl -fsSLO $SCRIPT_URL && ${setting}bash quickstart.sh --key"
  else
    echo "curl -fsSL $SCRIPT_URL | ${setting}bash${option:+ -s -- $option}"
  fi
}

say() { printf '\n==> %s\n' "$*"; }
die() {
  printf 'quickstart: %s\n' "$*" >&2
  exit 1
}

DRY=
# run CMD...: the command, or its line under --dry-run.
run() {
  if [ -n "$DRY" ]; then
    printf '+ %s\n' "$*"
  else
    "$@"
  fi
}

platform() {
  local os arch
  case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) die "runs on Linux, macOS and WSL, not on $(uname -s)" ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "runs on amd64 and arm64, not on $(uname -m)" ;;
  esac
  echo "$os-$arch"
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

# fetch NAME URL: downloads URL to BIN/NAME.part and checks it against NAME's
# pinned sha256 for this platform; a file that differs is removed.
fetch() {
  local name=$1 url=$2 p want got
  p=$(platform) || exit 1
  want=$(sha256_of "$name-$p")
  [ -n "$want" ] || die "no pinned sha256 for $name on $p"
  mkdir -p "$BIN"
  curl -fsSL --retry 3 -o "$BIN/$name.part" "$url" || die "could not download $url"
  got=$(sha256_file "$BIN/$name.part")
  if [ "$got" != "$want" ]; then
    rm -f "$BIN/$name.part"
    die "$url has sha256 $got, not the pinned $want; nothing was installed"
  fi
}

# tool NAME: NAME from PATH, else from BIN, downloading it there first.
tool() {
  local name=$1 p os arch
  if command -v "$name" >/dev/null 2>&1; then
    command -v "$name"
    return
  fi
  if [ ! -x "$BIN/$name" ]; then
    p=$(platform) || exit 1
    os=${p%-*} arch=${p#*-}
    printf 'quickstart: no %s on PATH; downloading it to %s\n' "$name" "$BIN" >&2
    case $name in
      kind)
        fetch kind "https://github.com/kubernetes-sigs/kind/releases/download/$KIND_VERSION/kind-$p"
        mv "$BIN/kind.part" "$BIN/kind"
        ;;
      kubectl)
        fetch kubectl "https://dl.k8s.io/release/$KUBECTL_VERSION/bin/$os/$arch/kubectl"
        mv "$BIN/kubectl.part" "$BIN/kubectl"
        ;;
      helm)
        fetch helm "https://get.helm.sh/helm-$HELM_VERSION-$p.tar.gz"
        tar -xzOf "$BIN/helm.part" "$p/helm" >"$BIN/helm"
        rm -f "$BIN/helm.part"
        ;;
    esac
    chmod +x "$BIN/$name"
  fi
  echo "$BIN/$name"
}

# The Problem the stand-in Agent works: config/samples/problem/stand-in.yaml, in
# the project's namespace. hack/quickstart_test.sh keeps the two in step.
problem() {
  cat <<EOF
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: stand-in-demo
  namespace: $PROJECT
spec:
  idea: >-
    A small command-line tool, planned by the stand-in Agent to show the loop
    from an idea to a Crew working an issue.
  agents:
    planner: {name: stand-in}
    implementer: {name: stand-in}
    reviewer: {name: stand-in}
  releaseCadence:
    every: Release
EOF
}

# The Problem the chart's real Agents work, given a key:
# config/samples/problem/first-run.yaml, in the project's namespace.
# hack/quickstart_test.sh keeps the two in step.
problem_real() {
  cat <<EOF
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: first-run
  namespace: $PROJECT
spec:
  idea: >-
    A small command-line tool that prints a greeting for the name it is
    given, with a test; one Unit and one issue are enough.
  agents:
    planner: {name: planner}
    implementer: {name: implementer}
    reviewer: {name: reviewer}
  releaseCadence:
    every: Release
EOF
}

# mark STEP: notes that STEP ended now, in TIMINGS.
mark() {
  [ -n "$DRY" ] || echo "$1 $((SECONDS - STARTED))" >>"$TIMINGS"
}

# key_name KEY: the key of Secret claude-credentials the model proxy reads it
# from: a Claude token (sk-ant-oat...) is CLAUDE_CODE_OAUTH_TOKEN, any other
# key an API key, ANTHROPIC_API_KEY.
key_name() {
  case $1 in
    sk-ant-oat*) echo CLAUDE_CODE_OAUTH_TOKEN ;;
    *) echo ANTHROPIC_API_KEY ;;
  esac
}

# store_key KUBECTL: the model key into Secret claude-credentials in
# thopus-system, on stdin and never in an argument. Only the model proxy
# mounts it; the Agents name it and hold nothing (docs/getting-started.md,
# "2. The agents' token").
store_key() {
  local kubectl=$1 name
  name=$(key_name "$MODEL_KEY")
  say "The model key, as $name of Secret claude-credentials, which only the model proxy reads"
  if [ -n "$DRY" ]; then
    printf '+ %s -n thopus-system create secret generic claude-credentials --from-file=%s=/dev/stdin\n' "$kubectl" "$name"
    return
  fi
  printf '%s' "$MODEL_KEY" | $kubectl -n thopus-system create secret generic claude-credentials \
    --from-file="$name=/dev/stdin" --dry-run=client -o yaml | $kubectl apply -f - >/dev/null
}

# until_planned KUBECTL NAME: waits for Problem NAME's plan, and ends the
# script at once on Failed or NeedsInput rather than at the timeout.
until_planned() {
  local kubectl=$1 name=$2 phase deadline=$((SECONDS + WAIT_MINUTES * 60))
  if [ -n "$DRY" ]; then
    printf '+ %s -n %s get problem/%s -o jsonpath={.status.phase}   until Planned, for %s minutes at most\n' "$kubectl" "$PROJECT" "$name" "$WAIT_MINUTES"
    return
  fi
  while :; do
    phase=$($kubectl -n "$PROJECT" get "problem/$name" -o 'jsonpath={.status.phase}' 2>/dev/null || true)
    case $phase in
      Planned) return 0 ;;
      Failed | NeedsInput)
        $kubectl -n "$PROJECT" get "problem/$name" -o 'jsonpath={range .status.conditions[*]}{.reason}: {.message}{"\n"}{end}' >&2 || true
        die "Problem $name is $phase, for the reason above"
        ;;
    esac
    [ "$SECONDS" -lt "$deadline" ] || die "Problem $name is ${phase:-not planned}, not Planned, after $WAIT_MINUTES minutes; to see the factory: $(again --status)"
    sleep 5
  done
}

# until_merged KUBECTL NAME: waits until an Implement Task of a Crew Problem
# NAME made is Merged, a change on the Unit's main branch, and prints its
# name. Its own Crews only: on a cluster the stand-in already ran, a key's
# Problem waits for its own change.
until_merged() {
  local kubectl=$1 name=$2 crews tasks merged deadline=$((SECONDS + WAIT_MINUTES * 60))
  if [ -n "$DRY" ]; then
    printf '+ %s -n %s get tasks   until an Implement Task of Problem %s is Merged\n' "$kubectl" "$PROJECT" "$name" >&2
    return
  fi
  while :; do
    crews=$($kubectl -n "$PROJECT" get "problem/$name" -o 'jsonpath={.status.created[?(@.kind=="Crew")].name}' 2>/dev/null || true)
    tasks=$($kubectl -n "$PROJECT" get tasks -o 'jsonpath={range .items[*]}{.spec.kind} {.status.phase} {.metadata.labels.factory\.thopus\.io/crew} {.metadata.name}{"\n"}{end}' 2>/dev/null || true)
    merged=$(awk -v crews=" $crews " '$1 == "Implement" && $2 == "Merged" && index(crews, " " $3 " ") { print $4; exit }' <<<"$tasks")
    if [ -n "$merged" ]; then
      echo "$merged"
      return 0
    fi
    if [ "$SECONDS" -ge "$deadline" ]; then
      printf '%s\n' "$tasks" >&2
      die "no change of Problem $name merged after $WAIT_MINUTES minutes; to see the factory: $(again --status)"
    fi
    sleep 5
  done
}

# forwarding [NAME]: the port-forward this script started for NAME, ui or git,
# still runs.
forwarding() {
  local file=$THOPUS_HOME/${1:-ui}-forward.pid
  [ -f "$file" ] && kill -0 "$(cat "$file")" 2>/dev/null
}

# stop_forward [NAME]: ends it, and waits a moment for it to let go of the port.
stop_forward() {
  local file=$THOPUS_HOME/${1:-ui}-forward.pid pid n=0
  if [ -f "$file" ]; then
    pid=$(cat "$file")
    kill "$pid" 2>/dev/null || true
    while kill -0 "$pid" 2>/dev/null && [ $n -lt 10 ]; do
      sleep 0.1
      n=$((n + 1))
    done
    rm -f "$file"
  fi
}

# ask_port [PORT]: curl's exit code for a request to the port, the UI's unless
# named, on this machine, never through a proxy: 0 a page, 7 nothing listens.
# 127 without curl, which only the downloads need: then nothing here can tell.
ask_port() {
  local rc=0
  curl -fsS --noproxy '*' -m 5 -o /dev/null "http://localhost:${1:-$UI_PORT}/" >/dev/null 2>&1 || rc=$?
  echo "$rc"
}

# port_free: ends the script when something else listens on the UI's port. The
# port-forward of an earlier run is ours, and is replaced.
port_free() {
  [ -z "$DRY" ] && ! forwarding || return 0
  case $(ask_port) in
    6 | 7 | 127) ;;
    *) die "port $UI_PORT on this machine is taken, and the UI needs one; nothing was made. Pick another: $(again "${1:-}" THOPUS_UI_PORT=8090)" ;;
  esac
}

# forward KUBECTL NAME NAMESPACE SERVICE PORT TARGET: a port-forward to SERVICE,
# in the background. Exit 1 when it ended or nothing answers through it within 30
# seconds, and when another program has the port: that one must not get the
# setup link, or a password typed into its page.
forward() {
  local kubectl=$1 name=$2 log=$THOPUS_HOME/$2-forward.log port=$5 deadline=$((SECONDS + 30))
  stop_forward "$name"
  case $(ask_port "$port") in
    6 | 7 | 127) ;;
    *)
      echo "port $port on this machine is taken by another program" >"$log"
      return 1
      ;;
  esac
  nohup $kubectl -n "$3" port-forward "svc/$4" "$port:$6" >"$log" 2>&1 </dev/null &
  echo $! >"$THOPUS_HOME/$name-forward.pid"
  while forwarding "$name"; do
    case $(ask_port "$port") in 0 | 127) forwarding "$name" && return 0 ;; esac
    [ "$SECONDS" -lt "$deadline" ] || return 1
    sleep 0.5
  done
  return 1
}
forward_ui() { forward "$1" ui thopus-system thopus-ui "$UI_PORT" 8080; }

# ui_answers: the UI answers through this script's port-forward.
ui_answers() {
  forwarding || return 1
  case $(ask_port) in 0 | 127) return 0 ;; *) return 1 ;; esac
}

# no_ui: what to do when the UI doesn't answer. The factory works without it.
no_ui() {
  printf 'quickstart: the UI does not answer on http://localhost:%s; the factory goes on without it.\n' "$UI_PORT" >&2
  tail -n 3 "$THOPUS_HOME/ui-forward.log" >&2 || true
  printf 'quickstart: to open it: kubectl --kubeconfig %s -n thopus-system port-forward svc/thopus-ui 8090:8080, then http://localhost:8090\n' "$KUBECONFIG_FILE" >&2
}

# What Secret thopus-ui-account says of the UI's sign-in (ui/account.mjs), in one
# read: nothing when there is no such Secret, else empty, claimed once a password
# is set, or "code <when it was made> <the code>".
ACCOUNT_TEMPLATE='{{with .data}}{{if index . "password-hash"}}claimed{{else}}code {{index . "created-at" | base64decode}} {{index . "setup-code" | base64decode}}{{end}}{{else}}empty{{end}}'

# read_account KUBECTL SECONDS: sets ACCOUNT to missing, empty, claimed, old (a code
# of more than a day), code or unknown, and LINK to the setup link when it is code.
# While the UI has yet to fill the Secret it looks again, for SECONDS at most.
read_account() {
  local kubectl=$1 deadline=$((SECONDS + $2)) got made day_ago
  while :; do
    LINK= ACCOUNT=unknown
    got=$($kubectl -n thopus-system get secret thopus-ui-account --ignore-not-found \
      -o go-template="$ACCOUNT_TEMPLATE" 2>/dev/null) || got=unknown
    case $got in
      "") ACCOUNT=missing ;;
      empty | claimed) ACCOUNT=$got ;;
      "code "*" "*)
        got=${got#code }
        made=${got%% *} got=${got#* }
        # GNU's date, then macOS's.
        day_ago=$(date -u -d '24 hours ago' +%Y-%m-%dT%H:%M:%S 2>/dev/null || date -u -v-24H +%Y-%m-%dT%H:%M:%S)
        case $got in
          "" | *[!A-Za-z0-9_-]*) ;; # not a code of the UI's
          *) if [[ $made < $day_ago ]]; then ACCOUNT=old; else ACCOUNT=code LINK="http://localhost:$UI_PORT/#setup=$got"; fi ;;
        esac
        ;;
    esac
    case $ACCOUNT in empty | unknown) ;; *) return 0 ;; esac
    [ "$SECONDS" -lt "$deadline" ] || return 0
    sleep 1
  done
}

# say_next: Set up as the next step, and how to sign in for it, by what
# read_account found. The link goes to a terminal alone: any other output may be a
# log, a recording or an agent's. printf is bash's own, so no program gets it.
say_next() {
  case $ACCOUNT in
    code)
      if [ -t 1 ]; then
        printf '\nNext: Set up. Open this link and choose a password. It works once, for 24 hours:\n\n  %s\n\n' "$LINK"
      else
        printf '\nNext: Set up. It needs a sign-in, whose link is shown on a terminal only. In one, run: %s\n' "$(again --open)"
      fi
      echo "Set up is the UI's first page then: it lists what a first app of your own still needs."
      ;;
    claimed)
      printf '\nNext: Set up, in the UI: http://localhost:%s/\n' "$UI_PORT"
      echo "Sign in there with your password. Lost it? $(again --new-code)"
      ;;
    old) printf '\nNext: Set up. Nobody has signed in yet, and the setup code is more than a day old. For a new link: %s\n' "$(again --new-code)" ;;
    empty | unknown) printf '\nNext: Set up. The UI has no setup code to show yet. For its link, in a minute: %s\n' "$(again --open)" ;;
    # A release from before the sign-in.
    missing) ;;
  esac
}

# opener: the program that opens an address in the person's browser, or nothing.
opener() {
  local with=
  case $(uname -s) in
    Darwin) with=open ;;
    *)
      case $(uname -r) in
        *[Mm]icrosoft*) with=explorer.exe ;; # WSL
        *) [ -z "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] || with=xdg-open ;;
      esac
      ;;
  esac
  [ -z "$with" ] || ! command -v "$with" >/dev/null 2>&1 || echo "$with"
}

# browse URL: opens URL in the person's browser. The setup link would be read by
# every user of the machine in the list of programs, so the browser gets a page
# instead, which only this user can read and which leads there. It is removed once
# the browser had 20 seconds to start, or when this script ends sooner.
browse() {
  local url=$1 with in=$CACHE snap page n=0
  with=$(opener)
  if [ -z "$with" ]; then
    echo "quickstart: found no browser to open here; open the address yourself." >&2
    return 0
  fi
  say "Opening it in your browser"
  if [ "$url" != "$LINK" ]; then
    nohup "$with" "$url" >/dev/null 2>&1 </dev/null &
    # Its start: a terminal that closes with this script would end it before.
    sleep 1
    return 0
  fi
  # A browser from a snap, as Ubuntu's Firefox, reads no hidden folder of yours,
  # such as ~/.thopus, but does read its own.
  if [ "$with" = xdg-open ]; then
    snap=$(xdg-settings get default-web-browser 2>/dev/null || true)
    case $snap in *_*.desktop) [ ! -d "$HOME/snap/${snap%%_*}/common" ] || in=$HOME/snap/${snap%%_*}/common ;; esac
  fi
  mkdir -p "$in"
  trap '[ -z "$OPENING" ] || rm -rf "$OPENING"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM HUP
  OPENING=$(mktemp -d "$in/thopus-open.XXXXXX")
  page=$OPENING/open.html
  (umask 077 && printf '<!doctype html><meta charset="utf-8"><title>thopus</title><meta http-equiv="refresh" content="0;url=%s"><a href="%s">Open thopus</a>\n' "$url" "$url" >"$page")
  if [ "$with" = explorer.exe ]; then
    nohup "$with" "$(wslpath -w "$page")" >/dev/null 2>&1 </dev/null &
  else
    nohup "$with" "$page" >/dev/null 2>&1 </dev/null &
  fi
  while [ -e "$page" ] && [ $n -lt 40 ]; do
    sleep 0.5
    n=$((n + 1))
  done
  rm -rf "$OPENING"
  OPENING=
}

# next_step KUBECTL: says the next step and, with --open, opens the UI for it.
next_step() {
  read_account "$1" 30
  say_next
  [ -z "$OPEN" ] || browse "${LINK:-http://localhost:$UI_PORT/}"
}

# usage: the comment at this file's top. Piped, there is no file to read, so
# it is the release's.
usage() {
  local text
  if [ -n "$SCRIPT" ]; then
    text=$(cat "$SCRIPT")
  else
    text=$(curl -fsSL "$SCRIPT_URL") || die "could not download $SCRIPT_URL, which has the options at its top"
  fi
  sed -n '2,/^set -euo/p' <<<"$text" | sed -e '$d' -e 's/^# \{0,1\}//'
}

# own_docker_config: a Docker config without your login, for helm. The
# packages are public, and Docker Desktop's credential helper fails where WSL
# can't run Windows programs (#365). It names one host that doesn't exist: in
# a config with no login at all, helm looks for a helper by itself.
own_docker_config() {
  [ -z "$DRY" ] || return 0
  mkdir -p "$DOCKER_CONFIG_OWN"
  (umask 077 && echo '{"auths":{"none.invalid":{}}}' >"$HELM_REGISTRY_CONFIG")
}

# broken_login: the name of the credential helper your Docker config names,
# when this machine can't run it; docker then can't pull a public image either.
# A helper that runs and knows no login is fine.
broken_login() {
  local config=${DOCKER_CONFIG:-$HOME/.docker}/config.json helper rc=0
  [ -f "$config" ] || return 0
  helper=$(tr -d '\n' <"$config" | sed -n 's/.*"credsStore"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
  [ -n "$helper" ] || return 0
  echo https://index.docker.io/v1/ | "docker-credential-$helper" get >/dev/null 2>&1 || rc=$?
  case $rc in 126 | 127) echo "docker-credential-$helper" ;; esac
}

# published HELM: the chart of this release can be pulled, or the script ends
# here with helm's own words, and with the two reasons when they are a
# registry's no; anything else, such as no network, is named by helm alone.
published() {
  local helm=$1 why
  if [ -n "$DRY" ]; then
    printf '+ %s show chart oci://%s/charts/thopus --version %s\n' "$helm" "$REGISTRY" "$VERSION"
    return 0
  fi
  why=$($helm show chart "oci://$REGISTRY/charts/thopus" --version "$VERSION" 2>&1 >/dev/null) && return 0
  printf '%s\n' "$why" | tail -n 3 >&2
  case $why in
    *[Nn]"ot found"* | *[Dd]enied* | *DENIED* | *[Uu]nauthorized* | *[Ff]orbidden* | *UNAUTHORIZED* | *"code 401"* | *"code 403"*) ;;
    *) die "can't pull the chart of thopus $VERSION from $REGISTRY, for the reason above, and nothing was made" ;;
  esac
  die "can't pull the chart of thopus $VERSION from $REGISTRY, and nothing was made. Either that release isn't published there (THOPUS_VERSION picks another), or the registry wants a login: then GHCR_USER and GHCR_TOKEN, a user and a token that may read it, log this in"
}

# newer A B: release A is newer than release B.
newer() {
  local a b i
  IFS=. read -r -a a <<<"${1%%[-+]*}"
  IFS=. read -r -a b <<<"${2%%[-+]*}"
  for i in 0 1 2; do
    [ "${a[i]:-0}" -eq "${b[i]:-0}" ] || { [ "${a[i]:-0}" -gt "${b[i]:-0}" ] && return 0 || return 1; }
  done
  return 1
}

# need_docker: a platform the release has images for, and Docker running.
need_docker() {
  local p
  p=$(platform) || exit 1
  # Releases before 0.34.1 have amd64 images alone (#780); THOPUS_VERSION can
  # still name one. On Linux, with QEMU for them, the UI of 0.33.2 kept crashing
  # and no change merged in 40 minutes (#365). On a Mac Docker Desktop may run
  # them with Rosetta, which nobody has shown.
  case $p:$VERSION in
    *-arm64:0.[0-9].* | *-arm64:0.[12][0-9].* | *-arm64:0.3[0-3].*)
      [ "$p" != linux-arm64 ] ||
        die "the images of thopus $VERSION are for amd64 only and don't work on this arm64 machine; nothing was made. From 0.34.1 on they are for arm64 too: THOPUS_VERSION picks a release"
      printf "quickstart: the images of thopus %s are for amd64 only. Nobody has shown that they run on an arm64 Mac; from 0.34.1 on they are for arm64 too.\n" "$VERSION" >&2 ;;
  esac
  command -v docker >/dev/null 2>&1 || die "needs Docker: install Docker Desktop or Docker Engine, start it, and run this again"
  [ -n "$DRY" ] || docker info >/dev/null 2>&1 || die "Docker is installed but not running, or this user may not use it: start it and run this again"
}

# registry_login HELM: with GHCR_USER and GHCR_TOKEN, logs helm in to the registry.
registry_login() {
  local helm=$1
  [ -n "${GHCR_USER:-}" ] && [ -n "${GHCR_TOKEN:-}" ] || return 0
  say "A login to $REGISTRY_HOST, as $GHCR_USER"
  if [ -n "$DRY" ]; then
    printf '+ %s registry login %s -u %s --password-stdin\n' "$helm" "$REGISTRY_HOST" "$GHCR_USER"
  else
    printf '%s' "$GHCR_TOKEN" | $helm registry login "$REGISTRY_HOST" -u "$GHCR_USER" --password-stdin
  fi
}

# agent_sandbox KUBECTL: Agent Sandbox, at the version of this release.
agent_sandbox() {
  local kubectl=$1
  say "Agent Sandbox $AGENT_SANDBOX_VERSION, where the agents run"
  run $kubectl apply -f "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/$AGENT_SANDBOX_VERSION/sandbox.yaml"
  run $kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller --type=json \
    -p '[{"op":"replace","path":"/spec/template/spec/containers/0/args/0","value":"--leader-elect=false"}]'
}

up() {
  local kind kubectl helm sets clusters name task agents total open broken host
  need_docker
  port_free
  # One by one: a failed download ends the script here, which a failure
  # inside a line of several assignments would not.
  kind=$(tool kind) || exit 1
  kubectl=$(tool kubectl) || exit 1
  helm=$(tool helm) || exit 1
  mkdir -p "$THOPUS_HOME"
  [ -n "$DRY" ] || : >"$TIMINGS"
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  helm="env DOCKER_CONFIG=$DOCKER_CONFIG_OWN $helm --kubeconfig $KUBECONFIG_FILE"
  own_docker_config

  registry_login "$helm"
  # Before anything is made: a release that isn't published, or a registry
  # that wants a login, would otherwise fail fifteen minutes in, on helm's
  # words alone, with a cluster left behind.
  published "$helm"

  say "A Kind cluster, $CLUSTER, with a kubeconfig of its own ($KUBECONFIG_FILE)"
  # Read first, then match: grep -q in a pipe under pipefail turns a match
  # into a miss when kind is still writing (hack/grep-q-pipe_test.sh).
  clusters=
  [ -n "$DRY" ] || clusters=$("$kind" get clusters 2>/dev/null || true)
  if grep -qx "$CLUSTER" <<<"$clusters"; then
    echo "It exists; using it."
    "$kind" export kubeconfig --name "$CLUSTER" --kubeconfig "$KUBECONFIG_FILE" >/dev/null
  else
    # Kind pulls its node image with docker, on your login as ever, but for a
    # login that can't work. The address of Docker is in the config too.
    broken=
    [ -n "$DRY" ] || broken=$(broken_login)
    if [ -n "$broken" ]; then
      printf "quickstart: %s, which your Docker config names, doesn't run on this machine; pulling without your Docker login.\n" "$broken" >&2
      host=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null || true)}
      kind="env DOCKER_CONFIG=$DOCKER_CONFIG_OWN ${host:+DOCKER_HOST=$host }$kind"
    fi
    run $kind create cluster --name "$CLUSTER" --kubeconfig "$KUBECONFIG_FILE" --wait 120s
  fi
  mark cluster

  agent_sandbox "$kubectl"

  say "The namespaces of the release and of Gitea"
  for ns in thopus-system gitea; do
    if [ -n "$DRY" ]; then
      printf '+ %s create namespace %s\n' "$kubectl" "$ns"
    else
      $kubectl create namespace "$ns" --dry-run=client -o yaml | $kubectl apply -f -
    fi
  done
  # Before the chart: the model proxy then starts with the key.
  [ -z "$MODEL_KEY" ] || store_key "$kubectl"

  # One Kind node whose etcd shares the disk with the agents: four sandboxes
  # at most, each workspace in memory (#123). The chart's defaults are a real
  # cluster's: slots per node, workspaces on disk.
  sets="gitea.createNamespace=false,gitea.projects={$PROJECT},$KIND_TUNING,$CHAT"
  # The chat's posts link to the UI; the chart's own guess is port 8080.
  sets="$sets,chat.uiURL=http://localhost:$UI_PORT"
  if [ -n "${GHCR_USER:-}" ] && [ -n "${GHCR_TOKEN:-}" ]; then
    say "The pull secret for $REGISTRY_HOST, as $GHCR_USER"
    for ns in thopus-system gitea; do
      if [ -n "$DRY" ]; then
        printf '+ %s -n %s create secret docker-registry ghcr\n' "$kubectl" "$ns"
      else
        $kubectl -n "$ns" create secret docker-registry ghcr --docker-server="$REGISTRY_HOST" \
          --docker-username="$GHCR_USER" --docker-password="$GHCR_TOKEN" --dry-run=client -o yaml | $kubectl apply -f -
      fi
    done
    sets="$sets,global.imagePullSecrets[0].name=ghcr,manager.imagePullSecrets[0].name=ghcr"
  fi

  say "thopus $VERSION: the operator, the UI, Gitea and its runners (a few minutes on a first run)"
  run $helm upgrade --install thopus "oci://$REGISTRY/charts/thopus" --version "$VERSION" \
    -n thopus-system --wait --timeout "$((WAIT_MINUTES > 15 ? WAIT_MINUTES : 15))m" --set "$sets"

  mark chart

  if [ -n "$MODEL_KEY" ]; then
    name=first-run agents="the chart's Agents planner, implementer and reviewer, on your model key"
    say "A Problem for the chart's real Agents, on the model key"
  else
    name=stand-in-demo agents="the stand-in Agent, with no model and no key"
    say "A Problem for the stand-in Agent, which needs no model and no token"
  fi
  if [ -n "$DRY" ]; then
    printf '+ %s apply -f - <<the Problem %s in %s\n' "$kubectl" "$name" "$PROJECT"
  elif [ -n "$MODEL_KEY" ]; then
    problem_real | $kubectl apply -f -
  else
    problem | $kubectl apply -f -
  fi

  # The address only once the UI answers on it.
  if [ -n "$DRY" ] || forward_ui "$kubectl"; then
    say "The UI on http://localhost:$UI_PORT"
    say "Waiting for the plan (open the UI to watch it)"
  else
    no_ui
    say "Waiting for the plan"
  fi
  until_planned "$kubectl" "$name"
  mark planned
  say "Waiting for the first change to merge: an issue implemented, checked by CI and reviewed"
  task=$(until_merged "$kubectl" "$name") || exit 1
  if [ -n "$DRY" ]; then
    echo
    echo "A dry run: nothing was made."
    return
  fi
  mark merged
  total=$((SECONDS - STARTED))
  # A port-forward ends when the UI's pod does, so look again.
  if ui_answers || forward_ui "$kubectl"; then
    open="http://localhost:$UI_PORT/?area=work"
  else
    no_ui
    open="the UI, once it answers: see above"
  fi

  cat <<EOF

An idea became a merged change in $((total / 60))m$((total % 60))s, on $agents.
Task ${task:-<the Task>} is Merged; each step's time is in $TIMINGS.

  Open        $open
  You see     the Problem "$name": its plan, the Unit the factory scaffolded
              for it, and its Crew's merged change. A release follows: the
              Crew prepares v0.1.0, tags it, and the release run puts the
              binaries on the Gitea release.
  Open again  $(again --open)
  Git host    $(again "--open git")
  Watch       $(again --status)
  kubectl     export KUBECONFIG=$KUBECONFIG_FILE
  Real agents $(again --key)
              the same, with a Claude token or an Anthropic API key
  Upgrade     curl -fsSL $LATEST_URL | bash -s -- --upgrade
  Remove it   $(again --down)
EOF
  # Another program may have the port by now: it must not get the setup link.
  if ui_answers; then
    next_step "$kubectl"
  else
    printf '\nNext: Set up, once the UI answers: %s\n' "$(again --open)"
  fi
}

# need_factory: the script's own factory is here. A dry run needs none.
need_factory() { [ -n "$DRY" ] || [ -f "$KUBECONFIG_FILE" ] || die "no factory here: first run: $(again)"; }

# opened KUBECTL: the UI answers through a new port-forward, or the script ends. A
# new one each time: the earlier one may be on another port.
opened() {
  if [ -n "$DRY" ]; then
    printf '+ %s -n thopus-system port-forward svc/thopus-ui %s:8080\n' "$1" "$UI_PORT"
    printf '+ %s -n thopus-system get secret thopus-ui-account   for the setup link\n' "$1"
    return
  fi
  forward_ui "$1" && return
  tail -n 3 "$THOPUS_HOME/ui-forward.log" >&2 || true
  die "the UI does not answer on http://localhost:$UI_PORT, for the reason above. Another port: $(again --open THOPUS_UI_PORT=8090). What runs: $(again --status)"
}

open_ui() {
  local kubectl
  need_factory
  kubectl=$(tool kubectl) || exit 1
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  opened "$kubectl"
  [ -z "$DRY" ] || return 0
  say "The UI on http://localhost:$UI_PORT"
  next_step "$kubectl"
}

# open_git: the built-in Git host. Its password goes to a terminal alone, as the
# setup link does.
open_git() {
  local kubectl admin
  need_factory
  kubectl=$(tool kubectl) || exit 1
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  if [ -n "$DRY" ]; then
    printf '+ %s -n gitea port-forward svc/gitea %s:3000\n' "$kubectl" "$GIT_PORT"
    printf '+ %s -n gitea get secret gitea-admin   for its sign-in\n' "$kubectl"
    return
  fi
  if ! forward "$kubectl" git gitea gitea "$GIT_PORT" 3000; then
    tail -n 3 "$THOPUS_HOME/git-forward.log" >&2 || true
    die "the Git host does not answer on http://localhost:$GIT_PORT, for the reason above. Another port: $(again "--open git" THOPUS_GIT_PORT=3001). What runs: $(again --status)"
  fi
  say "The built-in Git host on http://localhost:$GIT_PORT"
  if [ -t 1 ]; then
    admin=$($kubectl -n gitea get secret gitea-admin -o go-template='{{.data.username | base64decode}} {{.data.password | base64decode}}') ||
      die "could not read the Git host's sign-in, for the reason above"
    printf '\n  User      %s\n  Password  %s\n' "${admin%% *}" "${admin#* }"
  else
    echo "Its sign-in is shown on a terminal only. In one, run: $(again "--open git")"
  fi
  browse "http://localhost:$GIT_PORT/"
}

# new_code: empties the Secret of the UI's sign-in, which ends every session and
# the password, and waits until the UI has put a new code in. It never deletes the
# Secret: the UI may not make one.
new_code() {
  local kubectl
  need_factory
  kubectl=$(tool kubectl) || exit 1
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  if [ -z "$DRY" ]; then
    read_account "$kubectl" 0
    [ "$ACCOUNT" != missing ] || die "this factory has no place for the UI's sign-in. A release after 0.34.1 makes it: $(again --upgrade)"
  fi
  say "A new setup code, which ends every sign-in"
  run $kubectl -n thopus-system patch secret thopus-ui-account --type=merge -p '{"data":null}'
  if [ -z "$DRY" ]; then
    read_account "$kubectl" 60
    [ "$ACCOUNT" = code ] || die "the UI has made no new code within a minute. What runs: $(again --status). Once the UI does: $(again --open)"
  fi
  opened "$kubectl"
  [ -n "$DRY" ] || next_step "$kubectl"
}

# upgrade: the factory here to this script's release. It adds no app and no
# project, and keeps the values that the install and the person gave, over the new
# release's own (--reset-then-reuse-values).
upgrade() {
  local kubectl helm have sets="$KIND_TUNING,$CHAT"
  need_factory
  need_docker
  port_free --upgrade
  kubectl=$(tool kubectl) || exit 1
  helm=$(tool helm) || exit 1
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  helm="env DOCKER_CONFIG=$DOCKER_CONFIG_OWN $helm --kubeconfig $KUBECONFIG_FILE"
  own_docker_config
  have=
  if [ -z "$DRY" ]; then
    have=$($helm -n thopus-system list --filter '^thopus$' -o json) || die "the factory's cluster does not answer, for the reason above"
    have=$(sed -n 's/.*"chart" *: *"thopus-\([^"]*\)".*/\1/p' <<<"$have")
    [ -n "$have" ] || die "the cluster has no thopus to upgrade: $(again) installs it"
    ! newer "$have" "$VERSION" ||
      die "thopus $have is installed, which is newer than this script's $VERSION; nothing was changed. The newest release's script: curl -fsSL $LATEST_URL | bash -s -- --upgrade"
  fi
  registry_login "$helm"
  published "$helm"
  agent_sandbox "$kubectl"
  say "thopus ${have:+$have to }$VERSION, with your apps and settings (a few minutes)"
  run $helm upgrade thopus "oci://$REGISTRY/charts/thopus" --version "$VERSION" -n thopus-system \
    --reset-then-reuse-values --wait --timeout "$((WAIT_MINUTES > 15 ? WAIT_MINUTES : 15))m" --set "$sets"
  if [ -n "$DRY" ]; then
    echo
    echo "A dry run: nothing was changed."
    return
  fi
  say "thopus is at $VERSION; it was at $have"
  # The upgrade replaced the UI's pod, and the port-forward ended with it.
  if forward_ui "$kubectl"; then
    echo "The UI is on http://localhost:$UI_PORT"
    next_step "$kubectl"
  else
    no_ui
    printf '\nNext: Set up, once the UI answers: %s\n' "$(again --open)"
  fi
}

status() {
  local kubectl
  need_factory
  kubectl=$(tool kubectl) || exit 1
  kubectl="$kubectl --kubeconfig $KUBECONFIG_FILE"
  $kubectl -n "$PROJECT" get problems,units,crews,tasks
  if ui_answers; then
    echo "The UI is on http://localhost:$UI_PORT"
  else
    echo "The UI doesn't answer on http://localhost:$UI_PORT. To start its port-forward again: $(again --open)"
  fi
}

down() {
  local kind
  kind=$(tool kind) || exit 1
  stop_forward ui
  stop_forward git
  say "Removing the Kind cluster $CLUSTER"
  # Without a kubeconfig named, kind edits ~/.kube/config (#365).
  run "$kind" delete cluster --name "$CLUSTER" --kubeconfig "$KUBECONFIG_FILE"
  [ -n "$DRY" ] || rm -rf "$KUBECONFIG_FILE" "$THOPUS_HOME/ui-forward.log" "$THOPUS_HOME/git-forward.log" "$CACHE"
  echo "Gone. The downloaded tools stay in $BIN; remove $THOPUS_HOME to drop them too."
  echo "Docker keeps Kind's node image (docker image ls kindest/node), over 1 GB, and the network kind, for your next Kind cluster."
}

# choose ACTION: what this run does, which is one thing.
choose() {
  [ -z "$action" ] || [ "$action" = "$1" ] || die "one of --upgrade, --new-code, --status and --down at a time"
  action=$1
}

action=
OPEN=
OPENING=
LINK=
ACCOUNT=
MODEL_KEY=${THOPUS_MODEL_KEY:-}
unset THOPUS_MODEL_KEY
ask_key=
last=
STARTED=$SECONDS
for arg in "$@"; do
  case $arg in
    --key) ask_key=1 ;;
    --open) OPEN=ui ;;
    --new-code) choose new_code ;;
    --upgrade) choose upgrade ;;
    --down) choose down ;;
    --status) choose status ;;
    --dry-run) DRY=1 ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      [ "$last $arg" = "--open git" ] || die "unknown argument $arg; for the options: $(again --help)"
      OPEN=git
      ;;
  esac
  last=$arg
done
case $OPEN:$action in
  git:) action=open_git ;;
  git:* | ui:down | ui:status) die "--open goes with an install, --upgrade or --new-code, and --open git alone" ;;
  # Installs only where there is no factory yet: an install sets back what was changed with Helm.
  ui:) [ -n "$ask_key" ] || [ ! -f "$KUBECONFIG_FILE" ] || action=open_ui ;;
esac
action=${action:-up}
case $ask_key:$action in
  1:open_git | 1:new_code | 1:upgrade) die "--key goes with an install: $(again --key)" ;;
esac
# --key without THOPUS_MODEL_KEY asks for it, without echo; the time to
# type it isn't the factory's.
if [ "$action" = up ] && [ -n "$ask_key" ] && [ -z "$MODEL_KEY" ]; then
  [ -n "$SCRIPT" ] || die "--key asks for the model key on a terminal, which a script from a pipe hasn't: set THOPUS_MODEL_KEY, or run the file: $(again --key)"
  [ -t 0 ] || die "--key asks for the model key on a terminal; without one, set THOPUS_MODEL_KEY"
  say "Real agents spend from this account, with no limit until you set one." \
    "https://github.com/JairJosafath/thopus/blob/main/docs/install/responsibility.md"
  read -rs -p 'Model key (a Claude token from `claude setup-token`, or an Anthropic API key): ' MODEL_KEY
  echo
  [ -n "$MODEL_KEY" ] || die "no key given; without --key the stand-in Agent needs none"
  STARTED=$SECONDS
fi
if [ -z "$WAIT_MINUTES" ]; then
  WAIT_MINUTES=20
  [ -z "$MODEL_KEY" ] || WAIT_MINUTES=45
fi
$action
