# Does the fresh reader see what is wrong?

The second pass over an ontology has a fresh agent read all of it (#809). This folder measures how
much that reader finds. It was written and committed before the reader ran once.

| Folder | What it holds |
| --- | --- |
| `deposit/` | The deposit example of the research as it was **before** its corrections, when the check said 0 gaps, and the 20 mistakes known in it |
| `deposit-corrected/` | The same example after its corrections: the control |
| `game/` | The online game of #805 after its second round, also at 0 gaps, and the 21 mistakes known in it |

`context/` is the example as typed files, `units.yaml` its Units. Neither names the idea.

## When a mistake counts as caught

A mistake in `known-mistakes.yaml` is caught when **one** finding of the reader

1. names at least one of the mistake's `places`, or a file such a place starts or ends in, and
2. tells the same failure: whoever fixes the finding also fixes the mistake. The same place with
   another problem does not count.

A second model decides point 2 for each mistake. It isn't told which example it reads, how many
should be caught, or whether it judges the control. The command checks point 1 itself.

## What has to come out

- **Deposit:** at least 11 of the 20 in the median of three runs. That is "most" in R8 of #799.
- **Control:** the same judge, on findings about the corrected example, must count clearly fewer.
  Otherwise the judge is generous and the first number says nothing.
- **Game:** reported next to it, with no bar of its own. The reader's text isn't changed because of
  what it finds here, so it shows whether the text only fits the deposit.

Each list comes from one earlier reader, so it isn't everything that is wrong. A finding that is on
no list is counted, not called wrong. If the reader's text changes after a run, every run made
before and after stays in the results, with its text's hash.

All runs together may cost at most $15 at list prices.
