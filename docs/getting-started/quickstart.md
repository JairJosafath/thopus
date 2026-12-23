# Quickstart: the whole loop on your own machine

One command starts a small factory on your machine and takes a first change
through it: a plan, a repository, an issue, code, CI, a review and a merge.
A scripted **stand-in** plays the AI agents, so you need no account, no model
key and no Kubernetes cluster.

On a GitHub-hosted machine this takes about four minutes. Yours may take
longer the first time, because it downloads about 2.5 GB of container images.

Rather have your own coding agent do this? [Set up with an AI
agent](ai-agent.md) has a prompt to paste.

## Before you start

- **Docker**, installed and running. `docker info` must answer without an
  error.
- **Linux, macOS or Windows with WSL.** On Windows, run everything inside WSL.
- **An Intel or AMD (`amd64`) processor.** thopus's images are for it only.
  Nobody has shown that they run on an Apple silicon Mac or another ARM
  machine.
- **About 4 CPUs and 8 GiB of memory free.** On a Mac or with Docker Desktop
  that is what Docker's settings give it, not what the machine has.
- **Port 8080 free** on your machine, for the web page. If it is taken, see
  [step 2](#2-run-it).

You don't need `kind`, `kubectl` or `helm`. The script downloads what is
missing into its own folder and checks each download against a fixed checksum.
For a cluster that you have, see [what it needs](../install/requirements.md).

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

The script says what it is doing in lines that start with `==>`:

1. It makes a Kubernetes cluster of its own, in Docker, with
   [Kind](https://kind.sigs.k8s.io/). It never touches your other clusters or
   your `~/.kube/config`.
2. It installs thopus: the operator, the web page, and Gitea, a Git host with
   its CI runners.
3. It describes a [**Problem**](../concepts/model.md#three-words), a small
   command-line tool in one sentence, and gives it to the stand-in.
4. It waits for the plan, and then for the first change to merge. It gives each
   at most 20 minutes.

At the end you see something like this:

```console
An idea became a merged change in 3m53s, on the stand-in Agent, with no model and no key.
Task stand-in-demo-1 is Merged; each step's time is in /home/you/.thopus/timings.
```

If it stops earlier, its last lines say why. Fix that and run it again: it goes on with the cluster it made.
[Troubleshooting](troubleshooting.md) has the common causes.

## 3. Look at what it made

Open <http://localhost:8080/>. It asks what you come for: choose *Not now*. You
can pick a role later.

You see the app `stand-in-demo`: its plan, the one part (a
[**Unit**](../concepts/model.md#a-unit)), which is a folder of the app's
repository, and the merged change of its [**Crew**](../concepts/crews.md), the
group of agents that works on it.

In the terminal, this lists the same:

```sh
bash quickstart.sh --status
```

The factory is still working. The Crew now prepares a release, tags
`stand-in-demo/v0.1.0`, and CI puts the finished program on the release in
Gitea.

To use `kubectl` yourself, point this terminal at the script's cluster. If you
had no `kubectl`, the script's own is in `~/.thopus/bin`:

```sh
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
kubectl -n webshop get problems,units,crews,tasks
```

## With a model key

The same command with `--key` runs real AI agents in place of the stand-in.
You need a Claude subscription or an Anthropic API key, and it spends from
that account.

### Get a Claude token or an API key

For a subscription, run `claude setup-token` with the [Claude
Code](https://code.claude.com/docs) program. For the API, make a key in the
Anthropic Console. [Give the agents a model
credential](../install/credentials.md) says where it is kept and how to replace
it.

### Run it with the key

The script asks for the key and doesn't show it as you type. Where there is no
terminal to ask in, it takes the key from the variable `THOPUS_MODEL_KEY`:

```sh
THOPUS_WAIT_MINUTES=45 bash quickstart.sh --key
```

A real planner takes 10 to 30 minutes. The script gives the plan 45 minutes, and
the first change as long again.

This adds a second small app, `first-run`, to the cluster you have, or makes
the cluster first. It ends, as before, when the first change is merged.

The key goes into one Secret of the cluster, `claude-credentials` in namespace
`thopus-system`. Only thopus's model proxy reads it, and the agents never hold
it.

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

## What next

- [Your first Problem](problems.md): describe an app of your own, and let real
  agents plan and build it.
- [Your first app](first-app.md): make the same objects by hand, to see how
  they fit together.
- [Install with Helm](../getting-started.md): thopus on a Kubernetes cluster
  you own.
