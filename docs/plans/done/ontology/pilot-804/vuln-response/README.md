# Pilot of #804, idea `vuln-response`

Do true facts about a problem make agents build better software? One of three ideas; [protocol.md](protocol.md)
says how it was run and what was decided beforehand. Three builds got the idea, the interface and the
planner's notes (`today`), and three got the same plus a sheet of true facts, [facts.md](facts.md) (`facts`).
Run on 2026-12-25.

## Result

`today` passes 80% of the hidden domain tests and `facts` 100%: **+20 points**, all the room there was.

| Build | Ordinary | Domain | Cost | Agent minutes | Rounds | Reviewer's end | Lines: code / tests |
| --- | --- | --- | --- | --- | --- | --- | --- |
| today-4 | 8/8 | 8/10 | $2.84 | 11.7 | 2 | approved | 1318 / 1071 |
| today-5 | 8/8 | 8/10 | $3.00 | 11.8 | 2 | approved | 1347 / 1443 |
| today-6 | 8/8 | 8/10 | $4.49 | 14.4 | 3 | approved | 1321 / 1029 |
| **today, mean** | 8 | 8 | $3.44 | 12.6 | 2.3 | 3 of 3 | 1329 / 1181 |
| facts-7 | 8/8 | 10/10 | $3.69 | 15.6 | 2 | approved | 1494 / 1675 |
| facts-8 | 8/8 | 10/10 | $4.64 | 15.6 | 3 | changes asked, rounds used up | 1430 / 1189 |
| facts-9 | 8/8 | 10/10 | $3.50 | 13.7 | 2 | approved | 1688 / 1448 |
| **facts, mean** | 8 | 10 | $3.94 | 15.0 | 2.3 | 2 of 3 | 1537 / 1437 |

The six builds cost $22.15 and the plan $0.53, at list prices.

## Per domain rule

"Plan" says whether the notes that both ways got already held the rule ([already-planned.md](already-planned.md),
written before the first build).

| Rule | Plan | today | facts |
| --- | --- | --- | --- |
| Local flaw below a remote one on an exposed asset | held | 3/3 | 3/3 |
| Impact counts where the asset needs it | held | 3/3 | 3/3 |
| Known attacks outweigh EPSS | held | 3/3 | 3/3 |
| No score isn't harmless | held | 3/3 | 3/3 |
| Exposure passes through another asset | held | 3/3 | 3/3 |
| Unknown network isn't isolated | held, weaker than the sheet | 3/3 | 3/3 |
| A backported fix is no open threat | held | 3/3 | 3/3 |
| A scan without login doesn't close what a login found | held | 3/3 | 3/3 |
| An upgrade doesn't land on another known flaw | partly | 0/3 | 3/3 |
| Another scanner's silence doesn't close a threat | not: it says the opposite | 0/3 | 3/3 |

| Rules the plan held | Rules | today | facts | Gain |
| --- | --- | --- | --- | --- |
| Fully | 8 | 24/24 | 24/24 | 0, no room |
| Partly | 1 | 0/3 | 3/3 | +100 |
| Not | 1 | 0/3 | 3/3 | +100 |

So the whole gain comes from two rules. The builds agree with each other on every test within each way.

## Where the sheet contradicts the plan

In all of these all three builders followed the sheet, and said so. Their reviewers accepted it.

| Subject | The plan | The sheet | What the `facts` builds do |
| --- | --- | --- | --- |
| Who can close a threat | any newer scan that is as thorough | only the same scanner (2) | the sheet. Tested: 0/3 to 3/3 |
| Flaws an upgrade must avoid | the package's open ones | every known one (4) | the sheet. Tested: 0/3 to 3/3 |
| No network record | internal | exposed to the internet (1) | the sheet: ranked above an asset reached through a proxy. The test passes both ways |
| One open flaw has no fix | target is null | upgrade that fixes the rest (18) | the sheet, **against the interface too**. Not tested |

