# Tour of the UI

The web UI is where you describe an app, watch it get built and answer what waits
for a person. The pictures here use demo data.

![Three roles, three places in the UI. The idea owner sees My apps, the approver sees Decisions, and the operator sees Health. All three look at the same factory.](../drawings/three-people.svg)

The first visit asks *What do you come to thopus for?* A role is a preference of
your browser, not a permission.

| Role | Pages |
| --- | --- |
| *Idea owner* | *My apps*, *Shipped* |
| *Approver* | *Decisions* |
| *Operator* | *Health*, *Agents & models*, *Cost & performance* |
| *Not now* | *Decisions*, *Apps*, *Health*, *Agents & models*, *Cost & performance* |

## Open it

After the Quickstart it is on <http://localhost:8080>. Otherwise:

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

## My apps: whose turn is it?

![My apps: a card for each app](images/my-apps.webp "Each card says the one next step. Demo data.")

## An app: what happens, and what next?

![An app's page: what waits on you, the box to ask for a change, what is live and the story so far](images/ui-app.webp "Ask for a change under Story. Demo data.")

## What thopus knows: what did it understand?

![What thopus knows: the notes of an app, linked to each other and to its parts](images/what-thopus-knows.webp "The notes it keeps about your app. Demo data.")

## Decisions: what waits for a person?

![The Decisions page](images/ui-decisions.webp "Read the evidence, then press the button. Demo data.")

## Health: what is stuck?

![The Health page](images/health.webp "Each stuck thing has its fix. Demo data.")

## Work in progress and cost

![Work in progress: a board with a column for each step](images/work-board.webp "One card for each task. Demo data.")

![Cost and performance](images/ui-cost.webp "Merged work by model and size. The numbers are made up.")

## Turn on more actions

As installed, the UI creates apps, takes requests and pauses. To approve, retry
or change a crew, turn actions on:

```bash
VERSION=...   # the version you run
helm upgrade thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus --version "$VERSION" \
  -n thopus-system --reuse-values --set ui.actions.enabled=true
```

> [!WARNING]
> With a settings file, [put the setting there](../install/upgrade.md#change-a-setting).
> Through a port-forward, whoever reaches the page acts with the UI's own account.
> Before you give it an address, [set up
> sign-in](../operate/access.md#let-people-act-in-the-ui). Approving a spec or a
> held change in the page needs that sign-in.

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

- [Require your approval](../getting-started/approvals.md): what lands under *Decisions*.
