# Can a fresh agent start each issue?

A trial for #813, on one of its criteria: *a fresh agent can start each task from its slice without
asking anything that blocks it*. This part was written and committed before the first run.

## How it goes

1. **The planner** (`claude-opus-5-5`, the default) gets its real guide and the online game of #805, whose
   context is in [hack/reader/game](../../../hack/reader/game). It writes `plan/issues/` only. What the operator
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
