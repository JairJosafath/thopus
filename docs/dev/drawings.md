# Drawings and logos

A drawing is a short text file. One command turns it into the pictures of the
site, for light, dark and a phone, and into a file that
[Excalidraw](https://excalidraw.com) opens. Nobody places a box by hand.

![A Task's rounds. The implementer writes the change, CI checks it, and the reviewer judges it. A person approves if a rule asks for one, and the operator merges. Red checks or a request for changes start the next round, up to three. After the last one the issue waits for a person.](../drawings/task-rounds.svg)

[Its source](../drawings/task-rounds.yaml) is 20 lines of text.

## Make one

1. Write `docs/drawings/NAME.yaml`. Start from the shape below that is nearest
   to what you want to say.

   ```yaml
   alt: An agent writes the change, and a person merges it.   # for who can't see it
   draw:
     - row:
         - {box: Agent, role: agent, icon: agent, text: Writes the change.}
         - {box: You, role: you, icon: person, text: Merge it.}
   links:
     - Agent -> You: asks
   ```

2. Draw it. This takes Node 22; the first run installs the rest.

   ```sh
   cd docs/site
   go run . draw NAME
   ```

   It prints what to fix, or what it made and the line for your page.

3. Paste that line into the page, with the path from the page's folder. Look at
   it with `go run . serve`: light, dark, and in a window of 390 pixels.
4. Commit the source and all the files it made.

To change a drawing, change its source and draw it again. The `.excalidraw` file
is for trying things out: an edit there doesn't come back to the source, and the
check refuses it.

## The shapes

### Boxes and groups

![The box shapes. A box with a title, an icon and a text, a box where a person decides, and a dashed group that holds two small boxes.](../drawings/kit-boxes.svg)

```yaml
draw:
  - row:
      - box: Operator
        role: operator
        icon: operator
        text: Merges what the reviewer approved.
      - box: Release
        role: git
        icon: tag
        logos: [github, gitlab]
        you: You approve the deploy.
  - group: Unit orders-api
    icon: box
    row: [Repository, Crew, Tasks]
```

A box takes `icon`, `logos`, `text` (a list becomes bullets), `you` for what a
person decides, and `number`. A box and a `group` can hold an arrangement. Only
a name, such as `Repository`, is a plain box in the colour of what it is in.

### Small shapes

![The small shapes. Two logos and an icon with their names, two pills with labels of an issue, a decision, and a note.](../drawings/kit-small.svg)

```yaml
draw:
  - row: [{logo: kubernetes}, {logo: claude-code}, {icon: person, label: You}, {icon: lock, label: a secret, role: fence}]
  - row: [{pill: status/ready, role: git}, {pill: status/needs-human, role: you, icon: person}]
  - row:
      - {decision: Checks green?, role: git}
      - {note: Red checks start the next round., role: agent, about: Checks green?}
```

`text: A line` alone is a line of text, and `size: title` makes it a heading. A
note's `about` points at a shape.

### Steps

![Numbered steps in two lines of three. The first line runs to the right and the second one back to the left.](../drawings/kit-steps.svg)

```yaml
draw:
  - steps:
      - {box: Ask, role: you, icon: chat}
      - {box: Spec, role: agent, icon: spec}
      - {box: Build, role: agent, icon: build}
      - {box: Check, role: git, icon: ci}
      - {box: Review, role: agent, icon: review}
      - {box: Merge, role: operator, icon: merge}
    across: 3
```

`across` is how many stand in one line, and `from` the first number. `play: true`
sends a dot along the links. A list of names, `play: [Ask, Spec, Build]`, sends
it that way only. It stands still for a reader who asked for less motion.

### A graph

![A graph with named links. A push starts the lint, the tests and the build side by side, and all three lead to the review, which can send the change back.](../drawings/kit-graph.svg)

```yaml
draw:
  - graph:
      - {box: Push, role: agent, icon: branch}
      - {box: Lint, role: git}
      - {box: Tests, role: git}
      - {box: Build, role: git}
      - {box: Review, role: agent, icon: review}
    links:
      - Push -> Lint
      - Push -> Tests
      - Push -> Build
      - Lint -> Review
      - Tests -> Review: all green
      - Build -> Review
      - {Review -> Push: changes asked, style: dashed, role: agent}
```

The links decide who stands where. `flow: down` runs from top to bottom.

### Layers

![Layers. The files of a repository in the order they are written, the Framework at the bottom, then the Standard, the Compute, and the Connectors on top.](../drawings/kit-layers.svg)

```yaml
draw:
  - group: One repository
    icon: repository
    role: git
    layers: [Connectors, Compute, {box: Standard, role: operator, text: The only one that is updated later.}, Framework]
```

### Code and a terminal

![Two cards. One has the YAML of a Crew with its field parallel set to 2, and an arrow leads to a terminal that lists two Tasks.](../drawings/kit-code.svg)

```yaml
draw:
  - row:
      - code: |
          kind: Crew
          metadata:
            name: orders-api
          spec:
            parallel: 2  # at once
        name: crew.yaml
        id: crew
      - terminal: |
          $ kubectl get tasks
          orders-api-14  Reviewing
          orders-api-15  Implementing
        id: tasks
links:
  - crew -> tasks: starts
```

## The words of a source

| Word | What it takes |
| --- | --- |
| `alt` | what the drawing shows, for a reader who can't see it. The page has the same text |
| `draw` | the shapes, from top to bottom |
| `links` | `A -> B: label`, or `<->` for both ways and `--` for no arrow. As `{A -> B: label, style: dashed, role: agent}` it has a style and a colour |
| `width` | how wide it is laid out, 880 when not set. Fewer make the letters larger on the page |
| `play` | the way of the dot |
| `phone` | see below |

Arrangements are `row`, `column`, `steps`, `layers` and `graph`, and one can hold
another. Every shape takes:

- `role`, its colour: `you` blue, `operator` violet, `git` green, `agent` orange,
  `api` teal, `ui` yellow, `fence` red, `plain` grey;
- `id`, when two shapes have one name and a link must say which;
- `grow`, how much of a row it takes beside the others, 1 when not set;
- `only: wide` or `only: phone`, to leave it out of the other one.

An `icon` is a product of [logos.yaml](../site/static/logos/logos.yaml), a file
of [static/icons](../site/static/icons), or a plain word such as `person`,
`issue`, `review` or `deploy` ([the list](../site/browser/draw/theme.js)).

**A phone** gets its own picture: rows become columns, unless what is in them is
small. When that isn't good enough, `phone: {draw: [...], links: [...]}` gives
it other shapes, and `phone: wide` lets the wide one scroll.

## What is refused

`go run . draw` doesn't draw, and says what to change, when:

- a text runs out of its box, or two things lie on each other;
- an arrow runs through a box, or a label finds no free place;
- a letter is under 11 pixels where the site shows it, on a phone too;
- there are more than 110 words, or 24 below one title;
- `alt` is missing, or a product stands without its logo.

`go run . check`, which every pull request runs, needs neither Node nor a
browser. It refuses a picture that is older than its source, the kit or a logo,
one that was changed by hand, one without a source, and a page whose alt text
isn't the drawing's. The browser test draws all of them again and compares, but for the last digits
of a coordinate, which differ between browsers.

After a change to the kit, in `docs/site/browser/draw/`, or a new version of
Excalidraw, run `go run . draw` without a name: it draws all.

## Logos in the text

Write "GitHub" and the site puts the logo before it. Do nothing for it.

- **Where:** running text, headings, tables, lists, cards and the menu beside a
  page.
- **How often:** once per product in each paragraph, table cell, list item or
  heading. A second one in the same sentence is noise.
- **Not in** code, links' addresses, buttons, the bar at the top, the footer, and
  *On this page*, which repeats the headings.
- **Not for** Go, Git, pods and YAML: they are common words, or in every line. A
  drawing can still show them with `icon`.
- A screen reader says the name once, and the search and a page's Markdown have
  the name alone.

The name must be written as in `names` of
[logos.yaml](../site/static/logos/logos.yaml), capitals too. On GitHub the
Markdown stays as you wrote it.

### Add a logo

```sh
git clone --depth 1 https://github.com/JairJosafath/thesvg /tmp/thesvg
cd docs/site/browser
node draw/add-logo.mjs /tmp/thesvg SLUG[:VARIANT[:DARK]] ID "Its Name"
```

`SLUG` is its folder in theSVG's `public/icons`, and a variant is a file there.
Take one without the name in letters. If it can't be seen on the dark page, name
a variant for that, or add `tile: true`, which puts it on a white tile. Read
[whose the marks are](../site/static/logos/README.md) first: a file stays as its
owner drew it.

## Why it is like this

- **Excalidraw draws, a program places.** The look is the owner's choice and
  anyone can open the file. Placing by hand is what let texts run out of boxes.
- **The pictures are committed,** so building the site takes Go alone. Each file
  holds the hashes of its source, the kit and its logos, and the check compares
  them.
- **Dark is a drawing of its own,** not the light one inverted: a logo keeps its
  colours.
- **The site adds the logos, not the author,** so an old page and a released
  version have them too, and the Markdown stays plain on GitHub.
