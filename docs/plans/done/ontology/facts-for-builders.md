# Do true facts make builders better?

Written 2026-12-25 for #804: the joint report of a pilot with 18 builds of three ideas.

**Outcome:** with a sheet of true facts, builds passed 87 of 90 hidden domain tests instead of 75: 96.7% against
83.3%, **+13.3 points**. That is under the 15 points set before the first build. So the rule holds that was written
then: **builders get no more facts than today, and the engine serves scope and steering**
([design.md](../../../design.md#what-can-still-change-this)).

## The test

Each idea was built three times from the idea, its interface and what today's planner wrote (`today`), and three
times from the same plus the sheet (`facts`). Eight hidden tests of ordinary behaviour and ten of domain
behaviour then scored each build. Tests, plan and sheet were frozen first.
How it was run: [protocol.md](pilot-804/live-sports/protocol.md).

## Measured

| Idea | Ordinary, both ways | Domain, today | Domain, facts | Gain | Cost a build, today / facts |
| --- | --- | --- | --- | --- | --- |
| [Vulnerability response](pilot-804/vuln-response/README.md) | 24/24 | 24/30 | 30/30 | +20 | $3.44 / $3.94 |
| [Live sports](pilot-804/live-sports/README.md) | 24/24 | 24/30 | 27/30 | +10 | $3.05 / $4.42 |
| [Beekeeper](pilot-804/beekeeper/README.md) | 24/24 | 27/30 | 30/30 | +10 | $2.68 / $2.84 |
| **All** | **72/72** | **75/90** | **87/90** | **+13.3** | **$3.06 / $3.73** |

**The gain sits where the plan had a gap.** Whether the plan held a rule was written down before the scores.

| Did the plan hold the rule? | Rules | today | facts |
| --- | --- | --- | --- |
| Fully | 24 | 72/72 | 72/72 |
| Partly, not, or it said the opposite | 6 | 3/18 | 15/18 |

The 3 of 18 are one beekeeper test that passes without its rule.

**Cost and size.** The sheet made builds 22% dearer ($27.53 against $33.61 for nine), and longer: 12.5 against 17.2
agent minutes, 20 against 23 rounds in all, 1399 against 1484 lines of code on average. Builds that were stopped or never
started an agent add a few dollars at most, by estimate.

**No test failed because of a wrong fact.** Still, a probe after the scoring found two regressions that no test covers, in
all three `facts` builds of vulnerability response and in none of the `today` ones:

- One open flaw has a fix and another has none. The builds advise the version that fixes only the first, as the sheet says,
  though the interface asks for null.
- A package has a known flaw without a fix that no scan reported. The builds advise nothing, because the sheet says never to
  land on a known flaw and doesn't say what to do when every version has one.

## Judged

Read from the builds, the agents' own words and probes, not scored.

**Who was believed when plan and sheet contradict each other** differs per idea:

| Idea | Followed | How it showed |
| --- | --- | --- |
| Vulnerability response | the sheet, in the four subjects compared | "Where I followed the domain facts over the issue text" (facts-9). Once even against the interface |
| Beekeeper | the sheet in 6 of 8 subjects, the plan in 2 | "I followed `domain-facts.md`, because it is the more detailed, field-based source" (facts-4) |
| Live sports | the plan | "Where the sport-rules note and domain-facts differ, I followed the note" (facts-5). The plan's wrong "exactly 11 starters" stayed, so that rule failed in all six builds |

Nothing told the builders which text wins. Within an idea the three builds nearly always chose alike. Reviewers accepted
either choice, and mostly didn't name what was left behind.

## Guessed

- Live sports may differ because its plan put the rules in one note, marked as a decision that the Unit follows. Nobody tested this.
- With tests for the two regressions the gain would have been smaller.
- An engine that finds facts by itself would gain less than these sheets did, for the first reason under *Limits*.

## Limits

- **An upper bound.** Each sheet grew from the list of rules behind the tests, so it held every tested rule. Its author didn't
  see the tests.
- **Few rules.** The whole gain rests on 4 of 30 rules, and builds of one way agreed on every test. The 18 scores are far
  fewer than 18 observations.
- **One plan for each idea.** All six builds shared it. Another plan leaves other gaps, and the gain depends on them.
- **Close to the line.** 13.3 against 15 is one rule in one idea (three tests are 3.3 points). The line was set beforehand and is kept.
- **Quotes.** For two ideas a script or the running session found the sheet's quotes again in their sources (all quotes for live
  sports, 25 for vulnerability response); for beekeeper only the author opened them. No second reader judged whether each source carries its rule.
- **Shared ports and processes.** Builds of one way ran side by side in one network and process space. One may have disturbed
  another's manual check; scoring ran one build at a time.
- **The order changed** before the first scored build: `today` ran first and `facts` afterwards, instead of side by side.
- **Not run:** the follow-up with 72 builds and the held-out ideas. Under 15 points it isn't asked for.

## What follows

Decided by the rule set beforehand: step 3 of the slice is dropped.

**A suggestion, not a result:** put what is known into the plan. Builders did every rule that the plan held fully, 144 times
out of 144. And settle a contradiction before the plan is accepted, because a builder that meets one picks a side, and not
always the true one.
