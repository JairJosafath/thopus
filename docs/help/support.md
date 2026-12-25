# Questions and support

You report a problem as an issue on GitHub, with the output of seven commands. A
security problem goes through the [security policy](../../SECURITY.md) instead, never
in an issue.

## Common questions

| Question | Answer |
| --- | --- |
| Do I need a Claude account? | Not to try the [quickstart](../getting-started/quickstart.md): it has a stand-in. Real work needs a Claude token, an API key or [another model](../guides/models.md) |
| What does it cost? | The software is free. You pay for the cluster and the [model](../operate/cost.md). Set `taskBudgetUSD` on the crew before you start |
| Can I use my cluster? | Only if everyone who can use thopus [may run code on it](../install/requirements.md#what-the-factory-trusts). Keep it away from production |
| Can I try it on my laptop? | Yes: Linux, macOS or Windows with WSL, with Docker. Recorded runs are on Linux only |
| ARM? | Yes, from 0.34.0: every image but the Android emulator's is for `amd64` and `arm64`. Every Saturday GitHub's arm64 Linux builds the code and runs the quickstart to a merged change; nobody has run it on an ARM Mac yet |
| Does it merge by itself? | Yes, unless you [require your approval](../getting-started/approvals.md) |
| Does my code leave the cluster? | [Yes, to the model's provider](../concepts/where-it-runs.md#what-leaves-the-cluster). Agents can reach public sites |
| Can an agent read my model key? | Not the shared one. [A project's own](../guides/models.md#give-one-project-its-own-credential), yes |
| Does it report to its makers? | No. Nodes fetch images from `ghcr.io` |
| GitHub, GitLab, or a repository I have? | [Yes](../github.md), tested against fakes. [Adopt](../adopt.md) a repository |
| Does uninstalling delete repositories? | [No](../install/uninstall.md#what-goes-and-what-stays) |
| Is it highly available? | No: [Gitea is one pod](../getting-started/operations.md#when-a-node-goes-away) |
| Without internet? | Not as it is: agents need their model, builds fetch packages. You can name [your own registry](../getting-started/dedicated.md#use-your-own-registry) and [a model you host](../guides/models.md#a-model-you-host) |
| Gitea's admin password? | [The built-in Gitea](../operate/gitea.md#the-admin-password) |
| Why did an Agent's model go back? | The chart sets it: change `agents.<role>.model` in your settings |
| Can agents use MCP servers? | Yes, from `.mcp.json`, which a person commits. Not with `lean` |
| Add or remove a project? | [Change the list of projects](../getting-started/operations.md#add-or-remove-a-project) |
| I deleted a repository | It isn't made again. Delete the part too |

## How do I stop everything at once?

To stop agents that are running, first [pause each app](../getting-started/approvals.md#pause-an-app),
**and each crew you wrote yourself**, with `paused` and `pauseRuns`. They save their work and stop at
their next step. The condition `Paused` of the app, or of that crew, says what still runs. When
nothing does, turn the operator off, so that nothing new starts. If you turn it off first, running
agents go on to their end:

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

To start again, set `--replicas=1`, or `2` on a [production install](../getting-started/dedicated.md).
Then set `paused` and `pauseRuns` to `false` on what you paused.

## Collect the facts

First look in [Troubleshooting](../getting-started/troubleshooting.md), in [Feature
status](../reference/status.md) and in the
[issues](https://github.com/JairJosafath/thopus/issues?q=is%3Aissue), closed ones too. These
commands change nothing. Replace `webshop` with your project:

```bash
helm -n thopus-system list
kubectl version
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get problems,units,crews,tasks
kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=200
kubectl -n webshop describe task NAME
```

> [!CAUTION]
> Issues are public. Take out host names, people's names and private text. Never paste a
> token, a password or `kubectl get secret -o yaml`. If you did, replace that credential.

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
