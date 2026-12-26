# The baseline: ten ideas and a tiny one

Does a change make the planner better, or only its plans bigger? This command
gives thopus's own planner the same eleven ideas each time, scores the plans
and writes a table (#820). `make check` and CI never call a model: their tests
use thopus's stand-in planner and a stand-in judge.

```sh
go run ./hack/baseline                                      # say what a run does and costs; runs nothing
go run ./hack/baseline -spend -out hack/baseline/results/2027-01-31-abc1234
go run ./hack/baseline -table hack/baseline/results/2026-12-25-d863c74   # a saved table; free
```

Each plan gets its passes, as the operator does it (#809). A plan then costs
$1.42 to $4.70 at list prices and takes 3 to 12 minutes, or about $0.35 when it needs no
passes. The command counts what an idea's own earlier plans cost, or else those with passes on
average ($4.70 when there are none), and $0.40 for the tiny idea. All eleven once, with the tiny one twice, cost $34.76. Take some with `-ideas` and `-runs 1`. With `-one-call` a plan
is one planning call, as before #809, and a whole run costs about $10. The command uses
the Claude Code login the machine has and reads no credential itself. It starts nothing
more once `-max-usd` (15) may be spent. It looks before each plan and score, and before each try
of a plan's steps, and tells Claude Code what is left as its `--max-budget-usd`. A plan it
stops keeps what was made, and says before which step it stopped. Each session of a
look-up gets what the ones before it left. Claude Code looks at its budget after each answer of
the model, so the last one can still pass it by what that answer costs. Every plan and score is saved at once,
so the same command goes on where a stopped run ended.

## Compare a step with the one before

```sh
go run ./hack/baseline -spend -out hack/baseline/results/<date>-<commit> \
  -before hack/baseline/results/2026-12-25-d863c74
```

This adds a table of old → new, and exits 1 when the tiny idea has more parts,
notes, files or questions than in any run before. It refuses to compare results with
another judge, other instructions or another checklist. Then score the
old plans again the new way first, for about $1.50. With `-one-call` too, plans made
with passes are scored as they were before them, which shows what the passes add:

```sh
go run ./hack/baseline -spend -plans <old results> -out <old results>-rescored
```

Two baselines of 20 plans differ by chance. From the spread between runs we
expect up to about 6 points in the notes and 3 in the whole plan, 19 times out
of 20. A smaller step shows nothing; run more (`-runs 4`).

## What it measures

| Column | How |
| --- | --- |
| In the notes, whole plan | A second model grades each point of the idea's checklist yes (1), partly (½) or no, for `plan/context/` alone and for the whole plan |
| Facts wrong | A fresh reader lists statements about the world that are false or contradict the plan |
| Parts, issues, notes, files | Counted from the plan's files |
| Questions | `needs-input.md`, plus the questions the reader finds in the plan |
| Cost, minutes | What Claude Code reports for the planning |

- **The planner is the real one:** `cmd/thopus-agent` with role `plan`, on the
  workspace `model.ProblemWorkspaceFiles` writes, with the catalog, the test
  environment and the planner's model of `dist/chart/values.yaml`.
- **The round is the operator's.** Which step comes next, what refuses it and which
  questions stay are the same functions of `internal/model`. A step has three
  tries. A page is opened by thopus-agent itself. With `-one-call` a refused plan is
  counted, not sent back.
- **The passes' own files don't count.** `findings.json`, `answers.yaml` and
  `lookups.json` talk about the plan, so nobody scores or counts them.
- **It is no sandbox,** so Claude Code keeps its permission checks
  (`--permission-mode auto`), and your own settings, plugins and MCP servers
  stay out.
- **The judge is blind.** It gets the idea, the plan and the checklist, and
  nothing about the version, the date or another plan. It has no tools.
- **It has to quote.** A grade whose quote isn't in the plan counts as no.
- **It is checked on itself.** One plan of each idea is scored twice, and the
  table says how much moved.

The ideas and checklists are in [ideas.json](ideas.json). Changing one makes
its older results incomparable, and the command says so. Results hold the
plans in full: read them before you commit them.

## After #809: better, seven times dearer, 25 December 2026

Four of the ten ideas, planned once each with their passes
([table](results/2026-12-25-6d61899.md),
[plans and scores](results/2026-12-25-6d61899.json)). *Before* is the average of
two plans of `d863c74`. *First call* is the new plan before its passes
([scored apart](results/2026-12-25-6d61899-before-passes.md)).

| Whole plan (in the notes) | Before | First call | With passes |
| --- | --- | --- | --- |
| Greenhouse control | 56 (41) | 31 (12) | 44 (38) |
| Restaurant payroll | 34 (30) | 38 (38) | 69 (62) |
| Flood strategy game | 75 (70) | 64 (43) | 86 (86) |
| Blood bank | 26 (21) | 22 (11) | 61 (56) |
| **Average** | **48 (40)** | **39 (26)** | **65 (60)** |

| Average of the four | Before | With passes |
| --- | --- | --- |
| Parts | 1.2 | 1.2 |
| Files | 9.5 | 40 |
| Questions to the person | 0 | 5.5 |
| Facts a reader finds wrong | 0.1 | 0.8 |
| Cost of a plan | $0.33 | $2.42 |
| Minutes | 0.8 | 6.3 |

- **Coverage rose by 17 points, and the parts didn't.** Against the second checklists,
  payroll went from 31% to 50%, the blood bank from 16% to 50%, and the greenhouse
  from 38% to 31%.
- **Greenhouse got worse,** 56% to 44%. Its first call was weaker, and
  the passes won back only half.
- **The passes do it, not the first call:** on the same plans they add 13 to 39 points.
- **It costs.** The third pass is the dearest step, $0.79 to $1.05. A plan
  becomes three to four times as long as its first call, and a longer one has more to be right and wrong in.
- **Wrong facts went up,** from 1 in 8 plans to 3 in 4. All three are slips: a
  wrong weekday in an example, and two places that contradict another line.
- **The passes don't settle.** The second reading found 9 to 15 things after the last
  pass had worked in 13 to 16. They stay as 9 to 15 `read-1-*` questions
  in the plan. No point of a checklist was covered by those alone.
- **Few of the questions are the person's.** A plan holds 17 question files on
  average. The reader finds 5.5 that ask the person something; the rest, the
  `read-1-*` ones above all, already carry the assumption to build on.
- **Hardly anything is looked up:** one question in five plans, and it came back
  without a good source. Payroll in several countries asked none.
- **Every step held on a real model.** No pass was sent back. One first plan was,
  for a Deployment that doesn't fit its Framework, and its second try passed.

**What is missing.** The other six ideas weren't run with their passes, and no
idea twice, so there is no spread between runs: that would have cost $40 more. Before
#809 two runs of one idea differed by 6 points in the whole plan and 9 in the
notes. The average of four is well beyond that, one idea alone may not be.
We chose the four before seeing their scores, except the greenhouse, which was the trial.

### The tiny idea grew, and is small again

| Countdown | Before | After #809 | [With the fix](results/2026-12-25-95331d4-tiny.md), twice |
| --- | --- | --- | --- |
| Parts, issues | 1, 1 | 1, 3 | 1, 1 |
| Notes | 0 | 14 | 0 |
| Files | 4 | 20 | 4 |
| Questions | 0 | 3 | 0 |
| Cost | $0.31 | $1.42 | $0.32 |

The planner's guide asks for each rule as a typed file, and a plan with one takes
the passes. So a page that counts down to a date was asked what it may cost to run. The guide
now says which idea is small and gets no context file. It leaves others
alone, as far as [one call each](results/2026-12-25-95331d4-guide.md) shows: the
greenhouse still wrote 11 context files, and the bill splitter none, at 90% as before.
The four ideas above were planned without this line.

All of this cost $14.12.

### Why, from the plans themselves

Read out of the [same results](results/2026-12-25-6d61899.json). **The fixes below
have their tests, and one plan on a real model (below).**

| | Cause | Fix |
| --- | --- | --- |
| The passes don't settle | The last pass answered all 54 numbered findings with *fixed*, none with *no* or *outside*. The typed files grew from 135–720 words to 654–2697, and the second reading reads that new text | The last pass is told to add the least that settles a finding, and to play through what it adds |
| Little is looked up | The look-ups come before the last pass, and 21 of the 24 questions the final plans ask (without the `read-1-*` ones) weren't in the first plan. What a source answers, such as how long blood keeps, was asked of the person | The guide asks for such questions in the first plan, as `ask: world` |
| Wrong facts | See the next table | The last pass holds each example against the rules; what the second reading finds wrong is corrected, or else its question says that it holds, not the file; the reader puts no weekday next to a date |
| Greenhouse got worse | The first plan had lost it: the older ones had a note on the tomato's climate with humidity and mould, this one says nothing of it (point 6, a yes and a partly, now a no). The later steps see only the plan's files, so none could miss it. Point 3 went from yes to partly, though both plans switch off at the middle of the range: that may be the judge | The guide asks what somebody from the field would miss, before the issues are cut |

| Wrong | Let in by | Found by the second reading |
| --- | --- | --- |
| Blood bank: a request without a unit is called *partly matched* | The last pass, in the example of `one-unit-one-request` | Yes, and the sentence stayed |
| Greenhouse: a reading *for another zone*, which it can't name | The last pass, in `take-readings` | Yes, and the sentence stayed |
| Payroll: Sunday 9 March, a Monday in 2026 | The second reader's own story, copied into `read-1-*` | It wrote it |
| Countdown: a Deployment gives a public address | The last pass, in `where-it-runs` | Yes, and the sentence stayed |

What stays:

- **A wrong sentence is corrected now,** in a short run after the second reading, only
  when that found something `wrong`: 6 of its 54 findings, in 4 of the 5 plans, and none in the
  countdown's. Nobody reads the correction again.
  In the trial below it cost $0.97 with two tries, and two is now the most.
- **A question the last pass writes isn't looked up,** as its answer would reach no issue. It
  now says so, and isn't put to the person.
- **The first reading wasn't kept,** so nobody can say how much of the second one is new.
  The results keep it from now on.

### What would count as better, written before the trial

One plan of the greenhouse, with the fixes. It is one run, and two runs of one idea
differed by up to 6 points before #809, so it shows whether the causes
are gone, not how much better plans get.

| | Old run (`6d61899`) | Better |
| --- | --- | --- |
| Whole plan (in the notes) | 44% (38%) | 56% or more, what it had before #809; 45 to 55% says nothing |
| Point 6, humidity and disease | no | partly or yes: the cause we fixed |
| Second checklist | 31% | 38% or more, what it had before #809 |
| Wrong facts | 1 | 0 |
| Findings that stay as questions | 15 | 10 or fewer |
| `wrong` ones that stay | 3 | 0 |
| Questions looked up | 0 | 1 or more |
| Findings the last pass answers with *no* or *outside* | 0 of 11 | 1 or more |
| Words in the typed files, without those questions | 1819 | fewer |
| Cost of the plan | $2.28 | $2.80 or less |

### What the trial gave

One plan at `622dc11`
([scores](results/2026-12-25-622dc11-greenhouse.md)). The plan cost $4.70, which was over the
run's limit of $4, so it was scored later, for $0.29. **It covers more of the first
checklist and no more of the second.** It is one run, so chance may explain either.

| | Old run | Trial | Better? |
| --- | --- | --- | --- |
| Whole plan (in the notes) | 44% (38%) | 69% (66%); the two scorings gave 75% and 62% | yes, 56% was the mark |
| Second checklist | 31% | 31% | no, 38% was the mark |
| Wrong facts | 1 | 1 | no |
| Point 6, humidity and disease | no | partly, in both scorings | yes |
| Findings that stay as questions | 15 | 9 | yes |
| `wrong` ones that stay | 3 | 1 of 4 | not 0 |
| Questions looked up | 0 | 2, neither answered: no good source, and sources that disagree | yes, but it gave no fact |
| Findings the last pass answers with *no* or *outside* | 0 of 11 | not kept: the correction writes the answers anew | unknown |
| Words in the typed files, without those questions | 1819 | 3278 | no |
| Cost of the plan | $2.28 | $4.70 | no |
| Time | 6 minutes | 12 minutes | no |

- **The first plan is where much of it starts.** It has two Units and nine issues, not one and
  five, and cost $1.11, not $0.50. One run can't say whether the fixes did that or chance.
- **The correction worked, but left ends.** It corrected three sentences, was sent back once
  for writing too much, and cost $0.97. Two of the three it called *fixed* weren't quite:
  `actuator-command.md` still has the gateway go by `until`, as no finding named that file, and
  dry substrate still has no harm line. What is called *fixed* is no question any more, so
  the plan doesn't say so. Since then what still has the old words stays a question: on
  this plan's files that names `actuator-command.md` and `commands-message.md`.
- **The correction made the wrong fact.** It moved the humidity warning from 90% to 85%, and
  `plan/choices.md` still tells the person 90%: it could change only typed files and issues,
  and the check for loose ends looked at those only. Since then it may correct the choices and
  the summary too, and the check reads both and compares an amount with what it is of. On this
  plan's files it names `choices.md`. No model has run with that yet.
- **What the second checklist misses was never in the plan.** Read from the saved scores, the
  first plan and the findings of both readings; nothing was dropped on the way:

  | Point of the second checklist | Grade | Where it got lost |
  | --- | --- | --- |
  | 1. Humidity by vapour pressure deficit | no | Not in the first plan; no reading asked |
  | 2. Heating, venting, screens and misting don't fight | no | The same: the plan has a heater, water and lights only |
  | 4. Water by light and drainage, and stop before night | no | The same: water goes by moisture alone |
  | 5. Dew point and the sunrise warm-up | no | The same: the plan has mould, but as one humidity line |
  | 6. Drifting, stuck or conflicting sensors | partly | The first plan has only a sensor that goes quiet, and the mean of several |
  | 7. Safe state, and frost protection that works locally | partly | The first plan has the safe state, and in it the heater is off |
  | 8. Trends, and escalating at night | partly | The first plan has warning lines ahead of harm; no trend, nobody is woken |

  The first checklist's one *no*, the grower's own hand on the controls, was never there either.
  Both readings look for what contradicts or is missing within the plan's own things, so
  they found none of these. That suggests that what the first plan knows of the field
  decides this score, not the passes. It is one plan, so no rule changes on it.
- **Where the words are from.** The first plan has 30 typed files with 2308 words, against 3 with
  263. The passes added 970, against 1556. From the two guides, without a model:

  | Files of the first plan | Words | The guide |
  | --- | --- | --- |
  | `dashboard-api`, what the two Units send each other | 127 | new: #812 (rule 21) and #813 (rule 18) both ask for it |
  | `dashboard-apart`, why there is a second Unit | 78 | new: #812 (rule 21) asks for it |
  | `tomato-limits` and `light-hours`, questions for the world | 169 | new: #820 asks for them |
  | 7 actions and 4 things, which the issues' `about:` names | 724 | not asked for, but #813 cuts issues from such files, and the old greenhouse plan had neither |
  | The other 15 | 1210 | the old guide asked for such rules and questions too |

  So new rules ask outright for 374 words. For the rest, and for the second Unit itself, the cause
  is unknown. A next run can tell for #813 by counting actions and things. #820's rule now asks
  for each thing once: three rules say the numbers of its two questions again.

## All eleven ideas with the fixes: the marks

Written before the run and not changed after it. All plans are made by thopus at
`1b64ab47f`, each idea once and the tiny one twice, for $55 at most with the scores.
"Before" is [`d863c74`](results/2026-12-25-d863c74.md), before #809: the same planner's
model, judge and checklists, two runs an idea.

| For the whole | Before | Better |
| --- | --- | --- |
| Whole plan, first checklist, average of the ten | 52% | 62% or more |
| Whole plan, second checklist, average of greenhouse, payroll and blood bank | 28% | 38% or more |
| Facts a reader finds wrong, in the ten plans | 1 in 20 plans | 2 or fewer |
| Cost of a plan, average of the ten | $0.35 | $2.80 or less, the greenhouse trial's mark |
| The tiny idea, each of its two runs | 1 part, 1 issue, no note, 4 files, no question | no more of any |

Ten points is what we ask, not what chance leaves: ten plans against twenty differ by about 4
by chance, going by the spread above.

| Idea, whole plan | Before | With the first passes (`6d61899`) | Worse at |
| --- | --- | --- | --- |
| Vulnerability response | 53% | | 43% or less |
| Live sports | 53% | | 43% or less |
| Real-time fact checker | 41% | | 31% or less |
| Bill splitter | 90% | | 80% or less |
| Greenhouse control | 56% | 44% | 46% or less |
| Restaurant payroll | 34% | 69% | 24% or less |
| Flood strategy game | 75% | 86% | 65% or less |
| Dig recorder | 50% | | 40% or less |
| Clean-energy batch jobs | 38% | | 28% or less |
| Blood bank | 26% | 61% | 16% or less |

One plan of one idea says little: two runs of an idea differed by 6 points on average. So an
idea counts as better or worse only from 10 points on, and none may be worse.

The run stops early when the tiny idea grows, when the average of payroll, blood bank and bill
splitter isn't above their 50%, or when a plan fails for a reason in our code.

### What the run gave

The [table](results/2026-12-25-1b64ab47f.md) and its
[plans and scores](results/2026-12-25-1b64ab47f.json). It cost $34.76 of the $55, and all 12
plans passed thopus's check.

| For the whole | Before | Mark | Now | |
| --- | --- | --- | --- | --- |
| Whole plan, first checklist | 52% | 62% or more | 73% ([a second run of three ideas](#a-second-run-of-three-ideas) was lower) | met |
| Whole plan, second checklist, three ideas | 28% | 38% or more | 50% | met; the greenhouse alone fell |
| Facts a reader finds wrong, ten plans | 1 in 20 plans | 2 or fewer | 9 | **missed** |
| Cost of a plan | $0.35 | $2.80 or less | $3.22 | **missed** |
| The tiny idea | 1 part, 1 issue, no note, 4 files, no question | no more | the same, twice | met |
| Ideas that got worse by 10 points or more | | none | none | met |

| Idea, whole plan | Before | Now | |
| --- | --- | --- | --- |
| Vulnerability response | 53% | 69%, then 50% | a gain isn't shown |
| Live sports | 53% | 84% | better |
| Real-time fact checker | 41% | 66% | better |
| Bill splitter | 90% | 90% | the same; it has no typed file, so no passes |
| Greenhouse control | 56% | 69%, then 59% | a gain isn't shown; second checklist 38% → 25%, then 38% |
| Restaurant payroll | 34% | 72% | better; second checklist 31% → 62% |
| Flood strategy game | 75% | 89% | better |
| Dig recorder | 50% | 53% | says nothing |
| Clean-energy batch jobs | 38% | 50% | better |
| Blood bank | 26% | 86%, then 83% | better, twice; second checklist 16% → 62%, then 50% |

#### A second run of three ideas

The 73% is one run of each idea. The next day three ideas ran again, on newer code (*then* in the table). **For
vulnerability response and the greenhouse a gain isn't shown:** 69% and 50% against 53% before, and
69% and 59% against 56%. The blood bank's is: 86% and 83% against 26%. With the mean of both runs for these three, the
average of the ten is 71%, and the mark of 62% is still met.

It is one run of each idea, and the judge was less steady than before: the same plan's score
moved by 6 points between two scorings, against 2.

**The greenhouse beside its trial of the same day,** which ran on older code:

| | Trial (`622dc11`) | Now |
| --- | --- | --- |
| First checklist, second checklist | 69%, 31% | 69%, 25% |
| Wrong facts | 1 | 2 |
| Files, questions | 54, 3 | 53, 4 |
| Cost | $4.70 | $3.89 |

So its gain on the first list came back, and the second list stays its weak side: again
nothing on vapour pressure deficit, venting against heating, light sums or dew point.

**What the misses have in common.** Both come from the steps after the first plan.

- **Wrong facts: 7 of the 9 are the plan contradicting itself,** not a false statement about the
  world. The other two are a donor age range, and a name counted as 64 characters that has 63.

  | Where it came from | Facts |
  | --- | --- |
  | In the first plan already | 3: the donor ages, a `JobSpec` that the issue calls a `JobTemplateSpec`, and KEV points withheld against another rule |
  | A pass changed one place and not another | 3: the greenhouse's choices and `actuator-command` against its rule for old readings, and a count of questions in the choices of live sports |
  | In an open point (`read-1-*`), or between one and the plan | 3: two of the fact checker, and the 63 characters |

- **Cost: $2.14 of the $3.22 is the passes.** The first plan is $1.07, answering the findings
  $0.84, the two readings $0.60, the correction $0.51 and the rest $0.19.
- **The correction is refused too often.** In 6 of 8 plans its first try *got longer than the change
  proposed*; those six corrections cost $4.49, all
  tries counted. In vulnerability response the second try was refused too, so
  the KEV sentence, which the second reading had found, stayed.
- **The second reading finds almost as much as the first:** 112 against 129. The passes settle
  findings, and their new text brings others.

**What takes the files.** The nine plans with passes have 49 files on average, with those that
only the passes use (`findings.json`, `answers.yaml`, `lookups.json`), and the first plan 33:

| Files | First plan | At the end |
| --- | --- | --- |
| Open points of the last reading (`read-1-*`) | 0 | 11 |
| Rules | 7 | 7 |
| Issues | 7 | 7 |
| Actions | 5 | 5 |
| Questions | 2 | 4 |
| Things | 4 | 4 |
| Actors, choices, goals, facts | 4 | 5 |
| The rest | 3 | 5 |

Payroll (57 in the table) has 15 open points, 11 rules, 8 questions and 6 actions; blood bank (63) has 16, 10,
7 and 9. So a quarter of each is what the last reading found and nobody settled.

**Flaws seen, none fixed here:**

1. A look-up whose answer depends on the country gives up when the plan names none, and the plan
   says "no good source found". It should ask the person for the country. That was all four look-ups of
   payroll and blood bank; the only other one, of the fact checker, was answered.
2. The correction's limit on length refuses most first tries (above).
3. The choices and the summary aren't brought along when a pass, not only the correction, changes a rule.
4. This command prices the next plans by those already in the file. After the tiny idea it said $1.14
   for a step that cost $6.89. Its limit held all the same.

### What was done about it

Without a paid call, so the marks above say nothing of it yet. `replay_test.go` goes over the saved plans.

| | In the run | Now, on the saved plans |
| --- | --- | --- |
| Plan against itself, 7 times | none found by thopus | 2 found: the greenhouse's choices, the count of questions of live sports |
| Look-ups that hung on a country nobody named | 4, paid for | none; the blood bank gets one question for the country, payroll had asked itself |
| Files a plan | 49 | the same: joining the open points that are about exactly the same things would save 2 of 102 |
| First guess for the step after the tiny idea | $1.14 a plan | $4.70 a plan |

The other five contradictions:

- The greenhouse's `actuator-command` and the KEV points of vulnerability response: the correction may now change
  the files around a finding, and say a sentence whole. Whether it does takes a run.
- The fact checker's hour against a day: the open point now says that the corrected file goes first.
- **Not seen:** the fact checker's two texts for no source, and clean batch's `JobSpec` against `JobTemplateSpec`.
  No pass changed them, so there is nothing to compare.

How many first tries of the correction would now pass can't be told: the run kept only why they were
refused. All six were refused for length, which also counted lines, so a sentence that wrapped onto one more
line was refused whatever its words. The results now keep what a refused try had changed.

## Four ideas and a game with online scores, after #862: the marks

Written before the run and not changed after it. Greenhouse, vulnerability response, blood bank, the tiny
idea and the game with online scores, once each, two at a time, for $22 at most with the scores.
"Before" is the run of all eleven ideas ([`1b64ab47f`](results/2026-12-25-1b64ab47f.md)), one plan each.

| | Before | Better |
| --- | --- | --- |
| Facts a reader finds wrong, in the three large plans | 4 (greenhouse 2, the others 1 each) | 2 or fewer |
| Corrections accepted at the first try, of the large plans that need one | 1 of 3 | all but one at most, and none that runs out of tries |
| Cost of a plan, average of the three | $3.84 | less |
| Whole plan, first checklist, vulnerability response | 69% | 60% or more |
| The same, greenhouse | 69% | 60% or more |
| The same, blood bank | 86% | 77% or more |
| The tiny idea | 1 part, 1 issue, no note, 4 files, no question | no more of any |

One plan of an idea says little, so only a large difference counts: the same plan's score moved by 6
points between two scorings.

**The game with online scores** is the sentence of #805, and asks for the last goal of #799: the right
route for each part, and a proven template. It is in no average, and is planned only when `-ideas`
names it. Its checklist was written from what [#805 found](../../docs/plans/done/ontology/online-game.md),
before any plan. Two things are judged by reading the plan, right or not:

| | Right when |
| --- | --- |
| Route | Every part has a route, and each route's reason names a file or a question of the plan. The scores are kept by a part that runs on a server. The player's browser reaches it without an AWS sign-in. A part on AWS says or asks which account. That the game is reached from the internet, and at which address, is said or asked. |
| Template | The game's part starts from `godot-web`, which is the shared list's proven `browser-game` and is installed. Or it starts from another installed Framework that makes a page, and the plan says why no game engine is needed. Every other part's Framework is installed and makes a part of its type. |

The planner doesn't see the shared list: the operator looks there only when a plan says that a template
is missing. `godot-web` is in the catalog it does see.

### What the run gave

The [table](results/2026-12-26-adaf49f49.md) and its
[plans and scores](results/2026-12-26-adaf49f49.json). It cost $16.52 of the $22, and all five plans
passed thopus's check. **Wrong facts went from 4 to 1. Most other marks were missed.**

| | Before | Mark | Now | |
| --- | --- | --- | --- | --- |
| Wrong facts, three large plans | 4 | 2 or fewer | 1 | met |
| Corrections accepted at the first try | 1 of 3 | all but one at most, none runs out of tries | 1 of 3, and the blood bank's ran out | **missed** |
| Cost of a plan, average of the three | $3.84 | less | $4.16 | **missed** |
| Vulnerability response, first checklist | 69% | 60% or more | 50% | **missed** |
| Greenhouse, first checklist | 69% | 60% or more | 59% | **missed**, by a point |
| Blood bank, first checklist | 86% | 77% or more | 83% | met |
| The tiny idea | 1 issue, 4 files | no more of any | 2 issues, 5 files | **missed** |
| Game with online scores: route | | right | right | met |
| The same: template | | right | `react-vite`, with no word on a game engine | **missed** |

**The wrong facts that are left, and their cause**

| Plan | What is wrong | Cause |
| --- | --- | --- |
| Blood bank | The choices say that locking the request keeps two requests from the same bag. It doesn't. | The reader found it, and both tries of the correction put it right. The operator refused both, the second for one new acceptance criterion in one issue, and with it the corrections of all eight files it had changed. |
| Game (in no average) | The game reads the service's address when it is built, before the address is known. | In the first plan already. The reader found it, and the correction said *no*: it takes a new setting. It goes along as an open point. |

**Why the corrections were refused.** The results keep the refused texts now:

- Blood bank, first try: names in code quotes that the correction itself needs, such as the state a unit must have.
  One refusal quotes the text *between* two names, as a name that wraps onto a second line isn't recognised: a mistake in our code.
- Blood bank, second try: one new acceptance criterion. It said what the finding asked for.
- Vulnerability response: the answer to thopus's own finding said *fixed* and named no file, as every file was fine. It should have said *no*.
- The game: a name for the new id of a round, which the finding asked for without naming it, and a file the finding isn't about.

So the length was no reason any more, and the rule on new names and list items is too strict. One refusal also
throws away every other correction.

**Why the scores fell.** What is missing was missing in the first plan, before any pass: vulnerability response
says nothing of exploit data (EPSS, KEV), and the greenhouse nothing of control by hand or
of damp and disease. The plans of the day before had all of it in their first plan. #862 changed four sentences of what
the first plan is told, on countries and on counting questions. One run each can't tell that from chance.

**The tiny idea** got a second issue: keep the date in the page's address. Nobody asked for that. None of its four
plans in the two results before had one.

**What it cost.** The blood bank's failed correction cost $0.71 more than the one before it. The greenhouse's first plan cost $0.65
more, as its first try was refused: three issues were `about:` a question.

**What thopus's comparison found.** It named files in all four large plans. In the three whose correction stood,
it named 7: 3 were corrected, and 4 were fine by the correction's own word.

**The country** was asked once in the greenhouse and once in the blood bank, and no look-up was paid for. The greenhouse's
is a mistake of #862: what tomatoes need doesn't depend on a country, but the planner's new instruction gives
`where: the country it is used in` as the form, and it used that. So a question a source could answer wasn't looked up.

**The game's plan.** Both parts run in the cluster, each for a reason that names the plan's questions on players, address and cost. The
scores are in Postgres behind a small service, open without an account. It
covers 86% of its checklist. It asks for the address, and assumes the cluster is reached from
the internet. It starts from an installed template, but doesn't mention `godot-web`, the proven one for games.
So the last goal of #799 is half met.

**Done since, without another paid run:**

- One refused finding falls alone, in all the files it touches, and becomes a question. The others stand.
- A name made of the finding's words is allowed, and one acceptance criterion it asks for. A name that wraps is read right.
- Only a question on law, medicine or money waits for a country. What tomatoes need is looked up.
- The planner is told to say why it passes over a Framework made for the kind of thing. Only a real run can show that it does.

Replayed on the refused texts the tool kept, both tries of the blood bank's correction stand now, with the
wrong fact put right. In the game's, only the finding on sending a score twice falls, and the wrong fact on its address
is corrected (`TestReplayRefusedCorrections820`). No marks are claimed from that: it takes a paid run.

**The tiny idea's second issue** has no cause in #862 that we can find. Its four sentences in the planner's guide are on
countries and on counting questions, and this plan has neither. As far as we can tell it is chance, so there is no
new rule for it.

## Before #809, 25 December 2026

The [table](results/2026-12-25-d863c74.md) and its
[plans and scores](results/2026-12-25-d863c74.json), beside the
[first baseline](https://github.com/JairJosafath/thopus/issues/799):

| | First baseline (`c4f5c6f`) | Now (`d863c74`) |
| --- | --- | --- |
| In the notes | 37% | 33% |
| Whole plan | 54% | 52% |
| Notes per run | 1.2 | 1.4 |
| Plans that passed thopus's check | 20 of 20 | 22 of 22 |
| Runs that asked something | 0 of 20 | 0 of 22 |
| Facts a reader finds wrong | not measured | 1 in 22 plans |
| Cost of a plan | $0.31 to $0.49 | $0.17 to $0.45 |

| Idea, run 1 / run 2 | Notes, first | Notes, now | Whole plan, first | Whole plan, now |
| --- | --- | --- | --- | --- |
| Vulnerability response | 62 / 62 | 44 / 50 | 69 / 69 | 50 / 56 |
| Live sports | 25 / 31 | 41 / 31 | 44 / 38 | 56 / 50 |
| Real-time fact checker | 19 / 31 | 38 / 44 | 31 / 41 | 38 / 44 |
| Bill splitter | 70 / 0 | 0 / 0 | 90 / 90 | 90 / 90 |
| Greenhouse control | 25 / 19 | 50 / 31 | 50 / 44 | 56 / 56 |
| Restaurant payroll | 56 / 31 | 28 / 31 | 75 / 31 | 31 / 38 |
| Flood strategy game | 61 / 68 | 75 / 64 | 82 / 82 | 79 / 71 |
| Dig recorder | 38 / 44 | 38 / 0 | 50 / 44 | 56 / 44 |
| Clean-energy batch jobs | 19 / 12 | 25 / 31 | 25 / 47 | 44 / 31 |
| Blood bank | 39 / 33 | 19 / 22 | 44 / 39 | 25 / 28 |
| Countdown (tiny) | | 0 / 0 | | 92 / 100 |

**Why they differ.** Not because the planner changed: its guide and prompt are
the same at both commits, as is its model. Two things did:

- **The judge.** We gave the new judge the old notes of run 1, which the first
  baseline's pages print. The first judge gave them 41% on average, the new one
  [37%](results/2026-12-25-c4f5c6f-notes.json). It is about 4 points stricter
  on the same text, as much as the whole fall in the notes. The old plans
  weren't kept in full, so the same can't be shown for the whole plan.
- **Chance.** The same planner writes no notes at all in one run of the dig
  recorder and scores 38% in the other. The old blood bank notes had rules for
  plasma and platelets; both new ones have red cells only.

So the first baseline's numbers are history, and `2026-12-25-d863c74` is what
the next step compares with.

**How steady the scoring is.** Of 160 grades given twice, 147 were the same. A
plan's percentage moved by 3 points in the notes and 2 in the whole plan.

**Does the reader see anything?** One wrong fact in 22 plans is very few, so we
[planted](results/2026-12-25-control-planted.json) six false facts and three
questions in three plans. It found all nine, and listed one correct line as
wrong while saying it was fine. The planted ones were plain, and the reader
is a model without sources: read a low number as "nothing obvious", not as
"correct".

**The checklists.** The first lists were written by the model that ran the
first test. For three ideas a fresh agent, which had not seen them, wrote its
own from the idea alone. By our count 6 (greenhouse), 5 (payroll) and all 8
(blood bank) of its eight points ask, in part or whole, what the first list
asks. New are, for example, heating against open vents, shifts past midnight
and one worker with several rates. The plans cover
less of its lists:

| Idea, whole plan | First list | Second list |
| --- | --- | --- |
| Greenhouse control | 56% | 38% |
| Restaurant payroll | 34% | 31% |
| Blood bank | 26% | 16% |

So a percentage says as much about the list as about the plan: compare it only with
itself. **Still open:** a person from the field has read none of these lists.

**The tiny idea** is the measure of "simple stays simple" (R1 of #799), taken on
`main` before #809. Both runs gave 1 part, 1 issue, no note, 4 files and no
question, for $0.30 and $0.31. `-before` holds later steps to it.
