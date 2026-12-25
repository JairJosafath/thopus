# Ontology engine: research and prototypes

What we learned on 24 and 25 December 2026 about turning thopus's ontology into
an engine: from an idea to checked understanding, diagrams, a build plan and
small tasks. The umbrella issue holds the conclusions, the requirements and the
work. This folder holds the evidence.

It is research. Nothing here is part of thopus, and no code imports it. Read at
commit `c4f5c6f`.

## Open a page

Download the file and open it in a browser. Each page is one file and needs no
server; only its typeface comes from the internet.

| Page | What it shows |
| --- | --- |
| [explorer.html](pages/explorer.html) | Six ideas as a 3D stack of five layers: hover, drag, link, trace what breaks, see the holes |
| [diagrams.html](pages/diagrams.html) | Six drawings of each idea, made by a script from the same data |
| [one-idea.html](pages/one-idea.html) | One new idea from its first sentence to 14 small tasks, with what broke |
| [what-to-build.html](pages/what-to-build.html) | The first recommendation: the engine, its ten calls, the order |
| [baseline](pages/baseline/00-overview.html) | What today's planner understands of ten ideas, one page each |
| [layered prototype](pages/layered-prototype/compare.html) | The first layered attempt against today, on four ideas |

## Read the notes

- [engine/design.md](notes/engine/design.md) is the design after we attacked it, with what is still open.
- [engine/0-corrections.md](notes/engine/0-corrections.md) wins over the other notes where they differ.
- `notes/engine/` has one note per question: Palantir, other leaders, the core model, edges, the
  interface, developer experience, the explorer, the split of thopus, and how facts stay true.
- `notes/start/` is the first round: Palantir's documentation, and thopus's own code and design.

The notes mark what was read, measured, or concluded. Numbers from research
papers are the papers' own, many not yet peer reviewed.

## Run the prototype

It needs Node, and no packages:

```sh
cd docs/ontology-research/prototype
node engine_test.js                                     # the engine's tests
node ask.js data/deposit.back.json get claim            # ask in text, as an agent does
node ask.js data/deposit.back.json view c4              # a diagram as text
node rounds.js                                          # the three rounds, with the gaps after each
```

`engine.js` is the engine, `diagrams.js` draws, `explorer.js` and `scene.js`
are the explorer (three.js, MIT). `render.cjs` makes pictures and also needs
Playwright and Mermaid.

`godot-template/` is a draft Framework and Standard for a browser game. It was
tried with Godot 4.5.1; the factory's own `env-godot` image has 4.7.2.

## What to be careful with

- The baseline checklist was written by the same model that ran the test, not by a domain expert.
- The three rounds of the one idea were done by hand. Only the two readers after them were fresh agents.
- The legal rules in that idea come from web search summaries. No lawyer has checked them.
