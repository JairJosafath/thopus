#!/usr/bin/env bash
# Tests for hack/quickstart.sh (#53), with docker, kind, kubectl, helm and
# curl faked: it follows the guide's install step for step, on a kubeconfig of
# its own and never the user's; it ends before it makes anything when the UI's
# port is taken, and gives the UI's address only once the UI answers there; it
# says on arm64 that a release before 0.34.1 has images for amd64 alone
# (#685, #780); it asks for the release's chart before it
# makes anything, without the person's Docker login, and says why when it can't
# pull it; piped from curl, each command it names works; what helm and kubectl
# keep goes into THOPUS_HOME, and --down removes it (#365); it uses a cluster that
# exists; with
# GHCR_USER and GHCR_TOKEN it logs in to THOPUS_REGISTRY's host and names
# the pull secret, and without them it does neither (#56); --down
# removes the cluster; --dry-run runs nothing; a download whose sha256 isn't
# the pinned one installs nothing; the setup link is on a terminal alone, its code
# in no argument and in no file left behind, --open gives it to the browser,
# --new-code empties the Secret and waits for the UI, and --upgrade keeps the values
# (#937); and what it pins is what the repository
# pins: the chart's version, the guide's Agent Sandbox, the Makefile's Helm,
# the sample's Problem.
# Run: hack/quickstart_test.sh
T=$(mktemp -d)
trap 'kill "$(cat "$T/home/ui-forward.pid" 2>/dev/null)" 2>/dev/null; rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/.." && pwd)
QUICK=$ROOT/hack/quickstart.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

# The fakes log each call as "<tool> <args>" in $T/log; kubectl keeps what
# apply -f - read in $T/applied, and kind lists the clusters in $T/clusters.
mkdir -p "$T/fakes"
# docker names its address as the current context has it.
cat >"$T/fakes/docker" <<FAKE
#!/usr/bin/env bash
echo "docker \$*" >>"$T/log"
[ "\$1 \$2" != "context inspect" ] || echo unix:///desktop.sock
FAKE
# curl to this machine answers with $T/port's exit code, when there: 0 for a page,
# 7 for a port nothing listens on. Without it, it is 0 while a port-forward
# to that port runs and 7 otherwise, so no test depends on this machine's own ports.
cat >"$T/fakes/curl" <<FAKE
#!/usr/bin/env bash
case " \$* " in
  *" http://localhost:"*)
    echo "\${*##* }" >>"$T/asked"
    [ ! -e "$T/port" ] || exit "\$(cat "$T/port")"
    port=\${!#}
    port=\${port#http://localhost:}
    [ -e "$T/forward-\${port%%/*}" ] || exit 7
    exit 0 ;;
esac
echo "curl \$*" >>"$T/log"
case " \$* " in *"/quickstart.sh ") cat "$QUICK" ;; esac
FAKE
printf '#!/usr/bin/env bash\ncase $1 in -m) cat "%s/machine" ;; -r) cat "%s/kernel" ;; *) cat "%s/system" ;; esac\n' "$T" "$T" "$T" >"$T/fakes/uname"
echo 6.8.0-generic >"$T/kernel"
echo Linux >"$T/system"
echo x86_64 >"$T/machine"
# helm reads what it is piped, as helm registry login --password-stdin does.
# A stand-in that exits without reading leaves the script's printf writing to
# a closed pipe once in a thousand runs, more under load: printf dies of
# SIGPIPE, pipefail fails the pipeline, and the script stops after the login,
# before the pull secrets and the release (seen once in a busy make check).
# With $T/nochart there, it can't pull the chart, in the words of that file, or
# GHCR's. As the real one, it keeps a cache in HELM_CACHE_HOME or in the user's
# home, a login in HELM_REGISTRY_CONFIG or there, and asks the credential
# helper of its own config and of Docker's, one it looks for by itself when
# the config names no login (#365).
cat >"$T/fakes/helm" <<FAKE
#!/usr/bin/env bash
echo "helm \$*" >>"$T/log"
cache=\${HELM_CACHE_HOME:-\$HOME/.cache/helm}
own=\${HELM_REGISTRY_CONFIG:-\${HELM_CONFIG_HOME:-\$HOME/.config/helm}/registry/config.json}
mkdir -p "\$cache" "\${own%/*}"
touch "\$cache/chart"
case " \$* " in
  *" list "*) cat "$T/release" 2>/dev/null || echo '[]' ;;
  *" --password-stdin "*) cat >"\$own.login" ;;
  *" show chart "*)
    for config in "\$own" "\${DOCKER_CONFIG:-\$HOME/.docker}/config.json"; do
      if ! grep -qs '"auths":{"' "\$config" && [ -e "$T/userhome/.docker/config.json" ]; then
        echo "Error: fork/exec docker-credential-desktop.exe: exec format error" >&2
        exit 1
      fi
    done
    if [ -s "$T/nochart" ]; then
      cat "$T/nochart" >&2
      exit 1
    elif [ -e "$T/nochart" ]; then
      echo "Error: GET https://ghcr.io/v2/: DENIED: requested access to the resource is denied" >&2
      exit 1
    fi
    ;;
