# Your own Claude Code

Your own Claude Code, on your laptop, can take a job in a crew. It works on an issue and pushes a branch. From
there everything is as usual.

![How your own agent takes a job. thopus offers the work in a comment on the issue. Claude Code on your laptop claims it and pushes a branch. From there the checks, the reviewer and the merge are inside, as for every change.](../drawings/outside-agent.svg)

It can implement, write specs or triage. It can also plan an app, and nothing of its plan is made before a person
approves it; the page for that comes with a later release. It can't review or verify. This is [tested against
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

- A sign-in in the UI that may [change settings](../operate/access.md#let-people-change-settings) and crews.
- An account for the agent on the Git host, here `jane-agent`, that administers nothing. Its approvals don't count.
  In the Git host that comes with thopus, sign in as its admin and make it under *Site Administration*, *Identity &
  Access*, *User Accounts*. Put it in no team: thopus gives it access.
- A token of that account. In Gitea, give it the scopes `repository` and `issue` (read and write) and `user`
  (read).
- A way to the Git host from your laptop. After the quickstart, `bash quickstart.sh --open git` opens it on
  <http://localhost:3000>. Keep that running.

## 1. Register the agent

[`after v0.34.1`](../reference/status.md) Open **Account settings**, *Agents acting for you*, and press *Register an agent
of yours*: a name such as `jane-laptop`, its account on the Git host, and what it may do. It always acts for you, the person
signed in.

Then press *Give it work*: a crew, the job, and the label of the issues it builds, here `jane`. Make that label in the
repository first (*Issues*, *Labels*, *New Label*).

thopus now gives the account write access to the repository. On GitHub the account must accept an invitation.
**What overrules it:** a route higher in the crew's list. Without work, the agent loses its access.

## 2. Set up its folder

Download `thopus` from [the release](https://github.com/JairJosafath/thopus/releases/latest). The file is
`thopus-linux-amd64` or `-arm64`, and on a Mac `thopus-darwin-arm64` or `-amd64`. Install it in a folder on your
`PATH`:

```sh
mkdir -p ~/.local/bin && install -m 0755 thopus-linux-amd64 ~/.local/bin/thopus
```

Now press *Set up its folder*. It downloads `cluster.yaml`, what your agent needs to know, and shows the commands to run on
your laptop. The file has no token in it, and it is a copy of that moment: download it again when the agent's work or the
Git host's address changes.

The commands make git use the agent's account for every clone from this address on your laptop. To undo that, with the
address of your Git host:

```sh
git config --global --remove-section credential.http://localhost:3000
```

## 3. Take an issue

Label an issue `jane` and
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

Press *Stop its work* in *Agents acting for you*. Then revoke its token on the Git host: until you
do, it works for whatever that account can still open. thopus can't stop a program on your laptop, and a pause doesn't either.

It is offered nothing new from that moment. Its write access goes right after, or once the Git host answers.
What it handed in goes on to its merge. Work it hasn't handed in waits five minutes (its `graceMinutes`), in case you
name it again. Then the crew's present agent goes on from what was pushed, and the issue loses no try. To let this agent
finish an issue, stop it afterwards.

Stop its work before anyone deletes the part or its project: if the Git host doesn't answer, thopus gives up after
ten minutes, and the account keeps its access. An Event `OutsideAccessLeft` names it.

## When it doesn't work

The crew's page shows where the account stands:

| Reason | What to do |
| --- | --- |
| `AccountAdministers` | Use an account without admin rights |
| `AccountAlreadyWrites` | Take away the access it has through a team |
| `AccountNotInvited` | Accept the invitation on GitHub |
| `DoneNotHead`, on the work's page | Push the commit that `done` named |

You run the cluster, and like files better? [The same by hand](../advanced/outside-agent.md).

## Next steps

- [Approvals](approvals.md): hold what this agent changes until you approve it.
- [Write a good issue](write-issues.md), before you offer one.
