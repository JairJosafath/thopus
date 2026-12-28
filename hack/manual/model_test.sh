#!/usr/bin/env bash
# Tests the sitting model on faked kubectl and Claude Code: no cluster, no
# key. Run: hack/manual/model_test.sh
. "$(dirname "$0")/fake_test_lib.sh"
fakes model
MODEL_KEY=sk-ant-oat$(head -c 24 /dev/urandom | base64 | tr -d '/+=\n')
export MODEL_KEY LOADED=Task LOG="Resuming the round's session" FIXED=ABCDEFGH MCP='[]'
cat >"$T/kubectl.sh" <<'SH'
crd() { echo '{"spec":{"versions":[{"schema":{"openAPIV3Schema":{"properties":{"spec":{"properties":{"approach":{},"crewDefaults":{}}}}}}}]}}'; }
case $words in
  *" get crd "*) crd; exit ;;
  *" create secret "*) cat >"$T/key"; exit ;;
  *" get agent."*) echo '{"apiVersion":"v","kind":"Agent","metadata":{"name":"x","uid":"1"},"spec":{"model":"the-model"}}'; exit ;;
  *" get pods "*) echo '{"items":[{"metadata":{"name":"impl"},"status":{"phase":"Running"}},{"metadata":{"name":"review"},"status":{"phase":"Running"}}]}'; exit ;;
  *" logs "*) echo "$LOG"; exit ;;
  *" exec -i "*) cat >"$T/probe.sh"
    echo "FLAG Read,Agent"
    echo '{"type":"system","subtype":"init","claude_code_version":"2.1.333","tools":["'"$LOADED"'","Read"],"mcp_servers":'"$MCP"',"slash_commands":["init"]}'
    echo '{"type":"result","total_cost_usd":0.01}'; exit ;;
  *" exec "*) echo CODEWORD=ABCDEFGH; exit ;;
  *" get task.factory.thopus.io/thopus-manual-lean"*) echo '{"status":{"phase":"Merged","pullRequest":4,"runs":[{"round":1,"role":"implementer","approach":"lean","model":"the-model","costMilliUSD":1200},{"round":1,"role":"reviewer","costMilliUSD":300}]}}'; exit ;;
  *" get units."*) echo '{"items":[{"metadata":{"name":"clock"},"spec":{"problemRef":{"name":"thopus-manual-app"}}}'
    ! grep -q ' patch problem' "$T/calls" || echo ',{"metadata":{"name":"clock-http"},"spec":{"problemRef":{"name":"thopus-manual-app"}}}'
    echo ']}'; exit ;;
  *" get crew."*) echo '{"spec":{"approval":[{"require":"Person"}]}}'; exit ;;
  *" get tasks."*) echo '{"items":[{"spec":{"problemRef":{"name":"thopus-manual-app"}},"status":{"runs":[{"costMilliUSD":2500}]}}]}'; exit ;;
esac
SH
cat >"$T/curl.sh" <<'SH'
case $url in
  */pulls/4) echo '{"head":{"sha":"abc"}}'; exit ;;
  */contents/FIXED.md*) printf '{"content":"%s"}' "$(printf '%s\n' "$FIXED" | base64)"; exit ;;
esac
SH
up
kit '' run model
check "lean passes" "$(evidence lean)" pass
holds "with what the Task cost" "$out" 'the Task cost $1.5'
holds "and each look" "$out" 'this look cost $0.01'
check "later-part passes" "$(evidence later-part)" pass
holds "on the part added later" "$out" "the later part clock-http asks for a person"
holds "with what the plans cost" "$out" 'the plans cost $2.5'
check "the key goes in on stdin" "$(cat "$T/key")" "$MODEL_KEY"
holds "a token under a token's name" "$(calls)" "--from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin"
lacks "the key is on no command line" "$(calls)" "$MODEL_KEY"
lacks "nor in the evidence" "$(cat "$T"/evidence/model/*)" "$MODEL_KEY"
lacks "nor kept" "$(cat "$T"/state/model/kept)" "$MODEL_KEY"
holds "the Agents are lean" "$(cat "$T/applied")" '"approach": "lean"'
only_ours

# The look into the sandbox, run as the sandbox's shell would, on a fake claude.
cat >"$T/bin/claude" <<'SH'
#!/usr/bin/env bash
echo "claude config=$CLAUDE_CONFIG_DIR $*"
SH
if [ -d /proc/self ]; then
  sed -i.bak "s|/tmp/thopus-manual|$T/look|" "$T/probe.sh"
  sh -c 'sleep 20; : "$@"' agent --tools Read,Grep & agent=$!
  got=$(PATH=$T/bin:$PATH sh -s <"$T/probe.sh" 2>&1)
  kill "$agent"
  holds "it finds the flags of the agent at work" "$got" "FLAG Read,Grep"
  holds "and asks with them, on a config of its own" "$got" "config=$T/look/config -p Answer with the word ok."
  check "the settings it plants are JSON" "$(jq -r .outputStyle "$T/look/config/settings.json")" thopus-manual
fi

LOADED=WebSearch kit '' run model lean
check "a tool that lean doesn't name fails" "$(evidence lean)" fail
MCP='[{"name":"thopus-manual"}]' kit '' run model lean
check "an MCP server that loads fails" "$(evidence lean)" fail
LOG="Resuming the round's session
Starting a fresh session: Claude Code can't resume the round's" kit '' run model lean
check "a fallback fails, and is said" "$(evidence lean)" fail
# A loaded machine writes curl's config late: the fake must wait for it (#868).
cat >"$T/late.sh" <<'SH'
case $0 in */manual.sh) printf() { if [ "$1" != -v ] && [ -p /dev/stdout ]; then sleep 0.1; fi; builtin printf "$@"; } ;; esac
SH
BASH_ENV=$T/late.sh kit '' run model lean
check "a config written late is read" "$(evidence lean)" pass
FIXED=UNKNOWN kit '' run model lean
check "a session that forgot fails" "$(evidence lean)" fail
lacks "and not on a port the last run left open" "$out" "is taken"
exit $fail
