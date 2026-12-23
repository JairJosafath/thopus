# Back up and restore

Copy an install while it runs, and bring it back on a new cluster. Two scripts
do it, and they work for every install, however it was made.

You need a clone of the repository at your release's tag, `kubectl` for the
cluster, `jq`, and bash 4 or later. The bash that macOS brings is older: install
a newer one first.

## Back up

```bash
deploy/dedicated/backup.sh --to "backups/$(date +%F)"
```

The directory must be new or empty. Agents and people can go on working.

**See that it worked.** The last lines say how many objects were saved, and
where. The directory has these files:

| File | What is in it |
| --- | --- |
| `gitea-dump.tar.gz` | Everything in the chart's Gitea: repositories, issues, pull requests, packages, images and its database. |
| `objects.json` | Every thopus object with its status. |
| `namespaces.json` | The namespaces they live in. |
| `secrets-named.tsv` | The **names** of the Secrets that the objects need. |
| `secrets-present.tsv` | The **names** of the Secrets that were there. |
| `backup.txt` | When, from which cluster and which release. |

> [!IMPORTANT]
> - **No Secret's data from the cluster is in a backup.** Keep your own copies
>   of the ones you made.
> - **Treat the backup itself as a secret.** Gitea's dump holds its accounts,
>   its tokens and its secret key.
> - **The script only writes to a directory.** Copying it to another place, and
>   running it every night, are yours to arrange.

What isn't in it:

- a Git host outside the cluster (`gitea.enabled: false`): back that up where it
  runs;
- the chart's own chat homeserver (`chat.homeserver`): both scripts stop at an
  install that has one. A Chat on a homeserver elsewhere is copied like any other
  object;
- your apps and their data;
- your settings file: keep it in Git.

`--namespace`, `--gitea-namespace` and `--context` name other namespaces and
another cluster than the current one.

## Restore onto a new cluster

A restore goes onto a **new** install of the **same release**. It isn't a way to
turn back the clock on an install that is in use.

> [!CAUTION]
> A restore replaces everything in the target's Gitea with what is in the
> backup. Check that `kubectl config current-context` names the new cluster.

> [!CAUTION]
> The restored factory starts to work at once, on everything its objects name.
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

   > [!CAUTION]
   > **The settings file names your hosts.** With `gitea.externalURL` set, CI on
   > the new cluster fetches from that address. Point its DNS name at the new
   > cluster before you run the restore, or CI goes to the old Gitea.

   > [!CAUTION]
   > **With a database server** (`gitea.database`), first make a new, empty
   > database, and name that one in the settings file. With the old name, the new
   > Gitea connects to the old install's live database and changes it.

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

The script ends with `Restored`, and names each Secret that is still missing.
Make those, except a project's `claude-credentials`; whatever waits for one goes
on by itself.

Restart the shared CI runners, which the restored Gitea doesn't know yet (leave
out one that you turned off):

```bash
kubectl -n gitea rollout restart deployment/gitea-runner-base deployment/gitea-runner-go deployment/gitea-runner-image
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

### If it fails half-way

Fix what it names and run the same command with `--force`. Every step is safe to
run again. Without `--force` it refuses a cluster that already has Units, which
protects an install in use.

> [!CAUTION]
> `--force` takes that protection away, and Gitea's data on that cluster is
> replaced again. Never use it on an install that people work on.

Until it has finished, the operator stays stopped on purpose: started too early,
it would scaffold each Unit again over its own repository.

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

## What has been tested

Tests dump a real Gitea and load it into a fresh one, put objects back against a
real API server, and check what the scripts refuse. Nobody has recorded a whole
restore onto a real cluster. That is one more reason to try yours.

An upgrade across an API break isn't a whole restore: the old objects don't fit
the new release. See
[Cross an API break](../install/upgrade.md#cross-an-api-break).

## Next

- [When a node goes away](node-loss.md)
- [Upgrade and roll back](../install/upgrade.md)
