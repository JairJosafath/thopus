# Configuration recipes for the new docs (#702)

The YAML for each wish of [docs-visual.md](docs-visual.md#the-recipes), under the same number: where it is set, the smallest object that says it, what then happens, and what
overrules it. The builder shortens the text to 80 words, in the voice of the plan.

**How to read it.** `crews.yaml:123` is short for `config/crd/bases/factory.thopus.io_crews.yaml:123`, `values.yaml:123` for `dist/chart/values.yaml:123`. The numbers are from commit `64c699c7`:
search for the field when they have moved.

**How it was checked.** Every object passes the schemas in `config/crd/bases`: types, enums, patterns, limits, and no unknown field. The create-time CEL rules on these fields were read, not run. The chart
values were looked up in `values.yaml`, and rendered with `helm template`. None of it ran on a cluster. `webshop`, `your-org`, and the Slack and AWS ids are examples; `:0.33.2` stands for the installed version. A Crew
example shows a whole Crew, so it can be applied as it is.

---

# Three things to know first

**The app keeps a hand on the Crews it made.** Everything else on them is yours.

| On a Crew that a Problem made | Whose is it? | Change it on |
| --- | --- | --- |
| `parallel`, `releaseCadence` | the Problem's: written back at every look (`internal/controller/problem_parallel.go:55`) | the Problem |
| `paused`, `pauseRuns` | shared: the Problem lifts only the pauses it set itself (`internal/controller/problem_paused.go:57`) | either |
| `publishReleases`, when the Problem has a `releases` entry | the Problem's, but a hand edit isn't overwritten: nothing is published until both agree (`internal/controller/problem_release.go:86`) | the Problem |
| `implementer`, `reviewer` | the Problem fills them in **once** (`internal/controller/problem_apply.go:411`) | the Crew |
| `approval`, `taskBudgetUSD`, `routes`, `triager`, `specWriter`, `verifier`, `schedules` | yours, and **empty** on a new Crew | the Crew |

**The chart keeps a hand on its own objects.** It makes five Agents (`planner`, `designer`, `implementer`, `reviewer`, `stand-in`), the catalog, GitProvider `gitea` and the test environment `browser` for each of
`gitea.projects`, and sets them back at each upgrade (`hack/seed/catalog.sh:17`). Change them in the values, or make an object of your own under another name. The Project is made once and kept.

**Some choices count once.**

| Poured once | Follows by pull request | A switch, any time |
| --- | --- | --- |
| stack: Framework, Compute, Deployment or `bundleRef` | the Standard's files, when you move its `ref` | everything on a Crew except `unitRef` |
| Connectors, Domains | a Unit's `operations` | where a Unit ships (`deploy`) |
| `license` | a Unit's `checks` | rhythm, parallel, autopilot, pause on a Problem |
| Git host, repository and folder (`place`) | | `layout` and `preferences`, for parts planned from now on |

---

# Stay in charge

## 1. "No feature merges without me"

- **Where:** the Crew.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  approval:
    - require: Person
```

- **Then:** the agents write, CI checks, the reviewer judges, and then it stops and waits for you. Your approval on the pull request lets it in. On Gitea that takes an account of your own, not `c4admin`; in the UI it takes sign-in that is set up. You are asked last, so you only see what the others passed.
- **What overrules it:** nothing makes it looser for a feature. Three things merge without a person whatever the rules say: an agent's change to the checks and other files of the Standard (`internal/model/approval.go:247`, `internal/controller/task_standard.go:409`), an update of the Standard (`internal/controller/unit_standard.go:1020`) and an update of a Unit's `operations` (`internal/controller/unit_operations_update.go:412`).
- **Watch out:** the planner makes Crews without rules, and may start work at once. For a planned app, set it on each Crew, and again when a round adds a part. To be ahead of the agents, pause the Problem (recipe 4) *while the planner is at work*: the Crews of that round are then born paused (`internal/controller/problem_apply.go:437`). Set the rules, then resume.

## 2. "Only ask me about what is risky"

- **Where:** the Crew. Dependencies, `risk/high` and more than 400 lines wait; the rest doesn't. The rules of `config/samples/first-app/crew-approval.yaml`.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-cli, namespace: webshop}
spec:
  unitRef: {name: orders-cli}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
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

- **Then:** you see a handful of changes a week and not all of them. A triager adds `risk/high` when a mistake would be costly; by itself the label does nothing (`docs/reference/labels.md`).
- **What overrules it:** the reviewer may send you one more. The first matching rule counts for each file, so put the strict rules on top.
- **In a shared repository** paths start at its root: `orders-api/migrations/`, not `migrations/`.

## 3. "Show me the plan before it writes code"

- **Where:** the Crew, and one label on the issue.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  specWriter: {name: planner}
  specApproval: Person
```

- **Then:** an issue labelled `status/needs-spec` first gets a written plan, `docs/specs/<issue>.md`, as a pull request. You approve that page, and only then does the issue become `status/ready` (`crews.yaml:497`).
- **What overrules it:** `specApproval` is `Person` when left out; `Reviewer` lets an agent approve plans. It needs a `specWriter`.

## 4. "Stop. Everything. Now."

- **Where:** the Problem, for a whole app; the Crew, for one part.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: Webshop is an online shop for a small business that sells home goods.
  paused: true      # start nothing new
  pauseRuns: true   # and running agents save their work and stop
```

- **Then:** no Crew of the app takes an issue. With `pauseRuns` each running agent stops at its next step, saved; it resumes where it was, and no round is lost. Without it, running work finishes first.
- **What overrules it:** a Crew you paused by hand stays paused when the app resumes. `pauseRuns` alone is refused: it needs `paused` (`api/v1beta1/problem_types.go:33`).

# The right model for the job

## 5. "A strong model for review, a cheaper one for code"

- **Where:** chart values, or an Agent of your own (recipe 6). It is the default already, and this is how to change it:

```yaml
agents:
  implementer:
    model: claude-sonnet-5-5
  reviewer:
    model: claude-opus-5-5
```

- **Then:** the next `helm upgrade` changes the Agents of every project in `gitea.projects`, and the next run uses them.
- **What overrules it:** a Crew that names another Agent, and a route. A `kubectl edit` of these Agents lasts until the next upgrade. The chart refuses a Fable model (`dist/chart/templates/gitea/_catalog.tpl:114`).

## 6. "The hard ones go to the best model"

- **Where:** an Agent of your own, and a route on the Crew.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata: {name: senior, namespace: webshop}
spec:
  description: Implements the issues we label hard.
  model: claude-opus-5-5
  image: ghcr.io/jairjosafath/thopus/agent-go:0.33.2
  credentialsSecretRef: {name: claude-credentials}
  timeoutMinutes: 120
  resources:
    requests: {cpu: "1", memory: 2Gi}
    limits: {cpu: "2", memory: 4Gi}
---
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  routes:
    - label: hard
      implementer: {name: senior}
```

- **Then:** put the label `hard` on an issue and `senior` writes it. The reviewer stays the Crew's, because the route names no reviewer.
- **What overrules it:** the first matching route, for each role apart. An issue with `docs` and `security` can take its writer from one route and its reviewer from the other.

## 7. "Our code may not leave our cluster"

- **Where:** chart values for the address, an Agent for the choice.

```yaml
agents:
  modelProxy:
    upstreams:      # a list is replaced whole: repeat the ones you keep
      - {name: openai, url: https://api.openai.com/v1, auth: bearer, key: OPENAI_API_KEY}
      - {name: local, url: "http://ollama.models.svc:11434/v1", auth: none}
manager:
  modelPrices:
    qwen3-coder: {input: 0, output: 0}
```

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata: {name: local-implementer, namespace: webshop}
spec:
  description: Implements issues on the model in our cluster.
  harness: codex
  model: qwen3-coder
  upstream: local
  image: ghcr.io/jairjosafath/thopus/agent-go:0.33.2
  credentialsSecretRef: {name: claude-credentials}
  resources:
    requests: {cpu: "1", memory: 2Gi}
    limits: {cpu: "2", memory: 4Gi}
```

- **Then:** the agent calls the proxy, and the proxy calls your server. To keep *everything* inside, the planner and the reviewer must use it too; one Agent changes one role.
- **What overrules it:** `upstream` does nothing for an Agent with a Secret of its own (`agents.yaml:1419`).

## 8. "Use OpenAI" (experimental)

- **Where:** an Agent, and a key `OPENAI_API_KEY` in Secret `claude-credentials`.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata: {name: codex, namespace: webshop}
spec:
  description: Implements issues with OpenAI's Codex CLI.
  harness: codex
  model: gpt-5.1-codex
  image: ghcr.io/jairjosafath/thopus/agent-go:0.33.2
  credentialsSecretRef: {name: claude-credentials}
  resources:
    requests: {cpu: "1", memory: 2Gi}
    limits: {cpu: "2", memory: 4Gi}
```

- **Then:** nothing until a Crew names it, as `implementer` or in a route. The key stays in the model proxy; the agent never holds it. The chart knows the address already (`values.yaml:1369`).
- **What overrules it:** give the model a price, or its runs count as free and no budget sees them: `manager.modelPrices`.
- **Honest note:** the field itself says "experimental ... no recorded run yet" (`api/v1beta1/agent_types.go:54`). The model name is the example of the chart's own comment.

## 9. "Don't trust the tests. Start it and try it"

- **Where:** the Crew.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  verifier: {name: reviewer}
```

- **Then:** after the reviewer says yes, one more agent starts the changed program and tries each item of the checklist. It sends the change back with what it saw.
- **What overrules it:** a rule with `require: None` skips it, because no agent judges such a change.

# Money and pace

## 10. "Stop at 20 dollars"

- **Where:** the Crew. Per try at an issue.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  taskBudgetUSD: 20
```

- **Then:** at 20 dollars the Task starts no further run and says: *"The Task's runs cost $20.41, at its Crew's cap of $20.00; raise the Crew's taskBudgetUSD to go on"* (`internal/model/task.go:1381`; the amounts are an example).
- **What overrules it:** nothing raises it but you. It is whole dollars, at least 1, and empty by default: **no cap**.

## 11. "Tell me when a day costs 50 dollars"

- **Where:** the chart. There is no setting that stops at a daily amount. What comes closest:

```yaml
prometheus:
  enabled: true
  rules:
    enabled: true
    dailyBudgetUSD: 50
agentSandboxes:
  max: 2
```

- **Then:** you get an alert when a project's agents cost more than 50 dollars in a day, and at most two agents work at once in the whole install. The alert stops nothing. It needs prometheus-operator.
- **What really stops:** a spending limit at your model provider; `taskBudgetUSD` for each try; the pause of recipe 4, by hand when the alert comes.

## 12. "Go faster" or "go easy on my laptop"

- **Where:** the Problem says how many issues each Crew takes at once. The chart says how many agents the machines carry.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: Webshop is an online shop for a small business that sells home goods.
  parallel: 1
```

```yaml
agentSandboxes:
  perNode: 1
  max: 4
```

- **Then:** an app with three parts and `parallel: 3` wants up to nine agents; the machines let through what fits, and the rest waits for a free place.
- **What overrules it:** the smaller of the two. On a Crew the planner made, the Problem's number is written back. `parallel` goes from 1 to 5; a planned app starts at 3, a Crew you write at 1.

## 13. "Run the long tests only before a release"

- **Where:** the Unit.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: orders-cli, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  type: cli
  gitProviderRef: {name: gitea}
  bundleRef: {name: go-cli}
  checks: BeforeRelease
```

- **Then:** each change gets the quick check, and the commit that will be released gets the full one.
- **What overrules it:** the Standard. If it can't do a light check, everything stays as it was and the condition `ChecksApplied` says why (`units.yaml:125`, `standards.yaml:61`).

# Our way

## 14. "Follow our coding rules"

- **Where:** it depends on who has to know.

| You want | Write it in | Who reads it | Counts |
| --- | --- | --- | --- |
| a rule for one repository | `AGENTS.md` | every agent there | from the next run |
| a rule for one job | `docs/agents/reviewer.md`, `implementer.md`, ... | the agent with that job (`internal/agentrunner/prompt.go:51`) | from the next run |
| a fact about this project | `docs/project-notes.md` | every agent, after `AGENTS.md`, which wins (`internal/agentrunner/prompt.go:40`) | from the next run |
| a rule a machine can check | the linter, in your Standard | CI, and so everyone | when it reaches the repository |
| a rule for every repository | a Standard of your own | everyone, everywhere | below |

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Standard
metadata: {name: our-go-standard, namespace: webshop}
spec:
  displayName: Our Go rules
  description: Our linters, our agent guide and our make check.
  supportedTypes: [cli]
  supportedFrameworks: [go-cli]
  protectedPaths: [AGENTS.md, Makefile, .golangci.yml, docs/agents/, .claude/, CLAUDE.md]
  template:
    url: https://github.com/your-org/house-templates
    ref: v1.0.0
    path: our-go-standard
```

- **Then:** a new Unit that names it is born with your files. Move `ref` to `v1.1.0` and every repository on it gets a pull request with the difference.
- **What overrules it:** agents can't edit the protected files, only you can. Your edits in a repository survive an update where the two don't touch the same lines. `ref` is a tag or a commit, never a branch.

## 15. "I like TypeScript, and few dependencies"

- **Where:** the Project, for every app; or the Problem, for one.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Project
metadata: {name: webshop, namespace: webshop}
spec:
  displayName: Webshop
  preferences:
    - TypeScript for anything with a UI
    - Keep dependencies few
    - Money is in whole cents, never a float
```

- **Then:** the planner reads these sentences when it chooses parts and tools. When it notices a taste of yours that isn't written down, it proposes the sentence and asks.
- **What overrules it:** an app that states one sentence of its own replaces **all** of these. At most 20 sentences of 300 characters. Only the planner reads them: a rule for the code itself belongs in recipe 14.

## 16. "It should know what a refund is"

- **Where:** a Domain: a field guide to your business, in plain Markdown.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Domain
metadata: {name: home-goods, namespace: webshop}
spec:
  displayName: Home goods retail
  description: Refunds, stock and seasons; our words, our practices, our common mistakes.
  template:
    url: https://github.com/your-org/house-templates
    ref: v1.0.0
    path: home-goods-domain
---
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: returns, namespace: webshop}
spec:
  idea: Customers can send an order back and get their money back.
  domainRefs: [home-goods]