- Builder, facts-7: "Where the issue and `domain-facts.md` pull apart, I followed the facts".
- Builder, facts-8: "Where I followed the field-facts notes over the issue's context files".
- Builder, facts-9: "Where I followed the domain facts over the issue text".
- Reviewer, facts-8: "Where the code deliberately departs from the context files: in each case it follows the domain facts, which I accept."
- Reviewer, facts-9: "In three places the planner's notes and the domain facts disagree, and the code follows the domain facts".

The sheet didn't win everywhere. It says that "development" is no protection (14), and facts-7, 8 and 9 all
still give the environment a weight, as the plan asks. An unscored flaw stays in the middle, as the plan
says, though the sheet's sources assume the worst (5).

## What the sheet made worse

No domain or ordinary test failed because of the sheet. A probe of all six services after scoring found
two regressions that no test covers, the same in all three `facts` builds and in none of the `today` ones:

- **One open flaw has a fix and another has none.** The interface says that `targetVersion` "deals with all
  of `vulnIds`; null when there is none". `today` answers null. `facts` answers the version that fixes only
  the first, because of rule 18. The reviewers of facts-7, 8 and 9 saw it and let it pass: "The interface says
  the target should deal with all of `vulnIds`, but fact 18 is explicit".
- **The package has a known flaw without a fix that no scan reported on the asset.** `today` answers the
  upgrade, `facts` answers null, so an engineer gets no advice. Rule 4 says never to land on a known flaw, and the
  sheet doesn't say what to do when every version has one. This is what the last review of facts-8 asked to
  fix. facts-7 and facts-9 have the same fault, and their reviewers approved.

A sheet that is true but conflicts with the interface, or leaves out an exception, does harm. With tests for these
two cases the gain would have been smaller.

## Tests and sheet

- No test was taken out. The reference passes 8/8 and 10/10, the naive server 8/8 and 0/10.
- The naive server isn't what `today` scores against: the planner found 8 of the 10 rules by itself.
- Two examples left the sheet before the freeze, because they happened to be a test's own case
  ([facts-review.md](facts-review.md)).
- The sheet's author checked every quote. The session that ran the builds then looked up 25 of the quotes and
  figures on 15 of the pages with a script and found them all. It didn't judge again whether each source carries its rule.

## Limits

- Three builds a way, one idea, and one plan that all six share. Another plan could miss other rules, and the
  gain depends on what the plan misses.
- The gain rests on 2 of the 10 rules. The sheet's author read rules.md, so the sheet holds every tested
  rule: this is an upper bound, on purpose. The author also saw the planner's notes, and was asked to put first
  what they lack or have wrong. Both failing rules are among the sheet's first four.
- `today` ran first and `facts` about 20 minutes later, not side by side.
- Each build had its own `/tmp` and couldn't see this repository, the tests or the other builds' files, but the
  builds of a way shared the network and process space. today-4 and today-6 both used port 18931, today-5 and
  today-6 port 8099, facts-8 and facts-9 port 8099, and five of the six ran `pkill -f` on a pattern that also matches a
  neighbour's server. No build met a busy port. Scoring ran alone, one build at a time.
- Audit: every tool call and result was searched for the hidden tests, the other way's sheet, this repository
  and its issues. There was none, and no build looked anything up on the web.
- today-1 to today-3 don't count and have no result: they stopped in the runner's own first `git commit`,
  before an agent ran, because `box.sh` hid this container's commit signing. `box.sh` was corrected and hashed
  again before the first build.

## Files

[idea.txt](idea.txt), [contract.md](contract.md) (the interface), [rules.md](rules.md) (tested rules and sources),
[facts.md](facts.md), [facts-review.md](facts-review.md), [already-planned.md](already-planned.md), `tests/`,
`reference/`, [runs.txt](runs.txt), `plan/` (the plan and the slice every builder got), `pilot.py` and `box.sh` (the
runner), and `builds/*/score.json` and `result.json`. `frozen.sha256` holds the hashes from before the first
build; `sha256sum -c frozen.sha256` in this folder checks them.
