# Measure your crew

Two objects measure your agents. A `Benchmark` compares agents on the same work, before you switch. A `Scorer`
judges merged work all the time, by criteria that you write.

![How a Benchmark compares two agents. The same goals on the same commit go to implementer and to implementer-strong, three times each. One reviewer judges both, and you read the result. Nothing is merged.](../drawings/same-work.svg)

Both are [tested against fakes](../reference/status.md). The examples use a made-up app, `webshop`.

## Compare two Agents

[Make the agent `implementer-strong`](models.md#send-some-issues-to-another-agent) first. In a clone, find the
commit to start from:

```sh
git ls-remote origin refs/heads/main
```

Put it in `base`:

```yaml {filename="benchmark.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Benchmark
metadata:
  name: implementer-models
  namespace: webshop
spec:
  unitRef: {name: orders-api}
  base: "0000000000000000000000000000000000000000"
  goals:
    - goal: Add GET /orders/{id}/receipt, with a test for an order that doesn't exist.
    - issue: 12        # an issue that exists in the repository; else leave this line out
  variants:
    - name: usual
      implementerRef: {name: implementer}
      reviewerRef: {name: reviewer}     # without it, the implementer reviews itself
    - name: strong
      implementerRef: {name: implementer-strong}
      reviewerRef: {name: reviewer}
  repetitions: 3
  budgetUSD: 30        # required
```

```sh
kubectl apply -f benchmark.yaml
```

With two goals these are twelve attempts: two agents, two goals, three times. Each opens a pull
request, which is closed afterwards.

Past `budgetUSD`, no attempt starts. A Benchmark can't be changed: make a new one.

### Read the result

```sh
kubectl get benchmark implementer-models -n webshop -o jsonpath='{.status.comparison}{"\n"}'
```

```console
No clear difference at 12 finished runs: the 95% intervals overlap.
```

![A Benchmark's page: the variant implementer had 4 of 6 runs approved, at 1.42 dollars and 31 minutes; the variant reviewer-model had 5 of 6, at 2.31 dollars and 26 minutes. The sentence above the table says there is no clear difference.](images/benchmark.webp "Another Benchmark, in the UI. Demo data, which says nothing about real models.")

Each number has a range where its true value probably lies. While two ranges overlap, the Benchmark calls
neither agent better. Run more repetitions, up to 5, or add goals, up to 10.

## Judge finished work

Check every merged change against two sentences:

```yaml {filename="scorer.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Scorer
metadata:
  name: tests-and-why
  namespace: webshop
spec:
  criteria:
    - The change has a test that fails without it.
    - The pull request says why the change is made, not only what it does.
  judgeRef: {name: reviewer}
  select:
    kinds: [Implement]
    phases: [Merged]
  maxPerDay: 20
  budgetUSD: 5         # a day
  improve:
    failures: 3
    window: 10
```

```sh
kubectl apply -f scorer.yaml
kubectl get scorer tests-and-why -n webshop -o jsonpath='{.status.criteria}{"\n"}'   # the counts
```

It judges what merges from now on, and counts `pass`, `fail` and `unclear` for each sentence. *Cost &
performance* in the UI shows the counts by model.

It stops for the day (UTC) at `maxPerDay` or `budgetUSD`, whichever comes first.

### Have it propose a fix

![How a Scorer watches merged work. A judge, which is an agent, reads each merged change against sentences you wrote. When one sentence fails in three of the newest ten changes, thopus files a proposed issue. It waits for you or a triager.](../drawings/gets-better.svg)

With `improve`, the issue proposes a line for the agents' notes on your project. Only one such issue is open at a
time.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `OverBudget` | The numbers are of what finished. Make a new Benchmark with a higher `budgetUSD` |
| `UnitNotFound`, `IssueUnreadable` | Make a new Benchmark with the right `unitRef` or issue number |
| `JudgeNotFound` | Check `judgeRef` |

## Next steps

- [Models](models.md): give the better agent the work it is better at.
- [Your coding rules](better-results.md): when no agent does well.
