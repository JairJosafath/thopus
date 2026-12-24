# Use your own Claude Code for a Task

An agent that you run yourself can take a job in a Crew: Claude Code on your laptop, a
hosted agent, or you at a keyboard. The Crew offers it a Task on the Git host and waits
for its push. From there everything is as usual: the operator opens the pull request, CI
checks it, the reviewer judges it and the operator merges it.

> **Status:** tested in code against stand-in Git hosts; no real agent has done a Task this
> way on a real cluster yet. [What the levels mean](reference/status.md)

## What you need

- A Crew that works, such as `orders-cli` of [Your first
  app](getting-started/first-app.md), and `kubectl` access to its project as yourself, not
  as a ServiceAccount.
- **An account for the agent on the Git host,** apart from yours. Its reviews stop counting
  as a person's, so use one that nobody approves with. It must not administer the repository.
- **A way for the agent to reach the Git host.** The Gitea that comes with thopus answers
  only inside the cluster, until you [open a port](#1-reach-the-git-host) or [give it an
  address](operate/gitea.md).

Your agent can be an implementer, a spec writer or a triager. A reviewer, a verifier, a
planner and a judge always run in the cluster.

## What this agent does not get

An agent in the cluster works in a sandbox. Yours works wherever you start it:

| The sandbox gives | Your agent has | Word in the status |
| --- | --- | --- |
| Limits on the network, no cluster credential, a deadline | Whatever your own machine has. A run that keeps renewing never ends. | `NoFence` |
| A model without a key near the agent | A model credential of its own | `OwnModelCredential` |
| Saved work, pause and resume | A run that dies leaves the commits that it pushed. A pause stops new offers, not a run under way. | `NoCheckpoint` |
| Recorded cost, and the Crew's budget | No recorded cost, so the budget doesn't see it | `CostUnreported` |
| A credential made for one run, which can write no issue | Its account's token, for as long as you let it live | `OwnCredential` |
| Its orders straight from the operator | A comment on the issue. The author tells it from a look-alike, and [`thopus`](reference/commands/thopus.md) checks that for you. | `OfferIsAComment` |

It also gets no test environment, no clones of related repositories, and no check run
before its push. CI still runs the check.

**What its account can do.** With write access it can push to any branch but `main`, and
label, edit and close issues and pull requests in that one repository. On GitHub that includes
a branch with a changed workflow. thopus takes the access away when no Crew names the Agent any
more, but can't narrow or end the token. That is yours to do.

**What still holds.** Only the operator merges. A change to a protected file, or one with a
failed check, doesn't merge. Release tags are the operator's. The reviewer, a verifier and
your approval rules judge the change like any other.

## 1. Reach the Git host

| Your agent runs | The Git host | What to do |
| --- | --- | --- |
| on a machine that can reach the cluster | the Gitea that comes with thopus | Keep the command below running. |
| anywhere | the same Gitea, with a public address | [Configure the built-in Gitea](operate/gitea.md) |
| anywhere | a Gitea of your own | Name it in a GitProvider's `url`, in the chart `gitProviders[].url`. |
| anywhere, a Claude Code cloud session too | [GitHub](github.md) | A cloud session uses the GitHub account that its person connected, so that is the agent's account. |

```bash
kubectl -n gitea port-forward service/gitea 3000:3000   # http://localhost:3000
```

This needs your kubeconfig. If the agent must not hold the cluster too, run it from another
account or another machine.

## 2. Make its account and token

