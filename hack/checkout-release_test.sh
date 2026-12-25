#!/usr/bin/env bash
# Tests hack/checkout-release.sh on faked docker, kind, helm and gh: nothing is
# built and no cluster is there. Run: hack/checkout-release_test.sh
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(dirname "$HERE")
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2], want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }

mkdir -p "$T/bin" "$T/repo/hack" "$T/repo/test/compat" "$T/dir/tls"
export T
cat >"$T/bin/docker" <<'SH'
#!/usr/bin/env bash
echo "docker $*" >>"$T/calls"
case "$*" in
  "network inspect kind") cat "$T/network" ;;
  *config.toml) cat "$T/config.toml" ;;
  "exec -i "*) echo "-- $*" >>"$T/written"; cat >>"$T/written" ;;
  "images -q "*) printf 'one\none\ntwo\n' ;;
esac
SH
printf '#!/usr/bin/env bash\necho "helm $*" >>"$T/calls"\n' >"$T/bin/helm"
printf '#!/usr/bin/env bash\ncat "$T/nodes"\n' >"$T/bin/kind"
printf '#!/usr/bin/env bash\ncat "$T/releases"\n' >"$T/bin/gh"
chmod +x "$T/bin/"*
run() { : >"$T/calls"; : >"$T/written"; out=$(PATH=$T/bin:$PATH "$@" 2>&1); code=$?; }

run "$HERE/checkout-release.sh" nothing
check "an unknown command exits 2" "$code" 2
holds "and says which there are" "$out" "kind-patch"

# --- the version
cp "$HERE/checkout-release.sh" "$HERE/previous-release.sh" "$T/repo/hack/"
releases() { jq -n '[$ARGS.positional[] | {tag_name: ., draft: false, prerelease: false}]' --args "$@" >"$T/releases"; }
releases v0.9.4 v0.10.2 v0.10.1
printf '# breaks\nv0.10.0  why\n' >"$T/repo/test/compat/breaks.txt"
run "$T/repo/hack/checkout-release.sh" version
check "the next patch after the newest release" "$out" v0.10.3
echo 'v0.11.0  why' >>"$T/repo/test/compat/breaks.txt"
run "$T/repo/hack/checkout-release.sh" version
check "or the break that waits for its release" "$out" v0.11.0
releases
run "$T/repo/hack/checkout-release.sh" version
check "no release at all fails" "$code" 1

# --- the images are Release's own, but for the test environments'
export VERSION=0.40.1
run "$HERE/checkout-release.sh" publish
check "publish passes" "$code" 0
holds "it pushes the chart" "$(cat "$T/calls")" "oci://localhost:5001/jairjosafath/thopus/charts"
released=$(sed -n 's/^  IMAGES: //p' "$REPO/.github/workflows/release.yml" | tr ' ' '\n' | grep -v '^env-' | sort)
check "it pushes each image a release has" "$(sed -n 's|^docker push .*/thopus/\(.*\):0.40.1$|\1|p' "$T/calls" | sort)" "$released"
# Built as release.yml does: the same Dockerfile and context for each.
for i in $released; do
  case $i in
    agent-*) want='-f hack/agent/Dockerfile .' ;;
    gitea-runner-base | gitea-runner-go) want='-f hack/runner/Dockerfile .' ;;
    base | go) want=hack/toolchain-$i ;;
    operator) want=. ;;
    *) want=$(sed -n "s|^ *docker build -t \"\$REGISTRY/$i:\$tag\" .*\(-f .*\)\$|\1|p" "$REPO/.github/workflows/release.yml") ;;
  esac
  got=$(grep "^docker build -t [^ ]*/$i:0.40.1 " "$T/calls")
  check "$i is built from $want" "${got%"$want"}$want" "$got"
done
holds "the built images go, each once" "$(cat "$T/calls")" "docker rmi -f one two"

# --- the nodes
head -c 9 /dev/urandom | base64 >"$T/dir/tls/cert.pem"
echo '[{"Containers": {"a": {"Name": "x-worker"}}}]' >"$T/network"
printf 'x-control-plane\nx-worker\n' >"$T/nodes"
echo '  config_path = ""' >"$T/config.toml"
run "$HERE/checkout-release.sh" mirror "$T/dir" x
check "a cluster made without kind-patch fails" "$code" 1
"$HERE/checkout-release.sh" kind-patch >"$T/config.toml"
run "$HERE/checkout-release.sh" mirror "$T/dir" x
check "one made with it passes" "$code" 0
holds "the registry joins Kind's network" "$(cat "$T/calls")" "docker network connect kind checkout-release"
check "every node asks the checkout's registry" "$(grep -cF '[host."https://checkout-release:5000"]' "$T/written")" 2
check "and then ghcr.io" "$(grep -cF 'server = "https://ghcr.io"' "$T/written")" 2
echo '[{"Containers": {"a": {"Name": "checkout-release"}}}]' >"$T/network"
run "$HERE/checkout-release.sh" mirror "$T/dir" x
check "a second cluster passes" "$code" 0
check "with the registry on the network already" "$(grep -c 'network connect' "$T/calls")" 0
: >"$T/nodes"
run "$HERE/checkout-release.sh" mirror "$T/dir" x
check "no such cluster fails" "$code" 1

exit $fail
