#!/usr/bin/env bash
# Tests the sitting factory on a faked kubectl: it reads one named context and
# changes nothing. Run: hack/manual/factory_test.sh
. "$(dirname "$0")/fake_test_lib.sh"
fakes factory
cat >"$T/kubectl.sh" <<'SH'
case $words in
  *" get-contexts "*) echo prod-eu-1 ;;
  *" can-i "*) echo yes ;;
  *" version "*) echo '{"serverVersion":{"gitVersion":"v1.33.1"}}' ;;
  *" get tasks.factory.thopus.io -A "*) echo '{"items":[{"metadata":{"namespace":"orders-team"}},{"metadata":{"namespace":"orders-team"}}]}' ;;
  *" get units.factory.thopus.io -A "*) echo '{"items":[{"status":{"repositoryURL":"http://gitea.gitea.svc:3000/a/b"}},{"status":{"repositoryURL":"http://10.1.2.3/a/b"}},{"status":{"repositoryURL":"'"$URL"'"}}]}' ;;
  *" get pods -A "*) echo '{"items":['"$PODS"']}' ;;
esac
case $words in *" get "*) exit 0 ;; esac
SH
pod() { printf '{"spec":{"nodeName":"%s"},"status":{"containerStatuses":[{"ready":true,"image":"git.example.com/a/b:v1"}]}}' "$1"; }
export FACTORY_CONTEXT=prod-eu-1 FACTORY_TAG=v0.40.0 FACTORY_PROJECTS=orders-team PUBLISH=$T/publish
URL=https://git.example.com/a/b PODS="$(pod one),$(pod two)"
export URL PODS
printf '#!/usr/bin/env bash\necho x\n' | tee "$T/bin/gh" >"$T/bin/go"; chmod +x "$T/bin/"*

kit '' preflight factory
check "nothing is missing" "$rc" 0
holds "it shows the projects and their Tasks" "$out" "2 orders-team"
holds "and says when the script isn't there" "$out" "without  hack/publish-results.sh"
kit 'y\n' run factory
check "without it the report is skipped" "$(evidence report)" skipped
holds "saying why" "$out" "no hack/publish-results.sh yet"
check "a public host on two nodes passes" "$(evidence public-host)" pass
holds "the address is on the screen" "$out" "$URL"
lacks "and not in the evidence" "$(cat "$T"/evidence/factory/*)" "git.example.com"
lacks "nor is the context" "$(cat "$T"/evidence/factory/*)" "prod-eu-1"

PODS=$(pod one)
kit 'y\n' run factory public-host
check "one node is no pass" "$(evidence public-host)" skipped
URL=http://gitea.internal:3000/a/b
kit '' run factory public-host
check "no public host is a skip" "$(evidence public-host)" skipped

cat >"$PUBLISH" <<'SH'
#!/usr/bin/env bash
echo "publish $*" >>"$T/calls"
cat "${KUBECONFIG%%:*}" >"$T/first-config"
echo "Reading the cluster of context prod-eu-1, project orders-team."
SH
chmod +x "$PUBLISH"
kit 'y\n' run factory report
check "with the script the report passes" "$(evidence report)" pass
holds "it is the release's, of the projects chosen" "$(calls)" "publish v0.40.0 --projects orders-team"
check "on the context, whatever the current one is" "$(jq -r '."current-context"' "$T/first-config")" prod-eu-1
lacks "no project's name is in the evidence" "$(cat "$T/evidence/factory/report.txt")" orders-team
# get, auth and version are all it ever asks, each of the named context.
check "every kubectl only reads, on that context" \
  "$(grep '^kubectl' "$T/calls" | grep -vcE '^kubectl (config get-contexts -o name|--context prod-eu-1 --request-timeout=60s (get|auth can-i|version) .*)$')" 0
kit '' clean factory
holds "it makes nothing" "$out" "factory makes nothing"
exit $fail
