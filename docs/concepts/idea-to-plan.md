# From idea to plan

The planner turns your idea into [an ontology](how-thopus-understands.md), and that into parts
and small issues. It goes over its first plan in at most three passes, all within one round.

![From an idea to a plan, in at most three passes. The planner writes the first plan. Pass 1 fills in what is missing. Pass 2 looks up what the world knows, and a fresh agent reads the plan. Pass 3 works in what they found, and leaves your questions in one list. Then the parts and issues are made, while your questions wait.](../drawings/three-passes.svg "The webshop here is made up.")

> **Status:** [`after v0.33.2`](../reference/status.md), and [measured on plans
> only](#what-was-measured), never in a running factory with real models.

The passes stop early when nothing is left to do, or your [daily
budget](../operate/cost.md#limit-the-cost-of-a-day) is spent. The last good plan is then used. A tiny idea has
none.

## Facts come with a source

Some answers aren't yours to give, such as what the law asks of a webshop. In pass 2,
agents look up at most three of those:

![How a fact gets into the plan. One agent finds a claim on the web, with a quote. thopus opens the page itself and looks for the quote. A second agent, without the web, says whether the claim follows from it. Then the fact is kept, with its source. When any of them fails, the question stays open, and the plan goes on with what it assumed.](../drawings/fact-check.svg)

This fact is in the example. The law and the quote are real:

```markdown {filename="context/total-before-ordering.md",hl_lines=["6-7",11]}
---
kind: Law
core: fact
name: total-before-ordering
standing: checked
about: [place-order, reorder]
quote: the trader shall make the consumer aware in a clear and prominent manner, and directly before the consumer places his order
source: https://www.legislation.gov.uk/eudr/2011/83/article/8
date: "2026-06-01"
where: European Union
field: law
professional: nobody yet
---
A web shop has to show what an order costs in all, right before the customer
places it (Directive 2011/83/EU, article 8, paragraph 2).
```

> [!WARNING]
> A checked fact can still be wrong. On law, medicine and money it says `professional: nobody yet`,
> until you name who looked at it.

## Your questions, in one list

What only you know becomes a question, at most seven for a plan. Each says what the plan
assumes, and **nothing waits for your answer**:

![The Decisions page of the UI. Among what waits is the question How many people use the shop at the same moment, on your busiest day? Beside it: we go on with fewer than 1,000 people at the same time, and nothing waits for it.](../guides/images/ontology-questions.webp "A question and its assumption, under Decisions. Made-up data in the real UI.")

[Answer it](../getting-started/steer.md#answer-a-question) if the assumption is wrong, and the next
round plans again what rested on it.

## Kubernetes or AWS

The planner chooses for each part where it runs:

![Where a part of your app runs, by what is known. A command, an extension or a phone app runs on your device. A service runs in your Kubernetes cluster, which needs no account. It goes to AWS when you have an account there, and more people use it at once than your cluster is good for, or you have no cluster. AWS waits for your yes.](../drawings/where-a-part-runs.svg)

It writes down what it didn't choose, and on which question the choice rests:

```yaml {filename="context/orders-route.md, the top"}
decides: [route orders-api]
picks: kubernetes
over: ["aws: it needs an account, and nobody said there is one"]
assumes: [how-many-customers]
```

To choose otherwise, say so in [a prompt](../getting-started/steer.md#ask-for-a-change). A part that is built
isn't moved; the new choice makes a new part. How many people your cluster is good
for [is a setting](configure-it.md#say-what-your-cluster-is-good-for).

## Small tasks

The plan is cut into issues, each one sitting of work. The planner names what an issue is
about, and thopus adds the rules for it. This is what thopus adds to *Reorder at today's
prices*, shortened:

```markdown
## Rules to keep

- **todays-prices**: A reorder is a new order at today's prices. […]
  - Right: a mug was 8 euros in May and is 9 euros now, so the new order says 9 euros
  - Wrong: the new order says 8 euros, copied from the order in May
```

When such a rule changes later, the issue gets the label
[`ontology/changed`](../reference/labels.md), open or done, and the next round looks at it.

## What was measured

Real models planned the same ideas before the passes were there, and with them. A second model graded each
plan against a checklist:

| | Before | With the passes |
| --- | --- | --- |
| Points of the checklist met, average of ten ideas | 52% | 73% |
| Statements a reader found wrong | 1 in twenty plans | 9 in ten plans |
| Cost of a plan | $0.35 | $3.22 |

- **More wrong statements is the price of longer plans.** In 7 of the 9 the plan contradicts itself. After a fix,
  three large plans had 1 instead of 4, and cost $4.16 on average.
- A second run of three ideas came out lower. With it, the average is 71%.
- Not every idea gained: for a greenhouse and for handling security reports it wasn't shown.
- The eleventh, a tiny idea, stayed one part.
- These are plans, most of them made once. Whether better plans make better apps wasn't measured.

## Next steps

- [Explore the ontology](../guides/explorer.md): see what the plan rests on, and change it.
- [Start small, then grow](model.md): how many parts, and one repository or many.
- [When no template fits](../shared-templates.md#when-nothing-installed-fits): a kind of part that thopus has no
  template for.
