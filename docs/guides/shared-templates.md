# Shared templates

A shared template is one that somebody else wrote and put on a public list. Tests prove each version, and you read what
it tells your agents before it is installed.

> **Status:** [`after v0.33.2`](../reference/status.md), tested against fakes. The list has one template, a browser game.

| The list promises | It doesn't promise |
| --- | --- |
| The version renders, builds and passes its own check | That the code is good, or safe |
| Its check catches at least two planted mistakes | That a real deploy works |
| You get the exact commit that was proven | That its author maintains it |

## When nothing installed fits

You ask for something that no installed template can build. thopus then finds a template or has one written, and always asks
you before it is installed:

![What happens when no installed template can build a part. thopus first looks in your shared list. If nothing there fits, an agent drafts one, in at most three tries. Either way thopus proves it in a sandbox with no agent: it builds, and its check catches planted mistakes. Then you read what it tells agents and say yes or no. Only after your yes it is installed.](../drawings/missing-template.svg)

*Decisions* then shows *Read a drafted template*, or *a shared* one:

1. Open *Read its files*, and in them `plan/template-review.txt`. It has all that the template would tell your agents, and
   what a proof can't show.
2. Answer in *Decisions*, signed in as yourself. Yes installs it and the next round starts; no installs nothing.

The yes is for exactly those files. The cluster refuses it from an agent, or from a page where nobody signed in.

> [!WARNING]
> The proof says that a template works by its own rules. An agent wrote those rules too, so a weak check can pass.

A draft costs up to three tries of the planner and its proofs, within the app's [daily
budget](../operate/cost.md#limit-the-cost-of-a-day). To have none drafted, and be asked instead, whoever runs the cluster
[turns drafts off](../advanced/templates.md#turn-drafts-off).

After a no the same one isn't offered again. To have another drafted, [take the answer
away](../advanced/templates.md#answer-a-drafted-template), and say under *Ask for a change* what it should be.

## Choose one yourself

To install a template from the list before an app needs it, or to use a list of your own, there is no form in the UI
yet. Both are done [with the `thopus` command](../advanced/templates.md#install-from-the-list).

## Share yours

If an agent drafted a template for you, `proof/SHARE.md` in its repository has the entry and the steps. thopus sends it
nowhere. For one of your own, [write it](template-authoring.md) and prove it, then add it to [the
list](../../shared-templates/README.md) with a pull request.
