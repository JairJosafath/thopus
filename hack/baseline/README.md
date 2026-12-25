# The baseline: ten ideas and a tiny one

Does a change make the planner better, or only its plans bigger? This command
gives thopus's own planner the same eleven ideas each time, scores the plans
and writes a table (#820). `make check` and CI never call a model: their tests
use thopus's stand-in planner and a stand-in judge.

```sh
go run ./hack/baseline                                      # say what a run does and costs; runs nothing
go run ./hack/baseline -spend -out hack/baseline/results/2027-01-31-abc1234
go run ./hack/baseline -table hack/baseline/results/2026-12-25-d863c74   # a saved table; free
```

A whole run costs about $9 to $11 at list prices and takes about 5 minutes. It uses
the Claude Code login the machine has and reads no credential itself. It starts nothing
more once `-max-usd` (15) may be spent. Every plan and score is saved at once,
so the same command goes on where a stopped run ended.

## Compare a step with the one before

```sh
go run ./hack/baseline -spend -out hack/baseline/results/<date>-<commit> \
  -before hack/baseline/results/2026-12-25-d863c74
```

This adds a table of old → new, and exits 1 when the tiny idea has more parts,
notes, files or questions than in any run before. It refuses to compare results with
another judge, other instructions or another checklist. Then score the
old plans again the new way first, for about $1.50:

```sh
go run ./hack/baseline -spend -plans <old results> -out <old results>-rescored
```

Two baselines of 20 plans differ by chance. From the spread between runs we
expect up to about 6 points in the notes and 3 in the whole plan, 19 times out
of 20. A smaller step shows nothing; run more (`-runs 4`).

## What it measures

| Column | How |
| --- | --- |
| In the notes, whole plan | A second model grades each point of the idea's checklist yes (1), partly (½) or no, for `plan/context/` alone and for the whole plan |
| Facts wrong | A fresh reader lists statements about the world that are false or contradict the plan |
| Parts, issues, notes, files | Counted from the plan's files |
| Questions | `needs-input.md`, plus the questions the reader finds in the plan |
| Cost, minutes | What Claude Code reports for the planning |

- **The planner is the real one:** `cmd/thopus-agent` with role `plan`, on the
  workspace `model.ProblemWorkspaceFiles` writes, with the catalog, the test
  environment and the planner's model of `dist/chart/values.yaml`. One round: a
  refused plan is counted, not sent back.
- **It is no sandbox,** so Claude Code keeps its permission checks
  (`--permission-mode auto`), and your own settings, plugins and MCP servers
  stay out.
- **The judge is blind.** It gets the idea, the plan and the checklist, and
  nothing about the version, the date or another plan. It has no tools.
- **It has to quote.** A grade whose quote isn't in the plan counts as no.
- **It is checked on itself.** One plan of each idea is scored twice, and the
  table says how much moved.

The ideas and checklists are in [ideas.json](ideas.json). Changing one makes
its older results incomparable, and the command says so. Results hold the
plans in full: read them before you commit them.

## Today's planner, 25 December 2026

The [table](results/2026-12-25-d863c74.md) and its
[plans and scores](results/2026-12-25-d863c74.json), beside the
[first baseline](https://github.com/JairJosafath/thopus/issues/799):

| | First baseline (`c4f5c6f`) | Now (`d863c74`) |
| --- | --- | --- |
| In the notes | 37% | 33% |
| Whole plan | 54% | 52% |
| Notes per run | 1.2 | 1.4 |
| Plans that passed thopus's check | 20 of 20 | 22 of 22 |
| Runs that asked something | 0 of 20 | 0 of 22 |
| Facts a reader finds wrong | not measured | 1 in 22 plans |
| Cost of a plan | $0.31 to $0.49 | $0.17 to $0.45 |

| Idea, run 1 / run 2 | Notes, first | Notes, now | Whole plan, first | Whole plan, now |
| --- | --- | --- | --- | --- |
| Vulnerability response | 62 / 62 | 44 / 50 | 69 / 69 | 50 / 56 |
| Live sports | 25 / 31 | 41 / 31 | 44 / 38 | 56 / 50 |
| Real-time fact checker | 19 / 31 | 38 / 44 | 31 / 41 | 38 / 44 |
| Bill splitter | 70 / 0 | 0 / 0 | 90 / 90 | 90 / 90 |
| Greenhouse control | 25 / 19 | 50 / 31 | 50 / 44 | 56 / 56 |
| Restaurant payroll | 56 / 31 | 28 / 31 | 75 / 31 | 31 / 38 |
| Flood strategy game | 61 / 68 | 75 / 64 | 82 / 82 | 79 / 71 |
| Dig recorder | 38 / 44 | 38 / 0 | 50 / 44 | 56 / 44 |
| Clean-energy batch jobs | 19 / 12 | 25 / 31 | 25 / 47 | 44 / 31 |
| Blood bank | 39 / 33 | 19 / 22 | 44 / 39 | 25 / 28 |
| Countdown (tiny) | | 0 / 0 | | 92 / 100 |

**Why they differ.** Not because the planner changed: its guide and prompt are
the same at both commits, as is its model. Two things did:

- **The judge.** We gave the new judge the old notes of run 1, which the first
  baseline's pages print. The first judge gave them 41% on average, the new one
  [37%](results/2026-12-25-c4f5c6f-notes.json). It is about 4 points stricter
  on the same text, as much as the whole fall in the notes. The old plans
  weren't kept in full, so the same can't be shown for the whole plan.
- **Chance.** The same planner writes no notes at all in one run of the dig
  recorder and scores 38% in the other. The old blood bank notes had rules for
  plasma and platelets; both new ones have red cells only.

So the first baseline's numbers are history, and `2026-12-25-d863c74` is what
the next step compares with.

**How steady the scoring is.** Of 160 grades given twice, 147 were the same. A
plan's percentage moved by 3 points in the notes and 2 in the whole plan.

**Does the reader see anything?** One wrong fact in 22 plans is very few, so we
[planted](results/2026-12-25-control-planted.json) six false facts and three
questions in three plans. It found all nine, and listed one correct line as
wrong while saying it was fine. The planted ones were plain, and the reader
is a model without sources: read a low number as "nothing obvious", not as
"correct".

**The checklists.** The first lists were written by the model that ran the
first test. For three ideas a fresh agent, which had not seen them, wrote its
own from the idea alone. By our count 6 (greenhouse), 5 (payroll) and all 8
(blood bank) of its eight points ask, in part or whole, what the first list
asks. New are, for example, heating against open vents, shifts past midnight
and one worker with several rates. The plans cover
less of its lists:

| Idea, whole plan | First list | Second list |
| --- | --- | --- |
| Greenhouse control | 56% | 38% |
| Restaurant payroll | 34% | 31% |
| Blood bank | 26% | 16% |

So a percentage says as much about the list as about the plan: compare it only with
itself. **Still open:** a person from the field has read none of these lists.

**The tiny idea** is the measure of "simple stays simple" (R1 of #799), taken on
`main` before #809. Both runs gave 1 part, 1 issue, no note, 4 files and no
question, for $0.30 and $0.31. `-before` holds later steps to it.
