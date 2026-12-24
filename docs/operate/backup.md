# Back up and restore

`backup.sh` copies an install while its agents work: the whole of the chart's Gitea,
and every thopus object with its status. `restore.sh` brings that back on a **new**
cluster. Make a backup every night, and before each upgrade.

> **Status:** each half is tested, against a real Gitea and a test API server. No
> whole restore on a real cluster is on record.
> [What the levels mean](../reference/status.md)

## What you need

- A clone of the repository at your release's tag, because both scripts are in it.
- `kubectl` for the cluster, `jq`, and bash 4 or later. The bash that macOS brings is
  older: install a newer one first.
- Room for the backup. Most of it is Gitea's data.

## Back up

```bash
deploy/dedicated/backup.sh --to "backups/$(date +%F)"
```

The directory must be new or empty. Agents and people can go on working.
`--namespace`, `--gitea-namespace` and `--context` name other namespaces, or another
cluster than the current one.

**See that it worked.** A good run ends with these two lines, with your numbers for
`N` and `M`:

```text
backup.sh: Backed up N objects in M namespaces, Gitea: gitea-dump.tar.gz, to backups/2026-12-09
backup.sh: No Secret's data is in it: bring back the ones in backups/2026-12-09/secrets-named.tsv before restore.sh
```

`Gitea: none` means that it found no Gitea in the cluster. The directory has these
files:

| File | What is in it |
| --- | --- |
| `gitea-dump.tar.gz` | Everything in the chart's Gitea: repositories, issues, pull requests, packages, images and its database. |
| `objects.json` | Every thopus object with its status. |
| `namespaces.json` | The namespaces they live in. |
| `secrets-named.tsv` | The **names** of the Secrets that the objects need. |
| `secrets-present.tsv` | The **names** of the Secrets that were there. |
| `backup.txt` | When, from which cluster and which release. |

**No Secret's data from the cluster is in a backup.** Keep your own copies of the
ones you made. **And treat the backup itself as a secret:** Gitea's dump holds its
accounts, its tokens and its secret key.

What isn't in it:

- a Git host outside the cluster (`gitea.enabled: false`): back that up where it
  runs;
- the chart's own chat homeserver (`chat.homeserver`): both scripts stop at an
  install that has one. A Chat on a homeserver elsewhere is copied like any other
  object;
- your apps and their data;
- your settings file: keep it in Git.

### Do it every night

The script writes to a directory and does no more. When it runs, and where the copy
goes, is yours to arrange. With `cron`, on a machine that has the clone and reaches the
cluster, this line makes a backup at 02:00. Replace the folder, the context and the
place:

```text
0 2 * * * cd /srv/thopus && deploy/dedicated/backup.sh --context my-cluster --to "/srv/backups/$(date +\%F)"
```

`cron` needs the `\` before `%`. A run that fails ends with an exit code other than 0,
and prints why. Copy each directory off that machine, and delete the old ones
yourself. After an upgrade, move the clone to the new tag.

## Restore onto a new cluster

A restore goes onto a **new** install of the **same release**. It isn't a way to
turn back the clock on an install that is in use.

> [!CAUTION]
> **It replaces everything in the target's Gitea** with what is in the backup.
> Check that `kubectl config current-context` names the new cluster.
>
> **The restored factory starts to work at once,** on everything its objects name.
> With a Git host, deploy targets, Linear, Jira or test machines **outside** the
> cluster, two factories would then work on the same ones. If the old operator
> still runs, stop it before you restore:
> `kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0`,
> on the old cluster.

1. **Look up the release** in the backup, and go to its tag. This example's
   backup is in `backups/2026-12-09`:

   ```bash
   VERSION=$(sed -n 's/^release: thopus-//p' backups/2026-12-09/backup.txt)
   echo "$VERSION"
   git checkout "v$VERSION"
   ```

2. **Install that release** on the new cluster with the same settings file, as
   you installed the old one: [with Helm](../getting-started.md), or
   [with `install.sh`](../getting-started/dedicated.md#the-install). First make
   the Secrets that the settings file names, such as the sign-in clients' secrets,
   a database password and pull secrets.

   Set `gitea.persistence.size` to at least twice the size of the unpacked dump
   (`gzip -dc backups/2026-12-09/gitea-dump.tar.gz | wc -c`): the restore holds
   two copies on that volume for a while.

   **The settings file names your hosts.** With `gitea.externalURL` set, CI on the
   new cluster fetches from that address. Point its DNS name at the new cluster
   before you run the restore, or CI goes to the old Gitea.

   **With a database server** (`gitea.database`), first make a new, empty database,
   and name that one in the settings file. With the old name, the new Gitea connects
   to the old install's live database and changes it.

3. **Make your Secrets again**, from where they came from. The backup names them:

   ```bash
   cut -f1 backups/2026-12-09/secrets-named.tsv | sort -u
   ```

   - Add `claude-credentials` in `thopus-system`. Where people set the model key
     in the UI, they can set it there after the restore.
   - Leave out each project's `gitea-credentials`: the restore makes new ones.
   - Leave out each project's `claude-credentials`, such as
     `webshop/claude-credentials`. The list has it because the Agents name it, but
     only the one in `thopus-system` is used.
   - A project's namespace that you once made by hand isn't there yet. Make it
     first, with `kubectl create namespace`.

4. **Restore:**

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09
   ```

   It stops the operator and Gitea, loads Gitea's data, puts the objects back
   with their status, and starts both again. Loading Gitea's data has to finish
   within an hour, because the pod that does it ends then.

