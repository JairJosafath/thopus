# thopus UI

You are here to change the web page of thopus: a React app that draws a project from the custom
resources, and a Node server in front of the Kubernetes API. To use the page, read [Tour of the
UI](../docs/guides/ui.md). What it shows and why is in the design: [_The UI: areas and object
pages_](../docs/design.md#the-ui-areas-and-object-pages).

## Run it

You need Node 22.12 or later. Without a cluster, run the page on demo data:

```sh
cd ui
npm ci
npm run dev
```

Open <http://localhost:5173/?demo=1>. You see a webshop with Units that are ready, waiting and failed.
What you create there stays in the page's memory.

Against a cluster, run `kubectl proxy --port 8001` in one terminal and `npm run dev` in another. To try
the buttons too, start the second with `UI_ACTIONS=service-account`; you then write with the rights of your
kubeconfig. With a Kind cluster, from the root of the repository:

- `make ui-dev` runs the same dev server on the cluster's data.
- `make ui-serve` builds the page and serves it with `server.mjs` on <http://localhost:8080>.
- `make ui` builds the image, loads it into Kind and applies [config/ui](../config/ui).
- `make ui-forward` then opens it on the same address.

## Tests

`npm run check` runs the types, eslint, Prettier and the unit tests. `make check` runs it as
`make ui-test`.

`npm run test:e2e` drives the built page in Chromium against a fake Kubernetes API. `make check` leaves it
out and CI runs it, so run it yourself after a change to a page, the demo data or `server.mjs`. It needs
Chromium once: `npx playwright install chromium-headless-shell`. On a Linux that lacks its libraries,
`sudo npx playwright install-deps chromium` adds them; without root, the scripts fetch them where `apt-get`
exists. It builds the ontology engine first (`npm run engine`), so it needs Go too; `npm run dev` does without:
the explorer is then the plain graph. `THOPUS_UI_SHOTS=<folder>` saves the pictures that these tests take.

A test file in `test/` runs by its name: `*.test.mjs` in `npm test` and `make check`, `*.e2e.mjs` in
`npm run test:e2e`. Only `bundle.test.mjs`, which reads the built page, runs with the second.

## Where code goes

- `server.mjs` serves the page, reads the Kubernetes API and holds `ACTIONS`, the table of writes. Beside
  it, `oidc.mjs` and `account.mjs` sign people in, `health.mjs` makes the summary behind _Health_, and `credentials.mjs`
  sets a model key without ever reading one back; `model-servers.mjs` keeps the list of model servers with it. `settings.mjs` takes the forms of _Settings_
  (`/ui/settings`), with `settings-agents.mjs` for agents, a person's own AI and its one-time code included, and
  `settings-projects.mjs` for projects, their budgets
  and house rules. `settings-requests.mjs` connects Linear and Jira to an app, and
  `settings-alerts.mjs` the tools that send alerts.
  `settings-remove.mjs` removes an app, or an entry that nothing uses, as `settings-uses.mjs` says, and
  `settings-remove-project.mjs` a whole project, step by step. `adopt.mjs` checks which checks may guard a repository somebody had already. `schedules.mjs` has the writes of when work and releases
  come round.
  `explorer.mjs` asks the ontology engine, a Go program in `bin/` (`cmd/thopus-explorer`), for the explorer.
- `src/k8s/` has the shapes of the CRDs, the watches and the browser's side of each write.
- `src/model/` works out what the page says from the resources. No React here, nor in `src/k8s/`.
- `src/components/` draws it: `objects/` has a page for each kind, `ui/` the dialogs, menus and tabs.
  `problems/explorerScene.ts` is the explorer's scene, the one file that imports three.js; where things stand
  in it is `src/model/explorerSpace.ts`, and `problems/ExplorerStage.tsx` draws where there is no WebGL.
- `src/demo/` has the demo data, and the CRDs' limits it keeps to.

Four rules hold across them:

- **Words come from [words.ts](src/model/words.ts).** With _Advanced mode_ off no page names a kind, a
  field or a `kubectl` command; `test/words.e2e.mjs` fails on one.
- **What waits for a person comes from [decisions.ts](src/model/decisions.ts),** for every place that
  shows it.
- **Watches share connections** through [mux.ts](src/k8s/mux.ts): a browser opens at most six to a host.
- **The page enforces nothing.** It shows the API server's refusal as it is.

## The writes it can make

The server passes on reads of `factory.thopus.io` and the writes below, and refuses any other. It checks a
write's method, path, content type and fields; whether a value is right is the CRD's to say. It refuses a
write from another site's page.

**With actions off,** the default, it takes three: create a Problem in a namespace that holds a Project,
add a prompt to one, and pause or resume one or its running Tasks.

**With `ui.actions.enabled`** in the chart it takes these. _Tested_ means refused when the object, or that
entry of it, changed since the page read it.

| Kind      | Request     | What it may set                                                                                                                                                  |
| --------- | ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Problem   | create      | its name and spec, nothing else; a `gitProviderRef` names one of the project's Git hosts, `agents.planner` an agent that can plan                                |
| Problem   | JSON patch  | one prompt, added at the end                                                                                                                                     |
| Problem   | JSON patch  | `paused`, `pauseRuns`, `autopilot`, `parallel`; `releases`, which is tested                                                                                      |
| Problem   | JSON patch  | `accepted` and `declined` of one entry of `requestSources` (tested)                                                                                              |
| Problem   | merge patch | only as a person signed in, `templateAnswer`: Yes or No to the template it waits with, by the digest of its files as the server reads it                         |
| Problem   | JSON patch  | only as a person signed in who may change settings, `crewDefaults.approval`, whole (tested): what waits for a person                                             |
| Problem   | JSON patch  | only as a person signed in who may change settings, `agents.planner` (tested): another agent that can plan                                                       |
| Problem   | JSON patch  | `releaseCadence`, whole (tested): when the releases of its crews go out                                                                                          |
| Problem   | merge patch | `crewDefaults.taskBudgetUSD`, or null for none: what one attempt at an issue may cost in its crews                                                               |
| Crew      | JSON patch  | only as a person signed in who may change settings, `approval`, whole (tested); an empty list takes it away, and the app's count again                           |
| Crew      | JSON patch  | only as a person signed in who may change settings, `inheritedApproval` (tested): only takes entries away                                                        |
| Crew      | JSON patch  | only as a person signed in who may change settings, `triager`, `specWriter`, `specApproval`, `verifier`, `routes` (each tested); a dry run too                   |
| Crew      | merge patch | `taskBudgetUSD`, or null for none                                                                                                                                |
| Crew      | JSON patch  | `paused`, `pauseRuns`, `parallel`, `tagReleases`, `prepareReleases`; `publishReleases`, which is tested and may also be removed                                  |
| Crew      | JSON patch  | one schedule, added at the end; or one changed, by its name, or removed (tested)                                                                                 |
| Crew      | JSON patch  | `releaseCadence`, whole (tested): when the releases of a crew that no app made go out                                                                            |
| Crew      | merge patch | the annotation `factory.thopus.io/rerun-release` or `factory.thopus.io/run-schedule`                                                                             |
| Unit      | merge patch | the annotation `factory.thopus.io/retry`, `factory.thopus.io/standard-take` or `factory.thopus.io/standard-keep`                                                 |
| Unit      | JSON patch  | `checks`                                                                                                                                                         |
| Unit      | JSON patch  | `approved` of one entry of `deploy` (tested)                                                                                                                     |
| Unit      | JSON patch  | the fields of `operations` that the page changed (each tested)                                                                                                   |
| Unit      | JSON patch  | `checkContexts`, some of the checks that its app proposes (tested; `adopt.mjs`)                                                                                  |
| Task      | create      | `kind: Implement`, `unitRef`, `agentRef`, `reviewerRef`, `goal`                                                                                                  |
| Task      | merge patch | only as a person signed in, the annotation `factory.thopus.io/approve-spec` or `factory.thopus.io/spec-changes`, for the commit it waits at; the server adds who |
| Benchmark | create      | `unitRef`, `base` (a full commit), `goals`, `variants`, `repetitions`, `parallel`, `budgetUSD`                                                                   |
| Standard  | JSON patch  | `template.ref`                                                                                                                                                   |

With a sign-in and `ui.credentials`, a person can also set a model key in the Secrets named there, and add a model
server (`model-servers.mjs`).

`UI_ACTIONS`, which the chart sets, says who writes:

- **Empty:** actions are off. The UI's ServiceAccount writes, and may only create and patch Problems.
- **`service-account`:** you reach the page through a port-forward. The ServiceAccount writes, under the
  ClusterRole `thopus-ui-actions`.
- **`oidc`:** `ui.auth.oidc` is set. The person signed in writes, by impersonation, so the cluster's RBAC
  decides. Reads stay the ServiceAccount's.
- **`account`:** you reach the page through a port-forward and sign in with a password; the first time with the
  setup code from Secret `thopus-ui-account`, which the install makes empty and the server fills. Every write is
  made as `thopus:owner`, by impersonation. The chart's default. The server doesn't start with `OIDC_ISSUER_URL` or
  `UI_ALLOWED_HOSTS` beside it.

The chart refuses actions on a page with an address of its own and no `ui.auth.oidc`. Setting it up is in
[Access](../docs/operate/access.md).

A new write needs an entry in `ACTIONS`, its test in `test/server.test.mjs`, the chart's ClusterRole, [the
design's list](../docs/design.md#ui-actions) and a row here.

## Settings of the server

The chart sets these. By hand, the first two are enough.

- `K8S_API`: the API to read, such as a `kubectl proxy`. In a pod it is the cluster's own.
- `PORT`: 8080 unless set.
- `UI_ALLOWED_HOSTS`: host names it answers besides `localhost`; any other gets a 421.
- `GIT_PUBLIC_URLS`: `in-cluster=public` addresses of the Git host, for links.
- `FACTORY_SAMPLE_SECONDS`: how often _Health_ samples: 15 unless set, 0 for never.
- `FACTORY_COMPONENTS`: JSON that replaces the components _Health_ looks for.
- `UI_ACCOUNT_NAMESPACE`: where Secret `thopus-ui-account` is; `UI_ACTIONS=account` needs it.
- `UI_ALERTS_URL`: the address that alerts are sent to; without it _Alerts_ in _Settings_ says so and connects nothing.
- `OIDC_*` and `UI_CREDENTIALS*`: see `oidc.mjs` and `credentials.mjs`.

## Pictures

Each script in `scripts/` says in its first lines how to call it. `docs-shots.mjs` takes the guides'
pictures from demo data: take them again when a page they show changes. `views.mjs` compares every page
before and after a change. `screenshot.mjs` takes any web page, `term-shot.mjs` terminal output.
