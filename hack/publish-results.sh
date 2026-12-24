#!/usr/bin/env bash
# Makes a release's report of the factory's own numbers (#66, #367): the one
# command a person runs, on a machine whose kubectl reaches the factory's
# cluster, before the release is cut. It reads the cluster and changes nothing
# there, writes the report and what quotes it into this checkout, shows them,
# and prints the commands that open the pull request. It pushes nothing.
#
#   hack/publish-results.sh vX.Y.Z [--projects a,b] [--from TIME|first] [--names]
#
#   --projects  the projects that count, by namespace. Without it, a cluster
#               with one project counts that one, and any other gets a list to
#               choose from
#   --from      when the period begins, RFC 3339, or "first" for the first Task.
#               Without it, the end of the release before's report, or when that
#               release was published
#   --names     name the projects, repositories, Tasks, Agents, Scorers and
#               models, so that a reader can check the numbers against the pull
#               requests. Only when every project that counts is public: without
#               it the report names nothing
#
# The period ends now, or when the release was published if it was already. A
# report with nothing in it, or with numbers that can't be true, is refused with
# the reason, and nothing is written. hack/results/publish_test.go runs this
# script on the report's fixture.
#
#   REPO   owner/name of the releases (default JairJosafath/thopus)
#   ROOT   the checkout to write into (default the script's)
set -euo pipefail

# Whole before it runs, and plain bash 3.2, which macOS has.
main() {
  local tag='' projects='' from='' names='' to='' prev released
  while [ $# -gt 0 ]; do
    case $1 in
    --projects) projects=${2:?--projects needs a list of namespaces}; shift 2 ;;
    --from) from=${2:?--from needs a time, or first}; shift 2 ;;
    --names) names=1; shift ;;
    v*) [ -z "$tag" ] || usage; tag=$1; shift ;;
    *) usage ;;
    esac
  done
  [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || usage

  REPO=${REPO:-JairJosafath/thopus}
  export REPO
  cd "$(dirname "$0")/.."
  local root=${ROOT:-$PWD} tool
  for tool in kubectl gh go git jq; do
    command -v "$tool" >/dev/null || die "$tool isn't installed"
  done

  WORK=$(mktemp -d)
  trap 'rm -rf "$WORK"' EXIT

  # The cluster first: without one there is nothing else to say.
  local context
  context=$(kubectl config current-context 2>/dev/null) || die "kubectl has no current context: choose the factory's cluster"
  if ! kubectl --request-timeout=20s get customresourcedefinition tasks.factory.thopus.io -o name >"$WORK/crd" 2>"$WORK/err"; then
    ! grep -q NotFound "$WORK/err" || die "the cluster of context $context runs no thopus"
    die "kubectl can't read the cluster of context $context: $(cat "$WORK/err")"
  fi
  say "Reading the cluster of context $context. Nothing there changes."
  choose_projects "$tag"

  # The period: from the release before's report, or that release, on.
  gh api "repos/$REPO/releases" --paginate >"$WORK/releases" || die "can't list the releases of $REPO"
  released=$(published "$tag") || die "can't read the releases of $REPO"
  to=$released
  if [ -z "$from" ]; then
    prev=$(hack/previous-release.sh "$tag") || die "can't tell which release was before $tag"
    if [ -z "$prev" ]; then
      from=first
    elif [ -f "$root/docs/results/$prev.json" ]; then
      from=$(jq -r .to "$root/docs/results/$prev.json")
    else
      from=$(published "$prev")
    fi
  fi

  # Made aside, with the reports there are for the comparison, and moved into
  # the checkout only once it is one to publish.
  mkdir "$WORK/results"
  if [ -d "$root/docs/results" ]; then
    find "$root/docs/results" -maxdepth 1 -name '*.json' ! -name "$tag.json" -exec cp {} "$WORK/results/" \;
  fi
  set -- report --name "$tag" --dir "$WORK/results" --namespace "$projects"
  [ "$from" = first ] || set -- "$@" --from "$from"
  [ -z "$to" ] || set -- "$@" --to "$to"
  [ -z "$names" ] || set -- "$@" --names
  go run ./cmd/thopus-session "$@" >"$WORK/said" || die "no report was made"
  if ! go run ./hack/results -vet "$WORK/results/$tag.json" 2>"$WORK/err"; then
    sed '/^exit status/d' "$WORK/err" >&2
    say "Nothing was written. It counted $projects from ${from/#first/the first Task} to ${to:-now}." \
      "For a longer period, add --from first, or --from with a time." >&2
    exit 1
  fi

  mkdir -p "$root/docs/results"
  cp "$WORK/results/$tag.json" "$WORK/results/$tag.md" "$root/docs/results/"
  go run ./hack/results -root "$root" >/dev/null || die "the report is in docs/results, and what quotes it isn't written"

  cat "$root/docs/results/$tag.md"
  echo
  say "---" "README says:" ""
  sed -n '/^<!-- numbers:/,/^<!-- \/numbers/p' "$root/README.md" | sed '1d;$d'
  if [ -n "$names" ]; then
    say "The report names these projects, with their repositories, Tasks, Agents and Scorers: $projects."
  else
    say "The report names no project, repository, Task, Agent or Scorer. --names does."
  fi
  local title="docs: the factory's numbers for $tag" files="docs/results/$tag.json docs/results/$tag.md README.md docs/site/numbers.yaml"
  cat <<EOF

Read it all: it is public once pushed. Then open the pull request with

  git switch -c docs/results-$tag
  git add $files
  git commit -s -m "$title" -- $files
  git push -u origin docs/results-$tag
  gh pr create --repo $REPO --base main --title "$title" --body "Made with hack/publish-results.sh $tag (#66)."

EOF
  if [ -n "$released" ]; then
    say "$tag is out already, so its notes don't link the report. Once this is merged, add the link with" \
      "gh release edit $tag --repo $REPO --notes-file FILE:" \
      "  https://github.com/$REPO/blob/main/docs/results/$tag.md"
  else
    say "Merge it before hack/release.sh cuts $tag: the release's notes link the report only when the tag has it."
  fi
}

