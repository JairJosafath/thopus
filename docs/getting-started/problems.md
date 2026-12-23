# Your first Problem: describe an app in plain words

A **Problem** says what an app is for, in your words. A planner agent turns it
into the app's parts, called [**Units**](../concepts/model.md#a-unit), gives
each a [**Crew**](../concepts/crews.md) of agents, and files their first issues.
The Crews then build it. This page takes you from a running factory to an app of
your own.

It takes about half an hour until the first agents start to build. It uses real
models, so it spends from your Claude or Anthropic account.

## Your own first Problem

You need `kubectl` and a factory with a model key. Either works:

- **On your own machine:** the [Quickstart](quickstart.md) with
  [a model key](quickstart.md#with-a-model-key).
- **On a cluster you own:** [Install with Helm](../getting-started.md), both the
  factory and the agents' token.

### 1. Point your terminal at the factory

After the Quickstart, use the cluster it made:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
```

On a cluster of your own, `kubectl` must already point at it. Check that the
project is there:

```bash
kubectl -n webshop get project,agents
```

You see the project `webshop` and the Agents that came with the release,
`planner`, `implementer` and `reviewer` among them.

> [!IMPORTANT]
> On v0.33.2 or older, first [give each Unit a repository of its
> own](#on-v0332-or-older).

To see it in the browser, open <http://localhost:8080/>. The Quickstart keeps
that page open for you. On a cluster of your own, leave this running first:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

The first time, it asks what you come for. This page and the ones it leads to
use the names you see after *Not now*. If you pick a role, some differ: an idea
owner has *New idea* for *New app*, and *Waits on you* on the app's page for
*Decisions*. You can switch at the top of the sidebar.

### 2. Say how you like things built

Skip this if you have no preference. It holds for every Problem in the project
that states no preferences of its own:

```bash
kubectl -n webshop patch project webshop --type merge \
  -p '{"spec":{"preferences":["TypeScript for anything with a UI","Keep dependencies few"]}}'
```

### 3. Describe the app

Say what it is for, who uses it and what they must be able to do. Leave the
parts and the technology to the planner, unless they matter to you.

In the UI, choose the project `webshop`, press *New app* and write your idea.
Or do the same in the terminal:

```bash
kubectl apply -f - <<'EOF'
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: meal-planner
  namespace: webshop
spec:
  idea: >-
    My family plans the week's dinners on paper and forgets half the
    shopping. We want a page where we pick the dinners for each day and get
    one shopping list from them, on our phones too.
EOF
```

Every field is in the reference:
[Problem](../../config/crd/bases/factory.thopus.io_problems.yaml).

### 4. Read the plan

The planner takes 10 to 30 minutes. This waits for it, then prints what it
chose and why:

```bash
kubectl -n webshop wait problem/meal-planner --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem meal-planner -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
```

The app's page in the UI shows the same. Not what you meant? Write what to
change in the prompt field there; [Steer what gets built](steer.md) says how.

If the phase becomes `NeedsInput`, the planner can't go on without you. This
prints what it needs:

```bash
kubectl -n webshop get problem meal-planner -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

### 5. Watch it build

Each Unit's Crew takes its issues one by one. A change merges once CI and the
reviewer pass it:

```bash
kubectl -n webshop get problems,units,crews,tasks
```

Each piece of work is a **Task**, and its phase ends as `Merged`. What waits
for you is under *Decisions* in the UI.

The code is in the Gitea that came with the factory. Open it with this, leave
it running, and go to <http://localhost:3000/webshop>:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

## On v0.33.2 or older

By default the Units of a Problem are folders of one repository. On v0.33.0 to
v0.33.2, every Unit in TypeScript, Python or on AWS then fails its own first
check. Give each Unit a repository of its own before the first plan, since a
Unit keeps the place it got:

```bash
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
```

A factory older than v0.33.0 can't be upgraded across that release. [Cross an API
break](../install/upgrade.md#cross-an-api-break) says how to bring its
repositories to a new one.

## Release a Problem's app

A Problem's apps release once a day by default, once the planner has named the
Units that ship. [Release an app](releases.md) says how to ask for it,
how to publish to GitHub and how to choose another rhythm.

## Take requests from its GitHub issues

A Problem can take requests from the GitHub issues of its app, from the people
you name. [Take requests from GitHub issues](requests.md) turns that on.
[Linear](../requests-linear.md) and [Jira](../requests-jira.md) work too.

## What next

- [Steer what gets built](steer.md): ask for more, answer what waits for you, and
  decide how much it does alone.
- [The webshop](webshop.md): a larger example, with four Units.
- [Choose what merges without you](approvals.md).
- [Troubleshooting](troubleshooting.md), when something doesn't go as this page
  says.
