# Crow's foot: the data

An entity-relationship diagram shows what is kept: tables, their columns and keys, and how many of one go with how many of the other.

![The data of the deposit example, in crow's foot](pictures/erd.svg)

## Rules

A drawing that breaks one is refused, with the rule's name.

| Rule | Asks |
| --- | --- |
| `entity` | Each has a name of its own. |
| `attribute` | Each column has a name of its own. |
| `type` | Each column has a type. |
| `primary-key` | Each entity has one, and no part of it may be empty. |
| `foreign-key` | A column that points to an entity has its relation drawn, a relation has its column, and both say the same about "none". |
| `how-many` | Both ends say how many. |
| `many-to-many` | Not drawn: an entity between the two holds it. |
| `label` | Each relation has a verb. |
| `connected` | No entity stands alone. |

The rules of the page, which hold for every notation, are in [the index](README.md#rules-of-every-drawing).

## Styling

| What | Looks like |
| --- | --- |
| Entity | A box with its name in a bar, then keys, names and types in columns; the primary key above a line |
| Exactly one | Two strokes |
| None or one | A ring and a stroke |
| One or more | A stroke and a crow's foot |
| None or more | A ring and a crow's foot |
| Solid line | Identifying: the one can't be told apart without the other, whose key is part of its primary key |
| Dashed line | Non-identifying |
| Legend | The ends and the dashes that are in the drawing |

## Source

No standards body owns crow's foot. The ends and the solid and dashed lines are as in [Mermaid's documentation](https://mermaid.js.org/syntax/entityRelationshipDiagram.html), which calls it the most popular notation; read on 2026-12-25.

The end nearest the box is the most there can be, the one after it the least. The
ends say what the tables hold: a foreign key can't ask for *at least one* on the
other side, so that side starts at none. A line ends at a table, not at a column.

## Wrong

![A wrong example](pictures/erd-wrong.svg)

`opened_on` has no type, the legal rule has no primary key, and tables can't hold many to many.
