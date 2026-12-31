# Approvals

Approvals are the points where work waits for your yes. A deploy to production always has one, unless you turned it off.
A change needs one only if a rule asks for it: without rules, green checks and the reviewer are enough.

![Where work can wait for you, on its way from an issue to production. A spec waits, if you ask for one. A change waits only if an approval rule says so. A deploy to production waits. A release goes by itself, unless a rule holds the change that prepares it.](../drawings/how-needed.svg)

The examples use a made-up app, `webshop`. Approval rules are [tested against fakes](../reference/status.md).

## Answer a change that waits

Open *Decisions*. It has everything that waits for a person, of all your apps:

![The list of decisions in the web UI, with filters for questions, specs and deploys](images/ui-decisions.webp "Everything that waits for a person, of all apps. Demo data.")

Pick one, and its evidence stands beside it: what changed, what the reviewer said, what is left open for you. Answer
right there, or on the pull request:

| In *Decisions* | On the pull request | Then |
| --- | --- | --- |
| Approve | Approve | thopus merges it |
| Ask for changes | Request changes | The implementer gets another round, with your words |
| | Close | The work on it ends |

Answering in *Decisions* takes a [sign-in](../operate/access.md): what you say is recorded as yours. You can also answer
from [Slack or Matrix](matrix.md).

### Make yourself an account in Gitea

You need one only to approve on the pull request itself, in the Git host that comes with thopus: the approval of its
admin, `c4admin`, doesn't count. [Single sign-on](../operate/access.md#sign-in-to-gitea-with-the-same-account) gives
you one. Without it:

1. Open the Git host as its admin. After the quickstart, `bash quickstart.sh --open git` prints the sign-in.
2. Create your account under *Site Administration*, *Identity & Access*, *User Accounts*.
3. In the organization `webshop`, make a team `builders` with *Write* on all repositories, and add your account. Keep it
   out of `Owners`, who can pass every guard.

## Choose what waits for you

A rule says which changes wait. With the strictest one, every change of the app does:

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

[`after v0.34.1`](../reference/status.md) Open the app, tab *Settings*, and press *Change what waits* under *What waits for you*:

![The form What waits for you, with switches for everything, dependencies, risky and big changes under Wait for me, and Documentation under Needs nobody](images/crop-what-waits.webp "The rules of an app. Demo data.")

*Save* counts at once, also for work under way. **With fewer rules, a change that waits may be merged at once:** the
form names those changes, and you press again.

It takes the right to [change the project's settings](../operate/access.md#who-can-do-what). Everybody else sees the rules,
and may still approve. Where nobody signs in, whoever runs the cluster [sets them from a file](../advanced/rules.md).

### Other rules for one part

A rule on the app holds for every part, also later ones. For one part, open its crew's page and press *Choose something
else here* under *What waits for you*. From then on the app's rules don't count there. *Use the app's again* takes the
crew's own away.

## Require approval for risky changes

Most teams let the ordinary change through and hold what is costly to get wrong. Four switches that work well together:

| Turn on | What it holds |
| --- | --- |
| *New or updated dependencies* | a change to the files that name your packages |
| *What is called risky* | sign-in, money, data: an issue that you or an agent gave the label `risk/high` |
| *Big changes* | more than 400 lines, or your own number |
| *Documentation* | nothing: a change to `.md` files alone merges on green checks |

![When a change waits for you. After the checks and the reviewer, thopus looks at the files and the labels of the change. If a rule calls it risky, it waits for you, and is merged after your yes. If not, it is merged at once.](../drawings/one-change-risky.svg)

For a folder, a kind of file or another label, press *Add a rule*. A label that asks for a person holds: once it was on
the issue, the change waits until a person approves it, or one with write access takes the label off. A label that asks for *less*
counts only if a person with write access put it on.

A change often touches files of several rules. [The strictest answer](../concepts/configure-it.md#rules-that-hold-a-change-for-you)
then holds for all of it.

**What overrules it:** the reviewer can send you a change that no rule holds, never merge one that a rule holds for you.
An agent's change to a [protected file](../concepts/fence.md#what-an-agent-can-change), such as the checks
themselves, goes separately and merges once the reviewer approves it.

## Review a spec before the code

A spec is a written plan for one issue. You approve it before an agent writes code:

![An issue that gets a spec first. The spec writer writes the plan, the reviewer judges it, and then the plan waits for you. After your yes the issue is ready and the implementer starts.](../drawings/one-change-spec.svg)

Put the label `status/needs-spec` on the issue, beside its part's label, such as `unit/orders-api`. The plan comes as a
pull request with one page in `docs/specs/`, and waits in *Decisions*.

The crew needs an agent that writes the plan, and a new crew has none. Choose one on the crew's page: *Who helps*,
*Change who helps*, *Writes a plan first*. Under it you choose who approves the plan: you, or the reviewer alone. For all crews
at once, it is on the app's *Settings*, *The app's crews* ([`after v0.34.1`](../reference/status.md)).

## Approve a deploy

A version for production waits for you, in *Decisions* and on the part's page. Who approves is set for each
[environment](deploys.md#choose-who-approves).

![A version that waits for a person: Approve v0.2.0 of Orders API for prod, with what it brings](images/crop-decision-production.webp "A version on its way to production. Demo data.")

## Pause an app

Stop all work on an app, for example while you fix production. Press *Pause* on its page: nothing new
starts. To stop the agents that are running too, press *Pause runs* after it:

![What a pause does to an app. The next issue stays where it is, and a running agent saves its work. When you resume, an agent takes the issue, and the saved run goes on.](../drawings/one-change-paused.svg)

*Resume* starts it again. One crew has *Pause crew*, on its own page, and stays paused when the app resumes. An app in a
[repository that you brought](adopt.md) has *Pause* too ([`after v0.34.1`](../reference/status.md)).

## When it doesn't work

| What you see | What to do |
| --- | --- |
| *Decisions* asks you to sign in | Do: an approval needs a name |
| Your approval on the pull request changes nothing | Approve the newest commit, with an account that isn't thopus's |
| You approved, and your account was deleted before the merge | Someone else has to approve |
| A change merged without you | Look at *What waits for you* on the crew's page: its own rules replace the app's |

## Next steps

- [Who approves](../concepts/change.md): where your approval stands in the round.
- Approve from [Slack or Matrix](matrix.md).
