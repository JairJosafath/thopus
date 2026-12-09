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
# none of it.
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

exit $fail
