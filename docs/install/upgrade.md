# Upgrade and roll back

Move an install to a new release, [change one of its settings](#change-a-setting), or
[go back](#roll-back). Agents that are working carry on through an upgrade, in the
same sandbox and the same round, so there is no need to wait for a quiet moment.

> **Status:** the release check upgrades a test cluster from the release before, for
> every minor release. No test covers a whole `helm rollback` or a move across an
> API break: try those on a copy first if much depends on it.
> [What the levels mean](../reference/status.md)

## What you need

- `kubectl`, `helm`, `jq` and `curl`, with the rights that the install needed.
- A clone of the repository.
- bash 4 or later for `backup.sh`. The one that macOS brings is older.

## Know your two versions

What is installed, and the newest release:

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
VERSION=$(curl -fsSL https://api.github.com/repos/JairJosafath/thopus/releases/latest | jq -r '.tag_name | ltrimstr("v")')
echo "$INSTALLED -> $VERSION"
```

It prints the two, such as `0.33.1 -> 0.33.2`.

Read the [release notes](https://github.com/JairJosafath/thopus/releases) of
the versions between them.

A release can break the API, the form of the objects that you write, with no way to
convert what you have. No install upgrades to or past these:

| Release | What changed | How to cross it |
| --- | --- | --- |
| v0.33.0 | Problem and Unit replace the older kinds | [Notes for v0.33.0](#notes-for-v0330) |

If one is newer than `INSTALLED` and not newer than `VERSION`, stop here and
follow [Cross an API break](#cross-an-api-break).
[breaks.txt](https://github.com/JairJosafath/thopus/blob/main/test/compat/breaks.txt)
on main has the newest list.

## Upgrade

1. **Back up.** Going back over a minor release needs this backup. Take it from
   a clone at the new release's tag:

   ```bash
   git fetch --tags && git checkout "v$VERSION"
   deploy/dedicated/backup.sh --to "backups/before-$VERSION"
   ```

   It ends by saying how many objects it saved, and where.
   [Back up and restore](../operate/backup.md) says what is in it.

2. **Save your settings** in a file, if you don't have one yet. Keep it in Git:
   it is what your install is. It holds the names of Secrets, and holds no
   Secret's data unless you put it there:

   ```bash
   helm -n thopus-system get values thopus -o yaml > values.yaml
   ```

3. **Agent Sandbox.** The chart doesn't bring it. If the new release's
   [Compatibility](../reference/compatibility.md#what-it-runs-on) names another
   version than you installed, first run the two commands of
   [Install with Helm, step 1](../getting-started.md#1-install-the-factory) from
   the new release's guide. `install.sh` does this itself.

4. **Upgrade:**

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
     -n thopus-system -f values.yaml --wait --timeout 10m
   ```

   An install made with `deploy/dedicated/install.sh` upgrades with that same
   script instead, which also refuses an API break and an older release:

   ```bash
   deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
   ```

> [!IMPORTANT]
> Don't upgrade with `--reuse-values`. It keeps the old chart's defaults next
> to your own settings, so you miss the new release's: the version of Gitea,
> the templates, the Agents' models. A file has only what you chose.

## See that it worked

`install.sh` checks this itself: it ends with `thopus ... is installed and answers`,
or names what failed. After `helm upgrade`, look yourself:

1. Every Deployment is ready:

   ```bash
   kubectl -n thopus-system get deployments
   kubectl -n gitea get deployments
   ```

2. Every GitProvider has a login, and `ACCESS` is `True`:

   ```bash
   kubectl get gitproviders -A \
     -o custom-columns='PROJECT:.metadata.namespace,NAME:.metadata.name,LOGIN:.status.operatorLogin,ACCESS:.status.conditions[?(@.type=="AgentAccess")].status'
   ```

3. Open the UI, and see a Crew take an issue as before.

If something isn't right, see [When it doesn't work](#when-it-doesnt-work).

## What happens to work that is going on

**A running Task carries on**, in the same sandbox and the same round:

- Its state is in the cluster, so the new operator picks it up. It also reads
  the result of a run that ended while no operator was there.
- A sandbox is never changed under a running agent, and keeps its Git token.
- When Gitea restarts on a new image, a sandbox waits for it for about five
  minutes. A run that still can't reach it runs again, and that doesn't use up
  one of the Task's rounds.

**What changes at once:**

- A new Agent image or model applies from each Task's next run.
- A lower `maxRounds` applies to running Tasks too. A Task that is at the limit
  fails if its round isn't accepted.
- New versions of the Standards arrive as a pull request in each Unit's
  repository, which the operator opens and merges. A Task that is working in
  that repository merges `main` once more.

**What stays yours:**

- Objects that you wrote keep working. Write them at `factory.thopus.io/v1beta1`,
  the one version served. Within one version of the API, a release
  never removes or renames a field and never refuses what it took before
  ([Compatibility](../design.md#compatibility)).
- In the chart's own Agents, catalog and GitProviders, a field that the chart
  doesn't set stays as you changed it, such as an Agent's `env`. A field that
  the chart sets goes back to the chart's value, such as `image` or `model`.
  Change those in your settings file (`agents.*`, `catalog.*`), or set
  `agents.enabled` or `catalog.enabled` to `false` and keep your own.
- An object that the chart no longer makes stays until you delete it.

## Change a setting

A setting is changed in the same way as a version, at the version you have.
[The chart's values](../../dist/chart/values.yaml) lists them all, and
[the operator's flags](../reference/commands/operator.md) are what they set.
To change one:

1. Save your settings, as in step 2 above, and edit `values.yaml`.
2. Apply it:

   ```bash
   helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
     -n thopus-system -f values.yaml --wait --timeout 10m
   ```

With `install.sh`, edit `customer.yaml` and run it again from a clone at the
installed release's tag.

To undo it, put the old value back and apply again, or
[roll back](#roll-back).

**A new project** is a setting too: add its name to `gitea.projects`. The
chart makes its namespace, its organization in Gitea, its catalog and its
Agents.

## Pause the work first

You don't have to. If you want nothing running during an upgrade, pause each
Problem, which pauses the Crews it made. Use **Pause** on its card in the UI,
or `kubectl`:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"paused":true}}'
```

Pause a Crew that you made yourself in the same way, or with **Pause crew** on its
page when the UI's actions are on:

```bash
kubectl -n webshop patch crew orders-cli --type merge -p '{"spec":{"paused":true}}'
```

A paused Crew starts no issue, but Tasks that already started run to their end.
The Problem counts them down until it says `Paused; nothing is running`:

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.conditions[?(@.type=="Paused")].message}'; echo
kubectl -n webshop get tasks
```

To go on, patch it with `false`, or use **Resume**. A Problem resumes only the
Crews that it paused itself; one that you paused by hand stays paused.

## Roll back

How you go back depends on how far. Compare the first two numbers of both
versions.

### Within a minor release

From `X.Y.2` to `X.Y.1`, for example. A patch release only fixes things, so
nothing that your objects hold is lost. The rollback takes the CRDs back too.

**If the newer release brought a newer Gitea, a rollback may not be enough.** Gitea
changes its database when it starts on a new version, and an older Gitea can
refuse that database. Have the backup from before the upgrade at hand: if
Gitea's pod doesn't start after the rollback, restore it
[as below](#across-a-minor-release).

```bash
helm -n thopus-system history thopus
helm -n thopus-system rollback thopus --wait --timeout 10m
```

This goes back to the revision before. For an older one, add its number from
the history: `rollback thopus 3`. Then [check it](#see-that-it-worked).

For an install made with `install.sh`, go to the old release's tag in your clone
and run its `install.sh` too, which checks the install.

### Across a minor release

From `X.2` to `X.1`, for example. Don't use `helm rollback` here: a newer minor
can add fields, and the older one drops them from your objects.

> [!CAUTION]
> Going back this way loses all work since the backup: issues, pull requests,
> merged code and Tasks. Keep the old cluster until you have copied what you
> need from it.

Make a new cluster, and follow
[Restore onto a new cluster](../operate/backup.md#restore-onto-a-new-cluster) with
the backup you took before the upgrade. It installs the old release, and says
when to stop the operator on the old cluster.

## Cross an API break

Some releases change the API with no way to convert your objects.
[breaks.txt](../../test/compat/breaks.txt) lists each one, why, and where its
notes are. You move to a new cluster instead:

1. Back up the old install, with `backup.sh` from a clone at the **new** release's tag.
   The notes below call the backup `backups/before-0.33`. Keep the old cluster until the
   new one works. If your Git host is outside the cluster, stop the old operator before
   step 2, so that two factories don't work on the same repositories:
   `kubectl -n thopus-system scale deployment thopus-controller-manager --replicas=0`.
2. Make a new cluster and install the new release on it, with the same settings
   file.
3. Bring the work over as that break's notes say.
4. [Check the new install](#see-that-it-worked), point your DNS names at it,
   and only then take the old cluster down.

### Notes for v0.33.0

v0.33.0 replaced the kinds that described software with
[Problem](../getting-started/problems.md) and Unit. Old objects aren't
converted. What you keep is everything in Gitea: repositories, issues, pull
requests and packages.

1. Copy the backup without its objects, so that only Gitea's data is restored:

   ```bash
   cp -r backups/before-0.33 backups/gitea-only
   jq '.items = []' backups/before-0.33/objects.json >backups/gitea-only/objects.json
   ```

2. Restore that copy onto the new install, from the **new** release's tag, with
   `deploy/dedicated/restore.sh --from backups/gitea-only`. Of the
   [restore's steps](../operate/backup.md#restore-onto-a-new-cluster), read the
   warnings and do steps 3 to 5 only. Your settings file
   already made the Projects, the Agents, the catalog and the GitProviders.
3. Describe your software again: a Problem for each software system, and for
   each container a Unit that **adopts** its repository with `spec.adopt`
   ([Bring a repository you already have](../adopt.md)). Such a Unit writes
   nothing to `main`. Then make a Crew for each Unit, with `spec.unitRef`. The
   open issues are still in Gitea, and the Crew takes them.
4. Agents and GitProviders that you made by hand are in the backup's
   `objects.json`. Apply each one again once
   `kubectl apply --dry-run=server` accepts it.

Tasks that were running on the old cluster don't come over. Their branches are
in Gitea, and the new Crews take their issues again.

## When it doesn't work

- **`helm upgrade` times out.** `kubectl -n thopus-system get pods` and
  `kubectl -n gitea get pods` show which pod isn't ready, and
  `kubectl describe pod` says why.
- **`install.sh` refuses.** It names the reason, such as an API break or an older
  release, and has changed nothing.
- **Gitea doesn't start after a rollback.** The older Gitea refuses the newer one's
  database: [restore the backup](#across-a-minor-release).

[Troubleshooting](../getting-started/troubleshooting.md) has the rest.

## Next steps

- [Back up and restore](../operate/backup.md): run the backup on a schedule, and try a
  restore before you need one.
- [Verify and mirror](verify.md): check a new release's signatures before you install
  it.
- [Compatibility](../reference/compatibility.md): what thopus runs on, before you
  upgrade the cluster itself.
