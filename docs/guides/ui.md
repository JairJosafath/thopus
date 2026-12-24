# Use the web UI

The UI shows what your factory builds and what waits for you, in plain words.
From it you describe an app, ask for changes, and decide what goes ahead. This
guide opens it and shows where things are.

## What you need

- A factory that runs ([Install with Helm](../getting-started.md)). The chart
  installs the UI with it.
- `kubectl` with access to the cluster, for the port-forward. If your factory
  has an address of its own ([Access and single sign-on](../operate/access.md)
  gives it one), open that and skip step 1.

To look around without a factory of your own, add `?demo=1` to the UI's
address: it then shows made-up data, as in the pictures below.

## 1. Open it

```bash
kubectl -n thopus-system port-forward svc/thopus-ui 8080
```

Leave that running and open <http://localhost:8080>.

## 2. Say what you come for

The first visit asks *What do you come to thopus for?* Your answer sets which
pages the menu has. It is a preference of your browser, not a permission:
anyone may pick any of them, and change it at the top of the menu.

| Role | Pages |
| --- | --- |
| Idea owner | *My apps*, *Shipped* |
| Approver | *Decisions* |
| Operator | *Health*, *Agents & models*, *Cost & performance* |

*Not now* shows the pages without a role. *Search or jump*
(Ctrl+K, or ⌘K on a Mac) finds
any app, part or page.

## 3. Describe an app

1. As *Idea owner*, open *My apps* and press *New idea*. Without a role, press
   *New app* at the top.
2. Say in your own words what the app should do and for whom.
3. Press *Create app*.

The factory plans it, and the app's page tells the story from there. As
Idea owner, the app's page has these tabs:

- **Story**: what waits on you, what is live, and what happened. *Ask for a
  change* takes your next wish; type it and press *Ask*.
- **Parts of your app**: each part, with its state and its repository.
- **What thopus knows**: what it took from your words, and the questions it
  still has.
- **Settings**: how the app is planned and released.

*Pause* stops new work on the app, and *Resume* goes on.

![An app's page: its story, what waits on you, and the box to ask for a change](images/ui-app.webp)

## 4. Decide what waits

*Decisions* lists everything that needs a person: a spec to approve, a change
that was held, a release to production, a question, a part that failed. Pick
one to read it, then press its button, such as *Approve spec* or *Take*: it
decides there, or takes you to where it is decided. With
the keyboard, J and K move through the list and
Enter opens one.

![The Decisions page: a list of what waits, and the one that is open](images/ui-decisions.webp)

Some buttons need [actions turned on](#turn-on-more-actions). Without them the
page says where to decide instead, for example in the pull request on the Git
host.

## 5. Watch the factory

As *Operator* you see how the factory itself does:

- **Health**: what is broken, and what runs.
- **Agents & models**: who does the work, and on which model.
- **Cost & performance**: how much merges without help, how long it takes and
  what it costs. A model without a known price shows no cost:
  [Choose models and providers](models.md#give-a-model-a-price).

![Cost and performance: merged work by model, with time and cost](images/ui-cost.webp)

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

## See the Kubernetes behind it

The UI has its own words for things. An *app* is a
[`Problem`](../concepts/model.md#three-words), and a *part* is a
[`Unit`](../concepts/model.md#a-unit). *Advanced mode*, the last switch in
*Settings*, shows the kinds and the conditions, the `kubectl` command where a
next step needs one, and a page *Kubernetes* in the Operator's menu. The theme
and the density are in *Settings* too.

## See that it worked

- The page at <http://localhost:8080> names your project, and has no *Demo
  data* mark at the top.
- An app you create there is in the cluster too:

  ```bash
  kubectl get problems -A
  ```

If the page doesn't open, check the pod with
`kubectl -n thopus-system get pods`, and start the port-forward again: it ends
when the pod is replaced.

## What next

- [Describe an app in plain words](../getting-started/problems.md)
- Decide from your phone, in chat: [Matrix](matrix.md) or
  [Slack](../chat-slack.md)
