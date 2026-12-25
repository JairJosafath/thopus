#!/usr/bin/env bash
# title: What Codex, OpenCode and the Gemini CLI really print
# issue: 787
# minutes: 15
# needs: any one of the three will do: a CLI, key or server you don't have is named, and its check is left out
# needs: Codex: npm install -g @openai/codex@VERSION (the preflight says which), and an OpenAI API key (platform.openai.com/api-keys)
# needs: OpenCode 2: npm install -g @opencode/cli@2.6.7, and an API key of a provider it knows, such as Anthropic or OpenAI
# needs: Gemini CLI: npm install -g @google/gemini-cli@0.74.1 (Node.js 20 or later), and a Gemini API key (aistudio.google.com/apikey)
# needs: or, in place of a key, a model you host: Ollama 0.13.3 or later for Codex and OpenCode, LiteLLM for the Gemini CLI
# needs: money: an estimate, as nobody has measured it, is well under $1 for each CLI on a paid key; nothing on a model you host. Set a limit on the key
# check: codex | #787, #58 | What Codex prints when it changes a file, reviews and is blocked | the lines above are Codex's own words: a key, a model or a flag it refuses; a flag is the codex recipe's in hack/record-harness.sh
# check: codex-parser | #787, #58 | That the codex harness reads that recording | internal/agentrunner/codex.go follows the documentation and not the CLI: commit the recording all the same, and the parser follows it
# check: opencode | #787, #58 | What OpenCode prints in the same scenes | the lines above are OpenCode's own words; a flag is the opencode recipe's in hack/record-harness.sh
# check: gemini-cli | #787, #58 | What the Gemini CLI prints in the same scenes | the lines above are the CLI's own words; a flag is the gemini-cli recipe's in hack/record-harness.sh
#
# hack/record-harness.sh makes the recordings, and says what it keeps from
# the CLI and which recording it throws away. To record another way than you
# answered before, delete .dev/manual/harnesses/kept.
#
#   CODEX, OPENCODE, GEMINI     the program, when it isn't the one on PATH
#   CODEX_MODEL, GEMINI_MODEL   another model of the vendor's than the CLI's own
#   NAME_IS_A_WORD=1            your user name is an everyday word: recordings may hold it
#
# shellcheck disable=SC2154 # http_status and http_body are the kit's

RECORDER=$ROOT/hack/record-harness.sh
RECORDINGS=internal/agentrunner/testdata/harness

preflight() {
  hide "$HOME"
  hide "$(id -un)"
  export -n OPENAI_API_KEY
  tool git "install git"
  tool curl "install curl"
  # The image's own version of Codex: the harness runs that one.
  if wanted codex && cli codex "${CODEX:-codex}" "@openai/codex@$(sed -n 's/.*"@openai\/codex": "\(.*\)".*/\1/p' "$ROOT/hack/agent/harnesses/package.json")"; then
    CODEX_API_KEY=${CODEX_API_KEY:-${OPENAI_API_KEY:-}}
    model codex CODEX "with OpenAI's Responses API, such as http://localhost:11434/v1 for Ollama" "OpenAI API key"
  fi
  if wanted opencode && cli opencode "${OPENCODE:-opencode}" @opencode/cli@2.6.7; then
    model opencode OPENCODE "with OpenAI's Chat Completions, such as http://localhost:11434/v1 for Ollama" "The API key of that model's provider"
  fi
  if wanted gemini-cli && cli gemini-cli "${GEMINI:-gemini}" @google/gemini-cli@0.74.1; then
    model gemini-cli GEMINI "with Gemini's own API, such as http://localhost:4000 for LiteLLM; Ollama has none" "Gemini API key"
  fi
  if wanted codex-parser; then
    if ! wanted codex && [ ! -d "$ROOT/$RECORDINGS/codex/recorded" ]; then
      leave_out "there is no recording of Codex to read" codex-parser
    elif ! command -v go >/dev/null; then
      leave_out "no Go here; the pull request's own checks read the recording" codex-parser
    fi
  fi
}

# cli CHECK PROGRAM PACKAGE@VERSION: the CLI is there, or its check is left out.
cli() {
  local got want=${3##*@}
  if ! command -v "$2" >/dev/null 2>&1; then
    leave_out "no $2 on PATH; to have it: npm install -g $3" "$1"
    return 1
  fi
  got=$("$2" --version 2>/dev/null </dev/null | grep -Eo '[0-9]+\.[0-9]+\.[0-9]+' | head -n 1) || got=
  case $1$got in
    opencode[01].*)
      leave_out "$2 is $got, the old OpenCode, whose flags differ; to have the new one: npm install -g $3" "$1"
      return 1
      ;;
  esac
  if [ "$got" = "$want" ]; then have "$2 $got"; else without "$2 $want" "yours is ${got:-one that says no version}, which is recorded as it is"; fi
}

