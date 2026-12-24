# What an agent can't do

An agent in thopus can't merge, and has neither a credential for your cluster nor the
shared model key. Its sandbox, the Git host and thopus enforce that: the fence.

![What an agent can reach from its sandbox. Open to it are the public web, branches of one repository, and the model proxy, which holds the shared key. It can change protected files, but those merge separately. Not open to it are merging to main, which only thopus does, and four private address ranges, with the cluster's API if its address is in them.](../drawings/the-sandbox.svg)

## Risks, and what is left to you

| Risk | What limits it | What is left to you |
| --- | --- | --- |
| Wrong code reaches `main` | Checks and a reviewer | [Set a rule](../getting-started/approvals.md): until then no person approves |
| An issue holds a trick | The agent has few rights | Decide [who may label issues](#instructions-in-an-issue) |
| Code or data leaks | No shared key in the sandbox | Keep secrets out of repositories |
| An agent weakens the checks | Protected files go separately | Set a rule for tests: they aren't protected |
| It costs too much | Time, rounds and tries | [Set a limit in money](../operate/cost.md): there is none |
| The network rules do nothing | Nothing: thopus can't tell | [Test your cluster](#check-it-yourself) |
| People of one install harm each other | Nothing | [One install for each group](#one-install-is-one-trust-domain) |

## What an agent can reach

| Where | Can an agent reach it? |
| --- | --- |
| Public sites, over HTTPS | Yes. What it can read, it can send out |
| `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `169.254.0.0/16` | No, except the name service, the whole namespace of a Git host in the cluster, the model proxy and test environments |
| Other private ranges, such as `100.64.0.0/10` | **Yes, on port 443.** The chart has no setting for it |
| The cluster's API | No, if its address is in those four ranges. At another address it can connect, but has no credential |
| Code of other parts | On the Gitea that thopus installs, **every project's code**. GitHub: every repository of its project. GitLab: none |
| A model key | Not the shared one. An Agent with a key of its own holds that key |

> [!WARNING]
> These rules need [a network plugin that enforces
> them](../install/requirements.md#check-the-network-plugin), such as Calico or Cilium.

To close another range, deny TCP port 443 **to that range** with a rule of your network
plugin, for the pods with each label below. One more NetworkPolicy doesn't help: those only
allow more.

| Plugin | The rule |
| --- | --- |
| [Cilium](https://docs.cilium.io/en/stable/security/policy/deny/) | `egressDeny` |
| [Calico](https://docs.tigera.io/calico/latest/reference/resources/globalnetworkpolicy) | The action `Deny`, **with an `order` below 1000**. Otherwise thopus's own rule comes first, and yours does nothing |

```text
factory.thopus.io/agent-sandbox=true
factory.thopus.io/ci-runner=true
app.kubernetes.io/component=test-environment
```

**The checks run the agent's code too.** On the Gitea that thopus installs, each job has
its own pod with the same four ranges closed. On GitHub and GitLab thopus doesn't limit
what the runners reach.

## What an agent can change

If a change touches a protected file, such as the CI workflow, thopus splits it:

![A change that touches the CI workflow is split in two. The workflow goes first, alone: its own checks and review, then thopus merges it, and no person is asked. The feature waits for that, and then has its checks, its review, and your approval if a rule asks for it.](../drawings/exam-split.svg)

**Not on GitHub:** there GitHub refuses an agent's push that changes `.github/workflows/`,
and the round is lost. Change those files yourself.

| Files | If an agent changes them |
| --- | --- |
| Its part's code and tests | They merge after the usual round |
| Protected files, also the `Makefile` | They go first and alone. **You can't require your approval for that** |
| `AGENTS.md`, `CLAUDE.md`, `docs/agents/`, `.claude/`, `.mcp.json` | thopus refuses it, with a Standard that comes with thopus |
| Another part's folder in a shared repository, the default | The sandbox refuses it, the Git host doesn't: **this limit is soft** |

In a repository you [brought yourself](../adopt.md) without a
[Standard](scaffolding.md#standards-keep-following), only `.thopus.yaml`, `.devcontainer/`
and the CI files are protected. The `Makefile` and the five in the third row are not: hold
them with an approval rule. These rules hold agents. A repository's administrator can pass
them all.

## Instructions in an issue

An agent is told to ignore what an issue says about tools, keys or settings. A model can
still be fooled. Then the missing rights hold:

![An issue asks for a dark mode and says to merge at once. The implementer is fooled and tries both. The dark mode becomes a change to judge. The merge is refused, because an agent has no right to merge.](../drawings/goal-not-order.svg)

Whoever can label an issue `status/ready` can start an agent. Read its raw text first:
the page can hide some.

| Git host | Who can label |
| --- | --- |
| Gitea | [Write access](https://docs.gitea.com/usage/access-control/permissions/) to issues |
| GitHub | [Triage role](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization) and above |
| GitLab | [Planner role](https://docs.gitlab.com/user/permissions/) and above, and a Guest while creating the issue |

## One install is one trust domain

Nothing keeps people apart. Whoever can create an app can run code on your nodes,
and spend on your model key.

| If you have | Then |
| --- | --- |
| Teams that must not see each other's work | One install each |
| A cluster that runs production | Don't put thopus on it |
| Agents that need a stronger wall | Set `agentSandboxes.placement.runtimeClassName` in the chart, such as gVisor's, for all agents, or `runtimeClassName` on one Agent. CI jobs don't get it |
| [An agent outside the cluster](../external-agents.md) | No limit on network, time or money holds for it |

## Check it yourself

This tries the cluster's API and a public site from a pod with the sandbox's label:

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
| `refused` | `reached` | The rules are enforced |
| `reached` | `reached` | Run no agents yet: nothing enforces the rules, or the API is outside the four ranges |
| `refused` | `refused` | No way out, or the name service doesn't answer |

## Next steps

- [Approvals](../getting-started/approvals.md): before the first real issue.
- [Production install](../getting-started/dedicated.md).
- [Security policy](../../SECURITY.md).
