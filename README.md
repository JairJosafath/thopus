<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
    <img src="docs/images/banner.svg" width="100%" alt="thopus, the open software factory. Beside the name are five see-through layers, one above the other, with linked shapes on them: the way thopus draws what it knows about an app.">
  </picture>
</p>

<p align="center">
  <b><a href="https://jairjosafath.github.io/thopus/">Docs: jairjosafath.github.io/thopus</a></b>
</p>

<p align="center">
  <a href="docs/getting-started/quickstart.md">Quickstart</a> ·
  <a href="docs/install/where.md">Where can I run it?</a> ·
  <a href="docs/concepts/how-thopus-understands.md">The ontology</a> ·
  <a href="docs/concepts/configure-it.md">Configuration</a> ·
  <a href="docs/reference/status.md">What is proven</a> ·
  <a href="ROADMAP.md">Roadmap</a>
</p>

<p align="center">
  <a href="https://github.com/JairJosafath/thopus/releases/latest"><img src="https://img.shields.io/github/v/release/JairJosafath/thopus" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/JairJosafath/thopus"><img src="https://api.scorecard.dev/projects/github.com/JairJosafath/thopus/badge" alt="OpenSSF Scorecard"></a>
</p>

# Describe an app. Agents build it, on your own cluster.

thopus is a Kubernetes operator that plans, builds and releases apps with AI agents. Agents plan your app,
write the code and review each other's changes. Unless you say otherwise, thopus merges an agent's change
only after another agent approved it.

It is [before 1.0](#status): don't install it on a cluster that runs production.

<!-- numbers: go run ./hack/results writes this from docs/results -->
<!-- /numbers -->

<picture>
  <source media="(max-width: 767px) and (prefers-color-scheme: dark)" srcset="docs/drawings/the-loop-phone-dark.svg">
  <source media="(max-width: 767px)" srcset="docs/drawings/the-loop-phone.svg">
  <source media="(prefers-color-scheme: dark)" srcset="docs/drawings/the-loop-dark.svg">
  <img src="docs/drawings/the-loop.svg" alt="How thopus works, from left to right. You ask for an app that checks the facts in a YouTube video. In your Kubernetes cluster the planner maps it and writes issues with checklists. An implementer builds an issue, and a reviewer judges the change. thopus merges it and releases it. What breaks comes back as a proposed issue, which waits until you or a triager accept it.">
</picture>

## It knows your app

From your idea, the planner makes [the ontology](docs/concepts/how-thopus-understands.md): why the app exists, who
uses it, what happens in it, what exists, and which parts get built. In the UI you pick one thing, here *Show flags*
of the fact checker, and see all that it is tied to. Each agent gets the piece that its part needs.

<picture>
  <source media="(max-width: 767px) and (prefers-color-scheme: dark)" srcset="docs/images/explorer-phone-dark.webp">
  <source media="(max-width: 767px)" srcset="docs/images/explorer-phone.webp">
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/explorer-dark.webp">
  <img src="docs/images/explorer.webp" alt="The 3D explorer in thopus's UI, on the fact checker, with the step Show flags picked. Lines run from it over five see-through layers: up to its goal, Flags while watching, and to the Viewer whom it tells, to the steps that lead to it, to the Source, Verdict and Statement that it reads, and down to the part that gets built, viewer-side-panel. All else is small and grey.">
</picture>

<sub>The fact checker is made up. A question mark is something nobody has said yet. The explorer is on main, and
comes with the release after 0.33.2.</sub>

## Try it

```sh
curl -fsSLO https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh && bash quickstart.sh
```

One command on your own machine. You don't need to know Kubernetes: the script brings a small cluster inside
Docker, and you work in the browser. It shows an idea become a merged change, at
<http://localhost:8080>. A script plays the agents, so you need no account and no model key. It takes Docker on
an `amd64` machine, about 4 CPUs and 8 GiB of memory, and four minutes or more. ARM, such as a Mac with an M chip,
needs 0.34.1 or later. `bash quickstart.sh --down` removes the cluster.

Then [set it up](docs/getting-started/set-up.md) in the browser and [build an app of your
own](docs/getting-started/problems.md). For a team there is a [production
install](docs/getting-started/dedicated.md), one command too.

## A real change

<picture>
  <source media="(max-width: 767px)" srcset="docs/images/merged-pull-request-phone.webp">
  <img src="docs/images/merged-pull-request.webp" alt="Pull request 2 in Gitea, Total an order, merged.">
</picture>

The issue *Total an order*: 232 lines by one agent, approved by another, merged by thopus about four minutes
after the issue was ready. A real run, thopus 0.3.0, and the only one with real models that is published.

## Status

| What | How far it is tested |
| --- | --- |
| From idea to release, on the built-in Gitea | Run on a Kind cluster, with a script in the agents' place |
| Real models | One published change |
| GitLab | Run weekly on GitLab's own server, with a script in the agents' place |
| GitHub, AWS, deploys and alerts | Tested against imitations |

[Feature status](docs/reference/status.md) has each part. By default, no merge waits for you: [require your
approval](docs/guides/approvals.md), and read [what an agent can't do](docs/concepts/fence.md).

## Get help, or help

- [Ask or report a problem](docs/help/support.md). A vulnerability goes [here](SECURITY.md), never into an issue.
- [Contribute](CONTRIBUTING.md): from an issue to a merge. [Governance](GOVERNANCE.md) says who decides, and
  the [Code of Conduct](CODE_OF_CONDUCT.md) holds for people and agents.

## Your responsibility

You run thopus at your own responsibility. Its agents write, review and merge code, spend money on your
accounts and use the credentials you give, and what they build is yours to check. [Your
responsibility](docs/install/responsibility.md) says what you can do about each. The license below gives thopus as
it is, without a warranty.

[Apache License 2.0](LICENSE), copyright The thopus Authors. The apps it scaffolds are yours, under the
license you set in their Project, or none.
