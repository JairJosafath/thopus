# Tour of the web UI

The UI is where you describe an app, see what the agents do with it, and answer
what waits for a person. Read this when you open it for the first time, or when
you look for where something is. Every picture here is made with demo data.

## What you need

- A factory that runs, from the [Quickstart](../getting-started/quickstart.md) or
  [an install with Helm](../getting-started.md). Both install the UI.
- `kubectl` with access to the cluster, for the port-forward. If your factory
  has an address of its own ([Access and single sign-on](../operate/access.md)
  gives it one), open that.

Without a factory, start with [the demo data](#look-around-without-a-factory).

## 1. Open it

After the Quickstart it is open already, on <http://localhost:8080>. Otherwise
leave this running and go to the same address:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

## 2. Pick a role

The first visit asks *What do you come to thopus for?* Your answer sets which
pages the menu has:

| Role | Choose it when you | Pages |
| --- | --- | --- |
| *Idea owner* | have an idea for an app and steer it | *My apps*, *Shipped* |
| *Approver* | decide what waits on a person | *Decisions* |
| *Operator* | run the factory | *Health*, *Agents & models*, *Cost & performance* |
| *Not now* | want to see it all | *Decisions*, *Apps*, *Health*, *Agents & models*, *Cost & performance* |

A role is a preference of your browser, not a permission: anyone may pick any of
them. *Role*, at the top of the menu, changes it. *Search or jump* (Ctrl+K, or
⌘K on a Mac) finds any app, part or page, whatever your role is.

## 3. Describe an app and steer it

**My apps** has a card for each app: whose turn it is, what comes next and what
the app has cost so far.

![My apps: a card for each app](images/my-apps.webp "Each card says whose turn it is, and the one next step. Demo data.")

*New idea* takes a new app in your own words. Without a role, the button is *New
app*, at the top. [Build your first app](../getting-started/problems.md) goes
through it.

As *Idea owner*, an app's own page has these tabs:

- **Story:** what waits on you, what is live and what happened. *Ask for a
  change* takes your next wish.
- **Parts of your app:** each part, with its state and its repository.
- **What thopus knows:** what it took from your words, and the questions it
  still has.
- **Settings:** how the app is planned and released.

With another role, or in *Advanced mode*, you get one page with all the details
instead.

*Pause* stops new work on the app; what already runs is finished. *Resume* goes on.

**Shipped** says what of each app is live, where it runs and what changed in it.
It stays empty until an app has [a place to ship
to](../getting-started/deploys.md).

## 4. Decide what waits

**Decisions** lists everything that needs a person, across all projects:
questions of a planner, specs, held changes, deploys, suggestions of a reviewer,
issues that failed, requests, and things to fix. Pick one to read the evidence,
then press its button, such as *Approve spec* or *Take*. A deploy to production
is marked as such.

![The Decisions page](images/ui-decisions.webp "The list of what waits. On a wide screen the open one stands beside it, with its evidence and its buttons. Demo data.")

J and K move through the list, and Enter opens one. Some buttons need [actions
turned on](#turn-on-more-actions). Without them, *Where it is done* names the
place, for example the pull request on the Git host.

## 5. Watch the factory

**Health** starts with *What is stuck*: each problem has one line that says how
to fix it. Below it are the agents that work now and the Tasks that wait for a
free slot.

![The Health page](images/health.webp "Four things are stuck, each with its fix. Demo data.")

**Agents & models** has the *Agents* and the model each one runs, the *Crews*,
the *Releases*, and *Work in progress*: a board on which each piece of work moves
from the left to the right.

![Work in progress: a board with a column for each step](images/work-board.webp "Each card is one Task, in the column of the step it is at. More columns, up to Done, are to the right. Demo data.")

**Cost & performance** shows how much merges without a commit from a person, how
long it takes and what it costs, for each model and size of change. A model
without a known price shows no cost: [give it one](models.md#give-a-model-a-price).

![Cost and performance](images/ui-cost.webp "Merged work by model and by size, with its time and cost. Demo data: the numbers are made up and measure no model.")

## 6. Find the rest

*About* and *Settings* are at the bottom of the menu for every role. *About* has
the versions that run, links to the design, the release notes and the
repository, and the project's chat. *Settings* has the theme, the density and
*Advanced mode*.

The UI has its own words for things. An *app* is a
[`Problem`](../concepts/model.md#three-words), and a *part* is a
[`Unit`](../concepts/model.md#a-unit). *Advanced mode* shows the Kubernetes kinds
and conditions, the `kubectl` command where a next step needs one, and a page
*Kubernetes* in the menu, for the Operator and without a role.

## Turn on more actions

As installed, the UI can create an app, add a request to it, and pause or
resume it. Every other change is off. To turn on the rest, such as approving
a deploy, retrying a part, changing a Crew or starting a Benchmark:

```bash
VERSION=...   # the version you run
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set ui.actions.enabled=true
```

If you keep a settings file, or installed with `install.sh`, put this setting in
the file and [apply it](../install/upgrade.md#change-a-setting) instead.
Otherwise your next upgrade from the file drops it.

> [!WARNING]
> Everyone who reaches the page sees the same data. Through a port-forward,
> what they do is done with the UI's own account, not theirs. To give the UI
> an address, set up sign-in and turn the actions on first.
> [Let people act in the UI](../operate/access.md#let-people-act-in-the-ui) has
> the steps.

Approving a spec or a held change in the page itself needs that sign-in as
well, because the approval has to carry a person's name.

To turn them off again, run the same command with
`ui.actions.enabled=false`.

## Look around without a factory

The demo data is a made-up webshop in every state: questions, failed work, a
deploy that waits. You can describe an app, ask for a change and pause one: it
all stays in the page's memory and is gone when you reload.

- **With a factory,** add `?demo=1` to its address:
  <http://localhost:8080/?demo=1>.
- **Without one,** you need Git and Node 22.12 or later. It uses no cluster and none of
  thopus's images, so the machine doesn't have to be `amd64`:

  ```bash
  git clone https://github.com/JairJosafath/thopus && cd thopus/ui
  npm ci
  npm run dev
  ```

  Leave it running and open <http://localhost:5173/?demo=1>.

## See that it worked

The page names your project at the top left and has no *Demo data* mark. An app
that you create there is in the cluster too:

```bash
kubectl get problems -A
```

## When it doesn't work

- **The page doesn't open.** Check the pod with
  `kubectl -n thopus-system get pods`, and start the port-forward again: it ends
  when the pod is replaced.
- **A button is missing or says where to go instead.** [The actions are
  off](#turn-on-more-actions).
- **A link to a repository doesn't open.** It has an address that only the
  cluster knows. [Configure the built-in Gitea](../operate/gitea.md), or read it through
  a port-forward, as in [step 5 of your first
  app](../getting-started/problems.md#5-watch-it-build).

## Next steps

- [Build your first app](../getting-started/problems.md), with this UI.
- [Require your approval](../getting-started/approvals.md): what ends up
  under *Decisions* is up to you.
- Decide from your phone, in chat: [Matrix](matrix.md) or
  [Slack](../chat-slack.md).
