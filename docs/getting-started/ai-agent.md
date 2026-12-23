# Set up with an AI agent

Paste one prompt, and the coding agent you already use sets thopus up for you.
It works with Claude Code, Cursor, Codex and any other agent that can run
commands in a terminal on your machine. The agent looks at your machine, shows
you a short plan and starts only after your yes.

You get what the [Quickstart](quickstart.md) gives you: a small factory on
your machine that has taken one change from an idea to a merge. It needs no
model key for thopus, because a scripted stand-in plays the factory's agents.
Your own agent uses its own account, as always.

## Before you start

- **Docker**, installed and running.
- **Linux, macOS or Windows with WSL.**
- **An Intel or AMD (`amd64`) processor.** thopus's images are for it only.
  Nobody has shown that they run on an Apple silicon Mac or another ARM
  machine.
- **About 4 CPUs and 8 GiB of memory free.**
- **A new, empty folder.** Start your agent there. Don't start it in a clone of
  thopus: the clone tells agents never to touch a cluster, and yours would be
  right to refuse.

## 1. Paste the prompt

```text
Set up thopus for me on this machine. Work in a new, empty folder that is not
inside a Git repository.

Download your instructions there with curl, not with a web-fetch or search
tool that may shorten them:

VERSION=0.33.2
RAW=https://raw.githubusercontent.com/JairJosafath/thopus
curl -fsSLO "$RAW/v$VERSION/docs/getting-started/agent-setup.md" ||
  curl -fsSLO "$RAW/main/docs/getting-started/agent-setup.md"

Read all of agent-setup.md, then follow it.

- First check my machine without changing anything. Then show me one short plan
  and wait for my yes.
- Ask me again before you touch a cluster you did not make, and before you
  delete anything.
- Never ask me for a token, key or password, and never look for one in my files
  or environment. When one is needed, give me the command to run in my own
  terminal.
- At the end, show me proof that it works, what you installed and how to remove
  it.
```

It installs the release that `VERSION` names, the one this page is written for.
You can read the [instructions it follows](agent-setup.md) first.

> [!NOTE]
> A release from before these instructions existed doesn't have the file, so
> the prompt then takes it from the main branch. Either way they install the
> release that they name.

## 2. Read the plan and say yes

The agent tells you:

- what it found: your system, Docker, the free memory, and whether the port and
  the names it needs are free;
- what it will make and download, and where the files go;
- how to undo it.

Nothing has changed on your machine yet, apart from the downloaded
instructions. Say yes, or say what you want different.

By default it makes a cluster of its own on this machine. To install on a
Kubernetes cluster that you own instead, say so ([what it
needs](../install/requirements.md)). It then asks which one, and asks again
before it changes it.

## 3. Wait for the proof

The agent runs the release's script and tells you each step. This takes from
about four minutes to well over half an hour, depending on your machine and
your network.

At the end it shows you:

- the merged change, by the name of its Task;
- that every part of the factory is running;
- the address of the web page, <http://localhost:8080/> unless that port was
  taken.

Open the address and look for yourself. You see the app `stand-in-demo` and its
merged change.

## 4. Use real agents, if you like

This is the one step that you do yourself, so that your key never passes
through your agent. In a terminal of your own, go to the folder the agent
worked in and run:

```sh
THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key
```

If the agent chose other names or another port, use the command it gives you.
The script asks for a Claude token or an Anthropic API key and doesn't show it
as you type. This spends from your account. [With a model
key](quickstart.md#with-a-model-key) says more.

## What it will never do

The instructions tell the agent:

- never to ask for, look for, use or print a key;
- never to use a cluster you already have, or change your Kubernetes settings,
  without asking;
- never to delete anything without asking;
- never to use `sudo` or install Docker without asking;
- to stop at a failure and show you the real error.

These are instructions, not a lock. Your agent's own permission settings decide
what it can do, so leave them on and read what it asks to run.

## Remove it

Ask your agent to remove it, or do it yourself in the folder it worked in:

```sh
bash quickstart.sh --down
```

If the agent chose other names, use the command it gave you: this one deletes
the cluster `thopus-quickstart`. It deletes everything the factory made in it
too, without asking. The downloaded tools stay in `~/.thopus` until you delete that folder.

On a cluster that you own, follow [Uninstall](../install/uninstall.md) instead.

## What next

- [Your first Problem](problems.md): describe an app of your own.
- [Quickstart](quickstart.md): the same setup by hand, step by step.
- [Install with Helm](../getting-started.md): thopus on a cluster you own.
