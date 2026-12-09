#!/usr/bin/env bash
# hack/unit-contents.sh <unit.json
#   Reads a Unit as `kubectl get unit NAME -o json` prints it on stdin and
#   writes the Gitea API path that lists the Unit's code: its repository from
#   status.repositoryURL and its folder from spec.place.path, such as
#   repos/webshop/webshop-core/contents/orders-api for a Unit in a shared
#   repository, or repos/webshop/orders-cli/contents for one at a
#   repository's root. Verify Release lists orders-api's scaffold with it:
#   the webshop sample's Python Units share webshop-core since #500, and the
#   check that read repos/webshop/orders-api found no such repository (#538).
#   Exits 1, saying why, when stdin holds no Unit or the Unit has no
#   repository yet.
set -euo pipefail
if [ $# -ne 0 ]; then
  echo "usage: $0 <unit.json" >&2
  exit 2
fi
if ! out=$(jq -r '
  (.status.repositoryURL // "") as $url
  | if $url == "" then
      error("Unit \(.metadata.name // "?") has no status.repositoryURL yet")
    else
      ($url | sub("/+$"; "") | sub("\\.git$"; "") | split("/")) as $parts
      | ($parts | length) as $n
      | if $n < 5 then error("status.repositoryURL \($url) names no owner/repository") else . end
      | ((.spec.place.path // "") | sub("^/+"; "") | sub("/+$"; "")) as $path
      | "repos/\($parts[$n - 2])/\($parts[$n - 1])/contents"
        + (if $path == "" then "" else "/\($path)" end)
    end
' 2>&1); then
  echo "unit-contents.sh: ${out#jq: error*: }" >&2
  exit 1
fi
if [ -z "$out" ]; then
  echo "unit-contents.sh: no Unit on stdin" >&2
  exit 1
fi
echo "$out"