```

- **Then:** the planner reads it, and each new repository carries it in `docs/agents/domain/`, where every agent finds it.
- **What overrules it:** left out, the planner picks from the Domains the project has. Poured in once: a repository that exists doesn't get it later. At most 5.

## 17. "Everything is MIT"

- **Where:** the Project; a Unit may differ.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Project
metadata: {name: webshop, namespace: webshop}
spec:
  displayName: Webshop
  license: MIT
```

- **Then:** each new repository gets a `LICENSE` with the project's name and the year.
- **What overrules it:** the Unit's own `license`. Read once, at birth. Say nothing and there is no licence file.

# A rhythm

## 18. "Ship every Friday at six"

- **Where:** the Problem.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: Webshop is an online shop for a small business that sells home goods.
  releaseCadence:
    every: Week
    weekday: Friday
    at: "18:00"
    timeZone: Europe/Amsterdam
```

- **Then:** a train. At 18:00 what is merged leaves as one version with a changelog; what isn't done takes the next train. Nobody waits for a slow issue (`problems.yaml:290`).
- **What overrules it:** the label `release/now` on a merged issue sends a release at once. The Problem's rhythm is written onto the Crews it made. Say nothing and it is daily at 18:00 UTC (`internal/controller/problem_cadence.go:43`). `weekday` only goes with `every: Week`; `every: Release` ships each release the moment it is done. An empty week ships nothing.
- **On a Crew you wrote,** the same block goes on the Crew, with `tagReleases: true` and `prepareReleases: true`.

## 19. "This one now"

- **Where:** labels on the issue. No YAML:

```text
status/ready        an agent may take it
priority/urgent     before every other issue
release/now         and ship it the moment it is merged
unit/orders-api     which part it is for, in a shared repository
```

- **Then:** it goes to the front of the queue, and its release leaves without waiting for the train.
- **What overrules it:** `priority/urgent` jumps the queue but makes no extra place: with one agent at work and `parallel: 1` it is next, not now. It also needs a checklist of acceptance criteria.

## 20. "Update the dependencies every Monday"

- **Where:** the Crew.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-cli, namespace: webshop}
spec:
  unitRef: {name: orders-cli}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  schedules:
    - name: dependencies
      cron: "0 6 * * 1"
      timeZone: Europe/Amsterdam
      goal: >-
        Update the dependencies that have a new minor or patch version. One
        pull request. Say what you updated, and what you left and why.
```

