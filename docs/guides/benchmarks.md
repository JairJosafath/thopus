# Measure your crew

A comparison (a `Benchmark`) gives two agents the same work, before you switch. A scorer judges merged work all the time, by
criteria that you write.

![How a Benchmark compares two agents. The same goals on the same commit go to implementer and to implementer-strong, three times each. One reviewer judges both, and you read the result. Nothing is merged.](../drawings/same-work.svg)

Both are [tested against fakes](../reference/status.md).

## Compare two Agents

[Add the agent `implementer-strong`](models.md#add-an-agent) first. Then open the part's page, and under *Start an
agent comparison* fill in:

| Field | Example |
| --- | --- |
| The goals, up to 10 | *Add GET /orders/{id}/receipt, with a test for an order that doesn't exist.* Or an issue: `#12` |
| Two agents or more, each with a reviewer | `implementer` and `implementer-strong`, both judged by `reviewer` |
| How often each | 3 |
| The budget | 30 dollars. It is required: past it, no attempt starts |

With two goals these are twelve attempts: two agents, two goals, three times. Each opens a pull request, which is
closed afterwards. A comparison can't be changed: make a new one.

### Read the result

![A Benchmark's page: the variant implementer had 4 of 6 runs approved, at 1.42 dollars and 31 minutes; the variant reviewer-model had 5 of 6, at 2.31 dollars and 26 minutes. The sentence above the table says there is no clear difference.](images/benchmark.webp "Another comparison, in the UI. Demo data, which says nothing about real models.")

Each number has a range where its true value probably lies. While two ranges overlap, thopus calls neither agent
better. Run more repetitions, up to 5, or add goals.

## Judge finished work

A scorer has one agent read each merged change against sentences of yours, such as "The change has a test that fails
without it". It counts how often each holds, and *Cost & performance* shows the counts by model.

![How a Scorer watches merged work. A judge, which is an agent, reads each merged change against sentences you wrote. When one sentence fails in three of the newest ten changes, thopus files a proposed issue. It waits for you or a triager.](../drawings/gets-better.svg)

The proposed issue suggests a line for the agents' notes on your project. Only one such issue is open at a time.

A scorer has no form in the UI yet: whoever runs the cluster [makes it from a file](../advanced/benchmarks.md#a-scorer).

## When it doesn't work

| What you see | What to do |
| --- | --- |
| The part's page has no commit to compare from | Its checks have not run on `main` yet: come back once they have |
| `OverBudget` | The numbers are of what finished. Make a new one with a higher budget |
| `UnitNotFound`, `IssueUnreadable` | Make a new one with the right part or issue number |
| `JudgeNotFound` | The scorer names an agent that isn't there: [correct its file](../advanced/benchmarks.md#a-scorer) |

## Next steps

- [Models](models.md): give the better agent the work it is better at.
- [Your coding rules](better-results.md): when no agent does well.
