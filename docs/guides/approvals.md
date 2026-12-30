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

## Require your approval

A rule says which changes wait. With the strictest one, every change of the app does:

![One change on its way to main, with approval required. The implementer writes it, the checks run, the reviewer judges it. Then it waits for you, and thopus merges it after your yes.](../drawings/one-change.svg)

Rules have no form in the UI yet: whoever runs the cluster [sets them from a file](../advanced/rules.md). A crew's page
shows the ones it has, under *Who approves a change*. A rule on the app holds for every part, also later ones. A
rule on one crew replaces the app's for that part. Both hold for work you start by hand too
([`after v0.34.1`](../reference/status.md)).

## Require approval for risky changes

Most teams let the ordinary change through and hold what is costly to get wrong. Four rules that work well together:

| Rule | What it holds |
| --- | --- |
| The files with your dependencies | a new package, or a new version of one |
| The label `risk/high` | sign-in, money, data: what you or a triager put it on |
| More than 400 changed lines | a change too big to trust a quick look |
| Documentation needs nobody | nothing: it merges on green checks alone |

![When a change waits for you. After the checks and the reviewer, thopus looks at the files and the labels of the change. If a rule calls it risky, it waits for you, and is merged after your yes. If not, it is merged at once.](../drawings/one-change-risky.svg)

[The file with these four rules](../advanced/rules.md#require-approval-for-risky-changes) is ready to copy.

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

The crew needs a spec writer for this. The planner's crews have none, and there is no form for it yet: [name one from a
file](../advanced/rules.md#review-a-spec-before-the-code).

## Approve a deploy

A version for production waits for you, in *Decisions* and on the part's page. Who approves is set for each
[environment](deploys.md#choose-who-approves).

![A version that waits for a person: Approve v0.2.0 of Orders API for prod, with what it brings](images/crop-decision-production.webp "A version on its way to production. Demo data.")

## Pause an app

Stop all work on an app, for example while you fix production. Press *Pause* on its page: nothing new
starts. To stop the agents that are running too, press *Pause runs* after it:

![What a pause does to an app. The next issue stays where it is, and a running agent saves its work. When you resume, an agent takes the issue, and the saved run goes on.](../drawings/one-change-paused.svg)

*Resume* starts it again. One crew has *Pause crew*, on its own page, and stays paused when the app resumes. A repository
that [you brought](adopt.md) belongs to no app: pause its crew.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| *Decisions* asks you to sign in | Do: an approval needs a name |
| Your approval on the pull request changes nothing | Approve the newest commit, with an account that isn't thopus's |
| You approved, and your account was deleted before the merge | Someone else has to approve |
| A change merged without you | Look at *Who approves a change* on the crew's page: its own rules replace the app's |

## Next steps

- [Who approves](../concepts/change.md): where your approval stands in the round.
- Approve from [Slack or Matrix](matrix.md).
