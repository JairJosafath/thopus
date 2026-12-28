#!/usr/bin/env bash
# Checks that .custom-gcl.yml pins golangci-lint and each plugin built into it to
# one version (#886): vX.Y.Z, a Go pseudo-version included. A name that moves
# (latest, a branch, v0.11) would bring a new linter into CI and onto a device
# that no change shows, and can turn main red. A plugin without a version, such
# as one from a path, fails too. Prints each one that isn't pinned and exits 1.
# hack/check-linter-plugins_test.sh runs it in make check.
#
#   hack/check-linter-plugins.sh [FILE]   (default .custom-gcl.yml)
set -euo pipefail

FILE=${1:-$(cd "$(dirname "$0")/.." && pwd)/.custom-gcl.yml}
# What is pinned, "NAME<TAB>VERSION" per line: golangci-lint itself, by the
# version at the top level, and each item of plugins, by its module.
pins=$(awk '
  function value(s) { sub(/^[^:]*:[[:space:]]*/, "", s); sub(/[[:space:]]+#.*$/, "", s); gsub(/^["\x27]|["\x27]$/, "", s); return s }
  function flush() { if (item) print name "\t" version; item = 0; name = "a plugin without a module"; version = "" }
  BEGIN { name = "a plugin without a module" }
  /^[[:space:]]*(#|$)/ { next }
  /^[^ -]/ { flush(); if ($0 ~ /^version:/) top = value($0); next }
  /^ *- / { flush(); item = 1; sub(/- /, "  ") }
  /^ +module:/ { name = value($0) }
  /^ +version:/ { version = value($0) }
  END { flush(); print "golangci-lint\t" top }
' "$FILE")
fail=0
while IFS=$'\t' read -r name version; do
  if ! [[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$ ]]; then
    echo "$FILE: $name is not pinned to a version vX.Y.Z (${version:-none})" >&2
    fail=1
  fi
done <<<"$pins"
exit "$fail"