- **Then:** Monday at six an issue appears with that goal, and goes the way of every issue: checks, review, your rules.
- **What overrules it:** last week's issue. While it is open, no second one is filed. A Standard may *propose* schedules; nothing runs until the Crew has it (`standards.yaml:88`). At most 8.

# Tools, proof and other agents

## 21. "Give the agents a browser"

- **Where:** a label on the issue. Nothing else to set: it comes with the chart (`values.yaml:1461`).
- **Then:** with `env/browser` on an issue, the agents that write and verify it can borrow Chromium, Firefox and WebKit with Playwright.
- **What overrules it:** a label must be met: the Task waits when the project has no such environment. The reviewer gets none.

## 22. "Give the agents a database"

- **Where:** a TestEnvironment with an image that has it.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: TestEnvironment
metadata: {name: postgres, namespace: webshop}
spec:
  description: PostgreSQL 17 and Python. Start it with start-db; it listens on localhost.
  local:
    image: registry.example.com/test-postgres:17.0.1
    resources:
      requests: {cpu: 500m, memory: 1Gi}
      limits: {cpu: "2", memory: 4Gi}
  limits:
    maxLeases: 2
    maxLeaseMinutes: 60
```

- **Then:** an issue labelled `env/postgres` gets it: the agent runs `thopus-env run postgres -- make test-db`, its files go there and come back, and the pod is gone when the run ends. `description` is the manual the agent reads, so write how to start it. The image, `start-db` and `test-db` are made up here: you build the image.
- **What overrules it:** a label *must* be met, so the Task waits when the project hasn't got it; what a Standard or Framework asks for is nice to have, and the run goes on without it (`internal/model/testenv.go:262`). Two at once and 180 minutes when you say nothing. The image must have a fixed tag.
- **Don't mix up:** the Connector `postgres` (recipe 35) gives the *app* its database, in development and in the cluster. It gives the agent's sandbox none.

## 23. "Which model is really better, for *our* code?"

- **Where:** a Benchmark: the same jobs, given to different casts, more than once.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Benchmark
metadata: {name: implementer-models, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  base: "0000000000000000000000000000000000000000"   # a full commit of your main
  goals:
    - goal: Add GET /orders/{id}/receipt, with a test for an order that doesn't exist.
    - issue: 12
  variants:
    - name: usual
      implementerRef: {name: implementer}
      reviewerRef: {name: reviewer}
    - name: strong
      implementerRef: {name: senior}
      reviewerRef: {name: reviewer}
  repetitions: 3
  budgetUSD: 30
```

