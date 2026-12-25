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

## What came out

On 2026-12-25, with the planner's default model reading and `claude-sonnet-5-5` comparing:

| | Deposit, three runs | Control | Game | Cost |
| --- | --- | --- | --- | --- |
| [First text](results/2026-12-25-first.md) | 17, **15**, 15 of 20 | 9 of 20 | failed | $1.53 |
| [Answers in JSON](results/2026-12-25-json.md), the text in use | 15, **14**, 13 of 20 | 6 of 20 | 13 of 21 | $1.63 |

- **The bar is met:** 14 of 20 in the median, where 11 was asked, and 6 on the control.
- **The control isn't 0.** Some findings on it are about something the correction left open. The judge also
  counted a few it called different in the same sentence, so take one or two off each number. All
  14 of the median run were read again by hand: 13 tell the same failure, and M18 tells half of it.
- **What no run of the text in use found:** rule-1 and rule-2 give a penalty the road to court leaves out (M02), the sums skip
  deductions (M10), no last day for court (M16), nobody who checks the texts (M19), and nothing
  that checks the home is in England (M20). M10 was missed by all six runs: a reader finds what clashes better than what is absent.
- **The first text lost a paid reading** to a colon in a YAML story. The answer is JSON since. Only the
  form was changed.
- One reading takes about a minute and $0.30.

```sh
go run ./hack/reader                        # says what a run does; free
go run ./hack/reader -spend -out hack/reader/results/<date>-<what>
```
