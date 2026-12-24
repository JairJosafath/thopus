# Compatibility

What thopus runs on, and what an upgrade leaves as it was.

## What it runs on

| | Version |
| --- | --- |
| Kubernetes | 1.30 or later |
| Helm | 3.8 or later |
| [Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) | v1.0.4, with the patch in [Install with Helm](../getting-started.md#1-install-the-factory) |
| Network plugin | one that enforces NetworkPolicies |
| Kind, for a cluster on your own machine | v0.23 or later |

Without such a network plugin the factory runs, but nothing holds an agent to the hosts it may reach.
[The fence](../concepts/fence.md) says what that means, and
[What you need](../install/requirements.md) lists the rest.

One install is one cluster. The reconcilers' tests run against the API server of one Kubernetes
release, the one that `k8s.io/api` in [go.mod](../../go.mod) is of: v0.N there is Kubernetes 1.N.

## Supported releases

Only the newest release gets fixes: the project is before 1.0. The
[release notes](https://github.com/JairJosafath/thopus/releases) say what each release changed.
[SECURITY.md](../../SECURITY.md) says how to report a vulnerability.

An upgrade leaves running work alone, and never crosses a release that breaks the API on purpose.
v0.33.0 is such a release: an older install can't be upgraded to it.
[Notes for v0.33.0](../install/upgrade.md#notes-for-v0330) says how to bring its repositories over.

## API versions

Every kind of `factory.thopus.io` is served at `v1beta1` alone. An object that you stored stays valid
across upgrades, and keeps meaning what it meant. Within a served version a release never:

- removes or renames a field, or changes its type;
- adds a required field, or makes an optional one required;
- removes a value from an enum;
- tightens a rule or a limit, so that an object which was valid before fails;
- changes what a default, or a field that isn't set, means.

A status keeps to these rules as a spec does. A release may add an optional field, a value of an enum,
a condition's type or reason, or a kind.

Two things may change:

- **What the operator does with an object.** The release notes say so.
- **A condition's reason**, which no schema has. The release notes list a reason that was renamed or
  removed under *Changed*, marked Breaking.

## When a version is replaced

The next version of the API comes beside `v1beta1`, and every served version converts to and from the
stored one without loss. For the version it replaces:

1. A release deprecates it: under *Deprecated* in its notes, and with a warning that `kubectl` prints
   whenever you use the version.
2. It stays served for at least 90 days after that release.
3. A later release drops it, under *Removed* in its notes, once no object is stored at it. The operator
   rewrites the stored objects itself.

The design has the [full rules](../design.md#compatibility), and how a change is checked against them.