esac
exit 0
FAKE
# As the real one, it takes the cluster out of the kubeconfig it is given, or of the
# user's own, whose folder it makes (#365).
cat >"$T/fakes/kind" <<FAKE
#!/usr/bin/env bash
echo "kind \$*" >>"$T/log"
case " \$* " in *" --kubeconfig "* | *" get clusters "*) ;; *) mkdir -p "\$HOME/.kube" ;; esac
[ "\$1" != create ] || echo "\${DOCKER_CONFIG:-the login} \${DOCKER_HOST:-the context}" >"$T/kind-docker"
[ "\$1 \$2" = "get clusters" ] && cat "$T/clusters" 2>/dev/null
exit 0
FAKE
# It answers the Problem's phase from $T/phase (Planned when missing), its
# the sign-in's Secret from $T/account, as the script's template prints it
# (missing when there is no such file; docs/site/quickstart_test.go has the template), its
# Crews from $T/crews (stand-in-demo when missing), and the Tasks, as "kind
# phase crew name", from $T/tasks (a merged plan, a merged change of
# another Crew and one of stand-in-demo when missing).
cat >"$T/fakes/kubectl" <<FAKE
#!/usr/bin/env bash
echo "kubectl \$*" >>"$T/log"
mkdir -p "\${KUBECACHEDIR:-\$HOME/.kube/cache}"
touch "\${KUBECACHEDIR:-\$HOME/.kube/cache}/discovery"
case " \$* " in
  *" port-forward "*)
    [ ! -e "$T/noforward" ] || { echo "error: unable to listen on any of the requested ports" >&2; exit 1; }
    # Its file goes when it is killed: its number may outlive it as a zombie.
    sleep 60 &
    port=\${!#}
    trap "kill \$!; rm -f '$T/forward-\${port%%:*}'; exit" TERM
    echo \$\$ >"$T/forward-\${port%%:*}"
    wait ;;
  # It reads what it is piped, or the script's printf dies of SIGPIPE at times.
  *"=/dev/stdin --dry-run=client "*) cat >/dev/null; echo "kind: Fake" ;;
  *" --dry-run=client "*) echo "kind: Fake" ;;
  *" apply -f - "*) cat >>"$T/applied" ;;
  *" get problem/"*" jsonpath={.status.phase} "*) cat "$T/phase" 2>/dev/null || printf Planned ;;
  *" get problem/"*"status.created"*) cat "$T/crews" 2>/dev/null || printf stand-in-demo ;;
  *" get problem/"*) echo "PlanFailed: the planner could not plan" ;;
  # Emptied, it is empty for one look, and then has what the UI puts in: $T/fresh.
  *" patch secret thopus-ui-account "*) echo empty >"$T/account"; [ ! -e "$T/fresh" ] || cp "$T/fresh" "$T/account.next" ;;
  *" get secret thopus-ui-account "*)
    cat "$T/account" 2>/dev/null
    [ ! -e "$T/account.next" ] || mv "$T/account.next" "$T/account" ;;
  *" get secret gitea-admin "*) cat "$T/admin" ;;
  *" get tasks "*) cat "$T/tasks" 2>/dev/null ||
    printf 'Plan Merged  plan-1\nImplement Merged older older-1\nImplement Merged stand-in-demo stand-in-demo-1\n' ;;
esac
exit 0
FAKE
# The browser: it keeps the page it is given and the page's rights, and takes it away, so
# that the script needn't wait for it, unless $T/slow is there.
cat >"$T/fakes/xdg-open" <<FAKE
#!/usr/bin/env bash
if [ -f "\$1" ]; then
  cp "\$1" "$T/page"
  for f in "\$1" "\${1%/*}"; do ls -ld "\$f" | cut -c1-10; done | tr '\n' ' ' >"$T/rights"
  [ -e "$T/slow" ] || rm -f "\$1"
fi
echo "xdg-open \$*" >>"$T/log"
FAKE
sed 's/^echo "xdg-open/echo "open/' "$T/fakes/xdg-open" >"$T/fakes/open"
printf '#!/usr/bin/env bash\necho "$2" >"%s/windows-path"\necho "\\\\\\\\wsl.localhost\\\\page"\n' "$T" >"$T/fakes/wslpath"
printf '#!/usr/bin/env bash\necho "explorer.exe $*" >>"%s/log"\ncp "$(cat "%s/windows-path")" "%s/page"\nrm -f "$(cat "%s/windows-path")"\nexit 1\n' "$T" "$T" "$T" "$T" >"$T/fakes/explorer.exe"
printf '#!/usr/bin/env bash\ncat "%s/default-browser" 2>/dev/null\n' "$T" >"$T/fakes/xdg-settings"
chmod +x "$T/fakes"/*
unset DISPLAY WAYLAND_DISPLAY

# quick ARGS...: the script with the fakes first on PATH and a home of its own.
quick() {
  : >"$T/log"
  : >"$T/applied"
  env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" GHCR_USER="${GHCR_USER:-}" \
    GHCR_TOKEN="${GHCR_TOKEN:-}" "$QUICK" "$@" >"$T/out" 2>&1
}
# piped ARGS...: the same with the script on stdin, as curl ... | bash gives it.
piped() {
  : >"$T/log"
  : >"$T/applied"
  env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" bash -s -- "$@" <"$QUICK" >"$T/out" 2>&1
}
# forwarded PORT: waits until the UI's port-forward, which the script leaves
# running in the background, has been logged; the script returns before it,
# and a line it logged late would land in the next run's log.
forwarded() {
  local n=0
  until grep -q "port-forward svc/thopus-ui $1:8080$" "$T/log" || [ $n -ge 50 ]; do
    sleep 0.1
    n=$((n + 1))
  done
}
kubeconfig="--kubeconfig $T/home/kubeconfig"
# #610: the runners' requests that fit one 4-CPU node, as Verify Release's.
RUNNERS='runners.go.resources.requests.cpu=100m,runners.go.resources.requests.memory=128Mi'
RUNNERS+=',runners.go-release.resources.requests.cpu=100m,runners.go-release.resources.requests.memory=128Mi'
RUNNERS+=',runners.image.resources.requests.cpu=100m,runners.image.resources.requests.memory=128Mi'
# #937: thopus-chat waits for a Chat, and its links lead to the UI's port.
CHAT='chat.enabled=true,chat.uiURL=http://localhost:8080'
chart_version=$(sed -n 's/^version: *//p' "$ROOT/dist/chart/Chart.yaml")

# on_terminal CMD ARGS... runs it on a terminal of its own, with script:
# util-linux's takes one command line for a shell, and macOS's the command's
# words after the file (#890). $T/over says that it ended.
on_terminal() {
  if script --version 2>/dev/null | grep -q util-linux; then
    script -qec "$(printf '%q ' "$@")" /dev/null
  else
    script -q /dev/null "$@"
  fi
  : >"$T/over"
}
# code: a setup code as the UI makes one, new each time. holds FILE: the times it has $code.
code() { head -c 24 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n'; }
holds() { grep -cF -- "$code" "$1"; }
now() { date -u +%Y-%m-%dT%H:%M:%S.000Z; }
# Two cases take the script's own time, 20 seconds and a minute, so they run beside the
# others, each with a home, a kubectl and a browser of its own; their checks come last.
for w in browser ui; do
  mkdir -p "$T/$w/fakes" "$T/$w/home"
  : >"$T/$w/home/kubeconfig"
  cat >"$T/$w/fakes/kubectl" <<FAKE
#!/usr/bin/env bash
case " \$* " in
  *" port-forward "*) touch "$T/$w/up"; exec sleep 90 ;;
  *" get secret "*) cat "$T/$w/account" ;;
