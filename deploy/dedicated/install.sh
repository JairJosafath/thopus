#!/usr/bin/env bash
# The production install for one team, and its upgrade: the same command for
# both (docs/getting-started/dedicated.md, docs/plans/hosted-dedicated.md
# decision 3, #612). Run it from a clone of this repository at the release's
# tag, with your values file:
#
#   deploy/dedicated/install.sh -f customer.yaml [--version X.Y.Z] [--context NAME] [--dry-run]
#   deploy/dedicated/install.sh --new-code [--context NAME]
#
# deploy/dedicated/uninstall.sh takes it away again.
#
# Every step is safe to run again, and a second run changes nothing:
#   1. It checks its tools, renders the chart with the profile and your file
#      (the chart refuses a value you left empty, naming it), and prints the
#      cluster it will change. On a terminal it asks for the values the chart
#      named and writes them into your file, the last one given, which it makes
#      when it isn't there; a file that has them all is asked nothing.
#   2. It refuses a version across an API break from the one installed
#      (hack/upgrade-break.sh), or below it, before it changes anything.
#   3. It makes the namespaces the Secrets go in.
#   4. It refuses, naming each, the Secrets your values name that don't
#      exist. It asks the cluster for each by name and never reads a value. On
#      a terminal it asks, without echo, for the two sign-in clients' secrets
#      and makes those Secrets: each goes to kubectl on stdin, never into your
#      file, an argument or the output.
#   5. It applies the pinned Agent Sandbox with its patch, once per version.
#   6. It runs helm upgrade --install with the profile, then your file, and
#      waits. Never --reuse-values: your file in Git is what the install is.
#   7. It checks the result: the Deployments available, each GitProvider's
#      login on its host and its agents' access, and the UI's and Gitea's
#      addresses answering. It ends 1, naming what failed.
#   8. It says where to open thopus. Without ui.auth.oidc and a host name the
#      UI has its built-in account: on a terminal it prints the link to choose
#      its password, whose code works once, for a day, and nowhere else.
#
#   -f FILE          your values file (required), given to helm after the profile;
#                    several are given in their order
#   --version X.Y.Z  the release; the clone's chart's version, which is the default,
#                    so the profile and the checks are that release's
#   --context NAME   the kubeconfig context (default: the current one)
#   --dry-run        print what it would run against the cluster, and run none of it
#   --new-code       for the built-in account, when the password is lost or the code too
#                    old: end every session, forget the password and print a new link.
#                    It changes nothing else and needs no file
#
#   THOPUS_NAMESPACE     the release's namespace (default thopus-system)
#   THOPUS_REGISTRY      where the chart is (default ghcr.io/jairjosafath/thopus)
#   THOPUS_TIMEOUT       how long helm waits (default 15m)
#   THOPUS_CHECK_TRIES   step 7's tries of each check, THOPUS_CHECK_SLEEP seconds
#                        apart (defaults 30 and 10): Gitea's seed and DNS take a while
#   THOPUS_TERMINAL      1: ask on stdin and print the link as on a terminal; 0: do
#                        neither (default: whether stdin and stdout are one)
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

CUSTOMERS=() VERSION= CONTEXT= DRY= NEW_CODE=
while [ $# -gt 0 ]; do
  case $1 in
    -f | --values)
      [ $# -ge 2 ] || die "$1 needs a file"
      [ -d "$(dirname "$2")" ] || die "can't read $2"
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
    --new-code) NEW_CODE=1 ;;
    -h | --help)
      sed -n '2,/^set -euo/p' "$0" | sed -e '$d' -e 's/^# \{0,1\}//'
      exit 0
      ;;
    *) die "unknown argument $1; see $0 --help" ;;
  esac
  shift
done
TERMINAL=${THOPUS_TERMINAL:-}
if [ -z "$TERMINAL" ]; then
  TERMINAL=0
  if [ -t 0 ] && [ -t 1 ]; then TERMINAL=1; fi
fi

AGAIN=$0${CONTEXT:+ --context $CONTEXT}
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

# --- The built-in account ---------------------------------------------------