5. **With a database server**, it stops half-way, with exit code 3, and the
   operator and Gitea stay down. Take the SQL out of the backup:

   ```bash
   tar -xzf backups/2026-12-09/gitea-dump.tar.gz gitea-db.sql
   ```

   The new Gitea has already made its tables. Drop the **new** database, create it
   again empty, and load `gitea-db.sql` into it with `psql` or `mysql`. Then run
   the script again. `--force` skips the check that protects an install in use, so
   make sure again that this is the new cluster:

   ```bash
   deploy/dedicated/restore.sh --from backups/2026-12-09 --force --gitea-db-loaded
   ```

How long it takes depends mostly on the size of Gitea's dump, which crosses the
network once on the way out and once on the way in. The objects take a few
seconds per hundred.

### See that it worked

The script names each Secret that is still missing, and ends with:

```text
restore.sh: Restored. Check: kubectl get units,tasks --all-namespaces
```

Make the missing Secrets, except a project's `claude-credentials`. Whatever waits for
one goes on by itself.

Restart the shared CI runners, which the restored Gitea doesn't know yet (leave
out one that you turned off):

```bash
kubectl -n gitea rollout restart deployment/gitea-runner-base \
  deployment/gitea-runner-go deployment/gitea-runner-image
```

Then:

```bash
kubectl get units,tasks -A
kubectl get gitproviders -A \
  -o custom-columns='PROJECT:.metadata.namespace,NAME:.metadata.name,LOGIN:.status.operatorLogin,ACCESS:.status.conditions[?(@.type=="AgentAccess")].status'
```

Open Gitea and look for your newest issue. Then let a Crew take an issue to a
merged change.

A Task that was running at the time of the backup runs its round again. A Unit
isn't made a second time, and nothing is pushed to its repository.

## Try it before you need it

Make a new cluster, install the same release, make the Secrets, restore, and see
a Crew take an issue to a merged change. Then you also know how long it takes.

> [!WARNING]
> Do this only when your Git host is the chart's own Gitea, and leave out the
> Secrets of everything outside the cluster, such as deploy targets, Linear, Jira
> and cloud accounts. With GitHub or another Git host outside, the trial would
> merge into your real repositories.
>
> Give the trial its own host names: in a copy of the settings file, change or
> remove `gitea.externalURL`, `gitea.ingress`, `ui.ingress` and `ui.auth.oidc`.
> Without `gitea.externalURL`, take `gitea.auth.oidc` out too, which needs it.
> With `install.sh`, change them: its profile requires them.

`make test-backup-gitea`, in a clone, tries Gitea's half on your machine without
a cluster.

## When it doesn't work

**The restore stopped half-way.** Fix what it names and run the same command with
`--force`. Every step is safe to run again. Without `--force` it refuses a cluster
that already has Units, which protects an install in use.

`--force` takes that protection away, and Gitea's data on that cluster is replaced
again. **Never use it on an install that people work on.**

Until it has finished, the operator stays stopped on purpose: started too early,
it would scaffold each Unit again over its own repository.

**`backup.sh` stops at a chat homeserver.** The install runs the chart's own
(`chat.homeserver`), and its rooms can't be copied yet. Turn it off, or copy its
volume by other means.

**You want the old release's objects on a newer one,** across a release that breaks the
API. That isn't a restore, because the old objects don't fit. See
[Cross an API break](../install/upgrade.md#cross-an-api-break).

## Next steps

- [When a node goes away](node-loss.md): lose less, so that you need the backup less.
- [Upgrade and roll back](../install/upgrade.md): the backup comes first there too.