esac
FAKE
  printf '#!/usr/bin/env bash\n[ -e "%s" ] || exit 7\n' "$T/$w/up" >"$T/$w/fakes/curl"
  printf '#!/usr/bin/env bash\ncp "$1" "%s"\n' "$T/$w/page" >"$T/$w/fakes/xdg-open"
  chmod +x "$T/$w/fakes"/*
done
# beside NAME ARGS...: the script with that home, and its exit code in rc.
beside() {
  local w=$T/$1
  shift
  env PATH="$w/fakes:$T/fakes:$PATH" HOME="$w" THOPUS_HOME="$w/home" DISPLAY=:9 "$QUICK" "$@" >"$w/out" 2>&1
  echo $? >"$w/rc"
}
slow_code=$(code)
echo "code $(now) $slow_code" >"$T/browser/account"
echo empty >"$T/ui/account"
beside browser --open &
slow_browser=$!
beside ui --new-code &
slow_ui=$!

quick
check "up exits 0" "$?" 0
forwarded 8080
check "it asks for the chart first, before anything is made (#53)" \
  "$(grep -v '^docker info$' "$T/log" | sed -n 1p)" \
  "helm $kubeconfig show chart oci://ghcr.io/jairjosafath/thopus/charts/thopus --version $chart_version"
check "it makes a cluster of its own, with its own kubeconfig" \
  "$(grep -c "^kind create cluster --name thopus-quickstart $kubeconfig --wait 120s$" "$T/log")" 1
check "it installs Agent Sandbox at the guide's version" \
  "$(grep -c "^kubectl $kubeconfig apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml$" "$T/log")" 1
check "and turns its leader election off, as the guide does" \
  "$(grep -c "^kubectl $kubeconfig -n agent-sandbox-system patch deployment agent-sandbox-controller .*--leader-elect=false" "$T/log")" 1
check "it makes the release's and Gitea's namespaces" \
  "$(grep -c "^kubectl $kubeconfig create namespace \(thopus-system\|gitea\) --dry-run=client -o yaml$" "$T/log")" 2
check "it installs the chart's own version from GHCR, with the project" \
  "$(grep -c "^helm $kubeconfig upgrade --install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version $chart_version -n thopus-system --wait --timeout 20m --set gitea.createNamespace=false,gitea.projects={webshop},agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi,$RUNNERS,$CHAT$" "$T/log")" 1
check "it waits for the Problem's plan" \
  "$(grep -c "^kubectl $kubeconfig -n webshop get problem/stand-in-demo -o jsonpath={.status.phase}$" "$T/log")" 1
check "and then for a merged change (#610)" \
  "$(grep -c "^kubectl $kubeconfig -n webshop get tasks -o jsonpath=" "$T/log")" 1
check "it says the merged Task and the time it took (#610)" \
  "$(grep -c '^An idea became a merged change in [0-9]*m[0-9]*s, on the stand-in Agent, with no model and no key\.$' "$T/out")" 1
check "and names its own Crew's Implement Task, not the plan's or another Crew's" \
  "$(grep -c '^Task stand-in-demo-1 is Merged' "$T/out")" 1
check "it notes each step's time for the workflow (#610)" \
  "$(cut -d' ' -f1 "$T/home/timings" | tr '\n' ' ')" "cluster chart planned merged "
check "without a key it stores none" "$(grep -c 'claude-credentials' "$T/log")" 0
check "and says how to use real agents" "$(grep -A1 -- '--key$' "$T/out" | grep -c '^  *the same, with a Claude token')" 1
check "it forwards the UI" "$(grep -c "^kubectl $kubeconfig -n thopus-system port-forward svc/thopus-ui 8080:8080$" "$T/log")" 1
check "every kubectl and helm call names its own kubeconfig" \
  "$(grep '^\(kubectl\|helm\) ' "$T/log" | grep -vc -- "$kubeconfig")" 0
check "no login and no pull secret without GHCR_USER" "$(grep -c 'registry login\|docker-registry' "$T/log")" 0
check "it says where the UI is" "$(grep -c 'http://localhost:8080/?area=work' "$T/out")" 1
check "and how to remove it" "$(grep -c -- '--down' "$T/out")" 1

# #685: what it prints to run again runs as printed: a downloaded script isn't executable.
check "#685: each command it prints starts with bash" \
  "$(grep -c "bash $QUICK --\(status\|key\|down\|open\|open git\)$" "$T/out") $(grep "$QUICK" "$T/out" | grep -vc "bash $QUICK")" "5 0"
check "#937: and names how to open the UI, the Git host and a newer release" \
  "$(grep -c "^  Open again  bash $QUICK --open$\|^  Git host    bash $QUICK --open git$\|^  Upgrade     curl -fsSL https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh | bash -s -- --upgrade$" "$T/out")" 3
check "#685: on amd64 it says nothing of the machine" "$(grep -c 'amd64 only' "$T/out")" 0
: >"$T/home/kubeconfig" # as kind writes it
quick --status
check "#685: --status gives the UI's address while it answers" "$(grep -c '^The UI is on http://localhost:8080$' "$T/out")" 1
echo 52 >"$T/port"
quick --status
check "#685: and not when it doesn't answer" \
  "$(grep -c '^The UI is on' "$T/out") $(grep -c "^The UI doesn't answer on http://localhost:8080. To start its port-forward again: bash $QUICK --open$" "$T/out")" "0 1"
echo 0 >"$T/port"
quick
check "#685: its own port-forward from an earlier run doesn't stop it" "$?" 0
quick --down
echo 22 >"$T/port"
quick
check "#685: a port something else listens on ends the script" "$?" 1
check "#685:   before anything is made or asked for" "$(grep -vc '^docker info$' "$T/log")" 0
check "#685:   naming the port and the setting" \
  "$(grep -c "^quickstart: port 8080 on this machine is taken.*nothing was made.*THOPUS_UI_PORT=8090 bash $QUICK$" "$T/out")" 1
rm -f "$T/port"
touch "$T/noforward"
quick
check "#685: a port-forward that ends doesn't stop the factory" "$?" 0
check "#685:   and its address isn't given" "$(grep -c 'The UI on http\|Open  *http' "$T/out")" 0
check "#685:   it says so, with kubectl's words and the command" \
  "$(grep -c '^quickstart: the UI does not answer on http://localhost:8080\|^error: unable to listen\|port-forward svc/thopus-ui 8090:8080, then' "$T/out")" 6
code=$(code)
echo "code $(now) $code" >"$T/account"
rm -f "$T/home/kubeconfig" # so that --open installs
: >"$T/log"
on_terminal env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" DISPLAY=:9 THOPUS_MODEL_KEY= "$QUICK" --open \
  </dev/null 2>&1 | tr -d '\r' >"$T/out"
check "#937: with no way to the UI, the setup link is neither shown nor opened" \
  "$(holds "$T/out") $(grep -c '^xdg-open' "$T/log") $(grep -c "^Next: Set up, once the UI answers: bash $QUICK --open$" "$T/out")" "0 0 1"
rm -f "$T/account"
rm -f "$T/noforward"
for w in 40:40 5:15; do
  THOPUS_WAIT_MINUTES=${w%:*} quick
  check "#365: with ${w%:*} minutes to wait, the images get ${w#*:}" "$? $(grep -c -- "--wait --timeout ${w#*:}m " "$T/log")" "0 1"
done
echo aarch64 >"$T/machine"
THOPUS_VERSION=0.33.2 quick
check "#365: on arm64 Linux a release without arm64 images ends the script" \
  "$? $(grep -c "^quickstart: the images of thopus 0.33.2 are for amd64 only and don't work on this arm64 machine; nothing was made. From 0.34.1 on" "$T/out")" "1 1"
check "#365:   before anything is made or asked for" "$(wc -l <"$T/log" | tr -d ' ')" 0
echo Darwin >"$T/system"
THOPUS_VERSION=0.33.2 quick
check "#685: on an arm64 Mac it warns of one before it starts, and goes on" \
  "$? $(sed -n 1p "$T/out")" "0 quickstart: the images of thopus 0.33.2 are for amd64 only. Nobody has shown that they run on an arm64 Mac; from 0.34.1 on they are for arm64 too."
echo Linux >"$T/system"
for v in 0.34.0 0.40.1 1.0.0; do
  THOPUS_VERSION=$v quick
  check "#780: on arm64 it says nothing of the machine for $v" "$? $(grep -c 'amd64 only' "$T/out")" "0 0"
done
echo x86_64 >"$T/machine"

# The Problem it applies is the sample's, comments aside.
sample=$(grep -v '^#' "$ROOT/config/samples/problem/stand-in.yaml")
check "the Problem is config/samples/problem/stand-in.yaml" "$(grep -v '^kind: Fake$' "$T/applied")" "$sample"

echo thopus-quickstart >"$T/clusters"
quick
forwarded 8080
check "a cluster that exists is used, not made again" "$(grep -c '^kind create cluster' "$T/log")" 0
check "and its kubeconfig is written" \
  "$(grep -c "^kind export kubeconfig --name thopus-quickstart $kubeconfig$" "$T/log")" 1
rm -f "$T/clusters"

GHCR_USER=ada GHCR_TOKEN=t0ken quick
forwarded 8080
check "with GHCR_USER it logs helm in" "$(grep -c "^helm $kubeconfig registry login ghcr.io -u ada --password-stdin$" "$T/log")" 1
check "makes the pull secret in both namespaces" "$(grep -c 'create secret docker-registry ghcr .*--docker-username=ada' "$T/log")" 2
check "and names it in the release" \
  "$(grep -c -- "--set gitea.createNamespace=false,gitea.projects={webshop},agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi,$RUNNERS,$CHAT,global.imagePullSecrets\\[0\\].name=ghcr,manager.imagePullSecrets\\[0\\].name=ghcr$" "$T/log")" 1
check "the token is in no output" "$(grep -c t0ken "$T/out")" 0
check "the login comes before it asks for the chart" \
  "$(grep -v '^docker info$' "$T/log" | sed -n 1,2p | cut -d' ' -f4-5 | tr '\n' ' ')" "registry login show chart "

# #53: a release that isn't published, or a registry that wants a login. The
# script says so before it makes anything, with helm's words and its own.
touch "$T/nochart"
quick
check "a chart that can't be pulled ends the script" "$?" 1
check "nothing was made" "$(grep -vc '^docker info$\|^helm .* show chart ' "$T/log")" 0
check "it shows helm's words" "$(grep -c 'DENIED: requested access to the resource is denied' "$T/out")" 1
check "and says the two reasons and what to do" \
  "$(grep -c "^quickstart: can't pull the chart of thopus $chart_version from ghcr.io/jairjosafath/thopus, and nothing was made. Either that release isn't published there (THOPUS_VERSION picks another), or the registry wants a login: then GHCR_USER and GHCR_TOKEN" "$T/out")" 1
check "it doesn't say the published packages are private (#56)" "$(grep -c private "$T/out")" 0
rm -f "$T/nochart"

# #365: any other failure is helm's to name, not "isn't published".
echo 'Error: Get "https://ghcr.io/v2/": dial tcp: lookup ghcr.io: no such host' >"$T/nochart"
quick
check "#365: without a way to the registry, it shows helm's words" "$? $(grep -c 'no such host' "$T/out")" "1 1"
check "#365:   and doesn't say the release isn't published" \
  "$(grep -c "isn't published" "$T/out") $(grep -c 'for the reason above, and nothing was made$' "$T/out")" "0 1"
rm -f "$T/nochart"

# #365: Docker Desktop's credential helper where WSL can't run it. The packages
# are public: helm pulls without the login, and Kind's image too.
quick --down
mkdir -p "$T/userhome/.docker"
printf '{\n\t"credsStore": "desktop.exe"\n}\n' >"$T/userhome/.docker/config.json"
printf '\0\0not a program' >"$T/fakes/docker-credential-desktop.exe"
chmod +x "$T/fakes/docker-credential-desktop.exe"
quick
check "#365: a credential helper that can't run doesn't stop it" "$?" 0
forwarded 8080
check "#365:   Kind pulls without it, from the same Docker" "$(cat "$T/kind-docker")" "$T/home/quickstart-cache/docker unix:///desktop.sock"
check "#365:   and it says so" "$(grep -c "^quickstart: docker-credential-desktop.exe, which your Docker config names, doesn't run" "$T/out")" 1
printf '#!/usr/bin/env bash\necho "credentials not found in native keychain"\nexit 1\n' >"$T/fakes/docker-credential-desktop.exe"
quick
forwarded 8080
check "#365: a helper that runs leaves Kind your login" "$(cat "$T/kind-docker")" "the login the context"
rm -rf "$T/fakes/docker-credential-desktop.exe" "$T/userhome/.docker"

# #56: a registry of your own logs in to its host, not GHCR's.
: >"$T/log"
env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" THOPUS_REGISTRY=registry.example.com/mirror/thopus \
  GHCR_USER=ada GHCR_TOKEN=t0ken "$QUICK" >"$T/out" 2>&1
forwarded 8080
check "with THOPUS_REGISTRY it logs helm in to that registry's host (#56)" \
  "$(grep -c "^helm $kubeconfig registry login registry.example.com -u ada --password-stdin$" "$T/log")" 1
check "and the pull secret names that host" \
  "$(grep -c 'create secret docker-registry ghcr --docker-server=registry.example.com ' "$T/log")" 2
check "and it pulls the chart from there" \
  "$(grep -c "upgrade --install thopus oci://registry.example.com/mirror/thopus/charts/thopus " "$T/log")" 1

env THOPUS_PROJECT=shop THOPUS_UI_PORT=9090 THOPUS_VERSION=9.9.9 PATH="$T/fakes:$PATH" THOPUS_HOME="$T/home" "$QUICK" >"$T/out" 2>&1
forwarded 9090
check "THOPUS_PROJECT, THOPUS_VERSION and THOPUS_UI_PORT are used" \
  "$(grep -c -- '--version 9.9.9 .*gitea.projects={shop},agentSandboxes[^ ]*$\|-n shop get problem/stand-in-demo -o jsonpath={.status.phase}$\|port-forward svc/thopus-ui 9090:8080$' "$T/log")" 3

# #610: given a model key, the same command runs the chart's real Agents. The
# key goes on stdin into Secret claude-credentials in thopus-system, the one
# the model proxy mounts, before the chart; it is in no argument and no output.
key="sk-ant-oat01-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
: >"$T/log"
: >"$T/applied"
printf first-run >"$T/crews"
env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" THOPUS_MODEL_KEY="$key" THOPUS_WAIT_MINUTES=0 "$QUICK" >"$T/out" 2>&1
check "with a key, the stand-in's merged change isn't the key's: it waits for first-run's (#610)" "$?" 1
check "  and says no change of first-run merged" "$(grep -c '^quickstart: no change of Problem first-run merged after 0 minutes' "$T/out")" 1
forwarded 8080
printf 'Implement Merged first-run first-run-1\n' >"$T/tasks"
: >"$T/log"
: >"$T/applied"
env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" THOPUS_MODEL_KEY="$key" "$QUICK" >"$T/out" 2>&1
check "with THOPUS_MODEL_KEY it exits 0" "$?" 0
forwarded 8080
check "  ending at first-run's change" "$(grep -c '^Task first-run-1 is Merged' "$T/out")" 1
rm -f "$T/crews" "$T/tasks"
check "it stores the token as CLAUDE_CODE_OAUTH_TOKEN of thopus-system's claude-credentials" \
  "$(grep -c "^kubectl $kubeconfig -n thopus-system create secret generic claude-credentials --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin --dry-run=client -o yaml$" "$T/log")" 1
check "before the chart, so the model proxy starts with it" \
  "$(grep -n 'claude-credentials\|upgrade --install' "$T/log" | cut -d: -f2 | cut -d' ' -f4-6 | tr '\n' ' ')" \
  "-n thopus-system create upgrade --install thopus "
check "the key is in no argument" "$(grep -c -- "$key" "$T/log")" 0
check "and in no output" "$(grep -c -- "$key" "$T/out")" 0
check "it waits for Problem first-run's plan, and its Crews' change" "$(grep -c " -n webshop get problem/first-run -o " "$T/log")" 2
check "it says the real Agents made the change" \
  "$(grep -c "on the chart's Agents planner, implementer and reviewer, on your model key\.$" "$T/out")" 1
sample=$(grep -v '^#' "$ROOT/config/samples/problem/first-run.yaml")
check "the Problem is config/samples/problem/first-run.yaml" "$(grep -v '^kind: Fake$' "$T/applied")" "$sample"
check "the Problem names the chart's real Agents" "$(grep -c '{name: stand-in}' "$T/applied")" 0

# Any other key is an Anthropic API key.
env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" THOPUS_MODEL_KEY="sk-ant-api03-$RANDOM$RANDOM" "$QUICK" --dry-run >"$T/out" 2>&1
check "an API key is ANTHROPIC_API_KEY" \
  "$(grep -c '^+ .* -n thopus-system create secret generic claude-credentials --from-file=ANTHROPIC_API_KEY=/dev/stdin$' "$T/out")" 1
check "a real planner gets 45 minutes, as its plan takes 10 to 30 (#663)" "$(grep -c 'until Planned, for 45 minutes at most$' "$T/out")" 1
check "and --dry-run names the real Agents' Problem" "$(grep -c 'the Problem first-run in webshop' "$T/out")" 1

# answer TEXT QUESTION types TEXT once QUESTION is in $T/out, as a person does,
# and keeps the input open until the command is over: macOS's script passes an
# end of file on ahead of text it still holds, so the question would get no
# answer. After a minute it gives up, and the end of file ends the question.
answer() {
  local i typed=
  for ((i = 0; i < 600; i++)); do
    [ ! -e "$T/over" ] || return 0
    if [ -z "$typed" ] && grep -qF -- "$2" "$T/out"; then
      echo "$1"
      typed=1
    fi
    sleep 0.1
  done
}

# --key asks on a terminal only; with no terminal and no THOPUS_MODEL_KEY it
# says what to do instead.
quick --key </dev/null
check "--key without a terminal or THOPUS_MODEL_KEY is refused" "$?" 1
check "and says to set THOPUS_MODEL_KEY" "$(grep -c 'set THOPUS_MODEL_KEY' "$T/out")" 1
check "before anything is made" "$(grep -vc '^$' "$T/log")" 0
# On a terminal it says what a key costs before it asks for one (#883).
cost='Real agents spend from this account, with no limit until you set one\.'
check "without a terminal it says nothing of the cost" "$(grep -c "$cost" "$T/out")" 0
rm -f "$T/over"
: >"$T/out"
answer "sk-ant-api03-$RANDOM" 'Model key (' | on_terminal env PATH="$T/fakes:$PATH" HOME="$T/userhome" \
  THOPUS_HOME="$T/home" "$QUICK" --key --dry-run >"$T/out" 2>&1
check "#883: on a terminal, the cost comes before the question" \
  "$(grep -o "$cost\|docs/install/responsibility\.md\|Model key (" "$T/out" | tr '\n' '|')" \
  "Real agents spend from this account, with no limit until you set one.|docs/install/responsibility.md|Model key (|"
check "#883: and it goes on with the key" "$(grep -c -- '--from-file=ANTHROPIC_API_KEY=/dev/stdin' "$T/out")" 1

# --- #937: the setup link, --open, --new-code and --upgrade ------------------------

# seen ARGS...: quick, on a terminal and with a browser. Its exit code is in $T/rc.
seen() {
  : >"$T/log"
  : >"$T/applied"
  rm -f "$T/page" "$T/rights"
  on_terminal env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" DISPLAY=:9 bash -c \
    '"$@"; echo $? >"$0"' "$T/rc" "$QUICK" "$@" </dev/null 2>&1 | tr -d '\r' >"$T/out"
}
# opened: what the browser was given; the script doesn't wait for one it gives an address.
opened() {
  local n=0
  until grep -q '^xdg-open' "$T/log" || [ $n -ge 50 ]; do sleep 0.1; n=$((n + 1)); done
  grep '^xdg-open' "$T/log"
}
# The code of a run that ended is in no argument of the fakes and in no file but the screen's
# copy and what the fakes keep.
kept_secret() {
  check "#937: $1: the code is in no argument of a program" "$(holds "$T/log")" 0
  check "#937:   and in no file in THOPUS_HOME or your home" "$(grep -rlF -- "$code" "$T/home" "$T/userhome" 2>/dev/null)" ""
}

code=$(code)
echo "code $(now) $code" >"$T/account"
quick
forwarded 8080
check "#937: into a file, the install shows no code" "$? $(holds "$T/out")" "0 0"
check "#937:   and names Set up as the next step, and how to see the link" \
  "$(grep -c "^Next: Set up\. .*on a terminal only\. In one, run: bash $QUICK --open$" "$T/out")" 1
check "#937:   it opens nothing unasked" "$(grep -c '^xdg-open' "$T/log")" 0
seen
check "#937: on a terminal, the install prints the setup link" \
  "$(cat "$T/rc") $(grep -cxF "  http://localhost:8080/#setup=$code" "$T/out")" "0 1"
check "#937:   after Set up, the next step" "$(grep -c '^Next: Set up\. Open this link and choose a password\. It works once, for 24 hours:$' "$T/out")" 1
kept_secret install
: >"$T/home/kubeconfig" # as kind writes it
seen --open
check "#937: --open gives the browser a page, and installs nothing" \
  "$(cat "$T/rc") $(grep -c "^xdg-open $T/home/quickstart-cache/thopus-open\.[^/]*/open\.html$" "$T/log") $(grep -c 'kind \|helm \|apply' "$T/log")" "0 1 0"