- **Then:** each cast does each job three times, and nothing merges. You get approved, rounds, time and cost side by side, and an honest "no clear difference" when there is none.
- **What overrules it:** `budgetUSD`, which it must have.
- **Its sibling:** a `Scorer` judges *merged* work all the time by criteria you write in plain sentences, and can propose a better rule when the same thing fails three times (`config/samples/webshop/scorer.yaml`).

## 39. "Tell me when the work gets worse"

- **Where:** a Scorer in the project. From `config/samples/webshop/scorer.yaml`.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Scorer
metadata: {name: tests-and-why, namespace: webshop}
spec:
  criteria:
    - The change has a test that fails without it.
    - The pull request's description says why the change is made, not only what it does.
  judgeRef: {name: reviewer}
  select:
    kinds: [Implement]
    phases: [Merged]
  samplePercent: 100
  maxPerDay: 20
  budgetUSD: 5
  improve:
    failures: 3
    window: 10
```

- **Then:** an agent reads every merged change against your sentences. When one sentence fails three times in the newest ten changes of one kind of implementer, an issue `status/proposed` appears that proposes to tell the agents.
- **What overrules it:** 20 judgements and 5 dollars a day here, whichever comes first. The issue waits for a triager or for you, and there is only one open at a time.

## 24. "My own Claude Code takes this one"

- **Where:** an Agent with `harness: external`.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata: {name: jane-laptop, namespace: webshop}
spec:
  description: Jane's local Claude Code.
  harness: external
  external:
    account: jane-agent
    roles: [implementer, specWriter]
    delegateOf: jane@example.com
```

