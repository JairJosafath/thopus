# The ontology: what thopus knows about your app

Ada sells home goods and wants to sell them online. "Customers browse, order and
pay," she types, "and reorder in two clicks, at today's prices." Before anyone
writes code, thopus draws a map of what she means.

![What thopus knows about the webshop. The fixed core is its four parts. Around them lies the open rest: nine linked notes of six kinds, among them the customer, a law, a decision and a lesson. A dashed line runs from a note to each part whose agents need it.](../drawings/knows-map.svg "Purple is a part, orange a note. A dashed line goes to the parts whose agents get the note. The shop is made up.")

The parts have to be built, so they are strict: every field is checked. In YAML
the app is a `Problem`, each part a `Unit`.

The notes are what is worth remembering, and there any word will do: a
`Regulation`, a `Lesson`. The shop can't live without its payment provider, but nobody
builds one here. So that's a note, not a part. Together they are the shop's **ontology**.

## Small idea, small map

![The same kind of map, three times, and each time it is larger. A greeting is one part and no notes. A webshop is four parts and eight notes. When Ada asks for returns, a fifth part and a ninth note, a lesson, join the others, in green.](../drawings/map-grows.svg "It grows because the shop does. Purple is a part, orange a note, green is new.")

The planner, the agent that turns an idea into a plan, is told to start with the
least that can work. Most of the map comes later, like that last note. It's a
lesson: the cart's button was built before the service behind it was ready. The next
agent on the storefront reads that before it starts.

## A note is a small file

You don't write these. The planner does. Ada's "at today's prices" became this:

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

`links` ties it to the rest of the map. `units` names the parts whose agents need
it. thopus checks that both lead somewhere, and leaves the meaning alone. Is a note
wrong? [Say so in a sentence](../getting-started/steer.md). The planner can rewrite
it in the round that follows.

## Each agent gets its own corner

An agent on `orders-api` starts with the notes that name `orders-api`, and with
what those link to, one step further.

![The same map, with only what an agent on orders-api gets. Five notes name orders-api. The customer and the stock come along, one link further. The warehouse and the lesson about the storefront stay behind, faint.](../drawings/knows-slice.svg "Seven of nine. An agent on payments-worker gets one: the payment provider.")

This is focus, not secrecy. The other notes lie in the same place, and an agent may
open them. They just aren't handed over.

## See it in the UI

![The tab What thopus knows in the UI: the webshop's parts and nine notes as a graph, with the note cart selected and its links named.](../guides/images/what-thopus-knows.webp "The same map, on your app's page. Demo data.")

## The issue beats the textbook

Notes are about Ada's shop. What holds for *any* shop comes from a **Domain**: a
textbook that travels with the code. thopus brings one for webshops. Sometimes it
isn't what you want.

![The textbook for webshops says to take the money when the order ships. The issue says to take it at checkout. The agent on orders-api reads both, and does what the issue says.](../drawings/knows-book.svg "The textbook says so itself: make these choices, unless the issue says otherwise.")

So when something has to be your way, get it into the issue's checklist. That's
what the reviewer judges by.

> [!NOTE]
> Only an app that starts from an idea has notes. One that you [describe part by
> part](../getting-started/first-app.md) has the core alone.

## Next steps

- [From your sentence to one line of code](how-agents-are-guided.md): watch "at
  today's prices" travel through all of this.
- [Change a running app](../getting-started/steer.md): say one sentence, and see
  the map move.
