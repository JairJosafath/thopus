# thopus

[![Release](https://img.shields.io/github/v/release/JairJosafath/thopus)](https://github.com/JairJosafath/thopus/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge)](https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus)

thopus is a Kubernetes operator that plans, builds and releases apps with AI agents. You describe the
app. Agents plan it, write the code and review each other's changes, all on your own cluster. Unless you say
otherwise, thopus merges an agent's change only after another agent approved it.

<!-- numbers: go run ./hack/results writes this from docs/results -->
<!-- /numbers -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/drawings/the-loop-dark.svg">
  <img src="docs/drawings/the-loop.svg" alt="How thopus works, from left to right. You ask for an online shop. In your Kubernetes cluster the planner maps it and writes issues with checklists. An implementer builds an issue, and a reviewer judges the change. thopus merges it and releases it. What breaks comes back as a proposed issue, which waits until you or a triager accept it.">
</picture>

**[Read the docs](https://jairjosafath.github.io/thopus/)** ·
[What is thopus](docs/concepts/what-is-thopus.md) ·
[The ontology](docs/concepts/how-thopus-understands.md) ·
[How agents are guided](docs/concepts/how-agents-are-guided.md) ·
[Configuration](docs/concepts/configure-it.md)

## Try it

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh
bash quickstart.sh
```

The script makes a small cluster on your machine and shows an idea become a merged change, at
<http://localhost:8080>. A script plays the agents, so you need no account and no model key. It takes Docker on
an `amd64` or `arm64` machine, about 4 CPUs and 8 GiB of memory, and four minutes or more. `bash quickstart.sh --down`
removes the cluster.

## A real change

![The merged pull request: the agent's summary, with how it met each criterion](docs/images/real-pull-request.webp)

The issue *Total an order*: 232 lines by one agent, approved by another, merged by thopus about four minutes
after the issue was ready. A real run, thopus 0.3.0, and the only one with real models that is published.

## Status

Before 1.0. From idea to release it has run on the built-in Gitea, with a script in the agents' place. Real
models: one published change. Deploys, alerts, GitHub, GitLab and AWS: tested against imitations. [Feature
status](docs/reference/status.md) has each one. Don't install it on a cluster that runs production.

By default, no merge waits for you. [Require your approval](docs/getting-started/approvals.md), and read
[what an agent can't do](docs/concepts/fence.md).

## More

[Install with Helm](docs/getting-started.md) · [Every page](docs/README.md) · [Roadmap](ROADMAP.md) ·
[Get help](docs/help/support.md) · [Report a vulnerability](SECURITY.md) ·
[Contribute](CONTRIBUTING.md) · [Governance](GOVERNANCE.md) · [Code of Conduct](CODE_OF_CONDUCT.md)

[Apache License 2.0](LICENSE), copyright The thopus Authors. The apps it scaffolds are yours, under the
license you set in their Project, or none.