ACCOUNT=thopus-ui-account
# ui_actions: how the UI that runs signs people in: oidc, account or another.
ui_actions() {
  k -n "$NS" get deployment -l "app.kubernetes.io/instance=$RELEASE" \
    -o 'jsonpath={.items[*].spec.template.spec.containers[*].env[?(@.name=="UI_ACTIONS")].value}'
}
# account_state [code]: what the account's Secret holds: "claimed" once a
# password is set, "waiting" with a setup code, or nothing while the UI's server
# has yet to fill it. With code, the code and its date follow "waiting", in
# base64. Of a password nothing leaves the cluster.
account_state() {
  local code=
  [ -z "${1:-}" ] || code=' {{index . "setup-code"}} {{index . "created-at"}}'
  k -n "$NS" get secret "$ACCOUNT" -o \
    "go-template={{with .data}}{{if index . \"password-hash\"}}claimed{{else if index . \"setup-code\"}}waiting$code{{end}}{{end}}"
}
# sign_in_link: waits for the server's code and prints the link that has it, on a
# terminal alone: any other output may be a log.
sign_in_link() {
  local try=0 pause=$SLEEP state= code made
  [ "$pause" -le 2 ] || pause=2
  while :; do
    try=$((try + 1))
    state=$(account_state) || die "can't read Secret $NS/$ACCOUNT, which holds the UI's sign-in: run this again with your file, which makes it"
    [ -z "$state" ] && [ "$try" -lt "$TRIES" ] || break
    sleep "$pause"
  done
  echo
  case $state in
    claimed)
      echo "The UI's password is set. Lost it? $AGAIN --new-code"
      ;;
    waiting)
      if [ "$TERMINAL" != 1 ]; then
        echo "Nobody has set the UI's password yet. The link for it is only printed on a terminal: run $AGAIN --new-code there."
      else
        # Taken apart by the shell alone: a here-string may be a file.
        state=$(account_state code)
        [ "${state#waiting }" != "$state" ] || die "the setup code was used just now; if that wasn't you, run $AGAIN --new-code"
        state=${state#waiting }
        code=$(printf '%s' "${state% *}" | base64 -d)
        made=$(printf '%s' "${state#* }" | base64 -d)
        echo "Open this link and choose your password. Its code, made $made, works once and for 24 hours:"
        echo
        echo "  http://localhost:8080/#setup=$code"
      fi
      ;;
    *) die "the UI's server has made no setup code: look at its log (kubectl -n $NS logs deployment/$RELEASE-ui)" ;;
  esac
  echo
  echo "The UI is on http://localhost:8080 while this runs:"
  echo "  ${KUBECTL[*]} -n $NS port-forward svc/$RELEASE-ui 8080"
}

if [ -n "$NEW_CODE" ]; then
  command -v kubectl >/dev/null 2>&1 || die "needs kubectl on PATH"
  forget=(-n "$NS" patch secret "$ACCOUNT" --type=merge -p '{"data":null}')
  if [ -n "$DRY" ]; then
    run "${KUBECTL[@]}" "${forget[@]}"
    echo "A dry run: nothing was changed."
    exit 0
  fi
  [ "$TERMINAL" = 1 ] || die "--new-code prints a link that signs its reader in, so it needs a terminal; nothing was changed"
  actions=$(ui_actions) || die "can't ask the cluster how the UI signs people in; nothing was changed"
  case $actions in
    account) ;;
    oidc) die "the UI signs people in at your provider (ui.auth.oidc), so it has no code; nothing was changed" ;;
    *) die "no UI with a built-in account runs in $NS; nothing was changed" ;;
  esac
  say "A new setup code: every session ends, and the password is forgotten"
  # Emptied, never deleted: the UI's server may fill the Secret and not make it.
  k "${forget[@]}" >/dev/null || die "the Secret $NS/$ACCOUNT was not changed"
  sign_in_link
  exit 0
fi

# --- What it needs ----------------------------------------------------------

