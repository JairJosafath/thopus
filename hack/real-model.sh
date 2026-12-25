#!/usr/bin/env bash
# Runs thopus-agent with the real, pinned Claude Code on a real model, with no
# key, no person and no cluster (#601): a lean triager, implementer and
# reviewer, a failed check with its fix session, and a "Blocked:" answer with its
# send-back session (test/realmodel). Ollama serves the model on this
# machine's CPUs, and thopus's own model proxy stands before it, as before a
# sandbox. make test-real-model runs it, and so does the Real model workflow.
#
#   hack/real-model.sh [GO TEST FLAGS]   such as -run 'Integration/a_triager$'
#
# Everything it downloads is pinned here or by a lockfile, checked, and kept in
# bin/real-model/ (gitignored, about 4 GB), where the next run finds it:
#   Ollama       OLLAMA_VERSION, by the sha256 of its release
#   the model    MODEL, by the digest of its manifest, which names every
#                layer by its own
#   Claude Code  the version of the agent image, hack/agent/harnesses, by its
#                package-lock.json
# It needs Linux on x86-64, 4 CPUs, 8 GB of memory, zstd, curl, jq, npm and Go. To
# take another model, set MODEL and MODEL_DIGEST together: one that can call
# tools.
set -euo pipefail

OLLAMA_VERSION=0.40.26
OLLAMA_SHA256=af4d3fd9162092b20626fcf1c28903d45fffe4b32a58a10343121467122a802d
MODEL=${MODEL:-qwen3.5:2b}
MODEL_DIGEST=${MODEL_DIGEST:-0689d44085e06d165161a8a9a1731344278cfb5aade63a3c3dbdb48ab54b130a}
# The conversation the model can hold. Ollama's own default is a few thousand
# tokens, and it cuts what is longer without a word.
CONTEXT=32768

cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
DIR=$PWD/bin/real-model
OLLAMA=$DIR/ollama-$OLLAMA_VERSION
export NO_PROXY=127.0.0.1 no_proxy=127.0.0.1

log() { printf 'real-model: %s\n' "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }

[ "$(uname -sm)" = "Linux x86_64" ] || die "Ollama is pinned for Linux on x86-64 only, and this is $(uname -sm)"
for tool in zstd curl jq npm go tar; do command -v "$tool" >/dev/null || die "$tool is not installed"; done
mkdir -p "$DIR"

if [ ! -x "$OLLAMA/bin/ollama" ]; then
  log "downloading Ollama $OLLAMA_VERSION"
  archive=$DIR/ollama.tar.zst
  curl -fsSL --retry 5 --retry-all-errors -o "$archive" \
    "https://github.com/ollama/ollama/releases/download/v$OLLAMA_VERSION/ollama-linux-amd64.tar.zst"
  echo "$OLLAMA_SHA256  $archive" | sha256sum -c --quiet - || die "Ollama $OLLAMA_VERSION isn't the pinned archive"
  rm -rf "$OLLAMA.part" && mkdir "$OLLAMA.part"
  # The libraries for GPUs are most of it, and nothing here has one.
  zstd -dcq "$archive" | tar -x -C "$OLLAMA.part" --exclude='*cuda*' --exclude='*vulkan*' --exclude='*mlx*'
  mv "$OLLAMA.part" "$OLLAMA" && rm "$archive"
fi

log "installing Claude Code as the agent image has it"
mkdir -p "$DIR/harnesses"
cp hack/agent/harnesses/package.json hack/agent/harnesses/package-lock.json "$DIR/harnesses/"
npm ci --prefix "$DIR/harnesses" --fetch-retries=5 --no-audit --no-fund --loglevel=error
claude=$DIR/harnesses/node_modules/.bin/claude

# A free port, and a home of its own: Ollama writes a key pair there.
for ((port = 11500; port < 11600; port++)); do
  (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null || break
done
url=http://127.0.0.1:$port
serve=$DIR/ollama.log
mkdir -p "$DIR/home"
HOME=$DIR/home OLLAMA_MODELS=$DIR/models OLLAMA_HOST=127.0.0.1:$port OLLAMA_CONTEXT_LENGTH=$CONTEXT \
  OLLAMA_NUM_PARALLEL=1 OLLAMA_KEEP_ALIVE=1h "$OLLAMA/bin/ollama" serve >"$serve" 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true' EXIT
trap 'exit 130' INT TERM
for ((i = 0; ; i++)); do
  curl -fsS -o /dev/null "$url/api/version" 2>/dev/null && break
  if [ "$i" -ge 60 ] || ! kill -0 "$server" 2>/dev/null; then tail -20 "$serve" >&2; die "Ollama didn't start"; fi
  sleep 1
done

digest() { curl -fsS "$url/api/tags" | jq -r --arg m "$MODEL" '.models[] | select(.name == $m) | .digest'; }
if [ "$(digest)" != "$MODEL_DIGEST" ]; then
  log "downloading the model $MODEL"
  for try in 1 2 3 4 5; do
    OLLAMA_HOST=127.0.0.1:$port HOME=$DIR/home "$OLLAMA/bin/ollama" pull "$MODEL" >"$DIR/pull.log" 2>&1 && break
    [ "$try" -lt 5 ] || { tail -5 "$DIR/pull.log" >&2; die "can't download $MODEL"; }
    sleep $((try * 10))
  done
  got=$(digest)
  [ "$got" = "$MODEL_DIGEST" ] || die "$MODEL is $got now, and MODEL_DIGEST pins $MODEL_DIGEST"
fi

# The same model with settings that make a run repeat: no chance in its
# answers, and an end to one that would go on for ever.
steady=thopus-real-model
curl -fsS -o /dev/null "$url/api/create" -d "$(jq -n --arg name "$steady" --arg from "$MODEL" \
  '{model: $name, from: $from, parameters: {temperature: 0, num_predict: 1500}, stream: false}')"

log "Ollama $OLLAMA_VERSION, $MODEL at sha256:$MODEL_DIGEST, Claude Code $("$claude" --version), $(nproc) CPUs"
THOPUS_REAL_MODEL_URL=$url THOPUS_REAL_MODEL=$steady THOPUS_REAL_MODEL_CLAUDE=$claude \
  go test -count=1 -v -timeout 90m ./test/realmodel/ -run Integration "$@"
