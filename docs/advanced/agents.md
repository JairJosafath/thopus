# Agents from files

For people who know Kubernetes, at your own risk. [Models](../guides/models.md) changes agents and adds model servers in the UI. Here is the
same from files, with the prices of the big providers' models, and a key that one project alone can use.

## What you need

For chart settings, `helm`, `jq` and the installed version:

```sh
VERSION=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
```

If you keep a values file, put the chart settings below [in that file](../install/upgrade.md#change-a-setting).

## Set the chart's models

Give the implementer of every project a stronger model:

```yaml {filename="models.yaml"}
agents:
  implementer:
    model: claude-opus-5-5
```

```sh
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values -f models.yaml
```

Every project's implementer uses it from its next run. **What overrules it:** a crew that names another agent. What someone changed in the UI stays, too.

## An agent from a file

Make a second implementer. Put your installed version in place of `VERSION`.
You can leave `image` out, [`after v0.34.1`](../reference/status.md): the agent then runs your release's
and follows upgrades.

```yaml {filename="implementer-strong.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: implementer-strong
  namespace: webshop
spec:
  description: Implements the issues labelled hard.
  model: claude-opus-5-5
  image: ghcr.io/jairjosafath/thopus/agent-go:VERSION
  credentialsSecretRef: {name: claude-credentials}
  timeoutMinutes: 120
  resources:
    requests: {cpu: "1", memory: 2Gi}
    limits: {cpu: "2", memory: 4Gi}
```

```sh
kubectl apply -f implementer-strong.yaml
```

Then [give it work](crew.md#send-some-issues-to-another-agent). The agents' image has Go, Node and Python's `uv`: an app in
another language needs an agent with an `image` of your own.

## A model you host

Send an agent to a model server of yours, here Ollama in the cluster:

```yaml {filename="local-model.yaml"}
agents:
  modelProxy:
    upstreams:      # replaces the whole list: repeat the ones you keep
      - {name: openai, url: https://api.openai.com/v1, auth: bearer, key: OPENAI_API_KEY}
      - {name: local, url: "http://ollama.models.svc:11434/v1", auth: none}
manager:
  modelPrices:
    qwen3-coder: {input: 0, output: 0}
```

Apply it with `helm upgrade`, as above. Then change an agent [in the UI](../guides/models.md#a-model-you-host), or give
it these fields:

```yaml
  harness: codex
  model: qwen3-coder
  upstream: local
```

| Your server speaks | `harness` | `url` ends in |
| --- | --- | --- |
| OpenAI's Responses API | `codex` | `/v1` |
| OpenAI's Chat Completions API | `opencode` | `/v1` |
| Gemini's API, such as LiteLLM | `gemini-cli` | the host, without `/v1` |
| Anthropic's API | `claude-code` | the host, without `/v1` |

Codex asks for a WebSocket first and falls back to plain HTTP. On a server without WebSockets that takes about 7
seconds at the start of a run, or none when the server answers `426`.

To keep all code inside your cluster, every agent that your app, its crews and your Scorers name needs it: also
the planner, the reviewer, the verifier, the spec writer and the triager. This is [tested against
fakes](../reference/status.md). **What overrules it:** a Secret of the agent's own. `upstream` works only with the
shared one.

### Add a model server without an upgrade

The ConfigMap `thopus-models` in `thopus-system` holds more servers, one key each. Whoever may set the model keys may
change it. This is what [the form](../guides/models.md#a-model-you-host) writes:

```yaml {filename="model-server.yaml"}
data:
  local: '{"url": "http://ollama.models.svc:11434/v1", "price": {"input": 0, "output": 0}}'
```

```sh
kubectl patch configmap thopus-models -n thopus-system --type merge --patch-file model-server.yaml
```

After about a minute an agent can use `upstream: local`. An entry with `null` instead of the text removes the server.
The prices are US dollars per million tokens. A server that takes a key needs `"auth": "bearer"`: add that one with
the form, which stores its key too, or in the values.

A server inside your cluster or network has to be allowed once, in the values:

```yaml
agents:
  modelProxy:
    privateServers: [ollama.models.svc]   # or 192.168.1.20, 192.168.1.0/24, *.models.svc
```

**What overrules it:** a server of the same name in `upstreams`.

## Give a model a price

Claude Code reports its cost, and OpenCode does on a key of the agent's own. Without a price, other runs count as
free, and no budget stops them. For a model it doesn't know, Claude Code makes a cost up, also when it is free. A price
you give wins:

```yaml
manager:
  modelPrices:      # US dollars per million tokens; example numbers
    gpt-5.1-codex: {input: 1.25, output: 10, cacheRead: 0.125}
```

A server on the [list](#add-a-model-server-without-an-upgrade) has its own price. Without one, and with a budget, work on
it waits and says `ModelNotPriced`.

## Give one project its own credential

Run one project's agents on another account. Make a Secret in the project's namespace, under another name than
`claude-credentials`:

```sh
printf 'Claude token: '; read -rs CLAUDE_TOKEN; echo
[ -n "$CLAUDE_TOKEN" ] && printf '%s' "$CLAUDE_TOKEN" | kubectl -n webshop create secret generic webshop-claude \
  --from-file=CLAUDE_CODE_OAUTH_TOKEN=/dev/stdin
unset CLAUDE_TOKEN
```

Then make an agent like `implementer-strong`, with the name `implementer-own` and this Secret:

```yaml
  credentialsSecretRef: {name: webshop-claude}
```

In a Secret of your own, the key is named `CODEX_API_KEY` for Codex and `GEMINI_API_KEY` for the Gemini CLI. For
OpenCode it is the provider's own name, such as `ANTHROPIC_API_KEY`, and the agent's `model` starts with the provider:
`anthropic/claude-sonnet-5-5`.

Name it in each crew. The other roles need an agent of their own too:

```yaml {filename="own-credential.yaml"}
spec:
  implementer: {name: implementer-own}
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file own-credential.yaml
```

> [!WARNING]
> This is weaker than the shared Secret. The agent has the key in its sandbox, so the code that it runs can read it.

**What overrules it:** the name `claude-credentials`. An agent that names it always uses the shared Secret in
`thopus-system`, never one in the project.

## When it doesn't work

| The model proxy answers | What to do |
| --- | --- |
| `401`, `403` | [Replace the key](../getting-started.md#replace-or-remove-it) |
| `404` | Check the agent's `upstream` |
| `502` | Check the server's `url`, and your network policies. When it says so, allow a private address in `privateServers` |
| `503` | Add the key to the shared Secret, or repair the server's entry in `thopus-models` |
