# Set up with an AI agent

Use this when you would rather not type the [Quickstart](quickstart.md)
yourself. You paste one prompt into the coding agent you already use, such as
Claude Code, Cursor or Codex. It looks at your machine, shows you a short plan
and starts only after your yes.

You get the same small factory, with one change that went from an idea to a
merge. It needs no model key for thopus, because a scripted stand-in plays the
factory's agents. Your own agent uses its own account, as always.

## What you need

- **What the [Quickstart needs](quickstart.md#what-you-need):** Docker, an
  `amd64` machine with Linux, macOS or WSL, and about 4 CPUs and 8 GiB of memory
  free. The runs on record are on Linux. Your agent checks the machine for you.
- **An agent that can run commands** in a terminal on your own machine.
- **A new, empty folder.** Start your agent there, not in a clone of thopus: the
  clone tells agents never to touch a cluster, and yours would be right to
  refuse.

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
If that release has no such file yet, the first `curl` prints a 404 and the second
takes the file from `main`; that is fine. You can read the [instructions it
follows](agent-setup.md) first.

## 2. Read the plan and say yes

The agent tells you what it found, what it will make and download, where the
files go and how to undo it. Nothing has changed on your machine yet, apart from
the downloaded instructions. Say yes, or say what you want different.

By default it makes a cluster of its own on this machine. To install on a
Kubernetes cluster that you own instead, say so ([what it
needs](../install/requirements.md)). It then asks which one, and asks again
before it changes it.

## 3. See that it worked

The agent runs the release's script and tells you each step. This takes from
about four minutes to well over half an hour, depending on your machine and your
network. At the end it shows you:

- the merged change, by the name of its Task (one issue being worked), such as
  `stand-in-demo-1`;
- that every part of the factory is running;
- the address of the web page, <http://localhost:8080/> unless that port was
  taken.

Don't take its word for it. Open the address and find the app `stand-in-demo`.
Then [open the merged change](quickstart.md#4-open-the-merged-change).

## 4. Use real agents, if you like

This is the one step that you do yourself, so that your key never passes
through your agent. In a terminal of your own, follow [With a model
key](quickstart.md#with-a-model-key), in the folder the agent worked in. If the
agent chose other names or another port, put them in front of each command, as
it tells you. This spends from your account.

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
the cluster `thopus-quickstart`, with everything the factory made in it, without
asking. The downloaded tools stay in `~/.thopus` until you delete that folder.

On a cluster that you own, follow [Uninstall](../install/uninstall.md) instead.

## When it doesn't work

- **The agent refuses.** It may run in a clone of thopus, or its own rules
  forbid clusters. Start it in an empty folder, or run the
  [Quickstart](quickstart.md) yourself.
- **The script stops.** The agent shows you its last lines, which say why.
  [When the quickstart stops](troubleshooting.md#the-quickstart) explains them.
  Running the same command again goes on with the cluster it made.

## Next steps

- [Build your first app](problems.md): describe an app, let real agents build it,
  and run it.
- [Tour of the UI](../guides/ui.md): what each page of the web page is for.
- [Install with Helm](../getting-started.md): thopus on a cluster you own, by
  hand.
