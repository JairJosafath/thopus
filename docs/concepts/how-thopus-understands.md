# The ontology

The ontology is what thopus knows about your app: why it exists, who uses it, what
happens in it, and which parts get built for that. The planner, an agent, writes it from
your idea.

![One sentence of the idea, and what thopus keeps of it, in layers from why to what gets built. Why: reorder fast, which the customer wants. What happens: reorder, which reads the thing product and the thing order. What we build: orders-api, which does the reorder. The rule about today's prices is pinned to the reorder.](../drawings/idea-to-layers.svg "A webshop is the example on this page and the next ones. It is made up.")

You wrote one sentence. Now an agent on `orders-api` can see which goal its work serves, and
thopus can say what may break when a product changes.

> **Status:** the layers, rules and questions are [`after v0.33.2`](../reference/status.md).
> That release keeps free [notes](#notes-for-the-rest) alone.

## Five layers

| Layer | Says | In the webshop |
| --- | --- | --- |
| Why | Goals | Reorder fast |
| Who | People, and systems of others | Customer, payment provider |
| What happens | Steps | Browse products, reorder, take payment |
| What exists | Things you keep | Product, order |
| What we build | The parts of your app | `storefront`, `orders-api` |

Links join them: a customer *does* a reorder, which *reads* a product, which is *kept by*
`catalog-api`. A part is a `Unit` in YAML, and thopus builds only those. Nothing you write in
the other layers starts any work.

## What is pinned to them

| Pin | Example |
| --- | --- |
| A rule | A reorder is at today's prices |
| A fact, with its source | A shop has to show the total before the customer orders |
| A question, with what is assumed until you answer | How many people use the shop at once? |

A rule has a right and a wrong example, because "today's prices" can be read in two
ways:

```markdown {filename="context/todays-prices.md",hl_lines=[3,"7-8"]}
---
kind: Decision
core: rule
name: todays-prices
standing: stated
about: [reorder]
ok: a mug was 8 euros in May and is 9 euros now, so the new order says 9 euros
no: the new order says 8 euros, copied from the order in May
units: [orders-api, storefront]
---
A reorder is a new order at today's prices. What is out of stock is left out,
and the page says so. The old order never changes.
```

Each is a file like this one, in the folder `context/` of the app's own repository.
`standing` says how sure it is: `stated` by you, `assumed` by the planner, or
`checked` against a source.

## See it in the UI

![The tab What thopus knows: the webshop in space, a glass plate for each layer from Why to What we build, with the notes at the bottom. Lines join the goals, people, steps, things and parts. Three have a question mark.](../guides/images/ontology-explorer.webp "The whole example. The question marks are open questions. Made-up data in the real UI.")

[Explore the ontology](../guides/explorer.md) shows how to walk through it and change it.

## Wrong isn't the same as missing

thopus reads every file before it takes a plan:

| | Example | What happens |
| --- | --- | --- |
| Wrong | A link to a part that doesn't exist | The plan goes back to the planner |
| Missing | Nobody says what `payments-worker` and `orders-api` send each other | Nothing stops. It is listed in `gaps.md`, for the planner |

It checks the form and the links, not whether a sentence is true.

## What an agent gets

An agent gets the files that name its part under `units`, and what those link to, up to
16 KiB, rules first. The rest isn't secret: an agent may open it. Each issue also carries [the
rules it is about](idea-to-plan.md#small-tasks).

What holds for *any* shop comes from a **Domain**, a set of practices that thopus copies
into the repository:

![The implementer on orders-api gets two kinds of knowledge. The webshop Domain says to take the money when the order ships, which holds for any shop. The notes are about your shop, such as that a reorder is at today's prices.](../drawings/knows-book.svg)

When the Domain says something you don't want, the issue wins.

## Notes, for the rest

A file without `core:` is a free note, of any kind, such as a `Lesson`. Its links are
checked, its meaning isn't. A small idea stays small: a command that prints a
greeting gets few notes, or none, and no layers.

An app that you [describe part by part](../getting-started/first-app.md) has no ontology.

## Next steps

- [From idea to plan](idea-to-plan.md): how your sentence gets this far.
- [Diagrams](diagrams.md): the same app, drawn for each field.
- [How agents are guided](how-agents-are-guided.md): from "at today's prices" to one line of
  code.
