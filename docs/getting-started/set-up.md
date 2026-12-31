# Set up

Before agents work on an app of your own, thopus needs five things from you. You do
all of them in the browser, in about ten minutes.

![Five steps to a first real app. You sign in, make a project, give thopus an AI, set a daily budget and enter your first idea. Then it is planned.](../drawings/five-steps.svg)

> **Status:** [`after v0.34.1`](../reference/status.md), tested against fakes. [What the levels mean](../reference/status.md)

## What you need

| You need | Notes |
| --- | --- |
| thopus, running | [On your own machine](quickstart.md), or [somewhere else](../install/where.md) |
| The setup link | The installer prints it. It works once, for 24 hours |
| An AI | The one you already use, such as Claude Code. Or a key of Anthropic, OpenAI or Google |

Open **Settings**, section **Set up**. It says what is there and what is missing, and
each button leads to the place:

![Set up, with 3 steps left: an AI, a daily budget and a first idea. Signing in and the project are done](../guides/images/set-up.webp "Set up after the quickstart. Demo data.")

## 1. Sign in

Open the setup link and choose a password of at least 12 characters. Whoever opens the
link first owns this thopus, so do it right away.

Lost the link or the password? [Get a new one](../operate/access.md#lost-your-password).
In a team, you [sign in with your company's account](../operate/access.md#let-people-act-in-the-ui) instead.

## 2. Make a project

A project holds apps that belong together, with their Git host, agents and budget. The
quickstart made one, `webshop`. For another, go to **Projects & budgets** and press *New project*:

| Field | Example | Good to know |
| --- | --- | --- |
| Its name | `home-goods` | Small letters, digits and `-`. It can't change later |
| The name to show | Home goods | What people see. Empty, it is the name |
| At most a day, US dollars | 20 | For all its apps together |

thopus then brings a planner, an implementer, a reviewer and a place for the code. That takes a few minutes. If
it fails, the list says why and offers *Try again*.

## 3. Give thopus an AI

Something has to think. One of these is enough to go on, and you can have both:

| Press | It plans your app | It builds and reviews | You need |
| --- | --- | --- | --- |
| *Connect your AI* | Yes, on your machine. You approve each plan | No | [The AI you already use](../guides/external-agents.md), such as Claude Code |
| *Add a key* | Yes | Yes | A model key |

So with your own AI alone, *Set up* still lists *Build and review what is planned*. It waits for a key, or for [a model
you host](../guides/models.md#a-model-you-host).

### Add a model key

Go to **Model keys** and press *Add* beside yours:

| Key | Where you get it |
| --- | --- |
| Claude subscription | Run `claude setup-token` in a terminal, with [Claude Code](https://code.claude.com/docs) installed |
| Anthropic API | [Anthropic's console](https://console.anthropic.com/settings/keys) |
| OpenAI | [OpenAI's platform](https://platform.openai.com/api-keys). For agents that use Codex |
| Google Gemini | [Google AI Studio](https://aistudio.google.com/apikey). For agents that use Gemini CLI |

![Model keys. A row for each provider says whether its key is set, with a button to add or replace it](../guides/images/crop-model-keys.webp "You can replace a key, and nobody can read it back. Demo data.")

Paste the key and press *Set key*. Agents use it within about a minute. The agents that come with a project use
Claude: for another model, [change them](../guides/models.md) too.

From here on agents act for you: read [what is yours then](../install/responsibility.md).

## 4. Set a daily budget

In **Projects & budgets**, say what all apps of the project may cost a day. Without one there is no limit in money.

![Projects and budgets. The apps of the project Webshop have cost 7.40 dollars today, and may cost 20 dollars a day](../guides/images/crop-budgets.webp "A project's budget and what it spent today. Demo data.")

Once it is spent, no new work starts until the next day, in UTC. An agent that is at work finishes its run, so the
day can end a little above it. An app can have a budget of its own too: whichever is spent first holds.

## 5. Enter your first idea

Press *New idea* and write three sentences: what it is, who uses it, and what matters most.
[Build your first app](problems.md) goes through it.

## When you need it

| Want to | Where |
| --- | --- |
| Keep the code on GitHub or GitLab | **Git hosts**, and [Connect GitHub](../guides/github.md) |
| Put releases on AWS or another place | **Environments**, and [Ship it](../guides/deploys.md) |
| Answer from Slack or Matrix | **Chat**, and [its guide](../guides/matrix.md) |
| Have the plan built, after your own AI made it | **Model keys**: [add one](#add-a-model-key) |
| Choose other models | **Agents**, and [Models](../guides/models.md) |
| Let more people in | [Access and single sign-on](../operate/access.md) |
