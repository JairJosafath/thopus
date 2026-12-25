# UML: the states

A UML state machine diagram shows the life of one thing: the states it can be in, and what brings it from one to the next.

![The states of a case in the deposit example, as a UML state machine](pictures/states.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `name` | The drawing says whose states these are. |
| `state` | Each has a name of its own. |
| `start` | One arrow leaves the start, without a condition. |
| `trigger` | Each arrow between states says what happens. |
| `guard` | When one trigger leads to two states, each arrow has its condition. |
| `label` | `trigger [guard] / effect`, in that order. |
| `reachable` | Something leads to each state. |
| `end` | From each state a way leads to the end. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## Styling

| What | Looks like |
| --- | --- |
| State | A rounded box with its name |
| Start | A small filled circle |
| End | A small filled circle in a ring |
| Transition | Solid, with an open head; its label stands beside it |
| Frame | A box with `stm` and the name in the cut corner |
| Legend | None: the standard asks for none |

## Source

[UML 2.5.1](https://www.omg.org/spec/UML/2.5.1/PDF/), OMG formal/2017-12-05, clause 14.2.4.

That every state leads to the end is our rule: a case that can never close is a gap in the ontology.

## Wrong

![A wrong example](pictures/states-wrong.svg)

Nothing says what brings a case from open to asked, nothing leads to closed, and an asked case never ends.