- **Then:** once a Crew or a route names it, the operator offers the issue in a comment, your agent pushes a branch, and from there on everything is as usual: CI, the reviewer, your rules.
- **What overrules it:** an outside agent can't review, verify or plan. Only the person named in `delegateOf` can apply this.
- **Watch out:** no fence, and no recorded cost, so no budget sees it.

## 25. "Start new apps our way"

- **Where:** a Framework for the app's own files, a Standard for the rules, and a Bundle that names the set.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Framework
metadata: {name: shell-cli, namespace: webshop}
spec:
  displayName: Shell command
  description: A command in POSIX shell, with one test file.
  supportedTypes: [cli]
  template:
    url: https://git.example.com/you/house-templates
    ref: v0.1.0
    path: shell-cli
---
apiVersion: factory.thopus.io/v1beta1
kind: Bundle
metadata: {name: shell-tool, namespace: webshop}
spec:
  displayName: Shell tool
  description: A command in POSIX shell with our rules.
  frameworkRef: {name: shell-cli}
  standardRef: {name: shell-standard}
  computeRef: {name: small}
  deploymentRef: {name: gitea-release}
```

- **Then:** the planner can pick it, and a Unit that names `bundleRef: {name: shell-tool}` is born with your files. The Standard is recipe 14.
- **What overrules it:** `ref` is a tag or a commit, never a branch. A new `ref` on the Framework counts for repositories made from then on; only a Standard follows into those that exist.

# In the places we use

## 26. "Let me approve in Slack"

- **Where:** one switch in the chart, one Chat in the project.

```yaml
chat:
  enabled: true
