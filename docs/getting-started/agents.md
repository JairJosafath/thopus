# Agents: harnesses, models and machines

This page points to the guides that change what the factory's agents run on.
The Agents that the chart brings run Claude Code, with the token of
[2. The agents' token](../getting-started.md#2-the-agents-token).

| You want | Read |
| --- | --- |
| another model, another provider or a model of your own | [Choose models and providers](../guides/models.md) |
| a browser, a GPU, a Mac or phones for tests | [Give agents a browser, a GPU, a Mac or a phone](../guides/test-environments.md) |
| to know which Agent works better | [Compare Agents and judge their work](../guides/benchmarks.md) |
| an agent that the factory doesn't run | [An agent outside the cluster](../external-agents.md) |

## Codex instead of Claude Code (experimental)

An Agent with `harness: codex` runs OpenAI's Codex CLI. See
[Codex instead of Claude Code](../guides/models.md#codex-instead-of-claude-code-experimental).

## A model you host

A model in your cluster is one more address of the model proxy. See
[A model you host](../guides/models.md#a-model-you-host).

## Give agents a browser

The chart brings a browser, which an issue asks for with the label
`env/browser`. See [Use the browser](../guides/test-environments.md#use-the-browser).

### Lease a GPU machine on AWS

An EC2 machine for each run that needs one. The guide lists the EC2 and
pricing calls that its key needs:
[Lease a GPU machine on AWS](../guides/test-environments.md#lease-a-gpu-machine-on-aws).

### Lease a Mac on AWS

An EC2 Mac, for an iOS app's tests. The guide lists the calls that its key
needs: [Lease a Mac on AWS](../guides/test-environments.md#lease-a-mac-on-aws).

### Run an app's tests on real phones

AWS Device Farm runs an Android or iOS app's tests. The guide lists the Device
Farm calls that its key needs:
[Run an app's tests on real phones](../guides/test-environments.md#run-an-apps-tests-on-real-phones).

#### Run CI jobs on it

A leased Linux machine can run CI jobs too. See
[Run CI jobs on a leased machine](../guides/test-environments.md#run-ci-jobs-on-a-leased-machine).
