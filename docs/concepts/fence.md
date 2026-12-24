# The fence: what an agent can and cannot do

An agent that builds an issue for the webshop's `orders-api` can push branches
to one repository, reach any public site over HTTPS, and spend without a money
limit until you set one. It has no credential for the cluster's API, it doesn't
see the shared model key, and it can't merge.

The **fence** is everything that makes this so. It is there because an agent
reads text that other people wrote and then runs commands. The text can hold a
trick (**prompt injection**), and a model can make a bad choice by itself.

```mermaid
flowchart LR
  accTitle: The fence around a sandbox. The sandbox reaches the Git host, the model proxy and public sites over HTTPS. It does not reach the cluster's API at a private address, or anything else on the closed private ranges. The model proxy holds the model key and calls the model provider.
  agent["Sandbox: the agent, and a credential for one repository"]
  agent --> git["Git host"]
  agent --> proxy["Model proxy: holds the model key, calls the provider"]
  agent --> web["Any public site, over HTTPS"]
  agent -.->|"refused"| private["Private addresses, the cluster's API among them"]
```

## What an agent can reach

Each run gets a **sandbox**: a pod made for that run. The NetworkPolicy
`c4-agent-sandbox` in the project's namespace lets it out only to:

- the cluster's name service;
- the Git host. When it runs in the cluster, as the Gitea of thopus does, that is
  its whole namespace;
- the **model proxy**, a small server of thopus that passes requests on to the
  model provider;
- the project's own [test environments](glossary.md#testenvironment), if it has
  any;
- **any public address over HTTPS**, for packages and documentation.

