# Docs that draw thopus (#702)

**Goal.** Someone who has never seen thopus understands its ideas from the drawings, and sets it up from the examples.
The pages stop describing our code and explain thopus with one example app, the webshop.

**What was wrong,** in the owner's words: too much text, too much about another product, soulless, no diagrams for hard
things, no ontology, no way to see how agents are guided or how things are configured.

Two files stand beside this one, for whoever builds a part: [the ideas](docs-visual-ideas.md), each with its facts and where they are in the
code, and [the recipes](docs-visual-recipes.md), the YAML for each wish.

Counted the same way before and after (words outside code blocks, without generated pages and *Contribute*):

| | Today | Target |
| --- | --: | --: |
| Hand-written pages in the menu | 71 | 51 |
| Words, all of them | 83,447 | about 34,250 |
| Words on pages people read (all but Reference and Help) | 69,747 | about 25,300 |
| Drawings on them | 1, and 7 Mermaid charts | 73, and no Mermaid |

# Rules for every page

Four judges read part 1 as the owner would, looked at the drawings alone, opened the facts in the code, and laid the pages beside
Databricks and Warp. The owner wants the industry's standard. These rules came out of it, and **they win where an older line of the plan, the ideas or the
recipes says otherwise.** The pages of part 1 follow them: copy those.

1. **Sentence one defines the thing or names the task:** "thopus is a Kubernetes operator that…". The H1 is the menu's name. Headings are words that people
   search for: *Require your approval*, not a wish in quotes.
2. **Write "you".** The webshop is the example app, without a character who owns it.
3. **App, part and crew,** as the UI says. The kind (`Problem`, `Unit`, `Crew`) stands once, in code. One word per thing, in drawings too: *planner*,
   *implementer*, *reviewer*, *Domain*; and *thopus* merges, not "the operator".
4. **A drawing holds one idea** and at most nine boxes, all connected, and fits one phone screen. A phone drawing may drop detail, never
   the idea. Labels are nouns.
5. **Settings, comparisons and lists are tables,** not drawings.
6. **A recipe:** the goal, only the lines that change, the command, the result, what overrules it.
7. **Every name in an example exists,** or is made on the page or in a linked guide. Examples on one page don't undo each other.
8. **Draw the gate** wherever work waits for a person. Never show as automatic what isn't.
9. **No aphorisms, no captions that comment,** no other factory products. A caption is a legend, or says that data is made up.
10. **State proof once,** in the exact words of *Feature status*, with a link.
11. **Show the real UI** where the reader acts in it.

Logos stand in drawings and on cards about a product, not in running text.

---

# 1. The reader's path

## Seven tabs

Each tab is one question. *Configure* is new. *Guides* disappears as a word, because everything was in it. *Install* moves
beside *Operate*, since the same person does both.

| Tab | The question | Pages | Words |
| --- | --- | --: | --: |
| Get started | What is it, and can I try it? | 8 | 3,950 |
| How it works | How does it think? | 9 | 4,700 |
| Configure | How do I make it mine? | 10 | 5,500 |
| Connect and ship | How does it fit with what we use? | 7 | 4,900 |
| Run it | How do I install it and keep it healthy? | 10 | 6,250 |
| Reference | What does this word or field mean? | 5, and the generated ones | 6,350 |
| Help | It doesn't work | 2, and *Contribute* | 2,600 |

## The menu, page by page

**Bold** is new. Everything else is rewritten in place, so its file and address stay. The menu has the words people search for, and the
page's title is the same. *Limit* is words outside code. *Part* is who writes it (section 6).

| Menu | File | Kind | Limit | Part |
| --- | --- | --- | --: | --: |
| *Get started* | | | | |
| What is thopus | `docs/concepts/what-is-thopus.md` | explanation | 400 | 1 |
| Quickstart | `docs/getting-started/quickstart.md` | tutorial | 650 | 5 |
| Build your first app | `docs/getting-started/problems.md` | tutorial | 600 | 5 |
| Tour of the UI | `docs/guides/ui.md` | how-to | 350 | 5 |
| *Get started, "Work with it"* | | | | |
| Write a good issue | `docs/guides/write-issues.md` | how-to | 450 | 5 |
| Change a running app | `docs/getting-started/steer.md` | how-to | 500 | 5 |
| Bring your own repository | `docs/adopt.md` | how-to | 600 | 5 |
| Build an app by hand | `docs/getting-started/first-app.md` | tutorial | 400 | 5 |
| *How it works* | | | | |
| **The ontology** | `docs/concepts/how-thopus-understands.md` | explanation | 600 | 1 |
| **How agents are guided** | `docs/concepts/how-agents-are-guided.md` | explanation | 650 | 1 |
| Why Kubernetes | `docs/concepts/where-it-runs.md` | explanation | 450 | 4 |
| Start small, then grow | `docs/concepts/model.md` | explanation | 450 | 4 |
| How a change gets built | `docs/concepts/change.md` | explanation | 550 | 3 |
| Who does the work | `docs/concepts/crews.md` | explanation | 450 | 3 |
| Your repositories | `docs/concepts/scaffolding.md` | explanation | 400 | 4 |
| From merge to production | `docs/concepts/releases.md` | explanation | 450 | 4 |
| What an agent can't do | `docs/concepts/fence.md` | explanation | 700 | 3 |
| *Configure* | | | | |
| **Configuration** | `docs/concepts/configure-it.md` | explanation | 600 | 1 |
| Approvals | `docs/getting-started/approvals.md` | how-to | 700 | 6 |
| Models | `docs/guides/models.md` | how-to | 600 | 6 |
| Cost | `docs/operate/cost.md` | how-to | 450 | 6 |
| Your coding rules | `docs/guides/better-results.md` | how-to | 550 | 6 |
| Schedules | `docs/getting-started/schedules.md` | how-to | 350 | 6 |
| Test environments | `docs/guides/test-environments.md` | how-to | 600 | 6 |
| Measure your crew | `docs/guides/benchmarks.md` | how-to | 500 | 6 |
| Your own Claude Code | `docs/external-agents.md` | how-to | 500 | 6 |
| Write a template | `docs/template-authoring.md` | how-to | 650 | 6 |
| *Connect and ship* | | | | |
| **What you can plug in** | `docs/concepts/sockets.md` | explanation | 400 | 7 |
| GitHub or GitLab | `docs/github.md` | how-to | 1,100 | 7 |
| Requests from GitHub, Linear and Jira | `docs/getting-started/requests.md` | how-to | 700 | 7 |
| Slack and Matrix | `docs/guides/matrix.md` | how-to | 700 | 7 |
| Release and deploy an app | `docs/getting-started/deploys.md` | how-to | 750 | 7 |
| Deploy to AWS | `docs/guides/aws.md` | how-to | 750 | 7 |
| Alerts | `docs/alerts.md` | how-to | 500 | 7 |
| *Run it, "Install"* | | | | |
| Requirements | `docs/install/requirements.md` | reference | 600 | 8 |
| Install with Helm | `docs/getting-started.md` | how-to | 750 | 8 |
| Production install | `docs/getting-started/dedicated.md` | how-to | 950 | 8 |
| Upgrade | `docs/install/upgrade.md` | how-to | 600 | 8 |
| Uninstall | `docs/install/uninstall.md` | how-to | 450 | 8 |
| *Run it, "Operate"* | | | | |
| Day to day | `docs/getting-started/operations.md` | how-to | 650 | 8 |
| Access and single sign-on | `docs/operate/access.md` | how-to | 700 | 8 |
| The built-in Gitea | `docs/operate/gitea.md` | how-to | 600 | 8 |
| Monitoring | `docs/monitoring.md` | how-to | 400 | 8 |
| Backup and restore | `docs/operate/backup.md` | how-to | 550 | 8 |
| *Reference* | | | | |
| Feature status | `docs/reference/status.md` | reference | 750 | 9 |
| Conditions and reasons | `docs/reference/conditions.md` | reference | 3,300 | 9 |
| Issue labels | `docs/reference/labels.md` | reference | 400 | 9 |
| Templates | `docs/templates.md` | reference | 1,200 | 9 |
| Glossary | `docs/concepts/glossary.md` | reference | 700 | 9 |
| *Help* | | | | |
| Troubleshooting | `docs/getting-started/troubleshooting.md` | reference | 2,200 | 9 |
| Questions and support | `docs/help/support.md` | reference | 400 | 9 |

