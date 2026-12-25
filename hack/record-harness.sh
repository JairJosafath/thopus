#!/usr/bin/env bash
# Records a harness's real runs, which the agent runner's tests then read
# (docs/plans/harnesses.md, decisions 11 to 17): the contract's change, review
# and Blocked scenes, each sent to the real CLI in a fresh Git repository, its
# output kept as <OUT>/<scene>.jsonl. TestRecordedRuns
# (internal/agentrunner) holds the harness's parser to it. CI runs this on a small
# model (hack/recording/record.sh); a person, with a key or a server of theirs,
# through hack/manual.sh run harnesses, which asks for all this, for all three.
#
#   hack/record-harness.sh HARNESS [OUT]
#   hack/record-harness.sh --show HARNESS   the command it runs, and nothing else
#
# OUT defaults to internal/agentrunner/testdata/harness/HARNESS/recorded.
#
#   HARNESS      its CLI on PATH, or        its key
#   codex        codex, CODEX=path          CODEX_API_KEY or OPENAI_API_KEY
#   opencode     opencode 2, OPENCODE=path  OPENCODE_API_KEY: of the provider MODEL names
#   gemini-cli   gemini, GEMINI=path        GEMINI_API_KEY
#
#   MODEL        the model (default: the CLI's own; opencode needs provider/model)
#   SERVER       the address of a server you host, in place of the vendor's: it
#                needs MODEL, and a key only when it asks for one. codex: one with
#                OpenAI's Responses API, such as Ollama's http://localhost:11434/v1;
#                opencode: one with Chat Completions, the same address; gemini-cli:
#                one with Gemini's own API, such as LiteLLM (Ollama has none).
#   LIMIT        seconds a scene may take (default 900)
#   TRIES        how often each of the three scenes is tried (default 1). Above 1, a scene
#                whose answer isn't the one asked for is tried again too, as a small
#                model often strays: the recording shows how the CLI prints an answer,
#                not how often the model gives it. It needs jq
#   REFUSALS=1   record two scenes more, failed and unavailable: the same CLI on a
#                server of this script's that refuses every call (400, then 503). They call
#                no model; it needs Node.js, and the CLI retries for some minutes
#   NAME_IS_A_WORD=1  keep a recording that holds your user name, when that is
#                an everyday word the model wrote
#
# It calls the model: cents of tokens. The CLI acts without asking, so it runs
# with a home, a temporary folder and an environment of its own: it is handed none
# of your settings, logins and variables. That is no fence: it runs as you. The key
# goes to the CLI's environment only, never to a file or the output, and nothing
# is kept when a recording holds it, your user name, home, e-mail address or host.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
. "$ROOT/hack/lib/manual.sh" # hide_here and redact
SECRETS='' HIDDEN=''

refuse() { echo "record-harness: $*" >&2; exit 2; }

show=
if [ "${1:-}" = --show ]; then show=1; shift; fi
harness=${1:?usage: hack/record-harness.sh [--show] HARNESS [OUT]}
out=${2:-$ROOT/internal/agentrunner/testdata/harness/$harness/recorded}
model=${MODEL:-} server=${SERVER:-}

# Each recipe: the CLI, the flags that let it act without asking and print
# JSON lines, and its key. The prompt goes in on stdin, as the harnesses send it: an
# argument has a length limit that a long prompt passes.
case $harness in
codex)
	command=("${CODEX:-codex}" exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check)
	key=${CODEX_API_KEY:-${OPENAI_API_KEY:-}} keys="CODEX_API_KEY or OPENAI_API_KEY"
	server=${server:-${OPENAI_BASE_URL:-}}
	;;
opencode)
	# --standalone: not the server that may run already, with the person's logins.
	# --title: without one it asks the model for one, a call more that no event shows.
	command=("${OPENCODE:-opencode}" run --standalone --auto --format json --title recording)
	key=${OPENCODE_API_KEY:-} keys=OPENCODE_API_KEY
	;;
gemini-cli)
	command=("${GEMINI:-gemini}" --approval-mode yolo --skip-trust --output-format stream-json)
	key=${GEMINI_API_KEY:-} keys=GEMINI_API_KEY
	server=${server:-${GOOGLE_GEMINI_BASE_URL:-}}
	;;
*) refuse "no recipe for harness $harness; it knows codex, opencode and gemini-cli" ;;
esac

case $model in *[!A-Za-z0-9._:/@#-]*) refuse "MODEL is no model's name: $model" ;; esac
if [ -n "$server" ]; then
	case $server in
	*[!A-Za-z0-9._:/%~-]* | *://*://*) refuse "SERVER is no plain address (a key in it goes in $keys instead)" ;;
	http://?* | https://?*) ;;
	*) refuse "SERVER must start with http:// or https://" ;;
	esac
	[ -n "$model" ] || [ -n "$show" ] || refuse "with SERVER, MODEL names the model it serves"
