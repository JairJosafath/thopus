# From merge to production

A merged change goes live with the next release of its part. thopus tags the release and
ships it to staging. Production waits for your approval.

![From merged issues to production. Three merged issues go into release v0.2.0. The release ships to staging. Then it waits for you, and after your approval it ships to production.](../drawings/to-production.svg "The issues are made up.")

Deploys are [tested against fakes](../reference/status.md), not yet a real cluster or
AWS account.

## A release is a milestone

A release is a milestone on the Git host:

| Its | Is |
| --- | --- |
| Title | a version, such as `v0.2.0`. In a repository that parts share, it starts with the part's folder: `orders-api/v0.2.0` |
| Due date | needed |
| Maker | thopus, for a planned app. For a crew you wrote, you make it and put the issues in |

**An issue in no such milestone starts no release.** Its change goes out only with an issue
of a release that is merged after it. So put each issue that you file yourself in the next
release's milestone. On a planned app, a planning round also puts your ready issues into it.

| `every` | A release goes out | Open issues |
| --- | --- | --- |
| `Day`, the default for a planned app | At 18:00 UTC | Move to the next release |
| `Week` | Friday at 18:00 UTC | Move to the next release |
| `Release`, the default for a crew you wrote with `tagReleases: true` | When all its issues are done | Hold it back |

thopus tags the merged code, and CI builds the files or the image. A tag never moves: to
repair a release, make the next one.

A planned part has releases only if the plan says so: [turn them
on](../getting-started/deploys.md#turn-releases-on). To release each week instead:

```yaml {filename="cadence.yaml"}
spec:
  releaseCadence:
    every: Week
```

```sh
kubectl patch problem webshop -n webshop --type merge --patch-file cadence.yaml
```

**What overrules it:** with `Day` or `Week`, the label `release/now` on an issue in a
release's milestone. That release goes out as soon as the issue is merged. Without a
milestone the label does nothing.

## Where it goes

A `DeployTarget` is a place to ship to. [Deploy an app](../getting-started/deploys.md)
makes `staging`.

| Place | Which parts |
| --- | --- |
| A cluster with Argo CD | Those with the Deployment `k8s-manifests` |
| An AWS account | Those on an AWS Framework |
| GitHub or GitLab | Every part |

For Argo CD on the built-in Gitea, first [register a runner that builds
images](../operate/gitea.md#build-container-images).

### Approve production

Make a second `DeployTarget`, here `prod`, with `tier: production`. **Without a `tier` it
counts as `development`, and every version ships there unasked.** Then list both on the
part. `prod` waits for a person at every version:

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

With [its actions](../guides/ui.md#turn-on-more-actions) on, the UI asks the same question:

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "Under Decisions. Demo data.")

Give staging and production an Argo CD or an AWS account each. On one Argo CD both write
the same Application, so a deploy to staging can replace what runs in production, without
your approval.

## When it breaks

thopus files a bug in the part's repository. Agents start on it once you or a triager accept
it. The bug is in no milestone: put it in the next release's, or its fix starts no release.

thopus doesn't roll back by itself: [pin the earlier
version](../getting-started/deploys.md#go-back-to-an-earlier-version), and approve that too.

## What others get

| Who | What they get |
| --- | --- |
| Another part that installs this one | The released package, never the branch |
| The public, on GitHub or GitLab | The release, and [its source](../getting-started/deploys.md#publish-a-service-on-github) if you ask: one commit each, without the agents' files |

## Next steps

- [Release and deploy an app](../getting-started/deploys.md): make a target and ship to it.
- [Alerts](../alerts.md): turn trouble in production into issues.
