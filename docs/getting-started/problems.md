# Build your first app

You describe an app in three sentences, and agents plan, build and review it.
Then you run it and ask for one more thing.

> **Status:** idea to release is run with stand-ins. [What the levels mean](../reference/status.md)

![Three sentences become an app. You write what a shop for home goods must do. The planner splits it into four parts: storefront, catalog-api, orders-api and payments-worker, each with a first issue.](../drawings/three-sentences.svg "The four parts are made up: your planner may choose otherwise.")

## What you need

| You need | Notes |
| --- | --- |
| thopus with a model key and a budget | [Set up](set-up.md). This shop costs more than a small first app |
| Git, and the app's tools | Node 24 for pages; Go or [uv](https://docs.astral.sh/uv/) for programs |
| Time | 10 to 30 minutes for the plan, then the building |

## 1. Describe the app

In *My apps*, press *New idea* and paste:

```text
A shop for a small business that sells home goods. Customers browse the
products and pay by card on the payment provider's page. A signed-in
customer reorders a past order in two clicks, at today's prices.
```

![The Describe an app form: an idea typed in, a suggested name, and four steps at the side](../guides/images/new-app.webp "Only the idea is required. Demo data.")

Set *Name* to `webshop` and press *Create app*. If you care how it is built, say so
in the idea: "TypeScript for anything with a UI" is enough.

## 2. Answer the planner

If the planner can't go on without you, the app's page asks. Type your answer and
press *Answer*:

![An app's page with a question of the planner](../guides/images/app-asks.webp "The question, and the box that answers it. Demo data.")

If the page says that *its setup needs a fix*, no answer helps:
[make what it names](../help/troubleshooting.md#nothing-happens-after-you-describe-an-app).

## 3. Read the plan

The app's page then lists its parts, and what the planner chose and why. You can also
[walk through what it understood](../guides/explorer.md) and correct what it assumed.

The crews start as soon as the plan is there. To look first, or to stop at any time,
press *Pause* on the app's page: no new work starts until you resume.

The project's daily budget covers this app. To give it a lower one of its own, go to
**Settings**, **Projects & budgets** ([`after v0.34.1`](../reference/status.md)). [Control cost](../operate/cost.md) has more.

## 4. Watch it build

An agent writes a change, CI checks it, another agent reviews it, and thopus
merges it. No person has to approve, unless you [ask for that](../guides/approvals.md).

![The app's page: 1 of 4 parts is ready, a spec waits for a review, and below are a box to ask for a change, the live versions and the story so far](../guides/images/ui-app.webp "The app's page while its parts are built. Demo data.")

What waits for you is in *Decisions*. [An issue that failed](../guides/steer.md#answer-a-failed-issue)
is there too.

## 5. Run the app

Each part on the app's page names its repository. Copy its address
from your Git host. After the quickstart, `bash quickstart.sh --open git` opens it
([`after v0.34.1`](../reference/status.md)). Clone it and go to the part's folder:

| The part is | Run | You get |
| --- | --- | --- |
| A page (`react-vite`) | `npm ci`, `npm run dev` | <http://localhost:5173> |
| A game (`godot-web`) | `make serve` | <http://localhost:8060> |
| A Go program | `go run . --help` | its commands |
| A Python program | `uv sync`, `uv run` and the part's name | its commands |
| A FastAPI service | `uv sync`, `AUTH_DISABLED=true uv run uvicorn app.main:app --reload` (no sign-in: only on your machine) | <http://localhost:8000/docs> |

Each `README.md` says how to run it.

## 6. Ask for a change

Under *Ask for a change* on the app's page, write one wish and press *Ask*:

![The box Ask for a change, with room for your own words and the button Ask](../guides/images/crop-ask.webp "Ask for a change here. Demo data.")

When it is merged, pull and look again. [Change a running
app](../guides/steer.md) has the rest.

## Next steps

- [Require your approval](../guides/approvals.md), before agents touch something people use.
- [Ship it](../guides/deploys.md): put each release somewhere.
- [Tour of the UI](../guides/ui.md): what each screen is for.
