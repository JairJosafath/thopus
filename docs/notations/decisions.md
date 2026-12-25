# DMN: the decisions

A DMN decision table shows the rules of one decision: each row is a rule, with what it needs on the left and what follows on the right.

![A decision of the deposit example, as a DMN decision table](pictures/decisions.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `name` | The table says which decision it is. |
| `hit-policy` | U, A, P, F, C, O or R. With P and O the values of the output are listed, the most important first. |
| `clauses` | At least one input, one output and one rule, each with a name of its own. |
| `entries` | Every cell is filled, in S-FEEL; `-` is any value. |
| `values` | Only values that the input or output can have. |
| `overlap` | With U no two rules hold at once; with A they say the same when they do. |
| `complete` | With U, A, P and F some rule holds in every case. |
| `rules` | No rule that never holds. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## Styling

| What | Looks like |
| --- | --- |
| Name | In a box on the top left edge of the table |
| Hit policy | A letter in the top left cell |
| Double lines | Between inputs and outputs, before the notes, and under the headings |
| Inputs, outputs | Blue and pink headings, as in the standard's own examples |
| Rules | Rows, numbered from 1; words in italics, tests of numbers not |
| Legend | None; the hit policy is written out under the table |

## Source

[DMN 1.5](https://www.omg.org/spec/DMN/1.5/PDF), OMG formal/24-01-01, clause 8.2.

The check goes through every case that the table can tell apart, so an overlap or a hole at exactly 30 days is found. DMN allows an incomplete table; we don't, because the hole is a question for the ontology.

## Wrong

![A wrong example](pictures/decisions-wrong.svg)

At exactly 30 days both rules hold, and nothing says what happens before 0 or
after 60.
