# Writing style

People look for something in docs, and read little. So draw it, show it, and write only what is left. The
four pages to copy: [What is thopus](../concepts/what-is-thopus.md), [the
ontology](../concepts/how-thopus-understands.md), [how agents are
guided](../concepts/how-agents-are-guided.md) and
[Configuration](../concepts/configure-it.md).

## The voice

- The first sentence defines the thing, or names the task: "thopus is a Kubernetes operator that…".
- The title is the menu's name. A heading has the words that people search for: *Require your approval*.
- Write "you". Short sentences, one thought each. No sayings, jokes or apologies, no "simply".
- Say app, part and crew, as the UI does. Name the kind once on the page, in code.
- One word per thing, in drawings too: planner, implementer, reviewer, Domain. *thopus* merges.
- Say where work waits for a person. Never write as automatic what isn't.
- Name no product that does what thopus does.

| Before | After |
| --- | --- |
| "An Agent is a worker that you can name: a program, a model, an image, and limits on its time and tries." | "Each part has a crew: an implementer writes the change, and a reviewer judges it." |

## One example

The webshop: you sell home goods, and want to sell them online. Use these names and no others:

| Name | What |
| --- | --- |
| `webshop` | the app |
| `storefront`, `catalog-api`, `orders-api`, `payments-worker` | its parts: React, twice FastAPI with PostgreSQL, Python |
| `planner`, `implementer`, `reviewer`, `implementer-strong` | the Agents. The last one takes the hard issues; [Models](../guides/models.md) makes it |
| *Reorder at today's prices*, on `orders-api` | the change to talk about |
| `v0.2.0`, Gitea | the release, and the Git host unless the page is about another |

The front shows a fact checker for YouTube videos instead: the README, and `the-loop`, the drawing it shares.

`orders-cli` is only for *Build an app by hand* and the one real run. Say once on a page that its example is
made up.

## Limits

- At most 700 words for an explanation, 650 for a tutorial, 750 for a how-to. Headings, tables and captions
  count; code and alt texts don't. `limit` in `docs/site/nav/` sets another number for a page.
- An explanation's first drawing starts within 60 words.
- At most 2 paragraphs and 80 words stand between two things to look at: a drawing, a screen, code or a
  table.
- A sentence that a drawing already says goes.

`go run . check` in `docs/site` warns about the first three.

## Drawings

[Drawings and logos](drawings.md) says how to make one. It holds one idea, at most nine boxes, all connected,
and 110 words; aim for 60. It fits one phone screen, where it may drop detail,
never the idea. Labels are nouns. Settings, comparisons and lists are
tables, not drawings. A caption is a legend, or says where the data is from. In a drawing a product has its
logo, with its name; in running text the name is enough. A role colours the edge of a box; a
filled box is what the drawing is about. Colours mean the same everywhere:

| Blue | Orange | Purple | Green | Red | Grey |
| --- | --- | --- | --- | --- | --- |
| a person | an agent, and what it reads | thopus, and what it acts on | the Git host | the fence, or something broke | the rest |

## A recipe

For anything the reader can set:

1. A heading with the goal: *Require your approval*.
2. Where to click, in the UI's own words, with its picture or a table of the fields. Never say that there is no form:
   an everyday setting has one, and what stays with whoever runs the cluster is on a list (`noForm` in
   `docs/site/site.yaml`). For that, say in one sentence who does it, and link to its page in `docs/advanced/`.
3. What they then see.
4. **What overrules it.**

On a page in `docs/advanced/`, step 2 is only the lines that change, in a small file, and the command:
`kubectl patch … --type merge --patch-file …`. What is new is a whole file with `kubectl apply -f`. Such a page begins with
"For people who know Kubernetes, at your own risk", and links to the page that does it in the UI.

Every name in it exists, or is made on the page or in a linked guide. Two examples on one page don't undo each
other. At most 80 words beside the code.

## Facts

- Open the code for each claim. It wins over an older page.
- Take a number from the code, the chart or a record. Say a fact once, on the page that owns it.
- Say what an example is: "demo data", "a stand-in run", or "a real run, thopus 0.3.0". Never let the
  first two pass for the third, and never invent output.
- Say how far a feature is tested once, in the words of [Feature status](../reference/status.md), with a link.
- What is on main and in no release yet has the badge `after v0.33.2`, below its heading or in the page's *Status*
  line. It stays true once a release has it.
- The webshop's ontology is in `docs/examples/webshop`, read by a test. Take a file or an answer of thopus from there.
- Plans, issue numbers and names of Go files stay off the user's pages.

Show the UI where the reader acts in it. Take its pictures with `ui/scripts/docs-shots.mjs`, so that anyone can take them again.
A picture that only shows your change goes in the pull request ([Evidence](evidence.md)).

## Before it is done

The reviewer looks at the page, wide, dark and on a phone, and asks:

1. Does someone who only scrolls past the drawings get it?
2. Does the first sentence say what this is?
3. Is there one real thing on it: YAML, output, a pull request, a screen?
4. Does the arrow in each drawing mean what the code does?
5. What can still go?
