#!/usr/bin/env bash
# hack/drop-kind.sh KIND [NAME]
#   Reads a YAML stream, such as `kubectl kustomize`'s output, on stdin and
#   writes it to stdout without the documents of kind KIND (named NAME, when
#   given). Verify Release applies config/samples with it, without the
#   webshop sample's GitProvider gitea, over the one the chart made (#477).
#   Plain awk, so it needs neither yq nor a cluster.
set -euo pipefail
if [ $# -lt 1 ] || [ $# -gt 2 ]; then
  echo "usage: $0 KIND [NAME] <yaml >yaml" >&2
  exit 2
fi
awk -v kind="$1" -v name="${2:-}" '
  function flush() {
    if (doc != "" && !(dkind == kind && (name == "" || dname == name))) printf "%s", doc
    doc = ""; dkind = ""; dname = ""; meta = 0
  }
  /^---[ \t]*$/ { flush(); doc = $0 "\n"; next }
  {
    doc = doc $0 "\n"
    if ($0 ~ /^kind:[ \t]/) { dkind = $2 }
    if ($0 ~ /^metadata:/) { meta = 1; next }
    if ($0 ~ /^[^ \t#]/) { meta = 0 }
    if (meta && $0 ~ /^  name:[ \t]/) { dname = $2; meta = 0 }
  }
  END { flush() }
'
