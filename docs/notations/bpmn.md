# BPMN: the process

BPMN shows how work goes: who does which step, in what order, what is decided and what comes from outside.

![The process of the deposit example, in BPMN 2.0](pictures/bpmn.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `pool` | The process has a name. |
| `lane` | Each lane has a name and work in it; each step is in a lane. |
| `name` | Events and tasks say what happens; a gateway that splits asks its question. |
| `start` | There is a start event, and nothing goes into it. |
| `end` | There is an end event, and nothing goes out of it. |
| `sequence-flow` | It stays within the pool. |
| `message-flow` | It goes from one pool to another, to something that can receive it. An event that waits for a message has one. |
| `gateway` | A split or a join is a gateway, and one gateway does one of the two. After an event-based gateway come events. |
| `condition` | Each way out of an exclusive gateway says when it is taken, each differently, with at most one default. |
| `symbols` | An event has a trigger that it can have. |
| `label` | Each message has a name. |
| `connected` | Every step is on a way from a start to an end. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## Styling

| What | Looks like |
| --- | --- |
| Start, intermediate, end event | A circle with a thin line, a double line, a thick line |
| Message, timer | An envelope, a clock in the circle |
| Task | A rounded box; a person for a user task, a gear for a service task |
| Exclusive, parallel, event-based gateway | A diamond with an X, a plus, a pentagon in a double ring |
| Sequence flow | Solid, filled head; the default way has a stroke at its start |
| Message flow | Dashed, an open circle at its start and an open head at its end |
| Pool and lane | Square boxes with the name upright at the left; who is outside is a closed pool |
| Legend | None: the standard asks for none |

## Source

[BPMN 2.0.2](https://www.omg.org/spec/BPMN/2.0.2/PDF/), OMG formal/2013-12-09, chapters 7, 9 and 10.

Three rules are ours, and stricter than the standard: every process has a start and an end event, a choice never leaves a task without a gateway, and one gateway doesn't both join and split. The standard allows each, and readers trip over them.

## Wrong

![A wrong example](pictures/bpmn-wrong.svg)

Two ways leave a task and nothing says which is taken, there is no end event, and a message stays within one pool.