check "#937:   which leads to the setup link" "$(grep -oF "0;url=http://localhost:8080/#setup=$code\"" "$T/page" | wc -l | tr -d ' ')" 1
check "#937:   which nobody else can read" "$(cat "$T/rights")" "-rw------- drwx------ "
check "#937:   and prints the link too" "$(grep -cxF "  http://localhost:8080/#setup=$code" "$T/out")" 1
kept_secret --open
touch "$T/slow"
: >"$T/log"
env PATH="$T/fakes:$PATH" HOME="$T/userhome" THOPUS_HOME="$T/home" DISPLAY=:9 "$QUICK" --open >"$T/out" 2>&1 &
pid=$!
n=0
until grep -q '^xdg-open' "$T/log" || [ $n -ge 100 ]; do sleep 0.1; n=$((n + 1)); done
kill -TERM "$pid"
wait "$pid"
check "#937:   and when the script is stopped meanwhile" "$? $(ls "$T/home/quickstart-cache" | grep -c thopus-open)" "143 0"
check "#937:   into a file, --open opens it and shows no code" "$(holds "$T/out")" 0
rm -f "$T/slow"
mkdir -p "$T/userhome/snap/firefox/common"
echo firefox_firefox.desktop >"$T/default-browser"
seen --open
check "#937: a browser from a snap gets the page where it can read it" \
  "$(grep -c "^xdg-open $T/userhome/snap/firefox/common/thopus-open\.[^/]*/open\.html$" "$T/log") $(holds "$T/page")" "1 1"