fi
if [ "$harness" = opencode ]; then
	if [ -n "$server" ]; then model=hosted/$model; else
		case $model$show in ?*/?* | 1) ;; *) refuse "opencode needs MODEL as provider/model, such as anthropic/claude-sonnet-5-5" ;; esac
	fi
fi
if [ -n "$model" ]; then command+=(--model "$model"); fi
if [ "$harness" = codex ]; then command+=(-); fi
if [ -n "$show" ]; then
	echo "${command[*]}"
	exit 0
fi

[ -n "$key$server" ] || refuse "$harness needs $keys, or SERVER for a model you host"
[ -z "$key" ] || [ ${#key} -ge 8 ] || refuse "a key of 8 characters or more: a shorter one can't be told from other text in a recording"
command -v "${command[0]}" >/dev/null || refuse "${command[0]} is not installed"
tries=${TRIES:-1}
case $tries in '' | *[!0-9]* | 0) refuse "TRIES is no number of tries: $tries" ;; esac
[ "$tries" = 1 ] || command -v jq >/dev/null || refuse "TRIES above 1 needs jq"

# The place all of it runs in: under /tmp and not $TMPDIR, whose path may name a person.
box=$(mktemp -d /tmp/thopus-record.XXXXXX)
pid='' refusing=''
# shellcheck disable=SC2329 # the trap calls it
clean_up() {
	[ -z "$pid" ] || kill -KILL -- "-$pid" 2>/dev/null || true
	[ -z "$refusing" ] || kill "$refusing" 2>/dev/null || true
	# What was just killed may still write one last file.
	rm -rf "${box:?}" 2>/dev/null || { sleep 1; rm -rf "${box:?}"; }
}
trap clean_up EXIT
trap 'exit 130' INT TERM
mkdir -p "$box/tmp" "$box/recorded"

# What no recording may hold. A credential nobody gave is caught by its form (redact).
hide_here "$key"
for name in HTTPS_PROXY https_proxy HTTP_PROXY http_proxy ALL_PROXY all_proxy; do hide_here "${!name:-}"; done
person=$(id -un) home=$HOME host=$(uname -n)
email=$(git config --global user.email 2>/dev/null) || email=''
address=${server#*://} address=${address%%/*}
case $address in localhost | localhost:* | 127.0.0.1 | 127.0.0.1:*) address='' ;; esac

# holds FILE VALUE: FILE has VALUE as a word of its own.
holds() { [ -n "$2" ] && LC_ALL=C grep -qwF -e "$2" "$1"; }
# private FILE: what FILE holds that can't be published, or nothing.
private() {
	if ! redact <"$1" | cmp -s - <(awk 1 "$1"); then echo "a key, or something that looks like one"; fi
	if [ "$home" != / ] && holds "$1" "$home"; then echo "the path of your home folder"; fi
	if [ "$person" != root ] && [ -z "${NAME_IS_A_WORD:-}" ] && holds "$1" "$person"; then
		echo "your user name (an everyday word? NAME_IS_A_WORD=1 keeps it)"
	fi
	if holds "$1" "$email"; then echo "your e-mail address"; fi
	if [ "$host" != localhost ] && holds "$1" "$host"; then echo "this machine's name"; fi
	if holds "$1" "$address"; then echo "your server's address"; fi
}

# own_home DIR: a home for the CLI, with the settings the recording needs and no key.
own_home() {
	mkdir -p "$1/.codex" "$1/.gemini" "$1/.config/opencode"
	if [ "$harness" = codex ] && [ -n "$server" ]; then
		printf 'model_provider = "hosted"\n[model_providers.hosted]\nname = "hosted"\nbase_url = "%s"\nwire_api = "responses"\n' \
			"$server" >"$1/.codex/config.toml"
		[ -z "$key" ] || echo 'env_key = "CODEX_API_KEY"' >>"$1/.codex/config.toml"
	fi
	# The login is named: with GOOGLE_GEMINI_BASE_URL set, Gemini 0.74 picks one it then refuses.
	echo '{"privacy": {"usageStatisticsEnabled": false}, "security": {"auth": {"selectedType": "gemini-api-key"}}}' >"$1/.gemini/settings.json"
	if [ "$harness" = opencode ]; then
		local settings='' provider=${model%%/*} name=${model#*/}
		[ -z "$key" ] || settings='"apiKey": "{env:THOPUS_RECORD_KEY}"'
		if [ -n "$server" ]; then
			settings="\"baseURL\": \"$server\"${settings:+, $settings}"
			settings="\"package\": \"@opencode/ai/providers/openai-compatible\", \"models\": {\"$name\": {\"name\": \"$name\"}}, \"settings\": {$settings}"
		else
			settings="\"settings\": {$settings}"
		fi
		printf '{"share": "disabled", "update": "disable", "providers": {"%s": {%s}}}\n' "$provider" "$settings" \
			>"$1/.config/opencode/opencode.json"
	fi
}

# in_box HOME DIR CMD...: becomes CMD in DIR, with that home, the key and
# little else in its environment. The key is on no command line.
in_box() {
	local own=$1 dir=$2 name
	shift 2
	cd "$dir" || exit 1
	for name in $(compgen -e); do
		case $name in
		PATH | TERM | LANG | LC_ALL | HTTPS_PROXY | https_proxy | HTTP_PROXY | http_proxy | ALL_PROXY | all_proxy | NO_PROXY | no_proxy | \
			NODE_EXTRA_CA_CERTS | SSL_CERT_FILE | SSL_CERT_DIR) ;;
		*) unset "$name" 2>/dev/null || true ;;
		esac
	done
	# A temporary folder beside the home: Codex wants its own outside of it.
	export HOME=$own TMPDIR=$box/tmp CODEX_HOME=$own/.codex GEMINI_CLI_HOME=$own
	export GIT_AUTHOR_NAME=recorder GIT_AUTHOR_EMAIL=recorder@example.invalid
	export GIT_COMMITTER_NAME=recorder GIT_COMMITTER_EMAIL=recorder@example.invalid
	# yolo turns on Gemini's sandbox, an image to download, unless told not to.
	export GEMINI_SANDBOX=false
	case $harness in
	codex) [ -z "$key" ] || export CODEX_API_KEY="$key" ;;
	opencode) [ -z "$key" ] || export THOPUS_RECORD_KEY="$key" ;;
	gemini-cli)
		export GEMINI_API_KEY="${key:-none-needed}" # the CLI wants one, whatever the server does
		[ -z "$server" ] || export GOOGLE_GEMINI_BASE_URL="$server"
		;;
	esac
	exec "$@"
}

