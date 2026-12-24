# Get help and report a problem

You report a problem as an issue on GitHub, with the output of seven commands.
A security problem is the exception: that goes [through the security
policy](../../SECURITY.md), never in an issue.

## First

1. Look for what you see in [Troubleshooting](../getting-started/troubleshooting.md).
2. Look in the [questions and answers](faq.md).
3. Look in [Feature status](../reference/status.md) whether the feature has run
   for real yet. If it hasn't, your report is worth more, not less.
4. Search the [issues](https://github.com/JairJosafath/thopus/issues?q=is%3Aissue),
   the closed ones too.

## Collect the facts

These commands change nothing. Replace `webshop` with your project:

```bash
helm -n thopus-system list
kubectl version
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get problems,units,crews,tasks
kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=200
```

For one object that is stuck, add what it says of itself:

```bash
kubectl -n webshop describe task NAME
```

> [!CAUTION]
> Issues are public. Read what you paste, and take out host names, people's names
> and the text of private issues. Never paste a token, a password, or the output
> of `kubectl get secret -o yaml`. If you did, replace that credential first, and
> then edit the issue.

## Report it

| You have | Use |
| --- | --- |
| A question these pages don't answer | [Report from an install](https://github.com/JairJosafath/thopus/issues/new?template=user-report.yml), with your question under *What happened* |
| Something wrong, or that could be better, on your install | [Report from an install](https://github.com/JairJosafath/thopus/issues/new?template=user-report.yml) |
| A bug you can describe step by step | [Bug report](https://github.com/JairJosafath/thopus/issues/new?template=bug.yml) |
| Something you miss | [Feature request](https://github.com/JairJosafath/thopus/issues/new?template=feature.yml) |
| A template you want, or one that is wrong | [Template](https://github.com/JairJosafath/thopus/issues/new?template=template.yml) |
| **A security problem** | **No issue.** Follow the [security policy](../../SECURITY.md), which reports it privately. |

Say which release you run, what you did, what you saw and what you expected.

## What to expect

- thopus is open source, and answers come from its maintainers and the people
  who use it. There is no promised time for an answer to an issue. A security
  report is acknowledged within 3 business days.
- Only the newest release gets fixes. If yours is older,
  [upgrade](../install/upgrade.md) and look whether the problem is still there.
- thopus has no 1.0 release yet, so a new version can change how things work. The
  [release notes](https://github.com/JairJosafath/thopus/releases) say what
  changed.