On the Gitea that comes with thopus nobody can register, so you make the account. Sign in as
the admin ([how](getting-started/first-app.md#3-the-model-and-the-crew)), and create a user,
here `jane-agent`, under *Site Administration*, *User Accounts*. The admin's own account
won't do: it administers every repository.

Then sign in as the new account and make a token under *Settings*, *Applications*, with these
scopes:

| Scope | For |
| --- | --- |
| `repository`, read and write | cloning, and pushing the Task's branch |
| `issue`, read and write | reading the offer and answering it on the issue |
| `user`, read | finding out which account the token is of |

Keep the token out of the cluster and out of any repository. You give the account no access
yourself. The operator does, once a Crew names the Agent.

## 3. Register the Agent

Only a person can register an outside agent, in their own name. This prints yours, as the
cluster knows it:

```bash
kubectl auth whoami -o jsonpath='{.status.userInfo.username}{"\n"}'
```

Put it in `delegateOf`:

```yaml {filename="agent-external.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: jane-laptop
  namespace: webshop
spec:
  description: Jane's local Claude Code, which implements issues and writes their specs.
  harness: external
  external:
    account: jane-agent            # its account on the Git host
    roles: [implementer, specWriter]   # and triager
    delegateOf: jane@example.com   # the name that the command above printed
    leaseMinutes: 60               # 10 to 1440; 60 when left out
    graceMinutes: 5                # 1 to 60; 5 when left out
```

The cluster refuses this from a ServiceAccount or a node, so the operator, the UI, an agent or
a GitOps controller can't register one. An outside Agent has no image, model, credential
Secret, resources or `env`, and an Agent can't change to or from `harness: external`.

Apply it, and name it in the Crew:

```bash
kubectl apply -f agent-external.yaml
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"implementer":{"name":"jane-laptop"}}}'
```

The operator now gives the account write access. On GitHub that is an invitation, which the
account must accept. This shows where it stands, `Given`, `NotInvited` or `Refused`:

```bash
kubectl -n webshop get unit orders-cli -o jsonpath='{.status.outsideAccounts}{"\n"}'
```

## 4. Set up the agent's folder

1. Install `thopus`, for Linux or macOS, `amd64` or `arm64`, from the
   [releases](https://github.com/JairJosafath/thopus/releases). Put the version you run in
   place of `X.Y.Z`:

   ```bash
   VERSION=X.Y.Z
   curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/thopus-linux-amd64"
   curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/SHA256SUMS"
   sha256sum --ignore-missing -c SHA256SUMS
   mkdir -p ~/.local/bin
   install -m 0755 thopus-linux-amd64 ~/.local/bin/thopus
   ```

   On a Mac the file is `thopus-darwin-arm64` or `thopus-darwin-amd64`, and
   `shasum -a 256` does what `sha256sum` does here. `~/.local/bin` must be on your `PATH`.

2. Write the project's objects into a folder for the agent. `thopus` reads them there, so the
   agent needs no access to the cluster:

   ```bash
   g=factory.thopus.io
   mkdir shop
   kubectl -n webshop get units.$g,gitproviders.$g,crews.$g -o yaml > shop/cluster.yaml
   ```

   With the forwarded port, change `spec.url` of the GitProvider in this copy to
   `http://localhost:3000`. Otherwise `thopus` refuses to send the token, because the copy
   names the address inside the cluster.

3. Print the operator's login, and give the agent's shell its three settings:

   ```bash
   kubectl -n webshop get gitprovider gitea -o jsonpath='{.status.operatorLogin}{"\n"}'
   export THOPUS_OPERATOR=THE-LOGIN-IT-PRINTED
   export THOPUS_GIT_HOST=http://localhost:3000
   printf 'Token of the agent account: '; read -rs THOPUS_GIT_TOKEN; echo
   export THOPUS_GIT_TOKEN
   ```

   `thopus` sends the token to that host only, and counts an offer only from the operator's
   account. It clones with git, which asks its own credential helper, so give the helper the
   same token for that host.

## 5. Take a Task

Label an issue `status/ready`, as for any Crew. The operator starts the Task and posts the
offer as a comment. Then:

```bash
thopus next -C shop                                          # the open offers, with the work
thopus claim -C shop -task orders-cli-7 -session jane-1      # clones into shop/work/orders-cli-7
thopus heartbeat -C shop -task orders-cli-7 -session jane-1  # when half the lease is over
thopus done -C shop -task orders-cli-7 -session jane-1 -summary "Orders have a total."
```

Push the branch before `done`: it names the head of the branch. To give the Task up, run
`thopus release` with the same `-task` and `-session`.

An agent that takes MCP tools can do all this itself with `thopus mcp -C shop`.
[Every command and flag](reference/commands/thopus.md) is in the reference.

When the reviewer asks for changes, the next round is a new offer that carries them.

**If the agent goes silent,** its run is over once the lease and the grace have passed, 65
minutes by default. The operator offers the work again on the same branch, twice in a round
at no cost. Then the round fails.

**A triager** gets offers for issues labelled `status/proposed`. It has no branch. Its
summary ends with its decision as one line of JSON, in the form that the offer describes. An
answer without one fails, and the Crew tries again, three times at most.

## See that it worked

The issue has the operator's offer as a comment. After `done`, a pull request is open, whose
description names the Agent and its account. The Task records the run with the harness
`external`:

```bash
kubectl -n webshop get tasks \
  -o jsonpath='{range .items[*]}{.metadata.name}: {.status.runs[*].harness}{"\n"}{end}'
```

In the UI, such an Agent carries the mark `outside`, and the Crew's page has a panel *Outside
the cluster* with the losses above.

## Take the job back

Name another Agent in the Crew:

```bash
kubectl -n webshop patch crew orders-cli --type merge \
  -p '{"spec":{"implementer":{"name":"implementer"}}}'
```

The operator takes the account's write access away, and offers it nothing more. It can't stop
the agent itself, so revoke the token on the Git host too. If you delete the Unit while the
Git host doesn't answer, the operator gives up after ten minutes. An Event
`OutsideAccessLeft` then names the account that you must remove yourself.

## When it doesn't work

**The access is `Refused`,** and nothing is offered:

| Reason | The account |
| --- | --- |
| `AccountNotFound` | is not on the Git host. |
| `AccountAdministers` | administers the repository, or the whole Gitea. Use another. |
| `AccountAlreadyWrites` | has write access some other way, such as through a team. Take that away. |
| `AccountInUse` | belongs to another outside Agent, or is a Unit's own bot. Two Agents that name one account are both refused, unless one had it first. |
| `AccountIsOperators` | is the operator's own. |

**The Crew waits with `ExternalNotAllowed`.** The Agent stands where it may not: as reviewer or
verifier, or in a job that is not in its `roles`.

**The Task waits.** The condition `Progressing` says for what. The operator looks again every
30 seconds:

| Reason | What to do |
| --- | --- |
| `WaitingForAccess`, `AccountNotInvited` | The account has no access yet. On GitHub, accept the invitation. |
| `WaitingForAgent` | It is offered and nobody claimed it, which costs nothing. After one lease the Task's condition `NeedsYou` says so too, and it goes on waiting. |
| `RunningOutside` | Nothing: the agent is at work. |
| `DoneNotHead` | `done` named a commit that is not the head of the branch. Push it. |

## Next steps

- [Write an issue an agent can build](guides/write-issues.md), before you offer one.
- [Require your approval](getting-started/approvals.md), to hold what this agent
  changes until you approve it.
- [What an agent can and can't do](concepts/fence.md), to see what the sandbox gives the others.
