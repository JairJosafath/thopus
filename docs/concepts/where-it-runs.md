# What runs where

An install of thopus with one project called `webshop` is eleven pods that
always run, in three namespaces. When a Crew takes an issue of `webshop`, one
more pod starts: a **sandbox**, the pod for one agent run. It ends with the run.

![A cluster with the namespace thopus-system (operator, UI, chat bot, model proxy), the optional namespace gitea, and a namespace per project with the custom resources, the agent runs and the CI pods. Outside it: you, the Git host, the model APIs, the deploys, and issues and alerts](../images/where-it-runs.svg "One Helm chart installs all of it. The picture leaves out Agent Sandbox, which you install first, and the traffic of agents and CI jobs to public sites.")

The names below are the ones the guides use. The release's namespace, `gitea`
and the projects are yours to name.

## In `thopus-system`, the release

| Pods | What they do | When |
| --- | --- | --- |
| `thopus-controller-manager` | The **operator**: starts agents, opens and merges pull requests, ships releases | Always, 1 pod; 2 in the [production install](../getting-started/dedicated.md) |
| `thopus-ui` | The web UI | On by default, 1 pod |
| `c4-model-proxy` | The **model proxy**: adds the model key to the agents' requests and passes them on | Always, 2 pods |
| `thopus-chat` | The bot for Slack or Matrix | `chat.enabled`, off by default |
| `thopus-matrix` | A small Matrix server, with a 1 GiB volume | `chat.homeserver.enabled`, off by default |

## In `gitea`, the built-in Git host

Set `gitea.enabled: false` when you use only GitHub or GitLab, and this
namespace has nothing of thopus in it.

| Pods | What they do |
| --- | --- |
| `gitea` | Repositories, issues, pull requests, packages, images and CI logs, all on one volume. That is 1 GiB unless you set `gitea.persistence.size` |
| `gitea-runner-base`, `-go`, `-image` | CI for the templates' own checks. Your projects don't use them |
| A Job after each install and upgrade | Puts the templates and the accounts into Gitea |

## In each project's namespace

A project is a namespace, listed in `gitea.projects`. `helm uninstall` leaves it.

| What | How long it lives |
| --- | --- |
| The Problems, Units, Crews, Tasks and other objects you read with `kubectl` | Until you delete them |
| A sandbox for each run of an agent, with a 1 GiB volume for its checkpoint | One run: the implementer that comes with thopus gets at most 90 minutes |
| CI pods for Gitea's jobs: `base`, `go` and `go-release` | One job each. A new pod then takes the place of the old one |
| Test environments, such as a browser | While an agent or a job uses one |

Agent runs need the [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox)
controller, in `agent-sandbox-system`. The chart doesn't install it; the
[quickstart](../getting-started/quickstart.md) and the
[install guide](../getting-started.md#1-install-the-factory) do that first.

At most two sandboxes run for each node of the cluster
(`agentSandboxes.perNode`), and further runs wait. [Requirements and
trust](../install/requirements.md#the-cluster) has what all of this asks of your
nodes.

## Where the credentials are

| Credential | Where it is kept | Who gets to use it |
| --- | --- | --- |
| The shared model key | Secret `claude-credentials` in `thopus-system` | The model proxy. No sandbox gets it |
| A key that you give to one Agent (`credentialsSecretRef`) | A Secret in the project | **The sandbox of that Agent**, which can read it |
| The agents' Git credentials | Secrets in the project: one for each Unit, which writes to its repository only, and one that only reads the project's other repositories, where the Git host allows that | The Unit's sandboxes |
| The operator's Git credential | A Secret in the project | The operator |
| A package registry's `readToken`, if you use one of your own | A Secret in the project | The sandboxes and the CI jobs, to install from it |
| Deploy targets, Linear, Jira | Secrets that you make in the project | The operator. No sandbox and no CI job gets them |
| Slack or Matrix | A Secret that you make in the project | The chat bot |
| Gitea's admin password | Secret `gitea-admin` in `gitea`, made at random | Gitea, and you |

The operator can read and write Secrets, and make and delete pods, in every
namespace. That is the main reason to give thopus [a cluster of its
own](../install/requirements.md#what-the-factory-trusts).

## What leaves the cluster

| Goes to | What is in it | Sent by | To stop it |
| --- | --- | --- | --- |
| The model provider, `api.anthropic.com` by default | Prompts: the issue, the code an agent reads, its commands and what they printed | The model proxy | Use [a model you host](../guides/models.md#a-model-you-host) |
| Any public site over HTTPS | Whatever an agent or a build sends. Mostly it fetches packages and reads documentation | Sandboxes and CI pods | The chart has no setting for it |
| GitHub or GitLab, if a project is there | Branches, pull requests, reviews, comments | The operator and the sandboxes | Use the built-in Gitea |
| `proxy.golang.org` | The path and version of a Go module you released to a public address | The operator | `goProxy: "off"` |
| Linear, Jira, Slack or a Matrix server | Updates on the work, and its questions | The operator and the chat bot | Off until you connect one |
| GitHub, GitLab or AWS, as a deploy target | Your releases | The operator | None until you add one |
| `ghcr.io`, `registry.k8s.io`, `docker.io` | Requests for images | The nodes | Use [your own registry](../install/verify.md#use-your-own-registry) |

thopus itself reports nothing to its makers: there is no usage tracking in the
operator, the UI or the model proxy. In the agents' image, Claude Code's own
telemetry is turned off.

## What comes in

Nothing has to. The built-in Gitea tells the operator about a change from inside
the cluster. GitHub or GitLab the operator asks: a Crew reads its issues every
minute, or every ten once the host calls in. Requests in Linear, Jira or another
GitHub repository are read every ten minutes. Slack works over a connection that
the bot opens.

Three things do need a way in, if you want them:

- **Changes on GitHub or GitLab at once**, not at the next poll: the host calls
  the Service `thopus-git-events` on port 8082.
- **[Alerts](../alerts.md)** from Alertmanager, Sentry or another tool, on the
  same Service.
- **The UI and Gitea in your browser.** Without an Ingress you use
  `kubectl port-forward`, and nobody else can reach them. Set up
  [sign-in](../operate/access.md) before you give the UI an address.

## See it on your own cluster

These only read. Replace `webshop` with your project:

```bash
kubectl -n thopus-system get pods
kubectl -n gitea get pods
kubectl -n webshop get pods -l factory.thopus.io/agent-sandbox=true
```

The last one lists the agents that are at work, and the ones whose pod isn't
removed yet. It is empty when no issue is being built.

## What it does not do

- **It does not spread over clusters.** One install works in one cluster. An
  [agent outside the cluster](../external-agents.md) can take work, through the
  Git host.
- **It is not highly available.** Gitea is one pod. The operator is one pod by
  default, and two in the [production install](../getting-started/dedicated.md),
  where the second takes over within a minute. [When a node goes
  away](../operate/node-loss.md) says what stops and what starts again by itself.
- **It does not host your apps.** A release goes to the tool that runs them.

## Next steps

- [The fence](fence.md): what a sandbox can reach, and how to check it.
- [Requirements and trust](../install/requirements.md): whether your cluster
  fits, before you install.
- [Risks of agents that merge code](risks.md): what is left for you to decide.
