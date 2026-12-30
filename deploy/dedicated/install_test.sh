#!/usr/bin/env bash
# Tests for deploy/dedicated/install.sh (#612), with kubectl, helm and curl
# faked and a cluster kept in files: helm template is the real helm's render
# of the clone's chart (make test-hack installs it in bin/), so the Secrets and
# addresses it checks are the chart's. It refuses a missing Secret by name
# and never reads a Secret's value; it refuses a version across an API break
# with the break's reason, and one below the installed; a second run changes
# nothing; helm gets the profile, then the customer's file, and never
# --reuse-values; the check fails on a GitProvider that isn't ready and on an
# address that doesn't answer; --dry-run prints the whole install and runs
# none of it. On a terminal (THOPUS_TERMINAL=1, answers on stdin) it asks for what
# the file lacks and for the sign-in clients' secrets, and prints the setup
# link; no secret and no code reaches a file, a log or an argument (#938).
# Run: deploy/dedicated/install_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
INSTALL=$ROOT/deploy/dedicated/install.sh
PROFILE=$ROOT/deploy/dedicated/values.yaml
EXAMPLE=$ROOT/deploy/dedicated/customer.example.yaml
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

REAL_HELM=$ROOT/bin/helm
[ -x "$REAL_HELM" ] || REAL_HELM=$(command -v helm || true)
if [ -z "$REAL_HELM" ]; then
  echo "FAIL no helm to render the chart with (make install-helm; make test-hack installs it)"
  exit 1
fi
chart_version=$(sed -n 's/^version: *//p' "$ROOT/dist/chart/Chart.yaml")

# The cluster, in $S: namespaces/<ns>, secrets/<ns>/<name> (holding a value
# no output may show), sandbox (the annotation's version), release (the
# installed chart's version), gitproviders (kubectl's jsonpath lines), down
# (an address that doesn't answer). Each fake logs "<tool> <args>" in $T/log.
S=$T/cluster
mkdir -p "$T/fakes"
cat >"$T/fakes/kubectl" <<FAKE
#!/usr/bin/env bash
echo "kubectl \$*" >>"$T/log"
[ "\$1" = --context ] && shift 2
ns=
if [ "\$1" = -n ]; then ns=\$2; shift 2; fi
case "\$*" in
  "config current-context") echo fake-context ;;
  "config view "*) echo https://cluster.example:6443 ;;
  "get namespace agent-sandbox-system -o "*) cat "$S/sandbox" 2>/dev/null ;;
  "get namespace "*) [ -e "$S/namespaces/\$3" ] || { echo "Error from server (NotFound)" >&2; exit 1; } ;;
  "create namespace "*) touch "$S/namespaces/\$3"; echo "namespace/\$3 created" ;;
  "get secret "*" -o name")
    [ -e "$S/secrets/\$ns/\$3" ] || { echo "Error from server (NotFound): secrets \"\$3\" not found" >&2; exit 1; }
    echo "secret/\$3" ;;
  "create secret generic "*" --from-file=client-secret=/dev/stdin")
    mkdir -p "$S/secrets/\$ns"; cat >"$S/secrets/\$ns/\$4"; echo "secret/\$4 created" ;;
  "get deployment -l app.kubernetes.io/instance=thopus -o jsonpath="*UI_ACTIONS*) cat "$S/actions" 2>/dev/null ;;
  "patch secret thopus-ui-account --type=merge -p "*) [ -e "$S/account" ] || exit 1; cp "$S/refill" "$S/account" ;;
  "get secret thopus-ui-account -o go-template="*)
    [ -e "$S/account" ] || exit 1
    read -r state code made <"$S/account" || true
    # The value leaves only where the template asks for it.
    case "\$*" in *'waiting {{index . "setup-code"}}'*) echo "\$state\${code:+ \$code \$made}" ;; *) echo "\$state" ;; esac ;;
  "annotate namespace agent-sandbox-system "*) echo "\${4#*=}" >"$S/sandbox" ;;
  "get gitproviders.factory.thopus.io -A "*) cat "$S/gitproviders" 2>/dev/null ;;
  *) : ;;
