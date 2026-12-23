# Quickstart: the whole loop without a token

With Docker running, on Linux, macOS or WSL:

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh            # up; --status shows the work, --down removes it all
bash quickstart.sh --key      # the same with real agents, on a Claude token or API key
```

It needs about 4 CPUs and 8 GiB of memory free. The script
([hack/quickstart.sh](../../hack/quickstart.sh) in a clone) does what this
page says, on a Kind cluster of its own: it installs the release as
[1. Install the factory](../getting-started.md#1-install-the-factory) does, then
runs the stand-in Problem below, opens the UI, and ends when the stand-in's
first change is merged, saying how long that took and each step's share in
`~/.thopus/timings`. To do it by hand on a cluster of yours, install the
factory first; no token is needed.

The *Quickstart* workflow runs the script on GitHub's hosted runner on
every change to it, every week and for each release *Verify Release*
checks, and its job summary has the time; [README](../../README.md#quickstart)
states the last one measured.

## Without a token

To watch the loop before making the token Secret, name Agent `stand-in` for
every role; the install runs without the Secret, and the model proxy's pods
are ready without it. [config/samples/problem/stand-in.yaml](../../config/samples/problem/stand-in.yaml)
does that in `webshop`. The stand-in reads the catalog and starts lean: for
this one-line idea it adds one Unit, `stand-in-demo`, on the first Framework
a Deployment ships, `go-cli` with `gitea-release`, releases it and files one
issue for it, and the Unit's Crew picks the issue up. It plans in a minute or so:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get thopus
```

The stand-in implements and reviews the issue, and once it is merged the
Crew releases the app as in [Release a Problem's app](problems.md#release-a-problems-app): it files "Prepare
v0.1.0", the stand-in does that too, the Crew tags `v0.1.0`, and the release
run puts the binaries and `SHA256SUMS` on the Gitea release of
`webshop/stand-in-demo`. The Unit lives in the folder `stand-in-demo/` of
that repository, as each Unit of a Problem does, so the tag on Gitea is
`stand-in-demo/v0.1.0`. That takes about half an hour. The factory's
*Verify Release* run checks it does for every minor release on its own, and
for a patch when a human dispatches it:

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get problem stand-in-demo
kubectl -n webshop get problem stand-in-demo -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

To have its releases on GitHub too, name it in the Problem's `spec.releases`, as
step 2 of [Release a Problem's app](problems.md#release-a-problems-app) says, with a repository and token of yours.
A Problem owns the Units it made: `kubectl -n webshop delete problem
stand-in-demo` removes it, Unit `stand-in-demo` and its Crew; the
repositories stay.

## With a model key

The same command with `--key` runs the chart's real Agents instead of the
stand-in. It asks for a Claude token (`claude setup-token`) or an Anthropic
API key, without echo; `THOPUS_MODEL_KEY` gives it where there is no
terminal:

```bash
hack/quickstart.sh --key
```

The key goes on stdin into Secret `claude-credentials` in `thopus-system`, as
[2. The agents' token](../getting-started.md#2-the-agents-token) makes it: a
token as `CLAUDE_CODE_OAUTH_TOKEN`, an API key as `ANTHROPIC_API_KEY`. Only
the model proxy reads it; the agents' sandboxes never hold it. The script
then applies [config/samples/problem/first-run.yaml](../../config/samples/problem/first-run.yaml),
a small idea on the Agents `planner`, `implementer` and `reviewer`, and
ends, as without a key, when the first change is merged. On a cluster the
script already made, it stores the key and adds that Problem next to the
stand-in's. A real planner takes 10 to 30 minutes, so with a key the script
waits up to 45 for the plan, and as long again for the merge.

Next, describe a problem of yours: [Your own first
Problem](problems.md#your-own-first-problem).