kept_secret "--open, a snap"
rm -rf "$T/userhome/snap" "$T/default-browser"
echo 6.6.0-microsoft-standard-WSL2 >"$T/kernel"
seen --open
check "#937: on WSL, Windows opens the page" "$(grep -c '^explorer\.exe .*wsl\.localhost.*page$' "$T/log") $(holds "$T/page")" "1 1"
kept_secret "--open, WSL"
echo 6.8.0-generic >"$T/kernel"
echo Darwin >"$T/system"
seen --open
check "#937: on a Mac, open does" "$(grep -c '^open .*/open\.html$' "$T/log") $(holds "$T/page")" "1 1"
kept_secret "--open, a Mac"
echo Linux >"$T/system"
quick --open
check "#937: with no browser it says so" "$? $(grep -c 'found no browser to open here' "$T/out")" "0 1"
stopped() { quick --down; : >"$T/home/kubeconfig"; }
stopped
echo 0 >"$T/port"
quick --open
check "#937: another program on the UI's port never gets the link" "$? $(grep -c 'taken by another program' "$T/out") $(grep -c 'xdg-open\|port-forward' "$T/log")" "1 1 0"
rm -f "$T/port"

# A code of more than a day, a password that is set, and a release from before it all.
echo "code 2026-01-01T00:00:00.000Z $code" >"$T/account"
seen --open
check "#937: an old code is not shown, and it says how to get a new one" \
  "$(holds "$T/out") $(grep -c "more than a day old\. For a new link: bash $QUICK --new-code$" "$T/out")" "0 1"
