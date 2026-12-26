# Strict diagrams from the ontology

Written 2026-12-25 for #811, part of #799 (requirement R10: diagrams are views).

**Status (2026-12-26): done.** All four steps are built (#838, #844). Which
test or picture shows each point of #811 is in #838. A fresh reader reviewed
an earlier set of the pictures and what it found was fixed; nobody
fresh has looked at the final ones.

## Goal

A script draws the ontology in the notation of each field, and someone from
that field recognises the drawing at a glance. A drawing that breaks a rule of
its notation is refused. What the ontology lacks becomes a gap, never a guess.

## The parts

```mermaid
flowchart LR
  O[Ontology] -->|#807's reader| D[Per notation:<br/>ontology to model]
  D -->|lacks something| G[Gap]
  D --> M[Model of the drawing]
  M --> C{Rules}
  C -->|broken| R[Refused, with the rule]
  C -->|kept| L[Shapes and layout]
  L --> S{Styling and geometry}
  S -->|broken| R
  S -->|kept| F[SVG, sealed] & T[Text, for agents]
```

| Part | Where |
| --- | --- |
| The page, its checks, SVG, the seal | `internal/drawing` |
| Placing boxes, routing lines, placing labels | `internal/drawing/layout` |
| One notation: its model, rules, looks, text | `internal/drawing/<notation>` |
| From the ontology to every model, and the gaps | `internal/drawing/view` |
| The rules and styling, with a right and a wrong example | `docs/notations/` |

A notation imports the shared part and no other notation, so each can land and
change alone.

## Choices

| Choice | Over | Because |
| --- | --- | --- |
| SVG, written by our own Go | Mermaid, PlantUML, D2 | Mermaid has no BPMN or DMN, no AWS groups, and draws a condition as a label with no gateway. PlantUML needs Java and Graphviz. D2 brings a JavaScript engine |
| | PNG | SVG stays sharp, can be read by a screen reader, and has light, dark and print in one file |
| Our own layout, in whole numbers | Graphviz, ELK | They are C and JavaScript. Floating-point results differ between processors, so the bytes would too |
| Letters measured as Arial | the reader's font | AWS asks for Arial, and Helvetica, Liberation Sans and Arimo are exactly as wide, so nothing is cut off |
| A drawing with a gap isn't made | draw it with a question mark | A strict drawing with a hole isn't strict. The gap names what is missing; the easy view is always there |
| Kubernetes icons are in the package | | Apache-2.0 allows it |
| What only a notation asks stands in a table in a file's text | new keys in the engine's vocabulary | A key is added only when the engine answers differently because of it, and here it doesn't. A table reads well for people too |
| The AWS icons that thopus can bring are in it, unchanged; `-aws-icons` gives another package | only a user's own copy | At first nothing seemed to allow passing them on. AWS gives CC BY-ND 2.0 for them in [aws-icons-for-plantuml](https://github.com/awslabs/aws-icons-for-plantuml#license-summary), so a drawing has them without a download |

## Steps

1. The shared part, with tests on geometry, contrast, the seal and equal bytes.
2. Each notation: page, model, rules, looks, text, a right and a wrong example.
3. With #807: from the ontology to each model, and gaps.
4. The deposit example in every kind, looked at in light, dark and grey, beside
   an official example; a fresh reader names what is wrong; fix it.

## Done when

The boxes of #811 are ticked, each with the test or the picture that shows it.
