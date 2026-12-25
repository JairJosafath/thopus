#!/usr/bin/env bash
# title: Your own factory, read only
# minutes: 20
# needs: a kubeconfig context of the cluster your factory runs on, that may read it
# needs: Go, jq, and gh signed in (report)
# check: report | #367 #66 | The first report of the factory's own numbers | the report or hack/publish-results.sh is wrong
# check: public-host | #363 | Its Git host opens on another machine, and its images run on more than one node | gitea.externalURL, docs/operate/gitea.md or the UI's links are wrong
#
# It only reads the cluster, and names its context in every call. It makes
# nothing there; report writes docs/results in this checkout.

preflight() {
  tool kubectl "install kubectl"
  tool jq "install jq"
  setting FACTORY_CONTEXT "The kubeconfig context of your factory ($(kubectl config get-contexts -o name 2>/dev/null | tr '\n' ' '))"
  [ -n "$FACTORY_CONTEXT" ] || return 0
  # Your cluster's and projects' names stay out of the evidence, which is public.
  hide "$FACTORY_CONTEXT"
  if [ "$(read_only auth can-i list tasks.factory.thopus.io --all-namespaces 2>/dev/null)" = yes ]; then
    have "context $FACTORY_CONTEXT, which may list the Tasks"
  else
    missing "FACTORY_CONTEXT" "context $FACTORY_CONTEXT may not list the Tasks, or runs no thopus"
    return 0
  fi
  wanted report || return 0
  tool go "install Go"
  tool gh "install gh and sign in: gh auth login"
  setting FACTORY_TAG "The release the report is for, such as v0.34.0"
  echo "  its projects, and their Tasks:"
  read_only get tasks.factory.thopus.io -A -o json | jq -r '.items[].metadata.namespace' | sort | uniq -c | sed 's/^/  /'
  setting FACTORY_PROJECTS "The projects that count, with commas; only yours"
  hide "$(printf '%s' "$FACTORY_PROJECTS" | tr ',' '\n')"
  [ -x "$PUBLISH" ] || without "hack/publish-results.sh" "this checkout has none yet (#66): report will be skipped"
}
versions() { echo "cluster: Kubernetes $(read_only version -o json | jq -r .serverVersion.gitVersion)"; }

PUBLISH=${PUBLISH:-$ROOT/hack/publish-results.sh}
# read_only ARG...: kubectl on the factory's context. Only get, auth and version are ever asked.
read_only() {
  case $1 in get | auth | version) kubectl --context "$FACTORY_CONTEXT" --request-timeout=60s "$@" ;; *) return 1 ;; esac
}

check_report() {
  [ -x "$PUBLISH" ] || skip "this checkout has no hack/publish-results.sh yet: merge #66's pull request first"
  # The script reads the current context. A file that holds only that name goes
  # first, so your kubeconfig keeps its own.
  jq -n --arg c "$FACTORY_CONTEXT" '{apiVersion: "v1", kind: "Config", "current-context": $c}' >"$STATE/context"
  # shellcheck disable=SC2317,SC2329
  publish() { KUBECONFIG=$STATE/context:${KUBECONFIG:-$HOME/.kube/config} "$PUBLISH" "$FACTORY_TAG" --projects "$FACTORY_PROJECTS"; }
  succeeds "the report of $FACTORY_TAG is made" publish
  [ "$FAILED" = 0 ] || return 0
  eyes "Read the report: compare a few of its numbers with what you know" "docs/results/$FACTORY_TAG.md" \
    "numbers you believe, and no name of a project or repository"
  note "The commands above open its pull request: that is #367. This sitting's evidence is another one."
}

check_public_host() {
  local host url nodes
  read_only get units.factory.thopus.io -A -o json >"$STATE/units.json"
  # The first repository on a host that is no address of the cluster or this network.
  url=$(jq -r '[.items[].status.repositoryURL // empty | select(test(
    "^https?://(localhost|127\\.|10\\.|192\\.168\\.|172\\.(1[6-9]|2[0-9]|3[01])\\.|[^/.:]+[:/]|[^/]*\\.(svc|local|internal)([.:/]|$))") | not)][0] // empty' "$STATE/units.json")
  [ -n "$url" ] || skip "no Unit's repository is on a public host: set gitea.externalURL (docs/operate/gitea.md), or use an outside Git host"
  host=$(printf '%s' "$url" | sed 's|^[a-z]*://||; s|[/:].*||')
  hide "$url"
  hide "$host"
  # To the terminal alone, where nothing is redacted.
  printf '\n   The address: %s\n' "$url" >&4
  eyes "On another machine, such as a phone on mobile data, open the repository's link from the Unit's page in the UI" \
    "the address above" "the repository, or its sign-in page, with no certificate warning"
  nodes=$(read_only get pods -A -o json | jq -r --arg h "$host" '[.items[]
    | select(any(.status.containerStatuses[]?; .ready and (.image | startswith($h + "/") or startswith($h + ":")))) | .spec.nodeName] | unique | length')
  [ "$FAILED" = 0 ] || return 0
  # Half a check is no pass.
  case $nodes in
    0) skip "the address opens, but no pod runs an image from this host: deploy a release, then run this again" ;;
    1) skip "the address opens, but its images run on one node alone: run this again once a second node has one" ;;
    *) pass "images from this host run on $nodes nodes" ;;
  esac
}
