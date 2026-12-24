# Releases and deploys

Version `v0.2.0` of the webshop's order service is ready, and thopus asks one
person one question:

![A decision card: Approve v0.2.0 of Orders API for prod. Prod runs v0.1.0 now. The buttons are Release to production and Not yet](../guides/images/crop-decision-production.webp "It names what runs in production now and what would replace it. Demo data.")

By default nothing before that question needs a person. Merged issues become a
**release**: a version of what is on `main`, with a tag in Git. CI builds the
files and the image. A **deploy** then brings the version to a place where it
runs or can be downloaded, first to a target for trying out. This page follows
that road.

```mermaid
flowchart LR
  accTitle: From a merge to a deploy. When the issues of milestone v0.2.0 are merged, the operator tags the version and CI builds it. The operator ships it to staging and then, once a person approves, to prod. If a deploy breaks, at staging or at prod, the operator files a new issue.
  merged["Issues merged"] --> built["Tagged v0.2.0, built by CI"]
  built --> dev["staging"]
  dev -->|"you approve"| prod["prod"]
  dev -.->|"it breaks"| issue["A new issue"]
```

## A release is a milestone

On a Git host, a milestone groups issues. In thopus a milestone with a version
as its title and a due date is a release: `v0.2.0`. In a repository that several
Units (applications) share, the title starts with the Unit's folder:
`orders-api/v0.2.0`.

When every issue in it is closed, and agents merged at least one of them, the
operator, thopus' own program, tags the newest merged commit with that version
and closes the milestone. The Crew, the Unit's group of agents, then reports
`Released v0.2.0 at` that commit.

**A Crew that you write yourself releases nothing until you set
`tagReleases: true`.** You then also make the milestones and put issues in them.
For a Problem planned from an idea, the planner does both for the Units that
ship.

`releaseCadence` says when versions go out:

```yaml
spec:
  tagReleases: true
  releaseCadence:
    every: Week        # Release, Day or Week
```

| `every` | A version goes out | Default for |
| --- | --- | --- |
| `Release` | As soon as its issues are done | A Crew you write |
| `Day` | At 18:00 UTC, with what is merged | A Problem planned from an idea |
| `Week` | On Friday at 18:00 UTC, with what is merged | |

With `Day` or `Week` you can set another time, zone or weekday, and issues that
are still open move to the next version. An issue labelled `release/now` does
not wait for that time: its release goes out as soon as it is merged.

A release tag never moves. To repair a release, you make the next one.

## CI builds, the operator ships

The tag starts the repository's release workflow. It builds what the Unit's
Deployment calls for: files to download, a package, or a container image. The
workflow has no credential for the places you deploy to.

The operator has those credentials. It takes what CI built and hands it to the
tool that owns the place. An image is shipped by its digest, a fingerprint of
its content, so what runs is exactly what was built.

> [!NOTE]
> On the Gitea that thopus installs, a Project does not get the CI runner that
> builds container images. The image of a release waits until you [register
> one](../operate/gitea.md#build-container-images).

## Where it goes

A [**DeployTarget**](../../config/crd/bases/factory.thopus.io_deploytargets.yaml) is
a place. The Units of a Project can share it. It is one of four:

| Place | What happens there |
| --- | --- |
| `argoCD` | [Argo CD](../getting-started/deploys.md#deploy-to-a-cluster-with-argo-cd) runs the version on a cluster |
| `cloudFormation` | [AWS CloudFormation](../guides/aws.md) creates or updates the app's stack |
| `github` | The version is published as a [GitHub release](../getting-started/deploys.md#ship-each-release-to-its-targets) |
| `gitlab` | The version is published as a [GitLab release](../guides/gitlab.md#publish-releases-to-gitlab) |

[Feature status](../reference/status.md) says how far each has been tested. A
Unit lists the targets it ships to:

```yaml
spec:
  deploy:
    - target: staging            # a development target: ships by itself
    - target: prod               # a production target: waits for a person
      after: staging             # and for this one to run the version first
      approved: v0.2.0           # the version a person let in
```

**Approval.** A target has a `tier`. A `production` target needs a person's
approval for each version, and a `development` target needs none; you can
change either with the target's `approval`. The person approves by setting
`approved` as above, with `kubectl`, or in the UI or chat once you have set
those up. Until then the Unit's status says what it waits for (demo data):

> v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its
> spec.deploy entry

**Order.** With `after: staging`, `prod` waits until `staging` runs the version and is
healthy. While `staging` is unhealthy, `prod` waits for that with the reason
`WaitingForPrevious`, whether or not you approved the version. An entry with a `version`
of its own doesn't wait for the other target. It still needs your approval where the
target asks for one.

**Going back.** Set `version: v0.1.0` on the entry. Leave the folder out, also
in a shared repository. It stays on that version until you remove the line. A
production target asks for approval of that version too. thopus does not roll
back by itself.

## When it breaks

If a deploy fails, or the tool says that the app is not healthy, the operator
files one issue in the Unit's repository. It is labelled `kind/bug` and starts
as `status/proposed`, so it takes the [same road as any other
issue](change.md). A version that the tool tried and failed is not tried again
by itself.

![A table of releases and targets. orders-api v0.2.0: CI succeeded, publishing failed, staging is Degraded with a link to bug 19, prod waits for approval and still runs v0.1.0](../guides/images/crop-releases.webp "Staging is unhealthy with v0.2.0, so issue 19 was filed. Production still runs v0.1.0. It names no after here, so it asks for approval all the same. Demo data.")

An [**AlertSource**](../alerts.md) does the same for trouble that shows later.
Your own monitoring, such as Alertmanager or Sentry, sends its alert, and thopus
files an issue for the Unit it is about.

## What thopus leaves to you

- It does not install Argo CD, and it makes no cluster to deploy to.
- Beyond what the deploy tool reports, it does not watch your app. Your
  monitoring does.
- It does not run a database for you. The `postgres` Connector adds one small
  Postgres to the files that are deployed with `orders-api`. Its password, its
  backups, or a managed database in its place, are yours to arrange.
- It never deletes a CloudFormation stack.

## Next steps

- [Release an app](../getting-started/releases.md): turn releases on for an app
  planned from an idea.
- [Releases and deploys, step by step](../getting-started/deploys.md): make a
  target and ship to it.
- [Alerts](../alerts.md): let your monitoring file the bugs.
