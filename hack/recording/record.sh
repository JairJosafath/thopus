#!/usr/bin/env bash
# Records every harness's CLI with no person, no key and no paid service (#787;
# docs/plans/harnesses.md, decision 17): the CLIs the agent image pins, a small model that
# Ollama serves on this machine, and LiteLLM in front of it for the Gemini CLI, which
# speaks Gemini's API alone. hack/record-harness.sh makes each recording, in
# internal/agentrunner/testdata/harness/<harness>/recorded. The Recordings workflow
# (.github/workflows/recordings.yml) runs it on GitHub's hosted runner: the CLIs act
# without asking, so not on a machine that holds something of yours.
#
#   hack/recording/record.sh [HARNESS...]   default: codex opencode gemini-cli
#
#   WORK      where the downloads go (default: a new folder in $RUNNER_TEMP or /tmp)
#   LITELLM   a command that runs LiteLLM, in place of its image in Docker
#   TRIES     how often a CLI is tried, as a small model doesn't always do as it is told (default 5)
#
# Everything it downloads is pinned and checked: the CLIs by hack/agent/harnesses'
# lockfile, Ollama by its sha256, LiteLLM's image and the model by their digests. It
# needs Node.js, Docker, curl, tar and zstd, and Linux on amd64.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)

OLLAMA_VERSION=0.40.25
OLLAMA_SHA256=48dae470e2cf4a5d42d36dcf8a9364facef4bd277bf2a7a5e7518a9991d4ef99
LITELLM_IMAGE=ghcr.io/berriai/litellm:v1.115.0@sha256:985c86adab944dc7d8dc88ff8a1b8d325c221b196c965ab1747f29eb5a33fc07
# The smallest model that did every scene under each CLI (the plan has what the others did).
MODEL_FROM=qwen3.5:2b
MODEL_SHA256=0689d44085e06d165161a8a9a1731344278cfb5aade63a3c3dbdb48ab54b130a
# As the recordings name it: that model at temperature 0, and with its answers' length
# capped, as it rambles without an end at its own temperature of 1.
MODEL_AS=qwen3.5-2b-t0