echo claimed >"$T/account"
seen --open
check "#937: with a password set, --open opens the UI itself" \
  "$(opened) $(grep -c "^Sign in there with your password\. Lost it? bash $QUICK --new-code$" "$T/out")" "xdg-open http://localhost:8080/ 1"
rm -f "$T/account"
seen --open
check "#937: a release without a sign-in just opens" "$(cat "$T/rc") $(opened) $(grep -c 'Set up' "$T/out")" "0 xdg-open http://localhost:8080/ 0"
quick --new-code
check "#937:   and --new-code says that it has none" "$? $(grep -c "no place for the UI's sign-in.*--upgrade$" "$T/out") $(grep -c ' patch ' "$T/log")" "1 1 0"

# --new-code: empties, never deletes, and waits for the UI.
echo claimed >"$T/account"
code=$(code)
echo "code $(now) $code" >"$T/fresh"
seen --new-code
check "#937: --new-code empties the Secret" \
  "$(cat "$T/rc") $(grep -cxF "kubectl $kubeconfig -n thopus-system patch secret thopus-ui-account --type=merge -p {\"data\":null}" "$T/log")" "0 1"
check "#937:   never deletes or makes it" "$(grep -c ' delete \| create ' "$T/log")" 0
check "#937:   and prints the new link once the UI has filled it" "$(grep -cxF "  http://localhost:8080/#setup=$code" "$T/out")" 1
check "#937:   without --open it opens nothing" "$(grep -c '^xdg-open' "$T/log")" 0
kept_secret --new-code
echo claimed >"$T/account"
seen --new-code --open
check "#937: --new-code --open opens it" "$(cat "$T/rc") $(holds "$T/page")" "0 1"
echo claimed >"$T/account"
quick --new-code
check "#937: into a file, --new-code shows no code" "$? $(holds "$T/out") $(grep -c 'on a terminal only' "$T/out")" "0 0 1"
rm -f "$T/fresh"

