# Choose agents

An Agent is a worker that you can name: an agent program such as Claude Code, a
model, a sandbox image, and limits on its time and its tries. thopus brings five.
Look here for which one does what, which programs and providers you can use in
their place, and which page changes it.

## What you need

A factory that runs, with [a model credential](../install/credentials.md). The
stand-in needs none. To see the Agents of your project:

```console
$ kubectl -n webshop get agents
NAME                 DISPLAY NAME                        HARNESS       MODEL               IMAGE                     ROUNDS   AGE
claude-implementer   Claude Code, Sonnet (implementer)   claude-code   claude-sonnet-5-5   thopus/agent-python:dev   3        3h
claude-reviewer      Claude Code, Opus (reviewer)        claude-code   claude-opus-5-5     thopus/agent-python:dev   3        3h
```

This is demo data, with names of its own. Yours has the Agents below.

## The Agents that come with thopus

The chart makes these in each of its projects, unless you turned off its Gitea or
its Agents (`gitea.enabled` or `agents.enabled`). Then you write your own, as in
[Send some issues to another
Agent](../guides/models.md#send-some-issues-to-another-agent).

| Agent | Its job | Model | One run takes at most |
| --- | --- | --- | --- |
| `planner` | Turns a Problem, what you want in plain words, into apps and first issues | `claude-opus-5-5` | 60 minutes |
| `designer` | Turns a design idea into issues with acceptance criteria | `claude-opus-5-5` | 60 minutes |
| `implementer` | Builds one issue at a time, test first, until `make check` passes | `claude-sonnet-5-5` | 90 minutes |
| `reviewer` | Judges each round of a change against the issue | `claude-opus-5-5` | 45 minutes |
| `stand-in` | Plays all of this from a script: no model, no key, no cost | none | 15 minutes |

The first four get three rounds for a change, the stand-in two. They run Claude
Code, in an image with Go, Node and Python's `uv`. An app in another language needs
an Agent with an image of your own.

The jobs *triager*, *spec writer* and *verifier* have no Agent of their own. A Crew
names one of these for them, such as `triager: {name: reviewer}`:
[configure a Crew](../guides/crew.md#let-agents-sort-and-prepare-the-issues).

Don't edit these five with `kubectl`. The next upgrade sets their image, model, time
and tries back. Change the model with [a chart setting](../guides/models.md#set-the-charts-models), or
make an Agent of your own beside them.

## Which programs and providers work

The harness is the agent program that an Agent runs, its field `harness`.

| Harness | Provider | Status |
| --- | --- | --- |
| `claude-code` (default) | Anthropic, with a Claude token or an API key | Real agents built and merged a change with it, in a run of thopus 0.3.0. It reports what a run costs. |
| `claude-code` | A server that speaks Anthropic's API, such as [LiteLLM in front of your model](../guides/models.md#a-model-you-host) | No recorded run |
| `codex` | OpenAI, with an API key | [Experimental](../guides/models.md#codex-instead-of-claude-code-experimental): built from Codex's documentation, no recorded run. It needs a price to count its cost. |
| `codex` | A server that speaks OpenAI's Responses API, such as [Ollama or vLLM](../guides/models.md#a-model-you-host) | Experimental, no recorded run |
| `stand-in` | None | Runs in thopus's own tests and in the [quickstart](quickstart.md) |
| `external` | Whatever the agent uses, [outside the cluster](../external-agents.md) | Tested in code; no real agent has done a Task this way yet |

There is no harness for Gemini. The chart refuses a Fable model for its own Agents.
[Feature status](../reference/status.md) says what the levels mean.

## What do you want to change?

| You want | Go to |
| --- | --- |
| another Claude model for a job | [Set the chart's models](../guides/models.md#set-the-charts-models) |
| a stronger or cheaper model for some issues only | [Send some issues to another Agent](../guides/models.md#send-some-issues-to-another-agent) |
| OpenAI, or a model you host | [Models and providers](../guides/models.md) |
| other Agents for one app, or one more job done by an agent | [Configure a Crew](../guides/crew.md) |
| to know by numbers which Agent does better | [Compare Agents](../guides/benchmarks.md) |
| your own Claude Code to take an issue | [Use your own Claude Code](../external-agents.md) |

### Choose the nodes that agents run on

The chart's `agentSandboxes.placement` puts every agent on the nodes you choose. An
Agent's own `nodeSelector`, `tolerations`, `affinity` or `runtimeClassName` replaces
that field for that Agent. The chart lets two agents run at once for each node
(`agentSandboxes.perNode`), and the next one waits.

## Give agents a browser

An agent's sandbox has no browser, screen or emulator. A **test environment** has
one, and a run borrows it for as long as it lasts.

| The tests need | Read |
| --- | --- |
| Chromium, Firefox, WebKit, or a screen | [Use the browser](../guides/test-environments.md#use-the-browser), which comes with the chart |
| an NVIDIA GPU | [Lease a GPU machine on AWS](../guides/test-environments.md#lease-a-gpu-machine-on-aws) |
| macOS | [Lease a Mac on AWS](../guides/test-environments.md#lease-a-mac-on-aws) |
| real phones | [Run an app's tests on real phones](../guides/test-environments.md#run-an-apps-tests-on-real-phones) |
| an Android emulator, or tools of your own, on your nodes | [Add an environment of your own](../guides/test-environments.md#add-an-environment-of-your-own) |

Each of the AWS sections lists the calls that its key must be allowed to make. A CI
job can [run on a leased machine](../guides/test-environments.md#run-ci-jobs-on-a-leased-machine)
too.

## Next steps

- [Configure a Crew](../guides/crew.md), to give these Agents their jobs.
- [Models and providers](../guides/models.md), to change what they run on.
- [Get better results](../guides/better-results.md), when a change is not what you
  asked for: the issue is often a better place to start than the model.
- [Every field of an Agent](../../config/crd/bases/factory.thopus.io_agents.yaml), to
  write one of your own.
