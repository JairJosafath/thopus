# Quickstart: the whole loop on your own machine

One command starts a small factory in Docker and takes a first change through
it: a plan, a repository, an issue, code, CI, a review and a merge. A scripted
**stand-in** plays the AI agents, so you need no account, no model key and no
Kubernetes cluster. At the end you have that factory running, with one merged
pull request that you can open.

The stand-in proves that the machinery works, not that agents write good code.
Its whole change is one line in one text file. [With a model
key](#with-a-model-key), real agents build on the same factory.

## What you need

- **Docker**, installed and running. `docker info` must answer without an
  error.
- **Linux, macOS or Windows with WSL.** The runs on record are on Linux; nobody
  has recorded one on macOS or in WSL. On Windows, run everything inside WSL.
- **An Intel or AMD (`amd64`) processor.** thopus's images are for it only.
  Nobody has shown that they run on an Apple silicon Mac or another ARM
  machine. There you can still [look around the UI with made-up
  data](../guides/ui.md#look-around-without-a-factory).
- **About 4 CPUs and 8 GiB of memory free.** On a Mac or with Docker Desktop
  that is what Docker's settings give it, not what the machine has.
- **Port 8080 free** on your machine, for the web page. If it is taken, see
  [step 2](#2-run-it).
- **Four minutes or more.** The first time may take much longer, because it
  downloads about 2.5 GB of container images.

It costs nothing. You don't need `kind`, `kubectl` or `helm`: the script
downloads what is missing into its own folder and checks each download against
a fixed checksum.

To have your own coding agent do all this, [paste it a prompt](ai-agent.md).

## 1. Download the script

Make a folder for it and download the script of this release:

```sh
mkdir thopus-quickstart && cd thopus-quickstart
```

```sh
VERSION=0.33.2
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/quickstart.sh"
```

You now have `quickstart.sh`. To see the main commands it would run, without
making a cluster, add `--dry-run`. It may download `kind`, `kubectl` and `helm`
first:

```sh
bash quickstart.sh --dry-run
```

## 2. Run it

```sh
bash quickstart.sh
```

If something else uses port 8080, choose another:
`THOPUS_UI_PORT=8090 bash quickstart.sh`. Set the same port each time you run
the script. [The script's reference](../reference/commands/quickstart.md) has
every option and variable.

Each step prints a line that starts with `==>`. Without what comes between
them, the lines are:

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

In a stand-in run of thopus 0.33.1, on a GitHub-hosted machine with 4 CPUs, the
cluster was up after 45 seconds, thopus after 2m25s, the plan after 3m06s and
the merge after 3m53s.

- [Kind](https://kind.sigs.k8s.io/) runs a Kubernetes cluster in Docker. The
  script never touches your other clusters or your `~/.kube/config`.
- **Gitea** is a Git host, like a small GitHub, with its own CI runners.
- A [**Problem**](../concepts/model.md#three-words) says in plain words what an
  app is for. This one asks for a small command-line tool.

The plan and the merge get at most 20 minutes each. That stand-in run ended with
this, and with the commands of the steps below:

```console
An idea became a merged change in 3m53s, on the stand-in Agent, with no model and no key.
Task stand-in-demo-1 is Merged; each step's time is in /home/you/.thopus/timings.

  Open        http://localhost:8080/?area=work
  You see     the Problem "stand-in-demo": its plan, the Unit the factory scaffolded
              for it, and its Crew's merged change. A release follows: the
              Crew prepares v0.1.0, tags it, and the release run puts the
              binaries on the Gitea release.
```

If it stops earlier, its last lines say why. Fix that and run the same command
again: it goes on with the cluster it made. [When the quickstart
stops](troubleshooting.md#the-quickstart) explains the script's messages.

## 3. Look at what it made

Open <http://localhost:8080/>. It asks what you come for: choose *Idea owner*. You
can switch at the top of the sidebar. Under *My apps*, open `stand-in-demo`:

![An app's page: what waits on you, the box to ask for a change, what is live and the story so far](../guides/images/ui-app.webp "This is a larger, made-up app: a webshop with four parts, three rounds and work that waits. Yours has one part and one round. Demo data.")

- The line below the name says how far the app is: round 1 is planned, and its
  one part is ready. A part is a [**Unit**](../concepts/model.md#a-unit), one app
  or service.
- *The story so far* has the round that planned it, and your idea.
- *Parts of your app* has the Unit. A [**Crew**](../concepts/crews.md), the group
  of agents that works on that Unit, made the merged change.

[Tour of the UI](../guides/ui.md) explains each page.

In the terminal, this lists the same:

```sh
bash quickstart.sh --status
```

The factory is still working. The Crew now prepares a release, tags
`stand-in-demo/v0.1.0`, and CI puts the finished program on the release in
Gitea.

## 4. Open the merged change

The code, the issue and the pull request are in the Gitea of your new cluster.
Point a terminal at that cluster. If you had no `kubectl`, the script's own is
in `~/.thopus/bin`:

```sh
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
```

Then open a way to Gitea, and leave this running:

```sh
kubectl -n gitea port-forward service/gitea 3000:3000
```

Go to <http://localhost:3000/webshop/stand-in-demo/pulls?state=closed>. You
don't need to sign in to read. The pull request for the issue *Stand-in: start
stand-in-demo* adds this line to `stand-in-demo/STAND-IN.md`:

```text
Round 1 of the stand-in agent.
```

The review says `Stand-in review: fine.` Around that one line, everything was
real: the repository was made from templates, CI ran the repository's own
checks, and only the **operator**, thopus's own program, merged.

## With a model key

> **Status:** nobody has recorded a run of the script with `--key` yet.
> [What the levels mean](../reference/status.md)

Real agents need a Claude subscription or an Anthropic API key, and they spend
from that account. Both ways below use the factory you have, so run the script
without a key first. In another terminal, repeat the two `export` lines of step
4. On v0.33.2 or older, then [give each Unit a repository of its
own](problems.md#on-v0332-or-older): in a shared one, a Unit in Python,
TypeScript or on AWS fails its own checks.

**The short way.** [Store your Claude token or API key](../install/credentials.md#store-the-claude-token-or-api-key).
Nothing has to restart. Then [build your first app](problems.md) on it.

**Or let the script do it.** It asks for the key and doesn't show it as you
type. Where there is no terminal to ask in, it takes the key from the variable
`THOPUS_MODEL_KEY`:

```sh
THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key
```

This adds a second small app, `first-run`, a tool that prints a greeting. A real
planner takes 10 to 30 minutes, so the script gives the plan 45 minutes, and the
first change as long again. It ends, as before, when the first change is merged.

Either way the key goes into one Secret of the cluster, `claude-credentials` in
namespace `thopus-system`. Only thopus's model proxy reads it, and the agents
never hold it.

## Remove it

```sh
bash quickstart.sh --down
```

This deletes the cluster with everything in it, the repositories the factory
made included, and doesn't ask first. The tools it downloaded stay in
`~/.thopus`; delete that folder and the one with the script to remove them
too. The Kind image stays in Docker until you remove it.

## Without a token

**You don't need this after the script: it has done the same.** It is for a
factory that you installed with Helm.

You can give the stand-in's Problem to a factory of your own as well, to see
the loop before you give the agents a key. [Install the
factory](../getting-started.md#1-install-the-factory) first, and run these
commands from the clone that page makes.

The Problem is
[config/samples/problem/stand-in.yaml](../../config/samples/problem/stand-in.yaml).
It names Agent `stand-in` for every role. The stand-in adds one Unit,
`stand-in-demo`, on the templates `go-cli` with `gitea-release`, and files one
issue for it. It plans in a minute or so:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get thopus
```

The last command lists every thopus object of the project `webshop`. The
stand-in now writes and reviews the change. Once it is merged, the Crew
prepares `v0.1.0` and tags it, and CI puts the program and its `SHA256SUMS` on
the Gitea release of `webshop/stand-in-demo`. The tag is
`stand-in-demo/v0.1.0`, because the Unit is a folder of the Problem's
repository. That takes about half an hour:

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get problem stand-in-demo
kubectl -n webshop get problem stand-in-demo -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

To remove it, delete the Problem. Its Unit and Crew go with it, and the
repository stays:

```console
$ kubectl -n webshop delete problem stand-in-demo
```

## Next steps

- [Build your first app](problems.md): describe an app of your own, let real
  agents build it, and run it.
- [How a change gets built](../concepts/change.md): follow one real issue from
  its text to the merge, with what each agent wrote.
- [Install with Helm](../getting-started.md): thopus on a Kubernetes cluster
  you own.
