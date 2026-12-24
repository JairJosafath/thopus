# Backup and restore

`backup.sh` copies the chart's Gitea and every thopus object while agents work. `restore.sh`
brings them back on a **new** cluster with the same release, never onto an install in use. Back up nightly and before each upgrade.

![A backup's road. backup.sh copies Gitea and the thopus objects from the old cluster into a folder. restore.sh loads it onto a new cluster with the same release. Secrets are not in the folder: you make them again.](../drawings/backup-road.svg)

## Back up

Feature status: [Tested in parts](../reference/status.md). You need a clone at your release's
tag, `kubectl`, `jq` and bash 4.

> [!WARNING]
> Treat the folder as a secret: Gitea's dump holds its accounts, tokens and secret key.

```bash
deploy/dedicated/backup.sh --to "backups/$(date +%F)"
```

The folder must be new or empty. It ends with `Backed up N objects in M namespaces, Gitea: gitea-dump.tar.gz`. `Gitea: none`
means it found no Gitea and saved none, though it exits 0: name the namespace with
`--gitea-namespace`.

| Not in it | Where it comes from |
| --- | --- |
| Secrets' data: only their names | your own copies |
| A Git host outside the cluster | its own backup |
| The chart's chat homeserver | the scripts stop at it |
| Your apps' data, your settings file | you |

A nightly `cron` line, with `\%` for `%`; copy folders off the machine, delete old ones
yourself, and move the clone to the new tag after an upgrade:

```text
0 2 * * * cd /srv/thopus && deploy/dedicated/backup.sh --context my-cluster --to "/srv/backups/$(date +\%F)"
```

## Restore onto a new cluster

> [!CAUTION]
> It replaces everything in the target's Gitea. Check `kubectl config current-context` names the **new** cluster.

> [!CAUTION]
> The restored factory works at once. If the old operator still runs, stop it first, or two factories work on the same repositories.

```bash
kubectl --context OLD-CLUSTER -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

1. Check out the backup's release:

   ```bash
   VERSION=$(sed -n 's/^release: thopus-//p' backups/2026-12-09/backup.txt)
   git checkout "v${VERSION:?set it first}"
   ```

   In your settings:

   | Change before you install | So that |
   | --- | --- |
   | `gitea.persistence.size` | it is at least twice the unpacked dump |
   | `gitea.externalURL` | point its DNS name at the new cluster first, or CI goes to the old Gitea |
   | `gitea.database` | it names a **new, empty** database, or the old one is changed |

   This prints the unpacked size in bytes:

   ```bash
   gzip -dc backups/2026-12-09/gitea-dump.tar.gz | wc -c
   ```

2. Make the Secrets your settings name, then install that release on the new cluster.

3. Make your other Secrets again. The backup names them:

   ```bash
   cut -f1 backups/2026-12-09/secrets-named.tsv | sort -u
   ```

   | Secret | What to do |
   | --- | --- |
   | `claude-credentials` in `thopus-system` | add it, or set it in the UI after the restore |
   | each project's `gitea-credentials` | leave out: the restore makes new ones |
   | each project's `claude-credentials` | leave out: only the one in `thopus-system` is used |
   | in a project namespace you made by hand | `kubectl create namespace` first |

4. Restore. Loading Gitea's data has to finish within an hour:

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09
   ```

5. With a database server it stops with exit code 3. Take the SQL out of the dump, drop the
   **new** database, create it again empty, and load `gitea-db.sql` with `psql` or `mysql`:

   ```bash
   tar -xzf backups/2026-12-09/gitea-dump.tar.gz gitea-db.sql
   ```

   > [!CAUTION]
   > `--force` skips the check that protects an install in use. Make sure this is the new cluster.

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09 --force --gitea-db-loaded
   ```

### See that it worked

It names missing Secrets and ends with `Restored.` Make them, except a project's
`claude-credentials`. Then restart the runners and look:

```bash
kubectl -n gitea rollout restart deployment/gitea-runner-base \
  deployment/gitea-runner-go deployment/gitea-runner-image
kubectl get units,tasks -A
```

A running Task reruns its round; no part is scaffolded again.

## Try it before you need it

> [!WARNING]
> Only with the chart's Gitea as Git host. With GitHub or another host outside, the trial merges into your real repositories.

1. Copy your settings file. **Before you install**, change the copy: give it its own host names
   or none (`gitea.externalURL`, `gitea.ingress`, `ui.ingress`, `ui.auth.oidc`), and with
   `gitea.database` a **new, empty** database, or the trial changes your live one. Without
   `gitea.externalURL`, take `gitea.auth.oidc` out too. `install.sh`'s profile requires the host
   names and sign-in, so change them there.
2. Make a new cluster and install the same release on it with that copy.
3. Leave out the Secrets of everything outside the cluster, such as deploy targets, Linear,
   Jira and cloud accounts.
4. Restore, and see a Crew take an issue to a merged change.

## When it doesn't work

> [!CAUTION]
> `--force` rewrites Gitea's data and drops the guard against a cluster in use. Never use it on an install people work on.

A half-done restore: fix what it names and run again with `--force`. The operator stays stopped
until it finishes: started early, it would scaffold each part again over its own repository.

## Next steps

- [When a node goes away](../getting-started/operations.md#when-a-node-goes-away).
