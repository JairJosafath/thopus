# Your own Claude Code

Your own Claude Code, on your laptop, can take a job in a crew. It works on an issue and pushes a branch. From
there everything is as usual.

![How your own agent takes a job. thopus offers the work in a comment on the issue. Claude Code on your laptop claims it and pushes a branch. From there the checks, the reviewer and the merge are inside, as for every change.](../drawings/outside-agent.svg)

It can implement, write specs or triage. It can't review, verify or plan. This is [tested against
fakes](../reference/status.md); the examples use a made-up app, `webshop`.

## What this agent does not get

| An agent in the cluster has | Yours has |
| --- | --- |
| A [fence](../concepts/fence.md) around it | Whatever your laptop can reach |
| A cost limit | None: thopus doesn't see its cost |
| A key it can't read, and a token for one run | Your model account, and a token until you revoke it |
| Work that is saved at a pause | Only what it pushed |
| The [test environment](test-environments.md) that a label asks for | None |

It can't merge or tag a release, and thopus doesn't merge its change to a protected file. But its account can
write: it can push to any branch but `main`, and edit, label and close issues and pull requests in that repository.
On GitHub that can include a branch with a changed workflow, if its token allows it.

## What you need

- A sign-in in the UI that may [change settings](../operate/access.md#let-people-change-settings) and crews. In
  v0.34.1 and older: `kubectl` as yourself, not as a ServiceAccount.
- An account for the agent on the Git host, here `jane-agent`, that administers nothing. Its approvals don't count.
  In the built-in Gitea, sign in as `c4admin` and make it under *Site Administration*, *Identity & Access*, *User
  Accounts*. Put it in no team: thopus gives it access.
- A token of that account. In Gitea, give it the scopes `repository` and `issue` (read and write) and `user`
  (read).

To reach the Gitea that comes with thopus, keep this running:

```sh
kubectl -n gitea port-forward service/gitea 3000:3000
```

## In the UI

[`after v0.34.1`](../reference/status.md) Open **Account settings**, *Agents acting for you*:

1. **Register an agent of yours**, with its account on the Git host. It always acts for you, the person signed in.
2. **Give it work**: a crew, and the label of the issues it builds. Make that label in the repository first.
3. **Set up its folder** downloads `cluster.yaml` and shows the commands for your laptop. The file has no token in it and
   is a copy of that moment: download it again when its work or the Git host's address changes.

Install `thopus` first, as in [step 2](#2-set-up-its-folder). Then [take an issue](#3-take-an-issue). Steps 1 and 2 are
the same by hand.

## 1. Register the agent

Put your own name in `delegateOf`, as this prints it:

```sh
kubectl auth whoami -o jsonpath='{.status.userInfo.username}{"\n"}'
```

```yaml {filename="jane-laptop.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: jane-laptop
  namespace: webshop
spec:
  description: Jane's local Claude Code.
  harness: external
  external:
    account: jane-agent
    roles: [implementer, specWriter]
    delegateOf: jane@example.com
```

Send it the issues with the label `jane`:

```yaml {filename="routes.yaml"}
spec:
  routes:            # replaces the whole list
    - label: jane
      implementer: {name: jane-laptop}
```

```sh
kubectl apply -f jane-laptop.yaml
kubectl patch crew orders-api -n webshop --type merge --patch-file routes.yaml
```

thopus now gives the account write access to the repository. On GitHub the account must accept an invitation.
**What overrules it:** a route higher in the list. Without a route for it, the agent loses its access.

## 2. Set up its folder

Download `thopus` from [the release](https://github.com/JairJosafath/thopus/releases/latest). The file is
`thopus-linux-amd64` or `-arm64`, and on a Mac `thopus-darwin-arm64` or `-amd64`. Install it in a folder on your
`PATH`:

```sh
mkdir -p ~/.local/bin && install -m 0755 thopus-linux-amd64 ~/.local/bin/thopus
```

Copy what it needs to know, so that the agent needs no access to the cluster:

```sh
g=factory.thopus.io
mkdir shop
kubectl -n webshop get units.$g,gitproviders.$g,crews.$g -o yaml > shop/cluster.yaml
kubectl -n webshop get gitprovider gitea -o jsonpath='{.status.operatorLogin}{"\n"}'
```

With the forwarded port, change the GitProvider's `spec.url` in this copy to `http://localhost:3000`. Then set:

```sh
export THOPUS_OPERATOR=THE-LOGIN-IT-PRINTED
export THOPUS_GIT_HOST=http://localhost:3000
printf 'Token of the agent account: '; read -rs THOPUS_GIT_TOKEN; echo
export THOPUS_GIT_TOKEN
```

Let git use the same token. This stores only the name of the variable:

```sh
git config --global credential.http://localhost:3000.username jane-agent
git config --global credential.http://localhost:3000.helper '!f() { echo "password=$THOPUS_GIT_TOKEN"; }; f'
```

Every clone from this address on your laptop now uses that account. To undo it:
`git config --global --remove-section credential.http://localhost:3000`.

## 3. Take an issue

Make the label `jane` in the repository first (*Issues*, *Labels*, *New Label*). Label an issue `jane` and
`unit/orders-api`, then `status/ready` last. The offer comes as a comment. Take it with:

```sh
thopus next -C shop                                          # the open offers
thopus claim -C shop -task orders-api-7 -session jane-1      # clones into shop/work/orders-api-7
thopus heartbeat -C shop -task orders-api-7 -session jane-1  # at least once an hour
# push the branch, then:
thopus done -C shop -task orders-api-7 -session jane-1 -summary "Reorder uses today's prices."
```

Or let Claude Code do all this through MCP:

```sh
claude mcp add thopus -- thopus mcp -C "$PWD/shop"
```

When the reviewer asks for changes, the next round is a new offer. All commands are in the
[reference](../reference/commands/thopus.md).
After 65 minutes without a sign, the offer is made again.

## Stop it

Press **Stop its work** in *Agents acting for you*, or remove its route. Then revoke its token on the Git host: until you
do, it works for whatever that account can still open. thopus can't stop a program on your laptop, and a pause doesn't either.

It is offered nothing new from that moment. Its write access goes right after, or once the Git host answers.
What it handed in goes on to its merge. Work it hasn't handed in waits five minutes (its `graceMinutes`), in case you
name it again. Then the crew's present agent goes on from what was pushed, and the issue loses no try. To let this agent
finish an issue, stop it afterwards.

Remove the route before you delete the part or its project: if the Git host doesn't answer, thopus gives up after
ten minutes, and the account keeps its access. An Event `OutsideAccessLeft` names it.

## When it doesn't work

Ask the part what it thinks of the account:

```sh
kubectl get unit orders-api -n webshop -o jsonpath='{.status.outsideAccounts}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `AccountAdministers` | Use an account without admin rights |
| `AccountAlreadyWrites` | Take away the access it has through a team |
| `AccountNotInvited` | Accept the invitation on GitHub |
| `DoneNotHead`, on the Task (`kubectl describe task NAME -n webshop`) | Push the commit that `done` named |

## Next steps

- [Approvals](approvals.md): hold what this agent changes until you approve it.
- [Write a good issue](write-issues.md), before you offer one.
