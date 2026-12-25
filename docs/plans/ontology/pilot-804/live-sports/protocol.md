# The pilot of #804: do true facts make agents build better software?

Written before the first build. 2026-12-25.

**Question.** A builder that also gets a sheet with the true facts about the problem: does its software do more of what the problem needs?

| | |
| --- | --- |
| Ideas | Vulnerability response, live sports, beekeeper. The held-out ideas stay unseen for the 72-build follow-up |
| Builds | 3 ideas x 3 runs x 2 ways = 18 |
| Way A, today | The idea, the interface and the context that today's planner writes |
| Way B, facts | The same, from the same plan, plus the fact sheet |
| Builder | thopus's own agent program (`thopus-agent`) with its implement, check, review and fix steps, at most 3 rounds, from the same template |
| Hidden tests | Per idea, about 8 of ordinary behaviour and about 10 of domain behaviour that neither the idea nor the interface states. Black box, over HTTP |

**Who writes what.** One agent per idea writes the interface, the tests and the rules behind them, with a source for each rule, without seeing an ontology of the idea. A second agent, which doesn't see the tests, opens the sources, corrects the rules and writes the fact sheet: those rules in general words, and others that matter as much. So the sheet is as good as knowledge can get. This is an upper bound on purpose: if this doesn't help, what an engine finds by itself won't.

**Frozen.** Tests, interfaces and sheets are hashed, and the hashes stand in the issue before the first build. A test that turns out to be broken, not merely hard, is taken out for both ways, and the report says so.

**Measured.** First: the share of hidden domain tests passed, B minus A, averaged over the ideas. Then: ordinary tests, cost, time, lines of code, rounds, and failures that a wrong fact in the sheet caused.

**Decided beforehand.** Under 15 points gain: stop feeding builders more facts, and use the engine for scope and steering only. 15 or more: the 72-build follow-up is worth asking for.

**Money.** The estimate was $5 to $15 a build. The first pair measures it. The cap is $270 at list prices for the 18 builds. If the first pair costs more than $15 a build, the rest waits for the owner.

**Fairness.** Builders work in a folder of their own, are told nothing of the test, and what they opened is checked afterwards. A builder that found the tests or the other way's sheet doesn't count.

**Order, decided 2026-12-25 before any build was scored.** Everything is frozen first, the sheet included. Then only the three `today` builds of each idea run, side by side; they are scored, audited and reported with the room left per rule. The `facts` builds wait for the orchestrator's word: the gain can't exceed what `today` leaves, so if `today` averages over 85% of the domain tests across the ideas, 15 points are out of reach and the other nine builds buy nothing. Tests, sheet and the 15-point rule stay as they are, and nobody changes the sheet after seeing a `today` result. The report also gives, as a second number, the gain on the rules the plan didn't hold (`already-planned.md`).

**Isolation, same date.** Builds start through `box.sh`, which gives each an empty `/tmp` and hides the session's logs. For live sports, `today` and `facts` 1 to 3 had started without it; they were stopped after about a minute, unscored and unread, and `today` starts again at number 4.
