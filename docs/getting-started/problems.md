# Build your first app

You describe an app in three sentences, and agents plan, build and review it.
Then you run it and ask for one more thing.

> **Status:** idea to release is run with stand-ins. [What the levels mean](../reference/status.md)

![Three sentences become an app. You write what a shop for home goods must do. The planner splits it into four parts: storefront, catalog-api, orders-api and payments-worker, each with a first issue.](../drawings/three-sentences.svg "The four parts are made up: your planner may choose otherwise.")

## What you need

| You need | Notes |
| --- | --- |
| A factory with a model key | The [Quickstart](quickstart.md#with-a-model-key), or [your own cluster](../getting-started.md) |
| Git, and the app's tools | Node 24 for pages; Go or [uv](https://docs.astral.sh/uv/) for programs |
| Time | 10 to 30 minutes for the plan, then the building |
| Money | Agents spend from your model account, with no limit until you [set one](#set-a-limit-in-money). This shop costs more than a small first app |

## 1. Point your terminal at the factory

```bash
export KUBECONFIG=~/.thopus/kubeconfig   # after the Quickstart
export PATH="$PATH:$HOME/.thopus/bin"
kubectl -n webshop get project,agents
```

For the UI, open <http://localhost:8080/> and choose *Idea owner*. On your own
cluster, first run `kubectl -n thopus-system port-forward svc/thopus-ui 8080`.

## 2. Say how you like things built

### On v0.33.2 or older

**Don't skip this: the Quickstart installs v0.33.2.** On v0.33.0 to v0.33.2, a
TypeScript, Python or AWS part in a shared repository fails its own first check.
Before the first plan, give each part its own:

```bash
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
```

Setting it later moves no part that exists.

### Preferences, if you like

These are optional. They hold for every app in the project that states none of
its own:

```bash
kubectl -n webshop patch project webshop --type merge \
  -p '{"spec":{"preferences":["TypeScript for anything with a UI","Keep dependencies few"]}}'
```

On a release after v0.33.2, parts built the same way share one repository, a
folder each, unless you set `layout: multirepo`.

## 3. Describe the app

In *My apps*, press *New idea*, paste the idea, set *Name* to `webshop` and press
*Create app*. Or apply it:

```bash
kubectl apply -f - <<'EOT'
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: webshop
  namespace: webshop
spec:
  idea: >-
    A shop for a small business that sells home goods. Customers browse the
    products and pay by card on the payment provider's page. A signed-in
    customer reorders a past order in two clicks, at today's prices.
EOT
```

![The Describe an app form: an idea typed in, a suggested name, and four steps at the side](../guides/images/new-app.webp "Only the idea is required. Demo data.")

## 4. Read the plan

The planner writes what it chose, and why:

```bash
kubectl -n webshop wait problem/webshop --for=jsonpath='{.status.phase}'=Planned --timeout=45m
kubectl -n webshop get problem webshop -o jsonpath='{range .status.choices[*]}- {@}{"\n"}{end}'
```

On a release after v0.33.2 you can also [walk through what it understood](../guides/explorer.md), and correct what
it assumed.

If it can't go on without you, the phase is `NeedsInput` and the page asks. Type
your answer and press *Answer*. If the page says that *its setup needs a fix*, no answer helps:
[make what it names](../help/troubleshooting.md#nothing-happens-after-you-describe-an-app).

![An app's page with a question of the planner](../guides/images/app-asks.webp "The question, and the box that answers it. Demo data.")

### Set a limit in money

The crews start as soon as the plan is there. This caps what one task may cost, in
US dollars; 10 is only an example:

```bash
kubectl -n webshop patch problem webshop --type merge -p '{"spec":{"crewDefaults":{"taskBudgetUSD":10}}}'
```

A task that has cost this much starts no further run. Parts that a later round adds
have the limit too. [Control cost](../operate/cost.md). *Pause* on the app's page
stops new work.

## 5. Watch it build

An agent writes a change, CI checks it, another agent reviews it, and thopus
merges it. No person has to approve, unless you [ask for that](../guides/approvals.md).

```bash
kubectl -n webshop get units,crews,tasks
```

In a second terminal, repeat the two `export` lines of step 1, then keep this
running:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

Read the issues and reviews on <http://localhost:3000/webshop>. A `Failed` task
waits for you: [what to do](../guides/steer.md#answer-a-failed-issue).

## 6. Run the app

`kubectl -n webshop get units -o wide` shows each part's repository. Clone it,
with `http://localhost:3000` in front of its path, and go to the part's folder:

| The part is | Run | You get |
| --- | --- | --- |
| A page (`react-vite`) | `npm ci`, `npm run dev` | <http://localhost:5173> |
| A game (`godot-web`) | `make serve` | <http://localhost:8060> |
| A Go program | `go run . --help` | its commands |
| A Python program | `uv sync`, `uv run` and the part's name | its commands |
| A FastAPI service | `uv sync`, `AUTH_DISABLED=true uv run uvicorn app.main:app --reload` (no sign-in: only on your machine) | <http://localhost:8000/docs> |

Each `README.md` says how to run it.

## 7. Ask for a change

Under *Ask for a change* on the app's page, write one wish and press *Ask*:

![The box Ask for a change, with room for your own words and the button Ask](../guides/images/crop-ask.webp "Ask for a change here. Demo data.")

When its task is `Merged`, pull and look again. [Change a running
app](../guides/steer.md) has the rest.

## Clean up

This removes the app, its parts and crews. The repositories stay in Gitea. To start
over, delete them there first: a new part can't use the name of an old repository
with changes in it.

```bash
kubectl -n webshop delete problem webshop
```
