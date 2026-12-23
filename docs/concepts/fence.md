# The fence: what an agent can and cannot do

An agent reads text that other people wrote and runs commands. Either can go
wrong: an issue may hold a trick, and a model may do something foolish. The
**fence** is everything that limits the damage. This page says what an agent
can reach, change and spend, what enforces each limit, and where the limits
end.

Take an agent that builds the receipt issue for the webshop's `orders-api`.

```mermaid
flowchart LR
  accTitle: The fence around a sandbox. The sandbox reaches the Git host, the model proxy and public sites over HTTPS. It does not reach the cluster's API or private addresses. The model proxy holds the model key and calls the model provider.
  agent["Sandbox: the agent, and a credential for one repository"]
  agent --> git["Git host"]
  agent --> proxy["Model proxy: holds the model key, calls the provider"]
  agent --> web["Any public site, over HTTPS"]
  agent -.->|"refused"| private["Cluster API, other private addresses"]
```

## What an agent can reach

Each run gets a **sandbox**: a pod made for that run. A network policy on it
lets out only:

- the cluster's name service;
- the Git host;
- the **model proxy**, a small server of thopus that passes requests on to the
  model provider;
- the Project's own [test environments](glossary.md#testenvironment), if it has
  any;
- **any public address over HTTPS**, for packages and documentation.

Nothing can connect into the sandbox. The pod has no credential for the
cluster's API.

Two things follow that you should know:

- **What an agent can read, it can send out.** The public web is open to it.
  thopus does not limit which sites it visits.
- **The network part needs [a network plugin that enforces
  policies](../install/requirements.md#the-cluster),** such as Calico or Cilium.
  On a cluster without one, the policies exist and do
  nothing. thopus does not notice this for you.

## What an agent can read

- **Its repository,** and those of the Project that its Unit works with. On the
  Gitea that thopus installs, repositories can be read without signing in, so
  there an agent can read the code of every Project. On GitLab it reads only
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
pushes a branch there. From then on the Git host and the operator decide:

| What | Who can change it | What enforces it |
| --- | --- | --- |
| A branch of its repository | The agent | The credential, which is good for that repository only |
| `main` | Only the operator, with a merge of the commit that was judged | The Git host's branch protection |
| Release tags such as `v1.2.0` | Only the operator | The Git host's tag protection |
| Agents' instructions and settings: `AGENTS.md`, `CLAUDE.md`, `docs/agents/`, `.claude/`, `.mcp.json`, `.thopus.yaml` | A person, or an update of the Standard | The Git host or the operator, at the merge |
| Other protected files, such as CI workflows and the `Makefile` | An agent, through a Standard change | The same |

Which files are protected comes from the Unit's
[Standard](scaffolding.md#standards-keep-following), and thopus adds its own.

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
as zero. There is no budget for a whole Project: set a limit with your model
provider too. [See what the install costs](../operate/cost.md) shows what was
spent.

## The checks run code too

CI runs what an agent wrote, so it has a fence of its own. On the Gitea that
thopus installs, each job of a Project runs in a fresh pod that takes one job
and ends. It has no credential for the cluster's API, and its network is
limited in the same way. The jobs of one Project may share a build cache; a
release's jobs do not use it. On GitHub and GitLab, CI runs on the machines you
set up there, and their isolation is that host's.

Deploy credentials are never in a sandbox or a CI job. The operator holds them.

## Agents outside the cluster

A Task can also go to an agent that runs elsewhere, on a laptop or in a cloud
session. thopus sees only what it pushes. The Git host's limits still hold; the
limits on network, time and money do not. Only a person can register such an
agent. [Agents outside the cluster](../external-agents.md) has more.

## One install is one trust domain

The fence keeps agents away from the cluster, and their work off `main` until
it is judged. That judge may be another agent. The fence does not keep the
people who use one installation apart from each other. Whoever can create a Problem can
make the factory write code and run it, on your nodes and with your model key.

So give access only to people you would hand that key to. Do not share one
installation between teams that must not see each other's work, and do not put
it on a cluster that runs production.

A sandbox is a container, and containers on a node share its kernel. For a
stronger wall, run the sandboxes under a runtime such as gVisor or Kata
Containers, if your cluster has one: an Agent can name it.

## Next

- [What the factory trusts](../install/requirements.md#what-the-factory-trusts):
  what to check before you install.
- [The fence](../design.md#the-fence) and [the CI
  fence](../design.md#the-ci-fence) in the design: each part in full, and how
  GitHub differs.