[ ${#CUSTOMERS[@]} -gt 0 ] || die "give your values file with -f; deploy/dedicated/customer.example.yaml is one to copy"
# FILE: the file the answers go in, the last: it goes over the others.
FILE=${CUSTOMERS[${#CUSTOMERS[@]} - 1]}
ASK=
if [ "$TERMINAL" = 1 ] && [ -z "$DRY" ]; then ASK=1; fi
for f in "${CUSTOMERS[@]}"; do
  [ -r "$f" ] || { [ -n "$ASK" ] && [ "$f" = "$FILE" ] && [ ! -e "$f" ]; } || die "can't read $f"
done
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
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

# --- The questions ----------------------------------------------------------

# ask PROMPT [DEFAULT]: an answer into REPLY, without the blanks around it; 1 at
# the end of the input.
ask() {
  printf '%s%s: ' "$1" "${2:+ [$2]}"
  read -r REPLY || { echo; return 1; }
  [ -n "$REPLY" ] || REPLY=${2:-}
}
# trouble PATH ANSWER: what is wrong with it, or nothing. The chart checks the rest.
trouble() {
  if [ -z "$2" ]; then
    echo "It is needed."
  elif [[ $2 == *[[:cntrl:]]* ]]; then
    echo "It has a character that can't be typed."
  else
    case $1 in
      ui.ingress.host)
        [[ $2 =~ ^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$ ]] || echo "A host name alone, such as factory.example.com."
        ;;
      *.issuerURL | gitea.externalURL)
        [[ $2 =~ ^https://[^[:space:]/]+[^[:space:]]*$ ]] || echo "An address that begins with https://."
        ;;
    esac
  fi
}
# yaml ANSWER: it as a YAML string; yaml_list: the same of a comma-separated list.
yaml() { printf "'%s'" "$(sed "s/'/''/g" <<<"$1")"; }
yaml_list() {
  local item items out=
  IFS=, read -r -a items <<<"$1"
  for item in "${items[@]}"; do
    read -r item <<<"$item"
    [ -z "$item" ] || out="$out${out:+, }$(yaml "$item")"
  done
  printf '[%s]' "$out"
}
# set_value FILE PATH YAML: FILE on stdout with the dotted PATH set, all else in
# it as it was; 3 when it is written in a way this can't add to (a table in
# braces, an anchor, tabs). It adds a line, or fills the one that is empty.
set_value() {
  P=$2 V=$3 awk '
    function blank(l) { return l ~ /^[ ]*(#.*)?$/ }
    function indent(l) { match(l, /^ */); return RLENGTH }
    function pad(n,  s) { while (n-- > 0) s = s " "; return s }
    function refuse() { bad = 1; exit 3 }
    { line[NR] = $0 }
    /\r|^ *\t|^\.\.\./ { refuse() }
    /^---/ { if (NR > 1 && seen) refuse(); next }
    !blank($0) { if (!seen && $0 ~ /^[ ]*[{[]/) refuse(); seen = 1 }
    END {
      if (bad) exit 3
      n = split(ENVIRON["P"], part, ".")
      lo = 1; hi = NR + 1; parent = -1; put = 0; from = 1
      for (d = 1; d <= n; d++) {
        # The entries of this table stand at the indent of its first.
        at = -1; found = 0; last = lo - 1
        for (i = lo; i < hi; i++) {
          if (blank(line[i]) || line[i] ~ /^---/) continue
          if (at < 0) at = indent(line[i])
          last = i
          if (found || indent(line[i]) != at) continue
          text = substr(line[i], at + 1)
          if (text ~ /^- /) refuse()
          key = text
          if (!sub(/:([ ].*)?$/, "", key)) continue
          if (text ~ /^["\047]/) key = substr(key, 2, length(key) - 2)
          if (key == part[d]) found = i
        }
        if (!found) { put = d == 1 ? (NR ? NR : 0) : last; from = d; if (at < 0) at = d == 1 ? 0 : parent + 2; break }
        rest = substr(line[found], at + 1)
        sub(/^("[^"]*"|\047[^\047]*\047|[^:]*):[ ]*/, "", rest)
        note = ""
        if (match(rest, /(^|[ ])#.*$/)) { note = substr(rest, RSTART); rest = substr(rest, 1, RSTART - 1); sub(/^ */, "  ", note) }
        sub(/[ ]+$/, "", rest)
        end = found + 1
        while (end < hi && (blank(line[end]) || indent(line[end]) > at || substr(line[end], at + 1) ~ /^- /)) end++
        inside = 0
        for (i = found + 1; i < end; i++) if (!blank(line[i])) inside = 1
        empty = rest ~ /^(|~|null|\{\}|\[\]|""|\047\047)$/
        if (!empty || (d == n && inside)) refuse()
        head = line[found]
        match(head, /^ *("[^"]*"|\047[^\047]*\047|[^:]*):/)
        head = substr(head, 1, RLENGTH)
        if (d == n) { line[found] = head " " ENVIRON["V"] note; break }
        line[found] = head note
        lo = found + 1; hi = end; parent = at
      }
      if (d <= n && !found)
        for (i = from; i <= n; i++)
          added = added pad(at + 2 * (i - from)) part[i] ":" (i == n ? " " ENVIRON["V"] : "") "\n"
      if (!found && !put) printf "%s", added
      for (i = 1; i <= NR; i++) { print line[i]; if (!found && i == put) printf "%s", added }
    }' "$1"
}
# render FILE...: the names of what the install needs, on stdout; the chart's
# refusal goes in $TMP/refusal.
render() {
  h template "$RELEASE" "$CHART_DIR" -n "$NS" "$@" \
    --show-only templates/profile/install-needs.yaml 2>"$TMP/refusal"
}
# lacking: the values the chart just refused as empty, one a line.
lacking() { sed -n 's/^.*requiredValues: set \([^;]*\);.*$/\1/p' "$TMP/refusal" | tr ',' '\n' | tr -d ' '; }
# ask_for PATH: asks for the value and writes it into $TMP/answers.yaml. ISSUER
# and STORAGE are answers a later question offers again.
ISSUER= STORAGE=
ask_for() {
  local path=$1 prompt=$1 default= list= why value
  case $path in
    ui.ingress.host) prompt="Host name of the UI, such as factory.example.com" ;;
    ui.auth.oidc.issuerURL) prompt="Address of your sign-in provider (the OpenID Connect issuer)" ;;
    ui.auth.oidc.clientID) prompt="The UI's client ID there" ;;
    ui.auth.oidc.actionGroups) list=1 prompt="The provider's groups whose people may act in the UI, with commas between" ;;
    gitea.externalURL) prompt="Address of the Git host, such as https://git.example.com" ;;
    gitea.auth.oidc.issuerURL) default=$ISSUER prompt="Address of the Git host's sign-in provider" ;;
    gitea.auth.oidc.clientID) prompt="The Git host's client ID there" ;;
    gitea.persistence.storageClassName) prompt="StorageClass of the repositories' volume, a network one" ;;
    gitea.projects) list=1 prompt="Your projects, with commas between, such as webshop" ;;
    checkpointStorageClass) default=$STORAGE prompt="StorageClass of the agents' checkpoints" ;;
  esac
  while :; do
    ask "$prompt" "$default" || die "no answer for $path; $FILE was not changed"
    why=$(trouble "$path" "$REPLY")
    if [ -n "$list" ]; then value=$(yaml_list "$REPLY"); else value=$(yaml "$REPLY"); fi
    [ -n "$why" ] || [ "$value" != "[]" ] || why="It is needed."
    [ -n "$why" ] || break
    echo "  $why"
  done
  case $path in
    ui.auth.oidc.issuerURL) ISSUER=$REPLY ;;
    gitea.persistence.storageClassName) STORAGE=$REPLY ;;
  esac
  set_value "$TMP/answers.yaml" "$path" "$value" >"$TMP/next.yaml" ||
    die "can't add $path to $FILE as it is written: put it in by hand; the file was not changed"
  mv "$TMP/next.yaml" "$TMP/answers.yaml"
}
# complete FILE...: asks for what the files lack and writes the last of them, once
# the chart takes the whole.
complete() {
  local paths path new= args
  paths=$(lacking)
  [ ! -e "$FILE" ] || { [ -f "$FILE" ] && [ -w "$FILE" ]; } || die "can't write $FILE, which lacks: $(echo $paths)"
  if [ -e "$FILE" ]; then
    cat "$FILE" >"$TMP/answers.yaml"
    # A last line without its end would run into the next.
    [ -z "$(tail -c 1 "$FILE")" ] || echo >>"$TMP/answers.yaml"
  else
    new=1
    cat >"$TMP/answers.yaml" <<'EOF'
# This install's values, over deploy/dedicated/values.yaml. Keep it in Git: it
# holds no Secret's data. deploy/dedicated/customer.example.yaml has more to set:
# certificates, the IngressClass, the sign-in's scopes, the Git host's teams.
EOF
  fi
  say "$FILE lacks values that every install needs. Your answers go into it; none is a password or a key."
  # On its own descriptor, so that the questions keep stdin.
  while read -r path <&3; do ask_for "$path"; done 3<<<"$paths"
  args=("${VALUES[@]}")
  args[${#args[@]} - 1]=$TMP/answers.yaml
  needs=$(render "${args[@]}") || {
    cat "$TMP/refusal" >&2
    die "the chart refuses these values; $FILE and the cluster were not changed"
  }
  # Written in place: its mode, and a link to it, stay.
  cat "$TMP/answers.yaml" >"$FILE"
  echo
  echo "Wrote $FILE. Keep it in Git: the next run and every upgrade read it."
  [ -z "$new" ] || echo "Not asked: certificates, the IngressClass, the sign-in's scopes and the Git host's teams (deploy/dedicated/customer.example.yaml)."
}

# --- 1. The render, and the cluster -----------------------------------------

say "The chart $CHART_VERSION with the profile and ${CUSTOMERS[*]}"
# The whole chart renders, offline; it refuses a required value left empty,
# naming each, before anything touches the cluster. The template
# install-needs lists what the install needs made before it.
if [ ! -e "$FILE" ]; then
  # A new file: the chart says what the others lack.
  NONE=$TMP/none.yaml
  : >"$NONE"
  FIRST=("${VALUES[@]}")
  FIRST[${#FIRST[@]} - 1]=$NONE
else
  FIRST=("${VALUES[@]}")
fi
needs=$(render "${FIRST[@]}") || {
  if [ -n "$ASK" ] && [ -n "$(lacking)" ]; then
    complete
  else
    cat "$TMP/refusal" >&2
    [ -z "$(lacking)" ] || echo "On a terminal, this script asks for them and writes them into $FILE." >&2
    die "the chart refuses these values; nothing was changed"
  fi
}
[ -e "$FILE" ] || die "can't read $FILE, and nothing is missing without it"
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
# asked PATH: whether PATH names a sign-in client's Secret this script can make:
# one key, client-secret, unless a file of yours names another.
asked() {
  case $1 in ui.auth.oidc.existingSecret | gitea.auth.oidc.existingSecret) ;; *) return 1 ;; esac
  [ -n "$ASK" ] && ! grep -q existingSecretKey "${CUSTOMERS[@]}"
}
missing= make=
while read -r ref path; do
  [ -n "$ref" ] || continue
  # By name alone: -o name answers whether it exists, and no value leaves
  # the cluster.
  if [ -n "$DRY" ]; then
    printf '+ %s -n %s get secret %s -o name\n' "${KUBECTL[*]}" "${ref%%/*}" "${ref#*/}"
  elif k -n "${ref%%/*}" get secret "${ref#*/}" -o name >/dev/null 2>&1; then
    echo "$ref is there ($path)."
  elif asked "$path"; then
    make="$make$ref $path
"
  else
    missing="$missing
  $ref, named by $path"
  fi
done <<<"$SECRETS"
if [ -n "$missing" ]; then
  die "make these Secrets before the install (docs/getting-started/dedicated.md, The install), then run this again:$missing"
fi
while read -r ref path <&3; do
  [ -n "$ref" ] || continue
  case $path in ui.*) whose="The UI's" ;; *) whose="The Git host's" ;; esac
  printf '%s client secret at your sign-in provider, for Secret %s (not shown): ' "$whose" "$ref"
  IFS= read -rs value || value=
  echo
  [ -n "$value" ] || die "no answer: make Secret $ref, named by $path, or run this again"
  # printf is the shell's own, so the value is in no program's arguments.
  printf '%s' "$value" | k -n "${ref%%/*}" create secret generic "${ref#*/}" --from-file=client-secret=/dev/stdin ||
    die "Secret $ref was not made"
  value=
done 3<<<"$make"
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

# --- 8. Where to open it ----------------------------------------------------

case $(ui_actions || true) in
  oidc) echo "Open the UI: $(sed -n 1p <<<"$URLS")" ;;
  account) sign_in_link ;;
esac
