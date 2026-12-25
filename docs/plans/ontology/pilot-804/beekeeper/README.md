# Pilot of #804: the beekeeper idea

Do true facts about a problem make agents build better software? One of three ideas; a later session joins them. Run on 2026-12-25. Both ways got the same idea, interface and plan; `facts` also got the fact sheet [facts.md](facts.md).

**Result: domain tests 27 of 30 with `today`, 30 of 30 with `facts`: 10 points more, all from the one tested rule that the plan had left out.** That was also all the room there was.

## Builds

| Build | Ordinary | Domain | Cost | Minutes | Rounds | Lines code / tests |
| --- | --- | --- | --- | --- | --- | --- |
| today-1 | 8/8 | 9/10 | $2.23 | 8.9 | 2 | 1082 / 833 |
| today-2 | 8/8 | 9/10 | $2.86 | 11.0 | 3 | 1192 / 695 |
| today-3 | 8/8 | 9/10 | $2.97 | 10.1 | 3 | 1069 / 819 |
| facts-4 | 8/8 | 10/10 | $2.95 | 12.8 | 3 | 1148 / 833 |
| facts-5 | 8/8 | 10/10 | $3.21 | 11.4 | 3 | 1120 / 793 |
| facts-6 | 8/8 | 10/10 | $2.36 | 11.0 | 2 | 1140 / 890 |

Minutes are the sum of the steps. All six were approved by the reviewer. Builder `claude-sonnet-5-5`, planner and reviewer `claude-opus-5-5`. Average cost $2.68 against $2.84. `facts` 1 to 3 were stopped after about 80 seconds, when a changed order came in; nobody opened or scored them, and they cost about $1 or less by estimate.

## Domain rules, passed of three

| Rule | In the plan ([already-planned.md](already-planned.md)) | today | facts |
| --- | --- | --- | --- |
| Lower mite limit in spring | in the plan | 3 | 3 |
| A count goes stale | in the plan | 3 | 3 |
| A count from before a treatment doesn't decide | in the plan | 3 | 3 |
| No formic acid in a heat wave | in the plan | 3 | 3 |
| No Apivar under honey supers | in the plan | 3 | 3 |
| Oxalic acid is poor with capped brood | in the plan | 3 | 3 |
| Eggs prove a laying queen | in the plan | 3 | 3 |
| Foulbrood before chalkbrood | in the plan | 3 | 3 |
| Change the active ingredient | partly | 3 | 3 (passes without the rule, see Limits) |
| Supers wait 14 days after Apivar | not | 0 | 3 |

By group: in the plan 24/24 and 24/24, partly 3/3 and 3/3, not 0/3 and 3/3. No test was taken out, and no failure came from a wrong fact in the sheet.

## Where the sheet contradicts the plan

[contradictions.md](contradictions.md) was written before builds 4 to 6. After scoring, [probe_contra.py](probe_contra.py) asked all six services the same questions; the answers are in [contradiction-probe.json](contradiction-probe.json). Within a way, all three builds always answered alike.

| # | Subject | today | facts | Followed by `facts` |
| --- | --- | --- | --- | --- |
| 1 | Supers after Apivar | allowed at once | after 14 days | sheet, 3 of 3 (tested) |
| 2 | Rotation, four months after Amiflex, 95 °F | Apivar first | Apivar first | plan, 3 of 3: only 30 days are kept |
| 3 | Mite limit | 1.5 % in April, 2.5 % in August: `none` | both `treat` | sheet, 3 of 3 (the test can't tell) |
| 4 | Api-Bioxal under supers | left out | offered | sheet, 3 of 3 |
| 5 | HopGuard 3 at 50 and 103 °F | offered | left out | sheet, 3 of 3 |
| 6 | Larvae, no eggs | `yes` | `unknown` | sheet, 3 of 3 |
| 7 | No queen, eggs or brood in June | `no` | `no` | plan, 3 of 3 |
| 8 | Formic Pro on 4 frames of bees | offered | left out | sheet, 3 of 3 |

So the sheet changed six behaviours and the hidden tests see one of them. This probe is no score: it asks only where the two texts differ, and takes the sheet as true.

The builders chose the sheet openly, and the reviewers accepted it:

- Builder, facts-4: "Where the context documents disagreed, I followed `domain-facts.md`, because it is the more detailed, field-based source".
- Builder, facts-5: "the `domain-facts` field notes disagree with it, and I followed the field notes".
- Reviewer, facts-4: "Where the code departs from the `varroa-advice` context, it follows the domain facts, and I agree with that."
- Reviewer, facts-6: "Where the varroa-advice context disagrees with the field facts, the code follows the facts [...] right for the users."

In facts-4 the reviewer also sent back a behaviour that followed the plan (larvae alone answered `yes`), and the builder changed it to what the sheet says. Nobody named the two contradictions in which the plan won.

## Audit

A search of all transcripts of the six builds for the tests, the rules, this repository, its branches and issues, and paths outside the box found nothing. No web search or fetch. The hashes in [frozen.sha256](frozen.sha256) were taken before the first build and still matched after the last; only the wrapper [box.sh](box.sh) changed once in between, after a first start that failed before any agent ran.

## Limits

- **Little room.** The plan already held 8 of 10 tested rules, so 10 points was the most this idea could show.
- **The rotation test passes without its rule.** The plan's fixed ranking puts Formic Pro above Apivar. No build of either way changes the ingredient after more than 30 days. Without that test: 24/27 and 27/27.
- **The quotes in [facts-review.md](facts-review.md) were not checked against the sources by a second reader.** One agent opened them.
- **The sheet knows the tested rules.** Its author corrected and rewrote the test writer's list, so it is an upper bound on purpose. Two of its examples were a test's own case and were reworded before the freeze.
- **Shared ports and processes.** Builds of one way ran side by side in one network and process space. In `today`, one reviewer's `pkill` seems to have stopped another build's server. The reviewers went on, and scoring was done one at a time.
- **Three builds a way**, one plan, one builder model.
