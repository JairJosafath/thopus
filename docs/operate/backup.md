# Backup and restore

`backup.sh` copies the chart's Gitea and every thopus object while agents work. `restore.sh`
brings them back on a **new** cluster. Back up nightly and before each upgrade.

![A backup's road. backup.sh copies Gitea and the thopus objects from the old cluster into a folder. restore.sh loads it onto a new cluster with the same release. Secrets are not in the folder: you make them again.](../drawings/backup-road.svg)

## Back up

Feature status: [Tested in parts](../reference/status.md). You need a clone at your release's
tag, `kubectl`, `jq` and bash 4.

> [!WARNING]
> Treat the folder as a secret: Gitea's dump holds its accounts, tokens and secret key.

```bash
deploy/dedicated/backup.sh --to "backups/$(date +%F)"
```

It ends with `Backed up N objects in M namespaces, Gitea: gitea-dump.tar.gz`.

| Not in it | Where it comes from |
| --- | --- |
| Secrets' data: only their names | your own copies |
| A Git host outside the cluster | its own backup |
| The chart's chat homeserver | the scripts stop at it |
| Your apps' data, your settings file | you |

A nightly `cron` line, with `\%` for `%`; copy folders off the machine and delete old ones
yourself:

```text
0 2 * * * cd /srv/thopus && deploy/dedicated/backup.sh --context my-cluster --to "/srv/backups/$(date +\%F)"
```

## Restore onto a new cluster

> [!CAUTION]
> It replaces everything in the target's Gitea. Check `kubectl config current-context` names the **new** cluster.

> [!CAUTION]
> The restored factory works at once. If the old operator still runs, stop it first, or two factories work on the same repositories.

```bash
kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0   # on the OLD cluster
```

1. Check out the backup's release:

   ```bash
   VERSION=$(sed -n 's/^release: thopus-//p' backups/2026-12-09/backup.txt)
   git checkout "v$VERSION"
   ```

2. Install it on the new cluster with the same settings, after making the Secrets they name.

| Before you restore | |
| --- | --- |
| Volume size | at least twice the unpacked dump |
| `gitea.externalURL` | point DNS at the new cluster, or CI fetches the old Gitea |
| `gitea.database` | name a **new, empty** database, or the old one is changed |

3. Make your Secrets again; `secrets-named.tsv` lists them. Add `claude-credentials` in
   `thopus-system`; leave out projects' `gitea-credentials` and `claude-credentials`. A project namespace you made by hand,
   make first.

4. Restore. Loading Gitea's data has to finish within an hour:

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09
   ```

5. With a database server it stops with exit code 3. Take `gitea-db.sql` out of the dump,
   recreate the **new** database empty, load it, and run:

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09 --force --gitea-db-loaded
   ```

### See that it worked

It names missing Secrets and ends with `Restored.` Then restart the runners and look:

```bash
kubectl -n gitea rollout restart deployment/gitea-runner-base \
  deployment/gitea-runner-go deployment/gitea-runner-image
kubectl get units,tasks -A
```

A running Task reruns its round; no part is scaffolded again.

## Try it before you need it

> [!WARNING]
> Only with the chart's Gitea and no outside Secrets, or the trial merges into your real repositories. Give it its own host names, or none.

## When it doesn't work

> [!CAUTION]
> `--force` rewrites Gitea's data and drops the guard against a cluster in use. Never use it on an install people work on.

A half-done restore: fix what it names and run again with `--force`. The operator stays stopped
until it finishes.

## Next steps

- [When a node goes away](../getting-started/operations.md#when-a-node-goes-away).