work=${WORK:-$(mktemp -d "${RUNNER_TEMP:-/tmp}/recording.XXXXXX")}
mkdir -p "$work/ollama" "$work/home"
started=()
container=
# shellcheck disable=SC2329 # the trap calls it
clean_up() {
  [ ${#started[@]} = 0 ] || kill "${started[@]}" 2>/dev/null || true
  [ -z "$container" ] || docker rm -f "$container" >/dev/null 2>&1 || true
}
trap clean_up EXIT

# answers URL LOG: waits until URL answers, two minutes at most.
answers() {
  for _ in $(seq 120); do
    if curl -fsS --noproxy '*' -o /dev/null "$1" 2>/dev/null; then return; fi
    sleep 1
  done
  echo "record: nothing answers at $1:" >&2
  tail -n 30 "$2" >&2
  return 1
}

echo "The CLIs of hack/agent/harnesses, by its lockfile"
cp "$ROOT/hack/agent/harnesses/package.json" "$ROOT/hack/agent/harnesses/package-lock.json" "$work/"
npm ci --prefix "$work" --no-audit --no-fund --fetch-retries=5
export PATH=$work/node_modules/.bin:$PATH

if [ ! -x "$work/ollama/bin/ollama" ]; then
  echo "Ollama $OLLAMA_VERSION"
  curl -fsSL --retry 5 -o "$work/ollama.tar.zst" \
    "https://github.com/ollama/ollama/releases/download/v$OLLAMA_VERSION/ollama-linux-amd64.tar.zst"
  echo "$OLLAMA_SHA256  $work/ollama.tar.zst" | sha256sum -c -
  # Its GPU libraries are most of it, and there is no GPU.
  tar --zstd -xf "$work/ollama.tar.zst" -C "$work/ollama" --exclude='*cuda*' --exclude='*vulkan*' --exclude='*mlx*'
  rm "$work/ollama.tar.zst"
fi
export OLLAMA_HOST=127.0.0.1:11434 OLLAMA_MODELS=$work/models
# A CLI's own prompt and tools are 5,000 to 10,000 tokens: Ollama's default context may drop some.
HOME=$work/home OLLAMA_CONTEXT_LENGTH=32768 OLLAMA_KEEP_ALIVE=60m OLLAMA_NO_CLOUD=1 \
  "$work/ollama/bin/ollama" serve >"$work/ollama.log" 2>&1 &
started+=($!)
answers http://127.0.0.1:11434/api/version "$work/ollama.log"

echo "The model $MODEL_FROM"
# Its manifest is the pinned one, and each file on disk is the one the manifest names.
curl -fsSL --retry 5 -o "$work/manifest.json" "https://registry.ollama.ai/v2/library/${MODEL_FROM/://manifests/}"
echo "$MODEL_SHA256  $work/manifest.json" | sha256sum -c -
HOME=$work/home "$work/ollama/bin/ollama" pull "$MODEL_FROM" >"$work/pull.log" 2>&1 || { tail -n 5 "$work/pull.log" >&2; exit 1; }
grep -Eo 'sha256:[0-9a-f]{64}' "$work/manifest.json" | sort -u | cut -d: -f2 |
  while read -r sum; do echo "$sum  $work/models/blobs/sha256-$sum"; done | sha256sum -c --quiet -
printf 'FROM %s\nPARAMETER temperature 0\nPARAMETER num_predict 2048\n' "$MODEL_FROM" >"$work/Modelfile"
HOME=$work/home "$work/ollama/bin/ollama" create "$MODEL_AS" -f "$work/Modelfile" >/dev/null 2>&1

# start_litellm: LiteLLM on port 4000. It wants a key, so it gets one made here, for this run alone.
start_litellm() {
  LITELLM_MASTER_KEY=sk-$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')
  export LITELLM_MASTER_KEY LITELLM_TELEMETRY=False LITELLM_LOCAL_MODEL_COST_MAP=True
  printf 'model_list:\n  - model_name: %s\n    litellm_params: {model: "ollama_chat/%s", api_base: "http://127.0.0.1:11434"}\n' \
    "$MODEL_AS" "$MODEL_AS" >"$work/litellm.yaml"
  if [ -n "${LITELLM:-}" ]; then
    $LITELLM --config "$work/litellm.yaml" --host 127.0.0.1 --port 4000 >"$work/litellm.log" 2>&1 &
    started+=($!)
  else
    container=$(docker run -d --network host -v "$work/litellm.yaml:/config.yaml:ro" \
      -e LITELLM_MASTER_KEY -e LITELLM_TELEMETRY -e LITELLM_LOCAL_MODEL_COST_MAP \
      "$LITELLM_IMAGE" --config /config.yaml --host 127.0.0.1 --port 4000)
    docker logs -f "$container" >"$work/litellm.log" 2>&1 &
    started+=($!)
  fi
  answers http://127.0.0.1:4000/health/liveliness "$work/litellm.log"
}

# answered HARNESS: the model said something in every scene. A small one sometimes does the
# work and ends without a word, which shows nothing of how its CLI prints an answer. It looks
# for the CLI's own event and not through thopus's parser, which the recording is there to test.
answered() {
  local event scene
  case $1 in
    codex) event='"type":"agent_message"' ;;
    opencode) event='"type":"text"' ;;
    gemini-cli) event='"role":"assistant"' ;;
  esac
  for scene in change review blocked; do
    if ! grep -q "$event" "$ROOT/internal/agentrunner/testdata/harness/$1/recorded/$scene.jsonl"; then
      echo "record: $1 ended the scene $scene without an answer" >&2
      return 1
    fi
  done
}

[ $# -gt 0 ] || set -- codex opencode gemini-cli
failed=()
for harness in "$@"; do
  # What an earlier run recorded isn't this one's.
  rm -rf "$ROOT/internal/agentrunner/testdata/harness/$harness/recorded"
  server=http://127.0.0.1:11434/v1 key=
  if [ "$harness" = gemini-cli ]; then
    start_litellm
    server=http://127.0.0.1:4000 key=$LITELLM_MASTER_KEY
  fi
  done=
  for try in $(seq "${TRIES:-5}"); do
    echo "== $harness, try $try"
    if GEMINI_API_KEY=$key SERVER=$server MODEL=$MODEL_AS REFUSALS=1 LIMIT=${LIMIT:-900} \
      "$ROOT/hack/record-harness.sh" "$harness" && answered "$harness"; then done=1; break; fi
  done
  if [ -z "$done" ]; then
    failed+=("$harness")
    rm -rf "$ROOT/internal/agentrunner/testdata/harness/$harness/recorded"
  fi
done
if [ ${#failed[@]} -gt 0 ]; then
  echo "record: not recorded: ${failed[*]}" >&2
  exit 1
fi
