# Diagrams

thopus draws your app from [its ontology](how-thopus-understands.md), in the notation that each
field already uses. Nobody keeps a drawing up to date by hand.

![The webshop as a C4 container diagram: the customer and the shop owner, the storefront, catalog-api, orders-api and payments-worker with the technology of each, and the payment provider outside.](../examples/webshop/pictures/software.svg "The software, in C4. This page's webshop is made up; thopus drew every picture from it.")

> **Status:** [`after v0.33.2`](../reference/status.md). Agents ask for them with a command, and you can [run
> it too](#draw-one-yourself). They are files, not a page of the web UI.

## The data

![The webshop's data in crow's foot notation: order, order line and product with their fields and keys, and how many of one belong to the other.](../examples/webshop/pictures/data.svg "Crow's foot: an order has order lines, each for one product.")

## What can happen to an order

![The states of an order as a UML state machine: new, placed and paid, with the step that leads from one to the next.](../examples/webshop/pictures/states.svg "UML: each arrow is a step of the ontology.")

## What runs in the cluster

![The webshop in Kubernetes: the workloads, services and database of its parts, with the icons that Kubernetes uses.](../examples/webshop/pictures/cluster.svg "Kubernetes, with its own icons.")

## What isn't known isn't drawn

A strict diagram with a hole in it would lie. So thopus draws none, and says what is
missing. This is its answer for the steps of a reorder, shortened:

```text
Process of Webshop, in BPMN 2.0

Not drawn, as the ontology doesn't say:
- condition: Reorder: it leads to "Place order" when the customer confirms the new total,
  and nothing says what happens when not
- end: Take payment: nothing says what it leads to: how does this way end?
```

These are good questions for you. Say the answer in a prompt, and the next round
writes it down.

## All of them

| For | Notation | Shows |
| --- | --- | --- |
| Software people | [C4](../notations/c4.md) | Who uses it, and what it is made of |
| Data people | [Crow's foot](../notations/erd.md) | What is kept |
| Process people | [BPMN](../notations/bpmn.md) | Who does what, and when |
| Software people | [UML state machine](../notations/states.md) | What can happen to a thing |
| Who decides | [DMN](../notations/decisions.md) | Which rule gives which outcome |
| Privacy | [Register of processing](../notations/register.md) | Whose data, why, and how long |
| Operations | [Kubernetes](../notations/kubernetes.md), [AWS](../notations/aws.md) | What runs where |

Each also has [an easy view](../notations/easy.md), for whoever doesn't know the notation. The easy one is drawn even when
something is missing.

> [!IMPORTANT]
> The register is a help for whoever writes yours. It isn't legal advice, and no lawyer looked at it.

## Draw one yourself

This takes Git and Go. The example of this page is in thopus's own repository:

```bash
git clone https://github.com/JairJosafath/thopus && cd thopus
ask() {
  go run ./cmd/thopus-agent context -in docs/examples/webshop/context \
    -units 'storefront>catalog-api,storefront>orders-api,orders-api>catalog-api,payments-worker>orders-api' "$@"
}
ask draw                       # which there are
ask draw -svg data > data.svg  # one as a picture
```

For your own app, clone its repository, `problem-webshop` for the webshop, and give its `context` folder to
`-in`. `-units` has its parts, and `a>b` says that a uses b.

## Next steps

- [Explore the ontology](../guides/explorer.md): walk through the same app in 3D.
- [From idea to plan](idea-to-plan.md): who answers what is missing.
