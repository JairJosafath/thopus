# Upgrade with Helm

For people who know Kubernetes, at your own risk. With the quickstart or `install.sh`, one command does all of
this: [Upgrade and roll back](update.md). Here is the same by hand. An upgrade moves your install to a newer release. Agents that are working carry on, in the same
sandbox and round. Going back depends on how far you go.

![Three ways off a release. Back within a minor release is a helm rollback. Back across a minor release is a new cluster restored from your backup. Forward across a release that breaks the API is a new cluster too.](../drawings/which-way-back.svg)

Feature status: upgrading is [Run with stand-ins](../reference/status.md), rolling back and
crossing an API break [Not tested](../reference/status.md). Try it on a copy first if much depends on it.

## Know your two versions

You need `kubectl`, `helm`, `jq`, `curl` and a clone. Use one terminal
for the whole page.

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
VERSION=$(curl -fsSL https://api.github.com/repos/JairJosafath/thopus/releases/latest | jq -r '.tag_name | ltrimstr("v")')
echo "$INSTALLED -> $VERSION"
```

Read the [release notes](https://github.com/JairJosafath/thopus/releases) between them.
[breaks.txt](https://github.com/JairJosafath/thopus/blob/main/test/compat/breaks.txt) lists the
releases that break the API. If one is newer than `INSTALLED` and is `VERSION` or older,
**stop**: your objects would be lost. [Cross it](#cross-an-api-break). `helm upgrade` refuses it:

```text
thopus 0.32.0 is installed, and 0.33.2 is across an API break: your objects would be lost.
```

> [!WARNING]
> A tool that renders the chart outside the cluster can't see what is installed, so nothing stops it: Argo CD, or `helm template` with `kubectl apply`. There, look it up yourself. A `helm rollback` isn't checked either.

## Upgrade

> [!IMPORTANT]
> Back up first, from the new release's tag: going back over a minor release needs this backup.

```bash
git fetch --tags && git checkout "v${VERSION:?set it first}" &&
  deploy/dedicated/backup.sh --to "backups/before-${VERSION:?set it first}"
```

Go on only when it ends with `Backed up ... Gitea: gitea-dump.tar.gz`. `Gitea: none` is right
only with a Git host outside the cluster ([more](../operate/backup.md#back-up)).

Your settings belong in a file in Git. Only if you don't have one, save them: this overwrites
`values.yaml`. It holds no Secret's data unless you put it there.

```bash
helm -n thopus-system get values thopus -o yaml > values.new && mv values.new values.yaml
```

If the new release names another [Agent Sandbox
version](requirements.md#versions), apply it first
([step 1](../getting-started.md#1-install-the-factory)).

> [!IMPORTANT]
> When you move to a newer release, don't use `--reuse-values`: you would miss the new release's
> defaults, such as Gitea's version and the Agents' models. To change a setting on the release you
> already run, it is fine.

```bash
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${VERSION:?set it first}" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

An install made with `install.sh` upgrades with it, and it refuses an API break or an older
release:

```bash
deploy/dedicated/install.sh -f customer.yaml --version "${VERSION:?set it first}"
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
| A new Agent image or model | from each Task's next run. [`after v0.34.1`](../reference/status.md), an Agent without an image gets the new release's |
| A lower `maxRounds` | running Tasks too |
| The agents' accounts in Gitea | stay in use, with nothing to do. Where two parts had one between them, one of them gets its own. One that thopus didn't make [waits for you](../help/troubleshooting.md#an-agents-name-is-taken-in-gitea), [`after v0.34.1`](../reference/status.md) |
| The agents' access of a part you delete or move | ends on the Git host, for parts from before too, [`after v0.34.1`](../reference/status.md). For a part you deleted earlier, [delete the account yourself](../help/troubleshooting.md#a-deleted-parts-agents-are-still-on-the-git-host) |
| A project's chat | carries on, with nothing to do. Its people count for the homeserver or Slack workspace it is on at the upgrade, [`after v0.34.1`](../reference/status.md) |
| The planners' repositories, `problem-<name>` | stay in use, with nothing to do. Where thopus didn't make that one for the Problem, the Problem plans in a new one of its own, named in its `status.repositoryURL`, [`after v0.34.1`](../reference/status.md) |
| Approval rules | hold for tasks started by hand too, those under way included: one may now [wait for a person](../guides/approvals.md#answer-a-change-that-waits), or merge on green checks where a rule says so. A crew you wrote yourself without rules has its app's, [`after v0.34.1`](../reference/status.md) |
| Making a crew, or naming who reviews, verifies or triages | takes the right to [change settings](../operate/access.md), [`after v0.34.1`](../reference/status.md) |
| Changing by hand what a change must pass: a part's Standard, checks, Git host, type or templates, or an app's Git host | takes the right to [change settings](../operate/access.md), also for who may act, [`after v0.34.1`](../reference/status.md) |
| Changing a Standard with `kubectl` | who may only act changes its `template.ref`. The rest takes the right to make Standards or to [change settings](../operate/access.md), [`after v0.34.1`](../reference/status.md) |
| Changing by hand where an app's stored tokens go: the repository or token of `releases` and `publishReleases`, a source of `requestSources`, the Secret of an AlertSource, the account of a TestEnvironment | takes the right to [change settings](../operate/access.md#let-people-change-settings), also for who may act. The other fields, and taking one away, stay as they were, [`after v0.34.1`](../reference/status.md) |
| A part split from another, or merged with one, after the upgrade | keeps the [rules the old part's crew had](../advanced/rules.md#other-rules-for-one-part), so more of its changes may wait for you. Take them away on the crew's page. Parts from before stay as they are, [`after v0.34.1`](../reference/status.md) |
| New Standard versions | a pull request per part, which thopus merges |
| Your own objects | keep working |
| The projects' organizations on the built-in Gitea | stay in use, with nothing to do. One that the install didn't make [waits for your word](../operate/gitea.md#an-organization-has-the-name-already), [`after v0.34.1`](../reference/status.md) |
| The UI on `localhost`, from v0.34.1 or older | [asks for a sign-in](../operate/access.md#for-yourself-alone) before it changes anything. `ui.auth.account.enabled: false` keeps the old way, but a crew's page then only shows where its releases go |
| The chart's Agents, catalog and Git hosts | fields the chart sets go back: change them in your settings. What you chose in the UI stays, [`after v0.34.1`](../reference/status.md) |
| Agent `designer`, which older charts made | stays, on its old image. Nothing uses it: `kubectl -n webshop delete agent designer`, unless a crew of yours names it |

## Change a setting

Edit your file ([all values](../../dist/chart/values.yaml)). It must hold **all** your
settings: with no file yet, save them first with `helm get values`, as above. Apply it at the
version you have.

> [!WARNING]
> Your file may have each top-level key, such as `ui:` or `gitea:`, only once. Put new lines under the one you have. With two, Helm silently drops the first: your database, host name or sign-in goes with it.

```bash
INSTALLED=$(helm -n thopus-system list --filter '^thopus$' -o json | jq -r '.[0].chart | ltrimstr("thopus-")')
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "${INSTALLED:?set it first}" \
  -n thopus-system -f values.yaml --wait --timeout 10m
```

With `install.sh`, edit `customer.yaml` and run it again from a clone at the installed
release's tag. A new project is a setting: add its name to `gitea.projects`.

## Pause the work first

You don't have to. To run nothing during an upgrade, pause each app, then wait until no Task
runs. `false` in place of `true` resumes. Pause a crew you made yourself the same way:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"paused":true}}'
kubectl -n webshop get tasks
```

## Roll back

> [!WARNING]
> A newer Gitea changes its database, and an older one may refuse it. Have the backup at hand.

> [!CAUTION]
> Across a minor release, don't `helm rollback`: the older version drops new fields. Restoring loses all work since the backup. Make a new cluster, [restore onto it](../advanced/restore.md#onto-a-new-cluster), and keep the old one until you have copied what you need.

Only within a minor release (`X.Y.2` to `X.Y.1`), look at the revisions first:

```bash
helm -n thopus-system history thopus
```

Set `REVISION` to the last revision with the old version in `CHART` and a `STATUS` other than
`failed`, such as `REVISION=3`. Always give the number: without it, a second run goes forward
again.

```bash
helm -n thopus-system rollback thopus "${REVISION:?set it first}" --wait --timeout 10m
```

An install made with `install.sh` also runs the old release's `install.sh`, from its tag.

## Cross an API break

[Back up](../operate/backup.md#back-up) with `backup.sh` from the **new** release's tag. Copy
your settings and make the changes in
[step 1 of the restore](../advanced/restore.md#onto-a-new-cluster) first: with
`gitea.database`, name a **new, empty** database, or the new Gitea changes the old one. Then
install the new release on a new cluster with that copy, and follow the notes. Keep the old
cluster until the new one works. With a Git host outside, stop the old operator first:

```bash
kubectl --context OLD-CLUSTER -n thopus-system scale deployment thopus-controller-manager --replicas=0
```

The new cluster has no older thopus, so the chart lets the install through. If you brought
an install over by hand on its **own** cluster, say which break you crossed. It doesn't cover
a later one, and `install.sh` still refuses:

```yaml
upgrade:
  crossedBreak: v0.33.0
```

### Notes for v0.33.0

v0.33.0 replaced the old kinds with [Problem](../getting-started/problems.md) and Unit. What
you keep is everything in Gitea; point DNS at the new cluster **before step 3**, or its CI fetches from the old Gitea. Name the backup `backups/before-0.33`, then:

1. Drop the objects from a copy of it:

   ```bash
   cp -r backups/before-0.33 backups/gitea-only
   jq '.items = []' backups/before-0.33/objects.json >backups/gitea-only/objects.json
   ```

2. Run `deploy/dedicated/restore.sh --from backups/gitea-only`, following
   [steps 3 to 5](../advanced/restore.md#onto-a-new-cluster) and both cautions above step 1.
3. Describe each app again, with a Unit that [adopts](../guides/adopt.md) each repository, and a Crew
   per Unit. Open issues are taken up again.
4. Apply Agents and GitProviders you made by hand from `objects.json`, each once
   `kubectl apply --dry-run=server` accepts it.

Tasks that were running don't come over. Their branches are in Gitea.

## When it doesn't work

| What you see | What to do |
| --- | --- |
| `helm upgrade` times out | `kubectl describe pod` in `thopus-system` and `gitea` |
| `helm upgrade` says `is across an API break` | nothing was changed: [cross it](#cross-an-api-break) |
| Job `seed` failed, and its log says `the seed didn't make it` | [say whether to use the organization](../operate/gitea.md#an-organization-has-the-name-already) |
| `install.sh` refuses | it names why and changed nothing |
| Gitea doesn't start after a rollback | [restore the backup](../advanced/restore.md#onto-a-new-cluster) |

## Next steps

- [Back up and restore](../operate/backup.md): before you need it.
- [Verify and mirror](../getting-started/dedicated.md#verify-and-mirror): check the new release.
