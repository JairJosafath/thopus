# Tour of the UI

The web UI is where you describe an app, watch it get built and answer what waits
for a person. The pictures here use demo data.

![The walk through the UI. In My apps you pick an app. In Work in progress you watch its tasks. In Decisions you answer, if something waits for you. In Shipped you find what is live.](../drawings/three-people.svg)

The first visit asks *What do you come to thopus for?* A role is a preference of
your browser, not a permission.

| Role | Pages |
| --- | --- |
| *Idea owner* | *My apps*, *Shipped* |
| *Approver* | *Decisions* |
| *Operator* | *Health*, *Agents & models*, *Cost & performance* |
| *Not now* | *Decisions*, *Apps*, *Health*, *Agents & models*, *Cost & performance* |

## Open it

After the quickstart it is on <http://localhost:8080>, and `bash quickstart.sh --open` opens it again. On an install for a
team it has an address of its own: ask whoever runs it.

## My apps

Pick the app that waits on you, or describe a new one.

![My apps: six apps as cards, each with its state, what comes next and what it cost so far](images/my-apps.webp "Each card says the one next step. Demo data.")

## An app's page

Read what waits on you, and ask for a change.

![An app's page: what waits on you, the box to ask for a change, what is live and the story so far](images/ui-app.webp "Ask for a change under Story. Demo data.")

## What thopus knows

[`after v0.33.2`](../reference/status.md)

Check what it understood about your app, and [see what a change may break](explorer.md). In other roles than *Idea
owner* the tab is called *Context*. That release shows a flat graph of notes.

![The tab What thopus knows: the webshop in space, a glass plate for each layer from Why to What we build, with the notes at the bottom. Lines join the goals, people, steps, things and parts. Three have a question mark.](images/ontology-explorer.webp "From the goals at the top to the parts that get built. Made-up data.")

## Decisions

Answer questions, and judge what waits for a person.

![The Decisions page: a list of what waits, and beside it the open one, a spec to approve](images/ui-decisions.webp "Read the evidence, then approve on the Git host. Demo data.")

## Health

Find what is stuck, and how to fix it.

![The Health page: four things that are stuck with their fixes, and the agent slots, 2 of 2 in use](images/health.webp "Each stuck thing has its fix. Demo data.")

## Work in progress and cost

*Work in progress* is a tab of *Agents & models*. An *Idea owner* or *Approver* doesn't
see it: change *Role*, at the top of the menu, to *Operator*.

![The Work in progress board: tasks in columns for queued, waiting for a slot, implementing and CI checks](images/work-board.webp "One card for each task. Demo data.")

![The Cost and performance page: merged work by model and by size, with time and cost](images/ui-cost.webp "Merged work by model and size. The numbers are made up.")

## Sign in to change something

[`after v0.34.1`](../reference/status.md)

On `localhost` anyone can look, and changing anything asks for your password. The
first time, [open the link with your code](../getting-started.md#1-install-the-factory)
and choose one. You stay signed in for 12 hours, in that tab.

What you may change follows your account: [who may do what](../operate/access.md#who-can-do-what).

## Settings

[`after v0.34.1`](../reference/status.md) *Settings*, at the bottom of the menu, is for the whole project: model keys and
servers, budgets, agents, Git hosts, environments, chat, alerts and access. To [add or remove a
project](../getting-started/operations.md#add-or-remove-a-project), look under *Projects & budgets*. Your own things, such as your password and your agents, are in
**Account settings**, behind your name.

![Settings, Agents: planner and reviewer on claude-opus-5-5, implementer on claude-sonnet-5-5, each with a Change button](images/crop-agents.webp "One of the settings pages. Demo data.")

## Turn on more actions

In v0.34.1 and older, the UI as installed creates apps, takes requests and pauses, and no more. To approve, retry or change
a crew there, [turn actions on](../advanced/day-to-day.md#turn-on-more-actions), or upgrade.

## Look around without a factory

With a factory, add `?demo=1` to its address. Without one, you need Git and Node
22.12 or later:

```bash
git clone https://github.com/JairJosafath/thopus && cd thopus/ui
npm ci
npm run dev
```

Open <http://localhost:5173/?demo=1>.

## Next steps

- [Require your approval](approvals.md): what lands under *Decisions*.
