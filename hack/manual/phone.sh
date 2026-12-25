#!/usr/bin/env bash
# title: The explorer on a real phone
# minutes: 15
# needs: a phone on the same Wi-Fi as this computer, and a firewall that lets it in
# needs: Go, and Node 22.18 or later; the first run downloads the UI's packages
# check: six | #818 | Six boxes: names, picking, turning, scrolling | ui/src/components/problems/ExplorerStage.tsx, or explorerLayout.ts for where a box is
# check: many | #818 | The same with three hundred boxes | the same files, or the phone is too slow for them
# check: reader | #818 | VoiceOver or TalkBack reads the explorer's list | the list in ui/src/components/problems/Explorer.tsx
#
# ui/scripts/phone.mjs serves made-up data while a check runs, and stops with
# it. No cluster is read or changed. Whoever is on the same network can open the page too.
#
#   PHONE_ADDRESS   this computer's address, when the one it finds is wrong, such as a VPN's
#   PHONE_PORT      the port (default 8818)

PHONE_PORT=${PHONE_PORT:-8818}

preflight() {
  tool go "install Go: https://go.dev/dl"
  tool npm "install Node with npm: https://nodejs.org"
  tool curl "install curl"
  command -v node >/dev/null 2>&1 || { missing node "install Node: https://nodejs.org"; return 0; }
  if node -e 'process.exit(process.features.typescript ? 0 : 1)'; then have "node $(node --version)"
  else missing "Node 22.18 or later" "this is $(node --version)"; fi
  [ -n "${PHONE_ADDRESS:-}" ] || PHONE_ADDRESS=$(node "$ROOT/ui/scripts/phone.mjs" --address 2>/dev/null) || PHONE_ADDRESS=
  case ${PHONE_ADDRESS:-} in
    '' | 127.* | 0.0.0.0) missing "an address on the network" "join the Wi-Fi, or set PHONE_ADDRESS" ;;
    *) hide "$PHONE_ADDRESS"; have "an address on the network" ;;
  esac
}
versions() { echo "node: $(node --version)"; }

# build: the UI and the engine's program, as they are in this checkout. All of
# it is outside git.
build() {
  (
    cd "$ROOT/ui" || exit 1
    if [ ! -d node_modules ] || [ package-lock.json -nt node_modules ]; then npm ci --no-audit --no-fund || exit 1; fi
    npm run engine && npm run build
  ) >"$STATE/build.log" 2>&1 </dev/null
}
serving() { curl -fsS -o /dev/null -m 5 "http://$PHONE_ADDRESS:$PHONE_PORT/healthz" 2>/dev/null; }

# phone PATH: builds and serves the page while this check runs, and says where
# the phone finds it. The address goes to the terminal alone, not in the evidence.
phone() {
  local url=http://$PHONE_ADDRESS:$PHONE_PORT$1 i
  note "building the page"
  build || { tail -n 20 "$STATE/build.log"; stop "the page doesn't build"; }
  # The server ends when fd 9 closes, which is when this check ends, however it does.
  exec 9> >(exec node "$ROOT/ui/scripts/phone.mjs" "$PHONE_ADDRESS" "$PHONE_PORT" >"$STATE/serve.log" 2>&1)
  for i in 1 2 3 4 5 6 7 8 9 10; do
    if grep -q '^serving ' "$STATE/serve.log" 2>/dev/null && serving; then break; fi
    [ "$i" -lt 10 ] || { cat "$STATE/serve.log"; stop "the page isn't served; for another port set PHONE_PORT"; }
    sleep "${PHONE_WAIT:-1}"
  done
  pass "the page is served while this check runs"
  printf '\n   On the phone, open %s\n' "$url" >&4
  if command -v qrencode >/dev/null 2>&1; then qrencode -t ANSIUTF8 "$url" >&4 || true; fi
}
# opened: which browsers opened it, for the evidence.
opened() {
  local by
  by=$(sed -n 's/^opened [^ ]* by //p' "$STATE/serve.log" | sort -u)
  if [ -n "$by" ]; then note "opened by $by"; else fail "no phone opened the page"; fi
}

look() {
  eyes "Look at the plates, from Why down to What we build" "the phone" "$1 boxes, and no name that covers another box"
  eyes "Tap $2, then What breaks" "the phone" "the box still in sight above the sheet, and red lines to what breaks"
  eyes "Close the sheet, and tap a line between two boxes; then tap the same place again" "the phone" \
    "the line said as a sentence, and at the second tap the next line close by, if there is one"
  eyes "Drag to the side over the drawing, then up and down" "the phone" "the stack turns, then the page scrolls, both without a hitch"
  eyes "Tap Flat, then Stack" "the phone" "the same boxes in the same places, seen from two sides"
}

check_six() {
  phone /six
  look Six "Gift card"
  opened
}
check_many() {
  phone /many
  look "Three hundred" "a box"
  eyes "Pick a box again" "the phone" "what has nothing to do with it folded to dots, and names you can read"
  opened
}
check_reader() {
  phone /six
  eyes "Turn VoiceOver (iPhone) or TalkBack (Android) on, open The same as a list, and go through it" "the phone" \
    "or hear: each box and each line read as text, and nothing you can't leave"
  opened
}
