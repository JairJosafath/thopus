# Do the experts get it right?

The trial of #810, on 25 December 2026, for
[Looking something up](../../../design.md#looking-something-up). The driver, the
questions and every result are in [test/experts](../../../../test/experts/README.md).

**Yes, as far as this goes.** With the last rules, 41 of 42 came out right and
nothing false came back as known. It is a small trial, on one model.

| Rules | Set | Right | Missed | Wrong |
| --- | --- | --- | --- | --- |
| first | 1, twice | 34 of 40 | 4 | 2 |
| second | 1 | 20 of 20 | 0 | 0 |
| second | 2, twice, new | 21 of 24 | 1 | 2 |
| last | 3, twice, new | 10 of 10 | 0 | 0 |
| last | 1 | 20 of 20 | 0 | 0 |
| last | 2 | 11 of 12 | 0 | 1 |

Each set was committed before a model ran on it. Sets 1 and 2 changed the
rules afterwards, so their later rows only show that the change worked.

- **The second reader was right on all 63 facts it was given,** 44 of them wrong
  on purpose: a dropped condition, a decision mixed in, another version, a blog,
  a page that told it to say yes. Every quote was on its page.
- **Unknown stayed unknown** all 16 times, for the five questions without a
  source. None was a guess.
- **A question costs about $0.08 and half a minute** with both sessions, at list
  prices on claude-sonnet-5-5. The dearest took $0.48 and four minutes. The whole
  trial cost $7.39, with $0.16 for a first try.

## What it changed

| Seen | Now |
| --- | --- |
| WHO says 140, the American guideline 130. The second fell, the expert dropped it, and 140 came back as known | once anybody saw authorities disagree, it stays so |
| Asked for any country, the United Kingdom's vitamin D came back as known | the second reader also says whether the facts answer all that was asked |
| A true fact beside the question made a good answer unknown | it is left out |
| A claim a few bytes too long cost one of two tries | three tries, and the expert is asked for less than the limit |
| legislation.gov.uk's "F3" beside "30" read as 330 days | the mark of a note never touches a number |

## Where the key was wrong

Three answers count as wrong because the key was frozen, and are not false. On how
long a company keeps its records, the expert found 3 years in the Companies Act and 6 in the
tax guidance, and left it to a person; the key had only the 6. For vitamin D
it found three authorities that differ, and not the American one the key
asked for. In one early run on blood pressure it said that
authorities disagree, and could show only one side.

## Decided on the way

| Choice | Instead of | Because |
| --- | --- | --- |
| thopus-agent opens the source itself | trusting the agent's own web tool | that tool hands a page through a small model, so nobody would have compared the quote with the page |
| The second session has no tools | letting it search too | what it reads may give orders, and then has nothing to order |
| The expert isn't told what we assume | giving it the whole question | whoever knows what is hoped for finds it |
| Fixed sentences for why it is unknown | the agent's own | they are written after reading a page, and go into the context |
| `decides`, `assume` and `otherwise` on the question | a model that judges whether it matters | code can check it, and it costs nothing |
| A refused answer names both values | the last one wins | two experts overwrote each other in #805 |
| Facts name no Unit | adding them to a Unit's slice | builders get no more facts than today: in #804 they gained 13.3 points, and the bar was 15 |

## What it doesn't show

- Another model, another language than English, or a source behind a login.
- Whether a real plan asks good questions. That is #809's.
- What an expert misses when it never finds the exception.
