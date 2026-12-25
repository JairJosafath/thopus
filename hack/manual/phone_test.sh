#!/usr/bin/env bash
# Tests the sitting phone on faked node, npm, go, curl and qrencode: nothing is
# built or served. ui/test/phone.test.mjs tests the server itself. Run:
# hack/manual/phone_test.sh
. "$(dirname "$0")/fake_test_lib.sh"
fakes phone
cat >"$T/bin/node" <<'SH'
#!/usr/bin/env bash
echo "node $*" >>"$T/calls"
case $* in
  --version) echo v24.0.0 ;;
  -e*) exit "${OLD:-0}" ;;
  *--address) echo "${ADDRESS-192.168.7.21}" ;;
  *)
    [ -z "${TAKEN:-}" ] || { echo "listen EADDRINUSE"; exit 1; }
    echo "serving http://$2:$3"
    touch "$T/up-$3"
    [ -n "${NOBODY:-}" ] || echo "opened /six by A phone"
    cat >/dev/null # until its stdin ends
    echo stopped >>"$T/stopped" ;;
esac
SH
cat >"$T/bin/npm" <<'SH'
#!/usr/bin/env bash
echo "npm $*" >>"$T/calls"
case $* in "run build") echo "building"; exit "${BROKEN:-0}" ;; esac
SH
printf '#!/usr/bin/env bash\n' >"$T/bin/go"
printf '#!/usr/bin/env bash\necho "a QR code of ${*: -1}"\n' >"$T/bin/qrencode"
# curl's fake knows only localhost's ports.
cat >"$T/curl.sh" <<'SH'
case $url in http://192.168.7.21:8818/healthz) [ -f "$T/up-8818" ]; exit ;; esac
SH
chmod +x "$T/bin/"*
export PHONE_WAIT=0.1
# stopped N: the servers that ended, once the last had a moment to.
stopped() {
  local i
  for i in 1 2 3 4 5 6 7 8 9 10; do [ "$(grep -c . "$T/stopped" 2>/dev/null)" = "$1" ] && break; sleep 0.2; done
  grep -c . "$T/stopped" 2>/dev/null
}
yes='y\ny\ny\ny\ny\n'

kit "$yes" run phone six
check "six passes" "$(evidence six)" pass
holds "the phone's address is on the screen" "$out" "open http://192.168.7.21:8818/six"
holds "as a QR code too" "$out" "a QR code of http://192.168.7.21:8818/six"
lacks "and not in the evidence" "$(cat "$T/evidence/phone/six.txt")" 192.168.7.21
holds "which has the phone's browser" "$(cat "$T/evidence/phone/six.txt")" "opened by A phone"
holds "the engine is built" "$(calls)" "npm run engine"
check "the server stops with the check" "$(stopped 1)" 1
lacks "no cluster is asked" "$(calls)" kubectl

kit "$yes"'y\ny\n' run phone
check "the rest runs in one go" "$(evidence many)$(evidence reader)" passpass
check "each with a server that stops" "$(stopped 3)" 3

kit 'y\nn\nthe sheet covers it\ny\ny\ny\n' run phone six
check "a no fails" "$(evidence six)" fail
holds "with what the person saw" "$(cat "$T/evidence/phone/six.txt")" "step 2: the sheet covers it"
NOBODY=1 kit "$yes" run phone six
check "a page that no phone opened fails" "$(evidence six)" fail
BROKEN=1 kit '' run phone six
check "a page that doesn't build fails" "$(evidence six)" fail
rm -f "$T/up-8818"
TAKEN=1 kit '' run phone six
holds "a taken port says what to do" "$out" "set PHONE_PORT"
OLD=1 kit '' preflight phone
check "an old Node is missing" "$rc" 1
ADDRESS='' kit '' preflight phone
holds "and so is a network" "$out" "MISSING  an address on the network"
exit $fail
