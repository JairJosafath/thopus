# Writing style

People don't read docs, they look for something. So draw it, show it, and write only what is left. The
four pages to copy: [What is thopus](../concepts/what-is-thopus.md), [the
ontology](../concepts/how-thopus-understands.md), [how agents are
guided](../concepts/how-agents-are-guided.md) and [make it yours](../concepts/configure-it.md).

## The voice

You know thopus well, and stand at a whiteboard with one curious, busy person.

- Something happens first. The explanation follows.
- Say the surprising part early: *an agent can't merge*.
- Short sentences, one thought each. No list that defines a word, no apology, no "simply".
- Name a thing after the reader has seen it. Say app and part; name Problem and Unit once, where the YAML
  begins.
- Read it aloud. What you wouldn't say to someone beside you goes.

| Before | After |
| --- | --- |
| "An Agent is a worker that you can name: a program, a model, an image, and limits on its time and tries." | "Every part gets its own small team. One agent writes. Another reads it, and can send it back." |

## One story

Ada has a small shop in home goods and wants to sell online. Use these names and no others:

| Name | What |
| --- | --- |
| `webshop` | the app |
| `storefront`, `catalog-api`, `orders-api`, `payments-worker` | its parts: React, twice FastAPI with PostgreSQL, Python |
| `planner`, `implementer`, `reviewer`, `senior` | the agents; `senior` takes the hard issues |
| *Reorder at today's prices*, on `orders-api` | the change to talk about |
| `v0.2.0`, Gitea | the release, and the Git host unless the page is about another |

`orders-cli` is only for *Build an app by hand* and the one real run. What is made up is called so, once
on the page.

## Limits

- An explanation has 400 to 700 words, a how-to up to 750. Code doesn't count.
- An explanation's first drawing starts within 60 words.
- At most 2 paragraphs and 80 words stand between two things to look at: a drawing, a screen, code or a
  table.
- A sentence that a drawing already says goes.

## Drawings

[Drawings and logos](drawings.md) says how to make one. It shows the real things of thopus, never a
metaphor. One idea, at most 8 main boxes and 110 words; aim for 60. Cover the words: the arrangement alone
should still say something. In a drawing and on a card a product has
its logo, with its name; in running text the name is enough. Colours mean the same everywhere:

| Blue | Orange | Purple | Green | Red | Grey |
| --- | --- | --- | --- | --- | --- |
| a person | an agent, and what it reads | the operator, and what it acts on | the Git host, or *this one counts* | a wall | not now |

## A recipe

For anything the reader can set:

1. A heading in their words: *"No feature merges without me"*.
2. What it changes, drawn when that helps.
3. The smallest YAML that is valid, whole, with at most 5 lines lit: `hl_lines=["8-9"]`.
4. **Then:** what they see happen.
5. **What overrules it:** the setting that wins, or nothing.

At most 80 words beside the YAML.

## Facts

- Open the code for each claim. It wins over an older page.
- Take a number from the code, the chart or a record. Say a fact once, on the page that owns it.
- Say what an example is: "demo data", "a stand-in run", or "a real run, thopus 0.3.0". Never let the
  first two pass for the third, and never invent output.
- A feature that was only tested against fakes says so in one line, linked to [Feature
  status](../reference/status.md).
- Plans, issue numbers and names of Go files stay off the user's pages.

Take pictures of the UI with `ui/scripts/docs-shots.mjs`, so that anyone can take them again.

## Before it is done

The reviewer looks at the page, wide, dark and on a phone, and asks:

1. Does someone who only scrolls past the drawings get it?
2. Could the first paragraph be about another product? Then rewrite it.
3. Is there one real thing on it: YAML, output, a pull request, a screen?
4. Does the arrow in each drawing mean what the code does?
5. What can still go?
