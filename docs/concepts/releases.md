# From merge to production

A merged change goes live with the next release of its part. thopus tags the release and
ships it to staging. Production waits for your approval.

![From merged issues to production. Three merged issues go into release v0.2.0, and an open one waits for the next release. The release ships to staging. Then it waits for you, and after your approval it ships to production.](../drawings/to-production.svg "The issues are made up.")

Deploys are [tested against fakes](../reference/status.md), not yet against a real
cluster or AWS account.

## A release is a milestone

A milestone on the Git host, such as `v0.2.0`, groups the issues of a release. thopus
tags the merged code with that version, and CI builds the files or the image. A tag
never moves: to repair a release, make the next one.

| `every` | A release goes out | Open issues |
| --- | --- | --- |
| `Day`, the default for a planned app | At 18:00 UTC | Move to the next release |
| `Week` | Friday at 18:00 UTC | Move to the next release |
| `Release`, the default for a crew you wrote with `tagReleases: true` | When all its issues are done | Hold it back |

A planned part has releases only if the plan says so: [turn them
on](../getting-started/releases.md#turn-releases-on). To release each week instead:

```yaml {filename="cadence.yaml"}
spec:
  releaseCadence:
    every: Week
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file cadence.yaml
```

**What overrules it:** the label `release/now` on an issue. Its release goes out as soon as
that issue is merged.

## Where it goes

A `DeployTarget` is a place to ship to: a cluster with Argo CD, an AWS account, a GitHub
repository or a GitLab project. Production, here a cluster with its own Argo CD:

```yaml {filename="prod.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata:
  name: prod
  namespace: webshop
spec:
  tier: production
  argoCD:
    destination:
      namespace: webshop-apps
  credentialsSecretRef:
    name: prod-cluster   # holds the cluster's kubeconfig
```

### Approve production

A part lists its targets. One with `tier: production` waits for a person, for every
version:

```yaml {filename="orders-api.yaml",hl_lines=[6]}
spec:
  deploy:
    - target: staging
    - target: prod
      after: staging
      approved: v0.2.0
```

`after` holds production back until staging runs the version in good health. Until you
set `approved`, the part says:

```text
v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry
```

The UI asks the same question:

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "Under Decisions. Demo data.")

Give staging and production an Argo CD or an AWS account each. On one Argo CD, both would
use the same Application.

## When it breaks

thopus files a bug in the part's repository. It is a proposed issue, so agents start on
it once you or a triager accept it. thopus doesn't roll back by itself: [pin the earlier
version](../getting-started/deploys.md#go-back-to-an-earlier-version), and approve that too.

## What others get

| Who | What they get |
| --- | --- |
| Another part that installs this one | The released package, never the branch |
| The public, on GitHub or GitLab | The release, and [its source](../getting-started/deploys.md#publish-a-service-on-github) if you ask: one commit each, without the agents' files |

## Next steps

- [Release and deploy an app](../getting-started/deploys.md): make a target and ship to it.
- [Alerts](../alerts.md): turn trouble in production into issues.