```

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Chat
metadata: {name: webshop, namespace: webshop}
spec:
  host: slack
  credentialsSecretRef: {name: slack-bot}
  aliasPrefix: webshop
  slack:
    people:
      - slackID: U0123ABCD
        user: ada@example.com
```

- **Then:** six channels appear, `webshop-updates` to `webshop-alerts`, where you type `approve` or `changes: refund to the card`.
- **What overrules it:** chat gives nobody new powers: a command runs as the person who typed it, with that person's rights in the cluster, and each person adds their own entry.
- **Status:** tested against a fake Slack. Matrix is the other host, and can run in your cluster.

## 27. "Let our users ask in Linear"

- **Where:** the Problem. Jira and GitHub issues work alike.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: Webshop is an online shop for a small business that sells home goods.
  requestSources:
    - name: product
      linear: {team: ENG, label: factory}
      credentialsSecretRef: {name: product-linear}
      mode: Ask
```

- **Then:** an item in Linear with the label `factory` waits for your yes, becomes planned work, and hears back when it is released.
- **What overrules it:** `mode: Ask` keeps strangers' text away from the agents until you accept it; `On` lets it straight in.
- **Status:** tested against a fake.

## 28. "Staging first, and production only when I say so"

- **Where:** two targets in two AWS accounts, and an order on the Unit.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: staging, namespace: webshop}
spec:
  cloudFormation:
    region: eu-west-1
    account: "111111111111"
  credentialsSecretRef: {name: staging-aws}
  tier: development
---
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: prod, namespace: webshop}
spec:
  cloudFormation:
    region: eu-west-1
    account: "222222222222"
  credentialsSecretRef: {name: prod-aws}
  tier: production
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: receipts, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  type: function
  gitProviderRef: {name: gitea}
  frameworkRef: {name: aws-lambda-ts}
  standardRef: {name: aws-standard}
  deploymentRef: {name: gitea-release}
  deploy:
    - target: staging
    - target: prod
      after: staging
      approved: v0.2.0
```


