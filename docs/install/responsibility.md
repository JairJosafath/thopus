# Your responsibility

You run thopus at your own responsibility. The Apache License 2.0 gives it to you as it is, without a
warranty, and limits what its authors are liable for, as far as the law allows. The exact terms are in
sections 7 and 8 of [the license](../../LICENSE). This page explains them and changes nothing about them.

Here is what that means for thopus, and what you can do about it:

| What is yours | What you can do |
| --- | --- |
| **What agents merge.** Agents write the code and review it, and thopus merges it. By default no person is asked | [Require your approval](../guides/approvals.md#choose-what-waits-for-you). A few changes [never wait for a rule](../concepts/fence.md#what-an-agent-can-change) |
| **What goes live.** By default, a place to deploy to that isn't marked as production takes every release unasked | [Mark it as production](../concepts/releases.md#approve-production), so that each version waits for a person |
| **What it costs.** You pay for the models, the cluster and any cloud account. thopus has no limit in money until you set one | [Set a limit](../operate/cost.md), and one at your provider too |
| **The credentials you give.** With them thopus writes to your Git host, uses your models and deploys to your accounts | Give each only the rights it needs, and revoke it when you stop |
| **What agents can read.** An agent can send what it reads to any public site, and the model's provider sees it | Keep secrets out of repositories. [Test the fence](../concepts/fence.md#check-it-yourself), or [host the model](../guides/models.md#a-model-you-host) |
| **What agents build.** The reviewer is an agent too. It can miss a bug, a security hole, or a package whose license doesn't suit you | Check an app before people depend on it, its security and licenses included |
| **Your cluster and your data.** thopus is before 1.0, and [much of it](../reference/status.md) has only run in tests | Give it [a cluster of its own](requirements.md#what-the-factory-trusts), and [back it up](../operate/backup.md): Secrets and your apps' data aren't in that backup |

## Start small

1. Run the [quickstart](../getting-started/quickstart.md). It needs no key, and a script plays the agents.
2. Set a cost limit and require your approval on your first app.
3. Loosen them [step by step](../guides/adopt.md#let-go-over-four-weeks), once you have seen what the agents do.

## Next steps

- [What an agent can't do](../concepts/fence.md): the limits around agents, and where they end.
- [Feature status](../reference/status.md): what has run for real, and what hasn't.
- [Install with Helm](../getting-started.md).
