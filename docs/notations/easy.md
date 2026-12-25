# The easy view

The easy view is for people who don't know a notation. Every box says in plain
words what it is, every arrow reads as a sentence, and a table becomes a list of
sentences.

![How a case goes, step by step](pictures/bpmn-easy.svg)

It is made from the model of the strict drawing, by `internal/drawing/easy`, so
the two can't say different things. It leaves out what only the notation needs:
keys, types, protocols, and gateways that join.

| Colour | Says, in words too |
| --- | --- |
| Green | a person |
| Blue | something is done, or does something |
| Purple | a thing, a state or a moment |
| Yellow | a question |
| Grey, dashed | somebody outside |

It has no notation, so it has no rules of its own. [The rules of every
drawing](README.md#rules-of-every-drawing) hold for it.

![A decision, in sentences](pictures/decisions-easy.svg)