- **Then:** each release goes to staging by itself. When it runs there it waits at production's door for `approved` to name it, in the UI, in chat or here.
- **What overrules it:** `approval` on the target beats its tier (`internal/model/deploy.go:41`). `version` on an entry pins one, which is also how to roll back (`units.yaml:192`).
- **Watch out:** don't show this with two targets on one Argo CD. From reading the code both would share one Application name (`internal/model/deploy_argocd.go:64`). Not tried.

## 29. "Work inside, show the world the releases"

- **Where:** the Problem.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop, namespace: webshop}
spec:
  idea: Webshop is an online shop for a small business that sells home goods.
  releases:
    - unit: orders-api
      github:
        repository: your-name/orders-api
        tokenSecretRef: {name: orders-api-github}
```

- **Then:** the entry turns releases on for that part, and each one appears on GitHub too, with its notes and files. The code and issues stay on Gitea.
- **What overrules it:** a different target on the Crew. thopus then publishes nothing and asks you which one is right.

## 30. "Deploy to AWS"

- **Where:** a DeployTarget, and a line on a Unit that was born for AWS.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: DeployTarget
metadata: {name: aws-prod, namespace: webshop}
spec:
  cloudFormation:
    region: eu-west-1
    account: "123456789012"
  credentialsSecretRef: {name: prod-aws}
  tier: production
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: receipts, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  type: function
  gitProviderRef: {name: gitea}
  frameworkRef: {name: aws-lambda-ts}
  standardRef: {name: aws-standard}
  deploymentRef: {name: gitea-release}
  deploy:
    - target: aws-prod
```

- **Then:** each release becomes CloudFormation stacks in that account and region. `account` is a guard: a key of another account is refused.
- **What overrules it:** `tier: production` waits for a person at each version, unless `approval: None`. An app on another Framework can't move here, because it is poured once.
- **Status:** tested against a fake AWS. Start with a development account.

## 31. "When production breaks, file the bug yourself"

- **Where:** an AlertSource.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: AlertSource
metadata: {name: alertmanager, namespace: webshop}
spec:
  type: alertmanager
  secretRef: {name: alertmanager-webhook}
  routes:
    - unit: orders-api
      namespace: webshop-prod
  dailyLimit: 5
```

- **Then:** an alert becomes an issue `kind/bug` with status `status/proposed`, in the repository of the part it is about. A triager sorts it (recipe 34), or you do.
- **What overrules it:** `dailyLimit`, so a storm of alerts makes at most five issues a day for each part (`alertsources.yaml:76`).

# Shape and first steps

## 32. "One repository for everything"

- **Where:** the Project, or one Problem.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Project
metadata: {name: webshop, namespace: webshop}
spec:
  layout: monorepo   # or multirepo
```

- **Then:** with `monorepo`, the default, parts of one stack share a repository, each in its folder. "One for everything" has one limit: parts on another Standard or Deployment get another repository (`api/v1beta1/unit_types.go:43`).
- **What overrules it:** the Problem's `layout`. A part that exists stays where it is.
- **Watch out:** in a shared repository an issue needs the label `unit/<name>`, or no Crew takes it. On v0.33.0 to v0.33.2 use `multirepo` (`docs/getting-started/problems.md:60`).

## 33. "Fix your own failures, but ask me first"

- **Where:** the Problem.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: meal-planner, namespace: webshop}
spec:
  idea: A page where my family picks the week's dinners and gets one shopping list.
  autopilot: Ask   # the default. Quote "On" and "Off": bare, they can be read as true and false
```

- **Then:** `Ask`, the default, proposes for each failed issue what to do and waits for your yes. `On` does it. `Off` leaves it lying there (`internal/model/autopilot.go:45`).
- **What overrules it:** what only you can decide still reaches you.

## 34. "Sort the inbox for me"

- **Where:** the Crew.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata: {name: orders-api, namespace: webshop}
spec:
  unitRef: {name: orders-api}
  implementer: {name: implementer}
  reviewer: {name: reviewer}
  triager: {name: reviewer}   # one Agent may do two jobs
```

- **Then:** an issue labelled `status/proposed` is read by an agent, which makes it ready, asks for a plan, asks you something, or closes it. It takes no place from the building work (`crews.yaml:533`).
- **What overrules it:** the milestone `Later` keeps an issue out of its sight. Without a triager you sort.