usage() {
  echo "usage: hack/publish-results.sh vX.Y.Z [--projects a,b] [--from TIME|first] [--names]" >&2
  exit 2
}
say() { printf '%s\n' "$@"; }
die() {
  echo "publish-results: $*" >&2
  exit 1
}

# published TAG: when TAG's release was published, empty when it wasn't.
published() {
  jq -rs --arg tag "$1" '[.[][] | select(.tag_name == $tag and ((.draft or .prerelease) | not)) | .published_at][0] // empty' "$WORK/releases"
}

# choose_projects TAG: checks that every one of $projects has Tasks, or sets it
# to the cluster's one project. What it lists stays on this machine.
choose_projects() {
  local name count
  if [ -n "$projects" ]; then
    for name in ${projects//,/ }; do
      count=$(tasks -n "$name") || exit 1
      [ -n "$count" ] || die "project $name has no Task on this cluster"
    done
    return
  fi
  tasks -A | sort | uniq -c >"$WORK/projects"
  count=$(wc -l <"$WORK/projects" | tr -d ' ')
  [ "$count" != 0 ] || die "the cluster holds no Task to count"
  if [ "$count" = 1 ]; then
    projects=$(awk '{ print $2 }' "$WORK/projects")
    return
  fi
  {
    say "Choose the projects that count. The cluster has these, with their Tasks:" ""
    awk '{ printf "  %-40s %s\n", $2, $1 }' "$WORK/projects"
    say "" "  hack/publish-results.sh $1 --projects $(awk '{ print $2 }' "$WORK/projects" | paste -sd, -)" ""
    say "Leave out what isn't yours to count. Nothing was written."
  } >&2
  exit 1
}
# tasks ARG...: the namespace of each Task kubectl lists with ARG.
tasks() {
  kubectl --request-timeout=60s get tasks.factory.thopus.io "$@" \
    -o 'jsonpath={range .items[*]}{.metadata.namespace}{"\n"}{end}' || die "can't list the Tasks"
}

main "$@"
