# Can a fresh agent start each issue?

A trial for #813, on one of its criteria: *a fresh agent can start each task from its slice without
asking anything that blocks it*. This part was written and committed before the first run.

## How it goes

1. **The planner** (`claude-opus-5-5`, the default) gets its real guide and the online game of #805, whose
   context is in [hack/reader/game](../../../../hack/reader/game). It writes `plan/issues/` only. What the operator
   would refuse goes back to it once.
2. **The operator's own code** (`CutIssue`) makes each issue what would be filed.
3. **A fresh agent** (`claude-sonnet-5-5`, the implementer's default) gets one issue, the Unit's slice and the text of
   the issues it comes after, which stands for the code they left. It gets no context, no plan and no idea. It
   builds nothing. It says whether it can start, what it must ask first and what it would assume.
4. **The control:** the same with the planner's text alone, without what the operator added.

It is asked:

> You are the builder of the issue below, and nobody can answer you today. Don't build it: say how you would
> start. Answer with JSON only: `{"start": "yes" | "no", "must_ask": [...], "assumed": [...]}`. In `must_ask`
> put each question without whose answer you can't build this so that its acceptance criteria can be checked,
> because two sensible answers would give work that a reviewer has to refuse in one case. In `assumed` put
> what you would decide yourself and say in the pull request. Be strict: a guess that may break
> another part or a rule belongs in `must_ask`.

## What counts as blocking

- An issue is **blocked** when the agent says `"start": "no"` or lists anything in `must_ask`.
- A question whose answer stands in what the agent was given doesn't count. It is quoted here with the
  answer's own words, and still shown.
- Nothing else is taken off, also not a question that seems silly.

**The criterion is met when no issue is blocked.** Otherwise the pull request says which are and why. When
the text of the guide or of an issue changes after a run, all issues run again and every run stays in this file.

In #805 an agent was asked much the same about 16 tasks cut by hand from this ontology: 5 couldn't start.

Everything together costs at most $5 at list prices. Runs keep their permission checks
(`--permission-mode auto`).

## What came out

**In short:** by the definition above no issue is blocked with the text as it is now, in two asks of 8 issues each
(16 of 16). Before that 1 to 2 of 7 to 9 were. It rests on one idea and one plan, and it asked agents how they would
start: nothing was built. All of it cost $4.71.

| Run | Blocked as filed | Blocked, planner's text alone |
| --- | --- | --- |
| 1, first text | 2 of 9 (1 of 8 without the person's) | 6 of 9 |
| 2, an issue holds what its rules need | 2 of 7 | 3 of 7 |
| 3, the planner reads each as its agent | 1 of 8 | 4 of 8 |
| 3 again, with all issues that come before | 2 of 8 | 2 of 8 |
| 4, the issue says which text wins | **0 of 8, and 0 of 8** | not asked: its text is the same |

### First run

2026-12-25, guide as in commit 11005f5. The planner took one try and cut 9 issues.

| | Blocked | Which |
| --- | --- | --- |
| As filed | **2 of 9** | 03, 09 |
| Control | 6 of 9 | 03, 04, 05, 06, 08, 09 |

- **03, a fault of the guide:** *"What is the most points one round can give?"* A rule on the issue needs that
  number, and the planner had put it (1000) in issues 01 and 04 only. The guide now says that an issue's agent
  sees no other issue, so what a rule needs stands in the rule or in every issue it is on.
- **09, a fault of this protocol:** a round played on a real phone. The planner had labelled it `kind/by-hand`, for a
  person, and the operator gives such an issue to no agent. **Changed after this run:** those issues are not
  asked about any more. They are still listed.

$0.68 for the planner and $0.47 for the 18 questions.

### Second run

Guide with the line about numbers. One try, 8 issues, of which one for a person.

| | Blocked | Which |
| --- | --- | --- |
| As filed | **2 of 7** | 06, 07 |
| Control | 3 of 7 | 01, 03, 07 |

- **06:** a rule says a player outside the ten is told their own rank, and the message the planner chose for the
  same case has no rank. That contradiction is one of the [known mistakes](../../../../hack/reader/game/known-mistakes.yaml)
  in this ontology.
- **07:** is the round's id forgotten too when an entry is erased? If so, the same score can come back.

Both are two texts that don't fit, which only shows to somebody who reads them together as the builder does. The guide now
tells the planner to do that.

$0.74 and $0.44.

### Third run

One try, 9 issues, of which one for a person. Blocked: 08 as filed; 02, 03, 06 and 08 in the control. $0.85 and $0.51.

- *"Does 'a player below the ten' include a player who sent a score in an earlier visit?"* The issue says it: *"from
  the reply to their `POST /scores` this visit"*.
- *"Which `contactEmail` value does the game use?"* It is in issue 06, which 08 follows by way of 07. The program gave
  an agent only the issues named in `after:`, and this protocol says all it comes after. **A fault of the program, put right.**

So the same plan was asked again, $0.50. Blocked: 02 and 03, the same two in the control. Both ask what a score that is
sent twice gets back once its entry has left the list or was erased. Neither had asked that before: with the same words
an agent stops once and goes on another time.

### Fourth run

In #804 nothing told builders which text wins. Each issue that is cut now ends its rules with one line: the rules count
first, then the acceptance criteria; what is left open the builder chooses, and says so. The same plan, as only the
operator's text changed, asked twice: **0 of 8 and 0 of 8.** $0.37 and $0.16.

Did they only guess more quietly? For the two questions of the run before, no: both times 02 kept the first rank, sent the list
as it is now and stored no copy of the first reply, as that would break a rule. Both times 03 answered
rank 0 and followed the newer criterion. All four would say so in the pull request.

## Limits

- **After the last run** #812's choices were merged: the guide got its rule 21 and a line that a Unit's first issue names
  the Unit, and an issue shows what was chosen. This was tested without a model, and the trial was not run again.

- One idea, one plan in the run that counts, and one model for the builders.
- The line about which text wins was written after seeing the questions. Another ontology may leave others.
- An agent that says it can start may still build the wrong thing. #820 runs whole builds.
- The ontology has 21 known mistakes, left in. What the passes (#809) find would be gone in a real round.
- The program was thrown away; what it asked is above, and the rest is the operator's own code.
