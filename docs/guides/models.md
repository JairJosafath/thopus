# Models

Each agent (an `Agent`) names the model it runs. You can change it for a role, for some issues only, or point
it at a model that you host.

![How an agent reaches a model. The agent in its sandbox has no key. It calls the model proxy, which adds the key from a Secret and sends the call on to Claude, to OpenAI, or to Ollama in your own cluster.](../drawings/model-road.svg)

| Agent | Its model |
| --- | --- |
| `planner`, `reviewer` | `claude-opus-5-5` |
| `implementer` | `claude-sonnet-5-5` |
| `stand-in` | none: it plays a script, at no cost |

The chart makes these four in each project. The agents' image has Go, Node and Python's `uv`. An app in another
language needs an Agent with an image of your own. The examples use a made-up app, `webshop`.

## What you need

- [A model credential](../getting-started.md#2-the-agents-token), in the Secret `claude-credentials` in `thopus-system`.
- For chart settings, `helm`, `jq` and the installed version:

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

Every project's implementer uses it from its next run. **What overrules it:** a crew that names another agent. An edit with `kubectl` lasts until the next upgrade.

## Send some issues to another Agent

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

Then send it the issues with the label `hard`. Make that label in the repository first (*Issues*, *Labels*, *New
Label*): thopus doesn't make it. Put it on an issue before `status/ready`: it is read when the work starts.

```yaml {filename="routes.yaml"}
spec:
  routes:
    - label: hard
      implementer: {name: implementer-strong}
```

```sh
kubectl apply -f implementer-strong.yaml
kubectl patch crew orders-api -n webshop --type merge --patch-file routes.yaml
```

![How a label chooses the agent. An issue with the label hard goes to implementer-strong, and an issue without it to the implementer. The same reviewer judges both.](../drawings/routes.svg)

The patch replaces the crew's whole list of routes. **What overrules it:** a route higher in the list that fits the same issue.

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

Apply it with `helm upgrade`, as above. Then make an agent like `implementer-strong`, with these fields:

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

## Codex, OpenCode or the Gemini CLI

An agent can run on another tool than Claude Code. What each prints is recorded from the real tool on a small model,
so thopus reads its answers. None has yet called its vendor's own service for thopus, or done a whole issue: see
[feature status](../reference/status.md).

| Tool | `harness` | `model` | Key in the shared Secret |
| --- | --- | --- | --- |
| OpenAI's Codex | `codex` | such as `gpt-5.1-codex` | `OPENAI_API_KEY` |
| OpenCode 2 | `opencode` | required; any model with OpenAI's Chat Completions API | `OPENAI_API_KEY` |
| Google's Gemini CLI | `gemini-cli` | such as `gemini-2.5-pro` | `GEMINI_API_KEY` |

Add the key. This is OpenAI's; for Google's, write `GEMINI_API_KEY` in place of `OPENAI_API_KEY`:

```sh
printf 'OpenAI key: '; read -rs OPENAI_KEY; echo
[ -n "$OPENAI_KEY" ] && kubectl -n thopus-system patch secret claude-credentials --type merge \
  -p "{\"data\":{\"OPENAI_API_KEY\":\"$(printf '%s' "$OPENAI_KEY" | base64 | tr -d '\n')\"}}"
unset OPENAI_KEY
```

Then make an agent like `implementer-strong`, and name it in a route:

```yaml
  harness: codex
  model: gpt-5.1-codex
```

These three run one session to its end: `sessionTokenLimit` and `approach: lean` are Claude Code's, and a pause waits
for the step to finish.

### Give a model a price

Claude Code reports its cost, and OpenCode does on a key of the agent's own. Without a price, other runs count as
free, and no budget stops them. For a model it doesn't know, Claude Code makes a cost up, also when it is free. A price
you give wins:

```yaml
manager:
  modelPrices:      # US dollars per million tokens; example numbers
    gpt-5.1-codex: {input: 1.25, output: 10, cacheRead: 0.125}
```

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

## Have each change tried by a verifier

A verifier is one more agent. It starts the changed program and tries each acceptance criterion. That is one more
paid run each time the reviewer approves:

```yaml {filename="verifier.yaml"}
spec:
  verifier: {name: reviewer}
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file verifier.yaml
```

**What overrules it:** an [approval rule](approvals.md) with `require: None`, which skips it.

## When it doesn't work

| The model proxy answers | What to do |
| --- | --- |
| `401`, `403` | [Replace the key](../getting-started.md#replace-or-remove-it) |
| `404` | Check the agent's `upstream` |
| `502` | Check the server's `url`, and your network policies |
| `503` | Add the key to the shared Secret |

## Next steps

- [Measure your crew](benchmarks.md): compare two models on your own code.
- [Cost](../operate/cost.md): limit what an attempt may cost.
- [Your own Claude Code](external-agents.md): an agent outside the cluster.