esac
exit 0
FAKE
cat >"$T/fakes/helm" <<FAKE
#!/usr/bin/env bash
echo "helm \$*" >>"$T/log"
[ "\$1" = --kube-context ] && shift 2
case "\$1" in
  template) exec "$REAL_HELM" "\$@" ;;
  list) [ -e "$S/release" ] && printf '[{"name":"thopus","namespace":"thopus-system","revision":"1","status":"deployed","chart":"thopus-%s","app_version":"%s"}]\n' "\$(cat "$S/release")" "\$(cat "$S/release")" || echo '[]' ;;
  upgrade) for a; do case \$a in --version) v=1 ;; *) [ -n "\$v" ] && { echo "\$a" >"$S/release"; v=; } ;; esac; done ;;
esac
exit 0
FAKE
cat >"$T/fakes/curl" <<FAKE
#!/usr/bin/env bash
echo "curl \$*" >>"$T/log"
for a; do u=\$a; done
if grep -qxF "\$u" "$S/down" 2>/dev/null; then printf 000; exit 7; fi
printf 302
FAKE
chmod +x "$T/fakes"/*

# A cluster with the example's Secrets made, nothing installed, and GitProvider
# webshop/gitea ready once the release is there.
fresh() {
  rm -rf "$S"
  mkdir -p "$S/namespaces" "$S/secrets/thopus-system" "$S/secrets/gitea"
  echo s3cret-value >"$S/secrets/thopus-system/thopus-ui-oidc"
  echo s3cret-value >"$S/secrets/gitea/thopus-gitea-oidc"
  echo "webshop/gitea|thopus|True|" >"$S/gitproviders"
}
# install ARGS...: the script with the fakes first on PATH, quick to give up.
install() {
  : >"$T/log"
  env PATH="$T/fakes:$PATH" THOPUS_CHECK_TRIES=2 THOPUS_CHECK_SLEEP=0 "$INSTALL" "$@" >"$T/out" 2>&1
}
# writes: the calls that change the cluster.
writes() { grep -E '^(kubectl .*(create|apply|patch|annotate) |helm .*upgrade )' "$T/log"; }

fresh
install -f "$EXAMPLE"
check "a first install exits 0" "$?" 0
check "it says the cluster it changes" "$(grep -c '^Cluster  https://cluster.example:6443 (context fake-context)$' "$T/out")" 1
check "it renders the clone's chart with the profile and the file first, before the cluster" \
  "$(sed -n 1p "$T/log")" \
  "helm template thopus $ROOT/dist/chart -n thopus-system -f $PROFILE -f $EXAMPLE --show-only templates/profile/install-needs.yaml"
check "it makes the release's and Gitea's namespaces" \
  "$(grep -c '^kubectl create namespace \(thopus-system\|gitea\)$' "$T/log")" 2
check "it applies Agent Sandbox at the guide's version" \
  "$(grep -c '^kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.4/sandbox.yaml$' "$T/log")" 1
check "and its patch" \
  "$(grep -c '^kubectl -n agent-sandbox-system patch deployment agent-sandbox-controller .*--leader-elect=false' "$T/log")" 1
helm_call="helm upgrade --install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version $chart_version -n thopus-system --wait --timeout 15m -f $PROFILE -f $EXAMPLE"
check "helm gets the profile, then the customer's file" "$(grep -c "^$helm_call$" "$T/log")" 1
check "and never --reuse-values" "$(grep -c -- '--reuse-values' "$T/log")" 0
check "it waits for the Deployments of its namespaces" \
  "$(grep -c '^kubectl -n \(thopus-system\|gitea\) wait deployment --all --for=condition=Available' "$T/log")" 2
check "it asks the UI's and Gitea's addresses" \
  "$(grep -c '^curl .* \(https://factory.example.com/\|https://git.example.com/\)$' "$T/log")" 2
check "the order: namespaces, Secrets, Agent Sandbox, the release, the check" \
  "$(grep -oE '^(kubectl create namespace|kubectl -n thopus-system get secret|kubectl apply|helm upgrade|curl)' "$T/log" | uniq | tr '\n' ',')" \
  "kubectl create namespace,kubectl -n thopus-system get secret,kubectl apply,helm upgrade,curl,"
first=$(writes)

# A second run: the same file, the same version. It makes nothing again; its
# one write is the same helm upgrade, which changes nothing in a release that
# already is what the file says.
install -f "$EXAMPLE"
check "a second run exits 0" "$?" 0
check "a second run changes nothing: its one write is the same helm upgrade" "$(writes)" "$helm_call"
check "the first run had written more" "$([ "$first" != "$helm_call" ] && echo yes)" yes
check "it says the same version is installed" "$(grep -c "^$chart_version is installed: the same version" "$T/out")" 1

# A missing Secret: refused by name, with the value that names it, before
# Agent Sandbox and the release.
fresh
rm "$S/secrets/thopus-system/thopus-ui-oidc"
install -f "$EXAMPLE"
check "a missing Secret ends it" "$?" 1
check "naming the Secret and its value" \
  "$(grep -c '^  thopus-system/thopus-ui-oidc, named by ui.auth.oidc.existingSecret$' "$T/out")" 1
check "and nothing after it ran" "$(grep -c '^kubectl apply\|^helm .*upgrade' "$T/log")" 0
check "but not the one that is there" "$(grep -c 'thopus-gitea-oidc, named by' "$T/out")" 0

# A Secret's value is never read: each Secret is asked for by name, -o name.
fresh
install -f "$EXAMPLE"
check "every call that names a Secret asks for its name alone" \
  "$(grep -i 'secret' "$T/log" | grep -v '^helm template' | grep -vc ' get secret [^ ]* -o name$')" 0
check "no value reached the output" "$(grep -c s3cret-value "$T/out")" 0

# More Secrets from the values: Gitea's sign-in in Gitea's namespace, and a TLS
# Secret without cert-manager. The UI makes the model key with ui.credentials,
# so it is required only without it.
cat >"$T/more.yaml" <<'EOF'
ui:
  ingress:
    annotations: null
    tlsSecretName: thopus-ui-tls
  credentials: []
gitea:
  auth:
    oidc:
      issuerURL: https://login.example.com
      clientID: thopus-gitea
      existingSecret: thopus-gitea-oidc
EOF
"$REAL_HELM" template thopus "$ROOT/dist/chart" -n thopus-system -f "$PROFILE" -f "$EXAMPLE" -f "$T/more.yaml" \
  --show-only templates/profile/install-needs.yaml >"$T/needs" 2>&1
check "the chart lists Gitea's sign-in Secret, the profile's, in Gitea's namespace" \
  "$(grep -c '^    gitea/thopus-gitea-oidc gitea.auth.oidc.existingSecret$' "$T/needs")" 1
check "a TLS Secret cert-manager doesn't make" "$(grep -c '^    thopus-system/thopus-ui-tls ui.ingress.tlsSecretName$' "$T/needs")" 1
check "and the model key, which the UI no longer makes" \
  "$(grep -c '^    thopus-system/claude-credentials agents.credentialsSecret$' "$T/needs")" 1
fresh
rm "$S/secrets/gitea/thopus-gitea-oidc"
install -f "$EXAMPLE" -f "$T/more.yaml"
check "with several files, each missing Secret is named" \
  "$(grep -c '^  \(gitea/thopus-gitea-oidc\|thopus-system/thopus-ui-tls\|thopus-system/claude-credentials\), named by ' "$T/out")" 3
check "and helm gets them in their order, after the profile" \
  "$(grep -c "^helm template .* -f $PROFILE -f $EXAMPLE -f $T/more.yaml " "$T/log")" 1

# A version across a break: v0.32.0 installed, this clone's release above v0.33.0.
fresh
mkdir -p "$S/namespaces"
echo 0.32.0 >"$S/release"
install -f "$EXAMPLE"
check "a version across an API break ends it" "$?" 1
why=$(sed -n 's/^v0\.33\.0 *//p' "$ROOT/test/compat/breaks.txt")
check "with the break and its reason, from test/compat/breaks.txt" \
  "$(grep -c "^install: 0.32.0 is installed, and $chart_version is across the API break of v0.33.0: $why\. " "$T/out")" 1
