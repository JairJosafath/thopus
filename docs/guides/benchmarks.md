# Compare Agents and judge their work

Two kinds help you decide by numbers which model, harness or approach works
best on your code:

- A **Benchmark** gives the same work to two or more Agents, several times,
  and compares how often it was approved, how long it took and what it cost.
  Nothing it makes is merged.
- A **Scorer** has a judge Agent read finished work against criteria you
  write, and counts how often each is met.

Use a Benchmark before you change an Agent. Use a Scorer all the time, to see
whether the work gets better or worse.

> [!WARNING]
> Both run agents, which costs money. Two variants, two goals and three
> repetitions are twelve Tasks, each with an implementer and a reviewer. Set
> `budgetUSD`. It counts what the runs report, so
> [give a price](models.md#give-a-model-a-price) to a model that isn't
> Claude's.

## What you need

- A project with a Unit whose Crew works, such as `orders-cli` of
  [Your first app](../getting-started/first-app.md), in namespace `webshop`.
- The Agents to compare. [Choose models and providers](models.md) says how to
  make one.

## Compare two Agents

1. Take the commit to start from. Every Task starts from it, so that all have
   the same work. This reads the head of `main`; the address of the repository
   is in the Unit's status:

   ```bash
   git ls-remote REPOSITORY-URL refs/heads/main
   ```

2. Write the Benchmark, with that commit in `base`. Here the chart's
   implementer competes with `implementer-strong`, and both have the same
   reviewer ([every
   field](../../config/crd/bases/factory.thopus.io_benchmarks.yaml)):

   ```yaml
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
         implementerRef:
           name: implementer
         reviewerRef:
           name: reviewer
       - name: strong
         implementerRef:
           name: implementer-strong
         reviewerRef:
           name: reviewer
     repetitions: 3
     parallel: 2
     budgetUSD: 30
   ```

   Choose goals like your real work. A goal can also be an issue of the
   repository: write `- issue: 12` in place of `goal`.

3. Save it as `benchmark.yaml` and start it:

   ```bash
   kubectl apply -f benchmark.yaml
   ```

A Benchmark can't be changed once it exists. To compare something else, make
a new one. With [the UI's actions](ui.md#turn-on-more-actions) on, a Unit's
page can start one too.

Its Tasks open pull requests on the repository like any other. When one is
approved, or has failed, the Benchmark closes the pull request and deletes the
branch, once its Scorers are done with it. The Crew's own work goes on beside
it.

| Field | Default | Limits |
| --- | --- | --- |
| `goals` | | 1 to 10 |
| `variants` | | 2 to 4, names of at most 16 characters |
| `repetitions` | 3 | 1 to 5 |
| `parallel` | 1 | 1 to 5 Tasks at a time |
| `budgetUSD` | required | past it, no Task starts |

### Read the result

```bash
kubectl -n webshop get benchmark implementer-models
kubectl -n webshop get benchmark implementer-models -o jsonpath='{.status.comparison}{"\n"}'
```

`DONE` turns True, with the reason `Finished`. `status.variants` has the
numbers of each variant: how much was approved, and the tokens, minutes and
dollars. In the UI, the Benchmark's page shows them side by side.

Every number has a range, its 95% interval. While the ranges of two variants
overlap, the Benchmark doesn't call one better, and neither should you: run
more repetitions, or take goals that differ more. It compares time, cost and
tokens only from six finished Tasks for each variant, such as two goals three
times.

| Reason | What it means |
| --- | --- |
| `Running` | Tasks still run. |
| `Finished` | All Tasks ended. |
| `OverBudget` | The budget was spent first; the numbers are of what finished. |
| `UnitNotFound` | `unitRef` names no Unit of this namespace. |
| `IssueUnreadable` | An issue in `goals` doesn't exist or can't be read. |

## Judge finished work

1. Write the criteria as statements that are true of good work. This Scorer
   judges every change that merges in the project ([every
   field](../../config/crd/bases/factory.thopus.io_scorers.yaml)):

   ```yaml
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
     samplePercent: 100
     maxPerDay: 20
     budgetUSD: 5
   ```

2. Save it as `scorer.yaml` and apply it:

   ```bash
   kubectl apply -f scorer.yaml
   ```

It judges work that finishes from now on, not what is there already. The judge
reads the change and writes nothing to the repository.

| Field | Default | What it does |
| --- | --- | --- |
| `select.units` | all of the project | judge only these Units |
| `samplePercent` | 100 | judge this share of the work; 0 pauses the Scorer |
| `maxPerDay` | 50 | at most so many judge runs a day |
| `budgetUSD` | none | at most so many dollars a day |

### Read the verdicts

```bash
kubectl -n webshop get scorer tests-and-why
kubectl -n webshop get scorer tests-and-why -o jsonpath='{.status.criteria}{"\n"}'
```

Each criterion counts `pass`, `fail` and `unclear`. A criterion that is often
unclear is worded too vaguely. In the UI, *What the Scorers found*, under
*Cost & performance*, splits the counts by the implementer's model.

If it isn't Ready, the reason says why: `JudgeNotFound` (the Agent in
`judgeRef` doesn't exist), `Paused`, or `DailyCapReached` and `BudgetReached`,
which end with the UTC day.

### Have it propose a fix

With `improve`, a criterion that keeps failing files an issue that proposes
what to tell the agents. A person or the triager decides about it, like about
any proposal. This files one when 3 of the last 10 judged changes of one harness
and model fail:

```bash
kubectl -n webshop patch scorer tests-and-why --type merge \
  -p '{"spec":{"improve":{"failures":3,"window":10}}}'
```

## Use both together

A Benchmark can have Scorers judge its Tasks: list them in `spec.scorerRefs`.
The result then says how often each variant met each criterion, beside how
often it was approved. The Benchmark waits for them: a Scorer that has reached
its limit for the day, or whose judge is missing, keeps the pull requests open
and `DONE` False until it goes on.

## What next

- Give the better Agent the work: a [route](models.md#send-some-issues-to-another-agent)
  for some issues, or the Crew's `implementer` for all.
- [Operator pages of the UI](ui.md#5-watch-the-factory)
- [Crews, Agents and Tasks](../concepts/crews.md): the jobs an Agent can have.
