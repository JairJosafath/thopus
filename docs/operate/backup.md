# Backup and restore

`backup.sh` copies the chart's Gitea, its chat homeserver and every thopus object while agents work. `restore.sh`
brings them back on a **new** cluster with the same release, never onto an install in use. Back up nightly and before each upgrade.

![A backup's road. backup.sh copies Gitea, the chat homeserver and the thopus objects from the old cluster into a folder. restore.sh loads it onto a new cluster with the same release. Secrets are not in the folder: you make them again.](../drawings/backup-road.svg)

## Back up

Feature status: [Tested in parts](../reference/status.md). You need a clone at your release's
tag, on the machine that you installed from. The script says which programs it misses.

> [!WARNING]
> Treat the folder as a secret: Gitea's dump holds its accounts, tokens and secret key, and the chat's copy every message.

```bash
deploy/dedicated/backup.sh --to "backups/$(date +%F)"
```

The folder must be new or empty. It ends with:

```text
Backed up 41 objects in 2 namespaces, Gitea: gitea-dump.tar.gz, chat homeserver: none, to backups/2026-12-09
```

| | |
| --- | --- |
| `Gitea: none` | your Git host is outside the cluster: back it up there |
| It fails with `its repositories would not be saved` | the chart's Gitea is in another namespace: name it with `--gitea-namespace`. If you back that Gitea up yourself: `--no-gitea` |
| `chat homeserver: matrix-data.tar.gz` | the chart's homeserver stopped while it was copied, so chat was away for that long. Agents went on |

| Not in it | Where it comes from |
| --- | --- |
| Secrets' data: only their names | your own copies |
| A Git host outside the cluster | its own backup |
| A chat homeserver outside the cluster | its own backup |
| Your apps' data, your settings file | you |

A nightly `cron` line, with `\%` for `%`; copy folders off the machine, delete old ones
yourself, and move the clone to the new tag after an upgrade:

```text
0 2 * * * cd /srv/thopus && deploy/dedicated/backup.sh --context my-cluster --to "/srv/backups/$(date +\%F)"
```

## Restore

> [!CAUTION]
> A restore replaces everything in the target's Gitea, and the restored factory works at once. If the old one still
> runs, stop it first, or two factories work on the same repositories.

Restoring takes steps on both clusters, so it is a job for someone who knows Kubernetes: [restore a
backup](../advanced/restore.md). What they need from you:

| Have ready | Why |
| --- | --- |
| The backup's folder | It names its release and every Secret |
| Your settings file | The new cluster gets the same settings |
| Your own copies of tokens and keys | They are not in the backup |

## Try it before you need it

A backup that nobody restored is a hope. [Try it on a cluster apart](../advanced/restore.md#try-it-before-you-need-it), once,
and after each change of your settings.

## Next steps

- [When a node goes away](../getting-started/operations.md#when-a-node-goes-away).
