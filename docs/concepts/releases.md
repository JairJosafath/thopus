# Releases and deploys

The receipt for an order is merged. It is on `main`, and not yet with your
customers. Two steps lie between: a **release** gives the state of `main` a
version, and a **deploy** brings that version to a place where it runs or can
be downloaded.

```mermaid
flowchart TD
  accTitle: From a merge to a deploy. Merged issues fill a milestone. When it is done the operator tags the version, CI builds it, and the operator ships it to development and then, with a person's approval, to production.
  merged["Issues merged"] --> milestone["The milestone v1.2.0 is done"]
  milestone --> tag["The operator tags v1.2.0"]
  tag --> build["CI builds the files and the image"]
  build --> dev["Deploy to kind-cluster, a development target"]
  dev --> approve["A person approves the version"]
  approve --> prod["Deploy to a production target"]
  dev -.->|"it breaks"| issue["A new issue"]
  prod -.->|"it breaks"| issue
```

## A release is a milestone

On a Git host, a milestone groups issues. In thopus a milestone with a version
as its title and a due date is a release: `v1.2.0`. In a repository that
several Units share, the title starts with the Unit's folder:
`orders-api/v1.2.0`.

When every issue in it is closed, and a Task merged at least one of them, the
operator tags the newest merged commit with that version. This happens only
when the Crew has `tagReleases: true`. It is off unless you turn it on, and
without it nothing is released. That is a Crew you write yourself. For a
Problem planned from an idea, the planner turns releases on for the Units that
ship, and they go out once a day unless you set the Problem's `releaseCadence`
([Release an app](../getting-started/releases.md)).

You make the milestones and put issues in them; a planner does this for its own
issues. The Crew says when they go out:

```yaml
spec:
  tagReleases: true
  releaseCadence:
    every: Week        # Release, Day or Week
```

With `Release`, the default of a Crew you write, a version goes out as soon as
its issues are done. With `Day` or `Week`, what is merged goes out at a fixed
time (18:00 UTC, on Fridays for `Week`, unless you change it), and open issues
move to the next version. An issue labelled `release/now` then does not wait
for that time: its release goes out as soon as it is merged.

A release tag never moves. To repair a release, you make the next one.

## CI builds, the operator ships

The tag starts the repository's release workflow. It builds what the Unit's
Deployment calls for: files to download, a package, or a container image. The
workflow has no credential for the places you deploy to.

The operator has those credentials. It takes what CI built and hands it to the
tool that owns the place. An image is shipped by its digest, a fingerprint of
its content, so what runs is exactly what was built.

> [!NOTE]
> On the Gitea that thopus installs, a Project does not yet get the CI runner
> that builds container images, the one labelled `image`. Files and packages are
> not affected.

## Where it goes

A [**DeployTarget**](../../config/crd/bases/factory.thopus.io_deploytargets.yaml) is
a place. The Units of a Project can share it. It is one of four:

| Place | What happens there |
| --- | --- |
| `argoCD` | [Argo CD](../getting-started/deploys.md#deploy-to-a-cluster-with-argo-cd) runs the version on a cluster |
| `cloudFormation` | [AWS CloudFormation](../guides/aws.md) creates or updates the app's stack |
| `github` | The version is published as a [GitHub release](../getting-started/deploys.md#ship-each-release-to-its-targets) |
| `gitlab` | The version is published as a [GitLab release](../guides/gitlab.md#publish-releases-to-gitlab) |

A Unit lists the targets it ships to:

```yaml
spec:
  deploy:
    - target: kind-cluster       # a development target: ships by itself
    - target: shop-prod          # a production target: waits for a person
      after: kind-cluster        # and for this one to run the version first
```

**Approval.** A target has a `tier`. A `production` target needs a person's
approval for each version, and a `development` target needs none; you can
change either. The person approves with `kubectl`, or in the UI or chat once
you have set those up.

**Going back.** Set `version: v1.1.0` on the entry. Leave the folder out, also
in a shared repository. It stays on that version until you remove the line. A
production target asks for approval of that version too. thopus does not roll
back by itself.

## When it breaks

If a deploy fails, or the tool says that the app is not healthy, the operator
files one issue in the Unit's repository. It is labelled `kind/bug` and starts
as `status/proposed`, so it takes the [same road as any other
issue](crews.md#an-issues-life). A version that the tool tried and failed is
not tried again by itself.

An **AlertSource** does the same for trouble that shows later. Your own
monitoring, such as Alertmanager or Sentry, sends its alert, and thopus files
an issue for the Unit it is about.

## What thopus leaves to you

- It does not install Argo CD, and it makes no cluster to deploy to.
- Beyond what the deploy tool reports, it does not watch your app. Your
  monitoring does.
- It does not run a database for you. The `postgres` Connector adds one small
  Postgres to the files that are deployed with `orders-api`. Its password, its
  backups, or a managed database in its place, are yours to arrange.
- It never deletes a CloudFormation stack.

## Next

- [Releases and deploys, step by step](../getting-started/deploys.md).
- [Alerts](../alerts.md) from your monitoring.
- [Crews and releases](../design.md#crews-and-releases) and
  [Deploys](../design.md#deploys-each-release-to-its-targets) in the design.
