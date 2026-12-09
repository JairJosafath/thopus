#!/usr/bin/env bash
# hack/unit-release.sh TAG <unit.json
#   Reads a Unit as `kubectl get unit NAME -o json` prints it on stdin and
#   writes the Gitea API path of the release of its TAG, as its Crew's
#   status.lastRelease.tag names it (v0.1.0): the repository from
#   status.repositoryURL, and the tag on the host, which for a Unit in a
#   folder of a shared repository is <folder>/TAG, escaped, such as
#   repos/webshop/stand-in-demo/releases/tags/stand-in-demo%2Fv0.1.0. Since
#   #500 a Problem's Units are in folders, and Verify Release's Problem
#   without a token read repos/webshop/<unit>/releases/tags/v0.1.0, a release
#   that is not there (#538). Exits 1, saying why, when stdin holds no Unit or
#   the Unit has no repository yet.
set -euo pipefail
if [ $# -ne 1 ] || [ -z "$1" ]; then
  echo "usage: $0 TAG <unit.json" >&2
  exit 2
fi
if ! out=$(jq -r --arg tag "$1" '
  (.status.repositoryURL // "") as $url
  | if $url == "" then
      error("Unit \(.metadata.name // "?") has no status.repositoryURL yet")
    else
      ($url | sub("/+$"; "") | sub("\\.git$"; "") | split("/")) as $parts
      | ($parts | length) as $n
      | if $n < 5 then error("status.repositoryURL \($url) names no owner/repository") else . end
      | ((.spec.place.path // "") | sub("^/+"; "") | sub("/+$"; "")) as $path
      | "repos/\($parts[$n - 2])/\($parts[$n - 1])/releases/tags/"
        + ((if $path == "" then "" else "\($path)/" end) + $tag | @uri)
    end
' 2>&1); then
  echo "unit-release.sh: ${out#jq: error*: }" >&2
  exit 1
fi
if [ -z "$out" ]; then
  echo "unit-release.sh: no Unit on stdin" >&2
  exit 1
fi
echo "$out"
