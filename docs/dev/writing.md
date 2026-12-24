# Writing style

These rules are for the pages of the docs site and for the READMEs. They exist
because our first docs were correct and generic: they said what thopus is in
words that fit any product, and hardly ever showed it.

## Two tests for every page

Before a page is done, ask:

1. **Would the first paragraph still be true with another product's name in
   it?** Then rewrite it with a name, a number, a condition or an example.
2. **Does the page show something only thopus has?** Its output, its screen, a
   real issue, a default, a limit. If not, add it.

## Page shapes

A page is one of four kinds ([Diátaxis](https://diataxis.fr)). `type` in
`docs/site/nav/` says which, and `go run . check` in `docs/site` holds the
headings in bold.

| Kind | The reader wants | The page has, in this order |
| --- | --- | --- |
| Tutorial | to learn by doing it once | what they'll have at the end; **What you need**, with time and cost; numbered steps, each with its command, what comes back and one line on what it means; how to clean up; **Next steps** |
| How-to | to get one job done | when you need it, in one or two sentences; **What you need**; steps; `See that it worked`, with output; how to undo it; `When it doesn't work`; **Next steps** |
| Explanation | to understand and decide | the thing in one example first; how it behaves; a table or diagram; what it does not do; **Next steps** |
| Reference | to look up a fact | the facts in a table, in an order that can be scanned; one short example that works |

- **Next steps** is two to four links, each with the reason to go there.
- Limits stand beside the thing they limit. A `## Limits` section is only for
  hard numbers.
- A page never has the title Overview, Introduction or How it works: name the
  subject.

## Words

- Speak to the reader as "you", in the present tense. Start a step with a verb.
- The first sentence says what the reader gets or when they need the page, not
  what the page contains.
- Name the object and the field: "the Crew's `parallel`", not "the setting".
- A number in place of "fast", "large" or "a few". Take it from the code, the
  chart or a record, never from memory.
- Explain our own words at first use, in at most eight words: "a Unit, one app
  or service". The [glossary](../concepts/glossary.md) has the rest.
- Plain verbs: "Connect GitHub", not "Connecting GitHub".
- Say a fact once, on the page that owns it, and link to it from the others.
- No slogans. "Only the operator can merge, and only what the reviewer
  approved" beats "safe by construction".

Off the user pages: links to `docs/plans/`, issue numbers, names of Go files,
functions and tests, and why we chose something. They belong in
`docs/plans/`, `docs/design.md` or a commit message.

## Show what comes back

After the main command of a step, show its output in a `console` block, cut to
the lines that matter, and say what to look at.

```console
$ kubectl -n webshop get tasks
NAME            UNIT         ISSUE   PHASE          ROUND   CHECKS    REVIEW    AGE
orders-api-14   orders-api   14      Implementing   2       success   changes   29m
```

Output and pictures are one of three things. The sentence or caption beside
them always says which:

| Say | It is |
| --- | --- |
| "demo data" or "example output" | the UI's built-in demo, or the same objects read with `kubectl` |
| "a stand-in run" | a real install where a script played the agent |
| "a real run, thopus 0.3.0" | real models did the work; name the version |

Never let the first two pass for the third, and never invent output. When
nothing real exists, describe the result in words.

## Examples

- One example world: the project `webshop`. `orders-cli` is what a reader
  types and builds; `orders-api` is the service, where a deploy or a second
  app is needed.
- A manifest in a `yaml` block is checked against the CRDs. Give it a file
  name when the reader saves it: ` ```yaml {filename="crew.yaml"} `.
- A reader must be able to run a command as it stands. Say which values to
  replace, right above it.

## Pictures

Take the UI's pictures with `ui/scripts/docs-shots.mjs`, so that anyone can
take them again. Prefer a crop of one card to a whole window. Write the alt
text for someone who can't see the picture, and use the title for the caption:
`![What it shows](images/x.webp "What to notice. Demo data.")`.

The script takes up to four files for one picture: `x.webp`, `x-dark.webp` for the
dark theme, and `x-phone.webp` and `x-phone-dark.webp` for a window narrower than
768 pixels. The Markdown names only the first, and the site finds the others. Write
an alt text and a caption that are true of the phone's picture too, which often
shows less.

## What isn't proven

[Feature status](../reference/status.md) says for each feature how it was
tested. A page of a feature that never ran against the real service has one
line for it below its first paragraph, in this form, and nothing more:

> **Status:** tested against a fake GitHub, not yet against a real organization.
> [What the levels mean](../reference/status.md)
