# Make it yours

Ada wants one repository, though her company likes many. She says so on her app,
and that settles it: thopus asks the closest one first, and stops at the first
answer.

![Three questions fall down five levels, from the issue, which is closest to the work, to the project. Each stops at the first level that answers. Which agent writes this stops at the issue's label. One repository or many falls to the app, so what the project says about it no longer counts. Which licence falls to the project.](../drawings/levels.svg "Green is the answer. Grey was asked and had none, or came too late.")

## "One repository for everything"

The company's Project says `multirepo`. Ada's app says otherwise:

```yaml {filename="webshop.yaml",hl_lines=[6]}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: An online shop for a small business that sells home goods.
  layout: monorepo
```

**Then** new parts of one stack share a repository, each in its own folder.
**What overrules it:** nothing. But a part that exists stays where it is, and
versions up to v0.33.2 [need `multirepo`](../getting-started/problems.md#on-v0332-or-older).

## "The hard ones go to the best model"

```yaml {filename="orders-api.yaml",hl_lines=["8-10"]}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  routes:
    - label: hard
      implementer: {name: senior}
```

**Then** put the label `hard` on an issue, and `senior` writes it: [an Agent you
add](../guides/models.md#send-some-issues-to-another-agent), with a stronger model.
The reviewer stays. **What overrules it:** a route higher
in the list that fits the issue too.

## "No feature merges without me"

By default no merge waits for you:

![One change on its way to main: an agent writes, the checks run, the reviewer judges, and the operator merges. You stand between the last two, in grey, because no rule asks for you.](../drawings/one-change.svg)

Two more lines on the same Crew:

```yaml {filename="orders-api.yaml",hl_lines=["8-9"]}
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  approval:
    - require: Person
```

![The same strip, with you lit up. Between the reviewer and the merge the change now waits until you say yes.](../drawings/one-change-you.svg)

**Then** you're asked last, so you only see what the others passed. **What
overrules it:** nothing makes it looser for a feature. Updates of the shared rules
and checks still merge without you. (Tested against a fake Git host:
[Feature status](../reference/status.md#the-loop).)

Every change is a lot. Name [only the risky files](../getting-started/approvals.md)
instead, and here it's not the closest that wins, but the strictest:

![One change touches three files, and the strictest rule decides for all of it. The usage page needs only green checks. The Python file needs the reviewer. The file with the dependencies needs Ada. So the whole change waits for Ada.](../drawings/strictest-wins.svg)

## When does it count?

![When a setting counts, over the life of a part. Its stack, licence and Git host are poured once, on day one, and stay. Its rules and checks follow you: a new version arrives as a pull request, again and again. Approval, models, pace and pause are switches, which you flip on any day.](../drawings/concrete-or-switch.svg "Choose the first row with care. The last one you can flip while agents work.")

## Why did my change disappear?

Ada set `parallel: 1` on a crew. Soon after it said 3 again.

![Two hands on one crew. The app webshop holds the pace and the release rhythm of every crew it planned. Change them on the crew, and the app sets them back. Who writes, what needs a yes and what a try may cost are yours, on the crew itself.](../drawings/two-hands.svg "For a crew that the planner made. One you wrote yourself is all yours.")

Set those two on the app, and every crew follows.

## What else can I wish for?

| You care about | You can say |
| --- | --- |
| **Stay in charge** | [No merge without me](#no-feature-merges-without-me) · [Only ask about what's risky](../getting-started/approvals.md#what-a-rule-says) · [Show me the plan first](../guides/write-issues.md#3-ask-for-a-spec-when-the-shape-is-open) · [Stop everything](../guides/crew.md#pause-it) · [Fix your own failures](../guides/autopilot.md) · [Sort my inbox](../guides/crew.md#let-agents-sort-and-prepare-the-issues) |
| **The right model** | [The best for hard issues](#the-hard-ones-go-to-the-best-model) · [Strong review, cheaper code](../guides/models.md#set-the-charts-models) · [One we host](../guides/models.md#a-model-you-host) · [OpenAI's Codex](../guides/models.md#codex-instead-of-claude-code-experimental) · [My own Claude Code](../external-agents.md) · [Which is better for us?](../guides/benchmarks.md) |
| **Money and pace** | [Stop at $20](../operate/cost.md#1-set-a-limit) · [Report the spending](../operate/cost.md#3-make-a-report) · [Tell me when a day costs $50](../monitoring.md#3-know-the-four-alerts) · [Faster, or slower](../guides/crew.md#limit-the-work-and-its-cost) · [Long tests before a release only](../getting-started/checks.md) · [Every Friday at six](../getting-started/releases.md#choose-how-often) · [This bug now](../reference/labels.md#example-a-bug-that-cant-wait) · [Updates on Mondays](../getting-started/schedules.md) |
| **Our way** | [One repository](#one-repository-for-everything) · [Our coding rules](../guides/better-results.md#tell-the-agents-how-you-work) · [What a refund is](../guides/better-results.md#tell-the-agents-how-you-work) · [Few dependencies](../getting-started/problems.md#2-say-how-you-like-things-built) · [Our own template](../template-authoring.md) · [Our own stack](../getting-started/first-app.md) · [Everything MIT](scaffolding.md#what-a-new-repository-contains) |
| **Better proof** | [Start it and try it](../guides/better-results.md#have-the-change-tried) · [Give them a browser](../guides/test-environments.md#use-the-browser) · [Give them a database](../guides/test-environments.md#add-an-environment-of-your-own) · [Tell me when it gets worse](../guides/benchmarks.md) · [Only on these machines](../getting-started/agents.md) |
| **In the places we use** | [GitHub or GitLab](../guides/git-hosts.md) · [The repository I have](../adopt.md) · [Requests from Linear or Jira](../getting-started/requests.md) · [Approve in Slack](../chat-slack.md) · [Staging, then production](../getting-started/deploys.md#staging-first-then-production) · [Deploy to AWS](../guides/aws.md) · [Alerts become issues](../alerts.md) · [Show the world the releases](../getting-started/releases.md#publish-them-on-github-too) |

## Next steps

- [Require your approval](../getting-started/approvals.md): from every change to
  only the risky ones.
- [Change a running app](../getting-started/steer.md): most wishes aren't settings.
  You just say them.
