# thopus

[![Release](https://img.shields.io/github/v/release/JairJosafath/thopus)](https://github.com/JairJosafath/thopus/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge)](https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus)

Say what your app should do. AI agents plan it, build it and judge each other's work, on your own
Kubernetes cluster. thopus merges and ships it, and you decide what waits for your yes.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/drawings/the-loop-dark.svg">
  <img src="docs/drawings/the-loop.svg" alt="How thopus works. Ada asks for an online shop. Inside her own Kubernetes cluster her sentence becomes a map of the shop. The map and her rules go to the agents: one plans, one builds, one reviews, each in a sandbox of its own. The operator merges, no agent can, and ships the release where she chooses. What breaks there comes back as an issue, and the agents go round again.">
</picture>

**[Read the docs](https://jairjosafath.github.io/thopus/)** ·
[What is thopus](docs/concepts/what-is-thopus.md) ·
[The ontology](docs/concepts/how-thopus-understands.md) ·
[How agents are guided](docs/concepts/how-agents-are-guided.md) ·
[Make it yours](docs/concepts/configure-it.md)

## See it go round

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh
```

A script plays the agents, so you need no account and no model key. You do need Docker on an `amd64`
machine, about 4 CPUs and 8 GiB of memory. After four minutes or more an idea is a merged
change, at <http://localhost:8080>. `bash quickstart.sh --down` removes it all. Then go on
[with real agents](docs/getting-started/quickstart.md#with-a-model-key).

## A real one

![The merged pull request: the agent's summary, with how it met each criterion](docs/images/real-pull-request.webp)

The issue *Total an order*: 232 lines by one agent, judged by another, merged by thopus about four
minutes after it was labelled ready. It's from thopus 0.3.0, the only run with real models that we have
published.

## Before you count on it

thopus is before 1.0, and only the newest release gets fixes. The whole loop has run only on the Gitea it
brings; GitHub, GitLab, AWS and the others were tested against imitations.
[Feature status](docs/reference/status.md) has each one. Don't install it where production runs.

By default a change merges when its checks pass and a second agent approves. [Say which ones wait for
you](docs/getting-started/approvals.md), and read [what an agent can't do](docs/concepts/fence.md).

## More

[Install with Helm](docs/getting-started.md) · [Every page](docs/README.md) · [Roadmap](ROADMAP.md) ·
[Get help](docs/help/support.md) · [Report a vulnerability](SECURITY.md) ·
[Contribute](CONTRIBUTING.md) · [Governance](GOVERNANCE.md) · [Code of Conduct](CODE_OF_CONDUCT.md)

[Apache License 2.0](LICENSE), copyright The thopus Authors. The apps it scaffolds are yours, under the
license you set in their Project, or none.