check "#616: the line names the break's notes" "$(grep -c "; notes: docs/getting-started/operations.md#across-the-v0330-break\. " "$T/out")" 1
check "#616: and says to back up and bring the work over on a new cluster" \
  "$(grep -c "back up (deploy/dedicated/backup.sh), install $chart_version on a new cluster with this script, and bring the work over as the break's notes say" "$T/out")" 1
check "before anything changed" "$(writes | wc -l | tr -d ' ')" 0

# A patch upgrade with no break between: allowed (#616). v0.33.0, the break
# itself, to this clone's release: a patch upgrade at v0.33.1, an upgrade with
# no break between them for any release after.
fresh
echo 0.33.0 >"$S/release"
install -f "$EXAMPLE"
check "an upgrade with no break between goes on" "$?" 0
check "and says so" "$(grep -c "^0.33.0 is installed: an upgrade to $chart_version, with no API break between them.$" "$T/out")" 1
check "and goes on to the release" "$(grep -c '^helm .*upgrade --install' "$T/log")" 1

# Below the installed: helm rollback or a restore, not this.
fresh
echo 99.0.0 >"$S/release"
install -f "$EXAMPLE"
check "a version below the installed one ends it" "$?" 1
check "pointing at helm rollback" "$(grep -c '^install: 99.0.0 is installed, above .*helm rollback' "$T/out")" 1
check "#616: within a minor, or a restore across one" "$(grep -c 'helm rollback within a minor, or a restore across one (docs/getting-started/operations.md, Going back)' "$T/out")" 1
check "and nothing changed" "$(writes | wc -l | tr -d ' ')" 0

