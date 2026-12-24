# Compare Agents and judge their work

Before you give all your work to another model, find out on your own code whether it
does better. Two kinds of object answer that with numbers:

- A **Benchmark** gives the same work to two or more Agents, several times, and compares
  how often it was approved, how long it took and what it cost. It merges nothing.
- A **Scorer** has an Agent read finished work against criteria that you write, and
  counts how often each is met.

Use a Benchmark once, before you change an Agent. Keep a Scorer running, to see whether
the work gets better or worse.

> [!WARNING]
> Both run agents, which costs money. Two variants, two goals and three repetitions are
> twelve Tasks, each with an implementer and a reviewer. The budget counts what the runs
> report, so [give a price](models.md#give-a-model-a-price) to a model that isn't Claude's.

## What you need

- A Unit whose Crew works, such as `orders-cli` of
  [Build an app by hand](../getting-started/first-app.md), in the project `webshop`.
- The Agents to compare. [Models and
  providers](models.md#send-some-issues-to-another-agent) makes `implementer-strong`,
  which this page compares with the chart's `implementer`.

## Compare two Agents

1. Take the commit that every Task starts from, so that all have the same work. This
   prints the head of `main`, with [the port to Gitea
   open](../getting-started/first-app.md#3-the-model-and-the-crew). For a repository on
   another Git host, put its address there:

   ```bash
   git ls-remote http://localhost:3000/webshop/orders-cli refs/heads/main
   ```

2. Write the Benchmark, with that commit in `base`. Both variants have the same reviewer,
   so only the implementer differs:

   ```yaml {filename="benchmark.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Benchmark
   metadata:
     name: implementer-models
     namespace: webshop
   spec:
     unitRef:
       name: orders-cli
     base: "0000000000000000000000000000000000000000"
     goals:
       - goal: |-
           Add `orders-cli average`, which reads lines of `QUANTITY PRICE` and
           prints the average price of an item with two decimals. Test it with
           an empty input too.
       - goal: |-
           Add `orders-cli largest`, which reads lines of `QUANTITY PRICE` and
           prints the line with the highest total. Test it with an empty input too.
     variants:
       - name: today
         implementerRef: {name: implementer}
         reviewerRef: {name: reviewer}
       - name: strong
         implementerRef: {name: implementer-strong}
         reviewerRef: {name: reviewer}
     repetitions: 3
     parallel: 2
     budgetUSD: 30
   ```

   Choose goals like your real work. A goal can also be an issue of the repository:
   write `- issue: 12` in place of `goal`.

3. Start it:

   ```bash
   kubectl apply -f benchmark.yaml
   ```

Its Tasks open pull requests on the repository like any other. When one is approved, or
has failed, the Benchmark closes the pull request and deletes the branch. The Crew's own
work goes on beside it.

| Field | Default | Limits |
| --- | --- | --- |
| `goals` | required | 1 to 10 |
| `variants` | required | 2 to 4, with names of at most 16 characters. One without `reviewerRef` reviews its own work. |
| `repetitions` | 3 | 1 to 5 |
| `parallel` | 1 | 1 to 5 Tasks at a time |
| `budgetUSD` | required | past it, no Task starts |

A Benchmark can't be changed once it exists. To compare something else, make a new one.
With [the UI's actions](ui.md#turn-on-more-actions) on, a Unit's page can start one too.

### Read the result

```bash
kubectl -n webshop get benchmark implementer-models
kubectl -n webshop get benchmark implementer-models \
  -o jsonpath='{.status.comparison}{"\n"}'
```

`DONE` turns True, with the reason `Finished`. The second command answers with a sentence,
as in this example output:

```console
No clear difference at 12 finished runs: the 95% intervals overlap.
```

The numbers of each variant are in `status.variants`, and on the Benchmark's page in the
UI:

![A Benchmark's page: the variant implementer had 4 of 6 runs approved, at 1.42 dollars and 31 minutes; the variant reviewer-model had 5 of 6, at 2.31 dollars and 26 minutes. The sentence above the table says there is no clear difference.](images/benchmark.webp "One more approval of six is not a difference yet: the ranges, 30 to 90% and 44 to 97%, overlap. Demo data, which says nothing about real models.")

Every number has a range, its 95% interval: where the true value probably lies. While the
ranges of two variants overlap, the Benchmark calls neither better, and neither should
you. Run more repetitions, or take goals that differ more. It compares time, cost and
tokens only from six finished Tasks for each variant, such as two goals three times.

| Reason | What it means |
| --- | --- |
| `Running` | Tasks still run. |
| `Finished` | All Tasks ended. |
| `OverBudget` | The budget was spent first. The numbers are of what finished. |
| `UnitNotFound` | `unitRef` names no Unit of this project. |
| `IssueUnreadable` | An issue in `goals` doesn't exist or can't be read. |

## Judge finished work

1. Write the criteria as statements that are true of good work. This Scorer judges every
   change that merges in the project:

   ```yaml {filename="scorer.yaml"}
   apiVersion: factory.thopus.io/v1beta1
   kind: Scorer
   metadata:
     name: tests-and-why
     namespace: webshop
   spec:
     criteria:
       - The change has a test that fails without it.
       - The pull request's description says why the change is made, not only what it does.
     judgeRef:
       name: reviewer
     select:
       kinds: [Implement]
       phases: [Merged]
     maxPerDay: 20
     budgetUSD: 5
   ```

2. Apply it:

   ```bash
   kubectl apply -f scorer.yaml
   ```

It judges work that finishes from now on, not what is there already. The judge reads the
change and writes nothing to the repository.

| Field | Default | What it does |
| --- | --- | --- |
| `select.units` | all of the project | Judge only these Units |
| `samplePercent` | 100 | Judge this share of the work; 0 pauses the Scorer |
| `maxPerDay` | 50 | At most this many judge runs a day |
| `budgetUSD` | no limit | At most this many dollars a day |

### Read the verdicts

```bash
kubectl -n webshop get scorer tests-and-why
kubectl -n webshop get scorer tests-and-why -o jsonpath='{.status.criteria}{"\n"}'
```

Each criterion counts `pass`, `fail` and `unclear`. A criterion that is often unclear is
worded too vaguely. In the UI, *What the Scorers found*, under *Cost & performance*, splits
the counts by the implementer's model.

If it isn't Ready, the reason says why: `JudgeNotFound` (the Agent in `judgeRef` doesn't
exist), `Paused`, or `DailyCapReached` and `BudgetReached`, which end with the UTC day.

### Have it propose a fix

With `improve`, a criterion that keeps failing files an issue that proposes what to tell the
agents. You or the triager decide about it, as about any proposal. This files one when 3 of
the last 10 judged changes of one harness and model fail:

```bash
kubectl -n webshop patch scorer tests-and-why --type merge \
  -p '{"spec":{"improve":{"failures":3,"window":10}}}'
```

## Use both together

List Scorers in the Benchmark's `spec.scorerRefs`, before you create it. The result then
also says how often each variant met each criterion. The Benchmark waits for them: a Scorer
that has reached its limit for the day, or whose judge is missing, keeps the pull requests
open and `DONE` False until it goes on.

## Next steps

- [Send some issues to another Agent](models.md#send-some-issues-to-another-agent), to give
  the better one the work it is better at.
- [Get better results](better-results.md), when no Agent does well: the issue or the
  repository's guide may be the cause.
- [Control cost](../operate/cost.md), to compare with your real work.
- Every field: [Benchmark](../../config/crd/bases/factory.thopus.io_benchmarks.yaml) and
  [Scorer](../../config/crd/bases/factory.thopus.io_scorers.yaml).
