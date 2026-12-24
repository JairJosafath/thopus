# Quickstart

The quickstart runs thopus on your own machine with one command and takes one
change from an idea to a merge. A scripted **stand-in** plays the agents, so you
need no account, no model key and no cluster.

![What the quickstart runs on your machine. In Docker, one Kubernetes cluster holds thopus, its Gitea and a stand-in for the agents. One change goes through: an idea, a plan, code, checks, a review and a merge by thopus. It costs nothing and needs no model key.](../drawings/on-your-laptop.svg)

Rather have your coding agent do it? [Paste it this prompt](#let-your-own-agent-do-it).

The stand-in proves that the machinery works, not that agents write good code.

## What you need

| You need | Notes |
| --- | --- |
| Docker, running | `docker info` answers without an error |
| Linux, macOS or Windows with WSL | Runs on record are on Linux |
| Intel or AMD (`amd64`), not a Mac with an M chip | thopus's images are for it only. See [the demo data](../guides/ui.md#look-around-without-a-factory) |
| About 4 CPUs and 8 GiB free | With Docker Desktop, set this in Docker's settings |
| Port 8080 free | Or choose another |
| 4 minutes or more | The first run downloads about 2.5 GB |

The script downloads `kind`, `kubectl` and `helm` if you lack them, and checks
each against a fixed checksum.

## 1. Download the script

```sh
mkdir thopus-quickstart && cd thopus-quickstart
VERSION=0.33.2
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/quickstart.sh"
```

## 2. Run it

```sh
bash quickstart.sh
```

`--dry-run` prints the main commands instead. For another port, set
`THOPUS_UI_PORT=8090` each time you run the script.
[All options](../reference/commands/quickstart.md). Its steps:

```console
==> A Kind cluster, thopus-quickstart, with a kubeconfig of its own (/home/you/.thopus/kubeconfig)
==> Agent Sandbox v1.0.4, where the agents run
==> The namespaces of the release and of Gitea
==> thopus 0.33.2: the operator, the UI, Gitea and its runners (a few minutes on a first run)
==> A Problem for the stand-in Agent, which needs no model and no token
==> The UI on http://localhost:8080
==> Waiting for the plan (open the UI to watch it)
==> Waiting for the first change to merge: an issue implemented, checked by CI and reviewed
```

A stand-in run of thopus 0.33.1 on a GitHub runner ended like this:

```console
An idea became a merged change in 3m53s, on the stand-in Agent, with no model and no key.
Task stand-in-demo-1 is Merged; each step's time is in /home/you/.thopus/timings.
```

`bash quickstart.sh --status` shows what goes on. If it stops, its last lines say why. Run it again: it goes on with the same
cluster. [More help](troubleshooting.md#the-quickstart).

## 3. Look at what it made

Open <http://localhost:8080/>, choose *Idea owner*, and open `stand-in-demo`
under *My apps*:

![An app's page: what waits on you, the box to ask for a change, what is live and the story so far](../guides/images/ui-app.webp "A larger app than yours: a webshop with four parts. Demo data.")

## 4. Open the merged change

```sh
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
kubectl -n gitea port-forward service/gitea 3000:3000
```

Leave it running, and go to
<http://localhost:3000/webshop/stand-in-demo/pulls?state=closed>. The pull
request adds one line to `stand-in-demo/STAND-IN.md`:

The repository, CI, review and merge were real. The added line is:

```console
Round 1 of the stand-in agent.
```

## With a model key

> **Status:** not tested. No run with `--key` is on record. [What the levels mean](../reference/status.md)

Real agents spend from a Claude subscription or an Anthropic API key. Run the
script without a key first, then repeat the two `export` lines of step 4 in a
new terminal. On v0.33.2 or older, [do this first](problems.md#on-v0332-or-older).
[Store your key](../install/credentials.md#store-the-claude-token-or-api-key) and
[build your first app](problems.md), or let the script ask for it:

```sh
THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key
```

It adds a second small app, `first-run`, and a real planner takes 10 to 30
minutes. The key goes into Secret `claude-credentials` in `thopus-system`. Only
the model proxy reads it.

## Remove it

```sh
bash quickstart.sh --down
```

It deletes the cluster and every repository in it, without asking. The
downloaded tools stay in `~/.thopus`.

## Without a token

**You don't need this after the script.** It is for a factory that you
[installed with Helm](../getting-started.md#1-install-the-factory), run from the
clone that page makes. [stand-in.yaml](../../config/samples/problem/stand-in.yaml) names Agent
`stand-in` for every role. It adds one Unit, `stand-in-demo`, on `go-cli` with
`gitea-release`, and files one issue:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get thopus
```

Once the change is merged, the crew tags `stand-in-demo/v0.1.0`, and CI puts
the program and its `SHA256SUMS` on the Gitea release. That takes about half an
hour:

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get problem stand-in-demo
kubectl -n webshop get problem stand-in-demo -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

Deleting the Problem removes its Unit and Crew. The repository stays:

```console
$ kubectl -n webshop delete problem stand-in-demo
```

## Let your own agent do it

Paste this prompt into Claude Code, Cursor or Codex, started in an empty folder.
Don't start it in a clone of thopus, whose rules forbid touching a cluster.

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

On v0.33.2 the first `curl` prints a 404 and the second gets the file.

The agent checks your machine, shows a plan and waits for your yes. It follows
[these instructions](agent-setup.md), which tell it never to ask for a key and
to ask before it deletes anything. Its own permission settings decide what it
can do.

Next: [build your first app](problems.md).
