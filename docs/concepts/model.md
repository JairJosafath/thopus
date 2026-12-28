# Start small, then grow

An app starts as an idea in a few sentences. The planner, an agent, turns it into the
fewest parts that can work, and you ask for more when you need it.

![From an idea to work. You write the idea, and the planner makes a plan of parts and first issues. thopus checks the plan. A plan that breaks a rule goes back to the planner with the reasons. From one that passes, thopus makes the repositories, the crews and the first issues.](../drawings/plan-checked.svg)

In YAML the app is a `Problem`, and each part becomes a `Unit`. This is a whole app:

```yaml {filename="webshop.yaml"}
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: webshop
  namespace: webshop
spec:
  idea: >-
    An online shop for home goods. Customers browse the products,
    order, and pay by card.
```

## How many parts

The planner is told to start with one part, unless the idea names things that run
separately, have users of their own or need another language.

| Idea | Parts |
| --- | --- |
| A command that prints a greeting | One |
| An online shop: browse, order, pay by card | `storefront`, `catalog-api`, `orders-api`, `payments-worker` |

The webshop is a made-up example. The planner decides each time, so yours can differ.

Each part also gets a reason, and [a place to run](idea-to-plan.md#kubernetes-or-aws): your cluster, AWS or your own device.

## When a plan is refused

thopus checks each plan before it makes anything. A plan that breaks a rule goes back to
the planner with the reasons, and the planner tries again. For an issue without a
checklist, the app's events say this:

```text
Refused the plan of round 1 (try 1):
plan/issues/02-orders-api.md: MissingAcceptanceCriteria: the body needs an "## Acceptance criteria"
heading with a checklist ("- [ ] ...") under it, one check a reviewer can verify per item
```

One round makes or changes at most 20 parts and files at most 10 issues.

## Grow the app

[Ask for a change](../getting-started/steer.md) in a sentence, and the planner plans
another round. It files issues, and adds a part or [a rule](how-thopus-understands.md) if
it needs one. The shop could also start as one page:

![The webshop grows request by request. It starts as one part, storefront, from the idea of a page with the products. The request to order and pay adds the parts orders-api and payments-worker. The request to reorder at today's prices adds no part, only the note todays-prices.](../drawings/request-by-request.svg "A made-up example.")

Your idea never changes; each request is added below it. The planner can also split a
part, merge two or move one. The app's `autopilot` says whether that waits for you:

| `autopilot` | A split, merge or move |
| --- | --- |
| `Ask`, the default | Waits for your yes |
| `On` | Goes ahead. It also retries and closes failed issues by itself: [Autopilot](../getting-started/steer.md#decide-what-happens-to-failed-issues) |
| `Off` | Goes ahead only in a round that your own request started |

## Choose one repository or many

`layout` on the app or the project decides where new parts go. `monorepo` is the default.

![The webshop's four parts in two layouts. With monorepo, the repository webshop holds catalog-api, orders-api and payments-worker, a folder each, and storefront, built from another stack, is in the repository webshop-storefront. With multirepo, each part has a repository of its own.](../drawings/one-or-many.svg)

With `monorepo`, parts share a repository if they have the same Git host, coding rules
and way to deploy. The storefront is TypeScript with other rules, so it gets a second
one. On v0.33.0 to v0.33.2, TypeScript, Python and AWS parts [need
`multirepo`](../getting-started/problems.md#on-v0332-or-older), set before the first plan.
A part that exists stays where it is. [Change
`layout`](configure-it.md#use-fewer-repositories).

## Describe the parts yourself

Leave out `idea`, and no planner runs: you [write each part and its
crew](../getting-started/first-app.md). This is for good: you can't add an idea to that app
later, and it takes no requests.

## Next steps

- [From idea to plan](idea-to-plan.md): how the plan is filled in, looked up and cut into issues.
- [Build your first app](../getting-started/problems.md): write an idea and see the plan.
- [Your repositories](scaffolding.md): what a part's repository contains.