# A version that isn't the clone's.
fresh
install -f "$EXAMPLE" --version 9.9.9
check "a version not the clone's chart's is refused" "$?" 1
check "saying which tag to check out" "$(grep -c "^install: this clone's chart is $chart_version, not 9.9.9: check out v9.9.9" "$T/out")" 1
check "before it asked the cluster anything" "$(grep -vc '^$' "$T/log")" 0
install -f "$EXAMPLE" --version "v$chart_version"
check "--version with a v is the same release" "$?" 0

# The check: a GitProvider that isn't ready fails it, naming it and why.
fresh
printf '%s\n' "webshop/gitea|thopus|True|" "shop/github||False|" "acme/github|bot|False|The Secret holds a token alone: add a GitHub App." >"$S/gitproviders"
install -f "$EXAMPLE"
check "a GitProvider that isn't ready fails the check" "$?" 1
check "naming one without its login" "$(grep -c '^  GitProvider shop/github has not read its login on its host' "$T/out")" 1
check "and one without the agents' access, with its message" \
  "$(grep -c '^  GitProvider acme/github: no agents. access: The Secret holds a token alone: add a GitHub App.$' "$T/out")" 1
check "but not the ready one" "$(grep -c 'GitProvider webshop/gitea' "$T/out")" 0
check "it tried again before failing" "$(grep -c '^kubectl get gitproviders' "$T/log")" 2
check "it says the release is installed all the same" "$(grep -c "^install: thopus $chart_version is installed, but the check failed:" "$T/out")" 1

fresh
: >"$S/gitproviders"
install -f "$EXAMPLE"
check "no GitProvider at all fails the check" "$(grep -c '^  no GitProvider yet' "$T/out")" 1

# An address that doesn't answer fails it.
fresh
echo https://git.example.com/ >"$S/down"
install -f "$EXAMPLE"
check "an address that doesn't answer fails the check" "$?" 1
check "naming it" "$(grep -c '^  https://git.example.com/ does not answer (000)' "$T/out")" 1
check "the one that answers passes" "$(grep -c '^https://factory.example.com/ answers (302).$' "$T/out")" 1

# A value the customer's file leaves empty: the chart refuses it by name,
# before the cluster is asked anything.
grep -v '^    host: factory.example.com$' "$EXAMPLE" >"$T/nohost.yaml"
fresh
install -f "$T/nohost.yaml"
check "a required value left empty ends it" "$?" 1
check "the chart names it" "$(grep -c 'requiredValues: set ui.ingress.host;' "$T/out")" 1
check "and the cluster was asked nothing" "$(grep -vc '^helm template ' "$T/log")" 0

# --context goes to every kubectl and helm call but the offline render.
fresh
install -f "$EXAMPLE" --context customer-a
check "--context reaches every kubectl call" "$(grep '^kubectl ' "$T/log" | grep -vc '^kubectl --context customer-a ')" 0
check "and every helm call but the render" "$(grep '^helm ' "$T/log" | grep -v '^helm template ' | grep -vc '^helm --kube-context customer-a ')" 0

