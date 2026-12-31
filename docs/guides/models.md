# Models

Each agent has a tool, such as Claude Code, and a model that it thinks with. You can change both for every agent, add
agents of your own, and use a model that you host.

![How an agent reaches a model. The agent in its sandbox has no key. It calls the model proxy, which adds the key from a Secret and sends the call on to Claude, to OpenAI, or to Ollama in your own cluster.](../drawings/model-road.svg)

The forms are there [`after v0.34.1`](../reference/status.md). First [add the key](../getting-started/set-up.md#add-a-model-key)
of the provider you choose.

## Change an agent's model

Go to **Settings**, **Agents**, and press *Change* beside the agent:

![The agents of a new project: planner and reviewer on claude-opus-5-5, implementer on claude-sonnet-5-5, each with a Change button](images/crop-agents.webp "The agents that come with a project. Demo data.")

| Field | What it does |
| --- | --- |
| *Tool* | Claude Code, Codex, OpenCode or Gemini CLI |
| *Model* | As the tool names it, such as `claude-opus-5-5`. Empty is the tool's own choice |
| *Rounds* | How often it may try one piece of work again after a review, 1 to 10 |
| *Minutes a run* | 5 to 240 |
| *Tokens a session* | Past this it writes down where it stands, and goes on fresh |

It holds from the agent's next run. A run under way keeps what it started with. An upgrade keeps what you chose. *Back to the
release's choice* gives fields back, and they follow upgrades again.

## Codex, OpenCode or the Gemini CLI

What each tool prints is recorded from the real tool on a small model, so thopus reads its answers. None has yet called
its vendor's own service for thopus, or done a whole issue: see [feature status](../reference/status.md).

| Tool | Model | Key |
| --- | --- | --- |
| Codex | such as `gpt-5.1-codex` | OpenAI |
| OpenCode | required; any model with OpenAI's Chat Completions API | OpenAI |
| Gemini CLI | such as `gemini-2.5-pro` | Google Gemini |

These three run one session to its end: *Tokens a session* is Claude Code's, and a pause waits for the step to finish.

## Add an agent

Press *Add an agent*, and give it a name such as `implementer-strong`, a tool and a model. It works once something
names it:

| To | Where |
| --- | --- |
| Compare it with the one you have | [A comparison](benchmarks.md) on the part's page |
| Send it the hard issues | [A label](#send-some-issues-to-another-agent) on the crew's page |
| Give it another job | [*Who helps*](../concepts/crews.md#change-a-crew) on the crew's page |

*Remove* takes away an agent that you added. Each app and crew that uses it has to name another first.

### Send some issues to another Agent

An issue with a label can go to another agent, and the rest stay where they are:

![How a label chooses the agent. An issue with the label hard goes to implementer-strong, and an issue without it to the implementer. The same reviewer judges both.](../drawings/routes.svg)

1. Make the label on the Git host, here `hard`.
2. Open the crew's page. Under *Who takes which label*, press *Give a label its own agent*, then *Add a label*.
3. Choose who builds, reviews or tries those issues. What you leave stays with the agent that always does it.

With two such labels on one issue, the higher line counts. For all crews at once, use the app's *Settings*, *The app's
crews*: that table replaces the one of each crew.

## A model you host

An agent can use a model server of yours, such as Ollama. Go to **Settings**, **Model servers**, and press *Add a model
server*:

| Field | What to give |
| --- | --- |
| *Its name here* | A short one, such as `local` |
| *Address* | With `/v1` at the end for Codex and OpenCode, without it for Claude Code and the Gemini CLI |
| *Does it ask for a key?* | If it does, paste the key. Nobody can read it back |
| *What it costs* | [Its price](#give-a-model-a-price) |

It works about a minute later. Then change the agent: the tool that speaks your server's language, the model as the server
names it, and `local` under *Model service*.

| Your server speaks | *Tool* |
| --- | --- |
| OpenAI's Responses API | Codex |
| OpenAI's Chat Completions API | OpenCode |
| Gemini's API, such as LiteLLM | Gemini CLI |
| Anthropic's API | Claude Code |

A server on a private network has to be allowed once, by whoever runs the cluster: [how](../advanced/agents.md#add-a-model-server-without-an-upgrade).
The form says when that is so. A new address needs its key again: thopus sends a key only to the address it was given for.

To keep all code inside your cluster, change every agent that has work: the planner and the reviewer too. This is
[tested against fakes](../reference/status.md).

### Give a model a price

A budget can only count what has a price. You choose it on the server, under *What it costs*:

| You choose | Then |
| --- | --- |
| *I know the price* | Budgets count its work with the dollars you give for a million tokens in and out |
| *It costs nothing* | Budgets count it as $0 |
| *I don't know* | Where a budget is set, work on this server waits until you give a price. Only Claude Code goes on: it reports its own cost |

### A key of its own for a project

To keep one project's bill apart, add the vendor's address with that key as a model server, and choose it for the project's
agents. It isn't a permission: an agent of another project can be given the same server.

## Have each change tried by a verifier

A verifier is one more agent in a crew. It starts the changed program and tries each acceptance criterion, once the
reviewer has approved. That is one more paid run each time.

Choose it on the crew's page: *Who helps*, *Change who helps*, *Tries the result*. To try only some issues, choose it for
[their label](#send-some-issues-to-another-agent) instead.

## When it doesn't work

*Health* shows an agent whose model can't be reached:

| What it says | What to do |
| --- | --- |
| The key is refused (`401`, `403`) | **Settings**, **Model keys**, *Replace* |
| The key isn't there (`503`) | Add it, in the same place |
| Unavailable until a time | Nothing: it goes on by itself. If it keeps happening, change the agent's model |
| The server isn't known or doesn't answer (`404`, `502`) | **Settings**, **Model servers**: look at its address. If it is right, [look at the server](../advanced/agents.md#when-it-doesnt-work) |

## Next steps

- [Measure your crew](benchmarks.md): compare two models on your own code.
- [Cost](../operate/cost.md): limit what a day may cost.
- [Your own Claude Code](external-agents.md): an agent outside the cluster.
