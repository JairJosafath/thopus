# Explore the ontology

In the explorer you walk through what thopus knows about your app, see what a change may
break, and propose one.

> **Status:** [`after v0.33.2`](../reference/status.md). It hasn't been tried on a real phone.

![The tab What thopus knows: the webshop in space, a glass plate for each layer from Why to What we build, with the notes at the bottom. Lines join the goals, people, steps, things and parts. Three have a question mark.](images/ontology-explorer.webp "The pictures on this page are the real UI with a made-up webshop.")

## What you need

- An app that thopus planned from your idea, with [layers](../concepts/how-thopus-understands.md#five-layers). An
  app with free notes alone shows them as a flat graph.
- To send a change: the UI's [actions turned on](ui.md#turn-on-more-actions).

## Look around

Open your app and choose *What thopus knows*. In another role than *Idea owner* the
tab is called *Context*.

| Do | To |
| --- | --- |
| Drag, and scroll or press *+* and *−* | Turn it, and go nearer |
| Type in *Find…* | Go to something by its name |
| Press *Missing* | See what nobody said yet, and the open questions |
| Press *Flat* | See the same without depth |

The arrow keys go from one thing to the next. A browser that can't draw in 3D gets the flat one.

## See what a change may break

Pick something, here *Product*, and press *What breaks*:

![Product is picked, and What breaks shows 16. Lines run from it to the steps that read it, to the parts, and up to both goals. The panel lists them in sentences, such as Place order reads Product.](images/ontology-breaks.webp "A change to the product reaches both goals of the shop.")

It follows at most three steps, along links that are written down. *What it rests on* goes the other way.

## Propose a change

1. Pick a thing, or the line between two. Open *Propose a change*, or *Propose to take it away*.
2. Say what and why, and press *Try it*. Nothing is sent yet: you see what has to be looked at again, and what
   would then be missing.

   ![The panel Your changes: take away that Reorder serves Reorder fast. Has to be looked at again: Reorder fast, Reorder and orders-api. Would then be missing: nothing we do serves this goal. Below is the button Send it.](images/ontology-change.webp "Tried, not sent. Without the reorder, one goal has nothing that serves it.")

3. Press *Send it*, or *Drop*.

thopus checks it again and commits it to the app's repository, or refuses it: *Changes* says which, and why.

**It builds nothing.** Issues that rest on it get the label [`ontology/changed`](../reference/labels.md), and
the next round looks at them. To have it built now, [ask for a change](../getting-started/steer.md#ask-for-a-change).

## See what works

A plan says what should be. The checks on `main` say what is. Each line that a program can show
has a mark:

| Mark | It means |
| --- | --- |
| ○ | Planned, not seen working yet |
| ● | A check on `main` passed, after an issue about this was merged |
| ! | It worked before, and the check fails now |

![The link Reorder reads Product has the mark for fails now. The panel says when it worked, in the checks of orders-api, and since when it fails, each with a link to the run.](images/ontology-seen.webp "Picked: a link that worked before and fails now.")

When it fails twice, *Decisions* asks you once for each part. The mark is worth as much as the tests: a check fails
as a whole, so all that it saw fails together. Agents can't set a mark; thopus reads
the runs itself.

## When it doesn't work

| What you see | Do |
| --- | --- |
| A flat graph of notes | The app has no layers. It is small, or was planned before they were there. Ask for them in a prompt |
| No way to send | [Turn on the UI's actions](ui.md#turn-on-more-actions) |
| A change that waits | A round is being planned. It is made after that |

## Next steps

- [From idea to plan](../concepts/idea-to-plan.md): where all this comes from.
- [Diagrams](../concepts/diagrams.md): the same, for people who read C4 or BPMN.
