# Quickstart

The quickstart runs thopus on your own machine with one command and takes one
change from an idea to a merge. A scripted **stand-in** plays the agents, so you
need no account and no model key.

![What the quickstart runs on your machine. In Docker, one Kubernetes cluster holds thopus, its Gitea and a stand-in for the agents. One change goes through: an idea, a plan, code, checks, a review and a merge by thopus. It costs nothing and needs no model key.](../drawings/on-your-laptop.svg)

Rather have your coding agent do it? [Paste it this prompt](#let-your-own-agent-do-it).

The stand-in proves that the machinery works, not that agents write good code.

## What you need

| You need | Notes |
| --- | --- |
| Docker, running | `docker info` answers without an error |
| Linux, macOS or Windows with WSL | Runs on record are on Linux and WSL |
| Intel, AMD or ARM, such as a Mac with an M chip | ARM needs release 0.34.1 or later; its runs on record are on Linux |
| About 4 CPUs and 8 GiB free | With Docker Desktop, set this in Docker's settings |
| Port 8080 free | Or choose another |
| 4 minutes or more | The first run downloads about 2.5 GB |

The cluster runs inside Docker, and the script looks after it. You never have to.

## 1. Run it

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh && bash quickstart.sh
```

It saves the script in this folder, where the later commands find it. To see
first what it would run, add `--dry-run`. For another port, set
`THOPUS_UI_PORT=8090` each time. [All options](../reference/commands/quickstart.md).

A stand-in run of thopus 0.33.1 on a GitHub runner ended like this:

```console
An idea became a merged change in 3m53s, on the stand-in Agent, with no model and no key.
Task stand-in-demo-1 is Merged; each step's time is in /home/you/.thopus/timings.
```

If it stops, its last lines say why. Run it again: it goes on where it was.
[More help](../help/troubleshooting.md#the-quickstart).

## 2. Look at what it made

Open <http://localhost:8080/>, choose *Idea owner*, and open `stand-in-demo`
under *My apps*. Its story shows the plan, the issue and the merge.

## 3. Make it yours

[`after v0.34.1`](../reference/status.md) The script ends with a link. Open it and
choose a password: from then on only you can change anything. The link works once,
for 24 hours. For a new one:

```sh
bash quickstart.sh --new-code
```

![The page Make this thopus yours, with the setup code filled in and two fields for a password](../guides/images/crop-claim.webp "The first sign-in. Demo data.")

## 4. Open the merged change

[`after v0.34.1`](../reference/status.md) The code is on a Git host that thopus brings along. This opens it in your browser
and prints your sign-in for it:

```sh
bash quickstart.sh --open git
```

Go to <http://localhost:3000/webshop/stand-in-demo/pulls?state=closed>. The pull
request adds this line to `stand-in-demo/STAND-IN.md`:

```console
Round 1 of the stand-in agent.
```

The repository, CI, review and merge were real. Only the agent is scripted.

## With a model key

> **Status:** not tested. No run with a key is on record. [What the levels mean](../reference/status.md)

Real agents spend from your model account, and [what they do is your
responsibility](../install/responsibility.md). [Set up](set-up.md) takes you from here
to your first real app, in the browser. Or let the script ask for the key:

```sh
bash quickstart.sh --key
```

It adds a second small app, `first-run`, and a real planner takes 10 to 30
minutes. Only the part of thopus that talks to the model can read the key.

## Keep it, or remove it

| To | Run |
| --- | --- |
| See what goes on | `bash quickstart.sh --status` |
| Open the UI again, after a restart too | `bash quickstart.sh --open` ([`after v0.34.1`](../reference/status.md)) |
| Move to a new release | [Upgrade](../install/update.md) |
| Remove it, **with every app and repository in it** | `bash quickstart.sh --down` |

`--down` doesn't ask. The downloaded tools stay in `~/.thopus`, and Docker keeps
the image `kindest/node` and the network `kind`.

## Let your own agent do it

Paste this prompt into Claude Code, Cursor or Codex, started in an empty folder.
Don't start it in a clone of thopus, whose rules forbid touching a cluster.

```text
Set up thopus for me on this machine. Work in a new, empty folder that is not
inside a Git repository.

Download your instructions there with curl, not with a web-fetch or search
tool that may shorten them:

VERSION=0.34.1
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



The agent checks your machine, shows a plan and waits for your yes. It follows
[these instructions](agent-setup.md), which tell it never to ask for a key and
to ask before it deletes anything. Its own permission settings decide what it
can do.

Next: [Set up](set-up.md), then [build your first app](problems.md).
