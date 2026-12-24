# Choose models and providers

Each job in the factory is done by an Agent, and an Agent names the program it
runs (its harness), a model and a credential. Come here to change them: other
Claude models, a stronger model for hard issues only, OpenAI's Codex, or a model
that you host.

## What you need

- A factory that runs, with [a model credential](../install/credentials.md).
- For a chart setting, `helm` and `jq`, and the version that is installed in `VERSION`:

  ```bash
  VERSION=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
  ```

  The commands here use `--reuse-values`, which is right only for a change at that same
  version, not for an upgrade. If you keep a values file, or installed with
  `install.sh`, put the setting in the file and [apply
  it](../install/upgrade.md#change-a-setting) instead: your next upgrade from the file
  drops what only the command set.
- For another provider, its API key.

| You want | Do this |
| --- | --- |
| another Claude model for a job, everywhere | [Set the chart's models](#set-the-charts-models) |
| a stronger model for some issues only | [Send some issues to another Agent](#send-some-issues-to-another-agent) |
| OpenAI's models | [Codex instead of Claude Code](#codex-instead-of-claude-code-experimental) |
| a model in your own cluster | [A model you host](#a-model-you-host) |

## Set the chart's models

The chart's implementer runs `claude-sonnet-5-5`; its planner, designer and
reviewer run `claude-opus-5-5`. To change one:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values \
  --set agents.implementer.model=claude-opus-5-5
```

The keys are `agents.planner.model`, `agents.designer.model`,
`agents.implementer.model` and `agents.reviewer.model`. The chart refuses a Fable
model. `kubectl -n webshop get agents` then shows the new one under `MODEL`, and a Task
that is under way takes it from its next run.

> [!TIP]
> Let the reviewer run a model at least as strong as the implementer's. It is what
> stands between a wrong change and `main`.

## Send some issues to another Agent

Make a second Agent, and have the Crew send it the issues with a label.

1. Write an implementer on a stronger model. Put the version that is installed in
   place of `VERSION`:

   ```yaml {filename="implementer-strong.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Agent
   metadata:
     name: implementer-strong
     namespace: webshop
   spec:
     description: Implements the hard issues.
     harness: claude-code
     model: claude-opus-5-5
     image: ghcr.io/jairjosafath/thopus/agent-go:VERSION
     credentialsSecretRef:
       name: claude-credentials
     timeoutMinutes: 90
     resources:
       requests: {cpu: "1", memory: 2Gi}
       limits: {cpu: "2", memory: 4Gi}
   ```

   The image, the time and the resources are those of the chart's own implementer.

2. Apply it, and add a route to the Crew:

   ```bash
   kubectl apply -f implementer-strong.yaml
   kubectl -n webshop patch crew orders-cli --type merge \
     -p '{"spec":{"routes":[{"label":"hard","implementer":{"name":"implementer-strong"}}]}}'
   ```

   The patch replaces the Crew's whole list of routes, so name the ones it has
   already too.

An issue with the label `hard` now goes to the new Agent, and every other issue to
the Crew's `implementer`. To give it all issues, name it as the Crew's
`implementer` instead. To undo this, patch the Crew with `"routes":null`.

These fields of an Agent also change what a run costs:

| Field | Default | What it does |
| --- | --- | --- |
| `approach` | `default` | `lean` gives the model only the tools of its role, for a smaller prompt. Not for `codex`. |
| `maxRounds` | 3, at most 10 | How many rounds a change gets before the Task fails |
| `sessionTokenLimit` | 130000 | How large a session grows before a fresh one takes over, three times at most |
| `timeoutMinutes` | 45, at most 240 | How long one run may take |

## Where the keys are

**In the shared Secret,** the usual way. One Secret in the factory's namespace,
`claude-credentials`, holds the keys. Agents never see them: their calls go through
the factory's model proxy, a server that adds the key on the way out. For Claude it
uses `CLAUDE_CODE_OAUTH_TOKEN`, or `ANTHROPIC_API_KEY` if that isn't there.

**In a Secret of its own.** An Agent can name another Secret, in its project's
namespace. Every key in it is then an environment variable in the agent's sandbox,
where the agent can read it, and the proxy isn't used. Choose this only to bill or
limit one Agent apart, with a key that you can revoke
([how](../install/credentials.md#give-one-project-its-own-credential)).

People can also set the shared keys in a browser:
[set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

## Codex instead of Claude Code (experimental)

> **Status:** built from Codex's documentation; nobody has recorded a real run yet.
> [What the levels mean](../reference/status.md)

An Agent with `harness: codex` runs OpenAI's Codex CLI, which is in the agent image
next to Claude Code.

1. Add your OpenAI key to the shared Secret:

   ```bash
   printf 'OpenAI key: '; read -rs OPENAI_KEY; echo
   [ -n "$OPENAI_KEY" ] && kubectl -n thopus-system patch secret claude-credentials --type merge \
     -p "{\"data\":{\"OPENAI_API_KEY\":\"$(printf '%s' "$OPENAI_KEY" | base64 | tr -d '\n')\"}}"
   unset OPENAI_KEY
   ```

2. Make an Agent as [above](#send-some-issues-to-another-agent), with
   `harness: codex` and an OpenAI model in `model`. Name it in a route, or as the
   Crew's `implementer`.

In a Secret of its own, the key's name is `CODEX_API_KEY`.

What differs from Claude Code:

- Codex reports tokens but no dollars, so [give its model a price](#give-a-model-a-price).
- A run is one session, so `sessionTokenLimit` does nothing.
- A pause stops it between steps, not between tool calls, and a resumed run starts
  its step again.

## A model you host

A model served in your cluster, by Ollama, vLLM or LiteLLM, is one more address for
the model proxy. An agent's sandbox can't reach the usual [private address
ranges](../concepts/fence.md#what-an-agent-can-reach). The proxy can, if
your cluster's network policies let the namespace `thopus-system` reach the server.

1. Add the server to your values. The list replaces the default one, so keep
   `openai` and `gemini` if you use them:

   ```yaml {filename="models.yaml"}
   agents:
     modelProxy:
       upstreams:
       - {name: openai, url: https://api.openai.com/v1, auth: bearer, key: OPENAI_API_KEY}
       - {name: gemini, url: https://generativelanguage.googleapis.com, auth: header:x-goog-api-key, key: GEMINI_API_KEY}
       - {name: local, url: "http://ollama.models.svc:11434/v1", auth: none}
   manager:
     modelPrices:
       qwen3-coder: {input: 0, output: 0}
   ```

   `auth: none` is for a server that takes no key. Otherwise write `auth: bearer`
   and name a key of the shared Secret in `key`.

2. Upgrade:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --reuse-values -f models.yaml
   ```

3. Make an Agent that names the server in `upstream`:

   ```yaml {filename="local-implementer.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Agent
   metadata:
     name: local-implementer
     namespace: webshop
   spec:
     description: Implements issues on the model in our cluster.
     harness: codex
     model: qwen3-coder
     upstream: local
     image: ghcr.io/jairjosafath/thopus/agent-go:VERSION
     credentialsSecretRef:
       name: claude-credentials
     timeoutMinutes: 90
     resources:
       requests: {cpu: "1", memory: 2Gi}
       limits: {cpu: "2", memory: 4Gi}
   ```

Use `harness: codex` for a server that speaks OpenAI's Responses API, and
`harness: claude-code` for one that speaks Anthropic's API, such as LiteLLM in front
of a model. The two add their own path to `url`: for Codex it ends in `/v1`, as above,
and for Claude Code it doesn't. `upstream` works only with the shared Secret.

There is no Gemini harness. The proxy knows Gemini's address, but neither harness
speaks its API.

## Give a model a price

Only Claude Code reports what a run costs. For any other model, tell the factory its
price in US dollars per million tokens. The numbers here are examples:

```yaml
manager:
  modelPrices:
    your-model: {input: 1.25, output: 10, cacheRead: 0.125}
```

Its runs then get a cost worked out from their tokens, marked as estimated. Without a
price they count as runs without a cost, and a budget in dollars can't see them.

## See that it worked

Give the Crew an issue, with the route's label if you made one, and look at the Task
it starts:

```bash
kubectl -n webshop get tasks
kubectl -n webshop get task TASK-NAME \
  -o jsonpath='{range .status.runs[*]}{.agent} {.harness} {.model}{"\n"}{end}'
```

Each run names its Agent, harness and model. In the UI, *Agents & models* shows the
Agents, and *Cost & performance* compares the models by what merged.

## When it doesn't work

The Task's message has what the server answered. On a refused key, a limit or a `5xx`
the Task usually waits with the reason `AgentUnavailable`, and tries again after 15
minutes or at the time that the server gave. On another error the run fails.

| The answer | What to do |
| --- | --- |
| `401` or `403` | The provider refused the key. [Replace it](../install/credentials.md#replace-it). |
| `404` | The chart's `upstreams` has no such name. Check the Agent's `upstream`. |
| `502` | The proxy can't reach the server. Check its `url`, and the cluster's network policies. |
| `503` | The shared Secret has no key for this address. Add it. |

## Next steps

- [Compare Agents](benchmarks.md), before you change the model for everything.
- [Configure a Crew](crew.md), to choose which Agent does which job.
- [Control cost](../operate/cost.md), after a week on the new model.
