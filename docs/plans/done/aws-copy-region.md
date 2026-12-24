# Plan: a release of an AWS app with a backup copy ships to two regions

GitHub issue #757. It follows [aws-deploy.md](aws-deploy.md) (#1071), whose
decision 7 refused a stack outside the target's region, and
[aws-production.md](aws-production.md) (#1067), which makes the copy's stack.

**Status (2026-12-24): done**, on a fake AWS that keeps regions apart. No real
account has run it; the pull request says how a person does.

## Goal

A production release of a Unit with `backups.copyToRegion` deploys: the
stack `<name>-backup-copy` in that region first, then the Unit's own.
Approval, a failure, going back a version and `status.deploys[]` are right
with stacks in two regions.

## What was wrong

- `Ship` refused the assembly, so every production deploy failed.
- `State` read the target's region alone: with the refusal gone, a copy
  that failed would have been shipped again on each poll, unseen.
- The templates were right: the synthesized copy stack names its region's
  bootstrap roles and bucket, and the Unit's stack depends on it. The
  fixture `aws-lambda-ts-copy` is that assembly.

## Decisions

1. **Make it work, not refuse it.** The bootstrap is one per region and its
   roles are named by region, so the second region needs nothing new: the
   same calls, with that region's clients and roles. The embedded template
   and `hack/cdk-bootstrap-template.sh` have no region in them and stay.
2. **The Unit names the region, not the release.** The operator ships to the
   target's region and to `spec.operations.backups.copyToRegion`, passed as
   the target's `copyRegions` setting, in production and while backups are
   kept. The release is made from code agents write; taking the region from
   its manifest would let that code pick where the credential works. Both
   the block asked for and the one the repository was rendered with count, as
   a release may be of either while the update merges. Any other region is
   `PrerequisiteMissing`: naming it on the Unit is enough to go on.
3. **The operator never bootstraps the second region**, even with a
   credential that may. A bootstrap makes roles that deploy to the whole
   region, with administrator access unless its owner scopes it. The
   DeployTarget's owner accepted that for the region they named; an edit of
   a Unit isn't their word for another. It is checked before anything
   ships anywhere, and named with the `cdk bootstrap` command.
4. **What runs is what the target's region runs.** The copy's stack ships
   first and serves nothing. If a complete one could give the deploy its
   version, the loop, which goes on with the version `State` names, would
   ship an old copy's version over the app without an approval, or bring the
   copy back halfway through a release. So a stack elsewhere speaks only
   while in progress or failed; complete, it counts toward the number of
   stacks that must run the version. `model.CloudFormationDeployState` has the
   rule and its table.
5. **Stacks in several regions carry them**, in the tag `thopus.io/regions`,
   so `State` finds the copy after the setting changes. A release in one
   region gets no new tag, so no app's stacks change with this.
6. **A failure of the wanted version is reported before another's.** Else a
   copy that failed at the wanted version, beside a service stack that
   failed at an older one, would be shipped again on every poll.

Nothing is deleted: a copy stack stays, with its backups, when the setting
goes or names another region.

## How we know

`internal/adapters/cloudformation/copyregion_test.go` runs `State`,
`model.NextDeploy` and `Ship` as the reconciler does; the output is in
[docs/screenshots/757-aws-copy-region.txt](../../screenshots/757-aws-copy-region.txt).

## Out of scope

Drift detection, as in aws-deploy.md; the Backup opt-in for DynamoDB, an
account setting the Unit's runbook names; restoring from the copy, which the
runbook tells a person to do.
