# Upgrade and roll back

An upgrade moves your install to a newer release. Agents that are working carry on, in the same
sandbox and round. Going back depends on how far you go.

![Three ways off a release. Back within a minor release is a helm rollback. Back across a minor release is a new cluster restored from your backup. Forward across a release that breaks the API is a new cluster too.](../drawings/which-way-back.svg)

Feature status: upgrading is [Run with stand-ins](../reference/status.md), rolling back
[Not tested](../reference/status.md). Try it on a copy first if much depends on it.

## Know your two versions

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
VERSION=$(curl -fsSL https://api.github.com/repos/JairJosafath/thopus/releases/latest | jq -r '.tag_name | ltrimstr("v")')
echo "$INSTALLED -> $VERSION"
```

Read the [release notes](https://github.com/JairJosafath/thopus/releases) between them.
[breaks.txt](https://github.com/JairJosafath/thopus/blob/main/test/compat/breaks.txt) lists the
releases that break the API; if one lies between, [cross it](#cross-an-api-break).

## Upgrade

> [!IMPORTANT]
> Back up first, from the new release's tag: going back over a minor release needs this backup.

```bash
git fetch --tags && git checkout "v$VERSION"
deploy/dedicated/backup.sh --to "backups/before-$VERSION"
```

Your settings belong in a file in Git. Only if you don't have one, save them: this overwrites
`values.yaml`. It holds no Secret's data unless you put it there.

```bash
helm -n thopus-system get values thopus -o yaml > values.yaml
```

If the new release names another [Agent Sandbox
version](requirements.md#versions), apply it first
([step 1](../getting-started.md#1-install-the-factory)).

> [!IMPORTANT]
> Don't use `--reuse-values`: you would miss the new release's defaults, such as Gitea's version and the Agents' models.

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

An install made with `install.sh` upgrades with it, and it refuses an API break or an older
release:

```bash
deploy/dedicated/install.sh -f customer.yaml --version "$VERSION"
```

## See that it worked

```bash
kubectl -n thopus-system get deployments
kubectl -n gitea get deployments
kubectl get gitproviders -A \
  -o custom-columns='PROJECT:.metadata.namespace,NAME:.metadata.name,LOGIN:.status.operatorLogin,ACCESS:.status.conditions[?(@.type=="AgentAccess")].status'
```

Every Deployment is ready, and every GitProvider has a login and `ACCESS` `True`.

## What happens to work that is going on

| Thing | After the upgrade |
| --- | --- |
| A running Task | carries on; a sandbox waits about five minutes for a restarting Gitea, and a rerun uses no round |
| A new Agent image or model | from each Task's next run |
| A lower `maxRounds` | running Tasks too |
| New Standard versions | a pull request per part, which thopus merges |
| Your own objects | keep working |
| The chart's Agents and catalog | fields the chart sets go back: change them in your settings |

## Change a setting

Edit your file ([all values](../../dist/chart/values.yaml)). It must hold **all** your
settings: with no file yet, save them first with `helm get values`, as above. Apply it at the
version you have. An empty `INSTALLED` would take the newest release.

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$INSTALLED" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

With `install.sh`, edit `customer.yaml` and run it again from a clone at the installed
release's tag. A new project is a setting: add its name to `gitea.projects`.

## Pause the work first

You don't have to. To run nothing during an upgrade, pause each app, then wait until no Task
runs:

```bash
# false resumes; pause a crew you made yourself the same way
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"paused":true}}'
kubectl -n webshop get tasks
```

## Roll back

> [!WARNING]
> A newer Gitea changes its database, and an older one may refuse it. Have the backup at hand.

> [!CAUTION]
> Across a minor release, don't `helm rollback`: the older version drops new fields. Restoring loses all work since the backup. Make a new cluster, [restore onto it](../operate/backup.md#restore-onto-a-new-cluster), and keep the old one until you have copied what you need.

Only within a minor release (`X.Y.2` to `X.Y.1`), look at the revisions first:

```bash
helm -n thopus-system history thopus
```

Then go back one, or add a revision number to go further:

```bash
helm -n thopus-system rollback thopus --wait --timeout 10m
```

An install made with `install.sh` also runs the old release's `install.sh`, from its tag.

## Cross an API break

[Back up](../operate/backup.md#back-up) with `backup.sh` from the **new** release's tag, install
that release on a new cluster with your settings, and follow the notes. Keep the old cluster
until the new one works. With a Git host outside, stop the old operator first:

```bash
kubectl --context OLD-CLUSTER -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

### Notes for v0.33.0

v0.33.0 replaced the old kinds with [Problem](../getting-started/problems.md) and Unit. What
you keep is everything in Gitea; point DNS at the new cluster once it works. Name the backup `backups/before-0.33`, then:

1. Drop the objects from a copy of it:

   ```bash
   cp -r backups/before-0.33 backups/gitea-only
   jq '.items = []' backups/before-0.33/objects.json >backups/gitea-only/objects.json
   ```

2. Run `deploy/dedicated/restore.sh --from backups/gitea-only`, following
   [steps 3 to 5](../operate/backup.md#restore-onto-a-new-cluster) and their warnings.
3. Describe each app again, with a Unit that [adopts](../adopt.md) each repository, and a Crew
   per Unit. Open issues are taken up again.
4. Apply Agents and GitProviders you made by hand from `objects.json`, each once
   `kubectl apply --dry-run=server` accepts it.

Tasks that were running don't come over. Their branches are in Gitea.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `helm upgrade` times out | `kubectl describe pod` in `thopus-system` and `gitea` |
| `install.sh` refuses | it names why and changed nothing |
| Gitea doesn't start after a rollback | [restore the backup](../operate/backup.md#restore-onto-a-new-cluster) |

## Next steps

- [Back up and restore](../operate/backup.md): before you need it.
- [Verify and mirror](../getting-started/dedicated.md#verify-and-mirror): check the new release.
