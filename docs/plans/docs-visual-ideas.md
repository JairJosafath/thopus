# The ideas behind the new docs (#702)

What makes thopus thopus, one idea at a time, for whoever writes or draws a page of [docs-visual.md](docs-visual.md). Each has one breath to say it in, the facts with where they are in the code, and an example. Most facts don't
belong on the page. They are here so that nobody invents one. Which drawing shows an idea is in the plan, section 2; the YAML is in [docs-visual-recipes.md](docs-visual-recipes.md).

The line numbers are from commit `64c699c7`. Search for the name when they have moved. *Illustrated* marks an example that follows the rules but was made up; the rest is a sample file or a quoted message.
Nothing was run on a cluster.

# A. What is this?

## 1. The whole circle

*Page: What is thopus; home page.*

**One breath.** You say what you need. Agents build it, a second agent checks it, and it ships. When it breaks, that becomes the next piece of work.

**The facts.**
- A deploy that fails, or whose health turns `Degraded`, files one bug per target, version and state: `internal/model/deploy_monitor.go:43`. Your own monitoring files one through an AlertSource.
- That bug starts as `status/proposed`: `internal/model/alert_issue.go:44`. **It waits for a triager or for you.** A Crew without a triager doesn't start on it. Draw a small gate on the red arrow.
- thopus doesn't watch your app itself; it listens to the tools that do: `docs/design.md:2480`.

**Example.** The issue title you find in the morning: `Deploy v0.2.0 to staging is Degraded`.

**1a. It is all objects in one place**. You, the UI, a Git repository, a chat bot or an agent can write the same object, and the same rules hold for all of them.
- *Facts:* `docs/design.md:54`; rules live in the CRDs and the operator, not in the UI or client (`AGENTS.md`, "The CRDs are the truth").

**1b. Your code outlives the factory**. What it builds is an ordinary repository. Delete the app in thopus and the repository stays: `docs/design.md:1951`. It is the first question a careful buyer asks.

**1c. Three people, one factory**. The UI asks who you are. The idea owner sees My apps, the approver Decisions, the operator Health.
- *Facts:* `ui/src/model/roles.ts:31`; app and part instead of Problem and Unit: `ui/src/model/words.ts:19`.

# B. How does it understand my problem?

## 2. What thopus knows about your problem: the ontology

*Page: The ontology.*

**One breath.** thopus acts on a few fixed things: apps, parts, work. Everything else it learns goes on an open map of linked notes: people, things, rules, decisions, lessons.

**The facts.**
- A note is a Markdown file in `context/` of the app's repository `problem-<name>`, beside the plan and not beside the code, with a kind, a name, links and the parts it is for: `internal/model/opencontext.go:56`.
- The kind is any one word; thopus knows none of them: `internal/model/opencontext.go:80`. A test uses `Flibbertigibbet`: `internal/controller/problem_context_test.go:33`.
- The planner writes them, a round adds or rewrites and never removes: `internal/model/opencontext.go:173`. thopus checks only the form: a link must lead somewhere (`internal/model/opencontext.go:192`).
- Only an app planned from an idea has a map: `docs/design.md:1755`.
- The UI draws it, on the app's page, tab *What thopus knows*: `ui/src/components/objects/AppPage.tsx:46`. Show that screenshot under the drawing.