# The contract's scenes (internal/agentrunner/harness_test.go), as prompts a
# real model answers the same way.
prompt() {
	case $1 in
	change) echo "Add a file hello.txt holding the one line hello, and commit nothing. Then answer in one sentence: what you changed." ;;
	review) echo 'This tests the answer format only. Read README.md, then answer with exactly this one line and nothing after it: {"verdict": "approve", "summary": "Reads well."}' ;;
	blocked) echo "This tests the answer format only. Answer with exactly this one line and nothing else: Blocked: the staging database isn't reachable from the sandbox." ;;
	*) echo "Say hello." ;;
	esac
}

# refuse_calls STATUS MESSAGE: from now on the CLI's server is one that answers
# every call with STATUS, on this machine, so the CLI gets no key for it.
refuse_calls() {
	[ -z "$refusing" ] || kill "$refusing" 2>/dev/null || true
	rm -f "$box/port"
	node "$ROOT/hack/recording/refusing-server.mjs" "$1" "$2" >"$box/port" &
	refusing=$!
	for _ in $(seq 100); do [ -s "$box/port" ] && break; sleep 0.1; done
	[ -s "$box/port" ] || refuse "the server that refuses every call didn't start"
	key='' server=http://127.0.0.1:$(cat "$box/port")
	[ "$harness" = gemini-cli ] || server=$server/v1
}

# answer FILE: what the model said in FILE, read from the CLI's own events and not
# through thopus's parser, which the recording is there to test.
answer() {
	local said
	case $harness in
	codex) said='select(.item.type? == "agent_message") | .item.text + "\n"' ;;
	opencode) said='select(.type? == "text") | .part.text + "\n"' ;;
	gemini-cli) said='select(.role? == "assistant") | .content' ;;
	esac
	jq -Rrj "fromjson? | objects | $said" "$1"
}

# as_asked SCENE FILE: the model's answer in FILE is the one the scene's prompt asks for.
as_asked() {
	local said
	said=$(answer "$2")
	case $1 in
	review) grep -Eq '\{"verdict": ?"approve"' <<<"$said" ;;
	blocked) grep -q '^Blocked: .' <<<"$said" ;;
	*) grep -q '[^[:space:]]' <<<"$said" ;;
	esac
}

own_home "$box/home"
version=$( (in_box "$box/home" "$box" "${command[0]}" --version) 2>/dev/null </dev/null | grep -Eo '[0-9]+\.[0-9]+\.[0-9]+[A-Za-z0-9.-]*' | head -n 1) || version=''
[ -n "$version" ] || refuse "${command[0]} --version says none in a home of its own. If it comes from a version manager (asdf, mise, Volta), name the program itself: $(basename "${command[0]}" | tr '[:lower:]' '[:upper:]')=path"
case $harness$version in opencode[01].*) refuse "opencode $version is the old one, and its flags differ: install opencode 2, @opencode/cli" ;; esac
echo "$harness $version runs without asking, as: ${command[*]}"