# The built-in Git host.
pass=$(head -c 24 /dev/urandom | base64)
echo "thopus-admin $pass" >"$T/admin"
seen --open git
check "#937: --open git forwards the Git host" \
  "$(cat "$T/rc") $(grep -c "^kubectl $kubeconfig -n gitea port-forward svc/gitea 3000:3000$" "$T/log")" "0 1"
check "#937:   opens it, and shows its sign-in" \
  "$(opened) $(grep -cxF -e '  User      thopus-admin' -e "  Password  $pass" "$T/out")" "xdg-open http://localhost:3000/ 2"
check "#937:   the password is in no argument" "$(grep -cF -- "$pass" "$T/log")" 0
quick --open git
check "#937:   and into a file it isn't shown" "$? $(grep -cF -- "$pass" "$T/out") $(grep -c "on a terminal only\. In one, run: bash $QUICK --open git$" "$T/out")" "0 0 1"
quick --down
check "#937:   --down ends its port-forward and removes its files" "$(ls "$T/home" | grep -c git-forward)" 0

# --upgrade.
code=$(code)
echo "code $(now) $code" >"$T/account"
: >"$T/home/kubeconfig"
echo '[{"name":"thopus","namespace":"thopus-system","revision":"1","status":"deployed","chart":"thopus-0.1.0","app_version":"0.1.0"}]' >"$T/release"
THOPUS_PROJECT=other seen --upgrade
check "#937: --upgrade moves the release here to the script's, on the values it has" \
  "$(cat "$T/rc") $(grep -c "^helm $kubeconfig upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version $chart_version -n thopus-system --reset-then-reuse-values --wait --timeout 20m --set agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi,$RUNNERS,chat.enabled=true$" "$T/log")" "0 1"
check "#937:   says from what to what" "$(grep -c "^==> thopus is at $chart_version; it was at 0\.1\.0$" "$T/out")" 1
check "#937:   brings Agent Sandbox along" "$(grep -c 'apply -f https://.*/agent-sandbox/releases/download/v1.0.4/sandbox.yaml$\|patch deployment agent-sandbox-controller' "$T/log")" 2
check "#937:   makes no cluster, project or app" "$(grep -c '^kind \|create namespace\|apply -f - ' "$T/log") $(wc -c <"$T/applied" | tr -d ' ')" "0 0"
check "#937:   and ends with the setup link" "$(grep -cxF "  http://localhost:8080/#setup=$code" "$T/out")" 1
kept_secret --upgrade
for v in 99.0.0 0.100.0; do
  echo "[{\"name\":\"thopus\",\"chart\":\"thopus-$v\"}]" >"$T/release"
  quick --upgrade
  check "#937: it doesn't go back from a newer release, $v" \
    "$? $(grep -c "thopus $v is installed, which is newer than this script's.*nothing was changed" "$T/out") $(grep -c 'helm .* upgrade \|apply' "$T/log")" "1 1 0"
done
echo '[]' >"$T/release"
quick --upgrade
check "#937: a cluster without thopus isn't upgraded" "$? $(grep -c 'has no thopus to upgrade' "$T/out")" "1 1"
rm -f "$T/release"

# What goes together, and what needs a factory.
quick --down
for o in --new-code --upgrade "--open git"; do
  quick $o
  check "#937: $o needs a factory" "$? $(grep -c "no factory here: first run: bash $QUICK$" "$T/out") $(grep -vc '^$' "$T/log")" "1 1 0"
done
for o in "--upgrade --new-code" "--open --down" "--open git --upgrade" "--key --upgrade" "git" "--status git"; do
  quick $o
  check "#937: $o is refused" "$? $(grep -vc '^$' "$T/log")" "1 0"
done
code=$(code)
echo "code $(now) $code" >"$T/account"
seen --open
check "#937: --open where nothing is installed installs, then opens it" \
  "$(cat "$T/rc") $(grep -c '^kind create cluster' "$T/log") $(holds "$T/page")" "0 1 1"
kept_secret "install --open"
for o in "--open" "--open git" --new-code --upgrade; do
  quick $o --dry-run
  check "#937: $o --dry-run prints commands and runs nothing" "$? $(grep -vc '^$' "$T/log") $([ "$(grep -c '^+ ' "$T/out")" -gt 0 ] && echo some)" "0 0 some"
done
rm -f "$T/account"

wait "$slow_browser" "$slow_ui"
code=$slow_code
check "#937: a browser that leaves the page there: it is removed" \
  "$(cat "$T/browser/rc") $(holds "$T/browser/page") $(ls "$T/browser/home/quickstart-cache" | grep -c thopus-open)" "0 1 0"
check "#937:   and the code is in no file that is left" "$(grep -rlF -- "$code" "$T/browser/home")" ""
check "#937: when the UI makes no code, --new-code says so" \
  "$(cat "$T/ui/rc") $(grep -c "no new code within a minute.*--status.*--open$" "$T/ui/out")" "1 1"
kill "$(cat "$T/browser/home/ui-forward.pid")" 2>/dev/null

# A Problem that fails ends the wait at once, with its reason.
printf Failed >"$T/phase"
quick
check "a Problem that fails ends the script" "$?" 1
check "saying it failed and why" \
  "$(grep -c '^quickstart: Problem stand-in-demo is Failed\|^PlanFailed: the planner could not plan$' "$T/out")" 2
check "and it waited for no merge" "$(grep -c ' get tasks ' "$T/log")" 0
rm -f "$T/phase"

quick
quick --down
check "--down removes the cluster" "$(cat "$T/log")" "kind delete cluster --name thopus-quickstart $kubeconfig"
check "and ends the port-forward" "$(ls "$T" | grep '^forward-')" ""
check "and its kubeconfig" "$([ -e "$T/home/kubeconfig" ] && echo there)" ""
# Every run above, those with a login too, had the home $T/userhome.
check "#365: nothing of kind's, helm's or kubectl's is in the user's home" "$(find "$T/userhome" -mindepth 1 2>/dev/null)" ""
check "#365: --down leaves the timings alone in THOPUS_HOME" "$(ls -A "$T/home")" "timings"
check "#365: and names what Docker keeps" "$(grep -c "^Docker keeps Kind's node image .* and the network kind" "$T/out")" 1

# #365: piped from curl, $0 is "bash": each command it names is one that works.
url=https://github.com/JairJosafath/thopus/releases/download/v$chart_version/quickstart.sh
piped
check "#365: piped, it exits 0" "$?" 0
forwarded 8080
check "#365:   and names the pipe for --status and --down" \
  "$(grep -c "^  \(Watch\|Remove it\)  *curl -fsSL $url | bash -s -- --\(status\|down\)$" "$T/out")" 2