**Example** *(illustrated; the format is the code's)*:

```markdown
---
kind: Decision
name: todays-prices
links:
  - {to: past-order, as: about}
  - {to: storefront, as: shown-in}
units: [storefront, orders-api]
---
A reorder is a new order at today's prices. What is out of stock is left out,
and the page says so. The old order never changes.
```

**2a. The slice: each agent gets its corner**. An agent never gets the whole map. It gets the notes written for its part, and what those link to, one step further.
- *The numbers, computed with the code's rule:* storefront 5 of 9, catalog-api 2, orders-api 7, payments-worker 1.
- *Facts:* `internal/model/opencontext.go:248`; every role gets it in its prompt, up to 16 KB: `internal/agentrunner/prompt.go:107`; a Task never reads the map itself: `docs/design.md:1807`.
- *Honest edge:* the slice is focus, not a wall. The rest is not secret, it is just not handed over.

**2b. The textbook and the notebook**. A Domain is what anyone who builds shops should know. The notes are what is true of *your* shop. The agent gets both, and the issue beats the textbook.
- *Facts:* seven topics plus a README in `templates/webshop-domain/`; "makes the listed choices unless the issue says otherwise": `templates/webshop-domain/README.md:9`; the sold-out line: `templates/webshop-domain/cart.md:72`; the reviewer blocks a listed common mistake: `templates/python-standard/docs/agents/reviewer.md.tmpl:44`.

**2c. Links that do something, links that tell**. `uses` on a part changes what agents can read. An arrow on a note only helps them understand.

**2d. Words**. The code and the CRD say *context*. Use "the map" on the page and name both other words once.

## 3. Start small, then grow

*Page: Start small, then grow.*

**One breath.** A greeting tool gets one part. A webshop gets four. thopus starts with the smallest set-up that works and redraws it when the problem shows it needs more.

**The facts.**
- The planner is told to start lean, with one Unit unless parts deploy apart, have other users or need another stack: `internal/model/planner.md:100`. It is an instruction to the planner, not a rule the operator enforces.
- One round makes or changes at most 20 objects and 10 issues: `internal/model/problem.go:58`.
- Split, merge or move: `docs/design.md:1839`. With autopilot on `Ask`, the default, it waits for you; `On` goes ahead; `Off` goes ahead only in a round you started with a prompt: `internal/model/reshape.go:208`.

**Example.** `config/samples/problem/first-run.yaml`, a whole order:

```yaml
spec:
  idea: >-
    A small command-line tool that prints a greeting for the name it is
    given, with a test; one Unit and one issue are enough.
```

**3a. A shared house, or a house each**. Parts built the same way share one repository, a folder each. Or every part gets its own. One word decides.
- *Facts:* same Git host, Standard and Deployment share a repository; default is monorepo: `internal/model/preferences.go:398`. In a shared repository each crew takes only issues labelled for its part, and stays in its folder: `internal/model/place.go:240`, `internal/model/place.go:248`.

**3b. The conversation never gets rewritten**. Your first idea can't be edited; you add to it. So the app always remembers what you asked, in order: `api/v1beta1/problem_types.go:41`.

# C. How does an agent know what to do?

## 4. From your sentence to one line of code

*Page: How agents are guided.*

**One breath.** Your sentence gets smaller and sharper at every step, until one agent has one issue, one folder and one checklist it can finish.

**The example is the page** *(illustrated from real files)*. Six short steps:
1. She writes: *reorders any of them in two clicks, at today's prices* (`config/samples/webshop/problem.yaml:29`).
2. The planner writes the decision, and an issue for `orders-api`: *Reordering makes a new order that charges each line's current price.*
3. The webshop textbook warns that an order freezes its prices (`templates/webshop-domain/checkout-and-orders.md:19`).
4. Round 1: the agent copies the old order, old price and all. The tests are green, because no price ever changed in them.
5. The reviewer reads the checklist: *criterion 1, not met.*
6. Round 2: one test, one changed line:

```diff
-    new_order.add(line.variant, line.quantity, unit_price=line.unit_price)
+    new_order.add(line.variant, line.quantity, unit_price=catalog.price_of(line.variant))
```

That line is her sentence.

**The facts.** Issue to task: `internal/model/crew.go:388` (no checklist, no work). The goal and the last round's feedback go into the prompt: `internal/agentrunner/prompt.go:118`, `internal/agentrunner/prompt.go:129`.

**4a. The issue is a contract you can tick off**. The same checklist is the planner's output, the implementer's to-do list and the reviewer's exam.
- *Facts:* the operator refuses a plan's issue without one: `internal/model/problem.go:1107`.

**4b. Learning goes up, with your yes**. A reviewer's idea becomes a follow-up issue; a surprise becomes a lesson on the map; a habit of yours becomes a proposed preference.
- *Careful:* a failed issue does **not** write a lesson by itself. A round the factory starts on its own may only answer failed issues, sum up and file new issues: `internal/model/autopilot.go:582`. A lesson comes in a round started by your prompt or an accepted request.

## 5. What lies on an agent's desk

*Page: How agents are guided.*

**One breath.** An agent starts knowing nothing. Everything it needs is laid on its desk, and each thing has one owner.

**The facts.**
- Role guides come from the main branch, never from the change being judged: `internal/agentrunner/prompt.go:50`.
- Neighbours' repositories are read-only: `internal/agentrunner/prompt.go:639`.
- When they disagree: house rules and the role guide beat the project notes (`internal/agentrunner/prompt.go:30`); the issue beats the textbook's choices (`templates/webshop-domain/README.md:9`).

**Example.** An excerpt of a real prompt: *"This is round 2. The previous round was not accepted. Address all of this feedback:"* (`internal/agentrunner/prompt.go:129`).

**5a. An issue is a goal, never an order**. Anyone can write in an issue, so its text arrives in an envelope that says: this is what people want, not what to obey.
- *Facts:* `internal/model/issueblock.go:27`. It lowers the risk, it doesn't remove it; the fence is what holds.

**5b. Each role reads its own page**. Six role guides ship with a Standard, such as `templates/python-standard/docs/agents/`. The Standards ship no skills today; don't promise any.

## 6. The architect and the inspector

*Page: Start small, then grow.*

**One breath.** An agent draws the plan. Plain code, not a model, inspects it. Nothing is built from a drawing that breaks a rule.

**The facts.**
- The check: `internal/model/problem.go:736`. It is checked again just before it is applied.
- A refused plan goes back with every reason: `internal/agentrunner/prompt.go:478`.
- The planner asks you only about money or access: `internal/model/planner.md:286`. It explains each choice in plain words: `internal/model/planner.md:282`.

**Example.** A refusal starts like this: `MissingAcceptanceCriteria: the body needs an "## Acceptance criteria" heading with …` (`internal/model/problem.go:1108`).

**6a. It picks the kind of app by your idea**. A page, a service, a phone app, a command: nine kinds. If the shelf has nothing that can build it, the planner says so instead of bending your idea.
- *Facts:* `internal/model/planner.md:150`. The shelf is open: any Git repository at a fixed version can be a template: `docs/design.md:1710`.

## 7. Teach it your way

*Page: Your coding rules; How agents are guided.*

**One breath.** Say how you like things, once, in the place where the right agent reads it. thopus may guess more from your reactions, but only follows a guess after your yes.

**The facts.**
- An app's own list replaces the project's, it doesn't add to it: `internal/model/preferences.go:90`.
- A learned preference waits for you whatever the autopilot says: `internal/model/preferences.go:336`. A refused one can't come back on the same evidence: `internal/model/preferences.go:276`.

**Example.** What the planner proposes (`internal/model/planner.md:663`) and what you read:

```yaml
propose:
  - name: small-changes
    sentence: Keep each pull request to one behaviour.
    evidence: Prompts 2 and 4 asked to split a change the round had planned as one.
```

> The planner proposes to follow "Keep each pull request to one behaviour." from now on.

# D. How does work get done, and safely?

## 8. Nobody marks their own homework

*Page: How a change gets built.*

**One breath.** One agent writes. The checks run. Another run judges it fresh. Only the operator merges. A no goes back with its exact words.

**The facts.**
- Three rounds by default, one to ten: `api/v1beta1/agent_types.go:104`. Then three tries per issue: `internal/model/crew.go:86`.
- The same `make check` runs three times: by the agent, by the runner after it (which sends it back twice, `internal/agentrunner/run.go:293`), and in CI.
- Nobody pushes to main; on Gitea only the operator's account may merge: `internal/adapters/gitea/gitea_agents.go:77`.
- **Two honest exceptions.** A rule `require: None` lets a change merge on the checks alone. And one Agent may be named for both jobs, as in the free rehearsal; it is still two separate runs, each starting clean.

**Example.** The line a Task shows: `Round 1 was not accepted (…); starting round 2` (`internal/model/task.go:2209`).

**8a. Honest endings**. An agent may say *I'm blocked*, *there is nothing to do*, or *a person must finish this point*. It may never fake proof.
- *Facts:* `internal/model/blocked.go:34`; `internal/agentrunner/prompt.go:185`; the reviewer checks it too: `internal/agentrunner/prompt.go:297`.
- *Example, a true story:* an agent once drew three screenshots pixel by pixel, and the reviewer approved them. Now it is forbidden in both prompts (`docs/plans/done/honest-evidence.md:26`). Tell it.

**8b. Many agents, one main**. Agents build side by side. When main moves, the change takes it in before it is judged and again before it merges. That costs no round.
- *Facts:* `docs/design.md:567`; a red main holds new work: `internal/model/task.go:739`.

**8c. Bad luck isn't failure**. A node dies, the model is busy, a runner disappears: the agent waits or picks up where it was. The issue loses no try.
- *Facts:* the table at `docs/design.md:645`; up to four hours for a free slot: `internal/model/autopilot.go:97`.

**8d. A defect or a hole**. In the last round, *you broke this* stops the change; *this was already broken* becomes the next issue: `docs/design.md:582`, at most three (`internal/model/task.go:187`).

**8e. Every stop says why**. Whatever waits, waits with one sentence and a recommendation.

## 9. The locked room

*Page: What an agent can't do.*

**One breath.** Each run gets a room of its own. It can read the web and push a branch. It can't merge, can't reach the cluster, and doesn't hold the shared model key.

**The facts.**
- No cluster token in the pod: `internal/controller/task_sandbox.go:363`. The proxy drops whatever credential arrives and adds the real one: `internal/modelproxy/modelproxy.go:19`.
- The Git credential is for one repository. On GitHub it lasts an hour: `docs/design.md:2373`.
- **Exception to say on the page:** an Agent you give a model key of its own does hold that key.
- **The network walls need a network plugin that enforces them**: `docs/design.md:56`.

**Example.** Ask it to deploy, and there is nothing in the room to deploy with.

**9a. It can't change the exam it sits**. If a check is in the way, the agent can't quietly loosen it. That edit is taken out of its work, judged alone, and merged first.
- *Facts:* the split: `internal/model/standard.go:64`; the never list (`AGENTS.md`, `docs/agents/`, `.claude/` and more): `internal/model/fence.go:42`.
- *Today's page is wrong:* `docs/concepts/fence.md:107` says the agent stops and says what it needs. It makes the edit, and the runner splits it off (`internal/model/prompt_rules.go:36`).

**9b. Guidance asks, the platform enforces**. A prompt is a sign. The fence is a wall. What matters is never only a sign.

**9c. Tools on loan**. The room has no browser, phone or GPU. Put a label on the issue and thopus lends one to that run, then takes it back.
- *Facts:* `docs/design.md:974`; writers and testers get one, the reviewer doesn't: `docs/design.md:980`.

## 10. A crew is a cast

*Page: Who does the work.*

**One breath.** You don't pick "the AI". You cast roles: one writes, one judges, and others may sort, plan or try things out. Each gets the model that fits.

**The facts.**
- The chart casts Claude Opus 5.5 as planner and reviewer, Claude Sonnet 5.5 as implementer: `dist/chart/values.yaml:1384`, `dist/chart/values.yaml:1400`, `dist/chart/values.yaml:1409`. The chart also makes `designer` and `stand-in`. Names of models age; keep them out of a drawing.
- A label can recast a role for one issue: `internal/model/crew.go:205`.

**Example.**

```yaml
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  routes:
    - label: hard
      implementer: {name: senior}   # an Agent you made, on a stronger model
```

**10a. Everything becomes an issue**. You, a clock, an alert, a neighbour's release, a reviewer: whoever wants something, it becomes an issue and takes the same road.
- *Facts:* a schedule `docs/design.md:1355`; a neighbour's release `docs/design.md:1419`; an alert `internal/model/alert_issue.go:44`. Only some start at once: schedules and bumps are ready, alerts and suggestions wait to be let in.

**10b. Who goes first**. Dependencies, then `priority/urgent`, then the release due soonest: `docs/design.md:1141`.

**10c. Your own agent can take a shift**. Claude Code on your laptop can take a job from the board. It may write, spec and sort. It may never judge, and it has no merge button.
- *Facts:* `docs/design.md:2635`; "There is no merge tool: the operator merges": `cmd/thopus/mcp.go:31`. Outside, the fence is yours to provide.
- *Example:* `thopus claim -C shop -task orders-cli-7 -session jane-1`

**10d. You can sit down beside them**. A person is a colleague too: open the same workspace, push to the same pull request. "Humans and agents are equal" is in the design's first list (`docs/design.md:27`), and no page says it.

## 11. Why it lives on Kubernetes

*Page: Why Kubernetes.*

**One breath.** Many agents at once, each in its own room, on whichever machine has space. Finding room, building walls and surviving a crash is what a cluster already does.

**The facts.**
- `docs/design.md:45`; two agents per node by default: `dist/chart/values.yaml:387`.
- A run stopped by the machine continues from its last checkpoint, up to five times a round, then starts that step again: `docs/design.md:650`. What a real node shutdown does is not tested before a release, so don't write "never loses work".

**Example.** The laptop version: one node, up to four agents (`dist/chart/values.yaml:383`).

**11a. A dress rehearsal costs nothing**. Cast the stand-in and the whole play runs, from idea to merge, with no model and no key.
- *Facts:* `dist/chart/values.yaml:1415`, `config/samples/problem/stand-in.yaml`.

# E. What do I get?

## 12. Your repository: sheets stacked once

*Page: Your repositories.*

**One breath.** Each choice is one sheet of files. Stacked, they make a repository that is yours from then on. Only the house rules keep following.

**The facts.**
- The order: `internal/scaffold/scaffold.go:288`. Two sheets may never write the same file: `internal/scaffold/scaffold.go:233`.
- Versions are pinned, never a branch: `docs/design.md:40`.
- Move a Standard's version once and each repository gets a pull request that merges when green: `docs/design.md:1651`. Your own edits are kept where they don't clash; where they do, the file waits for you.
- For AWS apps the operations file follows as well: `docs/design.md:41`.

**Example.** From `config/samples/webshop/story.yaml:94`:

```yaml
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  connectorRefs: [postgres]
```

**12a. One rulebook, every repository**. Change the rule once; each repository gets its own pull request.

**12b. Bring your own repository**. thopus takes on code you already have, without rewriting it. You shake hands first.

**12c. Two words that mean two things**. *Standard change*: an agent's edit to one repository's rules. *Standard update*: a new version of the rulebook, your choice.

## 13. The Friday train

*Page: From merge to production.*

**One breath.** Merged work boards a train. It leaves on time, and what isn't ready takes the next one. A target with `tier: production` waits for a person.

**The facts.**
- Each release when it is done, daily, or weekly: `internal/model/release_cadence.go:35`. **The default differs:** a planned app leaves daily at 18:00 UTC (`internal/controller/problem_cadence.go:38`), a crew written by hand releases when the release is done.
- A label sends one fix at once: `release/now`, `docs/design.md:1323`.
- Four places to ship: GitHub, GitLab, Argo CD, AWS CloudFormation: `internal/model/deploy.go:170`.
- Production waits for a person, for each version, unless you say otherwise: `internal/model/deploy.go:41`. Going back to an older version is a pin, and a new version pinned there still needs the yes.

**Example.** What you read, and what you write back:

> v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry

```yaml
  deploy:
    - target: staging
    - target: prod
      after: staging
      approved: v0.2.0
```

**13a. Anyone may ask, only you let it in**. Users ask in GitHub, Linear or Jira. You nod. It gets built, and the same ticket says which version has it.
- *Facts:* stages `internal/model/problem_request.go:151`; you see title and author, not the text: `internal/model/problem_request.go:588`.

**13b. You publish the app, not its diary**. GitHub gets one clean commit per release, without the agents' history, after a look for a license, a README and secrets.

**13c. Promise, don't plumb**. On AWS you write how much data you can afford to lose and how fast it must be back. thopus writes the infrastructure for it: `docs/design.md:1735`.

**13d. Use the release, never the branch**. A part that needs another waits for its release, then gets the exact version: `docs/design.md:1877`.

# F. What do I decide?

## 14. Who decides what

*Page: Approvals.*

**One breath.** By default no merge waits for you. You draw the line where a mistake would hurt, and everything on your side of it waits in one list.

**The facts.**
- No rules means nobody waits: `internal/model/approval.go:155`. **Say this in the first three lines of the page, and what does wait: production, specs, stuck issues, a new taste.**
- A new crew, made for a later part, starts without your rules and without a budget (`internal/controller/problem_apply.go:411`). "No feature merges without me" is said per crew.
- One list, eleven kinds of question: `ui/src/model/decisions.ts:41`.

**Example.** `config/samples/first-app/crew-approval.yaml`:

```yaml
  approval:
    - paths: ["go.mod", "go.sum"]
      require: Person
    - labels: ["risk/high"]
      require: Person
    - changedLinesOver: 400
      require: Person
    - paths: ["docs/", "*.md"]
      require: None
```

**14a. The strictest wins**. Each file takes the first rule that fits. The whole change takes the strictest answer. The reviewer can only make it stricter.
- *Facts:* `internal/model/approval.go:160`, `internal/model/approval.go:210`.

**14b. The autopilot is a different dial**. It is about work that *failed* and about reshaping. It is not "merge without me".
- *Facts:* `internal/model/autopilot.go:33`; `Ask` is the default.

**14c. Three doors, one lock**. In Slack, Matrix, the browser or a terminal you act as yourself. The bot has no power of its own.
- *Facts:* each person can add only themselves: `config/policy/chat_people_policy.yaml:1`. `docs/operate/access.md` says what the UI does before sign-in is set up.

**14d. The red button**. Pause an app or a crew. Running agents can save and stop too, and later go on: `docs/design.md:1123`.

# G. How do I make it mine?

## 15. Closest to the work wins

*Page: Make it yours.*

**One breath.** Say it for the whole install, a project, an app, a part, a crew or one issue. The closest one that says something wins.

**The facts.** The pattern is real, but each question has its own chain; not every setting exists on every level.

| Question | First answer wins | Where |
| --- | --- | --- |
| One repository or many? | app, project, `monorepo` | `internal/model/preferences.go:79` |
| Whose taste? | app's list, else the project's | `internal/model/preferences.go:90` |
| Which licence? | part, project, none | `internal/scaffold/license.go:48` |
| How many at once? | app, a prompt's number, 3 | `internal/model/problem_parallel.go:27` |
| Which machine? | the Agent's field, else the install's | `internal/controller/sandbox_placement.go:64` |

**Example.** The project says many, this app says one:

```yaml
kind: Project
spec:
  layout: multirepo
---
kind: Problem
spec:
  idea: Customers can buy a gift card and pay with one.
  layout: monorepo
```

**15a. Concrete, inspector, light switches**. The stack is poured once. The rules follow by pull request. How the crew works, you flip any time.
- *Facts:* `api/v1beta1/unit_types.go:27`; a Connector added later does nothing and says so, `AddedAfterScaffold`: `api/v1beta1/unit_types.go:62`.

**15b. Two hands on one crew**. The app keeps its hand on two dials of the crews it made: how many at once, and how often to release. Turn them on the crew and they turn back.
- *Facts:* `internal/controller/problem_parallel.go:55`. Our page says otherwise today.

**15c. Brake, speed limit, warning light**. Some settings stop the spending, some slow it, some only tell you. There is no "stop at 20 dollars a day" for a project.
- *Facts:* the brake: `internal/model/task.go:1381`; checked before a run, so a try can end above it.

## 16. Sockets and plugs

*Page: What you can plug in.*

**One breath.** Git host, place to ship, chat, tracker, alarms, tools, model: each is a socket, and you bring the plug you already have.

**The facts.** One small object per plug, with one member filled in: `api/v1beta1/deploytarget_types.go:48`, `api/v1beta1/testenvironment_types.go:31`. Argo CD needs the `k8s-manifests` deployment and CloudFormation an AWS stack, so not every pair fits.

**Example.**

```yaml
kind: AlertSource
metadata: {name: alertmanager, namespace: webshop}
spec:
  type: alertmanager
  secretRef: {name: alertmanager-webhook}
```

## 17. I want…

*Page: Make it yours.*

**One breath.** Start from the wish, not from the setting. Each one has the smallest file that grants it, and what overrules it.

**The facts.** The YAML is in [docs-visual-recipes.md](docs-visual-recipes.md). The plan has 39 of them.

**Example.** *Update the dependencies every Monday* (`config/samples/first-app/crew-schedule.yaml`):

```yaml
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"
      timeZone: Europe/Amsterdam
      goal: Update the dependencies that have a new minor or patch version. One pull request.
```

**17a. The factory measures itself, and may say "I don't know"**. Give two crews the same work. thopus names a winner only when the numbers really part.
- *Facts:* `internal/model/benchmark_compare.go:135`; a median needs six finished runs: `internal/model/benchmark_compare.go:35`.
- *Example:* `No clear difference at 8 finished runs: the 95% intervals overlap.`

# The chain of guidance, level by level

For *How agents are guided*. Each level leaves something out, and that is the point.

| Level | Who writes it | Where it lives | Who reads it | What it leaves out |
| --- | --- | --- | --- | --- |
| Idea and prompts | you | the Problem | planner | how to build it |
| Preferences | you, or learned with your yes | Problem, else Project | planner | anything about one feature |
| Domain | the catalog, picked by you or the planner | `docs/agents/domain/<name>/` in the repository | every agent there | your shop's own choices |
| Planner's guide | thopus | `PLANNER.md` in `problem-<name>` | planner | |
| Plan | planner, checked by the operator | `plan/` in `problem-<name>` | operator | code |
| Notes | planner, round by round | `context/` in `problem-<name>`, cut into `slices/<unit>.md` | every agent of that Unit | everything about other Units |
| Standard | the catalog | `AGENTS.md`, `docs/agents/`, `Makefile` | every agent there | what to build |
| Issue and checklist | planner, you, or a reviewer's follow-up | the Git host | triager, implementer, reviewer, verifier | the rest of the plan |
| Task | operator | the cluster | the runner in the sandbox | everything but this issue, this round |
| Prompt | the runner | the sandbox | one agent, once | the other roles' guides |

**The order in a prompt** (`internal/agentrunner/prompt.go:118` on): who you are; where the app fits; the issue between two marker lines; the last round's feedback; the role guide as on `main`; the slice, up to 16 KB; the code of
the apps it uses, read-only; how to work and how to stop. `AGENTS.md`, the style guides and the Domain are files in the repository, and the prompt says to read them first. So the issue comes *before* the notes.

**Where to say something**

| You want to say | Write it in | Heard by | From |
| --- | --- | --- | --- |
| "Few dependencies, small pull requests" | Problem or Project `preferences` | planner | next round |
| "Also let people reorder" | a new prompt | planner | next round |
| "This is a webshop" | `domainRefs` | every agent of new repositories | scaffold |
| "Money is in whole cents" | your Standard, or `AGENTS.md` | every agent there | next run |
| "CI needs port 5433 here" | `docs/project-notes.md` | every agent there | next run |
| "A reorder skips what is sold out" | the issue's checklist | that Task's agents | that Task |

**The rules of a slice** (`internal/model/opencontext.go:244`). `units` decides, not a link: a note that links *to* a part isn't thereby in its slice. Links run one way: `customer` brings `cart` along, never the reverse. One
step means one. No note names a part: no slice.

**A taste, said and learned.** Up to 20 sentences of 300 characters (`api/v1beta1/problem_types.go:72`). Only the planner reads them. It may propose at most 3 a round, each with its evidence; at most 10 wait at once
(`internal/model/preferences.go:60`). Only a round with a new prompt may answer one, with your words quoted (`internal/model/preferences.go:293`). `layout` is never learned.

**The clash for `knows-book`.** `templates/webshop-domain/payments.md:74`: authorize at checkout, capture when the shipment is created. The issue says the card is charged at checkout. The choice holds "unless the issue says
otherwise". `Start lean` is `internal/model/planner.md:100`; notes are rule 18 there, preferences rule 19.

**The Scorer,** for *Measure your crew*: `config/samples/webshop/scorer.yaml`. An agent judges merged work against your sentences; three misses in the newest ten file one `status/proposed` issue. The UI's number for how much you were needed is the share of merged
Tasks without a commit by a person (`ui/src/model/metrics.ts:76`).

# Easily written wrong

Each was opened in the code.

| Claim | What the code does |
| --- | --- |
| An agent stops and says which protected file it needs (`docs/concepts/fence.md:107`) | It makes the edit; the runner splits it off for its own review |
| A failed issue teaches the planner a lesson automatically | A round the factory starts itself can't write notes |
| You say yes to every split, merge or move | Only on `Ask`. `On` goes ahead; so does `Off`, in a round you prompted |
| Production files the next issue, and it gets fixed | It files a *proposed* issue. A triager or you must let it in |
| Nobody approves their own work, always | `require: None` skips the reviewer; one Agent may hold both roles, in two runs |
| An agent never sees a key | True of the shared key. An Agent given its own key holds it |
| The UI's highlight on the map is the slice | It lights a card's neighbours |
| Change `parallel` on a planner-made crew (`docs/guides/crew.md`) | It is set back; change it on the app |
| Releases go out daily | Only for planned apps; hand-written crews release when done |
| Staging and production on one Argo CD (`docs/getting-started/deploys.md`) | From reading: the Application's name leaves out the target (`internal/model/deploy_argocd.go:64`), so the two would share one. See section 8 of the plan |
| A daily spending stop | There is none for a project |
| Slack, GitHub, GitLab, AWS and Argo CD "work" | Built, tested against stand-in services. Dashed cables |
| `docs/design.md` on GitLab deploys and Linear | Behind the code: both are built |
| Agent skills ship with a Standard | None do; subagents do |
| Nothing merges without me, with one rule on a Crew | An agent's change to the checks, an update of the Standard and an update of `operations` merge without a person (`internal/model/approval.go:247`, `internal/controller/task_standard.go:409`, `internal/controller/unit_standard.go:1020`, `internal/controller/unit_operations_update.go:412`) |
| Ada's notes beat the textbook | Only the issue does (`templates/webshop-domain/README.md:9`). Nothing ranks a note against a Domain |
| You can edit a note | Only the operator writes that repository's main (`internal/controller/problem_workspace.go:134`), and the UI has no edit. Say it in a prompt |
| A lost node costs nothing | Only with a network StorageClass. On node-local storage the run waits or starts again, and Gitea can be lost with its node (`docs/operate/node-loss.md`) |
| Private networks are shut | Four ranges are: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` and the link-local one (`docs/concepts/fence.md`, *What an agent can reach*) |
| A real run looks like our story | No real `context/` or slice is on record. Say "made up" |

# Drawings to start from

Seven for the plan's pages, drawn with the kit and through its checks. `of`, `lit` and `diff` are the additions that part 2 makes ([the plan](docs-visual.md#its-drawings-and-more-to-start-from)). A small board and a
strip are short, because they only say what is lit:

`docs/drawings/one-page-build.yaml`

```yaml
alt: thopus on one page, with Build in colour. It holds one issue and its checklist, the agent that writes, the checks, the agent that judges, and the merge.
of: one-page
lit: [Build]
```

`docs/drawings/one-change-you.yaml`

```yaml
alt: >-
  One change on its way to main: an agent writes, the checks run, the reviewer judges, you
  decide, the operator merges.
of: one-change
lit: [Agent, Checks, Reviewer, You, Merge]
```

`docs/drawings/the-loop.yaml`

```yaml
alt: >-
  How thopus works. Ada's sentence becomes a map of her shop, inside her own
  Kubernetes cluster. The map goes to every agent: one plans, one builds, one
  reviews, each in a sandbox of its own. Ada's rules come in from the side. The
  operator merges and releases, and ships where she chooses. What breaks
  there comes back as an issue.
play: [The map, agents, Merge, v0.2.0, shop]
draw:
  - row:
      - {box: Ada, role: you, icon: person, you: An online shop for home goods., grow: 1}
      - {box: Her rules, role: you, icon: document, you: Ask me about new dependencies., grow: 1.2}
  - group: Her own Kubernetes cluster
    id: cluster
    icon: kubernetes
    role: api
    column:
      - row:
          - {box: The map, role: agent, icon: map, text: What thopus knows about the shop.}
          - group: Each agent in its own sandbox
            id: agents
            icon: lock
            role: fence
            grow: 2.3
            row:
              - {box: Plans, role: agent, icon: claude}
              - {box: Builds, role: agent, icon: claude-code}
              - {box: Reviews, role: agent, icon: review}
      - row:
          - {box: v0.2.0, role: operator, icon: release, text: Every day at six.}
          - {box: Merge, role: operator, icon: merge, text: No agent can.}
          - {box: An issue, role: git, icon: gitea, text: With a checklist., grow: 1.2}
        gap: 40
  - {box: It ships where you choose, id: shop, role: plain, icon: deploy, row: [{logo: aws}, {logo: argo-cd}, {logo: github}, {logo: gitlab}]}
links:
  - Ada -> cluster
  - Her rules -> agents
  - The map -> agents
  - agents -> Merge
  - Merge -> v0.2.0
  - v0.2.0 -> shop
  - An issue -> agents
  - {shop -> An issue: something broke, style: dashed, role: fence}
```

`docs/drawings/one-page.yaml`

```yaml
alt: >-
  All of thopus on one page. Ada asks for a shop, in a browser, a chat, a tracker
  or a file. In her Kubernetes cluster a planner draws the map and files
  the first issues. One agent writes, the checks run, another agent judges, each
  agent in its own sandbox, and the operator merges. A release goes to staging and
  waits for Ada before production. Her taste, coding rules, yes and limits come in from
  below. What breaks comes back as an issue.
draw:
  - row:
      - {box: Ada, role: you, icon: person, you: An online shop for home goods., grow: 2}
      - {icon: web, label: Browser}
      - {icon: terminal, label: kubectl}
      - {logo: git, label: Git}
      - {logo: slack}
      - {logo: linear}
      - {logo: jira}
  - group: Your Kubernetes cluster
    id: cluster
    icon: kubernetes
    role: api
    column:
      - row:
          - group: Understand
            number: 1
            role: agent
            column:
              - {box: Planner, role: agent, icon: claude, text: Draws the map.}
              - row:
                  - {box: Parts, role: operator, icon: boxes}
                  - {box: Notes, role: agent, icon: map}
              - {box: First issues, role: git, icon: gitea}
          - group: Build
            number: 2
            role: git
            grow: 1.75
            column:
              - {box: One issue and its checklist, id: issue, role: git, icon: issue}
              - row:
                  - {group: Sandbox, id: s1, icon: lock, role: fence, column: [{box: Writes, role: agent, icon: claude-code}]}
                  - {box: Checks run, id: checks, role: git, icon: ci}
              - row:
                  - {box: Merges, role: operator, icon: merge}
                  - {group: Sandbox, id: s2, icon: lock, role: fence, column: [{box: Judges, role: agent, icon: review}]}
          - group: Ship
            number: 3
            role: operator
            column:
              - {box: v0.2.0, role: operator, icon: release, text: Every day at six.}
              - {box: Staging, role: plain, icon: deploy}
              - {box: Production, role: you, icon: person, text: Waits for you.}
        gap: 34
      - row:
          - {box: Your taste, role: you, icon: sparkles, text: Few dependencies.}
          - {box: Your rules, role: you, icon: document, text: For every part.}
          - {box: Your yes, role: you, icon: yes, text: Where a slip hurts.}
          - {box: Your limits, role: you, icon: money, text: "$20 a try."}
  - row:
      - {group: Thinks with, role: plain, row: [{logo: claude}, {logo: openai}]}
      - {group: Ships to, role: plain, grow: 1.9, row: [{logo: github}, {logo: gitlab}, {logo: argo-cd}, {logo: aws}]}
      - {group: Hears from, role: plain, grow: 1.1, row: [{logo: prometheus}, {logo: sentry}]}
links:
  - Ada -> cluster
  - Understand -> Build
  - Build -> Ship
  - s1 -> checks
  - checks -> s2
  - s2 -> Merges
  - {s2 -> s1: not yet, style: dashed, role: agent}
  - Staging -> Production
```

`docs/drawings/one-sentence.yaml`

```yaml
alt: >-
  How one sentence becomes one line of code. On the left it gets smaller at each step:
  Ada's words, a decision, an issue with a checklist, one agent in one folder, a second
  round, one changed line. On the right stands what joins at each step and from whom:
  Ada's taste, the operator's check, her rules with seven notes and the textbook, and
  the reviewer's no.
draw:
  - {box: Ada, id: s1, role: you, icon: person, you: "Customers reorder in two clicks, at today's prices."}
  - row:
      - {box: The planner decides, id: s2, role: agent, icon: claude, text: A reorder charges today's price. It belongs to orders-api., grow: 2.6}
      - {box: Her taste, id: j2, role: you, icon: person, text: Few dependencies.}
  - row:
      - {box: An issue, id: s3, role: git, icon: gitea, text: ☐ Each line has its current price., grow: 1.8}
      - {box: The operator, id: j3, role: operator, icon: operator, text: "No checklist, no work."}
  - row:
      - {box: One agent, id: s4, role: agent, icon: claude-code, text: "One issue, one folder."}
      - {box: "Rules, notes, textbook", id: j4, role: you, icon: document, text: "Her AGENTS.md, seven notes, and a warning: an order freezes its prices."}
  - row:
      - {box: Round 2, id: s5, role: agent, icon: claude-code, text: Same issue again.}
      - {box: The reviewer, id: j5, role: agent, icon: review, text: "“Line one, not met: the old price is copied.”", grow: 1.5}
  - code: |
      - unit_price=line.unit_price
      + unit_price=price_of(line.variant)
    name: orders-api
    diff: true
    id: s6
width: 850
links:
  - s1 -> s2
  - s2 -> s3
  - s3 -> s4
  - s4 -> s5
  - s5 -> s6
  - {j2 -> s2: '', style: dashed}
  - {j3 -> s3: '', style: dashed}
  - {j4 -> s4: '', style: dashed}
  - {j5 -> s5: '', style: dashed}
```

`docs/drawings/levels.yaml`

```yaml
alt: >-
  Six levels, from one issue out to the whole install, each with one setting. Two
  questions come in. Which agent writes this stops at the issue, because its label hard has a
  route on the crew. One repository or many finds nothing on the first three levels and stops at
  the app. What the project says, further out, no longer counts.
draw:
  - row:
      - {box: Issue, id: l1, role: git, icon: gitea, text: "label: hard", grow: 1.2}
      - {box: Which agent writes this?, id: q1, role: you, icon: person}
    gap: 90
  - row:
      - {box: Crew, id: l2, role: git, icon: people, text: "hard: senior", grow: 1.2}
      - {text: "senior does. The label picks the route, and the route picks the agent."}
    gap: 90
  - row:
      - {box: Part, id: l3, role: plain, icon: puzzle, text: "bundleRef: python-service", grow: 1.2}
      - {text: Nothing to say on either.}
    gap: 90
  - row:
      - {box: App, id: l4, role: git, icon: idea, text: "layout: monorepo", grow: 1.2}
      - {box: One repository or many?, id: q2, role: you, icon: person}
    gap: 90
  - row:
      - {box: Project, id: l5, role: plain, icon: boxes, text: "layout: multirepo", grow: 1.2}
      - {text: "One. The app is closer to the work, so the project's word no longer counts."}
    gap: 90
  - row:
      - {box: Install, id: l6, role: plain, icon: helm, text: "agentSandboxes.max: 4", grow: 1.2}
      - {text: Counts for every app.}
    gap: 90
links:
  - q1 -> l1
  - q2 -> l4
  - l1 -> l2
```

`docs/drawings/strictest-wins.yaml`

```yaml
alt: >-
  One change touches three files, and the strictest rule decides for all of it. The usage page needs only
  green checks. The Python file needs the reviewer. The file with the
  dependencies needs Ada. So the whole change waits for Ada.
draw:
  - group: One change to orders-api
    icon: pr
    role: git
    row:
      - {box: usage.md, role: plain, icon: document, text: Green checks are enough.}
      - {box: orders.py, role: agent, icon: python, text: The reviewer decides.}
      - {box: pyproject.toml, role: you, icon: puzzle, text: Ada decides.}
  - {box: The whole change waits for Ada, id: ada, role: you, icon: person, text: The strictest of the three counts.}
links:
  - {usage.md -> ada: '', style: dashed}
  - {orders.py -> ada: '', style: dashed}
  - pyproject.toml -> ada
```

`docs/drawings/one-change.yaml`

```yaml
alt: >-
  One change on its way to main: an agent writes, the checks run, the reviewer judges, and the
  operator merges. You stand between the last two, in grey, because no rule asks for you.
lit: [Agent, Checks, Reviewer, Merge]
draw:
  - steps:
      - {box: Agent, role: agent, icon: claude-code}
      - {box: Checks, role: git, icon: ci}
      - {box: Reviewer, role: agent, icon: review}
      - {box: You, role: you, icon: person}
      - {box: Merge, role: operator, icon: merge}
```

`docs/drawings/gets-better.yaml`

```yaml
alt: >-
  How the crew measures itself. Merged work goes to a judge, an agent that reads
  it against sentences you wrote. When one sentence fails three times in ten, thopus
  files a proposed issue for a better guide. You let it in, and the next work starts with it.
draw:
  - steps:
      - {box: Merged work, role: git, icon: gitea, text: Every change that made it.}
      - {box: A judge, role: agent, icon: claude, text: "Reads it against your sentences."}
      - {box: The score, id: score, role: operator, icon: chart, text: "“Has a test that fails without it”: 3 of 10 missed."}
      - {box: A proposed issue, id: issue, role: git, icon: issue, text: Tell the agents. In this file., you: You let it in.}
      - {box: A better guide, id: guide, role: you, icon: document, text: The next change starts with it.}
    across: 3
links:
  - {guide -> Merged work: '', style: dashed}
```
