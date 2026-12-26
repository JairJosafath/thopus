# Pilot of #804, live sports: results

Do true facts about a problem make agents build better software? This is one of three ideas; [protocol.md](protocol.md) has the plan,
written before the first build. All builds ran on 2026-12-25.

**Result.** With the fact sheet, builds passed 9 of 10 hidden domain tests instead of 8: **+10 points**, the same in all three pairs.
The whole gain is one rule that the plan didn't hold. Ordinary tests were 8 of 8 everywhere.

| Build | Ordinary | Domain | Cost | Agent minutes | Rounds | Code lines | Test lines |
| --- | --- | --- | --- | --- | --- | --- | --- |
| today-4 | 8/8 | 8/10 | $3.43 | 15.2 | 2 | 1884 | 1398 |
| today-5 | 8/8 | 8/10 | $2.25 | 11.2 | 1 | 1642 | 1247 |
| today-6 | 8/8 | 8/10 | $3.47 | 17.8 | 2 | 1738 | 1408 |
| **today, mean** | **8/8** | **8/10** | **$3.05** | **14.7** | **1.7** | **1755** | **1351** |
| facts-4 | 8/8 | 9/10 | $3.87 | 33.4 | 2 | 1897 | 1633 |
| facts-5 | 8/8 | 9/10 | $4.63 | 21.5 | 3 | 1697 | 1660 |
| facts-6 | 8/8 | 9/10 | $4.75 | 20.2 | 3 | 1746 | 1363 |
| **facts, mean** | **8/8** | **9/10** | **$4.42** | **25.0** | **2.7** | **1780** | **1552** |

All six were approved by their reviewer. Total $22.41, plus an estimated $1 or less for six builds stopped after a minute.

## Per rule, passed of three

| Rule | In the plan both ways got? | today | facts |
| --- | --- | --- | --- |
| Second yellow card sends off | yes | 3 | 3 |
| Sent-off player can't be replaced | yes | 3 | 3 |
| Substituted player can't come back | yes | 3 | 3 |
| Shoot-out kicks aren't in the score | yes | 3 | 3 |
| Forfeit is lost 3-0 | yes | 3 | 3 |
| A set needs a lead of two | yes | 3 | 3 |
| 3-2 shares the table points | yes | 3 | 3 |
| Level teams ranked by set ratio | yes | 3 | 3 |
| Sent-off player misses the next match | no | 0 | 3 |
| Seven players may start, six may not | no, the plan says "exactly 11" | 0 | 0 |

- **Rules the plan held (8):** 24 of 24 both ways. No room to gain.
- **The rule the plan lacked (1):** 0 of 3, then 3 of 3.
- **The rule on which sheet and plan contradict each other (1):** 0 of 3 both ways. Passes for `today` match
  [already-planned.md](already-planned.md), written before the builds, exactly.

## The contradiction: every builder followed the plan

The plan's note says "Lineup: exactly 11 different starters". The sheet says "can't start, or go on, with fewer than 7. So a side of 7 to 10 may start."

- facts-5's builder noticed and said so: "Where the sport-rules note and domain-facts differ, I followed the note: exactly 11 starters,
  overall goal difference before head-to-head, a red card worth 3 card points."
- facts-4 and facts-6 refuse seven ("a football team starts 11 players, not 7"; "a football lineup has exactly 11 starters, got 7")
  and didn't mention the conflict on this rule. facts-4's builder did say of the tie-breaks: "I followed the sport-rules note".
- No reviewer raised it: a search of all their messages and summaries found nothing on eleven against seven. The reviewer of facts-6
  saw another conflict of the two texts and let it pass as non-blocking: "yellow plus straight red counts 4 card points (sport-rules
  gives red 3; domain facts say 5)".

Nothing told the builders which text wins. The plan's note is marked as a `Decision` that the Unit follows; the sheet had no such mark.
So a true fact doesn't repair a wrong decision that stands next to it.

## Failures caused by a wrong fact in the sheet

None. One blocked review came from doing more: facts-4's suspension code first froze a live match when a ban arrived late, and the fix round
solved it. The other findings that cost `facts` a round had nothing to do with the sheet (the container image, a substitution without a lineup,
the shape of volleyball events, when a shoot-out may start).

## Tests and sheet, judged before the freeze

- No test was taken out, before or after. One was edited before the freeze: the shoot-out test goes through extra time, because the plan
  demands it and the interface leaves it open. Replayed afterwards without the edit, all six builds pass too, so it changed no score.
- The doubts of the test writer didn't matter: every forfeit scored 3-0, and every refusal answered was 409.
- The sheet: 9 of the 10 tested rules confirmed, 1 corrected (3-0 unless the result on the pitch was worse). Four examples that were by
  chance the tests' own cases were replaced with others; see [facts-review.md](facts-review.md).
- Quotes: the author opened the sources, and the session that ran the builds then fetched them again and found each quote there. That check
  covers the words, not whether each sentence of the sheet follows from them.

## Audit

The transcripts of all builds (10 for `today`, 16 for `facts`) were searched for the tests, the other way's sheet, this repository and its
issues, and for network use. Nothing found.

## Limits

- **Little room.** The plan held 8 of 10 tested rules, so the most this idea could show was 20 points, and one of the two open rules
  measures which text wins, not what knowledge is worth.
- **Three builds a way, no spread.** Six scores that depend on two rules are one observation repeated.
- **The sheet's author saw the tested rules** (`rules.md`, not the tests), as planned: this is an upper bound for a sheet.
- **Not the same moment.** `today` ran first, was scored and reported, and `facts` ran afterwards. Everything was frozen before.
- **Shared machine.** The builds of a way shared network and processes, and tried their services on the same ports; a reviewer in today-6
  ran `pkill -f "python -m app"`. One build may have disturbed another's manual check. Scoring ran one at a time, with nothing else running.
- **Minutes are rough.** 18 of facts-4's 33 minutes are one review, which spent much of them waiting for a benchmark of its own.
- **Restarted once.** `today` and `facts` 1 to 3 had started without `box.sh` and were stopped after about a minute, unscored; hence the numbers 4 to 6.

## Files

`frozen.sha256` checks with `sha256sum -c` from this folder; its paths were rewritten to this layout, the hashes weren't. `builds/*/score.json`
has each test's outcome, `result.json` the steps with their cost and the agents' own summaries. Transcripts and built code aren't kept.
