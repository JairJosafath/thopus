# Choose models and providers

Each job in the factory is done by an Agent, and each Agent names the program
it runs (its harness), a model and a credential. This guide changes them: other
Claude models, one model for hard issues and another for the rest, OpenAI's
Codex, or a model you host.

## What you need

- A factory that runs, with the agents' token
  ([Install with Helm](../getting-started.md#2-the-agents-token)).
- For a chart setting: the version you run, in `VERSION`, and the values you
  installed with. The commands here use `--reuse-values`; if you keep a values
  file, put the setting there instead.
- For another provider: its API key.

See what you have now:

```bash
kubectl -n webshop get agents
```

## Which way fits

| You want | Do this |
| --- | --- |
| another Claude model for a job, everywhere | [Set the chart's models](#set-the-charts-models) |
| a stronger model for some issues only | [Send some issues to another Agent](#send-some-issues-to-another-agent) |
| OpenAI's models | [Codex instead of Claude Code](#codex-instead-of-claude-code-experimental) |
| a model in your own cluster | [A model you host](#a-model-you-host) |
| to know which one is better | [Compare Agents](benchmarks.md) |

## Set the chart's models

The chart makes the Agents of its projects. By default the implementer runs
`claude-sonnet-5-5`, and the planner, the designer and the reviewer run
`claude-opus-5-5`. To change one:

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values \
  --set agents.implementer.model=claude-opus-5-5
```

The keys are `agents.planner.model`, `agents.designer.model`,
`agents.implementer.model` and `agents.reviewer.model`. The chart refuses a
Fable model.

> [!TIP]
> Let the reviewer run a model at least as strong as the implementer's. It is
> what stands between a wrong change and `main`.

## Send some issues to another Agent

Make a second Agent, and have the Crew send it the issues with a label. This
one is an implementer on a stronger model ([every field of an
Agent](../../config/crd/bases/factory.thopus.io_agents.yaml)):

```yaml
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

Put the version you run for `VERSION` and apply it. The image has the tools an
app's checks need, and the time and resources are those of the chart's own
implementer. To compare, run
`kubectl -n webshop get agent implementer -o yaml`. Then add a
[route](../../config/crd/bases/factory.thopus.io_crews.yaml#spec-routes) to the
Crew:

```bash
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"routes":[{"label":"hard","implementer":{"name":"implementer-strong"}}]}}'
```

An issue with the label `hard` now goes to the new Agent. Every other issue
goes to the Crew's `implementer`. The command replaces the Crew's whole list of
routes, so name the ones it has already too. A route can name a `reviewer` and a
`verifier` too.

These fields of an Agent also change what a run costs:

| Field | Default | What it does |
| --- | --- | --- |
| `approach` | `default` | `lean` gives the model only the tools of its role, for a smaller prompt; for `claude-code` |
| `maxRounds` | 3 | how often a change goes back after a failed check or review |
| `sessionTokenLimit` | 130000 | how large a session grows before a fresh one goes on |
| `timeoutMinutes` | 45; the chart gives its implementer 90, its planner and designer 60 | how long one run may take |

## Where the keys are

**On the shared Secret,** the usual way, one Secret in the factory's namespace
(`claude-credentials`) holds the keys. Agents never see them: their calls go
through the factory's model proxy, which adds the key on the way out. For
Claude it takes `CLAUDE_CODE_OAUTH_TOKEN` or, if that isn't there,
`ANTHROPIC_API_KEY`. [Give the agents a model
credential](../install/credentials.md) stores it.

**On a Secret of its own,** an Agent names another Secret, in its project's
namespace. Then every key in that Secret is an environment variable in the
agent's sandbox, where the agent can read it, and the proxy isn't used. Choose
it only to bill or limit one Agent apart, and with a key that you can revoke.

You can also set keys from the UI:
[Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

## Codex instead of Claude Code (experimental)

An Agent with `harness: codex` runs OpenAI's Codex CLI, which is in the agent
image next to Claude Code.

> [!WARNING]
> Nobody has recorded a real Codex run in the factory yet. What reads its
> output was written from Codex's documentation.

1. Add your OpenAI key to the shared Secret:

   ```bash
   read -rs -p 'OpenAI key: ' OPENAI_KEY; echo
   [ -n "$OPENAI_KEY" ] && kubectl -n thopus-system patch secret claude-credentials --type merge \
     -p "{\"data\":{\"OPENAI_API_KEY\":\"$(printf '%s' "$OPENAI_KEY" | base64 | tr -d '\n')\"}}"
   unset OPENAI_KEY
   ```

2. Make an Agent as [above](#send-some-issues-to-another-agent), with
   `harness: codex` and an OpenAI model in `model`, and name it in a route or
   as the Crew's `implementer`.

With a Secret of its own instead, a Codex Agent needs the key `CODEX_API_KEY`
in it.

What differs from Claude Code: Codex reports tokens but no dollars, so
[give its model a price](#give-a-model-a-price). A run is one session, so
`sessionTokenLimit` does nothing. A pause stops it between steps, not between
tool calls, and a resumed run starts its step again.

## A model you host

A model served in your cluster, by Ollama, vLLM or LiteLLM, is one more
address for the model proxy. The agents' sandboxes can't reach private
addresses; the proxy can, if your cluster's network policies let the
`thopus-system` namespace reach the server.

1. Add the server to your values. The list replaces the default one, so keep
   `openai` and `gemini` if you use them:

   ```yaml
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

   `auth: none` is for a server that takes no key. Otherwise write
   `auth: bearer` and name a key of the shared Secret in `key`. Save this as
   `models.yaml` and upgrade:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system --reuse-values -f models.yaml
   ```

2. Make an Agent that names it in `upstream`:

   ```yaml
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
`harness: claude-code` for one that speaks Anthropic's API, such as LiteLLM in
front of a model. `upstream` works only on the shared Secret.

There is no Gemini harness. The proxy knows Gemini's address, and the two
harnesses don't speak its API.

## Give a model a price

Only Claude Code reports what a run costs. For any other model, tell the
factory its price in US dollars per million tokens. Its runs then get a cost
worked out from their tokens, which is marked as estimated:

```yaml
manager:
  modelPrices:
    your-model: {input: 1.25, output: 10, cacheRead: 0.125}
```

Without a price, the runs count as runs without a cost, and a budget in
dollars can't see them.

## See that it worked

Give the Crew an issue, with the route's label if you made one, and look at
the Task:

```bash
kubectl -n webshop get tasks
kubectl -n webshop get task TASK-NAME -o yaml
```

Its runs name the Agent and the model. In the UI, *Agents & models* shows each
Agent, and *Cost & performance* compares models by what merged.

If the Task says that the agent is unavailable, or a run fails at once, its
message has the answer. A Task whose agent is unavailable waits and tries
again by itself.

| The answer | Because |
| --- | --- |
| `502` | the proxy can't reach the server: check `url` in `upstreams`, and the cluster's network policies |
| `503` | the shared Secret doesn't have the key this address needs |
| `404` | the chart's `upstreams` has no such name: check the Agent's `upstream` |
| `401` or `403` | the provider refused the key |

## What next

- [Compare Agents and judge their work](benchmarks.md), before you change the
  model for everything.
- [Give agents a browser, a GPU, a Mac or a phone](test-environments.md)
- [An agent outside the cluster](../external-agents.md)
- [Crews, Agents and Tasks](../concepts/crews.md): what each Agent of a Crew
  does.
