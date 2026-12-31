# Questions and support

You report a problem as an issue on GitHub, with a few facts about your install. A
security problem goes through the [security policy](../../SECURITY.md) instead, never
in an issue.

## Common questions

| Question | Answer |
| --- | --- |
| Do I need a Claude account? | Not to try the [quickstart](../getting-started/quickstart.md): it has a stand-in. Real work needs a Claude token, an API key or [another model](../guides/models.md) |
| What does it cost? | The software is free. You pay for the cluster and the [model](../operate/cost.md). Set [a daily budget](../operate/cost.md#limit-the-cost-of-a-day) before you start |
| Can I use my cluster? | Only if everyone who can use thopus [may run code on it](../install/requirements.md#what-the-factory-trusts). Keep it away from production |
| Can I try it on my laptop? | Yes: Linux, macOS or Windows with WSL, with Docker. Recorded runs are on Linux and WSL |
| ARM? | Yes, from 0.34.1: every image but the Android emulator's is for `amd64` and `arm64`. CI runs the quickstart on ARM Linux; an ARM Mac is untried |
| Does it merge by itself? | Yes, unless you [require your approval](../guides/approvals.md) |
| Does my code leave the cluster? | [Yes, to the model's provider](../concepts/where-it-runs.md#what-leaves-the-cluster). Agents can reach public sites |
| Can an agent read my model key? | Not the shared one. [A project's own](../advanced/agents.md#give-one-project-its-own-credential), yes |
| Does it report to its makers? | No. Nodes fetch images from `ghcr.io` |
| GitHub, GitLab, or a repository I have? | [Yes](../guides/github.md), each [tested to its own level](../reference/status.md#git-hosts). [Adopt](../guides/adopt.md) a repository |
| Does uninstalling delete repositories? | [No](../install/uninstall.md#what-goes-and-what-stays) |
| Is it highly available? | No: [Gitea is one pod](../getting-started/operations.md#when-a-node-goes-away) |
| Without internet? | Not as it is: agents need their model, builds fetch packages. You can name [your own registry](../getting-started/dedicated.md#use-your-own-registry) and [a model you host](../guides/models.md#a-model-you-host) |
| Gitea's admin password? | After the quickstart, `bash quickstart.sh --open git` prints it. Else [ask whoever runs the cluster](../operate/gitea.md#the-admin-password) |
| Do I need to know Kubernetes? | No. The UI and the installers do it. A few things [stay with whoever runs the cluster](../concepts/configure-it.md#what-stays-with-whoever-runs-the-cluster) |
| Can agents use MCP servers? | Yes, from `.mcp.json`, which a person commits. Not with `lean` |
| Add or remove a project? | [Change the list of projects](../getting-started/operations.md#add-or-remove-a-project) |
| I deleted a repository | It isn't made again. Delete the part too |

## How do I stop everything at once?

On each app's page press *Pause*, and then *Pause runs*. Do the same with *Pause crew* and *Pause runs* **on each crew
that you wrote yourself**. Agents save their work and stop at their next step. The page says what still runs. *Resume*
and *Resume runs* start it all again.

Whoever runs the cluster can then also [turn thopus itself off](../advanced/day-to-day.md#stop-everything).

## Collect the facts

First look in [Troubleshooting](troubleshooting.md), in [Feature
status](../reference/status.md) and in the
[issues](https://github.com/JairJosafath/thopus/issues?q=is%3Aissue), closed ones too. Then copy:

| What | Where |
| --- | --- |
| The version | *About*, in the UI |
| What is stuck, and its reason | *Health* |
| *Conditions*, on the page of the app, part or work | Turn on *Advanced mode* in **Account settings**, *Preferences* |
| After the quickstart | `bash quickstart.sh --status` |

If whoever helps you asks for logs, whoever runs the cluster [collects them](../advanced/troubleshooting.md#collect-the-facts).

> [!CAUTION]
> Issues are public. Take out host names, people's names and private text. Never paste a
> token or a password. If you did, replace that credential.

## Report it

| You have | Use |
| --- | --- |
| A question, or trouble on your install | [Report from an install](https://github.com/JairJosafath/thopus/issues/new?template=user-report.yml) |
| A bug you can describe step by step | [Bug report](https://github.com/JairJosafath/thopus/issues/new?template=bug.yml) |
| Something you miss | [Feature request](https://github.com/JairJosafath/thopus/issues/new?template=feature.yml) |
| A template you want or that is wrong | [Template](https://github.com/JairJosafath/thopus/issues/new?template=template.yml) |

Say the release, what you did, saw and expected. There is no promised answer time,
except 3 business days for a security report. Only the newest release gets fixes. There
is no 1.0 yet, so a new version can change how things work.
[Roadmap](../../ROADMAP.md) says what comes next.