# model CHECK PREFIX SERVER KEY: which model answers: a server of the
# person's, or the vendor's with a key. With neither, the check is left out.
# Into PREFIX_SERVER, PREFIX_USES (the model) and PREFIX_API_KEY.
model() {
  local server=$2_SERVER key=$2_API_KEY uses=$2_USES asked
  setting "$server" "$1: a server you host, $3; Enter for the vendor's" -
  if [ -n "${!server}" ]; then
    asked=$2_SERVER_MODEL
    setting "$asked" "$1: the model that server has, such as qwen3-coder" -
    if [ -z "${!asked}" ]; then leave_out "no model was named" "$1"; return 0; fi
    # A key of its own: the vendor's, which may be set already, is not for this server.
    export -n "${key?}"
    secret "$2_SERVER_KEY" "$1: that server's key" -
    asked=$2_SERVER_KEY
    printf -v "$key" '%s' "${!asked}"
    asked=$2_SERVER_MODEL
    printf -v "$uses" '%s' "${!asked}"
    answers "$1" "$server" "$key" "${!uses}"
    return 0
  fi
  asked=$2_MODEL
  [ "$1" != opencode ] || setting "$asked" "opencode: the model, as provider/model" anthropic/claude-sonnet-5-5
  printf -v "$uses" '%s' "${!asked:-}"
  secret "$key" "$1: $4" -
  if [ -z "${!key}" ]; then leave_out "no key and no server were given" "$1"; return 0; fi
  # Listing the models costs nothing, and says whether the key is one.
  case $1 in
    codex) http "$key" GET https://api.openai.com/v1/models ;;
    gemini-cli) http "$key=x-goog-api-key" GET https://generativelanguage.googleapis.com/v1beta/models ;;
    *) have "a key for ${!uses}"; return 0 ;;
  esac
  case $1$http_status in
    *401 | gemini-cli40[03]) leave_out "the key is refused ($http_status)" "$1" ;;
    *) have "a key for $1" ;;
  esac
}
# answers CHECK SERVER KEY MODEL: the server is there, and takes the key.
answers() {
  local at=${!2%/}
  hide "$at"
  if [ "$1" = gemini-cli ]; then http "$3=x-goog-api-key" GET "$at/v1beta/models"; else http "$3" GET "$at/models"; fi
  case $http_status in
    000)
      leave_out "nothing answers at $at; you are asked again next time" "$1"
      remember "$2" ''
      ;;
    401 | 403) leave_out "your server refuses the key ($http_status)" "$1" ;;
    *)
      have "your server for $1"
      case $http_status$http_body in
        200*"\"$4"* | 200*"/$4\""* | [!2]*) ;;
        *) without "$4 in the server's list of models" "the recording fails unless it serves it under that name" ;;
      esac
      ;;
  esac
}

# record HARNESS PREFIX KEY: asks, then makes the recording.
record() {
  local server=$2_SERVER uses=$2_USES key=$2_API_KEY rc=0
  will_make "$RECORDINGS/$1/recorded/: what $1 prints in three short runs, in place of an earlier recording" \
    "by this command, whose flags let it act WITHOUT ASKING YOU, as your user:" \
    "  $(OPENAI_BASE_URL='' GOOGLE_GEMINI_BASE_URL='' SERVER=${!server} MODEL=${!uses} "$RECORDER" --show "$1")" \
    "it is asked for one small file in an empty repository under /tmp, and gets a home of its own; nothing fences it there" \
    "$(if [ -n "${!server}" ]; then echo "by calls to your own server"; else echo "by calls to the vendor, which it bills to your key: estimated at well under \$1"; fi)"
  # One variable holds the key, whatever the harness; the others are emptied.
  case $1 in
    codex) CODEX_API_KEY=${!key} OPENAI_API_KEY='' OPENAI_BASE_URL='' SERVER=${!server} MODEL=${!uses} "$RECORDER" "$1" || rc=$? ;;
    opencode) OPENCODE_API_KEY=${!key} SERVER=${!server} MODEL=${!uses} "$RECORDER" "$1" || rc=$? ;;
    gemini-cli) GEMINI_API_KEY=${!key} GOOGLE_GEMINI_BASE_URL='' SERVER=${!server} MODEL=${!uses} "$RECORDER" "$1" || rc=$? ;;
  esac
  case $rc in
    0) pass "recorded $1, with nothing of yours in it" ;;
    4) fail "the recording held something of yours, and was thrown away" ;;
    *) fail "$1 was not recorded (exit $rc)" ;;
  esac
}
check_codex() { record codex CODEX; }
check_opencode() { record opencode OPENCODE; }
check_gemini_cli() { record gemini-cli GEMINI; }

check_codex_parser() {
  local out rc=0
  [ -d "$ROOT/$RECORDINGS/codex/recorded" ] || skip "there is no recording of Codex to read"
  out=$(cd "$ROOT" && go test -count=1 -v -run '^TestRecordedRuns$/^codex$' ./internal/agentrunner/ 2>&1) || rc=$?
  printf '%s\n' "$out" | grep -v '^=== ' || true
  case $rc$out in
    0*"--- PASS: TestRecordedRuns/codex "*) pass "TestRecordedRuns reads the recording" ;;
    0*) fail "TestRecordedRuns did not run" ;;
    *) fail "TestRecordedRuns: the lines above say what the parser made of it" ;;
  esac
}

# commits: the recordings that are there, beside the evidence.
commits() {
  local harness
  for harness in codex opencode gemini-cli; do
    [ ! -d "$ROOT/$RECORDINGS/$harness/recorded" ] || echo "$RECORDINGS/$harness/recorded"
  done
}