# --dry-run: the whole install printed, nothing run against the cluster.
fresh
install -f "$EXAMPLE" --dry-run
check "--dry-run exits 0" "$?" 0
check "it runs only the render and reads the kubeconfig" "$(grep -vc '^helm template \|^kubectl config ' "$T/log")" 0
check "nothing was made" "$(ls "$S/namespaces" | wc -l | tr -d ' ')" 0
check "it prints the namespaces" "$(grep -c '^+ kubectl get namespace \(thopus-system\|gitea\), or else kubectl create namespace' "$T/out")" 2
check "the Secret check" "$(grep -c '^+ kubectl -n \(thopus-system get secret thopus-ui-oidc\|gitea get secret thopus-gitea-oidc\) -o name$' "$T/out")" 2
check "Agent Sandbox and its patch" "$(grep -c '^+ kubectl \(apply -f https://github.com/kubernetes-sigs/agent-sandbox/\|-n agent-sandbox-system patch \)' "$T/out")" 2
check "the release" "$(grep -c "^+ $helm_call$" "$T/out")" 1
check "and the check" "$(grep -c '^+ curl https://\(factory\|git\).example.com/: it answers$' "$T/out")" 2

install
check "no values file is refused" "$?" 1
install -f "$EXAMPLE" --nope
check "an unknown argument is refused" "$?" 1

# What it pins is what the repository pins.
check "its Agent Sandbox is the guide's" \
  "$(grep -c "agent-sandbox/releases/download/$(sed -n 's/^AGENT_SANDBOX_VERSION=//p' "$INSTALL")/sandbox.yaml" "$ROOT/docs/getting-started.md")" 1
check "it runs under bash 3.2: no associative array, mapfile or case conversion" \
  "$(grep -c 'declare -A\|mapfile\|readarray\|\${[a-zA-Z_]*,,}\|\${[a-zA-Z_]*^^}' "$INSTALL")" 0

# --- On a terminal (#938) ---------------------------------------------------

# at_terminal ANSWERS ARGS...: install with the answers typed, one a line.
at_terminal() {
  local answers=$1
  shift
  : >"$T/log"
  printf '%s' "$answers" | env PATH="$T/fakes:$PATH" THOPUS_TERMINAL=1 THOPUS_CHECK_TRIES=2 THOPUS_CHECK_SLEEP=0 \
    "$INSTALL" "$@" >"$T/out" 2>&1
}
# rendered FILE...: the chart with the profile and the files, without the checksums' noise.
rendered() {
  local f args=(-f "$PROFILE")
  for f; do args+=(-f "$f"); done
  "$REAL_HELM" template thopus "$ROOT/dist/chart" -n thopus-system "${args[@]}"
}
NL='
'

fresh
cp "$EXAMPLE" "$T/customer.yaml"
at_terminal "" -f "$T/customer.yaml"
check "#938: a complete file is asked nothing" "$?/$(grep -c ' lacks ' "$T/out")" 0/0
check "#938: and stays as it is" "$(cmp "$EXAMPLE" "$T/customer.yaml" && echo same)" same
check "#938: with a sign-in provider it ends with the UI's address" \
  "$(echo oidc >"$S/actions"; at_terminal "" -f "$T/customer.yaml"; tail -1 "$T/out")" "Open the UI: https://factory.example.com/"

# One value is missing: one question, one line more, and the install goes on.
fresh
grep -v '^    host: factory.example.com$' "$EXAMPLE" >"$T/customer.yaml"
chmod 640 "$T/customer.yaml"
cp "$T/customer.yaml" "$T/before.yaml"
at_terminal "https://factory.example.com${NL}factory.example.com$NL" -f "$T/customer.yaml"
check "#938: a missing answer is asked for, and the install goes on" "$?/$(grep -c '^helm .*upgrade --install' "$T/log")" 0/1
check "#938: an address where a name belongs is asked again" "$(grep -c 'A host name alone' "$T/out")" 1
check "#938: the file has one line more, and all else as it was" \
  "$(diff "$T/before.yaml" "$T/customer.yaml" | grep '^[<>]')" ">     host: 'factory.example.com'"
check "#938: its mode stays" "$(ls -l "$T/customer.yaml" | cut -c1-10)" "-rw-r-----"
check "#938: it renders what the whole file does" \
  "$([ "$(rendered "$T/customer.yaml")" = "$(rendered "$EXAMPLE")" ] && echo same)" same
install -f "$T/customer.yaml"
check "#938: the next run, without a terminal, has its answers" "$?" 0

