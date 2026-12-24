# Drawings and logos

A drawing is a short text file. One command turns it into the pictures of the
site, for light, dark and a phone, and into a file that
[Excalidraw](https://excalidraw.com) opens. Nobody places a box by hand.

![One change, from the issue to the merge. The implementer writes it, the checks run, the reviewer judges it, you approve it if a rule asks for you, and thopus merges it. Red checks, or a reviewer or a person who asks for changes, start the next round, three by default. When none is left, the issue waits for you.](../drawings/change-rounds.svg)

[Its source](../drawings/change-rounds.yaml) is a page of text.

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

In Excalidraw's editor the drawing stands as in the picture. A box moves with what
is in it, its arrows follow, and every text can be changed. Three things differ
from the picture: the letters are Nunito and not Inter, titles are larger but not
heavier, and nothing plays.

## The shapes

Each source below is a whole drawing: copy it, and it draws.

### Boxes and groups

![The box shapes. The box Operator has an icon and a text, the box Release has two logos with their names and what a person decides, and a group holds three small boxes. A legend names the colours of the operator, of a person, and of the repository and CI.](../drawings/kit-boxes.svg)

```yaml
alt: >-
  The box shapes. The box Operator has an icon and a text, the box Release has two
  logos with their names and what a person decides, and a group holds three small
  boxes. A legend names the colours of the operator, of a person, and of
  the repository and CI.
width: 600
legend: true
draw:
  - row:
      - box: Operator
        role: operator
        icon: operator
        text: Merges what the reviewer approved.
      - box: Release
        role: git
        icon: tag
        logos: [github: GitHub, gitlab: GitLab]
        you: You approve the deploy.
  - group: Unit orders-api
    icon: box
    row: [Repository, Crew, Tasks]
```

A box takes `icon`, `logos`, `text` (a list becomes bullets), `you` for what a
person decides, and `number`. A logo is its name, or `github: GitHub` to have the
name beside it. A box and a `group` can hold an arrangement: it is then a grey
panel, and what is in it stands out on that. Only a name, such as `Repository`, is
a box too.

### Small shapes

![The small shapes. Two logos and an icon with their names, two pills with labels of an issue, a decision, and a note.](../drawings/kit-small.svg)

```yaml
alt: The small shapes. Two logos and an icon with their names, two pills with labels of an issue, a decision, and a note.
width: 460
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
alt: Numbered steps in two lines of three. The first line runs to the right and the second one back to the left.
width: 640
play: true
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
alt: A graph with named links. A push starts the lint, the tests and the build side by side, and all three lead to the review, which can send the change back.
width: 760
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

### A map

![A map of a webshop's words beside the frame of the factory. The customer fills a cart, which becomes an order. The order takes from the stock and is paid by the payment provider, Stripe; a refund goes back by it. Gdpr protects the customer. The decision to pay before packing is on the order, and the lesson to count stock nightly on the stock. The frame, thopus, holds a Problem, Units, a Crew and a Task.](../drawings/kit-map.svg)

```yaml
alt: >-
  A map of a webshop's words beside the frame of the factory. The customer fills
  a cart, which becomes an order. The order takes from the stock and is paid by
  the payment provider, Stripe; a refund goes back by it. Gdpr protects the
  customer. The decision to pay before packing is on the order, and the lesson
  to count stock nightly on the stock. The frame, thopus, holds a Problem,
  Units, a Crew and a Task.
draw:
  - row:
      - map:
          - {box: customer, icon: person}
          - cart
          - order
          - stock
          - {box: payment provider, icon: stripe}
          - {box: gdpr, icon: lock}
          - refund
          - {box: pay before packing, icon: idea}
          - {box: count stock nightly, icon: document}
        links:
          - customer -> cart: fills
          - cart -> order: becomes
          - order -> stock: takes from
          - order -> payment-provider: is paid by
          - refund -> payment-provider: goes back by
          - gdpr -> customer: protects
          - pay-before-packing -- order: decides
          - count-stock-nightly -- stock: a lesson on
        grow: 2.4
      - box: thopus
        role: operator
        layers: [Problem, Units, Crew, Task]
```

A map scatters small shapes and joins them with straight links, the words on the
line. The tool finds the places, the same ones each time.

| Take | When |
| --- | --- |
| a graph | the links say what comes first: a flow, a pipeline, who calls whom |
| a map | the links say what one thing is to another, and nothing comes first: the words of a domain, what a decision is about |
| steps | there is one way through |

The colours are roles here too, so what belongs to the user's own app is `plain`: a
customer isn't `you`, and a law isn't the `fence`. An icon tells kinds of notes
apart.

Keep a map to about ten shapes with names of one to three words. Take `--` for a
link that has no direction. In a row, `grow` gives it more room than what stands
beside it, and a phone puts it above.

### Layers

![Layers. The files of a repository in the order they are written, the Framework at the bottom, then the Standard, the Compute, and the Connectors on top.](../drawings/kit-layers.svg)

```yaml
alt: Layers. The files of a repository in the order they are written, the Framework at the bottom, then the Standard, the Compute, and the Connectors on top.
width: 460
draw:
  - group: One repository
    icon: repository
    role: git
    layers: [Connectors, Compute, {box: Standard, role: operator, text: The only one that is updated later.}, Framework]
```

### Code and a terminal

![Two cards. One has the YAML of a Crew with its field parallel set to 2, and an arrow leads to a terminal that lists two Tasks.](../drawings/kit-code.svg)

```yaml
alt: Two cards. One has the YAML of a Crew with its field parallel set to 2, and an arrow leads to a terminal that lists two Tasks.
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

A `diff: true` colours the lines that begin with `-` and `+`.

![A code card with a change. The line that copies the old price is red, and the line that asks for today's price is green.](../drawings/kit-diff.svg)

```yaml
alt: A code card with a change. The line that copies the old price is red, and the line that asks for today's price is green.
width: 460
draw:
  - code: |
      for line in past.lines:
      -     price = line.price
      +     price = price_of(line.item)
    name: orders-api
    diff: true
```

### One drawing again, with a light on a part

![The six numbered steps again. Only Build and Check are in colour, and an arrow leads from Check to a box below that says what an agent sees when the checks are red.](../drawings/kit-lit.svg)

```yaml
alt: The six numbered steps again. Only Build and Check are in colour, and an arrow leads from Check to a box below that says what an agent sees when the checks are red.
of: kit-steps
lit: [Build, Check, red]
below:
  - {box: Checks are red, id: red, role: agent, icon: loop, text: The agent gets the log and tries again.}
links:
  - Check -> red
```

`of` draws another drawing again. `lit` names the shapes the drawing is about: they
are filled with the colour of their role. What is in them and around them stays as
it is; the rest is faint, and so is a link unless both its ends are lit. `below`
puts shapes in a row under it, and `links` adds to its links. It has an `alt` of
its own, and may have its own `play`, `legend` and `phone`. A new shape is faint too unless `lit` names it.

`lit` works without `of` too. A `phone: {draw: [...]}` in the same source is drawn in
full colour, and `lit: true` in it puts the light on there as well. When the other
drawing changes, the check asks to draw this one again.

## The words of a source

| Word | What it takes |
| --- | --- |
| `alt` | what is drawn, for a reader who can't see it, and nothing that isn't: put the rest in the drawing or on the page. The page has the same text |
| `draw` | the shapes, from top to bottom |
| `links` | `A -> B: label`, or `<->` for both ways and `--` for no arrow. As `{A -> B: label, style: dashed, role: agent}` it has a style and a colour, and `only: wide` leaves it out on a phone |
| `width` | how wide it is laid out, 880 when not set. A smaller one makes the letters larger on the page |
| `legend` | `true` puts the roles that are drawn below it, each in its colour |
| `play` | the way of the dot |
| `phone` | see below |

Arrangements are `row`, `column`, `steps`, `layers`, `graph` and `map`, and one can
hold another. `row`, `column`, `steps` and `graph` take `gap`, the room between the
shapes: `gap: 60` makes place for the words on a link. Every shape takes:

- `role`, the colour of its edge, icon and number: `you` blue, `operator` violet, `git` green, `agent` orange,
  `api` teal, `ui` yellow, `fence` red. `plain`, grey, is for what has none of
  these: a product, a thing of the user's app, an outside system;
- `id`, when two shapes have one name and a link must say which;
- `grow`, how much of a row it takes beside the others, 1 when not set;
- `only: wide` or `only: phone`, to leave it out of the other one.

A box also takes `to: "#heading"`. On the site it is then a link to that heading of
the page, wherever in the picture it stands: [Troubleshooting](../getting-started/troubleshooting.md)
opens with such a drawing. Its name is the heading's own words, and the check
compares the two. On GitHub it is only a picture, so the headings must do without it.

A code or terminal card keeps its own height beside something taller. The titles of
a row or a stack are all on the left as soon as one box in it has a text.

An `icon` is a product of [logos.yaml](../site/static/logos/logos.yaml), a file
of [static/icons](../site/static/icons), or a plain word such as `person`,
`issue`, `review` or `deploy` ([the list](../site/browser/draw/theme.js)).

**A phone** gets its own picture: rows become columns, unless what is in them is
small. When that isn't good enough, `phone: {draw: [...], links: [...]}` gives
it other shapes, where a row stays a row, and `phone: wide` lets the wide one scroll.

## What is refused

`go run . draw` doesn't draw, and says what to change, when:

- a text runs out of its box, or two things lie on each other;
- an arrow runs through a box, or a label finds no free place;
- two links share a stretch or cross twice, or one crosses more than two others;
- a letter is under 11 pixels where the site shows it, on a phone too;
- there are more than 110 words, or 24 below one title;
- `alt` is missing, or a product stands without its logo or is written wrongly.

`go run . check`, which every pull request runs, needs neither Node nor a
browser. It refuses a picture that is older than its source, the kit or a logo,
one that was changed by hand, one without a source, and a page whose alt text
isn't the drawing's. It also refuses a page that writes a product's name wrongly,
such as "Github". The browser test draws all of them again, and every source on
this page. It compares all but the last digits of a coordinate, which differ
between browsers.

After a change to the kit, in `docs/site/browser/draw/`, or a new version of
Excalidraw, run `go run . draw` without a name: it draws all.

## Where logos stand

In drawings, where every product has its logo and its name, and on a card about
one product. Nowhere else: not in text, headings, tables, lists or menus.

- **In a drawing** the kit puts the logo beside a name by itself. Go, Git, pods
  and YAML are common words, so those need `icon`. "Teams" alone gets one only
  beside Slack, because Gitea has teams too. A product that isn't in
  `logos.yaml` goes unnoticed: add it first.
- **Give a logo its name** wherever a reader may not know the mark:
  `logos: [linear: Linear, jira: Jira]`.
- **On a card:** `card` in `logos.yaml` names the guide that is about the
  product, such as "Connect GitHub". Its card on its group's own page then has
  the logo in the corner. The page that lists all guides has none.

The name must be written as in `names` of
[logos.yaml](../site/static/logos/logos.yaml), capitals too, in a page as in a
drawing.

### Add a logo

```sh
git clone --depth 1 https://github.com/JairJosafath/thesvg /tmp/thesvg
cd docs/site/browser
node draw/add-logo.mjs /tmp/thesvg SLUG[:VARIANT[:DARK]] ID "Its Name"
```

`SLUG` is its folder in theSVG's `public/icons`, and a variant is a file there.
Take one without the name in letters. If it can't be seen on the dark page, name
a variant for that, or add `tile: true`, which puts it on a white tile. A product
that theSVG doesn't have gets an entry with `without`, which says so. Read
[whose the marks are](../site/static/logos/README.md) first: a file stays as its
owner drew it.

## Why it is like this

- **Excalidraw draws, a program places.** Anyone can open the file. Placing by
  hand is what let texts run out of boxes.
- **Clean, and not by hand.** The first drawings had wavy lines and handwriting.
  A reader takes a sketch for an idea, and these show a product that runs. So the
  lines are even and thin, on one grid, and the letters are the site's own.
- **Little colour.** Boxes are neutral, and a role colours their edge, icon and
  number. Then a filled box means something: this one is what the drawing is
  about. Logos keep their colours, and stand out.
- **The site's font needs a detour.** Excalidraw can't use a font of ours, so the
  kit gives it Inter in place of its Nunito, and it puts the letters in use in
  each picture. The file names Nunito, which the editor has.
- **The pictures are committed,** so building the site takes Go alone. Each file
  holds the hashes of its source, the kit and its logos, and the check compares
  them.
- **A map finds its places by trying,** thousands of times from one fixed start, so
  every run gives the same picture and nobody has to place a note.
- **Dark is a drawing of its own,** not the light one inverted: a logo keeps its
  colours.
- **Logos stay out of the text.** The site first had one before every name, which
  made the pages restless. A logo helps to find a thing in a picture, not to read
  a sentence.
