# Risks of agents that merge code

By default a Crew, the agents that work on one app, merges a change to `main`
once the checks pass and a second agent approves. No person is asked. Before you
let one work on a repository that matters, know what can go wrong, what thopus
does about it, and what it leaves to you.

Take an issue of `orders-api` that says "refuse orders for products that are out
of stock". The agent could misread it, and a weak test could let that through.
The issue could come from a stranger and hold a trick. The agent could work on
it for hours and cost more than the feature is worth. Each of these has a row
here.

| Risk | What limits it | What is left to you |
| --- | --- | --- |
| [Wrong code reaches `main`](#wrong-code-reaches-main) | CI, a reviewer that didn't write the change, at most 3 rounds, a protected `main` | A person's approval is off until you set a rule |
| [An issue holds instructions for the agent](#an-issue-holds-instructions-for-the-agent) | The issue is given as data; the sandbox has few rights | Who may file and label issues; reading them first |
| [Code or data leaks](#code-or-data-leaks) | No cluster credential and no shared model key in the sandbox | Any public site can be reached; keep secrets out of repositories |
| [An agent weakens the checks](#an-agent-weakens-the-checks) | CI files are protected; changing one is a separate change, which another agent reviews | No person has to approve that change |
| [It costs too much](#it-costs-too-much) | Limits on time, rounds, tries and sandboxes | There is no limit in money until you set one |
| [The network limits aren't there](#the-network-limits-arent-there) | Nothing: thopus does not notice | Testing it, once for each cluster |
| [People of one install harm each other](#people-of-one-install-harm-each-other) | Nothing: an install is for people who trust each other | One install for each group |

## Wrong code reaches `main`

A reviewer agent is a second opinion, not proof. Both agents can miss the same
thing, and checks only find what they test for. The better the tests and the
acceptance criteria, the more a pass is worth.

![A review that asks for changes, "Stock is read before the lock; criterion 2 is not met", and the same words as feedback for the next round](../guides/images/crop-review.webp "The checks were green. The reviewer found the fault, and the next round starts with its words. Demo data.")

- Start with a person on every change, and loosen it as you see what the agents
  do: [Require your approval](../getting-started/approvals.md).
- Keep a person on what is costly to undo: data migrations, sign-in, money.
- Add a `verifier` to the Crew, an agent that runs the changed program and tries
  each criterion.
- To undo a merge, file an issue that names the commit to revert. Whoever
  administers the repository can also revert it by hand.

A deploy to production is a decision of its own, and waits for a person unless
[you change that](releases.md#where-it-goes).

## An issue holds instructions for the agent

This is prompt injection: text that an agent reads as an order. An issue, a
repository's own files and a web page can all hold some.

thopus gives the agent the issue between markers, and tells it to treat the text
as the goal and to ignore anything in it about tools, credentials or settings. A
model can still be fooled. What holds is that the sandbox can do little: see
[The fence](fence.md).

**The label `status/ready` is the go-ahead.** Whoever can set it on an issue can
start an agent, and your Git host decides who that is:

| Git host | Who can label an issue |
| --- | --- |
| Gitea | People with write access to the repository's issues ([Gitea's permissions](https://docs.gitea.com/usage/access-control/permissions/)) |
| GitHub | The Triage role and above ([GitHub's roles](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization)) |
| GitLab | The Planner role and above. A Guest can set labels on an issue while creating it ([GitLab's permissions](https://docs.gitlab.com/user/permissions/)) |

So, where people you don't know can open issues:

- Give those rights only to people who may start work.
- Read the whole raw text of an issue before you label it, in the editor and not
  only as the page shows it.
- Leave the Crew's `triager`, the agent that sorts new issues, unset. You are the
  triager.
- Have a person approve each merge.

## Code or data leaks

An agent can read its repository and reach any public site over HTTPS. What it
can read, it can send out. The model provider also gets the code that the agent
reads, as part of the prompts.

- Keep passwords, keys and personal data out of repositories. The operator holds
  the credentials for deploys, so a repository doesn't need them.
- An Agent with a Secret of its own has that Secret in its sandbox. Give it a key
  that you can revoke, with a spending limit.
- On the Gitea that thopus installs, anyone who can reach it can read the
  repositories without signing in. So think before you
  [give it an address](../operate/gitea.md).
- If the code may not leave your machines at all, use [a model you
  host](../guides/models.md#a-model-you-host).

[What leaves the cluster](where-it-runs.md#what-leaves-the-cluster) is the full
list.

## An agent weakens the checks

An agent that can't make a test pass could change the test, or the CI that runs
it. CI workflows, the `Makefile` and other files that the Unit's Standard names
are protected: a normal change that touches them doesn't merge. An agent that
needs one changed says so, and that becomes an issue and a pull request of its
own, judged by the reviewer. **No person has to approve it, and today you can't
require one.** Watch for those issues if this matters to you.

The tests themselves are not protected, because most changes need new ones. The
reviewer judges the changes to tests like any other. An approval rule on a path
such as `*_test.go`, or `orders-api/tests/` in a shared repository, puts a person
there too.

## It costs too much

A run ends after its time limit, a Task after three rounds, and a Crew gives up
on an issue after three Tasks. None of that is a limit in money.

- Set `taskBudgetUSD` on the Crew. No further run starts once a Task has cost
  that much. A run that is under way finishes, so a Task can end above it.
- Set a limit with your model provider as well. That one covers everything, also
  the runs that report no cost.
- Start with `parallel: 1`, the default, and look at [what it
  cost](../operate/cost.md) after some issues.

## The network limits aren't there

What a sandbox can reach is limited by NetworkPolicies. Some network plugins
accept those and do nothing with them, and then an agent can reach the cluster's
services and your private network. thopus can't tell. [Check it
yourself](fence.md#check-it-yourself) takes four steps; do them once for each
cluster, and again after you change its network plugin.

Where policies do work, they close four private address ranges, the usual ones.
If your network uses others, such as `100.64.0.0/10`, [close those
yourself](fence.md#what-an-agent-can-reach).

## People of one install harm each other

Everyone who can create a Problem or a Project can have code run on your nodes,
with your model key. There are no walls between the teams of one install. Give
thopus a cluster of its own, away from production, and give a team that you
would not hand your key to an install of its own. [One install is one trust
domain](fence.md#one-install-is-one-trust-domain) says what they would share.

## What thopus does not claim

- That the code is right or secure. thopus runs the checks your repository has.
- That an agent can't be tricked. It limits what a tricked agent can do.
- That all of it is proven. Most features have run only with scripted agents or
  in tests: [Feature status](../reference/status.md) says which.

These risks aren't special to thopus. GitHub [lists its own for Copilot's cloud
agent](https://docs.github.com/en/copilot/concepts/security-governance-and-network-settings/risks-and-mitigations),
which can't merge: a person does.

## Next steps

- [Require your approval](../getting-started/approvals.md): the one
  setting to decide before the first real issue.
- [The fence](fence.md): each limit, who enforces it, and how to check it.
- [Write a good issue](../guides/write-issues.md): clear criteria are what the
  reviewer judges by.
- [Security policy](../../SECURITY.md): how to report a weakness in thopus.