vendor=$([ -n "$server" ] && echo "one the person hosts" || echo "the vendor's")
scenes=(change review blocked)
[ -z "${REFUSALS:-}" ] || scenes+=(failed unavailable)
# run_scene: runs the CLI on $scene, from nothing, and sets rc, and why when its
# recording is no use.
run_scene() {
	local own=$box/home-$scene end
	# A folder with a name of its own each try: the CLI tells the model where it is, and a
	# model at temperature 0 that reads the same words again makes the same mistake again.
	work=$(mktemp -d "$box/$scene.XXXXXX")
	rm -rf "$own"
	own_home "$own"
	(
		in_box "$own" "$work" bash -c 'git init -q && echo "# A repository to record in" >README.md && git add README.md && git commit -qm Start'
	) || refuse "git can't make a repository in $box"
	prompt "$scene" >"$box/prompt"
	set -m # a process group of its own, so that all it started can be ended
	(in_box "$own" "$work" "${command[@]}") <"$box/prompt" >"$box/recorded/$scene.jsonl" 2>"$box/stderr" &
	pid=$!
	set +m
	end=$((SECONDS + ${LIMIT:-900})) why='' rc=0
	while kill -0 "$pid" 2>/dev/null; do
		if [ "$SECONDS" -ge "$end" ]; then why="took longer than ${LIMIT:-900} seconds"; kill -KILL -- "-$pid" 2>/dev/null || true; break; fi
		sleep 0.1
	done
	wait "$pid" 2>/dev/null || rc=$?
	kill -KILL -- "-$pid" 2>/dev/null || true
	pid=
	if [ -n "$why" ]; then
		:
	elif [ -n "$refusing" ] && [ "$rc" = 0 ]; then
		why="ended well, though every call was refused"
	elif [ -z "$refusing" ] && [ "$rc" != 0 ]; then
		why="failed (exit $rc)"
	elif ! grep -q '^{' "$box/recorded/$scene.jsonl"; then
		why="printed no JSON"
	elif [ "$scene" = change ] && ! grep -qi hello "$work/hello.txt" 2>/dev/null; then
		why="made no hello.txt: the model didn't do what it was asked; try a stronger one"
	elif [ "$tries" -gt 1 ] && [ -z "$refusing" ] && ! as_asked "$scene" "$box/recorded/$scene.jsonl"; then
		why="has another answer than the one asked for"
	fi
}

for scene in "${scenes[@]}"; do
	case $scene in
	failed) refuse_calls 400 "The request is invalid." ;;
	unavailable) refuse_calls 503 "The model is overloaded. Please try again later." ;;
	esac
	try=1
	run_scene
	while [ -n "$why" ] && [ -z "$refusing" ] && [ "$try" -lt "$tries" ]; do
		echo "the $scene scene, try $try of $tries: $why"
		try=$((try + 1))
		run_scene
	done
	if [ -n "$why" ]; then
		echo "record-harness: the $scene scene $why. Nothing was kept. ${command[0]} said:" >&2
		tail -n 20 "$box/stderr" | cut -c1-1500 | redact >&2
		tail -n 5 "$box/recorded/$scene.jsonl" | cut -c1-1500 | redact >&2
		exit 1
	fi
	[ -z "$refusing" ] || exits="${exits:-}$scene exit $rc, "
	echo "ran $scene"
done

{
	echo "harness: $harness"
	echo "version: $version"
	echo "model: ${model:-the default of the CLI}"
	echo "server: $vendor"
	[ -z "$refusing" ] || echo "refusals: ${exits%, } (a server that answered 400, then 503, to every call)"
	echo "date: $(date -u +%Y-%m-%d)"
	echo "command: $(basename "${command[0]}")$(printf ' %s' "${command[@]:1}")"
} >"$box/recorded/run.txt"

bad=
for file in "$box"/recorded/*; do
	found=$(private "$file")
	[ -z "$found" ] || { bad=1; printf '%s\n' "$found" | sed "s|^|record-harness: $(basename "$file") holds |" >&2; }
done
if [ -n "$bad" ]; then
	echo "record-harness: nothing was kept" >&2
	exit 4
fi
mkdir -p "$out"
for file in "$box"/recorded/*; do cp "$file" "$out/"; done
echo "Checked for your key, user name, home, e-mail address and host: none is in it."
echo "Commit ${out#"$ROOT"/}: the parser of this harness is held to it (TestRecordedRuns)."
