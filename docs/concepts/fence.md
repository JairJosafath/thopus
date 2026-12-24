# What an agent can't do

An agent in thopus can't merge, has no credential for your cluster, and doesn't see the
shared model key. Its sandbox, the Git host's rules and thopus enforce that. Together they
are called the fence.

![What an agent can reach from its sandbox, with numbers for seven risks. Inside are the issue (2), the agent and its limits on time and rounds (5). Open are the public web (3), branches of one repository, and the model proxy, which holds the key. Only thopus merges to main (1), and protected files go separately (4). The cluster's API and four private ranges are refused (6). Other people on the install can start agents too, with no wall between them (7).](../drawings/the-sandbox.svg "Each number is a risk in the table below.")

## Risks, and what is left to you

| | Risk | What limits it | What is left to you |
| --- | --- | --- | --- |
| 1 | Wrong code reaches `main` | Checks and a reviewer | No person approves until you [set a rule](../getting-started/approvals.md) |
| 2 | An issue holds a trick | The agent has few rights | Decide who may label an issue `status/ready`; read it first |
| 3 | Code or data leaks | No shared key in the sandbox | Keep secrets out of repositories: the public web is open |
| 4 | An agent weakens the checks | Protected files go separately | Tests aren't protected: a rule can cover them |
| 5 | It costs too much | Time, rounds and tries | [Set a limit in money](../operate/cost.md): there is none |
| 6 | The network rules do nothing | Nothing: thopus doesn't notice | [Test your cluster](#check-it-yourself) |
| 7 | People of one install harm each other | Nothing | One install for each group that trusts each other |

## What an agent can reach

| Where | Can an agent reach it? |
| --- | --- |
| Public sites, over HTTPS | Yes, all of them. What it can read, it can send out |
| `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16` | No, except the name service, the Git host, the model proxy and your test environments |
| Other private ranges, such as `100.64.0.0/10` | **Yes, on port 443.** The chart has no setting for it |
| The cluster's API | Not in those four ranges. At a public address yes, but without a credential |
| Code of other parts | What its part uses; on GitLab, none. On the built-in Gitea, **every project's code** |
| A model key | Not the shared one. An Agent with a key of its own holds that key |

> [!WARNING]
> These rules need [a network plugin that enforces
> them](../install/requirements.md#check-the-network-plugin), such as Calico or Cilium.

To close another range, add a deny rule of your network plugin
([Cilium](https://docs.cilium.io/en/stable/security/policy/deny/),
[Calico](https://docs.tigera.io/calico/latest/reference/resources/globalnetworkpolicy)) for
TCP port 443. It has to select the pods with these labels:

```text
factory.thopus.io/agent-sandbox=true
factory.thopus.io/ci-runner=true
```

## What an agent can change

An agent pushes branches to one repository. If its change touches a protected file, such
as the CI workflow, thopus splits it:

![A change that touches the CI workflow is split in two. The workflow goes first, alone: its own checks and review, then thopus merges it, and no person is asked. The feature waits for that, and then has its checks, its review, and your approval if a rule asks for it.](../drawings/exam-split.svg)

| Files | If an agent changes them |
| --- | --- |
| Its part's code and tests | They merge after the usual round |
| Protected files, such as the CI workflow and the `Makefile` | They go first and alone. **You can't require your approval for that** |
| `AGENTS.md`, `CLAUDE.md`, `docs/agents/`, `.claude/`, `.mcp.json` | thopus refuses it: these are the agents' own rules |
| Another part's folder in a shared repository, the default for planned apps | thopus refuses it in the sandbox. The Git host doesn't check, so **this limit is soft** |

The part's [Standard](scaffolding.md#standards-keep-following) names most protected files.
A repository you [brought yourself](../adopt.md) without a Standard doesn't protect
`AGENTS.md`: use an approval rule there.

## Instructions in an issue

An agent is told to take an issue as a goal, and to ignore what it says about tools, keys
or settings. A model can still be fooled. The missing rights are what holds:

![An issue asks for a dark mode and says to merge at once. The implementer takes the first as its goal and opens a change with a dark mode. The merge is refused, because an agent has no right to merge.](../drawings/goal-not-order.svg)

## One install is one trust domain

The fence doesn't keep people apart. Whoever can create an app can run code on your nodes,
with your model key.

| If you have | Then |
| --- | --- |
| Teams that must not see each other's work | Give each an install of its own |
| A cluster that runs production | Don't put thopus on it |
| Agents that need a stronger wall to the node | Set [`runtimeClassName`](../getting-started/agents.md#choose-the-nodes-that-agents-run-on) on the Agent, such as gVisor |
| [An agent outside the cluster](../external-agents.md) | It has no sandbox: the limits on network, time and money don't hold for it |

## Check it yourself

This starts a small pod with the sandbox's label, and tries the cluster's API and a public
site:

```bash
kubectl -n webshop run fence-check --rm -i --quiet --restart=Never \
  --image=busybox:1.36 --labels=factory.thopus.io/agent-sandbox=true -- sh -c '
    sleep 5
    for host in "$KUBERNETES_SERVICE_HOST" example.com; do
      nc -z -w 5 "$host" 443 && echo "$host reached" || echo "$host refused"
    done'
```

| Cluster's API | `example.com` | It means |
| --- | --- | --- |
| `refused` | `reached` | The rules work |
| `reached` | `reached` | Don't run agents here yet: nothing enforces the rules, or the API is outside the four ranges |
| `refused` | `refused` | The cluster has no way out, or its name service doesn't answer |

## Next steps

- [Approvals](../getting-started/approvals.md): decide this before the first real issue.
- [Production install](../getting-started/dedicated.md): a cluster of its own for thopus.
- [Security policy](../../SECURITY.md): how to report a weakness.
