# The ontology

The ontology is what thopus knows about your app: its parts, which get built, and
notes, which agents have to remember. The planner, an agent, makes both.

You ask: *"An online shop. Customers browse the products, order and pay, and reorder at
today's prices."* This is what the planner makes of it:

![A request, and what each phrase of it became. “Browse the products” became the parts storefront and catalog-api, “order” the part orders-api and “pay” the part payments-worker. Those are parts, which get built. “At today's prices” became the note todays-prices, which agents have to remember.](../drawings/sentence-to-map.svg "A webshop is the example on this page. Its notes are made up.")

A part is strict, because thopus acts on it: every field is checked. In YAML the app is
a `Problem`, and each part a `Unit`.

A note is open: its kind can be any word that fits, such as `Decision` or `Regulation`.
The payment provider is a note too. Your shop needs it, but another company runs it, so
nobody builds it here.

## The map

![What thopus knows about the webshop. Its four parts are what gets built. Nine linked notes of six kinds are what to remember, among them the customer, a law, a decision and a lesson. A dashed line runs from a note to each part whose agents need it.](../drawings/knows-map.svg)

The planner is told to start with the least that can work, and adds parts and notes as
you ask for more. A tool that prints a greeting gets one part and few notes, or none.

## A note is a file

The planner writes the notes, as Markdown in the app's own repository. "At today's
prices" became this one:

```markdown {filename="context/todays-prices.md",hl_lines=["4-7"]}
---
kind: Decision
name: todays-prices
links:
  - {to: past-order, as: about}
  - {to: storefront, as: shown-in}
units: [storefront, orders-api]
---
A reorder is a new order at today's prices. What is out of stock is left out,
and the page says so. The old order never changes.
```

`links` connects it to other notes and parts. `units` names the parts whose agents get
it. thopus checks that both lead somewhere, and doesn't judge the meaning. A note that says
`core:`, such as `core: rule`, has fixed words, which thopus does check, and it lists what
such notes don't say yet in `gaps.md`. thopus also remembers which of their links a
passing check has seen working, and asks you when one of those fails. To correct a
note, [ask for the change in a sentence](../getting-started/steer.md): the planner can
rewrite it in the next round.

## Context per agent

An agent gets the notes that name its part, and the notes those link to.

![The same map, with only what an agent on orders-api gets. Five notes name orders-api. The customer and the stock come along, one link further. The warehouse and the lesson about the storefront stay behind, faint.](../drawings/knows-slice.svg)

When those are more than 16 KiB, the agent gets as many as fit, rules first, and a list of
the others. This keeps an agent on its subject. It isn't a wall: the other notes aren't secret, and
an agent may open them.

## Into the issues

An issue that the planner cuts from the notes carries their rules, each with a right and a
wrong example, and the commit it was cut from. When such a note changes later, the issues
it touches get the label [`ontology/changed`](../reference/labels.md), open or done, with
what changed in their text. The next planning round looks at them.

## See it in the UI

![The tab What thopus knows in the UI: the webshop's parts and nine notes as a graph, with the note cart selected and its links named.](../guides/images/what-thopus-knows.webp "The tab What thopus knows, on the app's page. Demo data.")

## The Domain: what holds for any shop

Notes are about *your* shop. What holds for any shop comes from a **Domain**: a set of
practices that thopus copies into the repository. thopus has one for webshops.

![The implementer on orders-api gets two kinds of knowledge. The webshop Domain says to take the money when the order ships, which holds for any shop. The notes are about your shop, such as that a reorder is at today's prices.](../drawings/knows-book.svg)

When the Domain says something you don't want, the issue wins. So write what matters to you into
the issue's checklist. The reviewer judges by it.

> [!NOTE]
> Only an app that starts from an idea has notes. One that you [describe part by
> part](../getting-started/first-app.md) has parts alone.

## Next steps

- [How agents are guided](how-agents-are-guided.md): follow "at today's prices" from the
  request to one line of code.
- [Change a running app](../getting-started/steer.md): add to the map.