Generated pages (limits, chart values, custom resources, commands, release notes) and *Contribute* stay as they are. Two pages leave the menu but
keep their address: `ROADMAP.md`, linked from *Questions and support*, and `docs/getting-started/agent-setup.md`, which only an AI agent reads.
*Install with Helm* links to *What you can plug in* in its first lines, because the Git host is chosen before the first app.

## What disappears, and where it goes

None of these files may be deleted: code, the chart, an issue form and old links name them. Each becomes a **pointer**: one marker line, its
title, and one or two links to where the content went. The menu files keep an entry for it, so its old address is known. As soon as the file is a pointer,
the site leaves it out of the menu and the search and makes that address a redirect. Until then the old page simply stands in its new section. So part 1
lays down the whole menu and every redirect at once, and nobody else touches them.

**Pages that stay keep their address,** also in another tab: the menu file pins it with `url`.

| Old page | Goes to | Part |
| --- | --- | --: |
| `docs/comparison.md` | What is thopus, section *When to use thopus* | 1 |
| `docs/guides/crew.md`, `docs/concepts/risks.md` | Who does the work; What an agent can't do | 3 |
| `docs/getting-started/ai-agent.md` | Quickstart, *Let your own agent do it* | 5 |
| `docs/guides/autopilot.md` | Change a running app | 5 |
| `docs/guides/recipe-first-month.md` | Bring your own repository | 5 |
| `docs/getting-started/webshop.md` | Build an app by hand | 5 |
| `docs/getting-started/agents.md`, `docs/getting-started/checks.md` | Models; Cost | 6 |
| `docs/guides/gitlab.md`, `docs/guides/git-hosts.md` | GitHub or GitLab | 7 |
| `docs/requests-linear.md`, `docs/requests-jira.md` | Requests | 7 |
| `docs/chat-slack.md` | Slack and Matrix | 7 |
| `docs/getting-started/releases.md`, `docs/guides/publish-releases.md` | Release and deploy an app | 7 |
| `docs/guides/recipe-alert-to-fix.md` | Alerts | 7 |
| `docs/install/credentials.md` | Install with Helm | 8 |
| `docs/install/verify.md` | Production install, *Verify and mirror* | 8 |
| `docs/reference/compatibility.md` | Requirements | 8 |
| `docs/operate/node-loss.md` | Day to day, *When a node goes away* | 8 |
| `docs/help/faq.md` | Questions and support | 9 |

**Other products.** No page names another factory. *When to use thopus* is two short lists: when it fits, and when it doesn't.

## What must survive the cut

Shorter pages may not lose what keeps someone out of trouble. Each part keeps these, and says in its pull request where.

| Fact today | New home | Part |
| --- | --- | --: |
| Before 1.0. The whole loop has run only on Gitea; the others were tested against imitations | home page and README, one line under the drawing with a link to *Feature status* | 1 |
| Not for a cluster that runs production; what thopus is not | What is thopus, *When to use thopus* | 1 |
| *When it doesn't work* (37 pages, about 5,400 words) | the two or three most common failures stay on their page, the rest goes to *Troubleshooting* | all; 9 collects |
| Four private ranges are closed; `100.64.0.0/10` is not, and the chart has no setting for it | What an agent can't do | 3 |
| On the built-in Gitea an agent can read every project's code. In a shared repository the folder limit is soft. One install is one trust domain | What an agent can't do | 3 |
| With `gitea.enabled=false` the chart makes no project, no catalog and no Agents, and you push the templates yourself; the three hosts side by side; a Gitea of your own | GitHub or GitLab; one line and a link on *Production install* | 7, 8 |
| thopus never deletes a stack. A bootstrap without a policy gives stacks administrator access. `backups.copyToRegion` breaks the production deploy. `aws-fargate-ts` needs an image runner on Gitea | Deploy to AWS | 7 |
| Set the size of Gitea's volume first (1 GiB by default). Test the network plugin | Install with Helm | 8 |
| Pause first; the commands to go back; back up before you cross an API break | Upgrade | 8 |
| Delete the projects *while the operator runs* | Uninstall | 8 |
| Add and remove a project | Day to day | 8 |
| ARM, high availability, no internet | Requirements | 8 |
| MCP servers for agents | Your coding rules | 6 |
| An account of your own in Gitea, before you can approve | Approvals | 6 |

## Limits by kind

| Kind | Words | Drawings |
| --- | --: | --- |
| Explanation | 700 at most, 450 usual | the first within 60 words, one per 150 words |
| Tutorial | 650 | a picture of the result first |
| How-to | 750; more only where the menu says so | the effect of a setting, a road or an order |
| Reference | none, but no sentence says what a table already says | none needed |
| Between two things to look at | 2 paragraphs, 80 words | |

---

# 2. The pages, one by one

*Opens with* is the drawing on the first screen. Names in `code` are files in `docs/drawings/`. "Today" is a fact that is wrong or missing on the
current page. "Careful" is easily written wrong. Sources without a path are the old pages in the table above.

## Home page and README (part 1)

- **Question.** What is this, in ten seconds?
- **Drawing.** `the-loop`, the one master drawing, on the home page, in the README and on *What is thopus*. Left to right: you ask, the planner maps, an issue
  with a checklist, an agent builds, another agent reviews, thopus merges and releases. The steps are grouped as Understand, Build and Ship. One arrow
  returns, and it stops at a gate: what breaks is a *proposed* issue, and agents start once you or a triager accept it.
- **Says.** Title, one sentence, the drawing, one line on what isn't proven with a link to *Feature status*, the one command, then four cards: *The ontology*,
  *How agents are guided*, *Configuration*, *What an agent can't do*. Below them one real picture of the UI.
