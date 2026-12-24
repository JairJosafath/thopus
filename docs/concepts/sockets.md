# What you can plug in

thopus connects to the tools you already use, through small objects that you add to
your project. Without any, the chart's Gitea and Claude Code do the work.

![The places where thopus takes what you already have. A solid line leads to what has run for real: Gitea as the Git host, and Claude Code as the agent. A dashed line leads to what is tested against fakes: GitHub and GitLab as the Git host, places to ship, chat, requests, alerts, test tools, and other models and agents.](../drawings/sockets.svg "A solid line: a real run is on record. A dashed line: only stand-ins.")

Everything on the dashed side is [Tested against fakes](../reference/status.md).

## The places

| You bring | Object | How |
| --- | --- | --- |
| A Git host: GitHub, GitLab or a Gitea of your own | `GitProvider` | [GitHub or GitLab](../github.md) |
| A place to ship: a repository, a cluster or an AWS account | `DeployTarget` | [Release and deploy](../getting-started/deploys.md), [AWS](../guides/aws.md) |
| Chat: Slack or Matrix | `Chat` | [Slack and Matrix](../guides/matrix.md) |
| Requests from GitHub, Linear or Jira | the app, a `Problem` | [Requests](../getting-started/requests.md) |
| Alerts from Alertmanager, Sentry or your own tool | `AlertSource` | [Alerts](../alerts.md) |
| Test tools: a browser, a GPU machine, a phone | `TestEnvironment` | [Test environments](../guides/test-environments.md) |
| A model or another agent program | `Agent` | [Models](../guides/models.md) |

## What fits what

- **A Git host is for good.** A part is made once on one host, and doesn't move.
  Each app can name its own.
- **Argo CD needs a part** with the Deployment `k8s-manifests`.
- **AWS needs a part** on an AWS Framework, with the Deployment `gitea-release`.
- **A GitHub or GitLab release** takes any part that has releases.

## The smallest plug

An AlertSource is a whole connection: a sender and a Secret.

```yaml {filename="alerts.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: AlertSource
metadata:
  name: alertmanager
  namespace: webshop
spec:
  type: alertmanager
  secretRef:
    name: alertmanager-webhook
```

[Alerts](../alerts.md) makes the Secret and tells Alertmanager where to send.
