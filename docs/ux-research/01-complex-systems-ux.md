# UX for complex, expert, multi-object systems: intent before interface

Research note 01 for the thopus web UI. Written December 2026.

**The question.** How do teams that build complex expert tools make sure they understand the user's story or job *first*, and then build a UI that serves that job, instead of putting every capability on screen as a button? The owner's complaint frames it: "it makes sense, but it feels weird and off: a whole lot of buttons and options ... a lot of UI without intent."

**How to read the evidence.** Every claim links to a source. Claims carry one of these tags:
- **[E] Empirical.** Peer-reviewed studies or measured data.
- **[P] Practitioner framework or opinion.** Respected and widely used, but not proven by controlled study.
- **[D] Product documentation.** It tells you what a product does, not whether that works.
- **[Inference]** marks my own application to thopus.

---

## TL;DR

1. **Write the jobs down before the UI.** Use job stories ("When ___, I want to ___, so I can ___") and a story map whose backbone is the human's journey. Do not use the operator's reconcile loop or the CRD list. [P] ([Adams/Intercom](https://www.intercom.com/blog/accidentally-invented-job-stories/), [Patton](https://jpattonassociates.com/the-new-backlog/))
2. **Don't ship the implementation model.** Cooper separates the *implementation model* (how it is built), the *represented model* (what the UI shows) and the user's *mental model*. Crews, Tasks, Units and pipeline stages belong to the implementation, and the UI should present a simpler model. [P] ([About Face TOC](https://www.scribd.com/presentation/510271082/11-About-Face-3-1), [Arango](https://jarango.com/2021/01/29/three-models/))
3. **Model objects before actions, and earn every CTA.** In OOUX, each CTA on each object gets a row: purpose, who triggers it, where it appears, priority. A button with no row gets deleted. [P] ([Prater, ALA](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/))
4. **Find the top tasks and defocus the rest.** Usually fewer than 10, often fewer than 5. [P] ([McGovern, ALA](https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/))
5. **For a supervisory product, the gulf of evaluation matters more than the gulf of execution.** The person mostly needs to understand the state (Endsley's perception, comprehension and projection), not to issue commands. [E] ([Endsley 1995 summary](https://en.wikipedia.org/wiki/Situation_awareness), [NN/g gulfs](https://www.nngroup.com/articles/two-ux-gulfs-evaluation-execution/))
6. **Approvals are a scarce attention budget.** In practice, Claude Code users accepted 93% of manual permission prompts, and lab studies show habituation to repeated warnings. A gate that is usually rubber-stamped is not oversight. [E] ([Anthropic 2026](https://www.anthropic.com/engineering/claude-code-auto-mode), [Vance et al. 2018](https://misq.umn.edu/pub/skin/frontend/default/misq/pdf/V42I2/14124_RA_VanceJenkins.pdf))
7. **Good automation makes supervision harder.** Bainbridge's ironies and Endsley's "automation conundrum" both make this point. The UI has to keep the human in the loop with narrative status, not raw state. [E] ([Bainbridge 1983](https://en.wikipedia.org/wiki/Ironies_of_Automation), [Endsley 2017](https://read.qxmd.com/read/28146676/from-here-to-autonomy))
8. **The best agent tools converge on one loop: delegate → watch a narrative log → review a diff or preview → approve or steer.** They put little else on screen. Copilot coding agent, Codex cloud, Cursor, Devin and Vercel all follow it. [D] (see section 4)
9. **Check the UI against the stories, not against taste.** Use cognitive walkthroughs per job, 3–5-person task tests with SEQ ratings, and an inventory of every element mapped to a job. [P/E] ([NN/g](https://www.nngroup.com/articles/cognitive-walkthroughs/), [Nielsen](https://www.nngroup.com/articles/why-you-only-need-to-test-with-5-users/))
10. **Calm comes from unequal visual weight, not from fewer features.** Linear's 2026 refresh: "not every element of the interface should carry equal visual weight", and navigation "should recede". [D/P] ([Linear](https://linear.app/now/behind-the-latest-design-refresh))

---

## 1. Methods to capture intent before UI

### 1.1 Jobs-to-be-done and job stories
Intercom's Paul Adams describes how the team replaced personas and user stories with **job stories**: "When [situation], I want to [motivation], so I can [outcome]." They put these in a one-page brief so the team stays anchored on the problem ([Adams 2016](https://www.intercom.com/blog/accidentally-invented-job-stories/)). Adams' critique of the alternatives: "Personas explain who people are and what people do. But they never fully explain why people do something." He argues that user stories describe functionality to build, not what the customer is trying to achieve. [P]

**Why the situation clause matters for thopus [Inference].** The situation decides which screen should appear. "When a spec is waiting for me and I have two minutes on my phone" calls for a different screen than "When a deploy failed overnight."

### 1.2 User story mapping (Jeff Patton)
Patton's map puts the user's big **activities** across the top as the "backbone". The tasks under each activity form the ribs, and the stories hang below them. The top row of stories is the **walking skeleton**: the thinnest system that works end to end. Patton calls a flat backlog "a bag of context-free mulch" because it loses the goals and activities that give each story meaning ([Patton 2008](https://jpattonassociates.com/the-new-backlog/)). [P]

**Where advice conflicts.** Linear's method says "we don't write user stories and think they're an anti-pattern." Linear writes plain-language issues instead, but argues the user research and feature design should already be done before anyone writes tasks ([Linear Method](https://linear.app/method/write-issues-not-user-stories)). These views fit together better than they first appear. Patton's map is for *understanding and slicing* the work. Linear objects to *story-format tickets*. Use the map, and write tickets however you like.

### 1.3 Task analysis and hierarchical task analysis (HTA)
NN/g defines a task as an observable activity with a start and an end. It treats the HTA diagram as the most common form of task analysis: a goal broken into subgoals and operations, with a plan that says in what order ([NN/g](https://www.nngroup.com/articles/task-analysis/)). Annett notes that HTA starts from *goals*, not from a list of activities, and that its aim is to find where performance can fail ([Annett 2003](https://mycourses.aalto.fi/pluginfile.php/1689946/mod_folder/content/0/annett2003%20Hierarchical%20Task%20Analysis.pdf)). [P]

**Use it for thopus [Inference].** Run HTA on the three gates. "Approve spec" breaks down into: understand what will be built → check it matches the Problem → spot risky scope → decide (approve, edit, or reject with a reason). Each subgoal needs information on the screen. Anything the HTA does not need is a candidate for removal.

### 1.4 Goal-directed design and personas (Alan Cooper)
In *About Face*, Cooper distinguishes the **implementation model** (how the software works internally), the **represented model** (what the design presents) and the user's **mental model**. He argues that the represented model should sit close to the mental model and hide internal complexity. Interfaces that mirror the builder's structure "abstract the programmer's model rather than the user's goals" ([About Face 3 chapter outline](https://www.scribd.com/presentation/510271082/11-About-Face-3-1); also [Arango on the three models](https://jarango.com/2021/01/29/three-models/)). Personas are Cooper's tool for keeping goals concrete. [P]

**This is the most important finding for thopus [Inference].** A Kubernetes operator's CRDs (Problem, Crew, Task, Unit, stages) are an implementation model by definition. A UI with one nav item per CRD, one page per object, and one button per controller action looks exactly like "UI without intent." The represented model should follow the owner's journey ("my idea → its plan → its code → it's live") and show Crews and Tasks only on demand.

**Where advice conflicts.** Adams argues personas narrow the perceived audience and are laborious to make ([Adams](https://www.intercom.com/blog/accidentally-invented-job-stories/)). Cooper treats personas as central. With a single-owner product like thopus, use one lightweight persona plus job stories. Rich persona research is not worth the cost here.

### 1.5 Service blueprints
A service blueprint lays out the customer's actions, the **frontstage** actions they can see, and the **backstage** processes, separated by a **line of visibility** ([NN/g definition](https://nngroup.com/articles/service-blueprints-definition/), [NN/g 5 steps](https://www.nngroup.com/articles/5-steps-service-blueprinting/)). [P]

**Use it for thopus [Inference].** Agents planning, implementing, reviewing and reconciling are backstage. The blueprint makes you decide, step by step, what crosses the line of visibility. A useful default: only outcomes, decisions the human must make, and exceptions cross it. The 10-stage rail is a backstage artifact shown frontstage.

### 1.6 Object-Oriented UX (OOUX, Sophia Prater)
OOUX defines the system's **objects** (nouns) and their relationships before any flows (verbs). Prater: designing actions before objects leaves the product a "fuzzy reflection" of the user's mental model ([Prater, ALA 2016](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/)). Her current framework is ORCA: objects, relationships, CTAs and attributes ([InfoQ interview](https://www.infoq.com/podcasts/object-oriented-ux-sophia-prater/), [LogRocket overview](https://blog.logrocket.com/ux-design/object-oriented-ux-ooux/)). [P]

The most useful OOUX artifact for "too many buttons" is the **high-fidelity CTA inventory**. It is a spreadsheet with one row per CTA, recording the CTA's *purpose, who triggers it, where it appears, interaction complexity, priority, and open questions*. CTAs also depend on role and object *state*: a chef can edit their own recipe but only favorite someone else's ([Prater 2016](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/)).

**Caution [Inference].** OOUX is only as good as the objects you pick. If the object map copies the CRDs, OOUX will faithfully reproduce the implementation model. List the objects the owner talks about first ("my app", "the plan", "the change", "the release"), and then map them to CRDs.

### 1.7 Top tasks (Gerry McGovern)
"Focus on what really matters (the top tasks) and defocus on what matters less (the tiny tasks)." McGovern recommends "removing (or at least deemphasizing) a whole plethora of tiny tasks" ([McGovern 2015](https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/)). There are usually fewer than 10 top tasks. The full method uses a large vote survey and then tracks completion rate and time ([Smashing 2022](https://smashingmagazine.com/2022/05/top-tasks-focus-what-matters-must-defocus-what-doesnt/)). [P]

**Adapting it to thopus.** One owner cannot fill a survey. A lighter startup adaptation exists ([UXmatters 2023](https://uxmatters.com/mt/archives/2023/02/adapting-top-tasks-for-startups.php)): rank 30–50 candidate tasks with the owner, then check the ranking against logs of what is actually clicked.

### 1.8 Government service design
The GOV.UK Service Standard starts with "Understand users and their needs" and then "Solve a whole problem for users" ([Point 1](https://www.gov.uk/service-manual/service-standard/point-1-understand-user-needs), [Point 2](https://www.gov.uk/service-manual/service-standard/point-2-solve-a-whole-problem)). Jared Spool's framing: "Design is the rendering of intent ... The designer imagines an outcome and puts forth activities to make that outcome real" ([Spool 2013](https://articles.centercentre.com/?p=348)). Both make intent the unit of design and treat UI as a consequence of it. [P]

---

## 2. Patterns for complex and expert tools

### 2.1 Progressive disclosure, staged disclosure, and their limits
Progressive disclosure "defers advanced or rarely used features to a secondary screen." Two things must be right: "the right split between initial and secondary features," and it "must be obvious how users progress" to the secondary level. Staged disclosure (wizards) "is problematic when the steps are interdependent and users must alternate between them" ([Nielsen 2006](https://www.nngroup.com/articles/progressive-disclosure/)). Early support came from Carroll's training-wheels studies ([NN/g](https://www.nngroup.com/articles/training-wheels-user-interface/)). [P, with some E]

**Where advice conflicts: experts and density.** Bloomberg's Terminal team says it "conceals complexity" across thousands of functions without removing it, and that even moving a button disrupts expert workflows ([Bloomberg](https://www.bloomberg.com/company/stories/how-bloomberg-terminal-ux-designers-conceal-complexity)). Critics note that experts take pride in dense interfaces ([UX Magazine](https://uxmag.com/articles/the-impossible-bloomberg-makeover)). The resolution in NN/g's complex-app guidance is "**reduce clutter without reducing capability**": hide options until they are relevant to the current task. Expert speed comes from shortcuts and a command palette, not from more buttons ([Kaplan, NN/g 2020](https://www.nngroup.com/articles/complex-application-design/)). Linear is a good example. Its UI stays sparse, and power lives in the command menu and keyboard.

### 2.2 NN/g's guidance for complex applications
Kate Kaplan's 8 guidelines ([NN/g 2020](https://www.nngroup.com/articles/complex-application-design/)) are: promote learning by doing; help users adopt more efficient methods; provide flexible pathways; help users track actions and thought processes; coordinate between tools; **reduce clutter without reducing capability**; **ease transitions between primary and secondary information** (for example, a hover or side panel instead of navigating away); and **make important information visually salient**, noting that *removing* elements works as well as adding emphasis. Her companion framework names five layers of complexity: integrative, information, intention, environmental and institutional ([NN/g](https://www.nngroup.com/articles/complex-application-design-framework/)). [P]

### 2.3 Overview first, then zoom and filter, then details on demand
Shneiderman's mantra: "Overview first, zoom and filter, then details-on-demand." His full task list adds *relate, history, extract* ([Shneiderman 1996](https://www.cs.umd.edu/users/ben/papers/Shneiderman1997next.pdf); [summary](https://data.europa.eu/apps/data-visualisation-guide/the-information-seeking-mantra)). [P, widely used]

**Use it for thopus [Inference].** The thopus drawer is the right "details on demand" tool. The open question is whether Overview, Loop, Work and Factory are four different overviews of the same thing. If so, the owner has to work out which one answers "how are my things going?"

### 2.4 Information scent
Information scent is "the user's imperfect estimate of the value that the source will deliver," based on its label or cue. Users keep going while the scent gets stronger and give up when it fades ([NN/g](https://nngroup.com/articles/information-scent/); theory from [Pirolli & Card 1999](https://en.wikipedia.com/wiki/Information_scent)). [E/P] Implementation-model labels ("Crews", "Units", "Loop") carry little scent for a newcomer's goal ("is my app live?").

### 2.5 The gulfs of execution and evaluation
Norman's gulfs ([NN/g](https://www.nngroup.com/articles/two-ux-gulfs-evaluation-execution/)) are **evaluation**, understanding the state of the system, and **execution**, taking action toward a goal. Successful execution usually depends on correct evaluation. [P]

**For thopus [Inference].** In a factory where agents do the work, the human mostly *evaluates*. Buttons serve execution. A screen full of buttons spends effort on the smaller gulf.

### 2.6 Dashboards and management by exception
Stephen Few defines a dashboard as a single-screen display of the most important information needed for a job, monitored at a glance, made mostly of summaries and **exceptions**. He explicitly separates dashboards from analysis screens ([UXmatters review](https://www.uxmatters.com/mt/archives/2007/04/book-review-information-dashboard-design.php), [Few, "Dashboard Confusion"](https://www.informationweek.com/government/dashboard-confusion-2), [Few 2007 revisited](https://tableau.com/sites/default/files/2023-01/DashboardsConspiracy_final.pdf)). [P] Some argue the single-screen rule is dated for today's devices ([Speckyboy](https://speckyboy.com/designing-information-dashboards/)).

### 2.7 Situation awareness when monitoring automation
Endsley's three levels are **perception** (what is happening), **comprehension** (what it means for my goals) and **projection** (what will happen next). Each level builds on the one below ([overview](https://en.wikipedia.org/wiki/Situation_awareness); [Endsley's SAGAT](https://www.academia.edu/11079686/SAGAT_chapter)). [E, though the model has critics ([review](https://journals.sagepub.com/doi/10.1177/1555343415572631))]

**For thopus [Inference].** A status screen that lists 10 stages with green and grey dots gives level-1 data only. Level 2 is a sentence like "Spec for *Recipe app* is waiting on you; build is blocked until you decide." Level 3 is "If approved now, first deploy ≈ 40 min."

### 2.8 Human supervision of automation and AI agents
- **Types and levels of automation.** Automation applies to four stages: information acquisition, analysis, decision, and action. Each stage can sit at a different level, and automation "changes human activity and can impose new coordination demands" ([Parasuraman, Sheridan & Wickens 2000](https://dblp.uni-trier.de/rec/journals/tsmc/ParasuramanSW00.html); [summary](https://bibbase.org/network/publication/parasuraman-sheridan-wickens-amodelfortypesandlevelsofhumaninteractionwithautomation-2000)). [E/P] **For thopus [Inference]:** each gate should state which stage the human owns. A spec gate is a *decision* stage. A deploy gate is an *action* stage.
- **Ironies of automation.** When most of the work is automated, humans are left with the hardest, rarest tasks and less practice for them ([Bainbridge 1983](https://en.wikipedia.org/wiki/Ironies_of_Automation); [PDF](https://gwern.net/doc/sociology/technology/1983-bainbridge.pdf)). [E/P]
- **The automation conundrum.** "As more autonomy is added ... and its reliability and robustness increase, the lower the situation awareness of human operators and the less likely that they will be able to take over manual control when needed" ([Endsley 2017](https://read.qxmd.com/read/28146676/from-here-to-autonomy)). [E]
- **Trust calibration.** Inappropriate reliance takes two forms: *misuse* (over-reliance) and *disuse* (rejecting capable automation). The design aim is trust that matches the automation's real capability, which people judge by its performance, process and purpose ([Lee & See 2004](https://pubmed.ncbi.nlm.nih.gov/15151155/)). [E/P]
- **Guidelines for human-AI interaction.** Amershi et al. (Microsoft, CHI 2019) give 18 guidelines, validated with 49 practitioners against 20 products ([paper page](https://www.microsoft.com/en-us/research/publication/guidelines-for-human-ai-interaction/)). [E] The most relevant here: G1 make clear what the system can do; G2 make clear how well it can do it; G9 support efficient correction; G11 make clear why the system did what it did; G16 convey the consequences of user actions; G17 provide global controls; G18 notify users about changes.
- **Practitioner patterns for agents.** Yocco proposes Intent Preview (a plan before action), an Autonomy Dial, Explainable Rationale, a Confidence Signal, Action Audit & Undo, and an Escalation Pathway ([Smashing 2026](https://smashingmagazine.com/2026/02/designing-agentic-ai-practical-ux-patterns/)). [P, untested]

### 2.9 Alert fatigue and the economics of approvals
- **Google SRE.** "Every page should be actionable." "Every page response should require intelligence." "I can only react with a sense of urgency a few times a day before I become fatigued." Pages "should be about a novel problem" ([SRE book ch. 6](https://sre.google/sre-book/monitoring-distributed-systems/)). [P, from long operational experience]
- **PagerDuty.** If the on-call person cannot act right now, the alert should be removed, or moved into a summary. Related alerts should be grouped ([PagerDuty](https://www.pagerduty.com/resources/learn/alert-fatigue/)). [P]
- **Approval fatigue, measured.** Anthropic reports that in practice "users accept 93%" of manual permission prompts, and that this "leads to approval fatigue, where people stop paying close attention to what they're approving" ([Anthropic, Mar 2026](https://www.anthropic.com/engineering/claude-code-auto-mode)). [E, vendor data]
- **Habituation in the brain.** fMRI and eye-tracking studies show attention to repeated warnings drops quickly. Warnings whose appearance varies ("polymorphic" warnings) held attention better and improved adherence ([Vance, Jenkins, Anderson et al., MISQ 2018](https://misq.umn.edu/pub/skin/frontend/default/misq/pdf/V42I2/14124_RA_VanceJenkins.pdf)). [E]
- **How practitioners decide.** In 18 interviews and a 115-person survey, practitioners set their oversight by the scope and risk of the action, its fit with the task, and time pressure. The authors advise permission systems to "avoid treating repeated approvals as stable preferences" and to tell apart rejecting one action from rejecting a whole approach ([Salerno et al., arXiv 2026](https://arxiv.org/abs/2610.06047)). [E, preprint]

**For thopus [Inference].** "Needs you" is the product's most valuable screen *and* its biggest fatigue risk. Every item in it should pass the SRE test: actionable, requires judgment, novel. The item should hold everything needed to decide (Kaplan's "ease transition between primary and secondary information"). A high-risk item should *look* different from routine ones (the habituation research).

---

## 3. Verifying that the UI supports the story

| Method | What it catches | Cost | Source |
|---|---|---|---|
| **Cognitive walkthrough** | Whether a first-time user can complete a job step by step. At each step ask: will users try to achieve the right result? Will they notice the correct action? Will they connect it with their goal? Will they see progress after acting? | Hours, no users needed | [NN/g](https://www.nngroup.com/articles/cognitive-walkthroughs/), [Wikipedia (Wharton et al. 1994)](https://en.wikipedia.org/wiki/Cognitive_walkthrough) |
| **Task-based usability test, small N** | Real failures on real tasks | 5 users, about 1 day | [Nielsen 2000](https://www.nngroup.com/articles/why-you-only-need-to-test-with-5-users/) |
| **Heuristic evaluation** | Breaches of general usability principles (visibility of status, match with the real world, minimalist design...) | Hours | [Nielsen's 10 heuristics](https://www.nngroup.com/articles/ten-usability-heuristics/); [complex-app variant](https://www.nngroup.com/articles/usability-heuristics-complex-applications/) |
| **Scenario-based design** | Whether the envisioned use stories hold together before building | Hours | [Rosson & Carroll](https://typeset.io/pdf/scenario-based-design-5f7lgm88is.pdf), [book](https://shop.elsevier.com/books/usability-engineering/rosson/978-1-55860-712-5) |
| **CTA and element inventory mapped to jobs** | UI without intent: elements no job needs | Half a day | OOUX CTA inventory ([Prater](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/)), top tasks ([McGovern](https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/)) |
| **SA probe (SAGAT-style)** | Whether the overview gives comprehension, not just data | Minutes per session | [Endsley SAGAT](https://www.academia.edu/11079686/SAGAT_chapter) |
| **Metrics** | Task success, time on task, SEQ (a 7-point ease rating asked after each task), SUS (a standard 10-item usability questionnaire) | Built into tests | [Sauro on SEQ](https://measuringu.com/evolution-of-seq), [NN/g SEQ vs SUS](https://www.nngroup.com/videos/seq-vs-sus/) |

**Caveat on "5 users" [E].** The number applies to *qualitative* testing with similar users, run as repeated small rounds. Faulkner found that randomly drawn sets of 5 participants caught anywhere from 55% to 99% of the problems ([Faulkner 2003](https://doi.org/10.3758/BF03195514)). [NN/g's own clarification](https://www.nngroup.com/articles/5-test-users-qual-quant/) agrees. Run several small rounds rather than relying on one.

**The "what is the user trying to do here" gate [P/Inference].** Spool's view that design is the rendering of *intent* ([Spool](https://articles.centercentre.com/?p=348)) turns into a design-review rule. Every screen in review must name its job story and its single primary action before anyone discusses visuals. Every element must point to a row in the CTA inventory or to a subgoal in the HTA. An element that can't is removed, demoted to the ⌘K palette, or moved to the drawer.

---

## 4. Exemplars: primary loops in adjacent products

| Product | Primary loop | What's on the main surface | Pattern to steal |
|---|---|---|---|
| **GitHub Copilot coding agent** [D] | Assign an issue to Copilot like a person → 👀 reaction → draft PR on a `copilot/` branch → **session log** of reasoning and tool calls → Copilot requests your review → you comment `@copilot` to iterate. Sessions are listed in an agents panel; you can steer mid-run or "Stop session." | The PR you already know: diff, timeline, one log link | **Reuse the review object people already trust (a PR)** instead of inventing one. Steering goes through comments, not buttons. ([docs](https://docs.github.com/en/copilot/using-github-copilot/coding-agent/using-copilot-to-work-on-an-issue), [tracking sessions](https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/track-copilot-sessions)) |
| **OpenAI Codex cloud** [D] | Start a task in a cloud workspace → it keeps running while you're away → "Inspect changed files and check results" → commit or open a PR, or "request follow-up changes" in the same chat | One chat thread per task, plus a diff | **One thread per unit of work.** The review shows changed files and test results together. ([docs](https://learn.chatgpt.com/docs/cloud), [GitHub review](https://developers.openai.com/codex/integrations/github)) |
| **Cursor cloud agents** [D] | Each agent runs on its own VM → opens a PR automatically → attaches **demo artifacts** to the PR → tries to fix CI failures itself | The PR | **Proof attached to the approval.** The reviewer checks the result without checking out the code. ([Cursor docs](https://cursor.com/docs/background-agent)) |
| **Devin** [D] | Interactive planning: for complex tasks Devin waits for approval of its plan, which includes code citations you can inspect → then runs → Devin Review groups PR findings as Bugs, Flags and Security | Plan, then a review tab with "See changes" since the last review | **Approve the plan with its evidence linked.** Show findings by type, not as a flat list. ([planning](https://docs.devin.ai/work-with-devin/interactive-planning.md), [review](https://docs.devin.ai/work-with-devin/devin-review)) |
| **Factory** [D/secondary] | Delegate from Slack, Jira, Linear or Teams → activity log and context panel while it runs → code review becomes the focus at the end | Log during the run, review at the end | **The screen changes with the phase of the work.** ([product](https://factory.ai/product/web), [secondary writeup](https://latent.space/reading/ai-coding-factory/)) |
| **Linear** [D] | Triage inbox: accept, decline, mark duplicate, or snooze, each with one keystroke. Snoozed items come back on new activity | A list and one focused item | **Inbox zero: every item has a short, fixed set of verbs.** A calm UI through unequal visual weight. ([triage](https://linear.app/docs/triage), [inbox](https://linear.app/docs/inbox), [refresh](https://linear.app/now/behind-the-latest-design-refresh)) |
| **Vercel** [D] | Every push creates a preview deployment with comments → promote to production → **instant rollback** | The deployment list and the live preview | **Review the running thing, not a description of it.** Rollback makes approval cheap. ([previews/comments](https://vercel.com/kb/guide/preview-deployments-retail-campaign-review), [promote](https://vercel.com/docs/deployments/promoting-a-deployment), [rollback](https://vercel.com/docs/instant-rollback)) |
| **Argo CD** [D/secondary] | An app's state is shown on **two separate axes**: sync (does it match Git?) and health (is it working?). The resource tree can be filtered by either | App tiles with two badges | **Keep "did it do what I asked" apart from "is it OK."** ([guide](https://oneuptime.com/blog/post/2026-02-26-argocd-view-application-details-ui/markdown), [health docs](https://argo-cd.readthedocs.io/en/stable/operator-manual/health/)) |
| **Temporal Web UI** [D] | One workflow's event history in three zoom levels: **Compact** (grouped), **Timeline** (by time), **Full History** (every event) | The compact view first | **One history, three zoom levels**, which is Shneiderman's mantra applied to time. ([blog](https://temporal.io/blog/the-dark-magic-of-workflow-exploration), [docs](https://docs.temporal.io/web-ui)) |
| **Google SRE / PagerDuty** [P] | Page only when the alert is actionable, urgent and novel. Group the rest or put it in a summary | Very few pages | **Treat human attention as a budget.** ([SRE](https://sre.google/sre-book/monitoring-distributed-systems/), [PagerDuty](https://www.pagerduty.com/resources/learn/alert-fatigue/)) |
| **Backstage** [D] | A catalog modeled as Domain → System → Component/API/Resource, a layer *above* Kubernetes objects | Entity pages arranged around ownership | **Choose user-meaningful groupings over infrastructure ones.** ([system model](https://backstage.io/docs/features/software-catalog/system-model)) |

**Patterns worth stealing [Inference, drawn from the table].**
1. **Inbox zero for gates.** Each item has two or three verbs (approve, request changes, reject or snooze) and keyboard shortcuts.
2. **Review the artifact, then approve.** The diff, preview URL, demo or plan sits inside the approval itself, and the evidence is linked.
3. **Status as narrative.** A one-line, human-readable "what's happening / what's next" for every Problem, with the stage rail available on demand.
4. **A timeline with zoom levels** (compact, timeline, full) instead of separate pages for each object type.
5. **Two-axis status**, like Argo's sync and health: "progress toward goal" kept separate from "something's wrong."
6. **Cheap undo** (rollback) so gates can be lighter.
7. **Steer through conversation, not controls.** Comments or chat on the work object replace bespoke buttons.

---

## 5. A process to run in Figma next week

Five working sessions for the owner and an AI design partner. Each produces an artifact, and each artifact has an acceptance check.

**Day 1: Intent (FigJam).**
- Write 6–10 **job stories** for the owner's real situations, for example "When I have a new app idea on my phone...", "When a spec is waiting...", "When a deploy failed overnight...", "When I want to know if the factory is healthy..." ([Adams](https://www.intercom.com/blog/accidentally-invented-job-stories/)).
- **Rank top tasks.** List 30–50 candidate tasks, have the owner vote, and keep the top 5 ([McGovern](https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/)).
- Build a **story map**. The backbone is the owner's journey: *Capture idea → Shape problem → Approve plan/spec → Follow build → Review change → Approve release → Live & iterate*. Mark the walking skeleton ([Patton](https://jpattonassociates.com/the-new-backlog/)).
- *Accept when:* every job story names a situation and an outcome, and none mentions a CRD, Crew or stage.

**Day 2: Objects and blueprint.**
- Build an **OOUX object map** in user language (idea/Problem, plan/spec, change/PR, release, app/Unit, the factory). Map each to the CRDs underneath, and decide which CRDs are *never* first-class in the UI ([Prater](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/)).
- Draw a **service blueprint** with a line of visibility. Mark what crosses it: outcomes, decisions, exceptions ([NN/g](https://nngroup.com/articles/service-blueprints-definition/)).
- *Accept when:* there are 7 or fewer first-class user objects, and each has a one-sentence definition the owner agrees with.

**Day 3: Audit what exists.**
- Screenshot every current screen. Build the **element and CTA inventory**, one row per button, toggle, tab and panel, with columns *object, job served, frequency, role/state, primary/secondary/remove*.
- Build a **screen-to-job matrix**: screens as rows, job stories as columns. Look for screens that serve no job, or jobs that need three screens.
- *Accept when:* every element has a job or a decision (keep, demote to ⌘K or drawer, or delete), and each screen has **exactly one primary action** or is declared a read-only overview.

**Day 4: Flows and wireframes for the top 3 jobs.**
- For each job: an **HTA** (goal → subgoals → information needed) ([NN/g](https://www.nngroup.com/articles/task-analysis/)), then a flow, then a low-fidelity screen.
- Specify the **gate card**: what is decided, the evidence (diff, preview, plan, test results), the risk, the consequence of each option (HAX G16), and 2–3 verbs.
- Specify the **overview**, answering the three SA levels in this order: what needs me, what's in progress and what it means, what happens next ([Endsley](https://en.wikipedia.org/wiki/Situation_awareness)).
- *Accept when:* each wireframe shows only elements traceable to an HTA subgoal.

**Day 5: Verify.**
- Run a **cognitive walkthrough** of each top job using the four questions ([NN/g](https://www.nngroup.com/articles/cognitive-walkthroughs/)).
- Run a **5-minute heuristic pass** against Nielsen's 10 heuristics.
- Run a **clickable-prototype test** with 3–5 people. Include at least one person who is not the owner, since the owner knows the implementation model too well. Ask an SEQ after each task, and one SA probe: hide the screen and ask "what needs you right now, and what happens next?"
- *Accept when:* each top task reaches ≥4 of 5 success with median SEQ ≥5.5, and SA-probe answers are correct for ≥4 of 5 people. These thresholds are suggestions [Inference]; Sauro reports an average SEQ of roughly 5.5 ([MeasuringU](https://measuringu.com/evolution-of-seq)).

---

## Principles we should adopt for thopus

Each principle is meant to be testable in a design review.

1. **Every screen names its job story and has one primary action** (or is explicitly a read-only overview). *Test:* a reviewer can read both off the frame title. ([Adams](https://www.intercom.com/blog/accidentally-invented-job-stories/), [Spool](https://articles.centercentre.com/?p=348))
2. **Show the owner's model, not the operator's.** First-class navigation uses user objects: idea, plan, change, release, app. Crews, Tasks and stages appear only on demand. *Test:* no top-level nav label is a CRD kind. ([Cooper, About Face](https://www.scribd.com/presentation/510271082/11-About-Face-3-1))
3. **No CTA without an inventory row** (purpose, who, where, state, priority). *Test:* the count of on-screen CTAs equals the count of inventory rows. ([Prater](https://alistapart.com/article/ooux-a-foundation-for-interaction-design/))
4. **Top tasks get the screen; tiny tasks get ⌘K or the drawer.** *Test:* the top-5 tasks each take ≤2 clicks from landing. Everything else is reachable but not visible by default. ([McGovern](https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/), [Nielsen](https://www.nngroup.com/articles/progressive-disclosure/))
5. **A gate is actionable, needs judgment, and carries its own evidence.** A gate that is approved >90% of the time unchanged gets automated or merged. *Test:* track approve-unchanged rate per gate type. ([SRE](https://sre.google/sre-book/monitoring-distributed-systems/), [Anthropic](https://www.anthropic.com/engineering/claude-code-auto-mode))
6. **Review the artifact, then decide.** The diff, preview, plan or tests are inside the approval card, with the consequence of each choice stated. *Test:* approving needs zero navigation. ([HAX G16](https://www.microsoft.com/en-us/research/publication/guidelines-for-human-ai-interaction/), [Vercel](https://vercel.com/docs/deployments/promoting-a-deployment))
7. **Status is a sentence before it is a chart.** Each Problem shows what is happening, what it means, and what happens next. *Test:* the SA probe is passed by 4 of 5 participants. ([Endsley](https://en.wikipedia.org/wiki/Situation_awareness))
8. **Overview, then zoom, then details on demand. Never send people to a new page for secondary information.** *Test:* secondary info opens in the drawer or on hover. ([Shneiderman](https://www.cs.umd.edu/users/ben/papers/Shneiderman1997next.pdf), [Kaplan](https://www.nngroup.com/articles/complex-application-design/))
9. **Keep "progress" and "health" on separate axes,** and show exceptions, not everything. *Test:* a healthy, idle factory renders almost nothing. ([Argo CD](https://oneuptime.com/blog/post/2026-02-26-argocd-view-application-details-ui/markdown), [Few](https://www.uxmatters.com/mt/archives/2007/04/book-review-information-dashboard-design.php))
10. **High-stakes items look different.** Deploy-to-production and anything irreversible break the routine visual pattern. *Test:* the risk level is visible without reading the text. ([Vance et al.](https://misq.umn.edu/pub/skin/frontend/default/misq/pdf/V42I2/14124_RA_VanceJenkins.pdf))
11. **Unequal visual weight.** Navigation and chrome recede and the work object leads. *Test:* a squint test shows one focal area per screen. ([Linear](https://linear.app/now/behind-the-latest-design-refresh))
12. **Verify with stories, every iteration.** Run a cognitive walkthrough per top job and a 3–5-person test with SEQ before merging any UI change. *Test:* the PR links the walkthrough notes. ([NN/g](https://www.nngroup.com/articles/cognitive-walkthroughs/), [Nielsen](https://www.nngroup.com/articles/why-you-only-need-to-test-with-5-users/))

---

## Sources

**Intent and modeling**
- Adams, P. (2016). How we accidentally invented Job Stories. Intercom. https://www.intercom.com/blog/accidentally-invented-job-stories/
- Patton, J. (2008). The New User Story Backlog is a Map. https://jpattonassociates.com/the-new-backlog/
- Linear Method: Write issues not user stories. https://linear.app/method/write-issues-not-user-stories
- NN/g. Task Analysis. https://www.nngroup.com/articles/task-analysis/
- Annett, J. (2003). Hierarchical Task Analysis. https://mycourses.aalto.fi/pluginfile.php/1689946/mod_folder/content/0/annett2003%20Hierarchical%20Task%20Analysis.pdf
- Cooper, Reimann, Cronin. About Face 3, ch. 2 outline. https://www.scribd.com/presentation/510271082/11-About-Face-3-1
- Arango, J. (2021). Three Models. https://jarango.com/2021/01/29/three-models/
- NN/g. Service Blueprints: Definition. https://nngroup.com/articles/service-blueprints-definition/ ; 5 Steps. https://www.nngroup.com/articles/5-steps-service-blueprinting/
- Prater, S. (2016). OOUX: A Foundation for Interaction Design. A List Apart. https://alistapart.com/article/ooux-a-foundation-for-interaction-design/
- InfoQ podcast with Sophia Prater. https://www.infoq.com/podcasts/object-oriented-ux-sophia-prater/
- LogRocket. Object-oriented UX. https://blog.logrocket.com/ux-design/object-oriented-ux-ooux/
- McGovern, G. (2015). What Really Matters: Focusing on Top Tasks. https://alistapart.com/article/what-really-matters-focusing-on-top-tasks/
- McGovern, G. (2022). Top Tasks. Smashing. https://smashingmagazine.com/2022/05/top-tasks-focus-what-matters-must-defocus-what-doesnt/
- UXmatters (2023). Adapting Top Tasks for Startups. https://uxmatters.com/mt/archives/2023/02/adapting-top-tasks-for-startups.php
- GOV.UK Service Standard, points 1–2. https://www.gov.uk/service-manual/service-standard/point-1-understand-user-needs ; https://www.gov.uk/service-manual/service-standard/point-2-solve-a-whole-problem
- Spool, J. (2013). Design is the Rendering of Intent. https://articles.centercentre.com/?p=348

**Patterns**
- Nielsen, J. (2006). Progressive Disclosure. https://www.nngroup.com/articles/progressive-disclosure/
- NN/g. Training Wheels UI. https://www.nngroup.com/articles/training-wheels-user-interface/
- Kaplan, K. (2020). Complex application design guidelines. https://www.nngroup.com/articles/complex-application-design/ ; framework: https://www.nngroup.com/articles/complex-application-design-framework/
- Bloomberg. How Terminal UX designers conceal complexity. https://www.bloomberg.com/company/stories/how-bloomberg-terminal-ux-designers-conceal-complexity
- UX Magazine. The Impossible Bloomberg Makeover. https://uxmag.com/articles/the-impossible-bloomberg-makeover
- Shneiderman, B. (1996). The Eyes Have It. https://www.cs.umd.edu/users/ben/papers/Shneiderman1997next.pdf ; https://data.europa.eu/apps/data-visualisation-guide/the-information-seeking-mantra
- NN/g. Information Scent. https://nngroup.com/articles/information-scent/ ; Information foraging: https://en.wikipedia.com/wiki/Information_scent
- NN/g. Two UX Gulfs. https://www.nngroup.com/articles/two-ux-gulfs-evaluation-execution/
- Few, S. via UXmatters review. https://www.uxmatters.com/mt/archives/2007/04/book-review-information-dashboard-design.php ; Dashboard Confusion: https://www.informationweek.com/government/dashboard-confusion-2 ; Revisited: https://tableau.com/sites/default/files/2023-01/DashboardsConspiracy_final.pdf ; critique: https://speckyboy.com/designing-information-dashboards/
- Situation awareness (Endsley 1995) overview. https://en.wikipedia.org/wiki/Situation_awareness ; SAGAT: https://www.academia.edu/11079686/SAGAT_chapter ; critique review: https://journals.sagepub.com/doi/10.1177/1555343415572631
- Endsley, M. (2017). From Here to Autonomy. https://read.qxmd.com/read/28146676/from-here-to-autonomy
- Parasuraman, Sheridan, Wickens (2000). https://dblp.uni-trier.de/rec/journals/tsmc/ParasuramanSW00.html ; https://bibbase.org/network/publication/parasuraman-sheridan-wickens-amodelfortypesandlevelsofhumaninteractionwithautomation-2000
- Bainbridge, L. (1983). Ironies of Automation. https://en.wikipedia.org/wiki/Ironies_of_Automation ; https://gwern.net/doc/sociology/technology/1983-bainbridge.pdf
- Lee & See (2004). Trust in Automation. https://pubmed.ncbi.nlm.nih.gov/15151155/
- Amershi et al. (2019). Guidelines for Human-AI Interaction. https://www.microsoft.com/en-us/research/publication/guidelines-for-human-ai-interaction/
- Yocco, V. (2026). Designing for Agentic AI. https://smashingmagazine.com/2026/02/designing-agentic-ai-practical-ux-patterns/
- Google SRE Book ch. 6. https://sre.google/sre-book/monitoring-distributed-systems/
- PagerDuty. Alert fatigue. https://www.pagerduty.com/resources/learn/alert-fatigue/
- Anthropic (2026). How we built Claude Code auto mode. https://www.anthropic.com/engineering/claude-code-auto-mode
- Vance, Jenkins, Anderson et al. (2018). Tuning Out Security Warnings. MISQ. https://misq.umn.edu/pub/skin/frontend/default/misq/pdf/V42I2/14124_RA_VanceJenkins.pdf
- Salerno et al. (2026). Let the Agent Do It? arXiv:2610.06047. https://arxiv.org/abs/2610.06047

**Verification**
- NN/g. Cognitive Walkthroughs. https://www.nngroup.com/articles/cognitive-walkthroughs/ ; https://en.wikipedia.org/wiki/Cognitive_walkthrough
- Nielsen (2000). Why You Only Need to Test with 5 Users. https://www.nngroup.com/articles/why-you-only-need-to-test-with-5-users/ ; qual vs quant: https://www.nngroup.com/articles/5-test-users-qual-quant/
- Faulkner, L. (2003). Beyond the five-user assumption. https://doi.org/10.3758/BF03195514
- Nielsen. 10 Usability Heuristics. https://www.nngroup.com/articles/ten-usability-heuristics/ ; complex apps: https://www.nngroup.com/articles/usability-heuristics-complex-applications/
- Rosson & Carroll. Scenario-Based Design. https://typeset.io/pdf/scenario-based-design-5f7lgm88is.pdf ; https://shop.elsevier.com/books/usability-engineering/rosson/978-1-55860-712-5
- Sauro, J. Evolution of the SEQ. https://measuringu.com/evolution-of-seq ; NN/g SEQ vs SUS: https://www.nngroup.com/videos/seq-vs-sus/

**Exemplars**
- GitHub Copilot coding agent. https://docs.github.com/en/copilot/using-github-copilot/coding-agent/using-copilot-to-work-on-an-issue ; sessions: https://docs.github.com/en/copilot/how-tos/use-copilot-agents/coding-agent/track-copilot-sessions
- OpenAI Codex cloud. https://learn.chatgpt.com/docs/cloud ; GitHub review: https://developers.openai.com/codex/integrations/github
- Cursor cloud agents. https://cursor.com/docs/background-agent
- Devin. https://docs.devin.ai/work-with-devin/interactive-planning.md ; https://docs.devin.ai/work-with-devin/devin-review
- Factory. https://factory.ai/product/web ; https://latent.space/reading/ai-coding-factory/
- Linear. Triage: https://linear.app/docs/triage ; Inbox: https://linear.app/docs/inbox ; Design refresh (2026): https://linear.app/now/behind-the-latest-design-refresh ; changelog: https://linear.app/changelog/2026-03-12-ui-refresh
- Vercel. https://vercel.com/docs/deployments/promoting-a-deployment ; https://vercel.com/docs/instant-rollback ; https://vercel.com/kb/guide/preview-deployments-retail-campaign-review
- Argo CD. https://oneuptime.com/blog/post/2026-02-26-argocd-view-application-details-ui/markdown ; https://argo-cd.readthedocs.io/en/stable/operator-manual/health/
- Temporal. https://temporal.io/blog/the-dark-magic-of-workflow-exploration ; https://docs.temporal.io/web-ui
- Backstage system model. https://backstage.io/docs/features/software-catalog/system-model
