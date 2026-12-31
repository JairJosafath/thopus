# The everyday settings in the UI

Issue [#994](https://github.com/JairJosafath/thopus/issues/994), with
[#983](https://github.com/JairJosafath/thopus/issues/983). It follows [settings-in-the-ui.md](settings-in-the-ui.md) and
works the same way: a form is one allowlisted request, made as the person; RBAC says who, the CRDs and policies say
what.

## Goal

A person who doesn't know Kubernetes can send an app to staging and then production, go back when a version is bad, say
which changes wait for them, and remove what they no longer want. After that, the rest of #994's list. No guide outside
*Advanced: Kubernetes* says "this has no form", but for what [stays with whoever runs the cluster](#not-in-this-plan).

## Where we stand

Read in the code, at 5c0cbd4. "Kept" is what happens to a person's choice when the planner starts another round.

| Item | Field | Who writes it now | Kept? |
| --- | --- | --- | --- |
| Where a part ships, in what order | `Unit.spec.deploy[]`: `target`, `after` | a person | yes: a round changes a Unit's texts, checks and links (`CopyStoryText`), never `deploy` |
| Go back | the same entry's `version` and `approved` | a person; the UI writes `approved` | yes. Which versions ran there before is **kept nowhere**: `status.deploys` has the current one |
| Rules, cost per attempt, for the app | `Problem.spec.crewDefaults` | a person | yes. The operator copies it to each Crew the app made, unless that Crew has a value of its own |
| The same for one crew | `Crew.spec.approval`, `taskBudgetUSD` | a person | yes. Cleared, the app's comes back |
| Triager, spec writer, verifier, routes | `Crew.spec` | a person: a planner's Crew has an implementer and a reviewer | yes: `ensureCrew` leaves a Crew that is there alone |
| Corrections of a failed issue | `Agent.spec.maxRounds` | a person, in *Settings*, *Agents* | yes. **The form exists** |
| Release schedule | `Problem.spec.releaseCadence` | a person | yes. Set on a Crew the app made, it is **set back** at the next reconcile |
| Schedules | `Crew.spec.schedules[]` | a person; the UI takes a Standard's proposal | yes |
| Preferences, licence, layout, drafts | `Project.spec` | a person | yes. The licence is read when a repository is made, never after |
| A no to a template | `Problem.spec.templateAnswer` | a person signed in | yes. The server already takes a Yes after a No; no page offers it |
| Linear, Jira | `Problem.spec.requestSources[]` and a Secret | a person; the UI answers its items | yes |
| Alerts | an `AlertSource` and a Secret | a person | the planner has no such thing |
| A repository you have | a `Problem`, `Unit` (`adopt`), `Crew`, and `.thopus.yaml` in it | a person, by file | yes: `adopt` and `checkCommand` stay |
| A model's address and price | chart values, flags of two programs | whoever installed thopus | not a resource |

**Two people at once.** The operator and the UI patch, neither applies whole objects, so the last write of a field wins.
Lists (`deploy`, `approval`, `schedules`, `requestSources`) are written whole or by index. So each such write starts
with a `test` of the `resourceVersion` the page read, as `spec.releases` does today, and a stale page gets "somebody
changed this" and the new state. `deploy` tests `metadata.generation` instead: the operator writes a Unit's status all
the time, which moves the `resourceVersion` and would refuse a person for nothing, while the generation moves with every
write of the spec, an approval too (built in step 1). An upgrade doesn't touch what `thopus-ui` wrote in an Agent or a Git host, and writes
none of the rest.

**Who may do what now.** Three grants, held by `thopus:owner` on a laptop and by groups with OIDC:

| Grant | Has | Lacks for this plan |
| --- | --- | --- |
| actions | `create` problems, tasks, benchmarks; `patch` problems, crews, units, standards, tasks | nothing: most steps only widen the list in `ui/server.mjs` |
| settings, per project | `create` secrets; `create`, `patch` agents, chats, deploytargets, gitproviders, projects | every `delete`; `alertsources` |
| credentials, for the install | `patch` on the Secrets with model keys | the list of model servers |

## Where each thing stands

| Page | What |
| --- | --- |
| The app, *Settings* | *Where it goes*, *What waits for you*, *When releases go out*, cost per attempt, *Requests from outside*, *Remove this app* |
| The part | *Go back*, *Send it somewhere else*, *What it promises* |
| The part's crew | who helps (triager, spec writer, verifier), who takes which label, its own rules and cost, its schedules |
| *Settings* | *Remove* on each entry, a project's house rules, alerts, model servers and prices |
| *New idea* | *I have a repository* |

**The app is the place for a choice; a part or crew only differs from it.** An app with five parts would otherwise need
five forms, and a sixth part would be forgotten. A crew's page shows the app's choice, *Choose something else here* and
*Use the app's again*.

**Left to a sentence.** "Release this", "work on three things at once" and every change to the app itself already work
as a prompt, so they get no new form. "Release every Friday" does not: a plan can't set the schedule, and a guess at a
day is worse than two fields. Rules, money, environments and removal never go by sentence: a planner must not be able to
reach them.

## Decisions

### Ship to an environment

*Where it goes* on the app is one ordered list for all its parts, with one click for the common case:

```text
Where it goes
  ( ) Nowhere yet
  (•) Staging, then production     staging ships by itself, production waits for your yes
  ( ) Choose …                     up to five, each "at once" or "after …"
  Orders API, Web shop: both.   Reports: can't go to production: it makes no container image.
  Reviews is new and goes nowhere yet.   [Send it the same way]
```

- **One list, written on each part.** No new field: the app's list is what its parts agree on, and a part that differs
  is named. A field on the Problem was weighed. It needs the operator to merge two owners of `deploy`, `approved`
  included, to save one click per new part.
- **The one click** takes the project's one development and one production environment. With several it asks which; with
  one or none it leads to *Settings*, *Environments*. The approval stays the environment's own, and the line says it.
- **Before the write** the page has the server try every part (`?dryRun=All`), and one refusal writes none. Then each is
  written. A part that fails keeps its old list, and the page names it with *Try again*; one that somebody changed
  meanwhile gets *Look again*.
- **A write approves nothing.** The page sends each entry's `target` and `after`; the server puts back the stored
  `version` and `approved`.
- **The form refuses** a sixth entry, an `after` that isn't earlier, an environment twice. It names a part that can't go
  there (what the environment needs of a part, `DeployMember.Needs`) and leaves it out, also of what comes after that
  environment: nothing reaches production past a staging it can't go to. It says so when the app has no releases turned
  on, with that button beside it.
- **Two environments on one Argo CD** are refused too. A part has one Application there, so what goes to staging would
  replace production without a yes.
- **A part that goes its own way** stays there until its box in the form is ticked.
- **The way here:** *Settings*, *Environments* names the environments nothing goes to and links to each app; the app's
  first tab links to it while it goes nowhere.
- **Taking one out** stops new versions. What runs there keeps running, and the form says so and where to stop it.

### Go back

On the part's page, beside the version: *Go back to v0.3.1*. One write sets `version` and `approved`, as an entry that
needs approval would else wait for a second yes. Whoever may approve a version today may do this, so nobody gains a
right.

- It says first: newer versions wait until *Follow new versions again*; **data is not put back**, so a version that
  can't read today's data may fail; the order of environments isn't asked, as going back is urgent.
- It offers the versions that ran there before, newest first: a new `status.deploys[].before`, the last ten, which the
  operator fills in from its first version on. A version from before that can be typed; one without a release says so
  (`ReleaseNotFound`). It stands where something runs (Argo CD, AWS). A GitHub or GitLab environment holds published
  releases: there is nothing to go back to.
- *Follow new versions again* removes `version`. In production the newest then waits for a yes.

### Approval rules

*What waits for you* on the app has the rules of the approvals guide as switches, in this order:

| Switch | The rule |
| --- | --- |
| Everything | `require: Person`, no other field; the ones below are then grey |
| New or updated dependencies | `Person` for the dependency files of the app's stacks, each with `*` in front, as parts may share a repository |
| What a triager or I called risky | `Person` for the label `risk/high`; says that a triager is needed, with its button |
| More than 400 lines | `Person` for `changedLinesOver: 400`, the number editable |
| Documentation needs nobody | `None` for `*.md`, last |

- **Rules the switches can't show** are kept as they are, listed in words, and edited one by one: files, labels, lines,
  and who. For each file the first rule that fits counts, and a change needs the strictest answer of its files. So the
  form puts `Person` before `None`, and warns when an earlier rule hides a later one.
- **Fewer rules act at once.** A change that waits for you merges when no rule asks for you any more. The form counts
  them: "2 changes that wait for you now will be merged." It needs a second click.
- **"This crew has no rules though the app has some"** is stored as the one rule `require: Reviewer`, since an empty
  list means "the app's".

**Who may change a rule: a person with the settings grant, not everyone who may act.** Approving is daily work. Saying
what needs approval decides who guards the app. So the server takes it only signed in and only with that grant, and a
new policy, `approval-rules-by-settings`, holds it in the cluster, whatever way the write comes:
`crewDefaults.approval`, a Crew's `approval` and `specApproval` change only for whoever may `use`
`settings.ui.thopus.io` there or can read its Secrets. The operator has that right, for copying the app's rules. On a
laptop `thopus:owner` has both, so nothing changes there.

**An agent can't get there.** Its sandbox has no account at the cluster; the one a project's sessions have may touch
Sessions only. A plan has no field for rules, environments, budgets or removal, and `CheckPlan` refuses fields it
doesn't know. Chat has no command for them. Each step keeps it so, with a test.

### Remove

Always: what goes, what stays, what stops now, and a second click. For an app or a project the person types its name.

| Remove | Refused while | Lost | Stays |
| --- | --- | --- | --- |
| A chat (#983) | – | who is in it; questions are no longer asked there | the rooms and what was said, on Slack or Matrix; decisions, in the UI |
| An environment | a part ships there: named, with a link to take it out | its token | what runs there |
| A Git host | an app or a part is on it: named | its token | the repositories |
| An agent | an app, crew, label, comparison or running work names it | its settings | its past work |
| An app | – (says how many issues are being worked on) | its plan rounds, crews, history and costs in thopus; agents stop | repositories, issues, open pull requests, what runs |
| A project | it has apps: *Remove* them first, one button does all | everything in it, its budget and tokens too | the repositories; its name can't be used again on the built-in Git host |

- **Moving a chat is remove, then connect.** A project has one chat and its host can't change. The new Chat starts
  clean, as thopus-chat keeps what it posted per Chat: what waits for a person is asked again in the new rooms, and no
  history is told. The form offers *Connect another* right after. People add themselves again, which the policy wants.
- **What the install made isn't offered**: its agents, its Git host and the projects of `gitea.projects` come back with
  the next upgrade. The page says who can.
- **The refusals are a help, not a guard**: no policy can look at other objects. If two people cross, the part says
  "environment not found" and goes on once there is one again. Each delete names the object's `uid` and
  `resourceVersion`.
- **Tokens:** the operator already deletes one that nothing names for a day. The page says to revoke it where it was
  made.
- **An app** goes as one delete of its Problem: parts and crews follow, and the operator takes its account off the Git
  host.
- **A project** goes in order, as [uninstall.md](../../install/uninstall.md) says: apps, parts and rented test machines,
  wait until they are gone, since the operator needs the tokens to clean up outside, then the namespace. The page can be
  closed; opened again, it goes on.

**The rights** go in `<ui>-settings`, so whoever sets a project up may take it down, and nobody who only acts can. It is
bound per project, and Kubernetes checks `delete` on a namespace *in* that namespace, so the grant reaches that one and
no other. The policy `projects-in-their-own-namespaces` also takes `DELETE`: only a namespace labeled `made-in=ui`. A
new probe number means no binding without the new policy. The operator doesn't get these rights itself: it gets `bind`
on that one ClusterRole, as it has for the starter's.

### The crew

One form, *Who helps*: *Sorts new issues* (triager), *Writes a plan first* (spec writer, and who approves it), *Tries
the result* (verifier), each an agent or nobody, with what one more paid run costs in words. *Who takes which label* is
a short table of routes. An agent that doesn't exist or works outside thopus where it can't is not in the list;
`specApproval` shows only with a spec writer. *The app's crews* applies one choice to all, a dry run first, as in *Where
it goes*. Cost per attempt stands with the daily budget on the app. The number of corrections is the agent's: the crew's
page shows it and links there.

### Schedules

- *When releases go out*, on the app: *each when it is done*, *every day*, *every week on …*, a time, and the browser's
  time zone. On a crew it is read only, as the app's is written over it; a hand-made crew has its own.
- *Ask for something regularly*, on the crew: every day, weekday, week or month, a time, and the request in words. Three
  examples to start from: update the dependencies, look for slow pages, tidy the docs. The cron line shows in Advanced.
  Change, *Run now* and *Remove* on each.

### The project's house rules

*Settings*, *Projects*, on each: *How code is written here* (up to 20 lines), licence, one repository or one each, and
*Draft a missing template*. Licence and layout say "for new repositories". An app with its own list says that it
replaces the project's. A template somebody said no to stands on the app's page with *Say yes after all*.

### Requests, alerts, a repository you have

- **Linear and Jira**, on the app. The operator sends their keys only to Linear's and Atlassian's own addresses, so no
  policy changes. The key is a Secret made as in Settings, named for that address; the entry comes after a dry run.
  Needs both grants, and says which is missing. `mode` starts at *Ask me first*.
- **Alerts**, in *Settings*: Alertmanager, Sentry, or anything that posts JSON; then the address and the word to paste
  there. The browser makes that word and shows it once. The port and the public name stay with whoever runs the cluster:
  without them the section says so, instead of a form that can't work.
- **A repository you have**, in *New idea*. The form asks for the Git host, the repository and the command that checks
  it, and shows the one file to commit, with a link to the Git host's page for it. That file stays the repository's own
  yes. The operator makes the part and its crew from a new optional `Problem.spec.adopt` (`repository`, `checkCommand`,
  `checkContexts`), and proposes the checks it sees on `main`. So nobody needs `create` on units and crews. Only a
  repository of that Git host's owner, as today.

### Models: an address, a price, a key for one project

These are flags today, so a change needs the installer. One list replaces three forms: *Settings*, *Model servers*,
beside *Model keys* and with the same grant. An entry has a name, an address, perhaps a key, and perhaps a price per
million tokens. An agent chooses it by name, which its form has now.

- **Where:** a ConfigMap `thopus-models` in the release's namespace, which the chart renders without `data`, so an
  upgrade leaves the entries. The proxy and the operator read it as it changes. Entries from the chart stay, and win
  over one of the same name.
- **A key never goes to a new address.** It is stored under a name with its address in it, and the proxy works that name
  out itself. It refuses the cluster's own API, link-local addresses and itself, after it has looked the name up, and
  any other private address that the install doesn't allow (`agents.modelProxy.privateServers`).
  Written and never read, as model keys are.
- **A project's own key** is an entry with the vendor's address and that key, which the project's agents choose. The key
  stays in the proxy, out of the sandbox. It separates the bill, not the permission: an agent of another project could
  be set to it. The form says so.

### What a part promises

*Backups and recovery*, on the part's page, for a stack that reads it: how much data may be lost, how fast it must be
back, who is told. It is `Unit.spec.operations`, and the operator's pull request brings it in.

## What can go wrong

| # | Somebody | What stops it |
| --- | --- | --- |
| T1 | an agent or a planner loosens a rule, ships or removes | no field in a plan, no right in a sandbox; the policy, for rules |
| T2 | who may act but not set up changes a rule | the policy, whatever client they use |
| T3 | a page from another site presses *Remove* | the write header and the sign-in's checks, as for every write; the name typed |
| T4 | a removal reaches another project, or `kube-system` | the grant is bound per project; the policy wants `made-in=ui` |
| T5 | the grant is there and the policy isn't | the probe: no policy, no binding |
| T6 | a stale page overwrites or deletes what is newer | `resourceVersion` in each write, `uid` too in each delete |
| T7 | a stored key is sent to an address of somebody's own | Linear and Jira: fixed addresses. Model servers: the key's name and the proxy's check |
| T8 | an address in *Model servers* points into the cluster | only who may set the model keys can; the proxy refuses the API and link-local always, and every other private address unless the install allows it |
| T9 | someone goes back to a version with a known hole | the page shows the pin on the app, until new versions are followed again |

## Tests without a cluster

| What | Where |
| --- | --- |
| Which switches make which rules, "staging, then production", why a part can't go there, cron from a choice | tables in `ui/src/model/` |
| Each request: every other field, path, stale version and missing sign-in refused; no answer holds a key | `ui/test/*.test.mjs` |
| The person's way at 1440 and 390 pixels, with the words and accessibility tests; who may not sees why | `ui/test/*.e2e.mjs` on the fake API |
| Rights and policies, each refused case; the project's own namespace deleted and another refused; the operator binding under its own role | envtest |
| A planner's round after each choice leaves it as it was | envtest, one case per field of the first table |
| Rights only where the grant is on, in all four modes | `test/chart` |
| The proxy: a key and another address, a name that resolves to link-local, an entry added while it runs | table tests |

What only a real cluster shows (a version going back, a project's namespace gone to the end) is one line in
[#361](https://github.com/JairJosafath/thopus/issues/361). No step waits for it.

## Steps

Each is one pull request, leaves main usable and brings its guide up to date (named in brackets; they come with #993).

| # | Step | Needs | Reserved path |
| --- | --- | --- | --- |
| 1 | Where an app goes (**done**) | – | – |
| 2 | Go back (**done**) | 1, 3 | – |
| 3 | The rights, the policies and what ran before (**done**) | – | `dist/chart/` |
| 4 | What waits for you, on the app (**done**) | 2, 3 | – |
| 5 | Remove a chat, an environment, a Git host, an agent (closes #983) (**done**) | 3 | – |
| 6 | Remove an app, a project (**done**) | 4, 5 | – |
| 7 | A crew's own rules, who helps, who takes which label, cost (**done**) | 4 | – |
| 8 | Release schedule and schedules (**done**) | 7 | – |
| 9 | The project's house rules, and a yes after a no (**done**) | 6 | – |
| 10 | Linear and Jira (**done**) | 8, 9 | – |
| 11 | Alerts (**done**) | 9 | – |
| 12 | The operator adopts a repository for an app (**done**) | 3 | `dist/chart/` |
| 13 | *I have a repository* (**done**) | 10, 12 | – |
| 14 | The proxy and the operator read a list of model servers (**done**) | 12 | `internal/modelproxy/`, `dist/chart/` |
| 15 | *Model servers* (**done**) | 11, 14 | – |
| 16 | What a part promises (**done**) | 8 | – |
| 17 | No guide says "no form" (**done**) | all, #993 | – |

**At once:** 1 and 3. **Chains:** the app's, part's and crew's pages with `ui/server.mjs`: 1, 2, 4, 7, 8, 10, 13, and 16
after 8; *Settings* with `ui/settings*.mjs`: 5, 6, 9, 11, 15; the operator and chart: 3, 12, 14. 6 and 10 touch both UI
chains. Steps 9 and 10 of [plan-with-your-own-ai.md](done/plan-with-your-own-ai.md) share `ui/server.mjs` and `problems/`,
and its step 1 the CRDs: each goes in where the chain is free.

### 1. Where an app goes

**Done.**

- **What:** the list on the app, *Send it somewhere else* on a part, the line for a new part. A patch of `/spec/deploy`,
  whole, after a `test` of the generation; it keeps each entry's `version` and `approved`.
- **Files:** `ui/server.mjs`, `ui/src/k8s/units.ts`, new `ui/src/model/whereItGoes.ts` and
  `ui/src/components/problems/WhereItGoes.tsx`, `objects/{AppPage,ProblemPage,UnitPage,DeployPages}.tsx`,
  `settings/Environments.tsx`, `ui/test/`. [deploys, aws]
- **Done when:** the e2e test sends two parts to staging and production with one click, a third that can't go is named,
  and an envtest round leaves the lists.

### 2. Go back

**Done.**

- **What:** the two buttons, the pin shown on the app and the part, one patch of `version` with `approved`.
- **Files:** `ui/server.mjs`, `ui/src/k8s/units.ts`, new `ui/src/model/goBack.ts` and `objects/GoBack.tsx`,
  `objects/DeployPages.tsx`, `problems/WhereItGoes.tsx`, `Shipped.tsx`, `ui/test/`. [deploys]
- **Done when:** the server refuses a pin without a test, or with an approval of another version; a table test in
  `internal/model` shows that this one write ships in production.
- **Chosen while building:**
  - The write tests the whole entry as the page read it, not the generation: going back is urgent, and a change
    elsewhere in the part is no reason to refuse it.
  - A version that failed, or is still on its way, is no reason to wait: the one that ran until then is offered first.
    One on its way ends first, as the operator ships one at a time; the form says so.
  - A version typed by hand that is newer than all that ran there isn't taken: it would skip the places before it.
    That is a help of the form; the server and the CRD take any version.
  - *Follow new versions again* takes a second click that says what happens to the newest, and that it ran there
    before if it did: where nobody is asked, the bad version would come straight back.

### 3. The rights, the policies and what ran before

**Done.**

- **What:** `<ui>-settings` gets `delete` on agents, chats, deploytargets, gitproviders, problems, units,
  testenvironments and its own namespace, and `create`, `patch`, `delete` on alertsources; `<ui>-reader` reads
  alertsources; `bind` for the operator; policy `approval-rules-by-settings`; `DELETE` in
  `projects-in-their-own-namespaces` with its probe at 2; `UI_ALERTS_URL` for step 11; `status.deploys[].before`. One
  step, so that the owner's path is touched once.
- **Files:** `config/policy/`, `config/ui/rbac.yaml`, `internal/controller/project_ui_settings.go`,
  `api/v1beta1/unit_types.go`, `internal/controller/unit_deploy.go`, `internal/model/deploy_ship.go`, `config/crd/`,
  `dist/chart/templates/{ui/,extras/,crd/}`, `test/chart/`, `docs/design.md`.
- **Done when:** the rows on rights of [the tests](#tests-without-a-cluster) pass, an operator with the old policy gives
  no grant, and `before` has a version once it ran and was replaced. The release note says that with OIDC changing a
  rule now takes `settingsGroups`.
- **Chosen while building:**
  - The policy also holds what loosens a rule without touching it: a Crew's label `problem` and annotation
    `problem-crew-defaults`, a Task's label `crew`, and the ownerReferences of a Problem and a Crew. A missing owner
    makes the cluster delete the Crew, and a Task without one has no rules.
  - It excepts no ServiceAccount, unlike the other settings policies: nothing thopus installs writes rules.
  - `bind` is a ClusterRole of its own next to `<ui>-settings`, on that one name.
  - `before` keeps ten versions, the latest first.

### 4. What waits for you

**Done.**

- **What:** the switches, own rules, the count of changes that would merge, who may.
- **Files:** `ui/server.mjs`, new `ui/src/model/{approvalRules,approvalOutlook}.ts` and
  `ui/src/components/problems/{ApprovalRules,WhatWaits}.tsx`, `ui/src/k8s/problems.ts`, `ui/test/`, `docs/design.md`.
  [approvals]
- **Done when:** the four rules of the guide come out of four clicks, rules written by hand come back unchanged after a
  save, and who may only act sees them read only, with why.
- **Chosen while building:**
  - The page sends the list it read, not the `resourceVersion`: a prompt or a status written meanwhile is no reason to
    refuse a person. The server compares the whole list, then writes after a test of the `generation` it just read, and
    looks again when that moved. So nobody's rule is undone, and no rule is lost to a prompt.
  - A list that lets a waiting change merge takes a second click, which names the changes. What the page can't work
    out from what a change keeps in its status, it calls *may be merged*, and asks as well. The page's answers and the
    operator's are held together by one table that both test, `ui/src/model/testdata/approval/answers.json`.
  - A crew with rules of its own is named, with a link, and its changes aren't counted: the app's rules don't hold there.
  - A new rule that asks for a person goes before those that ask for less, as the first that fits a file counts. A rule
    hidden by an earlier one says so, with *Put this first*.
  - Where nobody signs in, the rules are read only: the server can't tell who may change what guards the app.
  - The form, `ApprovalRules.tsx`, takes any list of rules and what it does to waiting changes, for step 7.
- **Left:** the button that gives a crew a triager is step 7's; until then the form says that nobody but you puts the
  label on.

### 5. Remove an entry of Settings

**Done.**

- **What:** the four rows of the table, *Connect another* after a chat.
- **Files:** `ui/settings.mjs`, `ui/settings-agents.mjs`,
  `ui/src/components/settings/{entries,Chats,Environments,GitHosts,Agents}.tsx`, `ui/src/model/settings.ts`, `ui/test/`,
  `docs/design.md` (*Out of reach*). [matrix, deploys, models]
- **Done when:** the e2e test disconnects a chat after reading what stops and connects another; somebody without the
  grant sees why they can't; an entry in use is refused with the names. A Go test of `internal/chatbot` shows that a new
  Chat asks what still waits, and only that.
- **Chosen while building:**
  - The page sends the `uid` and the `generation` it showed, not the `resourceVersion`: the operator writes a status all
    the time, which would refuse a person for nothing. The server's delete names the `uid` and the `resourceVersion` it
    just read, and looks again, at the uses too, when that moved.
  - It is `POST .../<name>/remove`, as the module's other verbs are, since a proxy may drop the body of a `DELETE`.
  - One module says what uses an entry, for the page and the server (`ui/settings-uses.mjs`). A list that can't be read
    counts as in use.
  - Not offered, beside what the install made: a Git host with `ci` or `packages` and an Argo CD environment. The page
    could not bring them back.
  - An outside agent goes in *Account settings*, by the person it acts for alone, as its other forms.
  - A comparison counts until it is done, out of budget or without its part; a task until it is merged, approved or
    failed.
- **Left:** a Scorer's judge is named since step 14. An agent that an app or a crew names is freed
  in step 7. The outside agent of somebody who left is removed by whoever runs the cluster.

### 6. Remove an app or a project

**Done.**

- **What:** both, with the name typed, the order for a project and its progress after a reload.
- **Files:** new `ui/settings-remove-project.mjs`, `ui/settings-{remove,uses,projects}.mjs`,
  `ui/src/model/{removal,removing,story}.ts`, `ui/src/components/settings/{Projects,ProjectRemoval,RemoveFacts}.tsx`,
  `problems/RemoveApp.tsx`, `objects/{AppPage,ProblemPage}.tsx`, `ui/test/`. [steer, operate]
- **Done when:** the server deletes no namespace while an app, part or test machine is left, and none without the label;
  a removal cut short goes on.
- **Chosen while building:**
  - The page drives a project's removal, one step a request, and the server keeps nothing: that it began, and when, is
    the annotation `factory.thopus.io/removing` on the Project. Each step lists what is there, deletes what doesn't go
    yet, and answers what is left. So a reload, another browser or somebody else who may goes on where it was. The price
    is that it stands still while nobody has the page open, which the page says. The operator could go on by itself, but
    it would need the right to delete namespaces, which this plan keeps from it.
  - The server deletes the namespace only after a step whose fresh lists of apps, parts, test machines and outside
    agents were all empty. A list that can't be read counts as something left. An app made in the instant between that
    look and the delete goes along: Kubernetes has no delete that asks for an empty namespace.
  - The UI may not read namespaces. A dry run of the delete, made as the person, answers with the namespace: the
    policy refuses one without the label, and the server looks at the label too, for who the policy lets pass. It runs
    before the first delete, so nobody loses the apps of a project that can't go, and again before the last.
  - Only what the person said yes to goes. The request names the apps the page showed, and another one refuses it. What
    is made after the start stays, and is named: *Remove these too* or *Stop and keep the project*.
  - An app is deleted in the foreground, so that it stays on its page, *Being removed*, until its parts are gone. Its
    `generation` isn't compared, as a prompt or a round moves it; the name typed and the `uid` say which it is.
  - Since #1027 a part waits up to ten minutes for a Git host that doesn't answer, and test machines up to fifteen, a
    rented Mac a day more. The page says for each what it waits for and until when, from its finalizers and its
    `deletionTimestamp`. The UI may not read Events, so it says in general that access may be left on the Git host.
  - A project without `spec.starter` wasn't made in the UI, so it has no *Remove*: an upgrade may bring it back. Its
    apps can be removed.
  - While a project goes, no new idea starts in it, and its pages say why.
- **Left:** the page can't name the account that stays on a Git host, which the Event `AgentAccessLeft` does: reading
  Events is a right of `dist/chart/`. A person may still make an app in a project that is going with their own tools.

### 7. The crew

**Done.**

- **What:** [The crew](#the-crew), and its own rules with step 4's component.
- **Files:** `ui/server.mjs`, `ui/src/k8s/{crews,problems}.ts`, new `ui/src/model/crewHelpers.ts` and
  `ui/src/components/crews/`, `problems/{AppCrews,GiveTriager,ProblemSettings,WhatWaits}.tsx`,
  `objects/CrewPage.tsx`, `ui/test/`, `internal/controller/{problem_crew_defaults,task_controller}.go`,
  `docs/design.md`. [approvals, models, write-issues, cost, crews]
- **Done when:** each field can be set, changed and taken away, for one crew and for all; *Use the app's again* clears
  the field.
- **Chosen while building:**
  - A crew's own rules take the same right as the app's. So do who helps and the labels, as agents are a setting. Cost
    per attempt takes the right to act, as the daily budget beside it.
  - *Use the app's again* counts at once. A crew without rules has the app's ([rules hold for every
    change](rules-hold-for-every-change.md)), and one without a limit now has the app's too, before the operator
    writes it on the crew.
  - *Use the app's again* shows the app's rules first, and names the changes that wait now and would merge. The forms
    count work that a person started too, by the rules of its part (`ui/src/model/changeRules.ts`, as `RulesFor`), also
    where nobody tries the result any more.
  - No rules on a crew means the app's. A person who turns all of them off for one crew, under an app that has some,
    saves one rule that says so: the reviewer is enough.
  - Taking away the agent that writes plans takes who approves them with it. *The reviewer is enough* names the plans
    that wait for you now and go ahead, and asks a second time.
  - For all crews a choice that differs opens as *As it is now in each*, and only what a person chooses anew is
    written. One table of labels takes the place of all; the form names the crews that lose lines by it.
  - The page of a crew shows the agent that tries the result for a label, which it left out.
  - The button that gives a triager, step 4's rest, stands under *What is called risky*, for the crews without one.
- **Left:** a Scorer's judge is named among an agent's uses since step 14. The words of the guides are step 17's.

### 8. Schedules

**Done.**

- **What:** [Schedules](#schedules).
- **Files:** new `ui/schedules.mjs`, `ui/src/model/timing.ts` and
  `ui/src/components/crews/{Schedules,WhenReleases,TimingFields}.tsx`; `ui/server.mjs`, `ui/src/k8s/{crews,problems}.ts`,
  `objects/{CrewPage,CrewActions,ObjectPage}.tsx`, `ui/test/`, `docs/design.md`. [schedules]
- **Done when:** a table test goes from each choice to its cron and back, and a cron it can't show stays as it is.
- **Chosen while building:**
  - What is stored names the browser's time zone, never an offset, so a time stays the same on the person's clock when
    it changes. One stored in another zone shows at the person's time, with what it is set to. Left alone, it stays in
    its zone; one tick keeps it at the person's time instead.
  - A save sends only what was changed. A cron line that no choice says opens as *As it is now*, and a change of the
    words leaves the line and its zone as they are. Outside Advanced it reads *At times somebody wrote by hand*.
  - The operator counts a changed time from the last one, so a time that has passed since then starts work, or sends a
    release, right after the save. The form says so, and its button does too. A new request waits for its next time.
  - A time that the clocks skip or show twice is said with its date. The month goes to day 28, which each has.
  - *Run now* asks a second time: it starts one issue, what an attempt and the day may cost, and what it waits for.
  - Both take the right to act, as *Run now* and the budget beside them do. The server compares the whole entry that
    the page read, so a list that moved never loses another request.
  - *When releases go out* is a panel of its own under *Where it goes*. An app that chose nothing shows what the
    operator does then: every day at 18:00 UTC. On a crew that an app made it is read only, with the link.
  - A request gets its name from its first words. Its issues are called by it, so the page shows it, and it stays when
    the words change.
- **Left:** a proposal of a quality standard still asks for its time zone, as [design.md](../../design.md) says. The words
  of the guides, and the picture of [schedules](../../guides/schedules.md), are step 17's.

### 9. House rules

**Done.**

- **What:** [the section above](#the-projects-house-rules).
- **Files:** `ui/settings-projects.mjs`, `ui/src/model/houseRules.ts`,
  `ui/src/components/settings/{Projects,HouseRules,SettingForm}.tsx`, `problems/{AnswerTemplate,HowWritten}.tsx`,
  `objects/{AppPage,ProblemPage,ObjectPage}.tsx`, `ui/test/`, `internal/controller/problem_draft.go`,
  `docs/design.md`. [better-results, shared-templates]
- **Done when:** the server takes these four fields and no other, and a declined template gets a yes in the e2e test.
- **Chosen while building:**
  - Everybody sees a project's rules in a card of their own; the button is for who may change its settings.
  - Only a rule that was changed is sent, with what it was when the form opened. Two people who change different rules
    both keep theirs; the second to change the same one hears that somebody was first, and nothing is written.
  - A sentence written by hand over several lines doesn't fit a field with a sentence a line. It is shown above the
    field, and stays where it was in the list.
  - The app's settings show the list that holds for it, and say whose it is. An app's own list is only shown there.
  - The template somebody said no to is a panel of the app's *Story*. After the yes it says so until the
    template is installed. The question that a round asks after a no named a field; it now names the page.
- **Left:** an app's own list and layout are still written and taken away by hand: this step is the project's. The
  words of the guides are step 17's.

### 10. Linear and Jira

**Done.**

- **What:** connect, replace the key, change the mode, take away. `accepted` and `declined` stay as they are.
- **Files:** new `ui/settings-requests.mjs`, `ui/settings.mjs`, `ui/settings-projects.mjs`, `ui/Dockerfile`, new
  `ui/src/model/requestSources.ts` and `ui/src/components/problems/RequestSources.tsx`,
  `objects/{AppPage,ProblemPage,ObjectPage}.tsx`, `internal/controller/project_ui_secrets.go` (it also looks at
  Problems and AlertSources at once), `ui/test/`, `docs/design.md`. [requests]
- **Done when:** a second source for the same team is refused in words, and no answer holds the key.
- **Chosen while building:**
  - The panel is on the app's *Settings*, after what waits for you. Everybody sees what the app reads and whether it
    works; the buttons are for who holds both rights, and else it says which one is missing and who has it.
  - A new source always asks first; the form has no field for it. *Let each one through* says who may then give work
    to the agents and who pays, and that what waits now goes through too.
  - A write goes to the source the page showed: its name, and the team or project it reads. One that somebody changed
    or took away since is refused, and the rest of the entry, `accepted` and `declined` too, stays as it is stored.
  - The operator has one condition for all of an app's sources and names the first that fails. So the others say *Not
    known now* while one fails, and not that they work.
  - Jira asks for the cloud ID. The form links to the site's own page that shows it, and thopus calls no address that
    somebody typed.
  - Where one reads can't be changed: disconnect it and connect it anew, as its key was given for that place.
- **Left:** the states that end an item in a Jira project with a workflow of its own (`close`) are still set by hand;
  the page says so when closing fails. A state for each source needs a change of the operator. The words of the guides
  are step 17's.

### 11. Alerts

**Done.**

- **What:** the section, only where the server knows the address that senders use (`UI_ALERTS_URL`).
- **Files:** new `ui/settings-alerts.mjs`, `ui/settings.mjs`, `ui/settings-remove.mjs`, `ui/server.mjs`,
  `ui/Dockerfile`, new `ui/src/model/alerts.ts` and `ui/src/components/settings/Alerts.tsx`, `ui/src/k8s/`,
  `ui/test/`, `docs/design.md`. [alerts]
- **Done when:** each of the three types is connected and removed in the e2e test, and the word is shown once.
- **Chosen while building:**
  - The browser shows the word only after the server stored it, so nobody copies one that opens nothing. It is in the
    memory of that card alone, and gone when the card, the section or the page is left. A lost word is replaced.
  - Before a tool is connected the form says that each alert becomes an issue, for which parts an agent sorts new
    issues, so that agents may start on a fix unasked, and that whoever pays for the project's model keys pays for it.
  - After it, the card and the list say whether anything has come in yet, and how many alerts named no known part.
  - A new word names the entry as the page showed it, its UID and generation. So the second of two people is told, and
    no word is replaced unseen.
  - A tool that posts JSON sends the word along (`Bearer`). One set up by hand to sign with it has to send the new word
    instead, and the form for a new word says so.
  - What Alertmanager needs is there to copy, and names a file for the word: the word is not in the text.
  - Labels, rules, the daily limit and the time between comments have no form. What somebody set by hand is said, kept
    with a new word, and named as lost before the tool is disconnected.
- **Left:** forms for those. Alerts refused for a wrong word are not in the status, so the page says where to look for
  them in the tool. The words of the guides are step 17's.

### 12. The operator adopts

**Done.**

- **What:** `Problem.spec.adopt`, immutable, not with `idea`; the Unit and Crew as `thopus-session adopt` writes them; a
  condition for "the file isn't there yet" and one for the checks it proposes.
- **Names, for step 13:**
  - `Problem.spec.adopt`: `repository` (a bare name, which the Unit and the Crew get too), `checkCommand`,
    `checkContexts`; with `spec.gitProviderRef` for the Git host.
  - `Problem.status.adoption`: `repositoryURL` (its page, for a link), `identity` (the text of `.thopus.yaml` to show),
    `checkContexts` (the proposal, empty when there is none).
  - Condition `Adopted`: `True` `Adopted`; `False` `WaitingForFile`, `NameTaken`, `UnitDeleted`, `Adopting`, or the
    Unit's own reason.
  - Condition `ChecksProposed`: `True` `ChecksProposed`; `False` `ChecksFound`, `NoChecksToPropose`. Absent until the
    repository is adopted. A person takes the proposal by a patch of the Unit's `spec.checkContexts`.
- **Decisions:** the operator doesn't take its own proposal, since that chooses what guards somebody's `main`. A missing
  repository, an empty one and another project's all read `WaitingForFile`, so a Problem tells nobody which private
  repositories an owner has. The rest is in [the design](../../design.md), "Adopting from the Problem".
- **Files:** `api/v1beta1/problem_types.go`, `config/crd/`, new `internal/controller/problem_adopt.go`,
  `internal/model/`, `dist/chart/templates/crd/` (a copy), `docs/design.md`.
- **Done when:** envtest goes from the Problem to a Unit that waits for the file, then works; a repository without the
  file is never written to; `test/compat` passes.

### 13. *I have a repository*

- **Files:** `problems/NewProblem.tsx`, `ui/server.mjs`, `ui/src/model/appHost.ts`, `ui/test/`. [adopt]
- **Done when:** the e2e test goes from the form through the file to a working crew.
- **Status: done.** `ui/test/i-have-a-repository.e2e.mjs` is that test. The states are in `ui/src/model/adoption.ts`.
- **Chosen while building:**
  - *The app is made first, then the file is shown.* The operator writes the file's text, so the page never makes up its
    own. The same dialog shows it, and the app's page keeps showing it until thopus sees it.
  - *While the file isn't seen, the page says only that,* and lists what to look at: the text, the branch, the
    repository, the account's access. It says that it can't tell which, as the operator doesn't say.
  - *An address of another owner or host is refused in the form,* in words. The CRD takes a bare name, so dropping the
    rest would adopt another repository than the one meant.
  - *The proposed checks are ticked, and one click takes them.* A person may take fewer, never none, and never one that
    isn't proposed: the server compares with the stored proposal. That needs the right to change the project's settings.
  - *A proposal that changes under the page stops the button* until the person looks again, so nobody chooses a check
    they didn't see.
  - *A check named `check…` guards main without a choice.* That is the operator's default. The form and the file's page
    say so before the file is added.
  - *Only the file's name is filled in on the Git host's page.* The text is copied with a button.
- **Left:** other checks after the first choice are changed by hand, as for any part. The words of the guides are step
  17's.

### 14. Model servers, underneath

- **What:** the ConfigMap, both readers, `get` and `patch` on it by name in `<ui>-credentials`.
- **Files:** `internal/modelproxy/`, `cmd/model-proxy/`, `cmd/main.go`, `internal/model/prices.go`,
  `dist/chart/templates/{model-proxy,manager,ui}/`, `config/ui/`, `test/chart/`.
- **Done when:** the proxy's row of the tests passes, and an install that has no entries behaves as before.
- **Status: done.** The rules are in [the design](../../design.md#model-servers).
- **Chosen while building:**
  - *One key of the ConfigMap per server, in JSON.* Adding, changing and removing one is a merge patch of that key, so two
    people who change two servers don't undo each other, and a broken entry breaks itself alone.
  - *An entry names no key.* Its place in the Secret follows from its name and address. With a field for it, an entry
    could ask for the Claude token and send it anywhere.
  - *Private addresses are refused unless the install allows them.* First the rest was left to the cluster's network
    policy, but most clusters have none for this namespace, and an agent could have reached any service through the
    proxy. This makes the fence no weaker than it is. The installer's own upstreams need no permission.
  - *The proxy dials the address it checked,* and ignores a proxy from its environment: else a name could answer
    twice, first with a public address.
  - *The operator mounts the list as the proxy does,* with the proxy's reader. It needs no right for it, and the two can't
    disagree about an entry.
  - *A price per server, not per model of a server.* The model's own (`manager.modelPrices`) wins over it.
  - *A budget waits for a price,* `ModelNotPriced`, rather than count the run as free or guess. Only for servers of the
    list: an install without entries goes on as it did.
  - *An agent that is a Scorer's judge* is named when a person removes it, and the page says that whoever runs the cluster
    names another judge, as no page changes a Scorer.
- **For step 15:**
  - The key's name in the Secret: `server.<name>.<first 20 hex digits of the SHA-256 of the url as written>`. A changed
    address needs the key again, and the old one stays in the Secret until the page removes it.
  - A price: *It costs nothing* (0) and *I don't know* (no price) are two choices.
  - The page can't see the install's upstreams, which win over a server of the same name, nor which private
    addresses it allows. A server that is refused shows it when an agent calls it.
  - A change takes about a minute to arrive. A key to an `http` address travels in the clear, which the page can say.

### 15. *Model servers*

- **Files:** `ui/credentials.mjs`, new `ui/src/components/settings/ModelServers.tsx`, `settings/{ModelKeys,Agents}.tsx`,
  `ui/test/`. [models, cost]
- **Done when:** the e2e test adds a server without a key and one with, and an agent chooses it; a changed address asks
  for the key again.
- **Status: done.** The rules are in [the design](../../design.md#model-servers).
- **Chosen while building:**
  - *A module of its own,* `ui/model-servers.mjs`; the Secret's reads and writes stay in `ui/credentials.mjs`, for both.
  - *The entry first, then the key.* A key without its entry would be left where nobody looks. The other way round the page
    says *No key yet*, and *Change* mends it.
  - *One table holds both readers,* `test/chart/testdata/model-servers.json`: the proxy's in Go and the page's in
    JavaScript, for what is an entry and what its key is called.
  - *What the installer set is read from the proxy's pod:* its servers' names, the private addresses it allows and the
    Secret it reads. It needs no new right. So the page refuses a taken name, and says before the save that an
    address won't be reached. The proxy still decides.
  - *A server may go while agents use it,* unlike the entries of step 5, after the page named them: a server that
    leaks or costs too much must be able to go at once. An agent the page didn't show refuses the removal.
  - *What it costs has no default.* A guess of *It costs nothing* would make a budget count nothing.
  - *Work that waits for a price* is a decision that leads to this page.
- **Left:** a server isn't tried when it is saved, so a wrong address or key shows at an agent's first run.

### 16. What a part promises

**Done.**

- **What:** *Backups and recovery* on the part's page, under *Where it ships*: what holds now, what was asked and isn't
  in the code yet, where its pull request stands, and the form.
- **Files:** `ui/server.mjs`, `ui/src/k8s/units.ts`, `objects/UnitOperations.tsx`, `objects/UnitPage.tsx`,
  `ui/src/model/operations.ts`, `ui/test/`. [aws]
- **Done when:** the form shows only for a stack that reads it, and sends only fields the CRD has.
- **Chosen while building:**
  - A stack reads it when the operator recorded the block in the part's status; until the part is made, when its
    Framework says `readsOperations`. A block written on another stack is shown, with the sentence that it doesn't
    count, and no form.
  - One save sends only what changed, each field after a test of what the page read. So two people who change
    different promises both keep theirs, and on the same one the second is told and looks again.
  - The usual times and terms are a list, and one that somebody wrote by hand is in it too, so it stays unless changed.
    A default is shown with the operator's value from the status; the UI keeps no copy of it (#1210).
  - The form says what each choice does and costs: the first two are goals that switch nothing; longer backups and
    copies cost money; a second region has to be prepared first, or production gets no new version. It says that a
    promise holds only once its pull request is merged and a version with it has shipped to production.
  - A website has no daily backups, but keeps earlier versions of its files; its form says so and offers no copy.
  - No form for a repository the operator adopted: it can't put the change into code it didn't make.
  - It takes the right that where a part ships takes, not the one for settings.
- **Left:** the guides' words that it has no form (step 17).

### 17. The guides

**Done.**

- **What:** the last sentences that say "no form"; a check in `docs/site` that the words stand only in Advanced and on a
  list with the items below; `docs/reference/status.md`; the evidence, `docs/screenshots/994-everyday-settings.txt`.
- **Done when:** the list of the check holds only [what stays](#not-in-this-plan).
- **Chosen while building:**
  - The check (`docs/site/internal/noform`) reads whole paragraphs, since such a sentence often runs over two lines. The
    words pass only beside a link to a page on the list, and an entry that no page for users links to is a warning.
  - No page for users has the words now, not even for what stays: a guide says who does it, in one sentence. *Configuration*
    has that list in one table.
  - A page for users links to the same thing from a file at most once, and only where it helps someone who runs the
    cluster.
- **Left:** see the pull request.
- **Evidence:** [994-everyday-settings.txt](../../screenshots/994-everyday-settings.txt).

## Needs the owner

A yes to both frees every step; nobody has to ask again.

| # | What | My choice, and why |
| --- | --- | --- |
| O1 | **Who may do what** (reserved by [GOVERNANCE.md](../../../GOVERNANCE.md)). (a) Whoever may set a project up may also remove what is in it, and the project. (b) With company sign-in, changing an approval rule takes the right to change settings; approving stays as it is. (c) Whoever may set the model keys may also add a model server and its price | **Yes to all.** (a) Removing needs a command today; the right reaches only projects made in the UI, and is off by default with company sign-in. (b) It is stricter than now. (c) It is the same trust: whoever holds the keys decides who gets paid |
| O2 | **Reserved paths.** `dist/chart/` in steps 3, 12 and 14: the UI's rights and one address, the copies of policies and of two CRDs, the model servers' list. `internal/modelproxy/` in step 14: it reads the list, and refuses a key for another address | **Yes, for these three steps.** Everything else is `ui/`, `docs/` and unreserved Go. If the proxy is a no, only 14 and 15 fall away, and those two items stay with whoever runs the cluster |

No step needs `hack/`, `Makefile`, `.github/`, `.claude/`, `internal/agentrunner/` or the fence.

## Done when

- Each item of #994 has its place, and #983's two browser tests pass:

  | Asked | Step |
  | --- | --- |
  | Ship, go back, rules, remove | 1, 2, 4 to 7 |
  | Cost of an attempt, verifier, triager, spec writer, routes | 7 |
  | Corrections of a failed issue | there today, in *Agents*; 7 links to it |
  | Release schedule, own schedules | 8 |
  | Preferences, licence, layout, drafts, a no taken back | 9 |
  | Linear and Jira, alerts, a repository you have | 10 to 13 |
  | A model server, a price, a project's own key | 14, 15 |

- Step 17's check passes.

## Not in this plan

- **Stays with whoever runs the cluster**, as #994 says: monitoring, the built-in Gitea's own settings, Argo CD, a
  Matrix homeserver of your own, the cluster's AWS issuer, test environments, own templates (a Standard too) and
  Scorers. The port and public name for alerts are the same kind of thing.
- **Stopping what runs** in an environment. thopus never deletes a stack; the page links to where it runs.
- **Deleting repositories.** Only the Git host does that.
- **Removing one part of an app.** The planner merges parts, and a prompt asks for it.
