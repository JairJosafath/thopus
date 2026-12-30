# More harnesses and models

GitHub issue #58, a step of [open-source-launch.md](open-source-launch.md)
(#46). Written 2026-11-10 in a session the owner ran.

## Goal

An Agent runs on the harness and the model its user has: Claude Code, the
OpenAI Codex CLI, OpenCode or the Gemini CLI, on the vendor's API or on a
model the user hosts. Whatever the vendor, no model key enters a sandbox, a
run's tokens and cost are recorded, and a Benchmark compares two harnesses
on the same work.

## Where we stand (main at 7be7d958)

- `Agent.spec.harness` is `claude-code` or `stand-in`
  (`api/v1beta1/agent_types.go`). `internal/agentrunner/job.go` refuses any
  other value, and `cmd/thopus-agent/main.go` picks the agent.
- The runner already works through an interface, `Agent` (`Run`), with
  `UsageReporter` for cost and tokens (`internal/agentrunner/agent.go`). Two
  places ask whether the agent is Claude Code by its Go type: the session
  log (`checkpoint.go`) and whether a session can be resumed (`pause.go`).
  What says "the service is unavailable" is one pattern of Claude's words.
- Three features are Claude Code's own: the session guard that hands a full
  session to a fresh one (`--settings` hooks, the transcript file), the pause
  at a tool boundary (a hook), and the resume of a saved session
  (`--session-id`, `--resume`, the transcript's place under `~/.claude`).
- The model proxy has one upstream (`--upstream`, the chart's
  `agents.modelProxy.upstream`) and two key files, `CLAUDE_CODE_OAUTH_TOKEN`
  and `ANTHROPIC_API_KEY` (`internal/modelproxy`). A sandbox on the shared
  token gets `ANTHROPIC_BASE_URL` and a placeholder token
  (`internal/controller/task_sandbox.go`).
- Only Claude Code reports dollars. A run without them counts in
  `runsWithoutCost` (`model.RunState.Cost`). There is no price table.
- Every prompt tells the agent to read `AGENTS.md`; nothing relies on a
  harness loading a file by itself. The Standards ship `AGENTS.md` and no
  `CLAUDE.md`.
- The agent image installs Claude Code at a pinned version
  (`hack/agent/Dockerfile`).
- Adding an enum value is a compatible change (`test/compat`).

## Decisions, and why

1. **A harness is a name in a table inside `internal/agentrunner`.** Each
   entry builds the `Agent` for a job and says what its CLI prints when the
   service, not the agent, can't go on. What a harness can do beyond one
   call is an interface its agent has or hasn't: report usage, record its
   sessions, be resumed. The runner asks for the interface, never for the
   type. Claude Code is the first entry, moved, not changed; the stand-in is
   the second. Why a table: the API's enum, the runner's check and the
   picking in `thopus-agent` are three lists today, and a fourth harness
   would be three edits to forget one of.
2. **Sessions stay Claude Code's until another harness earns them.** A
   harness without them runs one session to its end: `sessionTokenLimit`
   does nothing for it, a pause stops it between steps and not between tool
   calls, and a run that resumes starts its step again from the checkpoint's
   commit with the handoff note. That is how a custom `THOPUS_AGENT_COMMAND`
   runs today. Codex and OpenCode compact their own context; what we lose
   is the pause mid-step, and the docs say so.
3. **The model proxy takes named upstreams, under `/upstreams/<name>/`.**
   The path without that prefix stays what it is, Anthropic, so no install
   changes. An upstream is a URL, how its key is sent (`bearer`, a header's
   name, or none) and the key's file in the Secret the proxy already
   mounts. One Secret, one key per upstream: the mount, the rotation without
   a restart and the "never copied" rule exist once, and the issue's "each
   with its own Secret" bought nothing more. A name that isn't configured
   answers 404 and forwards nothing. The proxy drops every credential
   header the client sent, whichever upstream it is. A prefix of its own,
   not the first path segment: `/v1/...` is Anthropic's, and a typo must
   not send one vendor's request to another with that vendor's key.
4. **An Agent names its upstream only when it isn't its harness's own.**
   `claude-code` uses the path without a prefix, `codex` the upstream
   `openai`, `gemini-cli` `gemini`. `Agent.spec.upstream` names another:
   `local` for a server in the cluster, say. The operator hands the runner
   one harness-neutral URL, `THOPUS_MODEL_BASE_URL`, and the harness turns it
   into its CLI's own setting. The operator doesn't know the proxy's
   upstreams; a name the proxy lacks fails the run with the proxy's words.
   Checking it at admission would need the operator to read the proxy's
   settings, which nothing asks for yet.
5. **An Agent with a Secret of its own keeps working as today:** every key
   becomes an environment variable and the CLI talks to its vendor
   directly, over the public HTTPS the fence allows. `CODEX_API_KEY` in such
   a Secret is all a Codex Agent needs. The proxy is for the shared key.
6. **A model the user hosts is an upstream, reached through the proxy.**
   The fence keeps a sandbox off private addresses, and that stays. The
   proxy's own egress is open, so `http://ollama.models.svc:11434/v1` as an
   upstream with no key works where the cluster's policy lets the release
   namespace reach it. Codex speaks OpenAI's Responses API, which Ollama,
   vLLM and LiteLLM serve; OpenCode speaks Chat Completions too.
7. **Cost comes from a price table, else from the harness, else it is
   unknown** (the table first since #601: Claude Code reports a made-up cost
   for a model it doesn't know). The table is a setting (the chart's `manager.modelPrices`):
   US dollars per million tokens of input, output, cache read and cache
   write, per model name. A run that reported tokens, on a
   model with a price, gets a cost worked out from them and says so
   (`costEstimated` on the run). A run on a model with no price stays in
   `runsWithoutCost`. No built-in prices: they change, and a wrong number in
   a release is worse than none. An Agent that names no model has no price.
8. **`AGENTS.md` stays the one guide.** Every prompt names it, Codex and
   OpenCode load it by themselves as well, and no Standard grows a second
   file to keep in step.
9. **One agent image carries every harness's CLI, pinned.** The Agent's
   `harness` picks, not its image, so a Benchmark of two harnesses needs no
   second image. The image grows by each CLI.
10. **Codex first, then OpenCode, then the Gemini CLI.** Codex is what the
    comparison names, and its documentation shows its whole event stream.
    OpenCode brings every OpenAI-compatible server, but its `run --format
    json` events are documented only by third parties, and the Gemini CLI's
    docs name its events without showing one.
11. **A harness built from documentation says so.** This session may not
    install or run the CLIs, so Codex's parser is written against the
    stream its documentation shows, and the harness is *experimental* in
    the guide until a person has recorded a real run:
    `hack/record-harness.sh codex` runs the contract's prompts with the real
    CLI and a key and writes the transcripts the tests read. OpenCode and
    the Gemini CLI wait for such a recording before any parser is written.
12. **A person records by a sitting, not by reading a script** (#787).
    `hack/manual.sh run harnesses` asks for a CLI, a key or a server for each of
    the three; what isn't there is named and left out, and the rest runs.
    `hack/record-harness.sh` does the recording and stands on its own. A
    recording is kept whole or not at all: three scenes from one run, with
    `run.txt` beside them (the CLI's version, the model, the command). The
    recorder judges only that the CLI ended well, printed JSON and made the
    file it was asked for; what the events mean is the parser's to say.
13. **The CLI gets a home, a temporary folder and an environment of its own**,
    under `/tmp`: no setting, login, MCP server or variable of the person's
    changes a recording or ends up in it. It isn't a fence, as the CLI runs as the
    person, so the flags that let it act without asking are shown before the
    yes. A login with a subscription is not used: a harness runs on a key.
14. **A recording that names the person is thrown away, not cleaned.** The check
    is for the key (plain, percent-encoded and base64), anything that looks like a credential,
    the home folder's path, the user name, the e-mail address of Git, the
    machine's name and the address of the person's server. An edited recording would no longer be what the CLI
    printed. A user name that is an everyday word is let through with
    `NAME_IS_A_WORD=1`.
15. **OpenCode is OpenCode 2**, `@opencode/cli`. `opencode-ai` is version 1,
    with other settings, and its own documentation points to 2; the recorder refuses it.
    A model the person hosts costs nothing: Ollama for Codex (Responses API)
    and OpenCode (Chat Completions). The Gemini CLI speaks Gemini's API alone,
    which Ollama lacks and LiteLLM serves.
16. **Codex gets its address on the command** (#789), as
    `-c openai_base_url="<proxy>/upstreams/<name>"`, and the variable
    `OPENAI_BASE_URL` is gone: Codex ignores it. A command of the user's
    (`THOPUS_AGENT_COMMAND`) gets the setting too, as it gets `--model`. The
    proxy keeps passing WebSockets through and does not refuse them to save
    an upstream without them its few seconds: whether it has them is the
    upstream's to say. The real pinned CLI is run in CI
    (`TestCodexCLIThroughTheModelProxy`, the *Codex CLI* workflow) and not in
    `make check`, since only the CLI itself shows that it reads its settings
    another way, and a device may not have it.
17. **CI records the CLIs, on a model that runs there** (#787). The owner
    asked for human tests to be automated where they can be, so no person is
    needed: the *Recordings* workflow runs `hack/recording/record.sh` on
    GitHub's hosted runner, which installs the pinned CLIs, Ollama with
    `qwen3.5:2b` and LiteLLM for the Gemini CLI, each checked against a digest,
    and records with no key, no secret and no paid service. The model is the
    smallest tried that does the three scenes with each CLI; `granite4:3b`
    and `qwen3:1.7b` didn't with Codex. At its default temperature it
    sometimes never stopped, so it runs at 0. Two more scenes need no model: a
    server that answers every call 400 (`failed`), or 503 (`unavailable`).
    It runs on demand, such as for a CLI's new pin, and gates nothing: a scene
    needs a small model's right answer.
    This shows **the CLI's format, not what OpenAI's or Google's own servers
    answer**, so it replaces decision 11's condition for writing a parser and
    ends "experimental", which meant a parser nobody had held to the CLI; the
    status page keeps all three at "tested against fakes", as no run has
    met a vendor. The model strays often: with the
    Gemini CLI it once ended without a word and once said "Got it" in place of
    the verdict. So a scene whose answer isn't the one its prompt asks for is run
    again, five times at most, each in a new folder: the CLI tells the model where
    it is, and at temperature 0 Codex's change scene went wrong the same way each
    time in one folder (5 of 5), and right in new ones (19 of 19). The
    recordings show how a CLI prints an answer, and nothing about how often such
    a model gives it. They are committed as they came.
18. **OpenCode gets the proxy as a provider in its configuration**,
    `OPENCODE_CONFIG_CONTENT`: provider `thopus`, OpenAI-compatible, with the
    Agent's one model. So an Agent's `model` is the upstream's name for it on
    the shared key, and OpenCode's `provider/model` on a Secret of its own.
    OpenCode has no default model, so the API asks for one (CEL). It runs with
    a title, as it otherwise asks the model for one in a call no event shows.
19. **The Gemini CLI gets a home of its own on the proxy**, a temporary
    `GEMINI_CLI_HOME` whose settings name the login by API key: with
    `GOOGLE_GEMINI_BASE_URL` alone it picks a login that it refuses. Its
    system-defaults file was the first choice, and the real CLI skips one that
    root doesn't own. An Agent whose `env` sets `GEMINI_CLI_HOME` keeps its own.
    The CLI reads `GEMINI.md` and not `AGENTS.md` by itself, so its prompt
    asks for the read. Google steers unpaid users to Antigravity, but the CLI
    still takes API keys, which is all a harness uses, so step 7 was worth it.
20. **The agent image turns the CLIs' updates and usage reports off.** Left alone, a
    headless Gemini CLI sends usage to `play.googleapis.com`, and Codex sends
    metrics to `ab.chatgpt.com` and downloads its list of plugins. From 0.180.0
    on it also asks that host for its feature flags (Statsig), metrics off or
    not; `features.statsig_gates = false` turns that off. Neither CLI has a
    variable for it, so the image has their settings in `/etc`
    (`hack/agent/harnesses/etc`). `TestCLIsCallNothingButTheModel` runs the three
    CLIs with those settings and the model proxy's, on a network that notes every
    other call: none is made. It has the settings in the CLI's home, as `/etc` is
    root's; that the CLIs read them in `/etc` was seen once, by hand.

## Steps

Each is an issue under #58.

1. **The harness table.** `agentrunner.Harnesses`, `AgentFor(job)`, the
   three capability interfaces, Claude's code in a file of its own, and a
   contract test every harness passes on a stand-in CLI: a change, a
   review's verdict, a `Blocked:` line, a failed call, an unavailable
   service, usage. No behaviour changes.
2. **Named upstreams in the model proxy.** `--named-upstream`, the chart's
   `agents.modelProxy.upstreams`, the kustomize copy. Tests: a second
   upstream's key added and never returned, the client's credential
   headers dropped, an unconfigured name refused, a rotated key read.
3. **The price table.** `model.Prices`, the manager's flag, the chart's
   value, `costEstimated`, and the UI's mark on an estimated cost.
4. **The `codex` harness**, experimental: the enum, the command and the
   parser, `THOPUS_MODEL_BASE_URL`, the sandbox's settings for the shared
   key, the CLI in the image, `hack/record-harness.sh`.
5. **`Agent.spec.upstream`**, and the guide's page for a model the user
   hosts.
6. **The `opencode` harness**, after a recorded run.
7. **The `gemini-cli` harness**, after a recorded run.
8. **A Benchmark sample** of `claude-code` and `codex` variants, the
   comparison's two rows, and `docs/design.md`, "Agents and Tasks" and "The
   fence", as each step lands.

## Progress

| Step | State |
| --- | --- |
| 1. The harness table | built: `internal/agentrunner/harness.go`, Claude's code in `claude.go` and the stand-in's in `standin.go`, moved as they were; `TestEveryHarnessMeetsTheContract`, `TestAgentFor`, and `TestTheHarnessEnumIsTheRunnersTable` in `internal/controller` |
| 2. Named upstreams | built: `modelproxy.ParseUpstream`, `NewWithUpstreams`, `--named-upstream` on `cmd/model-proxy`, tests in `upstreams_test.go`; the chart's `agents.modelProxy.upstreams` (`openai` and `gemini` by default, a bad name or URL fails the render), the same two in `config/model-proxy`, `TestModelProxyNamedUpstreams` in `test/chart`, and "The fence" in the design |
| 3. The price table | built: `model.Prices`, `ParsePrice` and `RunState.Priced` (`internal/model/prices.go`), the manager's `--model-price`, the chart's `manager.modelPrices` (none by default), `costEstimated` on a Task's run, and the Task page's "estimated from tokens"; tests: `TestParsePrice`, `TestPricesEstimate`, `TestRunStatePriced`, the envtest "works out a run's cost from its tokens…", `TestModelPrices` in `test/chart`, and `describeCost` in the UI |
| 4. The `codex` harness | built, and held to a recorded run since #787 (decision 17): `CodexAgent` and its parser in `internal/agentrunner/codex.go`, transcripts in `testdata/harness/codex/` written from the documentation, `codex` in the API's enum, `THOPUS_MODEL_BASE_URL` set by the operator for a sandbox on the shared key and turned into the setting `openai_base_url` (`-c`, decision 16) with a placeholder `CODEX_API_KEY`, `@openai/codex` 0.173.0 in `hack/agent/Dockerfile`, `hack/record-harness.sh` (and its shell test) and `TestRecordedRuns`, the guide's "Codex instead of Claude Code" |
| 5. `Agent.spec.upstream` | built: the field (a DNS label; refused with `stand-in` and `external` by CEL), `THOPUS_MODEL_UPSTREAM` on a sandbox on the shared key, Codex's and Claude Code's base URL on that upstream, the guide's "A model you host"; tests: `TestCodexProxy`, `TestClaudeProxyEnv`, the envtests of the shared-key sandbox and of the field's rules |
| 6. The `opencode` harness | built (#787): `OpenCodeAgent` in `internal/agentrunner/opencode.go`, its transcripts and its recording in `testdata/harness/opencode/`, `opencode` in the API's enum with a rule that it names a model, `@opencode/cli` 2.6.7 in the agent image; tests: the contract, `TestRecordedRuns`, `TestOpenCodeTokens`, `TestOpenCodeProxy`, `TestOpenCodeUnavailable`, and `TestCLIsThroughTheModelProxy` on the real CLI |
| 7. The `gemini-cli` harness | built (#787): `GeminiAgent` in `internal/agentrunner/gemini.go`, the same files and tests, `@google/gemini-cli` 0.74.1 in the agent image |
| 8. A Benchmark of two harnesses | built: `config/samples/webshop/benchmark-harnesses.yaml` (Agent `implementer-codex` and Benchmark `implementer-harnesses`, `claude-code` against `codex` with the same reviewer), the comparison's harness and model rows, and the design's "Agents and Tasks" and "The fence" (steps 2, 4 and 5) |

Found on the way:

- The proxy drops four credential headers on every request now, the
  default upstream included: `Authorization`, `X-Api-Key`, `X-Goog-Api-Key`
  and `Api-Key`. It dropped the first two before.
- A request for an upstream's root, `/upstreams/local`, reaches the
  upstream as `/v1/`, with the slash Go's reverse proxy adds.
- The chart's default upstreams are `openai` (bearer, key `OPENAI_API_KEY`)
  and `gemini` (header `x-goog-api-key`, key `GEMINI_API_KEY`), the two the
  harnesses of decision 4 name, so a Codex Agent works on the shared Secret
  once that key is in it; without the key those paths answer 503 and the
  Anthropic path is unchanged. The chart checks each entry's name and URL
  the way the proxy does, so a typo fails `helm install`, not the pod.
- A price is per model name, as an Agent's `spec.model` gives it. An Agent
  that names no model has no price, though its CLI picks one: the run
  doesn't say which. A cost estimated from tokens counts toward a Crew's
  `taskBudgetUSD` like a reported one; the Task's own total keeps no mark,
  and its page says how many of its runs were estimated.
- Codex's `input_tokens` counts the cached input too, as OpenAI's API
  does; the run's `input` is what wasn't cached and `cacheRead` the rest,
  so a price applies to each once. A turn's whole input is its prompt, the
  run's `largestSession`.
- The `CODEX_API_KEY` placeholder is set only when the sandbox has neither
  it nor `OPENAI_API_KEY`: an Agent on a Secret of its own and the proxy at
  once (which the operator doesn't make today) keeps its own key.
- `TestRecordedRuns` reads `testdata/harness/<name>/recorded/`, which
  `hack/record-harness.sh` writes, and skips a harness with none: the
  `Done when` line "a Task run on Codex records its tokens" was held by the
  documentation's stream until #787 recorded one.
- `Agent.spec.upstream` is passed only to a sandbox on the shared key; an
  Agent on a Secret of its own calls its vendor directly, as decision 5 has
  it. Claude Code takes an upstream too, by `ANTHROPIC_BASE_URL` on that
  upstream, for an Anthropic-compatible server such as LiteLLM.
- This session was refused the installing of the Codex and OpenCode CLIs,
  which is what decision 11 is written from.
- The session of #787 could install them, and ran the three recipes with Codex
  0.179.0, OpenCode 2.6.7 and the Gemini CLI 0.74.1 on a stand-in for the
  model's server, without a key: each CLI took its flags, made the file, and
  was recorded. That shows the recipes work, not what a real model's run
  prints, so nothing of it was kept.
- **Codex 0.179.0 ignores `OPENAI_BASE_URL`**, which `codexProxyEnv` sets to
  reach the model proxy: it called `api.openai.com` with the placeholder key.
  The setting `openai_base_url` (`-c openai_base_url="..."`) reached the
  stand-in, which is also what Codex's documentation names. So a Codex Agent on the shared key, or on
  `upstream`, couldn't work as first built. #789 fixed it (decision 16).
- What #789 saw with the real CLI 0.179.0, through the real proxy, on a stand-in for OpenAI: Codex
  opens a WebSocket first, and the proxy passes it on with the upstream's key and without the
  placeholder, so the proxy needed no change. An upstream that answers the WebSocket `426` gets the
  turn over plain HTTP at once; one that answers `404` or `405` is asked 7 times first, about 7
  seconds a run. A WebSocket cut in its turn, as a restart of the proxy cuts it, is opened again and
  the turn sent again. The tokens are reported the same each way.
- With `GOOGLE_GEMINI_BASE_URL` set, the Gemini CLI 0.74.1 picks a login that
  it then refuses (exit 41), unless its settings name
  `security.auth.selectedType: gemini-api-key`. Step 7 needs that for the proxy.
- The Gemini CLI's documentation says that Antigravity CLI replaced it on
  2026-06-18 for the unpaid tier and Google One. It still documents API keys.
  Decision 19 has why step 7 was built all the same.

## Done when

- `make check` passes after each step, and the design says what main does.
- Every harness in the enum passes the contract test, and the table, the
  enum and the runner's check can't disagree (a test reads all three).
- The proxy's tests show no credential of one upstream sent to another.
- A Task run on Codex records its tokens, and a cost when its model has a
  price.
- The guide says how to run an Agent on Codex and on a hosted model, and
  marks what nobody has run.

## Where it ended

All eight steps are built. Every harness in the enum passes the contract, and
Codex, OpenCode and the Gemini CLI are held to recorded runs of the real CLIs
([the parsers on them](../screenshots/harness-recordings.txt)). Of "Done
when", "a Task run on Codex records its tokens" holds on a recording, a
small model's, and not on a Task in a cluster.

## Not tested, and who can

No CLI has called its vendor's own service, and no Task has run on one: no
agent has a key, and agents touch no cluster. What a vendor's server says that
a small model doesn't (its own words for a limit, a refusal, a cached prompt)
is from its documentation and the CLI's program.

- A person with a key for any of the three CLIs: `hack/manual.sh run harnesses`
  ([Checks by hand](../dev/manual-checks.md#record-what-the-agent-clis-print)),
  then the pull request it prints.
- A person with a cluster: `config/samples/webshop/benchmark-harnesses.yaml`
  runs the comparison, on a real key, at a cost.
- A person with a cluster: one Task on a `harness: codex` Agent on the
  shared Secret with `OPENAI_API_KEY` in it, which shows the proxy's `openai`
  upstream, Codex's `openai_base_url` and the run's tokens end to end; the same for
  `opencode`, and for `gemini-cli` with `GEMINI_API_KEY`.
