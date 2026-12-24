# thopus

[![Release](https://img.shields.io/github/v/release/JairJosafath/thopus)](https://github.com/JairJosafath/thopus/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge)](https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus)

thopus runs AI agents on your Kubernetes cluster that turn issues into reviewed, merged and released changes.
It is the open source alternative to Warp's software factory ([how they compare](docs/comparison.md)).

For example: the issue *Total an order* asks for a command that adds up the lines of an order. One
agent wrote it with its tests, CI passed, and a second agent checked it against the issue's five
criteria. thopus merged it about four minutes after the issue was labelled ready, and filed three of
the reviewer's remarks as issues.

![The merged pull request: the agent's summary, with how it met each criterion](docs/images/real-pull-request.webp)

*That pull request, with Claude Sonnet writing and Claude Opus reviewing. It is from thopus 0.3.0, the
only published run with real models.*

**[Documentation](https://jairjosafath.github.io/thopus/)** ·
[What is thopus](docs/concepts/what-is-thopus.md) · [Quickstart](#quickstart) · [Status](#status)

## Quickstart

This takes an idea to a merged change on your own machine. A script plays the agents, so you need no
account and no model key. You do need:

- Docker, running, with about 4 CPUs and 8 GiB of memory free;
- Linux, macOS or WSL on an Intel or AMD processor (`amd64`). The runs on record are on Linux;
- port 8080 free, and room for about 2.5 GB of images.

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh
```

It makes a Kubernetes cluster in Docker, installs thopus, a Git host and CI, and ends like this (a
stand-in run on a GitHub-hosted machine):

```console
An idea became a merged change in 3m53s, on the stand-in Agent, with no model and no key.
```

Open <http://localhost:8080> to see the plan and the merged change. The change only adds a line to
`STAND-IN.md`: it shows the path, not what a model writes. `bash quickstart.sh --down` removes the
cluster. The [guide](docs/getting-started/quickstart.md) explains each step. For real agents, go on
[with a model key](docs/getting-started/quickstart.md#with-a-model-key).

## How it works

You describe an app as a **Problem**:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: orders, namespace: webshop}
spec:
  idea: >-
    A command-line tool for our shop. It reads the lines of an order, a
    quantity and a price on each, and prints what the customer owes.
```

1. **Plan.** An agent splits it into **Units**, one app or service each, and files the first issues.
2. **Scaffold.** thopus writes each Unit's starting code from
   [templates](docs/templates.md) for Go, Python, TypeScript or AWS, with tests and CI.
3. **Build.** A **Crew**, the agents of one Unit, takes issues that are ready. One agent writes the
   change, CI runs, another reviews. What fails goes back, for three rounds by default.
4. **Merge and ship.** thopus merges, [releases](docs/getting-started/releases.md) and
   [deploys](docs/getting-started/deploys.md). A deploy that fails becomes an issue.

You can also write the Units and issues yourself, or [adopt a repository](docs/adopt.md).
[How a change gets built](docs/concepts/change.md) follows one issue.

## What agents cannot do

- **Merge.** Only the operator, thopus's own program, can, and only the commit that was judged.
- **Use your cluster.** An agent works in a pod with no credential for the cluster's API.
- **See the shared model key.** A proxy outside the pod adds it.
- **Change CI files in passing.** That takes [a separate
  change](docs/concepts/fence.md#what-an-agent-can-change), judged by another agent. You can't yet
  require a person for it.

They can reach any public site over HTTPS, and their changes merge without a person until you
[say which ones wait](docs/getting-started/approvals.md). [The fence](docs/concepts/fence.md) has
each limit and where it ends.

## Status

thopus is before 1.0, and only the newest release gets fixes.

- **Run end to end:** issue to release on the built-in Gitea, with stand-in agents, for each minor
  release. With real models: the run above.
- **Built, tested only against fakes:** GitHub, GitLab, Slack, Matrix, Linear, Jira and AWS. OpenAI's
  Codex is experimental.
- **Don't:** install it where production runs, or share one install between teams that must not see
  each other's work.

[Feature status](docs/reference/status.md) has every feature and the known problems, the
[roadmap](ROADMAP.md) what comes next.

## Documentation

The [docs site](https://jairjosafath.github.io/thopus/) has search and a version for each release. To
start here:

- [Build your first app](docs/getting-started/problems.md) with real agents.
- [Install with Helm](docs/getting-started.md) on Kubernetes 1.30 or later, after
  [what it needs](docs/install/requirements.md).
- [Choose a Git host](docs/guides/git-hosts.md): Gitea, GitHub or GitLab.
- [Choose models](docs/guides/models.md), and [control what they cost](docs/operate/cost.md).
- [Look something up](docs/README.md): every page, with the reference.

## Help and contributing

[Get help](docs/help/support.md) says where to ask and what to send. Report a vulnerability
[privately](SECURITY.md), never in an issue. To change thopus, start with
[CONTRIBUTING.md](CONTRIBUTING.md); it needs no cluster. [GOVERNANCE.md](GOVERNANCE.md) says who
decides, and the [Code of Conduct](CODE_OF_CONDUCT.md) applies.

## License

[Apache License 2.0](LICENSE), copyright The thopus Authors. The apps it scaffolds are yours, under
the license you set in their Project's `spec.license`, or none.