check "#365:   and a file for --key, which asks on stdin" \
  "$(grep -c "^  Real agents curl -fsSLO $url && bash quickstart.sh --key$" "$T/out")" 1
echo 22 >"$T/port"
piped --down
piped
check "#365:   and the setting where bash sees it" "$(grep -c "curl -fsSL $url | THOPUS_UI_PORT=8090 bash$" "$T/out")" 1
rm -f "$T/port"
piped --help
check "#365: piped, --help prints the options" "$? $(grep -c '^  hack/quickstart.sh --' "$T/out")" "0 8"
piped --nope
check "#365: piped, an unknown argument names a --help that works" \
  "$? $(grep -c "for the options: curl -fsSL $url | bash -s -- --help$" "$T/out")" "1 1"
piped --key
check "#365: piped, --key names the file to run" "$? $(grep -c "curl -fsSLO $url && bash quickstart.sh --key$" "$T/out")" "1 1"

# #365: --status asks only for kinds of the release it installs, whose CRDs are
# the baseline: kubectl refuses the whole command for one it doesn't know.
: >"$T/home/kubeconfig"
quick --status
kinds=$(sed -n 's/^kubectl .* get \([a-z,]*\)$/\1/p' "$T/log" | tr ',' ' ')
check "#365: --status asks for kinds" "$([ -n "$kinds" ] && echo some)" some
for k in $kinds; do
  check "#365:   $k is a kind of the release" "$([ -f "$ROOT/test/compat/baseline/factory.thopus.io_$k.yaml" ] && echo yes)" yes
done

quick --dry-run
check "--dry-run exits 0" "$?" 0
check "the stand-in's plan gets 20 minutes" "$(grep -c 'until Planned, for 20 minutes at most$' "$T/out")" 1
check "--dry-run runs nothing" "$(grep -vc '^$' "$T/log")" 0
check "and says so, claiming no merge" "$(grep -c '^A dry run: nothing was made\.$\|merged change in' "$T/out")" 1
check "and prints the install" "$(grep -c '^+ .*upgrade --install thopus oci://' "$T/out")" 1
check "and the question for the chart" "$(grep -c '^+ .* show chart oci://ghcr.io/jairjosafath/thopus/charts/thopus --version ' "$T/out")" 1

quick --nope
check "an unknown argument is refused" "$?" 1

# A download: no kind on PATH, and a curl that writes something else than
# kind. PATH holds only the fakes and the few tools the script itself needs.
mkdir -p "$T/bare" "$T/min"
for tool in bash env cat mkdir rm mv chmod cut grep sed tar uname sha256sum shasum dirname nohup sleep tr; do
  p=$(command -v "$tool" 2>/dev/null) && ln -sf "$p" "$T/min/$tool"
done
# Where the first rm on PATH is a wrapper, it runs the next one: give it that.
# bash remembers the first one it ran, and would answer with that alone.
mkdir -p "$T/min-rm"
hash -r
ln -sf "$(type -aP rm | tail -n 1)" "$T/min-rm/rm"
cp "$T/fakes/docker" "$T/fakes/kubectl" "$T/fakes/helm" "$T/bare/"
cat >"$T/bare/curl" <<FAKE
#!/usr/bin/env bash
case " \$* " in *" http://localhost:"*) exit 7 ;; esac
echo "curl \$*" >>"$T/log"
while [ \$# -gt 0 ]; do [ "\$1" = -o ] && { echo "not kind" >"\$2"; break; }; shift; done
FAKE
chmod +x "$T/bare/curl"
: >"$T/log"
env -i PATH="$T/bare:$T/min:$T/min-rm" HOME="$T/userhome" THOPUS_HOME="$T/dl" "$T/min/bash" "$QUICK" >"$T/out" 2>&1
check "a download with another sha256 fails" "$?" 1
check "it says which sha256 it wanted, and stops at the first tool" \
  "$(grep -c 'kind-.* has sha256 [0-9a-f]\{64\}, not the pinned [0-9a-f]\{64\}; nothing was installed' "$T/out")" 1
check "it went on to no other download" "$(grep -c '^curl ' "$T/log")" 1
check "it downloaded kind at its pinned version" "$(grep -c 'kubernetes-sigs/kind/releases/download/v0.30.0/kind-' "$T/log")" 1
check "nothing was installed" "$(ls "$T/dl/bin" 2>/dev/null | wc -l)" 0
check "and no cluster was made" "$(grep -c 'create cluster' "$T/log")" 0

# What it pins is what the repository pins.
check "its default version is the chart's" "$(sed -n 's/^VERSION=${THOPUS_VERSION:-\(.*\)}$/\1/p' "$QUICK")" "$chart_version"
check "its Agent Sandbox is the guide's" \
  "$(grep -c "agent-sandbox/releases/download/$(sed -n 's/^AGENT_SANDBOX_VERSION=//p' "$QUICK")/sandbox.yaml" "$ROOT/docs/getting-started.md")" 1
helm_version=$(sed -n 's/^HELM_VERSION ?= //p' "$ROOT/Makefile")
# #610: the runners' requests are Verify Release's for a hosted runner.
check "its go and image runners request what Verify Release gives a hosted runner" \
  "$(grep -c '^                requests: {cpu: 100m, memory: 128Mi}$' "$ROOT/.github/workflows/verify-release.yml")" 2
check "its --set gives them those requests" \
  "$(grep -c 'runners.go.resources.requests.cpu=100m,runners.go.resources.requests.memory=128Mi\|runners.image.resources.requests.cpu=100m,runners.image.resources.requests.memory=128Mi' "$QUICK")" 2
check "its go-release runner, which the chart enables per project, is a runner of the chart" \
  "$(sed -n '/^runners:/,/^[a-z]/p' "$ROOT/dist/chart/values.yaml" | grep -c '^  go-release:$')" 1
check "its Helm is the Makefile's" "$(sed -n 's/^HELM_VERSION=//p' "$QUICK")" "$helm_version"
for p in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
  want=$(sed -n "s/^HELM_SHA256_$p = //p" "$ROOT/Makefile")
  check "its Helm sha256 for $p is the Makefile's" "$(grep -c "helm-$p) echo $want ;;" "$QUICK")" 1
done
check "it runs under bash 3.2: no associative array, mapfile or case conversion" \
  "$(grep -c 'declare -A\|mapfile\|readarray\|\${[a-zA-Z_]*,,}\|\${[a-zA-Z_]*^^}' "$QUICK")" 0

exit $fail
