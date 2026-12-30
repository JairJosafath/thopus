# Benchmarks and Scorers from files

For people who know Kubernetes, at your own risk. [Measure your crew](../guides/benchmarks.md) starts a comparison in the UI and says how to
read it. A scorer has no form there yet.

## A comparison from a file

In a clone, find the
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

```sh
kubectl get benchmark implementer-models -n webshop -o jsonpath='{.status.comparison}{"\n"}'
```

## A Scorer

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

With `improve`, it also [proposes a fix](../guides/benchmarks.md#judge-finished-work).