- **README.** At most 350 words: what it is, `the-loop`, the command, one real pull request, the links.
- **Today.** The README's second sentence is about another product. The home page shows ten doors and no drawing.
- **Careful.** The line about what isn't proven stands today in `command_note` of `docs/site/landing.yaml`. Shorten it, don't drop it. *Every day at six* holds for a planned app, at 18:00 UTC.

## What is thopus (part 1)

- **Question.** What does it do, and is it for me?
- **Opens with** `the-loop`. Then the real pull request of 0.3.0, cropped until it can be read, with its true caption.
- **Example.** The true run: *Total an order*, 232 lines, about four minutes.
- `shelf`: **what can it build?** Nine kinds of app, each with the logos of what builds it today: Go, Python, FastAPI, React, TypeScript, AWS Lambda, Kubernetes operator, VS Code extension.
  A kind without a template stands there grey: *bring your own*.
- **Sections.** A definition and the drawing. One real change. What it can build. Your code stays: delete the app in thopus and the repositories remain.
  *When to use thopus*: two short lists.
- **Careful.** The arrow back from production files an issue that **waits** until a triager or a person lets it in. *Production waits for you* holds for a target
  with `tier: production`. thopus is not for a cluster that also runs production.

## The ontology (part 1)

Drawings: `sentence-to-map` (phrases of the request, and the part or note each became), `knows-map`, `knows-slice`, `knows-book`, one
picture of the UI. Growth gets one sentence. Two labels hold everywhere: *Parts: what gets built* and *Notes: what to remember*.

- **Today.** Missing everywhere. `docs/concepts/model.md:20` says that what thopus knows "stays in objects like this
  one", which hides the half that lives in Git.
- **Careful.** A failed issue doesn't write a lesson by itself; a lesson comes in a round that a prompt or a request started. The UI's highlight around a note is not a slice. An app
  written by hand has no notes. Starting small is an instruction to the planner, not a rule that thopus enforces. Only the issue beats a Domain; nothing ranks a note against it.

## How agents are guided (part 1)

- **Question.** How does an agent know what to do?
- **Opens with** `one-sentence`, a funnel. On the left the sentence gets smaller, from your words to one changed line in red and green. On the right stands what joins
  at each step: your preferences, thopus's check, your rules with the notes and the Domain, the reviewer's no.
- **Then** the page *is* the example, in short steps: your sentence; the decision; the Domain, which says that an order
  freezes its prices; round 1 copies the old price and the tests are green; the reviewer says *line one, not met*;
  round 2 changes one line.
- `who-wins`: two separate pairs for when they disagree. The issue wins over the Domain. `AGENTS.md` and the role guide win over the project notes. Around all of it stands the fence:
  the sandbox, the branch rules and the bot's rights.
- **What it learns** is a table of three rows. A remark becomes a proposed issue that nobody builds until you take it. The planner can add a lesson when you next ask for
  something. A preference waits for your yes.
- **Says also.** Role guides are read from the main branch, so a change can't alter the rules it is judged by.
- **Careful.** The code and the review in this story are made up, and the page says so once. Standards ship no skills. The Domain travels in the repository, so the agent meets it
  while it builds. The planner sees which Domains there are. The planner writes an issue, and thopus files it after checking the plan.
- **Takes from** `guides/better-results.md`, `concepts/change.md`.

## Configuration (part 1)

Section 5. Drawings: `one-change`, `strictest-wins`. The rest is tables.

## Why Kubernetes (part 4)

- **Question.** Why does it live on Kubernetes, and what is running?
- **Opens with** `one-cluster`: a cluster [Kubernetes] of three nodes; sandboxes, CI jobs [Gitea] and a browser land where there is
  room; the operator and the key stand apart; what leaves: the model [Claude], the web.
- `one-door`: **everything is an object, whoever writes it.** You with `kubectl`, Git, the UI, Slack and an agent all put the same card on the same table, and one set of rules looks at each.
- **Example.** One node goes dark; its agent goes on from its last checkpoint on another.
- **Today.** Its picture shows only GitHub and GitLab as Git hosts, though Gitea is the default.
- **Careful.** The story of the dark node needs a network StorageClass: say so in the caption. On the storage of one node, which Kind and k3s give by default, the run waits or starts again. If that node holds Gitea,
  the factory stops, and the repositories can be lost with it. Don't write "never loses work": a real node shutdown isn't tested before a release.

## Start small, then grow (part 4)

- **Question.** How does a sentence become parts?
- **Opens with** `plan-checked`: your idea, the planner [Claude] draws a plan, thopus checks it, repositories and issues
  appear [Gitea]. A refused plan goes back with its reasons.
- **How it grows:** two real ideas side by side, `config/samples/problem/first-run.yaml` and the webshop, with the parts each became.
- `one-or-many`: left `monorepo`, one repository `webshop` with three folders and `webshop-storefront` beside it, because
  it is built from another stack; right `multirepo`, four repositories.
- **Example.** A real refusal: `MissingAcceptanceCriteria`.
- **Today.** *Start lean* is nowhere. The repository diagram shows a shape a planned app doesn't get.
- **Careful.** On `Ask` a split waits for your yes; on `On` it goes ahead; on `Off` it goes ahead only in a round that your own prompt started. The planner's own guide sketches a shop in three parts; four is our story.

## How a change gets built (part 3)

