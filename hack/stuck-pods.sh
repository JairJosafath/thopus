#!/usr/bin/env bash
# hack/stuck-pods.sh PODS_JSON
#   Reads `kubectl get pods -o json` of a project's namespace and prints one
#   line per container of its CI runner and agent sandbox pods that can't go
#   on: "POD CONTAINER REASON", for a container or init container waiting on
#   an image it can't pull, one that crash-loops or can't be made, or one
#   OOMKilled, now or the time before. Exit 1 when it prints any, else 0.
#   Verify Release's Problem step polls it, so a Task stuck behind such a pod
#   fails the step in minutes, not at the job's hour (#477).
#
#   Two causes it names, both seen on v0.32.0 (#477):
#   - an image no node can pull, such as thopus/gitea-runner-go:dev, the
#     dev Kind's, which config/samples' GitProvider gitea named over the
#     chart's;
#   - the go-cache init container OOMKilled: an operator before #470 runs it
#     under 128Mi, and it seeds about 3 GB (#466).
set -euo pipefail
if [ $# -ne 1 ]; then
  echo "usage: $0 PODS_JSON" >&2
  exit 2
fi
out=$(jq -r '
  def stuck: ["ErrImagePull", "ImagePullBackOff", "InvalidImageName", "CrashLoopBackOff",
              "CreateContainerConfigError", "CreateContainerError", "RunContainerError"];
  .items[]
  | select((.metadata.labels // {}) as $l
      | $l["factory.thopus.io/ci-runner"] != null or $l["factory.thopus.io/agent-sandbox"] != null)
  | .metadata.name as $pod
  | ((.status.initContainerStatuses // []) + (.status.containerStatuses // []))[]
  | . as $c
  | ( (.state.waiting.reason // "") as $w | select($w as $r | stuck | index($r)) | "\($pod) \($c.name) \($w) \($c.image)" ),
    ( select(.state.terminated.reason == "OOMKilled" or .lastState.terminated.reason == "OOMKilled")
      | "\($pod) \($c.name) OOMKilled" )
' "$1")
[ -z "$out" ] && exit 0
echo "$out"
if grep -q ' go-cache OOMKilled$' <<<"$out"; then
  echo "The go-cache init container was OOMKilled: an operator before #470 runs it under 128Mi while it seeds" \
    "about 3 GB of Go cache (#466). The go-release pool's jobs can't run until a release has #470."
fi
if grep -q ' \(ErrImagePull\|ImagePullBackOff\) ' <<<"$out"; then
  echo "A pod can't pull its image. A CI runner pod's image is its GitProvider's spec.ci.giteaActions.runners[].image:" \
    "the chart's are ghcr.io/jairjosafath/thopus/gitea-runner-*, config/samples' the dev Kind's thopus/gitea-runner-*:dev (#477)."
fi
exit 1