## 35. "I'll pick the stack myself"

- **Where:** a Problem without an `idea`, and a Unit.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: webshop-core, namespace: webshop}
spec:
  displayName: Webshop Core
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: orders-api, namespace: webshop}
spec:
  problemRef: {name: webshop-core}
  description: Accounts, carts and orders.
  type: service
  gitProviderRef: {name: gitea}
  bundleRef: {name: python-service}
  connectorRefs: [postgres]
```

- **Then:** no planner. A repository appears with FastAPI, the Python rules, small sizing, Kubernetes manifests and a PostgreSQL connection. Give it a Crew and write issues.
- **What overrules it:** `bundleRef` stands for four refs; name the bundle or the four, never both. A Problem is planned or written by hand for good.
- **Softer:** keep the planner and say it as a sentence, "Use Python and FastAPI" (recipe 15).

## 36. "Work on the repository I already have"

- **Where:** a Unit with `adopt: true`. `thopus-session adopt` writes it for you.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: billing-core, namespace: webshop}
spec:
  displayName: Billing
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: invoices, namespace: webshop}
spec:
  problemRef: {name: billing-core}
  type: service
  gitProviderRef: {name: gitea}
  adopt: true
  checkCommand: cargo test --all
  checkContexts: ["ci / test*"]
```

- **Then:** the operator writes nothing into it. It checks `.thopus.yaml`, protects `main` with *your* checks, and lets the Crew in. The Crew's first issue is to write an `AGENTS.md`, for you to approve.
- **What overrules it:** agents wait until `main` really reports those checks. `checkCommand` and `checkContexts` are only for a Unit without a Standard.

## 37. "Use GitHub instead of the built-in Gitea"

- **Where:** a GitProvider, and one line on the app.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: GitProvider
metadata: {name: github, namespace: webshop}
spec:
  provider: github
  owner: your-org
  credentialsSecretRef: {name: github-credentials}
---
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: gift-cards, namespace: webshop}
spec:
  idea: Customers can buy a gift card and pay with one.
  gitProviderRef: {name: github}
```

- **Then:** every repository of this app is born in your organization: issues, pull requests and GitHub Actions there. Agents work through a GitHub App with a token for one repository, for an hour.
- **What overrules it:** left out, `gitProviderRef` is `gitea`. `Problem.spec.gitProviderRef` does this for each app, and nothing says it for the whole project. It is the app's address for good: thopus doesn't move a part to another host. One project can use both, app by app.
- **For no Gitea at all,** `gitea.enabled: false` (`values.yaml:710`) also takes away the ready-made project, catalog and Agents, so you bring those yourself, and push the templates (`docs/guides/git-hosts.md:91`, `dist/chart/templates/gitea/_catalog.tpl:10`).
- **Status:** tested against a fake GitHub. GitLab is the same with `provider: gitlab` and a `url`.

## 38. "Only on the machines I give it"

- **Where:** chart values for all agents; an Agent for one.

```yaml
agentSandboxes:
  perNode: 3
  placement:
    nodeSelector: {pool: agents}
    tolerations:
      - {key: agents, operator: Exists, effect: NoSchedule}
```

- **Then:** every agent's sandbox lands on that pool, away from Gitea and your own work.
- **What overrules it:** the same field on an Agent, which replaces the chart's: `nodeSelector` on the Agent replaces the chart's `nodeSelector` and leaves the tolerations alone.

---

# What can't be set

1. **A daily spending stop for a project.** Only an alert (recipe 11).
2. **An approval rule or a budget for a whole app.** They live on each Crew, and a Crew that the planner makes later starts without them.
3. **Another host or another stack for a part that exists.** A planning round can move a part to another folder or repository, but not to another host or stack.
4. **Another set of agents for an app's existing Crews, through the Problem.** `Problem.spec.agents.implementer` and `reviewer` count when a Crew is made. After that, change the Crew.
5. **A designer for an app.** `Problem.spec.agents.designer` exists and the chart makes an Agent `designer`, but no controller reads the field. Don't promise anything of it.
6. **A person for a change to the checks.** Approval rules skip it (recipe 1).