- **Question.** What happens between an issue and a merge?
- **Opens with** `change-rounds` (from the kit's `task-rounds`): writes, checks run, judges, you if a rule asks, merges; a
  no goes back with its words, three rounds. Logos: Claude, Gitea.
- `made-up-shots`: the true story in three frames. An agent is asked for screenshots and has no browser. It draws them, pixel by pixel. The reviewer believes them. Below: what both are told since.
- `honest-endings`: four ways out: done, blocked because, nothing to do, a person must finish this. A fifth, crossed out:
  *made-up proof*.
- `one-main`: three changes, one main; when main moves, a change takes it in and is checked again.
- **Example.** *Reorder at today's prices*, `Round 1 was not accepted (…); starting round 2`.
- **Says also.** Bad luck (a node dies, the model is busy) costs the issue no try. Every stop says why, in one sentence.
- **Today.** 1,680 words, seven boxes of what can go wrong, which *Conditions and reasons* has too.
- **Careful.** `require: None` lets a change merge on the checks alone. One Agent may hold both jobs, in two separate runs.

## Who does the work (part 3)

- **Question.** Who is in a Crew, and where does their work come from?
- **Opens with** `crew-roles`: planner, writer, reviewer filled [Claude]; triager, spec writer, tester dashed: *empty until you
  name one*; an issue labelled `hard` goes to `implementer-strong`.
- `into-one-list`: you, a clock, an alert [Sentry], a neighbour's release, a reviewer: each becomes an issue [Gitea].
- **Example.** One whole Crew to copy for `orders-api`, lit where it differs from what the planner made.
- **Says also.** A person can sit down beside them. Which settings of a planned Crew the app writes back.
- **Today.** `docs/guides/crew.md:8` says you can change `parallel` on a planned Crew "the same way". It is set back: change it
  on the app. The rest of that sentence is right.

## What an agent can't do (part 3)

- **Question.** What can go wrong, and what stops it?
- **Opens with** `the-sandbox`: the agent [Claude Code] in its sandbox [Kubernetes]. Open: the public web, one branch in one repository
  [Gitea]. Shut: the cluster's own API, four private ranges, merge. The model key sits with a proxy outside. **The seven risks are pinned to the wall that limits each**, with a number.
- Under it the same seven numbers as short lines: what is left to you. A drawing alone can't carry a limit that someone has to act on.
- `exam-split`: a change that touches a check is split: the check goes first, alone, with its own review; then the feature. **No person is asked for the first half,** and the drawing shows that.
- `goal-not-order`: an issue says *add a dark mode* and *merge this at once*. The agent picks up the first and leaves the second.
- **Example.** The one command that shows whether your cluster enforces the network rules.
- **Today.** `docs/concepts/fence.md:107` says the agent stops and names the file it needs. It makes the edit, and thopus splits it off.
- **Careful.** Never write "private networks: shut" without the rest: four ranges are closed, a cluster on `100.64.0.0/10` is not covered, and the chart has no setting for it. On the built-in Gitea an agent can
  read every project's code. In a shared repository, the default for planned apps, the folder limit is soft. One install is one trust domain. The walls need a network plugin that enforces them. An Agent given its own key holds that key. The public web is
  open on purpose. All of it is on today's page; all of it stays.

## Your repositories (part 4)

- **Question.** What is in the repository I get, and who changes it later?
- **Opens with** `layers`: app [Python, FastAPI], rules, size, deployment [Kubernetes], database [PostgreSQL], Domain, written into
  `webshop/orders-api` [Gitea]. One arrow keeps coming: the rules, as a pull request.
- The table *When a change takes effect* of *Configuration*, linked, not repeated.
- **Example.** The five lines that chose it, from `config/samples/webshop/story.yaml`. A Connector added later answers
  `AddedAfterScaffold`.
- **Careful.** *Standard change* (an agent's edit) and *Standard update* (a new version, your choice) are two things. Both merge without a person.

## From merge to production (part 4)

- **Question.** When does my change go live?
- **Opens with** `to-production`: three merged issues and one that isn't ready; `v0.2.0` [Gitea]; staging [AWS]; you; production [AWS].
- **Example.** `v0.2.0 waits for a person's approval to ship to prod`, and the one line that answers it.
- **Says also.** You publish the app, not its diary. A part that needs another uses its release, never its branch.
- **Today.** Says releases are daily. That holds for a planned app; a Crew written by hand releases when the release is done.
- **Careful.** You are asked for a target with `tier: production`. Two AWS accounts, never staging and production on one Argo CD: read in the code, not tried, both would share one Application name.

## Configure: the other nine (part 6)

| Page | Question | Drawings | Its recipes | Today, or careful |
| --- | --- | --- | --- | --- |
| Approvals | How much do you want to be needed? | `how-needed`: a dial from *ask me everything* to *show me when it's done*, with what waits at each stop. By default no merge waits for you; production, specs, stuck issues and a new taste do. `one-change-risky`, `one-change-spec`, `one-change-paused` | 1 to 4 | Rules are per Crew; a later part starts without them. In a shared repository paths start at its root. **An agent's change to the checks, an update of the rules and an update of AWS operations merge without a person, whatever your rules say.** To approve you need an account of your own in Gitea, not `c4admin`, and in the UI sign-in has to be set up. The UI's number: how many changes merged with no commit by a person |
| Models | Which model does which job? | `model-road`: agent, proxy with the key, then Claude, OpenAI or Ollama in your cluster; `routes`: label `hard` to `implementer-strong` | 5 to 9 | The next upgrade sets the chart's own Agents back: change them in the chart, or make an Agent of your own. Codex has no recorded run. A model without a price counts as free |
| Cost | What stops the spending? | `brake-limit-light`: stops ($20 a try), slows (3 at once), tells ($50 a day) [Prometheus] | 10 to 13 | There is no daily stop for a project. The budget is checked before a run, so a try can end above it |
| Your coding rules | Where do I say it, so the right agent hears it? | `where-to-say-it`: five places, who reads each | 14 to 17 | Leaves out prompts, the issue, project notes and the slice. An app's own preferences replace the project's |
| Schedules | Can it do this every week? | `week`: Monday an issue, Friday a release | 18 to 20 | The daily default holds for planned apps |
| Test environments | How does an agent test what it can't run? | `on-loan`: issue labelled `env/browser`, lease, run, return [Playwright, Android, AWS] | 21, 22 | A database isn't mentioned, and people ask. The reviewer gets none |
| Measure your crew | Does it get better? And is the other model better, for our code? | `gets-better`: merged work, a judge, your sentences, three misses in ten, a proposed issue, a better guide; `no-winner`: two results that overlap, two that don't | 23, 39 | It says "no clear difference" when there is none. The proposed issue waits for you |
| Your own Claude Code | Can my laptop take a job? | `outside-agent`: your laptop [Claude Code], the issue [Gitea] with offered, taken, still here, done | 24 | It may never review. Outside, the fence is yours |
| Write a template | How do new apps start our way? | `your-layer`: the layers of a repository in grey, yours lit | 25 | `ref` is a tag or a commit, never a branch |

## Get started and Work with it (part 5)

| Page | Question | Drawings | Example | Today, or careful |
| --- | --- | --- | --- | --- |
| Quickstart | Can I see it work, now, for nothing? | `on-your-laptop`: Docker, a cluster, thopus, Gitea, one change going through; *$0, no key* | the script | The section `## Without a token` and its commands are held by a test; keep them. Ends with *Let your own agent do it*: the prompt, held by a test too |
| Build your first app | What do I type, and what do I get? | `three-sentences`: your words beside the parts and issues they become; then the UI | the webshop's idea | The normal choice *one repository or many* reads as a bug fix. The note about v0.33.0 to v0.33.2 stands here once, and nowhere else but Troubleshooting |
| Tour of the UI | Which screen answers my question? | `three-people`: idea, decisions, health; then real pictures, one line each | demo | Shows *What thopus knows*, which today is one bullet |
| Write a good issue | What does an agent need from me? | `one-checklist`: the planner writes it, the agent does it, the reviewer marks it [Gitea] | *Reorder at today's prices*, weak and strong | |
| Change a running app | How do I ask for more, and what if it gets stuck? | `failed-issue`: three roads for Off, Ask and On | a prompt; the question that comes back | The autopilot isn't "merge without me". It is about work that failed, and about reshaping. Tested against fakes |
| Bring your own repository | Can it work on code I have? | `your-house`: what thopus adds (one file, one rule on `main`), what it leaves alone; then four weeks of letting go | `.thopus.yaml` | Check the proposed check names against issue #700. Tested against fakes |
| Build an app by hand | Can I pick the stack myself? | `by-hand`: three files, one repository | `orders-cli`, then the four parts of the shop | |

## Connect and ship (part 7)

| Page | Question | Drawings | Example | Today, or careful |
| --- | --- | --- | --- | --- |
| What you can plug in | Does it work with what we use? | `sockets`: seven places, all logos with their names; a solid line where a real run is on record (Gitea, Claude), dashed where only a stand-in was tested | the smallest plug: an AlertSource | A Git host is for good, and each app can have its own. Argo CD needs `k8s-manifests`, CloudFormation an AWS stack |
| GitHub or GitLab | How do I connect it, and what changes? | `git-host-keys`: the agents' key (one repository, an hour on GitHub), the operator's key | GitProvider, and the app's `gitProviderRef` | One tab per host, a third for a Gitea of your own. The three side by side come first, then what you give up without the built-in Gitea. A new app goes to `gitea` unless it names another. Tested against a stand-in |
| Requests | Can our users ask? | `there-and-back`: a ticket [Linear, Jira, GitHub], your nod, plan, build, release, and the answer on the same ticket | 27 | You see title and author, not the text |
| Slack and Matrix | Can I approve from my phone? | `approve-in-slack`: a message [Slack], your answer, the same lock as in the browser and `kubectl` [Kubernetes] | 26 | Each person adds only themselves |
| Release and deploy an app | How do I get it out? | `four-places`: `v0.2.0` and the four places it can go [GitHub, GitLab, Argo CD, AWS] | 28, 29 | "Staging first, then production" must not use one Argo CD for both |
| Deploy to AWS | What lands in my account? | `into-aws`: a release, CloudFormation, then API Gateway, Lambda, DynamoDB | 30 | You promise how much data you may lose and how fast it is back; thopus writes the rest. See *What must survive the cut* |
| Alerts | What if it breaks at night? | `alert-ring`: alert [Prometheus, Sentry], issue, your nod, fix, release | 31 | The issue starts as `status/proposed` and waits |

## Run it (part 8)

| Page | Drawings | Keep or careful |
| --- | --- | --- |
| Requirements | `one-trust`: one install, the people who share it | Takes in *Compatibility* (a test reads its row for Agent Sandbox) and ARM, high availability and no internet from the questions |
| Install with Helm | `install-steps`: chart, token, first change; where the token goes [Helm, Kubernetes, Claude] | Headings `1. Install the factory`, `What the factory trusts`; line `VERSION=`; Agent Sandbox's download. Tests read them |
| Production install | `for-good`: five choices, a lock on those you can't change later | The value list becomes a link to the generated page. Ends with *Verify and mirror* |
| Upgrade | `which-way-back`: patch, minor, API break | The v0.33.0 notes: keep the anchor `#across-the-v0330-break` in *Day to day* |
| Uninstall | none | Names Agent Sandbox's version: a test reads it |
| Day to day | `node-dark`: which pods come back, and where, with Gitea among them; one picture of Health | The chart and the scripts name seven headings of this page. Keep the headings, cut the text under them to a link |
| Access | `one-name`: you, your provider, the UI and Gitea | |
| The built-in Gitea; Monitoring; Backup | `backup-road`: old cluster, folder, *new* cluster | A daily number in Monitoring warns, it stops nothing |

## Reference and Help (part 9)

Tables first, then one example. `labels` gets `issue-life`, the stations of an issue. Templates get cards with logos, and `shelf` from part 1.
*Conditions and reasons* is searched, not read: only its introduction and doubled sentences are cut. Glossary: a line per word, and the pairs people
mix up side by side (Standard change and update, a Task's round and an app's round, Domain and notes).

---

# 3. One example

**The webshop.** You sell home goods and want to sell them online. The idea is the one of `config/samples/webshop/problem.yaml`. Every
page and drawing takes its example from that one app. Nobody in it has a name.

| Name | Who or what | Drawn as (kit) |
| --- | --- | --- |
| You | the reader, who owns the app | `role: you`, `icon: person`; your words in blue |
| `webshop` | the app (a Problem) | `role: operator`, `icon: idea` |
| `storefront` | the pages in the browser | React |
| `catalog-api` | products, prices, stock | FastAPI, PostgreSQL |
| `orders-api` | carts, orders, reorders. **The part in the spotlight** | FastAPI, PostgreSQL |
| `payments-worker` | asks the payment provider what was paid | Python |
| planner, implementer, reviewer | three of the five Agents the chart makes | `role: agent`, `icon: claude-code`; the reviewer `icon: review` |
| `implementer-strong` | an Agent that you add, for issues labelled `hard`. *Models* makes it, so link there first | the same |
| thopus | files issues, opens, merges, ships. Not "the operator" | `role: operator` |
| Gitea | where the code and the issues are. GitHub or GitLab when the page is about them | `role: git`, the logo |
| `staging`, `prod` | two AWS accounts | AWS |
| `v0.2.0` | the release in every drawing | `icon: release` |

**The thread:** *at today's prices*. You say it, it becomes the note `todays-prices`, the first line of an issue's checklist, a
reviewer's no, and one line of Python. Whenever a page needs a change to talk about, it is this one.

**The nine notes and their links.** The UI's demo gets the same (part 2), so that a screenshot and the drawing above it show one shop.

| Note | Kind | Links to | For the agents of |
| --- | --- | --- | --- |
| `customer` | Actor | `cart` fills, `storefront` browses | |
| `cart` | Concept | `stock` reserves, `orders-api` built-by | `orders-api`, `storefront` |
| `stock` | Concept | `warehouse` counted-in | `catalog-api` |
| `past-order` | Concept | `cart` refills | `orders-api` |
| `payment-provider` | ExternalSystem | `orders-api` charges-for | `orders-api`, `payments-worker` |
| `warehouse` | ExternalSystem | | |
| `todays-prices` | Decision | `past-order` about, `storefront` shown-in | `storefront`, `orders-api` |
| `cart-api-first` | Lesson | `todays-prices` learned-from | `storefront` |
| `gdpr` | Regulation | `customer` protects | `orders-api` |

By the code's own rule `storefront` gets 5 of the nine, `catalog-api` 2, `orders-api` 7, `payments-worker` 1. `knows-map` leaves out two links between notes and
parts that say the same as a dashed line, and `past-order` to `cart`; it stays readable that way.

**One exception.** `orders-cli`, a small command for the shop's staff, is what a reader builds by hand. It is in the samples, the tests
and the one real run on record. It appears only on *Build an app by hand* and in that true story.

**The story is made up,** and so are its notes, its review and its code. Each page that shows them says so once. A real webshop, built once by a person on a cluster, would give
true notes, a true review and a true diff. That is a wish for the owner, not a step of this plan: no agent runs a cluster.

## The pictures that may come back

Drawings show the real things: apps, parts, issues, agents, clusters. **No metaphors** in a drawing. Three pictures recur, always in the
same arrangement:

1. **The loop** (`the-loop`): home page, README and *What is thopus*.
2. **The map** (`knows-map`): parts and notes.
3. **One change** (`one-change`): agent, checks, reviewer, you, merge. *You* says "waits for you".

**Colours are the kit's roles** and mean the same everywhere: blue is a person, orange an agent and what it reads, purple the operator and what it acts on, green the Git
host or *this one counts*, red a wall, grey a place or *not now*. A thing keeps its colour from one drawing to the next.

**Say app and part,** as the UI does, and name `Problem` and `Unit` once on a page, in code. Never the prefix that names have in our code.

---

# 4. The voice

**Who speaks:** someone who knows thopus well, to one busy person. **To whom:** *you*.

- Start with what the thing is, in one sentence. Then show it.
- Put what surprises early: *an agent can't merge*; *by default no merge waits for you*.
- Short sentences, one thought each. Contractions are fine.
- Draw it, then add only what the drawing can't say.
- A limit is one plain sentence beside the thing it limits. How far a feature is tested is a badge.
- Say what we don't know.
- Out: "robust", "seamless", "simply", "this page explains", sayings, jokes, apologies, our file names.

| Before | After |
| --- | --- |
| "An Agent is a worker that you can name: an agent program such as Claude Code, a model, a sandbox image, and limits on its time and its tries. thopus brings five." | "Each part has its own crew: an implementer writes the change, and a reviewer judges it." |
| "They get three goes at an issue. Then they stop and come to you." | "After three failed tries, thopus stops and asks for you." |

**The pages to copy** are part 1's, as they stand in `docs/concepts/`. Their drawings are in `docs/drawings/`, each with its source. Ideas for the
others stand in [docs-visual-ideas.md](docs-visual-ideas.md#drawings-to-start-from).

---

# 5. Configuration by example

## What a recipe looks like

A recipe has these things in this order, with at most 80 words beside the code:

1. **The goal** is the heading, in words that people search for: *Require your approval*.
2. **The lines that change,** and no others, in a small patch file.
3. **The command** that applies them: `kubectl patch … --type merge --patch-file …`. A second whole file would undo the first: it drops what it doesn't
   name. A patch replaces a whole list, so say that where a list is patched. `idea` can't change, so a whole Problem with other words is refused.
4. **The result**: what you then see.
5. **What overrules it**: one sentence.

An object that is new is a whole file with `kubectl apply -f`. Here is one recipe:

````markdown
## Require your approval

By default no merge waits for you. This rule makes every change of `orders-api` wait:

```yaml {filename="approval.yaml"}
spec:
  approval:
    - require: Person
```

```sh
kubectl patch crew orders-api -n webshop --type merge --patch-file approval.yaml
```

Now a change that passed its checks and its reviewer waits for your yes on the pull request. Give it [with an account of your
own](#make-yourself-an-account-in-gitea): the yes of `c4admin` doesn't count.

**What overrules it:** nothing makes it looser. An agent's change to a protected file, and an update of the rules, still merge without you.
````

## The page "Configuration"

1. **What settings are:** fields of the objects that thopus reads, and how to change one.
2. **Three examples:** *Use fewer repositories* (32), *Send hard issues to a stronger model* (6), *Require your approval* (1), each a patch.
3. **When a change takes effect:** a table. Set once, follows by pull request, at any time.
4. **Settings the app controls:** the app writes `parallel` and `releaseCadence` back on the crews it planned.
5. **All settings:** one table: *Setting*, *Where you set it*, *If two disagree*, *Guide*. About ten rows.

Who wins, for the builder. Each question has its own order, and there is no general rule: never write that the closest one wins. Open the code again before writing.

| Question | The first that answers wins | In the code |
| --- | --- | --- |
| One repository or many? | app, project, `monorepo` | `internal/model/preferences.go:79` |
| Whose taste does the planner follow? | the app's list, or else the project's. Replaced, never added up | `internal/model/preferences.go:90` |
| Which licence? | part, project, none | `internal/scaffold/license.go:48` |
| How many issues at once? | app, the number a prompt asked for, 3 | `internal/controller/problem_parallel.go:35` |
| Who writes, reviews or tries this issue? | the first route whose label it has and that names that role, or else the Crew | `internal/model/crew.go:205` |
| On which machines? | the Agent, field by field, or else the chart | `internal/controller/sandbox_placement.go:64` |
| What may merge? | per file the first rule that matches; then the strictest of all files | `internal/model/approval.go:160` |

## The recipes

The YAML of each stands in [docs-visual-recipes.md](docs-visual-recipes.md), under the same number. The names below are for finding them there. On the page a
recipe has a plain heading.

| # | What someone wants | Set on | Page | Part |
| --: | --- | --- | --- | --: |
| 1 | "No feature merges without me" | Crew | Approvals; Configuration | 6, 1 |
| 2 | "Only ask me about what is risky" | Crew | Approvals | 6 |
| 3 | "Show me the plan before it writes code" | Crew and a label | Approvals | 6 |
| 4 | "Stop. Everything. Now." | Problem | Approvals | 6 |
| 5 | "A strong model for review, a cheaper one for code" | chart, or an Agent of your own | Models | 6 |
| 6 | "The hard ones go to the best model" | Crew, Agent, label | Models; Configuration | 6, 1 |
| 7 | "Our code may not leave our cluster" | chart, Agent | Models | 6 |
| 8 | "Use OpenAI" (experimental) | Agent | Models | 6 |
| 9 | "Don't trust the tests. Start it and try it" | Crew | Models | 6 |
| 10 | "Stop at 20 dollars" | Crew | Cost | 6 |
| 11 | "Tell me when a day costs 50 dollars" | chart | Cost | 6 |
| 12 | "Go faster" or "go easy on my laptop" | Problem, chart | Cost | 6 |
| 13 | "Run the long tests only before a release" | Unit | Cost | 6 |
| 14 | "Follow our coding rules" | Standard | Your coding rules | 6 |
| 15 | "I like TypeScript, and few dependencies" | Project | Your coding rules | 6 |
| 16 | "It should know what a refund is" | Domain, or a prompt | Your coding rules | 6 |
| 17 | "Everything is MIT" | Project | Your coding rules | 6 |
| 18 | "Ship every Friday at six" | Problem | Schedules | 6 |
| 19 | "This one now" | a label | Schedules | 6 |
| 20 | "Update the dependencies every Monday" | Crew | Schedules | 6 |
| 21 | "Give the agents a browser" | a label | Test environments | 6 |
| 22 | "Give the agents a database" | TestEnvironment, label | Test environments | 6 |
| 23 | "Which model is really better, for our code?" | Benchmark | Measure your crew | 6 |
| 24 | "My own Claude Code takes this one" | Agent | Your own Claude Code | 6 |
| 25 | "Start new apps our way" | Framework and Bundle | Write a template | 6 |
| 26 | "Let me approve in Slack" | Chat | Slack and Matrix | 7 |
| 27 | "Let our users ask in Linear" | Problem | Requests | 7 |
| 28 | "Staging first, and production only when I say so" | DeployTarget, Unit | Release and deploy an app | 7 |
| 29 | "Work inside, show the world the releases" | Problem | Release and deploy an app | 7 |
| 30 | "Deploy to AWS" | DeployTarget, Unit | Deploy to AWS | 7 |
| 31 | "When production breaks, file the bug yourself" | AlertSource | Alerts | 7 |
| 32 | "One repository for everything" | Project or Problem | Configuration; Start small, then grow | 1, 4 |
| 33 | "Fix your own failures, but ask me first" | Problem | Change a running app | 5 |
| 34 | "Sort the inbox for me" | Crew | Write a good issue | 5 |
| 35 | "I'll pick the stack myself" | Unit | Build an app by hand | 5 |
| 36 | "Work on the repository I already have" | Unit | Bring your own repository | 5 |
| 37 | "Use GitHub instead of the built-in Gitea" | GitProvider and Problem | GitHub or GitLab | 7 |
| 38 | "Only on the machines I give it" | chart, Agent | Production install | 8 |
| 39 | "Tell me when the work gets worse" | Scorer | Measure your crew | 6 |

**What can't be set** stands where people look for it: no daily stop for a project (cost), no approval rule or budget for a whole app (approvals), no Slack channel per app (chat), no other Git host for a part that
exists (GitHub or GitLab), no order of issues but dependencies, `priority/urgent` and the release that is due first (labels).

---

# 6. The parts

Nine issues. The menu comes first and whole, so the last seven parts never meet in it. The model fits the work: the strongest where a wrong word is a wrong promise or
a new idea has to be found, a cheaper one where the facts lie ready and have to be set down exactly.

| Part | What | Model | Waits for |
| --: | --- | --- | --- |
| 1 | **The showcase:** home page, README, menu, *What is thopus*, *The ontology*, *How agents are guided*, *Configuration* | Opus, high effort: it sets the voice and the pictures for all others | #703 to start, part 2 to finish |
| 2 | **The ground:** pointers and planned pages, the checks, two additions to the kit, missing logos, one shop in the UI's pictures | Opus: the site's Go code, the kit and their tests | #703 |
| 3 | How a change gets built, Who does the work, What an agent can't do | Opus: trust | the owner's yes to part 1 |
| 4 | Why Kubernetes, Start small, then grow, Your repositories, From merge to production | Opus: ideas that aren't on any page today | the same |
| 5 | First steps, and working with it: seven pages | Sonnet, high effort | the same |
| 6 | Configure: nine pages, 26 recipes | Opus: approvals and cost are promises too | the same |
| 7 | Connect and ship: seven pages, seven recipes | Sonnet, high effort | the same |
| 8 | Run it: ten pages | Sonnet, high effort: tests and the chart hold on to their headings | the same |
| 9 | Reference, Help, and the last sweep | Sonnet | the same; its last step waits for 3 to 8 |

Every part gets two judges who didn't write it: Opus opens the facts in the code, and a small model (Haiku) sees only the drawings and says what they mean.

```text
#703 drawing kit  ->  2 the ground  ->  1 the showcase  ->  the owner says yes  ->  3 4 5 6 7 8 9 together  ->  9's last step
```

Part 1 can start its drawings and words while part 2 is being built. It can't finish before part 2 is merged, because the menu names pages
that don't exist yet.

## Who owns which file

Pointers are the old files of the table in section 1. *Drawings* are names in `docs/drawings/`, each with the files the kit makes of it.

| Part | Pages | Drawings | Other files |
| --: | --- | --- | --- |
| 1 | `docs/concepts/`: `how-thopus-understands.md`, `how-agents-are-guided.md`, `configure-it.md`, `what-is-thopus.md`; pointer `docs/comparison.md` | `the-loop`, `shelf`, `sentence-to-map`, `knows-map`, `knows-slice`, `knows-book`, `one-sentence`, `who-wins`, `strictest-wins`, `one-change`; takes out `thopus-loop` | `README.md`, `docs/site/nav/`, `docs/site/landing.yaml`, `docs/site/layouts/docs/home.html`, `docs/site/internal/site/landing.go`, `docs/dev/writing.md`; the line of `docs/design.md` that shows `thopus-loop` |
| 2 | none | none | the rest of `docs/site/`, `browser/draw/` included once #703 is merged; `docs/dev/drawings.md`; `ui/src/demo/`, the UI's tests that name the demo's shop, `ui/scripts/docs-shots.mjs`; `docs/guides/images/` |
| 3 | `docs/concepts/`: `change.md`, `crews.md`, `fence.md`; pointers `docs/guides/crew.md`, `docs/concepts/risks.md` | `change-rounds` (takes out `task-rounds`), `made-up-shots`, `honest-endings`, `one-main`, `crew-roles`, `into-one-list`, `the-sandbox`, `exam-split`, `goal-not-order` | none |
| 4 | `docs/concepts/`: `model.md`, `scaffolding.md`, `releases.md`, `where-it-runs.md` | `one-cluster`, `one-door`, `plan-checked`, `one-or-many`, `layers`, `to-production` | `docs/images/where-it-runs.*` (taken out) |
| 5 | `docs/getting-started/`: `quickstart.md`, `problems.md`, `steer.md`, `first-app.md`; `docs/guides/`: `ui.md`, `write-issues.md`; `docs/adopt.md`; pointers `docs/getting-started/ai-agent.md`, `docs/guides/autopilot.md`, `docs/guides/recipe-first-month.md`, `docs/getting-started/webshop.md` | `on-your-laptop`, `three-sentences`, `three-people`, `one-checklist`, `failed-issue`, `your-house`, `by-hand` | none |
| 6 | `docs/getting-started/`: `approvals.md`, `schedules.md`; `docs/guides/`: `models.md`, `better-results.md`, `test-environments.md`, `benchmarks.md`; `docs/operate/cost.md`, `docs/external-agents.md`, `docs/template-authoring.md`; pointers `docs/getting-started/agents.md`, `docs/getting-started/checks.md` | `how-needed`, `one-change-risky`, `one-change-spec`, `one-change-paused`, `model-road`, `routes`, `brake-limit-light`, `where-to-say-it`, `week`, `on-loan`, `gets-better`, `no-winner`, `outside-agent`, `your-layer` | none |
| 7 | `docs/concepts/sockets.md`, `docs/github.md`, `docs/alerts.md`; `docs/guides/`: `matrix.md`, `aws.md`; `docs/getting-started/`: `requests.md`, `deploys.md`; pointers `docs/guides/gitlab.md`, `docs/guides/git-hosts.md`, `docs/requests-linear.md`, `docs/requests-jira.md`, `docs/chat-slack.md`, `docs/getting-started/releases.md`, `docs/guides/publish-releases.md`, `docs/guides/recipe-alert-to-fix.md` | `sockets`, `git-host-keys`, `there-and-back`, `approve-in-slack`, `four-places`, `into-aws`, `alert-ring` | none |
| 8 | `docs/install/`: `requirements.md`, `upgrade.md`, `uninstall.md`; `docs/getting-started.md`; `docs/getting-started/`: `dedicated.md`, `operations.md`; `docs/operate/`: `access.md`, `gitea.md`, `backup.md`; `docs/monitoring.md`; pointers `docs/install/credentials.md`, `docs/install/verify.md`, `docs/reference/compatibility.md`, `docs/operate/node-loss.md` | `one-trust`, `install-steps`, `for-good`, `which-way-back`, `node-dark`, `one-name`, `backup-road` | none |
| 9 | `docs/reference/`: `status.md`, `conditions.md`, `labels.md`; `docs/templates.md`, `docs/concepts/glossary.md`, `docs/getting-started/troubleshooting.md`, `docs/getting-started/agent-setup.md`, `docs/help/support.md`, `ROADMAP.md`; pointer `docs/help/faq.md` | `issue-life` | in its last step, when the others are merged: the setting that turns warnings into failures, `docs/site/internal/shape/`, what is left of Mermaid in `docs/site/`, unused files in `docs/images/`, `docs/screenshots/` evidence, this plan, the links of `docs/concepts/configure-it.md` to the recipes |

**So that the parts don't block each other.** Pages of one part link to pages of another, and a page that turns into a pointer or loses a heading breaks those links. By one count
53 links go to a page that another part turns into a pointer, and 190 more name a heading in another part's page. So until part 9's last step:

- a link to a pointer, and a heading that is gone from an existing page, are **warnings** of the check, not failures. A file that doesn't exist still fails;
- a part may change the *target* of a link in another part's page, and nothing else there;
- the last step mends what is left, and turns both into failures.

**The one shared file** is `docs/README.md`, which `go run . index` writes. Whoever merges second runs it again. Nobody resolves it by hand.

**A drawing of another part** may be shown, not changed. In the second wave that is only part 1's.

---

# 7. How it is judged

A reviewer opens each page on a wide screen, on a phone and in the dark, and answers with numbers. One *no* sends it back.

**Every drawing** has the clean look that the kit gives it: even thin lines, the site's font, neutral boxes, and a role's colour only on the edge, the icon and the number. It was hand-drawn at first. The owner asked for what a reader knows from the docs of established products, and a sketch looks like an idea, not like something that runs. A filled box is what the drawing is about.

1. Ten seconds: someone who hasn't read the page says what it means. Ask one agent that sees only the picture, and compare its sentence with the alt text.
2. **Cover the words.** The arrangement alone still says something: it narrows, it splits, it goes back, one thing is lit. Boxes in a row with a sentence in each fail.
3. At most **9** boxes, all connected, **110** words (aim for 60), **5** colours, **1** idea.
4. **0** bare names and **0** bare logos in a drawing: every product has its logo, and every logo its name. In text, headings, tables, lists and menus there are **0** logos; a card about one product has one.
5. Every box is a real thing of thopus from the cast, or a file, a person, a place. **0** metaphors.
6. On a phone, it fits one screen, nothing needs sideways scrolling, and no arrow crosses another box.
7. **0** things that aren't true, or that the page corrects afterwards.

**Every page**

8. Words at or under its limit in section 1. At most **2** paragraphs and **80** words between two things to look at.
9. On an explanation, the first drawing starts within **60** words.
10. At least **1** real thing: YAML, output, a pull request or a screen. Made-up text is called made up, once.
11. The first paragraph and the first drawing fail if they still make sense with another product's name in them.
12. **0** other factories named.
13. **1** question. Say it in one sentence, and the first screen has to answer it.
14. **5** facts, picked at random, opened in the code: 5 of 5 hold. All the facts marked *Today* or *Careful* in section 2 are right, and each row of *What must survive the cut* has its place.
15. A badge wherever a feature was tested against a stand-in or a fake only. Approval rules, adoption and the autopilot are among them.
16. Only the names of section 3, and no names of our Go files.
17. Read aloud by someone else: **0** sentences they stumble on. And the eleven rules at the top hold.

**The site**

18. At most **51** pages and **36,000** words by the same count. **0** Mermaid, **0** old addresses that lead nowhere.
19. `go run . check` in `docs/site` and `make check` pass.
20. The owner opens three pages of their own choice. They decide, not the list.

---

# 8. What the work found that isn't about words

These are for issues of their own. No page may promise them away.

- **Staging and production through one Argo CD.** From reading the code, the name of the Application doesn't have the target in it (`internal/model/deploy_argocd.go:64`), so two targets on one Argo CD
  would share one. Not tried. Until someone has, the pages use two AWS accounts.
- **A part that the planner adds later starts without your approval rules and without a budget.** The app has no field for them. The pages say so in three places. A field on the
  app would be better than three warnings.
- **An agent designer** can be named on an app, and nothing in the operator uses it. The pages don't mention it.
- **`docs/design.md`** is behind on GitLab deploys and on Linear and Jira. It's the spec, so correcting it isn't a docs clean-up.

# 9. Choices, and why

- **51 pages and not 48.** *Uninstall* stays apart from *Upgrade*: people look for it by name, and a wrong scroll there deletes data. *The built-in Gitea* stays: building images on it is a job of its own, and *Day to day* would become a drawer for everything.
  *Build an app by hand* stays: three files and a first pull request don't fit in a recipe of 80 words, and the release check follows it.
- **About 34,250 words and not 30,000.** 8,950 of them are look-up pages. The rest keeps the limits and warnings of *What must survive the cut*. What a reader reads to understand, *How it works*, is 4,700.
- **The risks are in the drawing and in seven lines.** Someone may have to act on them, and a drawing can't be searched or read aloud.
- **`payments-worker`'s one note is a caption,** not a second frame. The map already shows its one dashed line, and two big maps in a row say one thing twice.
- **`knows-book` compares two voices, not three.** Nothing in thopus ranks a note against a Domain, so the drawing doesn't either. The clash is real: `templates/webshop-domain/payments.md` takes the money when the order ships.
- **No page called *Who decides what*.** The dial opens *Approvals*, so the rule is told once.

# 10. How we know it's done

The counts of section 7 are in the pull request of part 9's last step, with pictures of the home page and the nine pages of *How it works*, before and after, in
`docs/screenshots/`. The reader who said it was soulless reads it again.

# 11. What was built, and what differs

Built in ten parts (epic #702), finished 2026-12-24. Counted as in section 7, the menu has 51 hand-written pages (71 before) and 33,101
words outside code blocks (83,447 before; the target was about 34,250, the ceiling 36,000).

| The plan said | What was built |
| --- | --- |
| The last step turns all warnings into failures | A link to a guide that moved, or to a heading that is gone, fails. Length stays a warning: a word limit must not cost a condition or a cure |
| A page over its limit gets shorter | Its menu entry has a higher `limit`, with the reason beside it |
| At most 80 words between two things to look at | 35 places have more. Cutting or reshaping them risked dropping what a reader must know |
| Pictures of the pages before and after | [After only](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots): the nine pages of *How it works* weren't there before in this shape |
| Mermaid goes | Gone, with its script. A Mermaid block fails the check |

**Never tried:** nothing on a running cluster, and no real account of GitHub, GitLab, Slack, AWS or a model. The commands and YAML were
checked against the code, the CRDs and the chart. The reader who said it was soulless hasn't read it again.