# The answer doesn't come: nothing is written, and the cluster is asked nothing.
fresh
cp "$T/before.yaml" "$T/customer.yaml"
at_terminal "" -f "$T/customer.yaml"
check "#938: no answer ends it" "$?/$(grep -c 'no answer for ui.ingress.host; .* was not changed' "$T/out")" 1/1
check "#938: with the file as it was" "$(cmp "$T/before.yaml" "$T/customer.yaml" && echo same)" same
check "#938: and nothing done" "$(grep -vc '^helm template ' "$T/log")" 0
install -f "$T/customer.yaml"
check "#938: without a terminal it asks nothing, and says who would" \
  "$?/$(grep -c '^On a terminal, this script asks for them' "$T/out")/$(cmp "$T/before.yaml" "$T/customer.yaml" && echo same)" 1/1/same
at_terminal "factory.example.com$NL" -f "$T/customer.yaml" --dry-run
check "#938: nor does a dry run" "$?/$(cmp "$T/before.yaml" "$T/customer.yaml" && echo same)" 1/same

# No file yet: every required value is asked for, and two are offered again.
all="factory.example.com${NL}https://login.example.com${NL}thopus-ui${NL}factory-actors, it's us${NL}https://git.example.com${NL}${NL}thopus-gitea${NL}network-block${NL}webshop${NL}${NL}"
fresh
at_terminal "$all" -f "$T/new.yaml"
check "#938: a file that isn't there is made" "$?/$(grep -c "^Wrote $T/new.yaml" "$T/out")" 0/1
check "#938: with every answer, the offered ones too" "$(grep -v '^#' "$T/new.yaml")" "ui:
  ingress:
    host: 'factory.example.com'
  auth:
    oidc:
      issuerURL: 'https://login.example.com'
      clientID: 'thopus-ui'
      actionGroups: ['factory-actors', 'it''s us']
gitea:
  externalURL: 'https://git.example.com'
  auth:
    oidc:
      issuerURL: 'https://login.example.com'
      clientID: 'thopus-gitea'
  persistence:
    storageClassName: 'network-block'
  projects: ['webshop']
checkpointStorageClass: 'network-block'"
install -f "$T/none.yaml"
check "#938: without a terminal a file that isn't there is refused" "$?/$(grep -c "can't read $T/none.yaml" "$T/out")" 1/1

# Ways to write a file: filled where it is empty, refused where a line can't be added.
answer_host() {
  { echo "$1"; sed '/^ui:/,/^gitea:/{/^gitea:/!d;}' "$EXAMPLE"; } >"$T/customer.yaml"
  cp "$T/customer.yaml" "$T/before.yaml"
  fresh
  at_terminal "$all" -f "$T/customer.yaml"
}
answer_host '"ui":  # the UI
    "ingress":
        # its name
        host: ""  # ours
        className: nginx
    actions: {enabled: true}'
check "#938: an empty value is filled in place, comments, quotes and indents kept" "$?/$(sed -n 1,10p "$T/customer.yaml")" "0/\"ui\":  # the UI
    \"ingress\":
        # its name
        host: 'factory.example.com'  # ours
        className: nginx
    actions: {enabled: true}
    auth:
      oidc:
        issuerURL: 'https://login.example.com'
        clientID: 'thopus-ui'"
answer_host 'ui: {ingress: {className: nginx}}'
check "#938: a table in braces is refused, and the file stays" \
  "$?/$(grep -c "can't add ui.ingress.host to .* by hand" "$T/out")/$(cmp "$T/before.yaml" "$T/customer.yaml" && echo same)" 1/1/same

# The sign-in clients' secrets: asked for without echo, on stdin to kubectl.
fresh
rm "$S/secrets/thopus-system/thopus-ui-oidc" "$S/secrets/gitea/thopus-gitea-oidc"
one=$(head -c 24 /dev/urandom | base64) two=$(head -c 24 /dev/urandom | base64)
cp "$EXAMPLE" "$T/customer.yaml"
at_terminal "$one$NL$two$NL" -f "$T/customer.yaml"
check "#938: a client's missing Secret is asked for and made" "$?/$(cat "$S/secrets/thopus-system/thopus-ui-oidc")" "0/$one"
check "#938: the Git host's too, in its namespace" "$(cat "$S/secrets/gitea/thopus-gitea-oidc")" "$two"
check "#938: neither is in the output, an argument or the file" \
  "$(cat "$T/out" "$T/log" "$T/customer.yaml" | grep -cF -e "$one" -e "$two")" 0
