# Questions and support

You report a problem as an issue on GitHub, with the output of seven commands. A
security problem goes through the [security policy](../../SECURITY.md) instead, never
in an issue.

## Common questions

| Question | Answer |
| --- | --- |
| Do I need a Claude account to try it? | No: the [quickstart](../getting-started/quickstart.md) has a stand-in |
| What does it cost? | The software is free. You pay for the cluster and the [model](../operate/cost.md) |
| Can it use my cluster, or ARM? | [Requirements](../install/requirements.md): not beside production, `amd64` only |
| Does it merge by itself? | Yes, unless you [require your approval](../getting-started/approvals.md) |
| Does my code leave the cluster? | [Yes, to the model's provider](../concepts/where-it-runs.md#what-leaves-the-cluster). Agents can reach public sites |
| Can an agent read my model key? | Not the shared one. [A project's own](../install/credentials.md#give-one-project-its-own-credential), yes |
| Does it report to its makers? | No. Nodes fetch images from `ghcr.io` |
| GitHub, GitLab, or a repository I have? | [Yes](../github.md), tested against fakes. [Adopt](../adopt.md) a repository |
| Does uninstalling delete repositories? | [No](../install/uninstall.md#what-goes-and-what-stays) |
| Is it highly available? | No: [Gitea is one pod](../getting-started/operations.md) |
| Without internet? | No: agents need their model, builds fetch packages |
| Add or remove a project? | [Day to day](../getting-started/operations.md) |
| Gitea's admin password? | [The built-in Gitea](../operate/gitea.md#the-admin-password) |
| Why did an Agent's model go back? | The chart sets it: change `agents.<role>.model` in your settings |
| Can agents use MCP servers? | Yes, from `.mcp.json`, which a person commits. Not with `lean` |
| I deleted a repository | It isn't made again. Delete the part too |

## How do I stop everything at once?

This stops new work. A run under way goes on to its end:

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

Set the number back to start again. For one app,
[pause it](../install/upgrade.md#pause-the-work-first).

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
except 3 business days for a security report. Only the newest release gets fixes.
[Roadmap](../../ROADMAP.md) says what comes next.
