# Upgrade and roll back

An upgrade moves thopus to a newer release with one command. Your apps, settings and keys stay, and
agents that are working carry on.

![An upgrade in four steps. You read what is new, back up, and run one command. The agents carry on meanwhile. Then you look at Health. If something is wrong, you go back to the backup.](../drawings/upgrade-road.svg)

Feature status: upgrading is [Run with stand-ins](../reference/status.md), going back
[Not tested](../reference/status.md).

## What you need

| Installed with | You need |
| --- | --- |
| The [quickstart](../getting-started/quickstart.md) | the machine it runs on |
| [`install.sh`](../getting-started/dedicated.md) | your clone and `customer.yaml` |
| Helm | [the other page](upgrade.md) |

Read the [release notes](https://github.com/JairJosafath/thopus/releases) first. They say when a release breaks with
what came before. No command upgrades past such a break: it stops and changes nothing, and you
[cross it by hand](upgrade.md#cross-an-api-break).

## After the quickstart

[`after v0.34.1`](../reference/status.md)

```sh
curl -fsSL https://github.com/JairJosafath/thopus/releases/latest/download/quickstart.sh | bash -s -- --upgrade
```

It takes the newest release and keeps your apps and what you set. There is no way back but a new
cluster, so keep code you care about [on GitHub](../guides/github.md), or clone it first.

## On a cluster

In your clone, get the newest release and back up:

```bash
git fetch --tags
git checkout "$(git tag --list 'v*' --sort=-v:refname | head -n 1)" &&
  deploy/dedicated/backup.sh --to "backups/before-$(date +%F)"
```

Go on only when it ends with `Backed up ... Gitea: gitea-dump.tar.gz`. `Gitea: none` is right only with a
Git host outside the cluster ([more](../operate/backup.md#back-up)). Then run the command that installed it:

```bash
deploy/dedicated/install.sh -f customer.yaml
```

## See that it worked

The last lines say so, or name what failed. In the UI, *Health* shows nothing stuck, and **Settings**, **Git
hosts** says that each one works.

## What happens to work that is going on

| Thing | After the upgrade |
| --- | --- |
| An agent at work | carries on. It waits about five minutes for a restarting Git host |
| Your apps, and what you chose in **Settings** | stay as they are |
| A new model or version of an agent | from each agent's next run |
| New coding rules of the release | a pull request per part, which thopus merges |
| The UI on `localhost`, from v0.34.1 or older | [asks for a sign-in](../operate/access.md#for-yourself-alone) before it changes anything |

You don't have to pause anything. To have nothing run meanwhile, press *Pause* on each app's page.

## Roll back

> [!CAUTION]
> Going back loses all work since the backup, and an older Git host may refuse a newer one's data.

| From | To | Way |
| --- | --- | --- |
| `X.Y.2` | `X.Y.1`, the same minor release | [By hand](upgrade.md#roll-back), with Helm |
| `X.Y` | Any release before it | A new cluster, and [your backup on it](../operate/backup.md#restore-onto-a-new-cluster) |

## When it doesn't work

| What you see | What to do |
| --- | --- |
| It says that it is across an API break | nothing was changed: [cross it by hand](upgrade.md#cross-an-api-break) |
| `install.sh` refuses | it names why, and changed nothing |
| Job `seed` failed, and its log says `the seed didn't make it` | [say whether to use the organization](../operate/gitea.md#an-organization-has-the-name-already) |
| It stops half way | run it again: it is safe to repeat |

## Next steps

- [Back up and restore](../operate/backup.md): before you need it.
- [Check the signatures](../getting-started/dedicated.md#check-the-signatures) of the new release.
