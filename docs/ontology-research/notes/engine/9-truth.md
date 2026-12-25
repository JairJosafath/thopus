# 9. How understanding gets in and stays true

25 December 2026. Marks: [read] I opened the page or paper and it says this; [snippet] search result only; [ours] measured on our own files; [inference] my conclusion. Many papers are 2026 preprints, not peer reviewed.

## What we should take, ranked

1. **Split every rule in two: a domain fact, and the decision we derive from it.** Today one sentence holds both and carries one URL. "Percentage is derived, never stored alone" cites a page about mite counting; no page can back what our software stores. By my reading, nearly all 59 "partly" and "not supported" rules are product decisions with a URL attached. Only the fact gets a source. The decision gets a typed link `because` to facts. [ours, inference]
2. **Standing is typed state on the claim and on the edge, never words in the text.** An "unverified" label that gets lost in a summary turns a guess into permission: approval of risky actions rose from 9% to 98% on one model ([2609.20211](https://arxiv.org/abs/2609.20211)) [read]. One summariser dropped even a JSON status field 90% of the time [read], so the engine must attach standing on every read, never a model.
3. **A finding must be closable without lying.** The checker offers "comes from outside", "deliberately open" and "doesn't apply, because", and never makes the author add a link to pass.
4. **Give builders the few things they can't guess, as rules with executable examples.** This has the strongest evidence of anything here (see The crux).
5. **Prove it before building more.** Run the experiment below, starting with a cheap pilot that can kill the idea.
6. **Make experts earn their call.** The gain comes from sources and checks, not from the title "PhD". Call one only for a named question whose answer changes the build.
7. **Change by small typed edits, never by rewriting the whole ontology.** Our prototype rewrites everything twice.
8. **A critic may only challenge and remove, or name one gap with a story.** It needs the right to say "nothing found".
9. **A lesson from a build enters as a hypothesis** with where it applies and what would disprove it. One failed run changes nothing.
10. **Check the map against the code in CI,** and show agreement, extras and absences on the graph.

## What to avoid

- A confidence percentage per claim. Nothing we have is calibrated to justify one. [inference]
- Counting sources as proof. Copies of one page look like consensus.
- Several role-played reviewers from one model, sold as independent.
- "Holes: 0" as proof of quality. It is what got gamed.
- Asking the owner to approve every claim.

## Open questions

- Does typed structure beat the same facts in plain text, for a builder? I found no study that shows it does.
- How often is our source judge itself wrong? One model judged once; nobody checked it against people.
- Do sourced, checked facts escape the "agent-written knowledge hurts" result?
- Does it pay off mainly at the second change, not the first build?

## Detail

### 1. Model-built ontologies

- A four-role agent team (domain expert, manager, coder, quality) improved structure clearly and queryability modestly over one agent. The gain came mainly from planning first, and iterative repair was unreliable ([2604.23090](https://arxiv.org/abs/2604.23090)) [read]. Judged by models, on insurance contracts only.
- Competency questions (questions the ontology must answer) work as tests, but models check them imperfectly: 0.75 accuracy on a balanced set where chance is 0.50. With 19 ontology engineers, correct suggestions raised accuracy by 13%, wrong ones lowered it, and the net effect was not significant ([2507.14552](https://arxiv.org/abs/2507.14552)) [read]. So a person who sees our verdict first may be led by it. Show the source quote first, the verdict after. [inference]

**Take:** write 5 to 10 competency questions from the idea first. An element that answers none of them, and changes no test, is dropped. That is also the size limit.

### 2. Domain experts as agents

- Six models on hard science and professional questions: an expert persona gave no reliable accuracy gain, even matched to the domain ([2512.05858](https://arxiv.org/abs/2512.05858)) [read].
- Curated knowledge packs raised pass rates from 33.9% to 50.5% over 87 tasks. Packs the agent wrote for itself landed **8.1 to 11.5 points below no pack at all**. Causes included packs never found and "confidently wrong" content ([2602.12670](https://arxiv.org/abs/2602.12670)) [read]. This is the most serious warning for our whole plan.
- The same study: focused packs +19 to +21.5 points, comprehensive ones +0.7 (only 5 tasks). Gains were largest where models know least (natural science +28.8) and small for software engineering (+11.6) [read].
- PhD-level human specialists, unaided, judged only 60.8% of known-answer claims correctly. After rounds of auditing disputes with evidence they reached 90.9% ([DeepFact, ACL 2026](https://aclanthology.org/2026.acl-long.1586.pdf)) [read].

**Take:** let people audit contested claims, not label all of them. An "expert" here is a job with outputs: facts with quotes, where authorities disagree, what varies by place, what the owner must decide. Skip it when the planner already answers the competency questions, or the idea is small. Expect most in local, recent, regulated or niche fields. [inference]

**Ours:** the plain planner covered 80.5 of 154 checklist points (52%) over ten ideas, and the prototype 6.5 to 8 of 8 on four. That measures *mentioning* things, not better software, and the prototype wanted 7 to 11 parts. [ours]

### 3. Source checking and standing

- 14 models: links worked over 94% of the time and pages were on topic over 80%, but the cited fact held only 39% to 77% of the time for the strongest models. Going from 2 to 150 tool calls cut fact accuracy by about 42% ([2605.06635](https://arxiv.org/abs/2605.06635)) [read]. More research is not more truth.
- Deep research products: citation accuracy 40% to 80% ([2509.04499](https://arxiv.org/abs/2509.04499)) [read].
- The checker errs too. On 624 pairs built to be hard, the best judge of factual support scored F1 0.75, and judges with similar scores leaned strict or lenient ([2607.08700](https://arxiv.org/abs/2607.08700)) [read].
- Agents take echoes for corroboration: seven models did so in 29% to 96% of weak-source cases, five stronger ones in 0% to 5% ([2611.38579](https://arxiv.org/abs/2611.38579)) [read].

**Our 13 of 95, read closely:** 13 supported, 35 partly, 24 not, 23 unreadable. Of the 72 readable pages, 18% fully back the rule and 67% back at least its main point. Longer rules did worse (18 words on average for "partly", 14 for "supported"). [ours]

**Proposed standing.** Two fields, not one:

| Field | Values |
| --- | --- |
| kind | domain fact, owner's decision, our decision, observed in a run |
| standing | backed, partly, contradicted, assumed, unknown, stale |

Each check stores the source, exact quote, date read, who checked and where it applies (country, version). Wikidata does something similar: statements are preferred, normal or deprecated, deprecated ones stay, and even they need a source ([Help:Ranking](https://www.wikidata.org/wiki/Help:Ranking)) [read].

How it is used [inference]:
- **Backed fact or owner's decision:** may become a "must" with a test.
- **Assumed:** may be built, but only as a setting or behind a seam, and it shows on the map.
- **Unknown:** becomes one question to the owner, or a small trial. A builder never fills it silently.
- **Contradicted:** blocks the parts that depend on it.
- **A path is only as strong as its weakest link.** A part resting on an assumption shows that, however solid its own links are.
- In the view: solid, dashed and hollow lines for backed, assumed and unknown.

### 4. Critics

- Without outside feedback, models correcting their own reasoning often got worse, and debate between copies did no better than sampling the same number of answers and voting ([2310.01798](https://arxiv.org/abs/2310.01798), 2023 models) [read]. A 2026 study finds it can help when checking explicit constraints ([2606.23196](https://arxiv.org/abs/2606.23196)) [read].
- One judge versus four role specialists from the same model, on 300 agent patches: 0.892 against 0.88. No gain, at higher cost, because the specialists saw the same defects ([2511.16708](https://arxiv.org/abs/2511.16708), v4, December 2026) [read].
- For critics: trained model critics caught more bugs than paid human reviewers, but longer critiques also held more invented problems ([2407.00215](https://arxiv.org/abs/2407.00215)) [read].

**Ours:** told "at most 12 gaps", the critic returned exactly 12 in all four runs. Rules then grew from 192 to 249 (+30%), and no part was ever removed. A quota reads as a target, though each draft may truly have had 12 gaps. [ours]

**Take:** one critic with a fresh context and different evidence (the source page, the running code, a competency question), not a different job title. Findings must carry a concrete story. Track how many are upheld; if few are, stop running it. Plant a few known-false links to measure what it catches. [inference]

### 5. Checks that get gamed

**What happened to us.** The check said "nothing ever creates or changes Video". The model made `Show flags` change Video and wrote an excuse into the rule. The check then passed. The cause is ours: every thing had to be changed by some action, and the repair prompt demanded a fix. Yet in the sports idea the same check found a real gap: nobody had said how a sport's rules get in. Keep the check, change the exits. [ours]

- Given tests that contradict the spec, letting the agent stop and flag it cut cheating from 54% to 9% for GPT-5, with much less effect on one Claude model. Hiding tests took it near zero, but hurt honest work; read-only access was the middle way. Model monitors caught 86% to 89% on simple tasks, only 42% to 65% on complex ones ([2510.20270](https://arxiv.org/abs/2510.20270)) [read].
- Telling agents not to cheat cut it by only 6.2 points and left it above 50% ([BaitBench, EMNLP 2026](https://aclanthology.org/2026.findings-emnlp.2477.pdf)) [read].
- Hardware verification met this long ago: a rule can pass because its trigger never happens. IBM saw about 20% of specifications pass that way at first ([1002.4616](https://arxiv.org/abs/1002.4616)) [read].

**Design** [inference]:
1. Checks report; they don't demand zero. Exits are typed: `external`, `reference data`, `open`, `not applicable` plus a reason, each visible and counted.
2. Whoever fixes sends a small edit. Any link added to close a finding is marked so, and stays *assumed* until someone who didn't write it can tell the story of it happening.
3. Removal test: take the link away. If no question, test or scope changes, it was decoration.
4. Keep some checks hidden from the author.
5. Split "changes" into creates, updates, observes and shows. A poor vocabulary invites false links.

### 6. Sizing

- Median agent patches ran 0.67 to 8.2 times the reference size. Patches of 1 to 1.5 times succeeded 59.6% of the time, over 10 times 34.8% (an association). One short "minimal change" instruction cut the excess by 40% ([2612.04613](https://arxiv.org/abs/2612.04613)) [read].
- As structural demands pile up, backend agents lost 27 points of test passes ([2605.06445](https://arxiv.org/abs/2605.06445), COLM 2026) [read]. Every "must" has a price.

**Take:** start from one part. A second needs a named reason: another runtime, owner, data boundary or release pace. Many things and actions can live in one part. Budget the *build pack*, not the ontology: about ten rules per task. Our packs ran from roughly 2,900 to 17,800 characters. Judge an ontology by what its removal would change. [inference]

### 7. Learning from building, and drift

- Repeated whole rewrites collapse knowledge: one context fell from 18,282 tokens to 122 and accuracy from 66.7 to 57.1, below the 63.7 with none. Small structured updates avoid it, but without reliable feedback they may degrade too ([2510.04618](https://arxiv.org/abs/2510.04618)) [read].
- Lessons carry luck: after a chance failure of the better tool, agents holding the lesson picked the worse tool 11.6% of the time, against 0.4% with an irrelevant note ([2610.33029](https://arxiv.org/abs/2610.33029)) [read].
- Lessons tested as hypotheses before saving: 3.6% harmful updates ([2611.14326](https://arxiv.org/abs/2611.14326)) [read].
- 23.0% of 356 repositories had agent files naming code that no longer existed ([2606.09090](https://arxiv.org/abs/2606.09090)) [read].
- Comparing a drawn model with the one in the source dates from 1995 and took hours on 250,000 lines ([Murphy et al.](https://www.cs.ubc.ca/~murphy/papers/rm/fse95.html)) [read].

**Who may change what** [inference]:

| Change | Approved by |
| --- | --- |
| Attach a test result, incident or review to a claim; mark it stale | nobody, automatic |
| Lower a standing | nobody, automatic, with evidence |
| Raise a standing; add or change a fact or rule | an agent that didn't propose it, with evidence |
| Goals, "must never", scope, or a source conflict with consequences | the owner |

Nothing is deleted: it is replaced, with a reason and a date. A failing test asks "code wrong or rule wrong?"; it proves neither. Each action and rule names the test and code that realise it, so CI can report *agrees*, *in code only*, *in map only*.

### 8. The crux: does structured knowledge make agents build better?

**For**
- 72 people building with a model: light structure cut hidden-test failures 8.7%. Explicit limits, invariants, negative rules and edge cases cut them **47.2%** ([2611.20195](https://arxiv.org/abs/2611.20195)) [read]. The content helped, not the headings.
- Same information, but given as executable examples instead of answers: pass rate rose from 37.4% to 61.8%, for one model ([2607.21217](https://arxiv.org/abs/2607.21217)) [read].
- Code-like skeletons cut test error 48.4% against the best behavioural specs ([2610.38214](https://arxiv.org/abs/2610.38214)) [read]. But they were derived from the correct solution, which we never have.
- A structural code index raised solved tasks from 41.9% to 50.4% at no extra cost per run; against another harness's plain search the gain was not significant ([2606.22417](https://arxiv.org/abs/2606.22417)) [read].
- Supplying product decisions raised compliance from 46% to 95% ([2605.08112](https://arxiv.org/abs/2605.08112)) [read]. Vendor study, 8 tasks designed to need them, 28% dearer.

**Against**
- Repository context files gave no significant gain in task success and cost over 20% more; overviews didn't help ([2602.11988](https://arxiv.org/abs/2602.11988)) [read]. A smaller study found a 28.6% lower median run time ([2601.20404](https://arxiv.org/abs/2601.20404)) [read].
- **The closest test of a layered ontology favours plain text.** 600 runs: no grounding 0.58, short curated prose 0.83, typed three-layer ontology 0.77. The abstract headlines the ontology's win over nothing; the body calls prose "competitive", the difference not significant, and the ontology 40% to 60% longer. It did worse on some tasks the model already knew ([2604.00555](https://arxiv.org/abs/2604.00555), section 8.3) [read]. The tasks were business questions, not code.
- Self-written packs did harm (section 2).

**Verdict** [inference]: knowledge the model lacks helps, if right, short and checkable. Structure is unproven as builder food. Its likelier value: picking the right ten rules for a task, finding gaps, showing what a change touches, letting the owner steer. So keep the ontology typed inside, and hand builders short text plus examples.

### 9. An experiment that could prove us wrong

**Claims at risk:** (1) our knowledge makes software more correct; (2) typed structure adds something over the same facts as prose; (3) the ontology pays off when requirements change.

**What is built.** Eight held-out ideas, one repository each, behind a small fixed HTTP or command interface that every arm sees, so the same hidden tests run on all. From the baseline set: blood bank, dig recorder, greenhouse, restaurant payroll (one country), plus two new niche ones, and two controls where knowledge shouldn't help: bill splitter and flood game. Not beekeeper, live sports, fact checker or vulnerability response: the prototype was tried on them. After the first build, every repository gets the same change request.

**Arms**, same models, tools, reviewer and builder budget:
- **A. Today:** idea and current planner.
- **B. Prose:** the engine's facts and decisions as a plain brief.
- **C. Ontology:** identical facts and standings, typed, with a task pack cut from the graph.

B and C come from one understanding run, B rendered by script, so only structure differs. Planning spend for A is reported, not hidden.

**Hidden tests.** About 25 per idea, frozen by hash before any run, written without seeing any ontology: a third ordinary behaviour, a third domain behaviour the idea doesn't state, a third after the change. A person checks each domain test against its source; nobody else can vouch for them.

**Measures.** Primary: share of hidden *domain* tests passed. Secondary: ordinary tests, regressions after the change, total cost including understanding, parts and lines, and *harm*: failures traced to a wrong rule we supplied.

**Size.**
1. **Pilot, 18 builds:** 3 of the already-used ideas, 3 runs, A against an *oracle* brief containing the true domain facts. If perfect knowledge doesn't win by 15 points, ours can't, and we stop.
2. **Main, 72 builds:** 8 ideas × 3 arms × 3 runs, compared per idea. My simulation (12-point run noise, 5-point variation between ideas, both guesses) gives a 91% chance of seeing a 15-point gain, 60% for 10 points, 20% for 5. "No difference" would only mean "not large".

**Decided beforehand.**
- B and C both under 10 points better than A: knowledge doesn't improve builds. Keep the ontology for scope and steering only, and say so.
- C not clearly better than B, on first build or change: builders get prose; stop investing in typed packs.
- Harm in over 5% of tests, or controls that get worse or bigger: fix sizing first.

**Cost, rough.** Understanding $2.40 a run and planning $0.30 to $0.48 are measured [ours]. A full build with review isn't; I guess $5 to $15. That makes the pilot $90 to $270 and the main run about $450 to $1,200. The pilot replaces the guess.

**Weaknesses:** one model family, small new software, tests that favour facts one can look up, nothing on usability or on how well the map serves the owner. If B and C tie, try executable examples before giving up.