fresh
rm "$S/secrets/thopus-system/thopus-ui-oidc"
at_terminal "" -f "$T/customer.yaml"
check "#938: no secret given ends it, before the release" \
  "$?/$(grep -c 'make Secret thopus-system/thopus-ui-oidc' "$T/out")/$(grep -c '^helm .*upgrade' "$T/log")" 1/1/0

# --- The built-in account (#938) --------------------------------------------

# No provider and no host name: the chart turns the account on.
cat >"$T/account.yaml" <<'EOF'
ui:
  ingress: {enabled: false}
  auth: {oidc: null}
requiredValues: [checkpointStorageClass]
EOF
check "#938: without a provider and a host name the chart has the account on" \
  "$(rendered "$EXAMPLE" "$T/account.yaml" | grep -A1 'name: UI_ACTIONS' | tail -1 | tr -d ' ')" 'value:"account"'
# account: a cluster whose UI has it, with a setup code; new holds the next one.
account() {
  fresh
  echo account >"$S/actions"
  code=$(head -c 24 /dev/urandom | base64 | tr '+/' '-_') new=$(head -c 24 /dev/urandom | base64 | tr '+/' '-_')
  echo "waiting $(printf %s "$code" | base64) $(printf 2026-01-02T03:04:05Z | base64)" >"$S/account"
  echo "waiting $(printf %s "$new" | base64) $(printf 2026-01-03T03:04:05Z | base64)" >"$S/refill"
}
# hidden CODE: how often it is in an argument of a program, plain or in base64.
hidden() { grep -cF -e "$1" -e "$(printf %s "$1" | base64)" "$T/log"; }
account
at_terminal "" -f "$EXAMPLE" -f "$T/account.yaml"
check "#938: the install ends with the link" "$?/$(grep -cxF "  http://localhost:8080/#setup=$code" "$T/out")" 0/1
check "#938: and when its code was made" "$(grep -c 'made 2026-01-02T03:04:05Z, works once and for 24 hours' "$T/out")" 1
check "#938: the code is in no argument" "$(hidden "$code")" 0
install -f "$EXAMPLE" -f "$T/account.yaml"
check "#938: without a terminal the code stays in the cluster" \
  "$?/$(grep -cF -e "$code" "$T/out")/$(grep -c 'setup-code"}} ' "$T/log")/$(grep -c 'only printed on a terminal' "$T/out")" 0/0/0/1
echo claimed >"$S/account"
at_terminal "" -f "$EXAMPLE" -f "$T/account.yaml"
check "#938: with a password set there is no link" "$?/$(grep -c 'setup=' "$T/out")/$(grep -c "^The UI's password is set" "$T/out")" 0/0/1

account
at_terminal "" --new-code
check "#938: --new-code prints the new link, and needs no file" "$?/$(grep -cxF "  http://localhost:8080/#setup=$new" "$T/out")" 0/1
check "#938: it empties the Secret, once, and deletes nothing" \
  "$(grep -c "^kubectl -n thopus-system patch secret thopus-ui-account --type=merge -p {\"data\":null}$" "$T/log")/$(grep -c delete "$T/log")" 1/0
check "#938: it changes nothing else" "$(writes | grep -vc 'patch secret thopus-ui-account')" 0
check "#938: neither code is in an argument" "$(hidden "$code")/$(hidden "$new")" 0/0
account
: >"$S/refill"
at_terminal "" --new-code --context customer-a
check "#938: a server that makes no code ends it" "$?/$(grep -c 'made no setup code' "$T/out")" 1/1
check "#938: --context reaches its calls" "$(grep -vc '^kubectl --context customer-a ' "$T/log")" 0
account
install --new-code
check "#938: --new-code without a terminal is refused, and changes nothing" "$?/$(writes | wc -l | tr -d ' ')" 1/0
account
echo oidc >"$S/actions"
at_terminal "" --new-code
check "#938: with a provider there is no code" "$?/$(grep -c 'signs people in at your provider' "$T/out")/$(writes | wc -l | tr -d ' ')" 1/1/0
account
at_terminal "" --new-code --dry-run
check "#938: --new-code --dry-run runs nothing" "$?/$(wc -l <"$T/log" | tr -d ' ')" 0/0

exit $fail
