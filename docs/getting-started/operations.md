# Operate the factory

Running thopus once it is installed: a page for each task, with what you need, the
steps, and how to see that it worked.

| Task | Page |
| --- | --- |
| Move to a new release, change a setting, go back | [Upgrade and roll back](../install/upgrade.md) |
| Let people sign in and act in the UI, and sign in to Gitea | [Access and single sign-on](../operate/access.md) |
| Reach Gitea from outside the cluster | [Give Gitea an address](../operate/gitea.md) |
| Copy an install, and bring it back on a new cluster | [Back up and restore](../operate/backup.md) |
| Know what a lost node stops, and lose less | [When a node goes away](../operate/node-loss.md) |
| See what the install costs | [What the install costs](../operate/cost.md) |
| Watch the factory's numbers and get alerts | [Monitoring](../monitoring.md) |
| Take it off the cluster | [Uninstall](../install/uninstall.md) |

The sections below are where older links and messages of the scripts lead to.

## Upgrading

Back up, upgrade with your settings file, and check. Running Tasks carry on.
[Upgrade and roll back](../install/upgrade.md#upgrade) has the steps. The
newest release when this page was published:

```bash
VERSION=0.33.2
```

### Across an API break

No install upgrades across a release that breaks the API. You move to a new
cluster instead: [Cross an API break](../install/upgrade.md#cross-an-api-break).

#### Across the v0.33.0 break

v0.33.0 replaced the kinds that described software with Problem and Unit.
Gitea's data comes over, and the objects are described again:
[Notes for v0.33.0](../install/upgrade.md#notes-for-v0330).

### Going back

Within a minor release, `helm rollback`. Across one, a new cluster and the backup
you took before: [Roll back](../install/upgrade.md#roll-back).

## UI actions behind an Ingress

With sign-in at your OpenID Connect provider, people act in the UI under their
own name:
[Let people act in the UI](../operate/access.md#let-people-act-in-the-ui).

## Model keys from the UI

People you name can set the agents' model key without `kubectl`:
[Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

## Gitea outside the cluster

`gitea.externalURL` gives the chart's Gitea an address that people, nodes and
deploys can use: [Give Gitea an address](../operate/gitea.md).

## Single sign-on

People sign in to the UI and to Gitea with one account of yours:
[Sign in to Gitea with the same account](../operate/access.md#sign-in-to-gitea-with-the-same-account),
with the settings for [each provider](../operate/access.md#providers).

## When a node goes away

With the chart's defaults, losing the node that holds Gitea stops the factory:
[When a node goes away](../operate/node-loss.md) says what each part's loss
costs, and what to set.

## Backup and restore

`deploy/dedicated/backup.sh` and `restore.sh` copy an install and bring it back on
a new cluster: [Back up and restore](../operate/backup.md). They stop at an
install that runs the chart's own chat homeserver, whose rooms they don't copy.

## What the install used, for its cost

`thopus-session report --usage` reports what the factory used in a period, and
estimates a month at your prices:
[See what the install costs](../operate/cost.md).