Nothing can connect into the sandbox. **Private addresses are closed to it**, and
that means these four ranges: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`
and `169.254.0.0/16`. Any other address counts as public, and a sandbox can
reach it on port 443.

> [!WARNING]
> This part needs [a network plugin that enforces
> policies](../install/requirements.md#check-the-network-plugin), such as Calico
> or Cilium. On a cluster without one the policies exist and do nothing, and
> thopus does not notice.

**Does your cluster or network use other addresses?** Some managed clusters use
`100.64.0.0/10`. The chart has no setting that closes more ranges, and one more
NetworkPolicy doesn't help: those only add to what is allowed. Use a deny rule of
your network plugin instead. Let it select the pods with the label
`factory.thopus.io/agent-sandbox=true`, and a second one those with
`factory.thopus.io/ci-runner=true`, and deny TCP port 443 to your range. The
name service, Gitea and the model proxy use other ports and keep working.

- **Cilium:** `egressDeny` in a CiliumNetworkPolicy. [A deny rule goes before
  every allow rule](https://docs.cilium.io/en/stable/security/policy/deny/), also
  those of a NetworkPolicy.
- **Calico:** a rule with the action `Deny` in a
  [GlobalNetworkPolicy](https://docs.tigera.io/calico/latest/reference/resources/globalnetworkpolicy)
  with a low `order`, since Calico applies the lowest first.

The API of a managed cluster often has a public address too. A sandbox can reach
that one as it reaches any public site, but holds no credential for it.

**What an agent can read, it can send out.** The public web is open to it, and
thopus does not limit which sites it visits. Keep out of a repository what must
not leave it: passwords, keys and personal data.

## What an agent can read

- **Its repository,** and those of the project that its Unit works with. On the
  Gitea that thopus installs, repositories can be read without signing in, so
  there an agent can read the code of every project. On GitLab it reads only
  its own repository.
- **The issue.** Its text goes to the agent marked as data and not as
  instructions. That is a request to the model, not a wall. The walls are the
  other limits on this page.
- **Not the shared model key.** The proxy adds it to the requests outside the
  sandbox. An Agent that you give a Secret of its own is different: the sandbox
  holds what is in that Secret, and the agent can read it ([Give one
  project its own
  credential](../install/credentials.md#give-one-project-its-own-credential)).

## What an agent can change

The sandbox holds a Git credential that writes to one repository. The agent
pushes a branch there. From then on the Git host and the operator, thopus's own
program in the cluster, decide:

| What | Who can change it | What enforces it |
| --- | --- | --- |
| A branch of its repository | The agent | The credential, which is good for that repository only |
| `main` | Only the operator, with a merge of the commit that was judged | The Git host's branch protection |
| Release tags such as `v1.2.0` | Only the operator | The Git host's tag protection |
| `.thopus.yaml`, which names the project and the Unit | A person, or the operator | The Git host or the operator, at the merge |
| With a Standard that comes with thopus, the agents' instructions and settings: `AGENTS.md`, `CLAUDE.md`, `docs/agents/`, `.claude/`, `.mcp.json` | A person, or an update of the Standard | The same |
| Other protected files, such as CI workflows and the `Makefile` | An agent, through a Standard change | The same |

Which files are protected comes from the Unit's
[Standard](scaffolding.md#standards-keep-following), the rules and files it
shares with others. thopus adds its own: `.thopus.yaml`, `.devcontainer/` and the CI
system's files. A repository that you [adopted](../adopt.md) without a Standard has only
those. There, hold `AGENTS.md` for a person with an [approval
rule](../getting-started/approvals.md#what-a-rule-says).

A **Standard change** is the one way for an agent to change those other
protected files. The agent stops and says which file it needs changed and why.
The operator files a separate issue for only those files. An agent makes the
change, the reviewer judges it, the checks run, and the operator merges it.
**No person has to approve this, and today you cannot require one:** the Crew's
approval rules do not apply to it. It is not the same as a new version of the
Standard, which is yours to choose.

Two limits are softer than the rest:

- **In a shared repository** an agent is meant to stay in its own Unit's
  folder. The program that runs the agent checks that, inside the sandbox. The
  Git host does not. `orders-api` and `catalog-api` are such a pair. Where it
  matters, give a Unit a repository of its own.
- **A person who administers the repository** is held by none of this.

## What an agent can spend

| Limit | Default | What happens there |
| --- | --- | --- |
| Time of one run | 45 minutes unless the Agent says otherwise; the `implementer` that comes with thopus has 90, the `planner` 60 | The run is ended |
| Rounds of one Task | 3 | The Task fails and a person is asked |
| Tasks for one issue | 3 | The Crew stops trying |
| Issues at once for a Crew | 1; 3 when a planner made the Crew | The next issue waits |
| Sandboxes at once | 2 for each node of the cluster | The next run waits |
| Money for one Task | **No limit** until you set `taskBudgetUSD` | No further run starts |

The budget counts what the agents report. It is checked before a run starts, so
a run that is under way can go past it. Claude Code reports its cost. For
another agent program you [tell thopus the price of the
model](../guides/models.md#give-a-model-a-price); without a price its runs count
as zero. There is no budget for a whole project: set a limit with your model
provider too. [Control cost](../operate/cost.md) shows what was
spent.

## The checks run code too

CI runs what an agent wrote, so it has a fence of its own. On the Gitea that
thopus installs, each job of a project runs in a fresh pod that takes one job
and ends. It has no credential for the cluster's API, and its network is
limited in the same way. The jobs of one project may share a build cache; a
release's jobs do not use it. On GitHub and GitLab, CI runs on the machines you
set up there, and their isolation is that host's.

Deploy credentials are never in a sandbox or a CI job. The operator holds them.

## Agents outside the cluster

A Task can also go to an agent that runs elsewhere, on a laptop or in a cloud
session. thopus sees only what it pushes. The Git host's limits still hold; the
limits on network, time and money do not. Only a person can register such an
agent. [Agents outside the cluster](../external-agents.md) has more.

## One install is one trust domain

**The fence keeps agents away from the cluster. It does not keep the people who
use one installation apart from each other.** Whoever can create a Problem can
make the factory write code and run it, on your nodes and with your model key.

So give access only to people you would hand that key to. Do not share one
installation between teams that must not see each other's work, and do not put
it on a cluster that runs production.

These are shared by every project of an install:

- **The nodes.** A sandbox is a container, and containers on a node share its
  kernel. `agentSandboxes.placement` keeps agents on nodes of their own. For a
  stronger wall, run them under a runtime such as gVisor or Kata Containers, if
  your cluster has one: set `agentSandboxes.placement.runtimeClassName`, or
  `runtimeClassName` on one Agent.
- **The operator,** which can read Secrets and make pods in every namespace.
- **The UI.** With [sign-in on](../operate/access.md#what-the-ui-may-do), its pod
  may act as any user of the cluster.

## Check it yourself

You need `kubectl` with rights in the project's namespace, `webshop` here.

**1. The policies are there.** The list must name `c4-agent-sandbox`, and the
second command shows what it lets out:

```bash
kubectl -n webshop get networkpolicies
kubectl -n webshop describe networkpolicy c4-agent-sandbox
```

**2. The cluster enforces them.** This starts a small pod with the label that
the policy looks for, and tries the cluster's API and a public site:

```bash
kubectl -n webshop run fence-check --rm -i --quiet --restart=Never \
  --image=busybox:1.36 --labels=factory.thopus.io/agent-sandbox=true -- sh -c '
    sleep 5
    for host in "$KUBERNETES_SERVICE_HOST" example.com; do
      nc -z -w 5 "$host" 443 && echo "$host reached" || echo "$host refused"
    done'
```

The first address, the cluster's API, must be `refused`, and `example.com` must
be `reached`. If both are reached, don't run agents on this cluster yet. Either
nothing enforces the policies, which [this
test](../install/requirements.md#check-the-network-plugin) tells you, or the
first address is outside [the four closed ranges](#what-an-agent-can-reach). If
both are refused, the cluster has no way out, or its name service doesn't answer.

**3. A sandbox has no credential for the cluster.** Run this while an agent is
at work. `TOKEN` must be `false` for each pod:

```bash
kubectl -n webshop get pods -l factory.thopus.io/agent-sandbox=true \
  -o custom-columns=NAME:.metadata.name,TOKEN:.spec.automountServiceAccountToken
```

**4. `main` is protected.** On Gitea, open the repository's *Settings*, then
*Branches*, as an administrator. `main` must have a rule, and only the
operator's account may merge. On GitHub and GitLab, look at the repository's
branch rules.

## Next steps

- [Risks of agents that merge code](risks.md): what the fence leaves to you.
- [Require your approval](../getting-started/approvals.md): have a
  person approve the changes that matter.
- [Requirements and trust](../install/requirements.md#what-the-factory-trusts):
  what to check before you install.
- [The fence](../design.md#the-fence) in the design: each part in full, and how
  GitHub differs.
