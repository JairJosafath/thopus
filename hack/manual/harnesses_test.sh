#!/usr/bin/env bash
# Tests for hack/manual/harnesses.sh (#787): in a copy of the kit, with fake
# CLIs, a fake curl for the vendors and a fake go, that a CLI, key or server
# that isn't there leaves its check out and stops no other, that nothing runs
# before a yes, and that the recordings are in the command for the pull request.
# hack/record-harness_test.sh tests the recording itself.
# Run: hack/manual/harnesses_test.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
HERE=$(cd "$(dirname "$0")" && pwd)
SH=${MANUAL_BASH:-bash}
fail=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: got [$2] want [$3]"; fail=1; fi; }
holds() { case $2 in *"$3"*) echo "ok   $1" ;; *) echo "FAIL $1: no [$3] in [$2]"; fail=1 ;; esac; }
lacks() { case $2 in *"$3"*) echo "FAIL $1: [$3] in [$2]"; fail=1 ;; *) echo "ok   $1" ;; esac; }

# The kit in a repository of its own, so that no recording lands in this one.
mkdir -p "$T/repo/hack/manual" "$T/repo/hack/lib" "$T/repo/hack/agent/harnesses" "$T/bin" "$T/off" "$T/home"
cp "$HERE/../manual.sh" "$HERE/../record-harness.sh" "$T/repo/hack/"
cp "$HERE/harnesses.sh" "$T/repo/hack/manual/"
cp "$HERE/../lib/manual.sh" "$T/repo/hack/lib/"
echo '{"dependencies": {"@openai/codex": "9.8.7"}}' >"$T/repo/hack/agent/harnesses/package.json"
R=$T/repo/internal/agentrunner/testdata/harness

cat >"$T/bin/codex" <<'CLI'
#!/usr/bin/env bash
at=$(dirname "$0")/..
case "$(basename "$0") $1" in
  "codex --version") echo "codex-cli 9.8.7"; exit ;;
  "opencode --version") echo "opencode v2.6.7"; exit ;;
  "gemini --version") echo 0.80.0; exit ;;
esac
echo "$(basename "$0") $*" >>"$at/ran"
env | grep '_KEY=\|_URL=' >>"$at/env"
echo hello >hello.txt
echo '{"type":"fake"}'
CLI
cp "$T/bin/codex" "$T/bin/opencode"
cp "$T/bin/codex" "$T/bin/gemini"
# The vendors' and the servers' lists of models.
cat >"$T/bin/curl" <<'CURL'
#!/usr/bin/env bash
config=$(cat) out='' url=''
while [ $# -gt 0 ]; do
  case $1 in -o) out=$2; shift ;; http*) url=$1 ;; esac
  shift
done
echo "$url" >>"$T/calls"
case $url in http://localhost:9*) exit 7 ;; esac
echo '{"data": [{"id": "qwen3-coder"}]}' >"$out"
case $url$config in http://localhost:*) printf 200 ;; *"$KEY"*) printf 200 ;; *) printf 401 ;; esac
CURL
cat >"$T/bin/go" <<'GO'
#!/usr/bin/env bash
echo "go $*" >>"$T/go"
case ${GO_SAYS:-pass} in
  pass) echo '    --- PASS: TestRecordedRuns/codex (0.00s)' ;;
  skip) echo '    --- SKIP: TestRecordedRuns/codex (0.00s)' ;;
  fail) echo '    --- FAIL: TestRecordedRuns/codex (0.00s)'; exit 1 ;;
