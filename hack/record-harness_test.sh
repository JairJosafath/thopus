#!/usr/bin/env bash
# Tests for hack/record-harness.sh (#787): an unknown harness, a missing key,
# CLI or model refused; with each CLI faked, the three scenes recorded from its
# output, each run in a Git repository and a home of its own with nothing of
# the person's environment; a server of the person's own; and no recording
# kept that holds the key or names the person, nor one of a run that failed.
# Run: hack/record-harness_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }

# The fake CLI, under each of the three names: it keeps what it was given in
# its own folder, as it gets no variable of ours, does the change, and prints one event.
mkdir "$T/bin"
cat >"$T/bin/codex" <<'CLI'
#!/usr/bin/env bash
at=$(dirname "$0")/..
if [ "$1" = --version ]; then cat "$at/version"; exit; fi
echo "$(basename "$0") $*" >>"$at/args"
env >>"$at/env"
cat "$HOME/.codex/config.toml" "$HOME/.config/opencode/opencode.json" "$HOME/.gemini/settings.json" >>"$at/settings" 2>/dev/null
prompt="$(cat) ${*: -1}"
git log --format=%an >>"$at/repos" 2>&1
pwd >>"$at/places"
. "$at/does"
printf '{"type":"text","text":"%s"}\n' "$(printf '%s' "$prompt" | tr -d '"' | cut -c1-20)"
CLI
cp "$T/bin/codex" "$T/bin/opencode"
cp "$T/bin/codex" "$T/bin/gemini"
chmod +x "$T/bin"/*
DOES='case $prompt in *"Add a file"*) echo hello >hello.txt ;; esac'
key=$(head -c 18 /dev/urandom | base64 | tr -d '/+=')
mkdir "$T/home"
export PATH="$T/bin:$PATH" HOME=$T/home A_SECRET_OF_MINE=mine
unset CODEX_API_KEY OPENAI_API_KEY OPENCODE_API_KEY GEMINI_API_KEY OPENAI_BASE_URL GOOGLE_GEMINI_BASE_URL \
  MODEL SERVER CODEX OPENCODE GEMINI NAME_IS_A_WORD LIMIT

# record NAME=VALUE... HARNESS: into $log and $rc, with fresh notes of the CLI.
record() {
  rm -rf "$T/out" "$T"/args "$T"/env "$T"/settings "$T"/repos "$T"/places
  [ -f "$T/version" ] || echo "cli 2.6.7" >"$T/version"
  echo "${does:-$DOES}" >"$T/does"
  log=$(env "${@:1:$#-1}" "$SH" "$ROOT/hack/record-harness.sh" "${!#}" "$T/out" 2>&1)
  rc=$?
}
kept() { ls "$T/out" 2>/dev/null | tr '\n' ' '; }

record A=1 copilot
check "an unknown harness: refused" "$rc" 2
holds "  and named" "$log" "no recipe for harness copilot"
for h in codex:CODEX_API_KEY opencode:OPENCODE_API_KEY gemini-cli:GEMINI_API_KEY; do
  record MODEL=a/b "${h%%:*}"
  check "${h%%:*} without a key: refused" "$rc" 2
  holds "  and says which" "$log" "${h#*:}"
done
record CODEX_API_KEY="$key" CODEX="$T/missing" codex
check "no CLI: refused" "$rc" 2
record OPENCODE_API_KEY="$key" MODEL=sonnet opencode
holds "opencode without a provider: refused" "$log" "needs MODEL as provider/model"
record SERVER=http://localhost:1/v1 codex
holds "a server without a model: refused" "$log" "MODEL names the model it serves"
record SERVER="http://me:$key@localhost:1/v1" MODEL=m codex
holds "a key in the server's address: refused" "$log" "no plain address"
echo 1.19.6 >"$T/version"
record OPENCODE_API_KEY="$key" MODEL=a/b opencode
holds "the old opencode: refused" "$log" "install opencode 2"
rm "$T/version"
check "nothing was kept or called so far" "$(kept)$(cat "$T/args" 2>/dev/null)" ""

record CODEX_API_KEY="$key" MODEL=gpt-test codex
check "codex, with a key: records" "$rc" 0
check "  the scenes, and what made them" "$(kept)" "blocked.jsonl change.jsonl review.jsonl run.txt "
check "  headless, with the model, the prompt on stdin" \
  "$(grep -c -- '^codex exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check --model gpt-test -$' "$T/args")" 3
holds "  change's prompt asks for a change" "$(cat "$T/out/change.jsonl")" "Add a file"
holds "  it says before it starts how the CLI runs" "$log" "runs without asking, as: codex exec --json --dangerously-bypass"
holds "  run.txt says the version" "$(cat "$T/out/run.txt")" "version: 2.6.7"
check "  each scene in a Git repository of its own" "$(grep -c '^recorder$' "$T/repos") $(sort -u "$T/places" | wc -l | tr -d ' ')" "3 3"
check "  the CLI gets the key" "$(grep -c "^CODEX_API_KEY=$key$" "$T/env")" 3
check "  and nothing else of the person's" "$(grep -c "A_SECRET_OF_MINE\|HOME=$T" "$T/env")" 0
check "  the key is in no file, argument or output" "$(cat "$T/out"/* "$T/args" "$T/settings" - <<<"$log" | grep -c "$key")" 0
check "  what it ran in is gone" "$(ls -d $(cat "$T/places") 2>/dev/null)" ""

record OPENAI_API_KEY="$key" codex
check "codex takes OPENAI_API_KEY too, and names no model" "$rc $(grep -c -- --model "$T/args")" "0 0"

record OPENCODE_API_KEY="$key" MODEL=anthropic/some-model opencode
check "opencode: records" "$rc" 0
check "  headless, a private server, a title, so that no call makes one, the prompt on stdin" \
  "$(grep -c '^opencode run --standalone --auto --format json --title recording --model anthropic/some-model$' "$T/args")" 3
holds "  its settings name the key's variable" "$(cat "$T/settings")" '"anthropic": {"settings": {"apiKey": "{env:THOPUS_RECORD_KEY}"}}'
check "  which holds the key, and no file does" "$(grep -c "^THOPUS_RECORD_KEY=$key$" "$T/env") $(grep -c "$key" "$T/settings")" "3 0"

record GEMINI_API_KEY="$key" gemini-cli
check "gemini-cli: records" "$rc" 0
check "  headless, the prompt on stdin" \
  "$(grep -c '^gemini --approval-mode yolo --skip-trust --output-format stream-json$' "$T/args")" 3
check "  without Gemini's own sandbox" "$(grep -c '^GEMINI_SANDBOX=false$' "$T/env")" 3

# A server of the person's own, which needs no key.
record SERVER=http://localhost:11434/v1 MODEL=qwen3-coder:30b codex
check "codex on a hosted model: records without a key" "$rc" 0
holds "  at its address" "$(cat "$T/settings")" 'base_url = "http://localhost:11434/v1"'
check "  and names no key" "$(grep -c env_key "$T/settings")" 0
record SERVER=http://localhost:11434/v1 MODEL=qwen3-coder:30b opencode
holds "opencode on a hosted model: at its address" "$(cat "$T/settings")" '"settings": {"baseURL": "http://localhost:11434/v1"}'
check "  settings that are JSON" "$(grep '"share"' "$T/settings" | jq -r '.providers.hosted.models | keys[0]' | sort -u)" qwen3-coder:30b
holds "  as the model of that provider" "$(cat "$T/args")" "--model hosted/qwen3-coder:30b"
record SERVER=http://localhost:4000 MODEL=m gemini-cli
check "gemini-cli on a hosted model: at its address" "$(grep -c '^GOOGLE_GEMINI_BASE_URL=http://localhost:4000$' "$T/env")" 3

# What must not be kept.
does="$DOES; echo '{\"text\": \"$key\"}'" record CODEX_API_KEY="$key" codex
check "a recording with the key: thrown away" "$rc $(kept)" "4 "
holds "  and it says which" "$log" "change.jsonl holds a key"
check "  without showing it" "$(grep -c "$key" <<<"$log")" 0
does="$DOES; echo '{\"text\": \"$(printf %s "$key" | base64)\"}'" record CODEX_API_KEY="$key" codex
check "the key in base64: thrown away" "$rc" 4
does="$DOES; echo '{\"text\": \"sk-'proj-\$(printf 'a%.0s' {1..30})'\"}'" record CODEX_API_KEY="$key" codex
check "another credential, by its form: thrown away" "$rc" 4
does="$DOES; echo '{\"text\": \"in $T/home/notes\"}'" record CODEX_API_KEY="$key" codex
check "a recording with the home folder's path: thrown away" "$rc $(kept)" "4 "
holds "  and it says so" "$log" "the path of your home folder"
# id is faked, as the tests may run as root, which is nobody's name.
printf '#!/bin/sh\n[ "$*" = -un ] && echo adalove || exec /usr/bin/id "$@"\n' >"$T/bin/id"
chmod +x "$T/bin/id"
does="$DOES; echo '{\"text\": \"-rw-r--r-- 1 adalove staff\"}'" record CODEX_API_KEY="$key" codex
check "a recording with the user name: thrown away" "$rc $(kept)" "4 "
holds "  and it says how to keep it" "$log" "NAME_IS_A_WORD=1"
does="$DOES; echo '{\"text\": \"1 adalove staff\"}'" record NAME_IS_A_WORD=1 CODEX_API_KEY="$key" codex
check "  which does" "$rc" 0
does="$DOES; echo '{\"text\": \"adalovelace\"}'" record CODEX_API_KEY="$key" codex
check "the name inside another word is no name" "$rc" 0

# REFUSALS: two scenes more, on a server that refuses every call.
refused='case $prompt in *"Say hello"*) curl -s --noproxy "*" "$(sed -n "s/^base_url = \"\(.*\)\"/\1/p" "$HOME/.codex/config.toml")" >>"$at/refused"; echo "{\"type\":\"error\"}"; exit 7 ;; esac'
if command -v node >/dev/null; then
  rm -f "$T/refused"
  does="$DOES; $refused" record REFUSALS=1 CODEX_API_KEY="$key" codex
  check "REFUSALS: records the refused scenes too" "$rc $(kept)" "0 blocked.jsonl change.jsonl failed.jsonl review.jsonl run.txt unavailable.jsonl "
  check "  refused with 400, then 503" "$(grep -o '"code":[0-9]*' "$T/refused" | tr '\n' ' ')" '"code":400 "code":503 '
  holds "  run.txt says how the CLI ended" "$(cat "$T/out/run.txt")" "refusals: failed exit 7, unavailable exit 7"
  holds "  and that the other scenes were the vendor's" "$(cat "$T/out/run.txt")" "server: the vendor's"
  check "  the CLI gets the key for those alone" "$(grep -c "^CODEX_API_KEY=$key$" "$T/env")" 3
  record REFUSALS=1 CODEX_API_KEY="$key" codex
  check "  a CLI that ends well when refused: no recording" "$rc $(kept)" "1 "
fi

# TRIES: a scene is tried again until its answer, as each CLI prints it, is the one asked for.
says='[ -z "$prompt" ] || { n=$(cat "$at/n" 2>/dev/null || echo 0); echo $((n+1)) >"$at/n"; }
said=$(printf "%s" "$prompt" | sed "s/.*nothing \(after it\|else\): //; s/ [^ ]*$//"); [ "$n" != 1 ] || said="Got it."
case $(basename "$0") in
codex) jq -nc --arg t "$said" "{type: \"item.completed\", item: {type: \"agent_message\", text: \$t}}" ;;
opencode) jq -nc --arg t "$said" "{type: \"text\", part: {text: \$t}}" ;;
gemini) for part in "${said:0:5}" "${said:5}"; do jq -nc --arg t "$part" "{role: \"assistant\", content: \$t, delta: true}"; done ;;
esac'
for h in codex:CODEX_API_KEY opencode:OPENCODE_API_KEY gemini-cli:GEMINI_API_KEY; do
  rm -f "$T/n"
  does="$DOES; $says" record TRIES=2 MODEL=a/b "${h#*:}=$key" "${h%%:*}"
  check "${h%%:*} with TRIES: the scene with another answer is tried again" "$rc $(wc -l <"$T/args" | tr -d ' ') $(cat "$T/n")" "0 4 4"
  holds "  and it says so" "$log" "the review scene, try 1 of 2: has another answer than the one asked for"
  check "  in a folder of its own, so that the model reads other words" "$(sort -u "$T/places" | wc -l | tr -d ' ')" 4
  check "  and only the last try is kept" "$(cat "$T/out/review.jsonl" | grep -c "Got it")" 0
done
rm -f "$T/n"
does="$DOES; $says" record CODEX_API_KEY="$key" codex
check "without TRIES any answer is kept" "$rc $(grep -c "Got it" "$T/out/review.jsonl")" "0 1"
does="$DOES" record TRIES=3 CODEX_API_KEY="$key" codex
check "a model that never answers: no recording" "$rc $(kept)$(wc -l <"$T/args" | tr -d ' ')" "1 3"
record TRIES=x CODEX_API_KEY="$key" codex
check "TRIES that is no number: refused" "$rc" 2

does=: record CODEX_API_KEY="$key" codex
check "a model that changed nothing: no recording" "$rc $(kept)" "1 "
holds "  and it says so" "$log" "made no hello.txt"
does="echo refused $key >&2; exit 3" record CODEX_API_KEY="$key" codex
check "a CLI that failed: no recording" "$rc $(kept)" "1 "
holds "  with its words, less the key" "$log" "refused [redacted]"
does='sleep 60 & echo $! >"$at/child"; wait' record LIMIT=1 CODEX_API_KEY="$key" codex
check "a CLI that hangs: stopped" "$rc" 1
holds "  and it says so" "$log" "took longer than 1 seconds"
for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$(cat "$T/child")" 2>/dev/null || break; sleep 0.2; done
check "  with what it started" "$(ps -o stat= -p "$(cat "$T/child")" | grep -vc '^Z')" 0

check "--show prints the command, and needs no key" \
  "$("$SH" "$ROOT/hack/record-harness.sh" --show opencode)" "opencode run --standalone --auto --format json --title recording"
exit $fail
