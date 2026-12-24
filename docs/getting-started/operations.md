# Day-to-day checks

The agents of a thopus factory work through the night, and they stop without a sound: at
a token that expired, a red `main`, or a question that only you can answer. These five
checks, once a week, find all three.
The examples use the project `webshop`; put your own in its place.

## What you need

- thopus installed, and `kubectl` on its cluster. For a factory that the
  [quickstart](quickstart.md) made, first run `export KUBECONFIG=~/.thopus/kubeconfig`.
- Or the UI: its page *Health* shows checks 1 and 3, *Decisions* shows check 2, and
  *Cost & performance* helps with check 4.

![The Health page: four things that are stuck with their fixes, and the agent slots, 2 of 2 in use](../guides/images/health.webp "What is stuck comes first, each with its fix. Below it, how many agents work. Demo data.")

## Each week

### 1. Is the factory itself up?

```bash
kubectl -n thopus-system get deployments
kubectl -n gitea get deployments
```

**Normal:** in each line, the two numbers under `READY` are the same.

**If not:** `kubectl -n gitea get pods` names the pod, and `kubectl -n gitea describe pod
NAME` says why. [Troubleshooting](troubleshooting.md#the-install) has the usual reasons.

### 2. Does something wait for you?

```console
$ kubectl -n webshop get problems
NAME               DISPLAY NAME    PHASE         ROUND   SUGGESTIONS   FAILED   NEEDS YOU   RELEASES   AGE
gift-cards                         Planned       1                                                     3h
loyalty-points                     NeedsInput    1                                                     50m
product-feedback                   Planned       2                              2                      2d
webshop            Webshop         Planned       3       2                      1           v0.2.0     3h
```

This is demo data, with some rows left out. A Problem is one app, in your words.

**Normal:** `SUGGESTIONS`, `FAILED` and `NEEDS YOU` are empty. Suggestions can wait: they
are ideas of the reviewers.

**If not:** here, `loyalty-points` waits for an answer (`NeedsInput`), and
`product-feedback` and `webshop` have decisions for you.
[Steer an app](steer.md) says how to answer each.

### 3. Do Tasks move?

```console
$ kubectl -n webshop get tasks
NAME                 UNIT         ISSUE   PHASE              ROUND   CHECKS    REVIEW    AGE
orders-api-13        orders-api   13      Failed             3       failure   changes   84m
orders-api-13-2      orders-api   13      Merged             1       success   approve   45m
orders-api-14        orders-api   14      Implementing       2       success   changes   29m
orders-api-15        orders-api   15      Checking           1       pending             25m
orders-api-21-spec   orders-api   21      AwaitingApproval   1       success   approve   70m
```

Demo data too, with some rows left out. A Task is one try at one issue; `-spec` marks one
that writes a design first.

**Normal:** most are `Merged`, and one now and then is `Failed`: a second try can still
merge, as for issue 13 here.

**If not:**

- `AwaitingApproval` waits for a person. [Approve it or ask for
  changes](approvals.md#answer-a-change-that-waits).
- Several `Failed` in a row usually have one cause, such as a red `main` or a check that
  needs a tool it doesn't have. Look at the reason of the last one:

  ```bash
  kubectl -n webshop describe task orders-api-13
  ```

  [Conditions and reasons](../reference/conditions.md#a-task-that-ended) says what each
  one means.
- One that stays in the same phase from one day to the next is stuck:
  [A Task that doesn't move](troubleshooting.md#a-task-that-doesnt-move).

### 4. What did it cost?

```bash
kubectl -n webshop get tasks \
  -o custom-columns='TASK:.metadata.name,ROUND:.status.round,MILLIUSD:.status.costMilliUSD'
```

These are thousandths of a US dollar, as the agents reported them. There is no usual
number that we could give you: compare with your own last week.

**If it rose:** look for Tasks with three rounds first, and [set a
limit](../operate/cost.md#the-switches).

### 5. Is there a backup that you could use?

Look at your last one: `backup.txt` in it says when it was made, and of which release.

**Normal:** it is from last night, and is kept away from the cluster.

**If not:** [make one now](../operate/backup.md#back-up). It runs while agents work.

## Before an upgrade

1. Read [the release notes](https://github.com/JairJosafath/thopus/releases) from your
   release up to the new one, and see whether
   [an API break](../install/upgrade.md#cross-an-api-break) lies between.
2. Make a backup.
3. Compare the version of Agent Sandbox that the new release
   [needs](../reference/compatibility.md#what-it-runs-on) with yours.
4. [Upgrade](../install/upgrade.md#upgrade). Running Tasks carry on. Then do checks 1
   and 3.

## When something breaks

1. Find what you see in [Troubleshooting](troubleshooting.md).
2. If agents do damage, or cost too much,
   [stop everything](../help/faq.md#how-do-i-stop-everything-at-once) first and look
   later.
3. If you can't find it, [collect the facts](../help/support.md#collect-the-facts) and
   ask.

To hear of trouble without looking, let [Prometheus warn you](../monitoring.md). It has
four alerts, such as more Tasks failed than merged in a day.

## Where each job is described

The other jobs of whoever runs the factory have a page each. Messages of thopus name
some of these headings.

### Upgrading

Back up, upgrade with your settings file, and check:
[Upgrade and roll back](../install/upgrade.md#upgrade). The newest release when this
page was published:

```bash
VERSION=0.33.2
```

#### Going back

Within a minor release, `helm rollback`. Across one, a new cluster and the backup
you took before: [Roll back](../install/upgrade.md#roll-back).

#### Across an API break

No install upgrades across a release that breaks the API. You move to a new
cluster instead: [Cross an API break](../install/upgrade.md#cross-an-api-break).

#### Across the v0.33.0 break

v0.33.0 replaced the kinds that described software with Problem and Unit.
Gitea's data comes over, and the objects are described again:
[Notes for v0.33.0](../install/upgrade.md#notes-for-v0330).

### UI actions behind an Ingress

People act in the UI under their own name, with sign-in at your OpenID Connect provider:
[Let people act in the UI](../operate/access.md#let-people-act-in-the-ui).

### Model keys from the UI

People you name can set the agents' model key without `kubectl`:
[Set model keys from the UI](../operate/access.md#set-model-keys-from-the-ui).

### Single sign-on

One account of yours for the UI and for Gitea:
[Sign in to Gitea with the same account](../operate/access.md#sign-in-to-gitea-with-the-same-account),
with the settings for [each provider](../operate/access.md#providers).

### Gitea outside the cluster

`gitea.externalURL` gives the chart's Gitea an address that people, nodes and
deploys can use: [Configure the built-in Gitea](../operate/gitea.md).

### When a node goes away

Losing the node that holds Gitea stops the factory, with the chart's defaults:
[what each part's loss costs](../operate/node-loss.md), and what to set.

### Backup and restore

`deploy/dedicated/backup.sh` and `restore.sh` copy an install and bring it back on
a new cluster: [Back up and restore](../operate/backup.md). They stop at an
install that runs the chart's own chat homeserver, whose rooms they don't copy.

### What the install used, for its cost

`thopus-session report --usage` reports what the factory used in a period, and
estimates a month at your prices:
[Make a report](../operate/cost.md#3-make-a-report).

## Next steps

- [Monitor the factory](../monitoring.md): the alerts do half of this page for you.
- [Control cost](../operate/cost.md): a limit, before the first large batch of issues.
- [Get better results](../guides/better-results.md): when too many Tasks need three
  rounds.