esac
GO
chmod +x "$T/bin"/*
KEY=$(head -c 24 /dev/urandom | base64 | tr -dc a-zA-Z0-9)
export T KEY HOME=$T/home PATH="$T/bin:$PATH" MANUAL_TTY=$T/tty
unset CODEX_API_KEY OPENAI_API_KEY OPENCODE_API_KEY GEMINI_API_KEY OPENAI_BASE_URL GOOGLE_GEMINI_BASE_URL \
  CODEX OPENCODE GEMINI CODEX_SERVER OPENCODE_SERVER GEMINI_SERVER CODEX_MODEL OPENCODE_MODEL GEMINI_MODEL \
  CODEX_SERVER_KEY OPENCODE_SERVER_KEY GEMINI_SERVER_KEY MANUAL_DIR MANUAL_EVIDENCE MANUAL_STATE
kit() {
  printf "$1" >"$T/tty"
  shift
  out=$("$SH" "$T/repo/hack/manual.sh" "$@" 2>&1)
  rc=$?
}
told() { sed -n "s/^result: //p" "$T/repo/docs/screenshots/manual/harnesses/$1.txt" 2>/dev/null; }
again() { rm -rf "$T/repo/.dev" "$T/repo/docs" "$T/repo/internal" "$T/ran" "$T/env" "$T/go"; }

kit '' list
holds "the list has the sitting, what to install and what it costs" "$out" "npm install -g @opencode/cli@"
holds "  and the money" "$out" "under \$1 for each CLI"

# Nothing there: each check is named and left out.
mv "$T/bin/codex" "$T/bin/opencode" "$T/bin/gemini" "$T/off/"
kit '' preflight harnesses
holds "no codex: left out, with the image's version to install" "$out" "left out codex: no codex on PATH; to have it: npm install -g @openai/codex@9.8.7"
holds "no opencode: left out" "$out" "left out opencode: no opencode on PATH"
holds "no gemini: left out" "$out" "left out gemini-cli: no gemini on PATH"
holds "  and no recording to read" "$out" "left out codex-parser"
lacks "  none of them is a failure" "$out" "MISSING"
mv "$T/off/opencode" "$T/bin/"

# OpenCode alone: Enter for no server and for the model, then the key, then yes.
kit "\n\n$KEY\ny\n" run harnesses
check "the one CLI there is records" "$(told opencode)" pass
check "  and no other has a result" "$(told codex)$(told gemini-cli)$(told codex-parser)" ""
check "  its recording is in the repository" "$(ls "$R")" opencode
holds "  the flags are said before the yes" "$out" "WITHOUT ASKING YOU, as your user:
    opencode run --standalone --auto --format json --title recording --model anthropic/claude-sonnet-5-5"
holds "  the pull request is of this issue" "$out" "git switch -c test/787-manual-harnesses"
holds "  and adds the recording" "$out" "git add docs/screenshots/manual/harnesses internal/agentrunner/testdata/harness/opencode/recorded"
lacks "  the key is in no output or file" "$out$(cat "$T/ran"; find "$T/repo" -type f -exec cat {} +)" "$KEY"
mv "$T/off/codex" "$T/off/gemini" "$T/bin/"

again
kit "\n$KEY\n\n\n\n\n\nn\n" run harnesses
check "a no runs nothing" "$(cat "$T/ran" 2>/dev/null)$(told codex)" skipped
holds "a CLI without a key or server: left out" "$out" "left out gemini-cli: no key and no server were given"
holds "another version than the one written for is said" "$out" "yours is 0.80.0"

again
CODEX_API_KEY=not-the-right-key kit '\n' preflight harnesses codex
holds "a key OpenAI refuses: left out" "$out" "left out codex: the key is refused (401)"
OPENAI_API_KEY=$KEY GEMINI_API_KEY=$KEY kit '\n\ny\ny\ny\n' run harnesses codex gemini-cli codex-parser
check "keys from the environment, two CLIs and the parser" "$(told codex) $(told gemini-cli) $(told codex-parser)" "pass pass pass"
holds "  the parser's test reads the recording" "$(cat "$T/go")" "TestRecordedRuns"
GO_SAYS=skip kit '' run harnesses codex-parser
check "a test that skipped is no pass" "$(told codex-parser)" fail
GO_SAYS=fail kit '' run harnesses codex-parser
check "a parser that can't read it fails" "$(told codex-parser)" fail
holds "  and the recording is to be committed all the same" "$out" "commit the recording all the same"

# A server of the person's own: its address, its model, no key.
again
OPENAI_API_KEY=$KEY kit 'http://localhost:11434/v1\nqwen3-coder\n\ny\n' run harnesses codex
check "a hosted model records" "$(told codex)" pass
lacks "  the vendor's key doesn't go to it" "$(cat "$T/env")" "$KEY"
holds "  and it is said that nothing is billed" "$out" "by calls to your own server"
lacks "  the evidence has no address of it" "$(cat "$T/repo/docs/screenshots/manual/harnesses/codex.txt")" "localhost:11434"
kit '\n' preflight harnesses codex
lacks "  the server is asked for once" "$out" "Enter for the vendor's"
again
kit 'http://localhost:9/v1\nqwen3-coder\n\n' preflight harnesses codex
holds "a server that isn't there: left out" "$out" "left out codex: nothing answers at http://localhost:9/v1"
kit '\n\n' preflight harnesses codex
holds "  and asked for again" "$out" "Enter for the vendor's"

kit '' clean harnesses
holds "clean has nothing to do" "$out" "harnesses makes nothing"
exit $fail
