#!/usr/bin/env bash
# Tests for hack/verify-signatures.sh (#51), against a fake cosign that passes
# what $T/signed lists ("verify REF" or "verify-attestation REF") and checks
# the identity it is asked for: Release on the tag, in the repository.
# Run: hack/verify-signatures_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
VERIFY=$HERE/verify-signatures.sh
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }

mkdir -p "$T/bin"
cat >"$T/bin/cosign" <<'COSIGN'
#!/usr/bin/env bash
cmd=$1; shift
identity= issuer= type= ref=
while [ $# -gt 0 ]; do
  case $1 in
    --certificate-identity) identity=$2; shift 2 ;;
    --certificate-oidc-issuer) issuer=$2; shift 2 ;;
    --type) type=$2; shift 2 ;;
    *) ref=$1; shift ;;
  esac
done
[ "$identity" = "https://github.com/o/r/.github/workflows/release.yml@refs/tags/v1.2.3" ] || exit 1
[ "$issuer" = https://token.actions.githubusercontent.com ] || exit 1
[ "$cmd" != verify-attestation ] || [ "$type" = spdxjson ] || exit 1
grep -qxF "$cmd $ref" "$T/signed" || exit 1
[ "$cmd" = verify-attestation ] || exit 0
# One attestation per line, as cosign prints them: the SBOM of each platform
# $T/platforms lists for the image.
name=${ref##*/}; name=${name%:*}
for p in $(sed -n "s/^$name //p" "$T/platforms"); do
  jq -cn --arg n "${ref%:*}-$p" '{payload: ({predicate: {name: $n}} | tojson | @base64)}'
done
COSIGN
chmod +x "$T/bin/cosign"
export T

printf '%s\n' "operator linux-amd64 linux-arm64" "ui linux-amd64" >"$T/platforms"

# run ARG...: the script's output in $out, its exit code in $rc.
run() { out=$(env GITHUB_REPOSITORY=o/r IMAGES="operator ui" AMD64_ONLY=ui PATH="$T/bin:$PATH" "$VERIFY" "$@" 2>&1); rc=$?; }

printf '%s\n' "verify ghcr.io/o/r/operator:1.2.3" "verify-attestation ghcr.io/o/r/operator:1.2.3" \
  "verify ghcr.io/o/r/ui:1.2.3" "verify-attestation ghcr.io/o/r/ui:1.2.3" \
  "verify ghcr.io/o/r/charts/thopus:1.2.3" >"$T/signed"
run v1.2.3
check "a signed release passes" "$rc" 0
check "it says so" "$(grep -c 'v1.2.3: every image and the chart are signed by https://github.com/o/r/.github/workflows/release.yml@refs/tags/v1.2.3' <<<"$out")" 1

grep -v 'verify ghcr.io/o/r/ui:' "$T/signed" >"$T/s" && mv "$T/s" "$T/signed"
run v1.2.3
check "an unsigned image fails" "$rc" 1
check "it names the image" "$(grep -c '^ghcr.io/o/r/ui:1.2.3: no signature by' <<<"$out")" 1
check "the image's SBOM still passes" "$(grep -c 'ui:1.2.3: no SPDX SBOM' <<<"$out")" 0

printf '%s\n' "verify ghcr.io/o/r/operator:1.2.3" "verify ghcr.io/o/r/ui:1.2.3" "verify-attestation ghcr.io/o/r/ui:1.2.3" >"$T/signed"
run v1.2.3
check "an image without its SBOM and an unsigned chart fail" "$rc" 1
check "it names the image without its SBOM" "$(grep -c '^ghcr.io/o/r/operator:1.2.3: no SPDX SBOM attestation by' <<<"$out")" 1
check "it names the chart" "$(grep -c '^ghcr.io/o/r/charts/thopus:1.2.3: no signature by' <<<"$out")" 1

# #780: an image's index carries an SBOM for each platform it is for.
printf '%s\n' "verify ghcr.io/o/r/operator:1.2.3" "verify-attestation ghcr.io/o/r/operator:1.2.3" \
  "verify ghcr.io/o/r/ui:1.2.3" "verify-attestation ghcr.io/o/r/ui:1.2.3" \
  "verify ghcr.io/o/r/charts/thopus:1.2.3" >"$T/signed"
printf '%s\n' "operator linux-amd64" "ui linux-amd64" >"$T/platforms"
run v1.2.3
check "#780: an image without its arm64 SBOM fails" "$rc" 1
check "it names the image and the platform, and no image for amd64 alone" \
  "$(grep 'no SPDX SBOM' <<<"$out" | cut -d' ' -f1-8)" "ghcr.io/o/r/operator:1.2.3: no SPDX SBOM of its linux-arm64 image"

# Another tag's signature is not this tag's: the identity names the tag.
run v1.2.4
check "another tag's identity fails" "$rc" 1

run main
check "a branch is no release tag" "$rc" 2

# The images it checks by default are the ones Release pushes.
want=$(sed -n 's/^  IMAGES: //p' "$HERE/../.github/workflows/release.yml")
got=$(sed -n 's/^IMAGES=\${IMAGES:-\(.*\)}$/\1/p' "$VERIFY")
check "it checks every image release.yml pushes" "$got" "$want"
want=$(sed -n 's/^  AMD64_ONLY: //p' "$HERE/../.github/workflows/release.yml")
got=$(sed -n 's/^AMD64_ONLY=\${AMD64_ONLY:-\(.*\)}$/\1/p' "$VERIFY")
check "#780: and an arm64 SBOM of each that has an arm64 image" "$got" "$want"

check "#685: it runs under bash 3.2: no associative array, mapfile or case conversion" \
  "$(grep -c 'declare -A\|mapfile\|readarray\|\${[a-zA-Z_]*,,}\|\${[a-zA-Z_]*^^}' "$VERIFY")" 0

exit $fail
